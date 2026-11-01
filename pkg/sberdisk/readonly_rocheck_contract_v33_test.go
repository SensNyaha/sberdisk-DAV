package sberdisk

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestV33MetadataHealthGetOnlyHTTPContract(t *testing.T) {
	var profiles, lists, mutations atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			mutations.Add(1)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/profile":
			profiles.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{}"))
		case "/files":
			lists.Add(1)
			vals := r.URL.Query()
			if vals.Get("parent") != "/" || vals.Get("page") != "1" || vals.Get("cnt") != "1" {
				t.Errorf("healthcheck used broad/unexpected root query")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
		default:
			t.Errorf("unexpected metadata endpoint %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c, err := New(fakeSource{c: Credentials{Authorization: "offline-fixture-only"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = srv.URL
	ctx := context.Background()
	if err := c.ProfileReachable(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := c.List(ctx, "/", 1, 1)
	if err != nil || len(page.Data) != 0 {
		t.Fatalf("bad minimal metadata result: %v %+v", err, page)
	}
	if profiles.Load() != 1 || lists.Load() != 1 || mutations.Load() != 0 {
		t.Fatalf("GET-only metadata contract violated: profile=%d list=%d mutate=%d", profiles.Load(), lists.Load(), mutations.Load())
	}
}

func TestV33MetadataProbeNeverFollowsRedirectWithSession(t *testing.T) {
	var redirected atomic.Int32
	victim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer victim.Close()
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", victim.URL+"/capture")
		w.WriteHeader(http.StatusFound)
	}))
	defer src.Close()
	c, err := New(fakeSource{c: Credentials{Authorization: "offline-fixture-only"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = src.URL
	err = c.ProfileReachable(context.Background())
	if !IsStatus(err, http.StatusFound) {
		t.Fatalf("GET redirected rather than returning a 302: %v", err)
	}
	if redirected.Load() != 0 {
		t.Fatal("redirect followed, possible authorization leakage")
	}
	if err != nil && strings.Contains(err.Error(), "offline-fixture-only") {
		t.Fatal("auth credential leaked in redirect error")
	}
}
