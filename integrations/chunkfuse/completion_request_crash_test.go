//go:build linux

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"golang.org/x/sys/unix"
)

const interruptionBodyPrefix = 32 << 10
const interruptionMinimumACK = 24 << 10

type interruptedPublication struct {
	Pending       sdk.PendingUploadInfo
	Multipart     bool
	FilePrefix    int
	TCPBytesAcked uint64
}

func earlyPublicationCut(stage string) bool {
	return stage == "session" || stage == "body"
}

func TestOrdinaryCompletionInterruptedRequestKernel(t *testing.T) {
	for _, stage := range []string{"session", "body"} {
		t.Run(stage, func(t *testing.T) { completionCrashStagesRun(t, false, true, []string{stage}) })
	}
}

func TestOrdinaryCompletionInterruptedRequestReal(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_COMPLETION_INTERRUPT") != "1" {
		t.Skip("explicit fresh ordinary interrupted request opt-in")
	}
	stage := os.Getenv("SBERDISK_LIVE_ORDINARY_INTERRUPTION_STAGE")
	if !earlyPublicationCut(stage) {
		t.Fatal("choose exactly one early publication boundary")
	}
	completionCrashStagesRun(t, true, true, []string{stage})
}

type uploadSocketSample struct {
	conn  *net.TCPConn
	acked uint64
}

// Scope tracing to the one ordinary publication attempt. The upload host is
// distinct from the metadata host and the TLS transport is the SDK's default.
func (p *completionCrashProbe) interruptPublicationRequest(ctx context.Context, pub chunkfs.Publication, source io.Reader) (context.Context, io.Reader) {
	var uploadHost, verifiedTLS, jsonHeader, multipart atomic.Bool
	var headerBytes atomic.Int64
	var tlsConn atomic.Pointer[tls.Conn]
	var bodySocket atomic.Pointer[uploadSocketSample]
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(hostPort string) {
			uploadHost.Store(hostPort == strings.TrimPrefix(sdk.UploadAPIEndpoint, "https://")+":443")
		},
		GotConn: func(info httptrace.GotConnInfo) {
			conn, ok := info.Conn.(*tls.Conn)
			tlsConn.Store(conn)
			verifiedTLS.Store(ok && len(conn.ConnectionState().VerifiedChains) != 0)
			jsonHeader.Store(false)
			multipart.Store(false)
			headerBytes.Store(0)
		},
		WroteHeaderField: func(key string, values []string) {
			for _, value := range values {
				headerBytes.Add(int64(len(key) + len(value) + 4))
			}
			if strings.EqualFold(key, "content-type") && len(values) == 1 {
				jsonHeader.Store(values[0] == "application/json")
				multipart.Store(strings.HasPrefix(values[0], "multipart/form-data;"))
			}
		},
		GotFirstResponseByte: func() {
			// The SDK's only JSON request on the upload transport is session
			// creation. A first response byte does not prove success.
			if p.cfg.Stage == "session" && uploadHost.Load() && verifiedTLS.Load() && jsonHeader.Load() && !multipart.Load() {
				_ = p.interruptBeforeReceipt(pub, false, 0, 0)
			}
		},
		WroteHeaders: func() {
			if p.cfg.Stage != "body" || !uploadHost.Load() || !verifiedTLS.Load() || !multipart.Load() || headerBytes.Load() > 8192 {
				return
			}
			conn, ok := tlsConn.Load().NetConn().(*net.TCPConn)
			if !ok {
				return
			}
			if acked, err := uploadSocketACK(conn); err == nil {
				bodySocket.Store(&uploadSocketSample{conn, acked})
			}
		},
	})
	if p.cfg.Stage == "body" {
		source = &interruptedBodyReader{source: source, cut: func(prefix int) error {
			sample := bodySocket.Load()
			if sample == nil {
				return errors.New("no verified multipart TCP socket sample")
			}
			deadline := time.After(10 * time.Second)
			ticks := time.NewTicker(25 * time.Millisecond)
			defer ticks.Stop()
			for {
				acked, err := uploadSocketACK(sample.conn)
				if err != nil {
					return err
				}
				if acked >= sample.acked && acked-sample.acked >= interruptionMinimumACK {
					return p.interruptBeforeReceipt(pub, true, prefix, acked-sample.acked)
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-deadline:
					return errors.New("multipart prefix not acknowledged by peer")
				case <-ticks.C:
				}
			}
		}}
	}
	return ctx, source
}

type interruptedBodyReader struct {
	source io.Reader
	read   int
	cut    func(int) error
}

func (r *interruptedBodyReader) Read(dst []byte) (int, error) {
	if r.read == interruptionBodyPrefix {
		// The SDK has already handed the prefix to its multipart pipe when
		// asking for more. The remaining plaintext stays with this reader.
		return 0, r.cut(r.read)
	}
	n, err := r.source.Read(dst[:min(len(dst), interruptionBodyPrefix-r.read)])
	r.read += n
	return n, err
}

func uploadSocketACK(conn *net.TCPConn) (uint64, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var info *unix.TCPInfo
	var socketErr error
	err = raw.Control(func(fd uintptr) {
		info, socketErr = unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
	})
	if err = errors.Join(err, socketErr); err != nil {
		return 0, err
	}
	return info.Bytes_acked, nil
}

func (p *completionCrashProbe) interruptBeforeReceipt(pub chunkfs.Publication, multipart bool, prefix int, acked uint64) error {
	b, err := p.boundary()
	if err != nil || !b.Sealed || !b.CleanSource || !b.FinalIntent || b.FinalVerified || b.StoreReturned || b.SDKPending != 1 || b.FinalCalls != 1 {
		return errors.New("expected unresolved publication before request cut")
	}
	pending, err := sdk.ListSandboxPendingUploads(p.cfg.Root, filepath.Join(p.cfg.Base, "journal"))
	owner, ownerErr := pub.OwnerSHA256()
	if err != nil || ownerErr != nil || len(pending) != 1 || pending[0].Version != 3 || pending[0].OwnerSHA256 != owner || pending[0].ExpectedSize != pub.Size || pending[0].SourceSHA256 != "" {
		return errors.New("unfinished original owner-bound source marker not durable")
	}
	marker := interruptedPublication{Pending: pending[0], Multipart: multipart, FilePrefix: prefix, TCPBytesAcked: acked}
	if err := completionCrashWrite(filepath.Join(p.cfg.Base, "request-interruption.json"), marker); err != nil {
		return err
	}
	return p.selfKill()
}

func verifyInterruptedPublication(t *testing.T, ctx context.Context, cfg completionCrashConfig, client *sdk.Client, q *completionQueue, state string, calls int) {
	t.Helper()
	var marker interruptedPublication
	err := completionRead(filepath.Join(cfg.Base, "request-interruption.json"), &marker)
	if err != nil || state != "blocked" || calls != 0 || marker.Pending.ExpectedSize != int64(cfg.fileBytes()) || marker.Pending.SourceSHA256 != "" {
		t.Fatal("fresh early-fault restart did not preserve the blocked upload", err)
	}
	if cfg.Stage == "session" && (marker.Multipart || marker.FilePrefix != 0 || marker.TCPBytesAcked != 0) ||
		cfg.Stage == "body" && (!marker.Multipart || marker.FilePrefix != interruptionBodyPrefix || marker.FilePrefix >= cfg.fileBytes() || marker.TCPBytesAcked < interruptionMinimumACK) {
		t.Fatal("interruption did not occur at the expected request boundary")
	}
	journal := filepath.Join(cfg.Base, "journal")
	pending, err := sdk.ListSandboxPendingUploads(cfg.Root, journal)
	if err != nil || len(pending) != 1 || pending[0] != marker.Pending {
		t.Fatal("fresh process changed the unresolved upload marker", err)
	}
	j, err := q.readJob(cfg.InfoHash)
	if err != nil || j.State != "blocked" || len(j.Entries) != 1 {
		t.Fatal("interrupted final was adopted or lost", err)
	}
	m, err := completionCrashManifest(&namespace{dir: filepath.Join(cfg.Base, "state")}, j.Entries[0].ID)
	if err != nil || m.Final == nil || m.Final.Verified || m.Final.Key != "files/"+cfg.file() || m.Final.SHA256 != cfg.SHA256 {
		t.Fatal("unverified final intent missing after restart", err)
	}
	// Recheck the entire disposable output directory so a silently renamed
	// or partial result cannot masquerade as absence of the requested object.
	entries, err := client.ListAll(ctx, cfg.Root+"/files")
	if err != nil || len(entries) != 0 {
		t.Fatal("interrupted upload became visible or output GET failed", err)
	}
	t.Logf("COMPLETION_EARLY_REQUEST_BOUNDARY_PASS stage=%s prefix=%d tcp_acked_delta=%d", cfg.Stage, marker.FilePrefix, marker.TCPBytesAcked)
}
