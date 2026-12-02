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

func TestMetadataGETRetriesOnePreResponseEOF(t *testing.T) {
	for _, failure := range []error{io.EOF, io.ErrUnexpectedEOF} {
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

func TestMetadataGETEOFAndTimeoutShareOneRetryAndRedactURL(t *testing.T) {
	for _, second := range []error{io.ErrUnexpectedEOF, context.DeadlineExceeded} {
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
					failure = io.EOF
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

func TestMetadataGETResetSharesImmutableLookupRetry(t *testing.T) {
	const target = "/private-cloud-directory/test.bin"
	for _, tc := range []struct {
		name        string
		usePresence bool
		second      error
		calls       int
	}{
		{"immutable recovery", true, nil, 2},
		{"immutable persistent", true, syscall.ECONNRESET, 2},
		{"immutable mixed EOF", true, io.ErrUnexpectedEOF, 2},
		{"immutable mixed timeout", true, context.DeadlineExceeded, 2},
		{"full listing", false, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := New(fakeSource{c: Credentials{Authorization: "only-local-fixture"}})
			if err != nil {
				t.Fatal(err)
			}
			client.endpoint = "https://example.invalid"
			calls := 0
			client.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: syscall.ECONNRESET}
				}
				if tc.second != nil {
					return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: tc.second}
				}
				return trashReply(http.StatusOK, `{"data":[{"id":42,"name":"test.bin"}],"meta":{"current_page":1,"last_page":1,"total":1}}`)
			})
			lookup := client.Find
			if tc.usePresence {
				lookup = client.FindFirst
			}
			file, err := lookup(t.Context(), target)
			want := tc.second
			if !tc.usePresence {
				want = syscall.ECONNRESET
			}
			if calls != tc.calls || !errors.Is(err, want) ||
				err == nil && file.ID != 42 ||
				err != nil && (strings.Contains(err.Error(), "private-cloud-directory") || strings.Contains(err.Error(), "example.invalid")) {
				t.Fatalf("unexpected reset result: calls=%d id=%d err=%v", calls, file.ID, err)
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
