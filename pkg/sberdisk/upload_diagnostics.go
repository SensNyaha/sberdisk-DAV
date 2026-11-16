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
	"time"
)

// UploadTransportError retains only a fixed stage and error category. It
// deliberately does not wrap the raw transport error, which can contain a
// session URL, signed query or private hostname. It never authorizes a retry.
type UploadTransportError struct {
	Stage string
	Kind  string
}

// UploadProtocolError identifies a failed response/source invariant without
// retaining response values. An acknowledged session remains quarantined.
type UploadProtocolError struct{ Stage, Kind string }

func (e *UploadProtocolError) Error() string {
	return fmt.Sprintf("sberdisk upload validation: stage=%s kind=%s", e.Stage, e.Kind)
}

func (e *UploadTransportError) Error() string {
	return fmt.Sprintf("sberdisk upload transport: stage=%s kind=%s", e.Stage, e.Kind)
}

func safeUploadTransportError(stage string, err error) *UploadTransportError {
	return &UploadTransportError{Stage: stage, Kind: TransportFailureKind(err)}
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
