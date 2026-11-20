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
	"sync/atomic"
	"time"
)

// UploadTransportError retains only a fixed stage and error category. It
// deliberately does not wrap the raw transport error, which can contain a
// session URL, signed query or private hostname. It never authorizes a retry.
type UploadTransportError struct {
	Stage        string
	Kind         string
	requestPhase uint32
}

const (
	uploadGettingConnection uint32 = iota + 1
	uploadTLSHandshake
	uploadWritingRequest
	uploadAwaitingHeaders
	uploadResponseStarted
)

func retryUploadDial(dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		// Share the default dialer's 30-second budget across both attempts.
		// The transport receives this connection only after the hook returns.
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		conn, err := dial(ctx, network, address)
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

// UploadProtocolError identifies a failed response/source invariant without
// retaining response values. An acknowledged session remains quarantined.
type UploadProtocolError struct{ Stage, Kind string }

func (e *UploadProtocolError) Error() string {
	return fmt.Sprintf("sberdisk upload validation: stage=%s kind=%s", e.Stage, e.Kind)
}

func (e *UploadTransportError) Error() string {
	if phase := e.RequestPhase(); phase != "" {
		return fmt.Sprintf("sberdisk upload transport: stage=%s kind=%s phase=%s", e.Stage, e.Kind, phase)
	}
	return fmt.Sprintf("sberdisk upload transport: stage=%s kind=%s", e.Stage, e.Kind)
}

func safeUploadTransportError(stage string, err error) *UploadTransportError {
	return &UploadTransportError{Stage: stage, Kind: TransportFailureKind(err)}
}

func (w *SandboxWriter) sendUpload(ctx context.Context, stage, route, contentType string, body io.Reader, knownLength ...int64) (*http.Response, error) {
	var observed atomic.Uint32
	note := func(next uint32) {
		for previous := observed.Load(); next > previous; previous = observed.Load() {
			if observed.CompareAndSwap(previous, next) {
				return
			}
		}
	}
	traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn:           func(string) { note(uploadGettingConnection) },
		TLSHandshakeStart: func() { note(uploadTLSHandshake) },
		GotConn:           func(httptrace.GotConnInfo) { note(uploadWritingRequest) },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				note(uploadAwaitingHeaders)
			}
		},
		GotFirstResponseByte: func() { note(uploadResponseStarted) },
	})
	res, err := w.send(traced, w.c.uploadEndpoint, route, contentType, body, knownLength...)
	if err == nil {
		return res, nil
	}
	failure := safeUploadTransportError(stage, err)
	failure.requestPhase = observed.Load()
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
	case errors.As(err, &operation) && operation.Op == "dial":
		kind = "dial"
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		kind = "unexpected_eof"
	}
	return kind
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
