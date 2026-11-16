package sberdisk

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestV112UploadTransportClassificationNeverWrapsPrivateCause(t *testing.T) {
	cases := []struct {
		cause error
		kind  string
	}{
		{context.DeadlineExceeded, "deadline"},
		{context.Canceled, "cancelled"},
		{&net.DNSError{Name: "private-host", Err: "private-dns-reply"}, "dns"},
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
