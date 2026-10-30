package sberdisk

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type rotatingSource struct {
	mu      sync.Mutex
	token   string
	refresh int
}

func (s *rotatingSource) Credentials(context.Context) (Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Credentials{Authorization: s.token}, nil
}
func (s *rotatingSource) RefreshIfUnchanged(ctx context.Context, old string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == old {
		s.token = "renewed"
		s.refresh++
	}
	return nil
}
func Test401RefreshExactlyOnce(t *testing.T) {
	src := &rotatingSource{token: "old"}
	var called int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		c, e := r.Cookie("Authorization")
		if e != nil {
			t.Error(e)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if c.Value == "old" {
			w.WriteHeader(401)
			return
		}
		if c.Value != "renewed" {
			t.Error("bad cookie")
		}
		fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1}}`)
	}))
	defer srv.Close()
	client, _ := New(src)
	client.endpoint = srv.URL
	_, e := client.List(context.Background(), "/", 1, 50)
	if e != nil {
		t.Fatal(e)
	}
	if src.refresh != 1 || called != 2 {
		t.Fatalf("calls=%d refreshes=%d", called, src.refresh)
	}
}
