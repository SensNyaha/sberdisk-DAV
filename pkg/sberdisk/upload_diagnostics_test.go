package sberdisk

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestV112UploadTransportClassificationNeverWrapsPrivateCause(t *testing.T) {
	cases := []struct {
		cause error
		kind  string
	}{
		{context.DeadlineExceeded, "deadline"},
		{context.Canceled, "cancelled"},
		{&net.DNSError{Name: "private-host", Err: "private-dns-reply"}, "dns"},
		{&net.OpError{Op: "dial", Err: errors.New("private-connect-details")}, "dial"},
		{syscall.ECONNABORTED, "connection_aborted"},
		{syscall.ECONNREFUSED, "connection_refused"},
		{syscall.EHOSTUNREACH, "host_unreachable"},
		{syscall.ENETUNREACH, "network_unreachable"},
		{syscall.EPIPE, "connection_closed"},
		{net.ErrClosed, "connection_closed"},
		{x509.UnknownAuthorityError{}, "tls_unknown_authority"},
		{x509.HostnameError{Host: "private-host"}, "tls_hostname"},
		{io.ErrUnexpectedEOF, "unexpected_eof"},
		{errors.New("private-transport-details"), "transport"},
	}
	for _, tc := range cases {
		original := &url.Error{Op: "Post", URL: "https://private-host/upload/file/private-session?token=private-token", Err: tc.cause}
		got := safeUploadTransportError("session", original)
		if got.Kind != tc.kind || got.Stage != "session" {
			t.Fatalf("unexpected safe category: %+v", got)
		}
		if strings.Contains(got.Error(), "private") {
			t.Fatal("private cause leaked")
		}
		var raw *url.Error
		if errors.As(got, &raw) {
			t.Fatal("private URL is reachable through the error chain")
		}
	}
}

func TestTransportFailureFamilyUsesFixedTypesAndUnwrapsJoinedErrors(t *testing.T) {
	private := errors.New("private-host signed-url secret")
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"network", &net.OpError{Op: "read", Net: "tcp", Err: private}, "network"},
		{"wrapped network", fmt.Errorf("private wrapper: %w", errors.Join(private, &net.OpError{Op: "write", Net: "tcp", Err: private})), "network"},
		{"syscall", &os.SyscallError{Syscall: "private-op", Err: private}, "syscall"},
		{"tls", x509.UnknownAuthorityError{Cert: &x509.Certificate{DNSNames: []string{"private-host"}}}, "tls"},
		{"unknown", private, "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := TransportFailureFamily(tc.err); got != tc.want {
				t.Fatalf("family=%q, want %q", got, tc.want)
			}
		})
	}
}

type fixtureHTTP2StreamFailure struct{ detail string }

func (e fixtureHTTP2StreamFailure) Error() string { return e.detail }

func TestTransportFailureFamilyRecognizesHTTP2TypeWithoutFormattingIt(t *testing.T) {
	err := fmt.Errorf("private transport wrapper: %w", fixtureHTTP2StreamFailure{detail: "private stream URL"})
	if got := TransportFailureFamily(err); got != "http2" {
		t.Fatalf("family=%q, want http2", got)
	}
}

type diagnosticALPNConn struct {
	net.Conn
	protocol string
}

func (c diagnosticALPNConn) ConnectionState() tls.ConnectionState {
	return tls.ConnectionState{NegotiatedProtocol: c.protocol}
}

func TestUploadTransportALPNLabelsAreFixed(t *testing.T) {
	for protocol, label := range map[string]string{
		"": "none", "h2": "h2", "http/1.1": "http1", "fixture-private-protocol": "other",
	} {
		failure := &UploadTransportError{tlsALPN: uploadConnectionALPN(diagnosticALPNConn{protocol: protocol})}
		if failure.TLSALPN() != label || strings.Contains(failure.Error(), "fixture-private") {
			t.Fatal("unexpected ALPN diagnostic", failure)
		}
	}
}

type multipartFailureReader struct {
	ctx     context.Context
	entered <-chan struct{}
	err     error
}

func (r multipartFailureReader) Read([]byte) (int, error) {
	select {
	case <-r.entered:
		return 0, r.err
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	}
}

func TestMultipartSourceProgressDistinguishesInputErrorFromLostResponse(t *testing.T) {
	const size = 128 << 10
	const prefix = size / 2
	const file = safeConcurrentTestRoot + "/private-progress.bin"
	const sessionID = "privateMultipartSession777"
	privateSourceError := &url.Error{Op: "Get", URL: "https://private-host/block?signature=private-signature",
		Err: &APIError{Operation: "signed download", StatusCode: http.StatusBadGateway}}
	for _, tc := range []struct {
		name   string
		fill   string
		read   int64
		cause  string
		status int
	}{
		{"source GET fails", "a", prefix, "http", http.StatusBadGateway},
		{"peer drops response", "b", size, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			entered := make(chan struct{})
			var source io.Reader = strings.NewReader(strings.Repeat(tc.fill, int(tc.read)))
			if tc.read < size {
				// Fail the source after the receiver has observed the request.
				// The transport can otherwise surface the error before the
				// server schedules its handler, even though no replay occurred.
				source = io.MultiReader(source, multipartFailureReader{ctx, entered, privateSourceError})
			}
			var sessions, posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/files":
					emptyRemoteList(w)
				case "/upload/multisessions":
					sessions.Add(1)
					var req struct {
						Files []UploadFileSpec `json:"files"`
					}
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Files) != 1 {
						t.Error("invalid session fixture", err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					item := req.Files[0]
					fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":%q,"size":%d,"filePath":%q,"fileId":"77"}]}`,
						item.ID, sessionID, item.Size, item.FilePath)
				case "/upload/file/" + sessionID:
					if posts.Add(1) == 1 {
						close(entered)
					}
					_, copyErr := io.Copy(io.Discard, r.Body)
					if (copyErr != nil) != (tc.read < size) {
						t.Errorf("fixture request-body outcome: %v", copyErr)
					}
					conn, _, err := w.(http.Hijacker).Hijack()
					if err == nil {
						_ = conn.Close()
					}
				default:
					t.Error("unexpected fixture route")
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			dir := t.TempDir()
			writer := persistentMockWriter(t, server.URL, dir)
			const mime = "application/octet-stream"
			_, err := writer.Upload(ctx, file, mime, size, source)
			var transport *UploadTransportError
			var progress *MultipartSourceProgress
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &transport) ||
				transport.Stage != "multipart" || !errors.As(err, &progress) {
				t.Fatalf("missing multipart diagnostic: %v", err)
			}
			cause, status := progress.SourceFailure()
			if progress.ReadBytes != tc.read || progress.ExpectedBytes != size || cause != tc.cause || status != tc.status {
				t.Fatalf("source progress differs: %v", progress)
			}
			var raw *url.Error
			var rawAPI *APIError
			if strings.Contains(err.Error(), "private") || errors.As(err, &raw) || errors.As(err, &rawAPI) {
				t.Fatal("private read or transport details escaped")
			}
			pending, err := ReadSandboxPendingUpload(safeConcurrentTestRoot, dir, file)
			if err != nil || pending.ExpectedSize != size || (pending.SourceSHA256 != "") != (tc.read == size) {
				t.Fatal("unexpected pending reservation or source digest", err)
			}
			reopened := persistentMockWriter(t, server.URL, dir)
			_, err = reopened.Upload(ctx, file, mime, size, forbiddenInputReader{})
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || sessions.Load() != 1 || posts.Load() != 1 {
				t.Fatalf("multipart attempt was replayed: sessions=%d posts=%d err=%v", sessions.Load(), posts.Load(), err)
			}
		})
	}
}

func TestUploadDialRetriesBeforeSessionAndNeverReplaysAmbiguousPOST(t *testing.T) {
	var dials, posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/files":
			emptyRemoteList(w)
		case r.Method == http.MethodPost && r.URL.Path == "/upload/multisessions":
			posts.Add(1)
			w.WriteHeader(http.StatusBadGateway)
		default:
			t.Error("unexpected provider request")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writer := offlineUploadWriter(t, server.URL)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	defer transport.CloseIdleConnections()
	defaultDial := transport.DialContext
	var firstDeadline time.Time
	transport.DialContext = retryUploadDial(func(ctx context.Context, network, address string) (net.Conn, error) {
		deadline, bounded := ctx.Deadline()
		if !bounded {
			t.Error("upload dial lacked a deadline")
		}
		if dials.Add(1) == 1 {
			firstDeadline = deadline
			return nil, &net.OpError{Op: "dial", Net: network, Err: context.DeadlineExceeded}
		}
		if gap := deadline.Sub(firstDeadline); gap < 10*time.Second || gap > 20*time.Second {
			t.Errorf("first dial consumed the retry window, deadline gap = %v", gap)
		}
		return defaultDial(ctx, network, address)
	})
	writer.c.uploadHTTPClient.Transport = transport
	file := safeConcurrentTestRoot + "/connection-failure.bin"
	_, err := writer.Upload(t.Context(), file, "application/octet-stream", 4, strings.NewReader("test"))
	if !IsStatus(err, http.StatusBadGateway) || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("expected one ambiguous response after successful connection retry, got %v", err)
	}
	_, err = writer.Upload(t.Context(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || dials.Load() != 2 || posts.Load() != 1 {
		t.Fatalf("dispatch counts differ: dials=%d posts=%d err=%v", dials.Load(), posts.Load(), err)
	}
}

func TestUploadPOSTUsesFreshVerifiedTLSConnection(t *testing.T) {
	var dials, posts atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Error("unexpected method")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "data" {
			t.Error("unexpected upload body", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		posts.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client, err := New(fakeSource{c: Credentials{Authorization: "fixture-no-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	transport := client.uploadHTTPClient.Transport.(*http.Transport)
	defer transport.CloseIdleConnections()
	if !transport.DisableKeepAlives {
		t.Fatal("nonrepeatable upload POST must never reuse an idle TLS connection")
	}
	if client.httpClient.Transport.(*http.Transport).DisableKeepAlives {
		t.Fatal("read-only metadata GET keepalive was unnecessarily disabled")
	}
	transport.Proxy = nil
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, ServerName: "example.com"}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "upload.sberdisk.ru:443" {
			return nil, errors.New("test refuses external destination")
		}
		dials.Add(1)
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	writer := &SandboxWriter{c: client}
	for _, route := range []struct{ stage, path string }{
		{"session", "/upload/multisessions"},
		{"multipart", "/upload/file/fixture-session"},
	} {
		response, err := writer.sendUpload(t.Context(), route.stage, route.path, "application/octet-stream", strings.NewReader("data"), 4)
		if err != nil {
			t.Fatal("new verified TLS upload connection failed", err)
		}
		if response.StatusCode != http.StatusOK || response.TLS == nil || len(response.TLS.VerifiedChains) == 0 {
			response.Body.Close()
			t.Fatal("upload response lacks verified HTTPS chain")
		}
		if err = response.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if got := dials.Load(); got != 2 || posts.Load() != 2 {
		t.Fatalf("upload POST transport reused an idle connection: dial=%d POST=%d", got, posts.Load())
	}
}

func TestUploadMultipartAllowsSlowVerifiedHandshake(t *testing.T) {
	var handshakes, sessions, uploads atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/upload/multisessions":
			sessions.Add(1)
			w.Header().Set("Connection", "close")
		case r.Method == http.MethodPost && r.URL.Path == "/upload/file/fixture-session":
			uploads.Add(1)
			got, err := io.ReadAll(r.Body)
			if err != nil || string(got) != "test" || r.ContentLength != 4 {
				t.Error("multipart request payload differs", err)
			}
		default:
			t.Error("unexpected upload request")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	server.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		if handshakes.Add(1) == 2 {
			timer := time.NewTimer(11 * time.Second)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-hello.Context().Done():
				return nil, hello.Context().Err()
			}
		}
		return nil, nil
	}}
	server.StartTLS()
	defer server.Close()

	client, err := New(fakeSource{c: Credentials{Authorization: "fixture-no-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	writer := &SandboxWriter{c: client}
	transport := client.uploadHTTPClient.Transport.(*http.Transport)
	defer transport.CloseIdleConnections()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "upload.sberdisk.ru:443" {
			return nil, errors.New("test refuses all other destinations")
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, ServerName: "example.com"}
	ctx, cancel := context.WithTimeout(t.Context(), 23*time.Second)
	defer cancel()
	res, err := writer.sendUpload(ctx, "session", "/upload/multisessions", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if err = res.Body.Close(); err != nil || res.StatusCode != http.StatusOK {
		t.Fatal("upload session response differs", err)
	}
	res, err = writer.sendUpload(ctx, "multipart", "/upload/file/fixture-session", "application/octet-stream", strings.NewReader("test"), 4)
	if err != nil {
		t.Fatal(err)
	}
	if err = res.Body.Close(); err != nil || res.StatusCode != http.StatusOK || res.TLS == nil || len(res.TLS.VerifiedChains) == 0 {
		t.Fatal("verified multipart response differs", err)
	}
	if handshakes.Load() != 2 || sessions.Load() != 1 || uploads.Load() != 1 {
		t.Fatalf("handshakes=%d sessions=%d multipart posts=%d", handshakes.Load(), sessions.Load(), uploads.Load())
	}
}

func TestUploadTLSConnectionRetryDispatchesAtMostOnePOST(t *testing.T) {
	for _, tc := range []struct {
		name, stage, route  string
		failures, wantDials int32
		interruptHandshake  bool
		trust               bool
		wantKind            string
	}{
		{"first timeout", "multipart", "/upload/file/fixture-session", 1, 2, false, true, ""},
		{"both time out", "multipart", "/upload/file/fixture-session", 2, 2, false, true, "deadline"},
		{"first truncated handshake", "session", "/upload/multisessions", 1, 2, true, true, ""},
		{"both handshakes truncated", "session", "/upload/multisessions", 2, 2, true, true, "unexpected_eof"},
		{"certificate fails verification", "session", "/upload/multisessions", 0, 1, false, false, "tls_unknown_authority"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var dials, posts atomic.Int32
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				posts.Add(1)
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != "data" || r.Method != http.MethodPost || r.URL.Path != tc.route {
					t.Error("unexpected dispatched upload request", err)
				}
				w.WriteHeader(http.StatusBadGateway)
			}))
			server.EnableHTTP2 = true
			server.StartTLS()
			defer server.Close()

			client, err := New(fakeSource{c: Credentials{Authorization: "fixture-no-secret"}})
			if err != nil {
				t.Fatal(err)
			}
			transport := client.uploadHTTPClient.Transport.(*http.Transport)
			defer transport.CloseIdleConnections()
			transport.Proxy = nil
			transport.TLSHandshakeTimeout = 400 * time.Millisecond
			roots := x509.NewCertPool()
			if tc.trust {
				roots.AddCert(server.Certificate())
			}
			transport.TLSClientConfig = &tls.Config{RootCAs: roots, ServerName: "example.com"}
			transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				if address != "upload.sberdisk.ru:443" {
					return nil, errors.New("test refuses all other destinations")
				}
				if dials.Add(1) > tc.failures {
					return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
				}
				client, peer := net.Pipe()
				go func() {
					defer peer.Close()
					if tc.interruptHandshake {
						var header [5]byte
						if _, err := io.ReadFull(peer, header[:]); err != nil {
							return
						}
						if _, err := io.CopyN(io.Discard, peer, int64(binary.BigEndian.Uint16(header[3:]))); err != nil {
							return
						}
						_, _ = peer.Write([]byte{22}) // TLS handshake record with a truncated header.
						return
					}
					_, _ = io.Copy(io.Discard, peer)
				}()
				return client, nil
			}
			enableUploadTLSRetry(transport)
			writer := &SandboxWriter{c: client}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			resp, err := writer.sendUpload(ctx, tc.stage, tc.route, "application/octet-stream", strings.NewReader("data"), 4)
			if tc.wantKind == "" {
				if err != nil {
					t.Fatal(err)
				}
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusBadGateway || resp.ProtoMajor != 2 || resp.TLS == nil ||
					len(resp.TLS.VerifiedChains) == 0 || posts.Load() != 1 {
					t.Fatalf("expected one verified HTTP/2 POST and its original 502, POSTs=%d", posts.Load())
				}
			} else {
				var failure *UploadTransportError
				if !errors.As(err, &failure) || failure.Kind != tc.wantKind || failure.RequestPhase() != "tls_handshake" || posts.Load() != 0 {
					t.Fatalf("expected pre-HTTP %s failure, POSTs=%d err=%v", tc.wantKind, posts.Load(), err)
				}
			}
			if dials.Load() != tc.wantDials {
				t.Fatalf("expected %d TCP dials, observed %d", tc.wantDials, dials.Load())
			}
		})
	}
}

func TestUploadTLSConnectionRetryLeavesProxyHandshakeToHTTPTransport(t *testing.T) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(*http.Request) (*url.URL, error) {
		return &url.URL{Scheme: "https", Host: "fixture.proxy.invalid"}, nil
	}
	enableUploadTLSRetry(transport)
	if transport.DialTLSContext != nil {
		t.Fatal("custom dialer must not intercept an HTTPS proxy")
	}
}

func TestV112SessionTransportFailureKeepsQuarantineAndSafeStage(t *testing.T) {
	var gets, posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { gets.Add(1); emptyRemoteList(w) }))
	defer srv.Close()
	writer := offlineUploadWriter(t, srv.URL)
	writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		posts.Add(1)
		return nil, &url.Error{Op: "Post", URL: "https://private-url/upload/session", Err: io.EOF}
	})
	file := safeConcurrentTestRoot + "/transport-diagnostic.bin"
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", 4, strings.NewReader("test"))
	var failure *UploadTransportError
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &failure) || failure.Stage != "session" || failure.Kind != "unexpected_eof" {
		t.Fatalf("lost safe diagnosis: %v", err)
	}
	if strings.Contains(err.Error(), "private") {
		t.Fatal("private transport URL leaked")
	}
	_, err = writer.Upload(context.Background(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || gets.Load() != 1 || posts.Load() != 1 {
		t.Fatal("diagnostics allowed replay")
	}
}

func TestUploadSessionTimeoutReportsObservedPhaseAndKeepsReservation(t *testing.T) {
	for _, tc := range []struct {
		name, phase, connection string
		warm, http2             bool
	}{
		{name: "tls_handshake", phase: "tls_handshake"},
		{name: "response_headers", phase: "response_headers", connection: "new"},
		{name: "response_headers_h2", phase: "response_headers", connection: "new", http2: true},
		{name: "fresh_response_eof_after_probe", phase: "response_headers", connection: "new", warm: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gets, posts, uploadDials atomic.Int32
			release := make(chan struct{})
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/files":
					gets.Add(1)
					emptyRemoteList(w)
				case r.Method == http.MethodGet && r.URL.Path == "/upload/multisessions" && tc.warm:
					w.WriteHeader(http.StatusMethodNotAllowed)
				case r.Method == http.MethodPost && r.URL.Path == "/upload/multisessions":
					if _, err := io.Copy(io.Discard, r.Body); err != nil {
						t.Error("request write did not finish", err)
					}
					posts.Add(1)
					if tc.warm {
						conn, _, err := w.(http.Hijacker).Hijack()
						if err != nil {
							t.Error("interrupt reused connection before headers", err)
							return
						}
						_ = conn.Close()
						return
					}
					select {
					case <-release:
					case <-r.Context().Done():
					}
				default:
					t.Error("unexpected provider request")
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			server.EnableHTTP2 = tc.http2
			server.StartTLS()
			defer server.Close()
			defer close(release)
			transport := server.Client().Transport.(*http.Transport).Clone()
			transport.Proxy = nil
			transport.TLSClientConfig.ServerName = "example.com"
			transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
			}
			defer transport.CloseIdleConnections()
			upload := transport.Clone()
			defer upload.CloseIdleConnections()
			upload.ResponseHeaderTimeout = 350 * time.Millisecond
			upload.TLSHandshakeTimeout = 350 * time.Millisecond
			dial := transport.DialContext
			upload.DialContext = func(ctx context.Context, network, target string) (net.Conn, error) {
				uploadDials.Add(1)
				if tc.phase == "response_headers" {
					return dial(ctx, network, target)
				}
				client, peer := net.Pipe()
				go func() {
					defer peer.Close()
					_, _ = io.Copy(io.Discard, peer)
				}()
				return client, nil
			}
			c, err := New(fakeSource{c: Credentials{Authorization: "fixture-private-cookie"}})
			if err != nil {
				t.Fatal(err)
			}
			c.httpClient.Transport = transport
			c.uploadHTTPClient.Transport = upload
			if tc.warm {
				probe, err := c.ProbeUpload(t.Context())
				if err != nil || probe.StatusCode != http.StatusMethodNotAllowed || !probe.TLSVerified {
					t.Fatal("verified connection warmup failed", err)
				}
			}
			dir := t.TempDir()
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			writer, err := NewSandboxWriterWithJournal(c, safeConcurrentTestRoot, dir)
			if err != nil {
				t.Fatal(err)
			}
			const file = safeConcurrentTestRoot + "/private-timeout-file.bin"
			_, err = writer.UploadOwned(t.Context(), file, "application/octet-stream", 4, forbiddenInputReader{})
			var failure *UploadTransportError
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &failure) ||
				failure.Stage != "session" || failure.RequestPhase() != tc.phase || failure.ConnectionReuse() != tc.connection {
				t.Fatalf("missing safe %s diagnostic: %v", tc.name, err)
			}
			if tc.connection != "" && !strings.Contains(err.Error(), "connection="+tc.connection) {
				t.Fatal("formatted diagnosis lacks connection reuse", err)
			}
			if tc.http2 && (failure.TLSALPN() != "h2" || !strings.Contains(err.Error(), "tls_alpn=h2")) {
				t.Fatal("verified HTTP/2 connection lacked a safe ALPN diagnostic", err)
			}
			if tc.connection == "" && failure.TLSALPN() != "" {
				t.Fatal("TLS protocol was reported before a connection was observed", err)
			}
			if tc.warm && failure.Kind != "unexpected_eof" {
				t.Fatal("missing response EOF classification", err)
			}
			var raw *url.Error
			if strings.Contains(err.Error(), "private") || errors.As(err, &raw) {
				t.Fatal("private transport details escaped")
			}
			pending, err := ReadSandboxPendingUpload(safeConcurrentTestRoot, dir, file)
			if err != nil || pending.Version != 2 || pending.ExpectedSize != 4 || pending.SourceSHA256 != "" {
				t.Fatal("session timeout changed the pending reservation", err)
			}
			fresh, err := NewSandboxWriterWithJournal(c, safeConcurrentTestRoot, dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = fresh.UploadOwned(t.Context(), file, "application/octet-stream", 4, forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatal("fresh writer ignored the pending reservation", err)
			}
			var wantPosts int32
			if tc.phase == "response_headers" {
				wantPosts = 1
			}
			wantDials := int32(1)
			if tc.warm {
				// The read-only probe used one verified connection. The
				// following non-idempotent session POST must create another.
				wantDials = 2
			}
			if gets.Load() != 1 || posts.Load() != wantPosts || uploadDials.Load() != wantDials {
				t.Fatalf("session attempt repeated or used a stale connection: GET=%d POST=%d dials=%d", gets.Load(), posts.Load(), uploadDials.Load())
			}
		})
	}
}

func TestV112UploadProbeIsSinglePinnedGETAndDoesNotFollowRedirect(t *testing.T) {
	c, err := New(fakeSource{c: Credentials{Authorization: "fixture-token", APISession: "fixture-session"}})
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != UploadAPIEndpoint+"/upload/multisessions" || r.Body != nil {
			t.Fatal("probe changed method, destination or body")
		}
		if r.Header.Get("Cookie") != "Authorization=fixture-token; api_session=fixture-session" {
			t.Fatal("missing scoped credentials")
		}
		if _, ok := r.Context().Deadline(); !ok {
			t.Fatal("probe is not bounded")
		}
		return &http.Response{StatusCode: 307, Proto: "HTTP/2.0", Header: http.Header{"Location": []string{"https://untrusted.invalid/"}}, Body: io.NopCloser(strings.NewReader("private-response-not-parsed")), TLS: &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{}}}}, nil
	})
	p, err := c.ProbeUpload(context.Background())
	if err != nil || calls != 1 || p.StatusCode != 307 || p.Protocol != "HTTP/2.0" || !p.TLSVerified {
		t.Fatalf("unexpected probe: %+v calls=%d err=%v", p, calls, err)
	}
	c.uploadEndpoint = "https://untrusted.invalid"
	if _, err := c.ProbeUpload(context.Background()); err == nil || calls != 1 {
		t.Fatal("probe forwarded credentials to untrusted host")
	}
}
