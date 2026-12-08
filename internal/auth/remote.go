package auth

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const agentPath = "/v1/credential"

// OverlayIP only allows loopback, RFC1918, CGNAT/Tailscale, or IPv6 ULA.
// Never run the agent on a public listen address.
func OverlayIP(host string) bool {
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 100 && (v4[1]&0xc0) == 64
	}
	return false
}
func loadCA(file string) (*x509.CertPool, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(b) {
		return nil, errors.New("invalid CA PEM")
	}
	return pool, nil
}

// RemoteSource pulls only a SberDisk JWT across a private mesh, using TLS
// with BOTH certificate chain verification and a client certificate.
type RemoteSource struct {
	Endpoint   string
	CAFile     string
	CertFile   string
	KeyFile    string
	ServerName string
}

func (s RemoteSource) ValidateEndpoint() error {
	parsed, err := url.Parse(s.Endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") || !OverlayIP(parsed.Hostname()) {
		return errors.New("remote agent must use private overlay IP over HTTPS")
	}
	if s.ServerName == "" {
		return errors.New("server certificate name required")
	}
	return nil
}

func (s RemoteSource) Renew(ctx context.Context) (sberdisk.Credentials, error) {
	if err := s.ValidateEndpoint(); err != nil {
		return sberdisk.Credentials{}, err
	}
	ca, err := loadCA(s.CAFile)
	if err != nil {
		return sberdisk.Credentials{}, err
	}
	pair, err := tls.LoadX509KeyPair(s.CertFile, s.KeyFile)
	if err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("client certificate: %w", err)
	}
	transport := &http.Transport{
		Proxy:           nil, // never send a bearer token via environment HTTP proxies
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: ca, Certificates: []tls.Certificate{pair}, ServerName: s.ServerName},
		MaxIdleConns:    1,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 15 * time.Second, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	target := strings.TrimRight(s.Endpoint, "/") + agentPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return sberdisk.Credentials{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("agent HTTPS connection: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sberdisk.Credentials{}, fmt.Errorf("agent HTTP %d", resp.StatusCode)
	}
	const maxCredentialResponse = 16 << 10
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxCredentialResponse+1))
	if err != nil || len(payload) > maxCredentialResponse {
		return sberdisk.Credentials{}, errors.New("invalid agent response")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('{') || !decoder.More() {
		return sberdisk.Credentials{}, errors.New("invalid agent response")
	}
	field, err := decoder.Token()
	name, ok := field.(string)
	if err != nil || !ok || name != "authorization" {
		return sberdisk.Credentials{}, errors.New("invalid agent response")
	}
	var authorization string
	if err := decoder.Decode(&authorization); err != nil || decoder.More() {
		return sberdisk.Credentials{}, errors.New("invalid agent response")
	}
	closing, err := decoder.Token()
	if err != nil || closing != json.Delim('}') {
		return sberdisk.Credentials{}, errors.New("invalid agent response")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return sberdisk.Credentials{}, errors.New("invalid agent response")
	}
	if strings.TrimSpace(authorization) == "" {
		return sberdisk.Credentials{}, ErrActionRequired
	}
	return sberdisk.Credentials{Authorization: authorization}, nil
}
func (s RemoteSource) Credentials(ctx context.Context) (sberdisk.Credentials, error) {
	return s.Renew(ctx)
}

// NewAgentServer binds to an overlay address only. Never expose it on the internet.
// FileSource may contain api_session, but the agent NEVER transmits that value.
func NewAgentServer(bind, caFile, serverCert, serverKey, tokenFile string) (*http.Server, error) {
	host, _, err := net.SplitHostPort(bind)
	if err != nil || !OverlayIP(host) {
		return nil, errors.New("agent must listen on an explicit private overlay IP")
	}
	ca, err := loadCA(caFile)
	if err != nil {
		return nil, err
	}
	pair, err := tls.LoadX509KeyPair(serverCert, serverKey)
	if err != nil {
		return nil, fmt.Errorf("agent certificate: %w", err)
	}
	var lastRequest atomic.Int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
			http.Error(w, "client cert required", http.StatusForbidden)
			return
		}
		if r.URL.Path != agentPath || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		// Strict shared rate cap: one successful authenticated fetch per second.
		now := time.Now().UnixNano()
		for {
			before := lastRequest.Load()
			if before > 0 && now-before < int64(time.Second) {
				http.Error(w, "rate_limited", http.StatusTooManyRequests)
				return
			}
			if lastRequest.CompareAndSwap(before, now) {
				break
			}
		}
		c, err := (FileSource{Path: tokenFile}).Credentials(r.Context())
		if err != nil {
			http.Error(w, "action_required", http.StatusServiceUnavailable)
			return
		}
		// Marshal ONLY the scoped SberDisk JWT, not api_session or SSO credentials.
		_ = json.NewEncoder(w).Encode(struct {
			Authorization string `json:"authorization"`
		}{Authorization: c.Authorization})
	})
	return &http.Server{Addr: bind, Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert,
			ClientCAs: ca, Certificates: []tls.Certificate{pair}}}, nil
}
