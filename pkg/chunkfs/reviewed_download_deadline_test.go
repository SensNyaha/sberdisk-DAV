package chunkfs

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// A review consumes complete immutable payloads, never a partial body.
// A second GET is separately budgeted and must resolve the same identity.
func TestReviewedChunkSignedBodyDeadline(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_reviewdeadline"
	const key = "chunkfs/0123456789abcdef0123456789abcdef/block-000000000000-gen-00000000000000000001"
	const block = 4096
	payload := bytes.Repeat([]byte{0x71}, block)
	for _, tc := range []struct {
		name                  string
		stalls                int32
		ceiling               int64
		metadata, bodies      int32
		changed, ordinary, ok bool
		cause                 error
	}{
		{"transient", 1, 2 * block, 2, 2, false, false, true, nil},
		{"concurrent stream", 1, 2 * block, 2, 2, false, false, true, nil},
		{"persistent", 2, 2 * block, 2, 2, false, false, false, ErrSignedBlockReadTimeout},
		{"budget refused", 1, block, 1, 1, false, false, false, ErrBudget},
		{"identity changed", 1, 2 * block, 2, 1, true, false, false, ErrBusy},
		{"ordinary read unchanged", 1, 2 * block, 1, 1, false, true, false, ErrSignedBlockReadTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := newLocalLoopbackCloud()
			mock.signedReads = true
			full := root + "/" + key
			mock.data[full] = payload
			mock.ids[full] = 101
			mock.dirs[path.Dir(full)] = 100
			var metadata, mutations atomic.Int32
			var body signedBodyStall
			heldPeer := make(chan string, 1)
			release := make(chan struct{})
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					mutations.Add(1)
					http.Error(w, "GET only", 405)
					return
				}
				if r.URL.Path == "/signed/202" {
					heldPeer <- r.RemoteAddr
					_, _ = w.Write(payload[:block/2])
					w.(http.Flusher).Flush()
					select {
					case <-release:
						_, _ = w.Write(payload[block/2:])
					case <-r.Context().Done():
					}
					return
				}
				if r.URL.Path == "/files" {
					n := metadata.Add(1)
					if tc.changed && n == 2 {
						mock.mu.Lock()
						mock.ids[full] = 102
						mock.mu.Unlock()
					}
				}
				if !body.handle(t, w, r, payload, tc.stalls, tc.ok) {
					mock.ServeHTTP(w, r)
				}
			}))
			srv.EnableHTTP2 = true
			srv.StartTLS()
			defer srv.Close()
			roots := x509.NewCertPool()
			roots.AddCert(srv.Certificate())
			original := http.DefaultTransport
			tr := original.(*http.Transport).Clone()
			tr.Proxy = nil
			tr.ForceAttemptHTTP2 = true
			tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "example.com"}
			tr.DialContext = func(ctx context.Context, network, endpoint string) (net.Conn, error) {
				if endpoint != "apigw.sberdisk.ru:443" && endpoint != "download.sberdisk.ru:443" {
					return nil, errors.New("test refuses external network")
				}
				return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, srv.Listener.Addr().String())
			}
			http.DefaultTransport = tr
			client, err := sdk.NewReadOnly(noNetworkSource{})
			http.DefaultTransport = original
			if err != nil {
				t.Fatal(err)
			}
			adapter, err := NewSberDiskAdapter(client, nil, root, block, block)
			if err != nil {
				t.Fatal(err)
			}
			adapter.blockDownloadTimeout = 500 * time.Millisecond
			ledger, err := NewTransferBudget(adapter, t.TempDir(), root, tc.ceiling, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			var held sdk.DownloadResponse
			var activePeer string
			if tc.name == "concurrent stream" {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				held, err = client.DownloadURL(ctx, "https://download.sberdisk.ru/signed/202", 0)
				if err != nil {
					t.Fatal("open concurrent signed stream", err)
				}
				defer held.Body.Close()
				activePeer = <-heldPeer
			}
			var got []byte
			if tc.ordinary {
				got, err = ReadImmutableBlock(t.Context(), ledger, key)
			} else {
				got, err = ReadReviewedChunk(t.Context(), ledger, key, ObjectIdentity{ID: 101, Size: block})
			}
			if activePeer != "" {
				body.mu.Lock()
				firstPeer := body.failedPeer
				body.mu.Unlock()
				if firstPeer != activePeer {
					t.Fatal("the stalled request did not share the active HTTP/2 connection")
				}
				close(release)
				other, e := io.ReadAll(held.Body)
				if e != nil || !bytes.Equal(other, payload) {
					t.Fatal("concurrent signed stream was interrupted", e)
				}
			}
			if tc.ok {
				if err != nil || !bytes.Equal(got, payload) {
					t.Fatal("complete review did not recover", err)
				}
			} else if got != nil || !errors.Is(err, tc.cause) || !errors.Is(err, ErrSignedBlockReadTimeout) || BlockReadFailurePhase(err) != "download_body" {
				t.Fatal("failed review accepted partial bytes or lost cause", err)
			}
			stats := ledger.Stats()
			if mutations.Load() != 0 || metadata.Load() != tc.metadata || body.attempts.Load() != tc.bodies ||
				stats.AttemptedOps != uint64(tc.metadata) || stats.ReservedBytes != int64(tc.metadata)*block {
				t.Fatalf("unreviewed dispatch or accounting: metadata=%d bodies=%d mutations=%d ledger=%+v", metadata.Load(), body.attempts.Load(), mutations.Load(), stats)
			}
		})
	}
}
