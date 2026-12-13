package sberdisk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReadOnlyClientBlocksMutationAndUploadBeforeNetwork(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/profile" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprint(w, `{"data":{}}`)
	}))
	defer server.Close()
	c, err := NewReadOnly(fakeSource{Credentials{Authorization: "example-test-credential"}})
	if err != nil {
		t.Fatal(err)
	}
	root := "/_go_sberdisk_rwtest_transportguard"
	if writer, err := NewSandboxWriterWithJournal(c, root, t.TempDir()); writer != nil || !errors.Is(err, ErrReadOnlyClient) {
		t.Fatal("read-only client admitted a sandbox writer", err)
	}
	api := c.httpClient.Transport.(readOnlyTransport).base.(*http.Transport)
	api.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	c.endpoint = server.URL
	if err := c.ProfileReachable(t.Context()); err != nil {
		t.Fatal("read-only client failed a verified TLS GET", err)
	}
	for _, tc := range []struct {
		client *http.Client
		method string
		path   string
	}{
		{c.httpClient, http.MethodPost, "/files/delete"},
		{c.httpClient, http.MethodPost, "/files/remove"},
		{c.httpClient, http.MethodDelete, "/files/123"},
		{c.freshHTTPClient, http.MethodPost, trashPurgeRoute},
		{c.uploadHTTPClient, http.MethodPost, "/upload"},
		{c.uploadHTTPClient, http.MethodGet, "/upload"},
	} {
		req, err := http.NewRequestWithContext(t.Context(), tc.method, server.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := tc.client.Do(req)
		if res != nil {
			_ = res.Body.Close()
		}
		if !errors.Is(err, ErrReadOnlyClient) {
			t.Fatalf("%s %s was not refused at the transport: %v", tc.method, tc.path, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("guard delegated a forbidden request", calls.Load())
	}
}

func TestReplacementInspectorRequiresReadOnlyClient(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_inspector"
	source := fakeSource{Credentials{Authorization: "example-test-credential"}}
	writable, err := New(source)
	if err != nil {
		t.Fatal(err)
	}
	journalDir := t.TempDir()
	if err := os.Chmod(journalDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if inspector, err := NewSandboxReplacementInspectorWithJournal(writable, root, journalDir); inspector != nil || !errors.Is(err, ErrReadOnlyClient) {
		t.Fatal("replacement inspector accepted a writable client", err)
	}
	readOnly, err := NewReadOnly(source)
	if err != nil {
		t.Fatal(err)
	}
	if inspector, err := NewSandboxReplacementInspectorWithJournal(readOnly, root, journalDir); err != nil || inspector == nil {
		t.Fatal("replacement inspector refused a read-only client", err)
	}
}

func TestTLSVerificationDefaultAndOptIn(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/profile" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprint(w, `{"data":{}}`)
	}))
	defer server.Close()
	source := fakeSource{Credentials{Authorization: "example-test-credential"}}
	strict, err := New(source)
	if err != nil {
		t.Fatal(err)
	}
	strict.endpoint = server.URL
	if err := strict.ProfileReachable(context.Background()); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("strict client should reject untrusted TLS cert: %v", err)
	}
	permissive, err := NewWithOptions(source, ClientOptions{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	permissive.endpoint = server.URL
	if err := permissive.ProfileReachable(context.Background()); err != nil {
		t.Fatalf("opt-in client should allow test self-signed server: %v", err)
	}
	if tr, ok := strict.httpClient.Transport.(*http.Transport); !ok || tr.TLSClientConfig != nil && tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("strict TLS configuration changed unexpectedly")
	}
	if tr, ok := permissive.httpClient.Transport.(*http.Transport); !ok || tr.TLSClientConfig == nil || !tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("permissive TLS configuration not applied")
	}
}
