package sberdisk

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

func TestMetadataGETRetriesOnePreResponseInterruption(t *testing.T) {
	for _, failure := range []error{io.EOF, io.ErrUnexpectedEOF, syscall.ECONNRESET} {
		t.Run(failure.Error(), func(t *testing.T) {
			var calls atomic.Int32
			c, e := New(fakeSource{c: Credentials{Authorization: "offline-placeholder"}})
			if e != nil {
				t.Fatal(e)
			}
			c.endpoint = "https://example.invalid"
			c.httpClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.Path != "/files" {
					t.Fatal("wrong replayed method/endpoint")
				}
				if calls.Add(1) == 1 {
					return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: failure}
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`))}, nil
			})
			r, e := c.List(context.Background(), "/_go_sberdisk_rwtest_eofretry", 1, 100)
			if e != nil || calls.Load() != 2 || r.Meta.CurrentPage != 1 {
				t.Fatal("safe GET did not recover exactly once", calls.Load(), e)
			}
		})
	}
}

func TestMetadataGETInterruptionsShareOneRetryAndRedactURL(t *testing.T) {
	for _, second := range []error{io.ErrUnexpectedEOF, context.DeadlineExceeded, syscall.ECONNRESET} {
		t.Run(second.Error(), func(t *testing.T) {
			var calls atomic.Int32
			c, e := New(fakeSource{c: Credentials{Authorization: "offline-placeholder"}})
			if e != nil {
				t.Fatal(e)
			}
			c.endpoint = "https://example.invalid"
			c.httpClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
				failure := second
				if calls.Add(1) == 1 {
					failure = syscall.ECONNRESET
				}
				return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: failure}
			})
			_, e = c.List(context.Background(), "/private-cloud-path-never-log", 1, 100)
			if !errors.Is(e, second) || calls.Load() != 2 || strings.Contains(e.Error(), "private-cloud-path") || strings.Contains(e.Error(), "example.invalid") {
				t.Fatal("unbounded/misclassified/private GET failure", calls.Load(), e)
			}
		})
	}
}

func TestMetadataGETEOFCancellationAndMutationGuard(t *testing.T) {
	var calls atomic.Int32
	c, e := New(fakeSource{c: Credentials{Authorization: "offline-placeholder"}})
	if e != nil {
		t.Fatal(e)
	}
	c.endpoint = "https://example.invalid"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.httpClient.Transport = testRoundTrip(func(*http.Request) (*http.Response, error) { calls.Add(1); cancel(); return nil, io.ErrUnexpectedEOF })
	_, e = c.List(ctx, "/_go_sberdisk_rwtest_eofretry", 1, 100)
	if e == nil || calls.Load() != 1 {
		t.Fatal("cancelled GET repeated", calls.Load(), e)
	}
	_, e = c.request(context.Background(), http.MethodPost, "/files/delete", nil, "")
	if e == nil || calls.Load() != 1 {
		t.Fatal("GET retry path accepted a mutation")
	}
}
