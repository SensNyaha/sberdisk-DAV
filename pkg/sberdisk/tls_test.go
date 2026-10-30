package sberdisk

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
