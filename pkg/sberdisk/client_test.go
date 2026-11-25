package sberdisk

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeSource struct{ c Credentials }

func (f fakeSource) Credentials(context.Context) (Credentials, error) { return f.c, nil }

func TestListAndAuthCookie(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/files" {
			t.Errorf("path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("parent"); got != "/folder name" {
			t.Errorf("parent: %q", got)
		}
		auth, err := r.Cookie("Authorization")
		if err != nil || auth.Value != "jwt-test" {
			t.Error("missing auth cookie")
		}
		if got := r.Header.Get("platform"); got != "web" {
			t.Errorf("platform: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":123,"name":"a.txt","bytes":42,"isFolder":false}],"meta":{"current_page":1,"last_page":1,"total":1}}`)
	}))
	defer srv.Close()
	c, err := New(fakeSource{Credentials{Authorization: "jwt-test"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = srv.URL // Tests only; production endpoint is pinned.
	items, err := c.List(context.Background(), "/folder name", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(items.Data) != 1 || items.Data[0].Name != "a.txt" {
		t.Fatalf("unexpected list: %+v", items)
	}
}

func TestStatusDoesNotLeakToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "jwt-test", 401) }))
	defer srv.Close()
	c, _ := New(fakeSource{Credentials{Authorization: "jwt-test"}})
	c.endpoint = srv.URL
	err := c.ProfileReachable(context.Background())
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "jwt-test") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRejectRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://outside.example/", 302)
	}))
	defer srv.Close()
	c, _ := New(fakeSource{Credentials{Authorization: "jwt-test"}})
	c.endpoint = srv.URL
	if err := c.ProfileReachable(context.Background()); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("expected redirect to be refused, got %v", err)
	}
}

func TestMetadataGETRequiresOneCompleteBoundedDocument(t *testing.T) {
	prefix := `{"all":{"bytes":100},"used":{"bytes":1}}`
	for _, tc := range []struct {
		name, body string
		truncated  bool
		valid      bool
	}{
		{"one document", prefix + "\r\n ", false, true},
		{"exact byte limit", prefix + strings.Repeat(" ", maxJSONBody-len(prefix)), false, true},
		{"over limit", prefix + strings.Repeat(" ", maxJSONBody-len(prefix)+1), false, false},
		{"second document", prefix + ` {}`, false, false},
		{"invalid suffix", prefix + ` garbage`, false, false},
		{"truncated response", prefix, true, false},
		{"null response", `null`, false, false},
		{"array response", `[]`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/quote" {
					t.Errorf("unexpected request to quota fixture: %s %s", r.Method, r.URL.Path)
				}
				if tc.truncated {
					w.Header().Set("Content-Length", fmt.Sprint(len(tc.body)+1))
				}
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			c, err := New(fakeSource{Credentials{Authorization: "jwt-test"}})
			if err != nil {
				t.Fatal(err)
			}
			c.endpoint = srv.URL
			raw, err := c.QuoteRaw(t.Context())
			if !tc.valid {
				if err == nil || raw != nil {
					t.Fatal("accepted incomplete or extra metadata data")
				}
				return
			}
			if err != nil || string(raw) != prefix {
				t.Fatalf("valid bounded document refused: %v", err)
			}
		})
	}
}
