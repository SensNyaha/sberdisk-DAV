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
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Abort the actual TLS TCP connection before GET response headers, after
// the upload receipt exists. There must be no second upload.
func TestSignedResetAfterConfirmedPut(t *testing.T) {
	const block = 4096
	const root = "/_go_sberdisk_rwtest_signedreset"
	for _, tc := range []struct {
		name        string
		metadata    bool
		resets      int32
		budget      int64
		gets        int32
		logicalGets uint64
		ok          bool
	}{
		{"transient", false, 1, 3 * block, 2, 2, true},
		{"persistent", false, 2, 3 * block, 2, 2, false},
		{"budget", false, 1, 2 * block, 1, 1, false},
		{"metadata transient", true, 1, 2 * block, 2, 1, true},
		{"metadata persistent", true, 2, 2 * block, 2, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := bytes.Repeat([]byte{0x73}, block)
			mock := newLocalLoopbackCloud()
			mock.signedReads = true
			base := t.TempDir()
			journal := filepath.Join(base, "journal")
			if e := os.Mkdir(journal, 0700); e != nil {
				t.Fatal(e)
			}
			var gets atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				target := strings.HasPrefix(r.URL.Path, "/signed/")
				if tc.metadata {
					receipts, e := filepath.Glob(filepath.Join(journal, "*.upload-owned"))
					if e != nil {
						t.Error(e)
					}
					target = r.URL.Path == "/files" && len(receipts) == 1
				}
				if r.Method == http.MethodGet && target && gets.Add(1) <= tc.resets {
					conn, _, e := w.(http.Hijacker).Hijack()
					if e != nil {
						t.Error("hijack failed")
						return
					}
					raw := conn.(*tls.Conn).NetConn().(*net.TCPConn)
					if e = raw.SetLinger(0); e != nil {
						t.Error(e)
					}
					if e = raw.Close(); e != nil {
						t.Error(e)
					}
					return
				}
				mock.ServeHTTP(w, r)
			}))
			defer srv.Close()
			roots := x509.NewCertPool()
			roots.AddCert(srv.Certificate())
			orig := http.DefaultTransport
			tr := orig.(*http.Transport).Clone()
			tr.Proxy = nil
			// A reused transport connection could transparently retry a GET
			// before the SDK sees the fault.
			tr.DisableKeepAlives = tc.metadata
			tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "example.com"}
			tr.DialContext = func(ctx context.Context, network, endpoint string) (net.Conn, error) {
				switch endpoint {
				case "apigw.sberdisk.ru:443", "upload.sberdisk.ru:443", "download.sberdisk.ru:443":
					return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, srv.Listener.Addr().String())
				default:
					return nil, errors.New("test refuses external network")
				}
			}
			http.DefaultTransport = tr
			client, e := sdk.New(noNetworkSource{})
			http.DefaultTransport = orig
			if e != nil {
				t.Fatal(e)
			}
			writer, e := sdk.NewSandboxWriterWithJournal(client, root, journal)
			if e != nil {
				t.Fatal(e)
			}
			adapter, e := NewSberDiskAdapter(client, writer, root, block, block)
			if e != nil {
				t.Fatal(e)
			}
			ledger, e := NewTransferBudget(adapter, filepath.Join(base, "budget"), root, tc.budget, block, block)
			if e != nil {
				t.Fatal(e)
			}
			defer ledger.Close()
			v := createVolume(t, filepath.Join(base, "volume"), ledger, block, block)
			defer v.Close()
			if n, e := v.WriteAt(t.Context(), payload, 0); n != block || e != nil {
				t.Fatal(n, e)
			}
			e = v.Sync(t.Context())
			var key string
			if tc.ok {
				if e != nil || v.HasPending() || v.StageBytes() != 0 || v.m.Blocks["0"].SHA256 != digest(payload) {
					t.Fatal("reset did not recover", e)
				}
				key = v.m.Blocks["0"].Key
			} else {
				phase := "download_headers"
				if tc.metadata {
					phase = "metadata"
				}
				if !errors.Is(e, ErrPending) || errors.Is(e, ErrSignedBlockReadReset) != !tc.metadata ||
					!errors.Is(e, syscall.ECONNRESET) || BlockReadFailurePhase(e) != phase || !v.HasPending() || v.StageBytes() != block {
					t.Fatal("pending or classified reset lost", e)
				}
				if tc.name == "budget" && !errors.Is(e, ErrBudget) {
					t.Fatal("budget refusal absent", e)
				}
				key = v.m.Pending.Key
				if e = v.Sync(t.Context()); !errors.Is(e, ErrPending) {
					t.Fatal("pending replay", e)
				}
			}
			mock.mu.Lock()
			id, uploads, sessions := mock.ids[root+"/"+key], mock.uploads, mock.nextSession
			mock.mu.Unlock()
			receipt, e := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+key, id)
			if e != nil || receipt.FileBytes != block || receipt.SourceSHA256 != digest(payload) {
				t.Fatal("upload receipt differs", e)
			}
			stats := ledger.Stats()
			if uploads != 1 || sessions != 1 || gets.Load() != tc.gets || stats.AttemptedOps != 1+tc.logicalGets || stats.ReservedBytes != int64(1+tc.logicalGets)*block {
				t.Fatalf("request count mismatch uploads=%d sessions=%d gets=%d ledger=%+v", uploads, sessions, gets.Load(), stats)
			}
		})
	}
}

func TestSignedResetClassificationAndBounds(t *testing.T) {
	for _, tc := range []struct {
		name             string
		signed, canceled bool
		cause            error
		want             bool
	}{
		{"signed", true, false, syscall.ECONNRESET, true},
		{"metadata", false, false, syscall.ECONNRESET, false},
		{"canceled", true, true, syscall.ECONNRESET, false},
		{"generic", true, false, errors.New("connection reset"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			got := providerBlockReadError(ctx, tc.signed, tc.cause)
			if errors.Is(got, ErrSignedBlockReadReset) != tc.want || !errors.Is(got, tc.cause) {
				t.Fatal("classification", got)
			}
			for _, policy := range []blockReadRetry{blockReadStandard, blockReadWithSignedTimeout, blockReadAfterConfirmedPut} {
				calls := 0
				_, e := retryBlockRead(ctx, policy, func(context.Context) ([]byte, error) { calls++; return nil, &blockReadPhaseError{"download_body", got} })
				want := 1
				if tc.want {
					want = 2
				}
				if calls != want || !errors.Is(e, tc.cause) {
					t.Fatal("bounded retry", calls, e)
				}
			}
		})
	}
}
