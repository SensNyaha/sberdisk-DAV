package chunkfs

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type signedBodyStall struct {
	attempts   atomic.Int32
	mu         sync.Mutex
	failedPeer string
}

func (s *signedBodyStall) handle(t *testing.T, w http.ResponseWriter, r *http.Request, payload []byte, stalls int32, recoverOnNewPeer bool) bool {
	if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/signed/") {
		return false
	}
	if r.ProtoMajor != 2 {
		t.Error("signed body must use HTTP/2")
	}
	attempt := s.attempts.Add(1)
	stall := attempt <= stalls
	if recoverOnNewPeer {
		s.mu.Lock()
		if attempt == 1 {
			s.failedPeer = r.RemoteAddr
		}
		stall = r.RemoteAddr == s.failedPeer
		s.mu.Unlock()
	}
	if !stall {
		return false
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	_, _ = w.Write(payload[:len(payload)/2])
	w.(http.Flusher).Flush()
	select {
	case <-r.Context().Done():
	case <-time.After(5 * time.Second):
	}
	return true
}

// Headers and half the body arrive successfully, then the signed GET stalls.
// The child deadline must leave the detached commit context alive for the
// existing, separately budgeted GET retry. No session or multipart replay.
func TestImmutableDownloadDeadlineAfterConfirmedPut(t *testing.T) {
	const block = 4096
	const root = "/_go_sberdisk_rwtest_bodydeadline"
	for _, tc := range []struct {
		name   string
		stalls int32
		budget int64
		gets   int32
		ok     bool
	}{
		{"transient", 1, 3 * block, 2, true},
		{"persistent", 2, 3 * block, 2, false},
		{"retry denied by budget", 1, 2 * block, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := bytes.Repeat([]byte{0x7d}, block)
			mock := newLocalLoopbackCloud()
			mock.signedReads = true
			var body signedBodyStall
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !body.handle(t, w, r, payload, tc.stalls, tc.ok) {
					mock.ServeHTTP(w, r)
				}
			}))
			server.EnableHTTP2 = true
			server.StartTLS()
			defer server.Close()
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			old := http.DefaultTransport
			tr := old.(*http.Transport).Clone()
			tr.Proxy = nil
			tr.ForceAttemptHTTP2 = true
			tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "example.com"}
			tr.DialContext = func(ctx context.Context, network, endpoint string) (net.Conn, error) {
				switch endpoint {
				case "apigw.sberdisk.ru:443", "upload.sberdisk.ru:443", "download.sberdisk.ru:443":
					return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, server.Listener.Addr().String())
				default:
					return nil, errors.New("test refuses external network")
				}
			}
			http.DefaultTransport = tr
			client, err := sdk.New(noNetworkSource{})
			http.DefaultTransport = old
			if err != nil {
				t.Fatal(err)
			}
			base := t.TempDir()
			journal := filepath.Join(base, "journal")
			if err = os.Mkdir(journal, 0700); err != nil {
				t.Fatal(err)
			}
			writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
			if err != nil {
				t.Fatal(err)
			}
			adapter, err := NewSberDiskAdapter(client, writer, root, block, block)
			if err != nil {
				t.Fatal(err)
			}
			adapter.blockDownloadTimeout = 500 * time.Millisecond
			ledger, err := NewTransferBudget(adapter, filepath.Join(base, "budget"), root, tc.budget, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			v := createVolume(t, filepath.Join(base, "volume"), ledger, block, block)
			defer v.Close()
			if n, e := v.WriteAt(t.Context(), payload, 0); n != block || e != nil {
				t.Fatal("stage", n, e)
			}
			err = v.Sync(t.Context())
			var key string
			if tc.ok {
				if err != nil || v.HasPending() || v.StageBytes() != 0 || v.m.Blocks["0"].SHA256 != digest(payload) {
					t.Fatal("body retry failed", err)
				}
				key = v.m.Blocks["0"].Key
			} else {
				if !errors.Is(err, ErrPending) || !errors.Is(err, ErrSignedBlockReadTimeout) ||
					BlockReadFailurePhase(err) != "download_body" || !v.HasPending() || v.StageBytes() != block {
					t.Fatal("failed body read lost the pending intent or cause", err)
				}
				if tc.budget == 2*block && !errors.Is(err, ErrBudget) {
					t.Fatal("retry budget refusal missing", err)
				}
				key = v.m.Pending.Key
				if err = v.Sync(t.Context()); !errors.Is(err, ErrPending) {
					t.Fatal("replayed pending write", err)
				}
			}
			mock.mu.Lock()
			id, uploads, sessions := mock.ids[root+"/"+key], mock.uploads, mock.nextSession
			mock.mu.Unlock()
			receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+key, id)
			if err != nil || receipt.FileBytes != block || receipt.SourceSHA256 != digest(payload) {
				t.Fatal("original receipt differs", err)
			}
			stats := ledger.Stats()
			if uploads != 1 || sessions != 1 || body.attempts.Load() != tc.gets ||
				stats.AttemptedOps != uint64(1+tc.gets) || stats.ReservedBytes != int64(1+tc.gets)*block {
				t.Fatalf("replay or reservation mismatch uploads=%d sessions=%d reads=%d ledger=%+v", uploads, sessions, body.attempts.Load(), stats)
			}
		})
	}
}
