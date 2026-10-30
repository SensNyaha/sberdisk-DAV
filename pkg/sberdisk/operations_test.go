package sberdisk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newMock(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(fakeSource{Credentials{Authorization: "test-jwt"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = srv.URL
	return c
}
func TestListAllAndFind(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.URL.Query().Get("parent") != "/docs" {
			t.Error("wrong parent")
		}
		switch r.URL.Query().Get("page") {
		case "1":
			fmt.Fprint(w, `{"data":[{"id":1,"name":"a.txt","bytes":12}],"meta":{"current_page":1,"last_page":2}}`)
		case "2":
			fmt.Fprint(w, `{"data":[{"id":2,"name":"b.txt","bytes":32}],"meta":{"current_page":2,"last_page":2}}`)
		default:
			t.Error("unexpected page")
		}
	})
	items, err := c.ListAll(context.Background(), "/docs")
	if err != nil || len(items) != 2 {
		t.Fatalf("%v %+v", err, items)
	}
	found, err := c.Find(context.Background(), "/docs/b.txt")
	if err != nil || found.ID != 2 {
		t.Fatalf("%v %+v", err, found)
	}
	_, err = c.Find(context.Background(), "/docs/missing")
	if !IsStatus(err, 404) {
		t.Fatalf("expected 404, got %v", err)
	}
}
func TestDownloadStreamsAndRange(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/download/file/9" {
			t.Errorf("path: %s", r.URL.Path)
		}
		if r.Header.Get("Range") == "bytes=3-" {
			w.Header().Set("Content-Range", "bytes 3-5/6")
			w.WriteHeader(206)
			fmt.Fprint(w, "def")
			return
		}
		fmt.Fprint(w, "abcdef")
	})
	full, err := c.Download(context.Background(), 9, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(full.Body)
	full.Body.Close()
	if err != nil || string(b) != "abcdef" {
		t.Fatalf("%q %v", b, err)
	}
	partial, err := c.Download(context.Background(), 9, 3)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(partial.Body)
	partial.Body.Close()
	if string(b) != "def" || !partial.Partial {
		t.Fatalf("range %q", b)
	}
}
func TestRangeIgnoredFailsClosed(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "abcdef") })
	_, err := c.Download(context.Background(), 1, 3)
	if !errors.Is(err, ErrRangeUnsupported) {
		t.Fatalf("expected range unsupported: %v", err)
	}
}
func TestRateLimitRetry(t *testing.T) {
	var attempts atomic.Int32
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1}}`)
	})
	_, err := c.List(context.Background(), "/", 1, 50)
	if err != nil || attempts.Load() != 2 {
		t.Fatalf("err %v count %d", err, attempts.Load())
	}
}
func TestRetryCancellation(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.List(ctx, "/", 1, 50)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}
func TestNoRedirectAndNoLeak(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://outside.example/?token=x", 302)
	})
	_, err := c.Download(context.Background(), 1, 0)
	if !IsStatus(err, 302) || strings.Contains(err.Error(), "outside.example") {
		t.Fatalf("unexpected %v", err)
	}
}
