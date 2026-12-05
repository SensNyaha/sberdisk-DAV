package sberdisk

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// UploadTransportError retains only a fixed stage and error category. It
// deliberately does not wrap the raw transport error, which can contain a
// session URL, signed query or private hostname. It never authorizes a retry.
type UploadTransportError struct {
	Stage        string
	Kind         string
	requestPhase uint32
	connection   uint32
	tlsALPN      uint32
	started      bool
	elapsed      time.Duration
	startBudget  time.Duration
	withDeadline bool
}

// MultipartSourceProgress reports bytes read by the file producer. The
// counter is local and does not prove delivery or establish a remote outcome.
type MultipartSourceProgress struct {
	ReadBytes, ExpectedBytes int64
	cause                    string
	httpStatus               int
	transportFailed          bool
	readingAtFailure         bool
	sinceSourceProgress      time.Duration
	observedSourceProgress   bool
}

// SourceFailure describes an input read failure in fixed terms. An empty
// cause means the producer did not observe a failing read before it stopped.
func (e *MultipartSourceProgress) SourceFailure() (cause string, status int) {
	return e.cause, e.httpStatus
}

// ReadingAtTransportFailure reports whether the producer was inside a
// source Read when the transport returned an error, before any local
// cancellation. It does not identify the cause of the transport failure.
func (e *MultipartSourceProgress) ReadingAtTransportFailure() (reading, observed bool) {
	return e.readingAtFailure, e.transportFailed
}

// SourceProgressAge reports time since the last local read returned bytes
// before the transport failure. It does not measure provider receipt.
func (e *MultipartSourceProgress) SourceProgressAge() (time.Duration, bool) {
	return e.sinceSourceProgress, e.observedSourceProgress
}

func (e *MultipartSourceProgress) Error() string {
	summary := fmt.Sprintf("sberdisk multipart source: read_bytes=%d expected_bytes=%d", e.ReadBytes, e.ExpectedBytes)
	if e.cause != "" {
		summary += " cause=" + e.cause
	}
	if e.httpStatus != 0 {
		summary += fmt.Sprintf(" http=%d", e.httpStatus)
	}
	if reading, observed := e.ReadingAtTransportFailure(); observed {
		summary += fmt.Sprintf(" reading_at_failure=%t", reading)
	}
	if age, observed := e.SourceProgressAge(); observed {
		summary += fmt.Sprintf(" source_progress_age_ms=%d", age.Milliseconds())
	}
	return summary
}

type multipartSourceReader struct {
	reader       io.Reader
	started      time.Time
	read         int64
	readErr      error
	reading      atomic.Bool
	lastProgress atomic.Int64 // monotonic elapsed nanoseconds plus one
}

type multipartSourceCancelKey struct{}

// WithMultipartSourceCancel supplies the cancel function for a dedicated
// upload source, such as a context-aware read-ahead producer. If writing the
// multipart request fails, the writer cancels that source before joining the
// producer. The upload context and the durable pending decision survive.
func WithMultipartSourceCancel(ctx context.Context, cancel context.CancelFunc) context.Context {
	return context.WithValue(ctx, multipartSourceCancelKey{}, cancel)
}

func (r *multipartSourceReader) Read(p []byte) (int, error) {
	r.reading.Store(true)
	n, err := r.reader.Read(p)
	if n > 0 {
		r.lastProgress.Store(int64(time.Since(r.started)) + 1)
	}
	r.reading.Store(false)
	r.read += int64(n)
	r.readErr = err
	return n, err
}

func (r *multipartSourceReader) progress(size int64) *MultipartSourceProgress {
	p := &MultipartSourceProgress{ReadBytes: r.read, ExpectedBytes: size}
	if r.read >= size || r.readErr == nil {
		return p
	}
	var api *APIError
	if errors.As(r.readErr, &api) && api.StatusCode >= 100 && api.StatusCode <= 599 {
		p.cause, p.httpStatus = "http", api.StatusCode
	} else if p.cause = TransportFailureKind(r.readErr); p.cause == "transport" {
		p.cause = "read"
	}
	return p
}

const (
	uploadGettingConnection uint32 = iota + 1
	uploadTLSHandshake
	uploadWritingRequest
	uploadAwaitingHeaders
	uploadResponseStarted
)

const (
	uploadNewConnection uint32 = iota + 1
	uploadReusedConnection
)

const (
	uploadALPNNone uint32 = iota + 1
	uploadALPNHTTP1
	uploadALPNHTTP2
	uploadALPNOther
)

func uploadConnectionALPN(conn net.Conn) uint32 {
	tlsConn, ok := conn.(interface{ ConnectionState() tls.ConnectionState })
	if !ok {
		return 0
	}
	switch tlsConn.ConnectionState().NegotiatedProtocol {
	case "":
		return uploadALPNNone
	case "http/1.1":
		return uploadALPNHTTP1
	case "h2":
		return uploadALPNHTTP2
	default:
		return uploadALPNOther
	}
}

func retryUploadDial(dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		// Reserve part of the connection deadline for the retry. The
		// transport receives a socket only after this hook returns.
		const budget = 30 * time.Second
		ctx, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		first, cancelFirst := context.WithTimeout(ctx, budget/2)
		conn, err := dial(first, network, address)
		cancelFirst()
		var failure *net.OpError
		var dns *net.DNSError
		if conn != nil || !errors.As(err, &failure) || failure.Op != "dial" ||
			(errors.As(err, &dns) && dns.IsNotFound) || ctx.Err() != nil {
			return conn, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		return dial(ctx, network, address)
	}
}

func enableUploadTLSRetry(transport *http.Transport) {
	if transport.DialTLSContext != nil || transport.DialTLS != nil || transport.DialContext == nil ||
		transport.TLSHandshakeTimeout <= 0 {
		return
	}
	if transport.Proxy != nil {
		target, _ := url.Parse(UploadAPIEndpoint)
		proxy, err := transport.Proxy(&http.Request{URL: target})
		if err != nil || proxy != nil {
			return // HTTP CONNECT and HTTPS proxies keep the standard dial path.
		}
	}
	transport.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		// Both attempts share a deadline, and HTTP only sees a connection
		// after TLS succeeds. The dialer never has access to a POST body.
		ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
		defer cancel()
		conn, retry, err := dialUploadTLS(ctx, transport, network, address)
		if retry && ctx.Err() == nil {
			conn, _, err = dialUploadTLS(ctx, transport, network, address)
		}
		return conn, err
	}
}

func dialUploadTLS(ctx context.Context, transport *http.Transport, network, address string) (net.Conn, bool, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, false, err
	}
	raw, err := transport.DialContext(ctx, network, address)
	if err != nil {
		return nil, false, err
	}
	config := &tls.Config{}
	if transport.TLSClientConfig != nil {
		// net/http initializes ALPN before calling the dial hook.
		config = transport.TLSClientConfig.Clone()
	}
	if config.ServerName == "" {
		config.ServerName = host
	}
	conn := tls.Client(raw, config)
	handshake, cancel := context.WithTimeout(ctx, transport.TLSHandshakeTimeout)
	defer cancel()
	trace := httptrace.ContextClientTrace(ctx)
	if trace != nil && trace.TLSHandshakeStart != nil {
		trace.TLSHandshakeStart()
	}
	err = conn.HandshakeContext(handshake)
	if err != nil {
		raw.Close()
		if trace != nil && trace.TLSHandshakeDone != nil {
			trace.TLSHandshakeDone(tls.ConnectionState{}, err)
		}
		retry := errors.Is(err, context.DeadlineExceeded) && handshake.Err() == context.DeadlineExceeded ||
			errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		return nil, retry, err
	}
	// net/http reports handshake completion after taking the verified
	// connection, including the negotiated protocol and verified chain.
	return conn, false, nil
}

// RequestPhase reports the furthest observed transport milestone. It is
// diagnostic only. A milestone cannot establish the remote outcome.
func (e *UploadTransportError) RequestPhase() string {
	switch e.requestPhase {
	case uploadGettingConnection:
		return "connection"
	case uploadTLSHandshake:
		return "tls_handshake"
	case uploadWritingRequest:
		return "request_write"
	case uploadAwaitingHeaders:
		return "response_headers"
	case uploadResponseStarted:
		return "response_started"
	default:
		return ""
	}
}

// ConnectionReuse reports whether the last acquired connection was reused.
func (e *UploadTransportError) ConnectionReuse() string {
	switch e.connection {
	case uploadNewConnection:
		return "new"
	case uploadReusedConnection:
		return "reused"
	default:
		return ""
	}
}

// TLSALPN reports a fixed diagnostic label for the last observed connection.
// An empty result means the transport did not expose a TLS connection.
func (e *UploadTransportError) TLSALPN() string {
	switch e.tlsALPN {
	case uploadALPNNone:
		return "none"
	case uploadALPNHTTP1:
		return "http1"
	case uploadALPNHTTP2:
		return "h2"
	case uploadALPNOther:
		return "other"
	default:
		return ""
	}
}

// UploadProtocolError identifies a failed response, source or receipt check
// without retaining response values. An acknowledged session remains quarantined.
type UploadProtocolError struct{ Stage, Kind string }

func (e *UploadProtocolError) Error() string {
	return fmt.Sprintf("sberdisk upload validation: stage=%s kind=%s", e.Stage, e.Kind)
}

func (e *UploadTransportError) Error() string {
	suffix := ""
	if phase := e.RequestPhase(); phase != "" {
		suffix = " phase=" + phase
	}
	if connection := e.ConnectionReuse(); connection != "" {
		suffix += " connection=" + connection
	}
	if alpn := e.TLSALPN(); alpn != "" {
		suffix += " tls_alpn=" + alpn
	}
	if elapsed, ok := e.RequestElapsed(); ok {
		suffix += fmt.Sprintf(" request_elapsed_ms=%d", elapsed.Milliseconds())
	}
	if budget, ok := e.StartDeadlineBudget(); ok {
		suffix += fmt.Sprintf(" request_start_budget_ms=%d", budget.Milliseconds())
	}
	return fmt.Sprintf("sberdisk upload transport: stage=%s kind=%s%s", e.Stage, e.Kind, suffix)
}

// RequestElapsed reports the duration of this POST transport attempt.
func (e *UploadTransportError) RequestElapsed() (time.Duration, bool) {
	return e.elapsed, e.started
}

// StartDeadlineBudget reports the caller's remaining deadline when the
// transport attempt began. No caller deadline means no observation.
func (e *UploadTransportError) StartDeadlineBudget() (time.Duration, bool) {
	return e.startBudget, e.withDeadline
}

func safeUploadTransportError(stage string, err error) *UploadTransportError {
	return &UploadTransportError{Stage: stage, Kind: TransportFailureKind(err)}
}

func (w *SandboxWriter) sendUpload(ctx context.Context, stage, route, contentType string, body io.Reader, knownLength ...int64) (*http.Response, error) {
	var observed, connection, alpn atomic.Uint32
	note := func(next uint32) {
		for previous := observed.Load(); next > previous; previous = observed.Load() {
			if observed.CompareAndSwap(previous, next) {
				return
			}
		}
	}
	// The upload-session POST is not idempotent. Evict idle upload
	// connections *before* dispatching it: an older keep-alive connection
	// can be closed by the provider while response headers are awaited.
	// Never retry a session POST after any uncertain response; the
	// durable quarantine marker remains the only safe fallback.
	if stage == "session" && w.c != nil && w.c.uploadHTTPClient != nil {
		w.c.uploadHTTPClient.CloseIdleConnections()
	}
	traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn:           func(string) { note(uploadGettingConnection) },
		TLSHandshakeStart: func() { note(uploadTLSHandshake) },
		GotConn: func(info httptrace.GotConnInfo) {
			alpn.Store(uploadConnectionALPN(info.Conn))
			if info.Reused {
				connection.Store(uploadReusedConnection)
			} else {
				connection.Store(uploadNewConnection)
			}
			note(uploadWritingRequest)
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				note(uploadAwaitingHeaders)
			}
		},
		GotFirstResponseByte: func() { note(uploadResponseStarted) },
	})
	started := time.Now()
	deadline, bounded := ctx.Deadline()
	res, err := w.send(traced, w.c.uploadEndpoint, route, contentType, body, knownLength...)
	if err == nil {
		return res, nil
	}
	failure := safeUploadTransportError(stage, err)
	failure.requestPhase = observed.Load()
	failure.connection = connection.Load()
	failure.tlsALPN = alpn.Load()
	failure.started = true
	failure.elapsed = time.Since(started)
	if bounded {
		failure.startBudget = max(0, deadline.Sub(started))
		failure.withDeadline = true
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, errors.Join(failure, ctxErr)
	}
	return nil, failure
}

// TransportFailureKind exposes a fixed safe category for GET/download
// failures too. It does not format, retain or unwrap private cause text.
// "transport" means that no more specific category was established.
func TransportFailureKind(err error) string {
	kind := "transport"
	var unknown x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	var verification *tls.CertificateVerificationError
	var dns *net.DNSError
	var network net.Error
	var operation *net.OpError
	switch {
	case errors.Is(err, context.Canceled):
		kind = "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		kind = "deadline"
	case errors.Is(err, ErrInvalidPagination):
		kind = "pagination"
	case errors.As(err, &unknown):
		kind = "tls_unknown_authority"
	case errors.As(err, &hostname):
		kind = "tls_hostname"
	case errors.As(err, &invalid):
		kind = "tls_certificate"
	case errors.As(err, &verification):
		kind = "tls_verification"
	case errors.As(err, &dns):
		kind = "dns"
	case errors.As(err, &network) && network.Timeout():
		kind = "timeout"
	case errors.Is(err, syscall.ECONNRESET):
		kind = "connection_reset"
	case errors.Is(err, syscall.ECONNABORTED):
		kind = "connection_aborted"
	case errors.Is(err, syscall.ECONNREFUSED):
		kind = "connection_refused"
	case errors.Is(err, syscall.EHOSTUNREACH):
		kind = "host_unreachable"
	case errors.Is(err, syscall.ENETUNREACH):
		kind = "network_unreachable"
	case errors.Is(err, syscall.EPIPE), errors.Is(err, net.ErrClosed):
		kind = "connection_closed"
	case errors.As(err, &operation) && operation.Op == "dial":
		kind = "dial"
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		kind = "unexpected_eof"
	}
	return kind
}

// TransportFailureFamily returns a fixed, privacy-safe layer for transport
// failures whose specific cause is not recognized by TransportFailureKind.
// It inspects only Go error types; it never formats error text or reports
// package paths, hosts, URLs, syscall values, or response contents.
func TransportFailureFamily(err error) string {
	var visit func(error, int) string
	visit = func(current error, depth int) string {
		if current == nil || depth >= 16 {
			return "other"
		}
		var operation *net.OpError
		if errors.As(current, &operation) {
			return "network"
		}
		var syscallError *os.SyscallError
		if errors.As(current, &syscallError) {
			return "syscall"
		}
		typ := reflect.TypeOf(current)
		for typ != nil && typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ != nil {
			pkg, name := typ.PkgPath(), typ.Name()
			switch {
			case strings.Contains(strings.ToLower(name), "http2") ||
				strings.Contains(pkg, "/http2") || strings.HasSuffix(pkg, ".http2"):
				return "http2"
			case pkg == "crypto/tls" || strings.HasPrefix(pkg, "crypto/x509"):
				return "tls"
			case pkg == "net/http":
				return "http"
			case pkg == "syscall" || pkg == "os":
				return "syscall"
			}
		}
		if many, ok := current.(interface{ Unwrap() []error }); ok {
			for _, child := range many.Unwrap() {
				if family := visit(child, depth+1); family != "other" {
					return family
				}
			}
			return "other"
		}
		if one := errors.Unwrap(current); one != nil {
			return visit(one, depth+1)
		}
		return "other"
	}
	return visit(err, 0)
}

// UploadProbe is a read-only transport observation. A 405 on the known
// session route is not proof of mutation permission or session creation.
type UploadProbe struct {
	StatusCode  int
	Protocol    string
	TLSVerified bool
}

// ProbeUpload performs exactly one GET against the pinned upload-session
// route. It shares the upload client's TLS/proxy/protocol behavior, rejects
// redirects and is bounded independently of long upload response timeouts.
func (c *Client) ProbeUpload(ctx context.Context) (UploadProbe, error) {
	if c.uploadEndpoint != UploadAPIEndpoint {
		return UploadProbe{}, ErrWriteContractUnverified
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	creds, err := c.source.Credentials(ctx)
	if err != nil {
		return UploadProbe{}, errors.New("upload probe credentials unavailable")
	}
	if creds.Authorization == "" {
		return UploadProbe{}, errors.New("upload probe authorization missing")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, UploadAPIEndpoint+"/upload/multisessions", nil)
	if err != nil {
		return UploadProbe{}, errors.New("upload probe request invalid")
	}
	req.AddCookie(&http.Cookie{Name: "Authorization", Value: creds.Authorization})
	if creds.APISession != "" {
		req.AddCookie(&http.Cookie{Name: "api_session", Value: creds.APISession})
	}
	req.Header.Set("Origin", "https://files.sberdisk.ru")
	req.Header.Set("Referer", "https://files.sberdisk.ru/")
	req.Header.Set("Platform", "web")
	req.Header.Set("Language", "ru")
	res, err := c.uploadHTTPClient.Do(req)
	if err != nil {
		return UploadProbe{}, safeUploadTransportError("probe", err)
	}
	defer res.Body.Close()
	return UploadProbe{StatusCode: res.StatusCode, Protocol: res.Proto,
		TLSVerified: res.TLS != nil && len(res.TLS.VerifiedChains) != 0}, nil
}
