package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func certFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func remoteTestCertificates(t *testing.T, dir string) (string, string, string, string, string) {
	t.Helper()
	now := time.Now().Add(-time.Hour)
	caKey, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test-only CA"},
		NotBefore: now, NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, e := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if e != nil {
		t.Fatal(e)
	}
	ca, e := x509.ParseCertificate(caDER)
	if e != nil {
		t.Fatal(e)
	}
	caFile := certFile(t, dir, "ca.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
	issue := func(serial int64, name, cn string, eku x509.ExtKeyUsage) (string, string) {
		key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		tmpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: cn},
			DNSNames: []string{cn}, NotBefore: now, NotAfter: now.Add(24 * time.Hour),
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{eku}}
		der, e := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
		if e != nil {
			t.Fatal(e)
		}
		priv, e := x509.MarshalECPrivateKey(key)
		if e != nil {
			t.Fatal(e)
		}
		return certFile(t, dir, name+".crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
			certFile(t, dir, name+".key", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: priv}))
	}
	serverCert, serverKey := issue(2, "server", "agent.test", x509.ExtKeyUsageServerAuth)
	clientCert, clientKey := issue(3, "client", "vps.test", x509.ExtKeyUsageClientAuth)
	return caFile, serverCert, serverKey, clientCert, clientKey
}

func TestRemoteMTLSJWTOnly(t *testing.T) {
	dir := t.TempDir()
	caFile, serverCert, serverKey, clientCert, clientKey := remoteTestCertificates(t, dir)
	tokenFile := filepath.Join(dir, "token.json")
	if err := Save(tokenFile, sberdisk.Credentials{Authorization: "mock-jwt", APISession: "do-not-send"}); err != nil {
		t.Fatal(err)
	}
	srv, e := NewAgentServer("127.0.0.1:0", caFile, serverCert, serverKey, tokenFile)
	if e != nil {
		t.Fatal(e)
	}
	ts := httptest.NewUnstartedServer(srv.Handler)
	ts.TLS = srv.TLSConfig
	ts.StartTLS()
	defer ts.Close()
	remote := RemoteSource{Endpoint: ts.URL, CAFile: caFile, CertFile: clientCert, KeyFile: clientKey, ServerName: "agent.test"}
	result, e := remote.Renew(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if result.Authorization != "mock-jwt" || result.APISession != "" {
		t.Fatal("unexpected or excessive credential disclosure")
	}
	remote.ServerName = "wrong.test"
	if _, e := remote.Renew(context.Background()); e == nil {
		t.Fatal("mTLS server identity not verified")
	}
}

func TestRemoteMTLSRejectsAmbiguousCredentialResponses(t *testing.T) {
	dir := t.TempDir()
	caFile, serverCert, serverKey, clientCert, clientKey := remoteTestCertificates(t, dir)
	for name, body := range map[string]string{
		"trailing object": `{"authorization":"first"}{"authorization":"second"}`,
		"trailing text":   `{"authorization":"first"} unexpected`,
		"unknown field":   `{"authorization":"first","api_session":"private"}`,
		"duplicate field": `{"authorization":"first","authorization":"second"}`,
		"oversized":       `{"authorization":"` + strings.Repeat("a", 16<<10) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			server, err := NewAgentServer("127.0.0.1:0", caFile, serverCert, serverKey, filepath.Join(dir, "unused-token.json"))
			if err != nil {
				t.Fatal(err)
			}
			server.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(body))
			})
			ts := httptest.NewUnstartedServer(server.Handler)
			ts.TLS = server.TLSConfig
			ts.StartTLS()
			defer ts.Close()
			remote := RemoteSource{Endpoint: ts.URL, CAFile: caFile, CertFile: clientCert, KeyFile: clientKey, ServerName: "agent.test"}
			if _, err := remote.Renew(context.Background()); err == nil {
				t.Fatal("accepted ambiguous or oversized agent response")
			}
		})
	}
}

func TestRemoteMTLSRejectsUntrustedClientCertificate(t *testing.T) {
	serverDir, clientDir := t.TempDir(), t.TempDir()
	caFile, serverCert, serverKey, _, _ := remoteTestCertificates(t, serverDir)
	_, _, _, clientCert, clientKey := remoteTestCertificates(t, clientDir)
	server, err := NewAgentServer("127.0.0.1:0", caFile, serverCert, serverKey, filepath.Join(serverDir, "unused-token.json"))
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(server.Handler)
	ts.TLS = server.TLSConfig
	ts.StartTLS()
	defer ts.Close()
	remote := RemoteSource{Endpoint: ts.URL, CAFile: caFile, CertFile: clientCert, KeyFile: clientKey, ServerName: "agent.test"}
	if _, err := remote.Renew(context.Background()); err == nil {
		t.Fatal("accepted a client certificate from an untrusted CA")
	}
}

func TestRemoteMTLSAgentRateLimitRecovers(t *testing.T) {
	dir := t.TempDir()
	caFile, serverCert, serverKey, clientCert, clientKey := remoteTestCertificates(t, dir)
	tokenFile := filepath.Join(dir, "token.json")
	if err := Save(tokenFile, sberdisk.Credentials{Authorization: "rate-limit-fixture"}); err != nil {
		t.Fatal(err)
	}
	server, err := NewAgentServer("127.0.0.1:0", caFile, serverCert, serverKey, tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(server.Handler)
	ts.TLS = server.TLSConfig
	ts.StartTLS()
	defer ts.Close()
	remote := RemoteSource{Endpoint: ts.URL, CAFile: caFile, CertFile: clientCert, KeyFile: clientKey, ServerName: "agent.test"}
	first, err := remote.Renew(context.Background())
	if err != nil || first.Authorization != "rate-limit-fixture" {
		t.Fatal("first authenticated request failed", err)
	}
	if _, err := remote.Renew(context.Background()); err == nil || !strings.Contains(err.Error(), "agent HTTP 429") {
		t.Fatal("immediate repeat was not rate limited", err)
	}
	time.Sleep(time.Second)
	third, err := remote.Renew(context.Background())
	if err != nil || third.Authorization != first.Authorization {
		t.Fatal("rate limit did not recover", err)
	}
}
