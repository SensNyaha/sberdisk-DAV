package sberdisk

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Regression for a real v147 1 GiB failure:
// stage=session cause=unexpected_eof phase=response_headers connection=reused.
// Creating a new upload session must not attach to an older idle keep-alive
// upload connection. Multipart can still reuse its just-established socket.
func TestUploadSessionEvictsIdleConnectionBeforeNonIdempotentPOST(t *testing.T) {
	var connections, sessions, multiparts atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method: %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Errorf("read request: %v", err)
			return
		}
		switch r.URL.Path {
		case "/upload/multisessions":
			sessions.Add(1)
		case "/upload/file/fixture-session":
			multiparts.Add(1)
		default:
			t.Errorf("unexpected route: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.StartTLS()
	defer server.Close()

	client, err := New(fakeSource{c: Credentials{Authorization: "fixture-not-a-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	transport := client.uploadHTTPClient.Transport.(*http.Transport)
	defer transport.CloseIdleConnections()
	transport.Proxy = nil
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "example.com"}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "upload.sberdisk.ru:443" {
			return nil, net.UnknownNetworkError("unexpected destination")
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	writer := &SandboxWriter{c: client}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	run := func(stage, route string) {
		t.Helper()
		response, err := writer.sendUpload(ctx, stage, route,
			"application/json", strings.NewReader("{}"), 2)
		if err != nil {
			t.Fatalf("%s POST: %v", stage, err)
		}
		_, readErr := io.Copy(io.Discard, response.Body)
		closeErr := response.Body.Close()
		if readErr != nil || closeErr != nil || response.StatusCode != http.StatusOK ||
			response.TLS == nil || len(response.TLS.VerifiedChains) == 0 {
			t.Fatalf("response not a complete verified-TLS success: status=%d read=%v close=%v",
				response.StatusCode, readErr, closeErr)
		}
	}
	run("session", "/upload/multisessions")
	run("session", "/upload/multisessions")
	if sessions.Load() != 2 || connections.Load() != 2 {
		t.Fatalf("second non-idempotent session reused idle connection: connections=%d sessions=%d",
			connections.Load(), sessions.Load())
	}
	run("multipart", "/upload/file/fixture-session")
	if multiparts.Load() != 1 || connections.Load() != 2 {
		t.Fatalf("multipart did not use normal keep-alive pool: connections=%d multiparts=%d",
			connections.Load(), multiparts.Load())
	}
}
