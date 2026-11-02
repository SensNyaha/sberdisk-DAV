package sberdisk

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

type testRoundTrip func(*http.Request) (*http.Response, error)

func (f testRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestV47MetadataGETRetriesOneTransportTimeout(t *testing.T) {
	var calls atomic.Int32
	c, err := New(fakeSource{c: Credentials{Authorization: "local-token-not-real"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = "https://example.invalid"
	c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.URL.Path != "/files" {
			t.Errorf("invalid metadata request: %s %s", req.Method, req.URL.Path)
		}
		if calls.Add(1) == 1 {
			return nil, context.DeadlineExceeded // simulated HTTP/2 timeout awaiting headers
		}
		return &http.Response{
			StatusCode: 200,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)),
		}, nil
	})
	resp, err := c.List(context.Background(), "/_go_sberdisk_rwtest_mock47/beta", 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Meta.CurrentPage != 1 || calls.Load() != 2 {
		t.Fatalf("GET retry outcome invalid: calls=%d result=%+v", calls.Load(), resp)
	}
}

func TestV47MetadataGETTimeoutNeverReplaysMoreThanOnce(t *testing.T) {
	var calls atomic.Int32
	c, err := New(fakeSource{c: Credentials{Authorization: "local-token-not-real"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = "https://example.invalid"
	c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, context.DeadlineExceeded
	})
	_, err = c.List(context.Background(), "/_go_sberdisk_rwtest_mock47/beta", 1, 100)
	if err == nil || calls.Load() != 2 {
		t.Fatalf("GET timeout must retry once and then fail: calls=%d error=%v", calls.Load(), err)
	}
}

func TestV47MetadataGETDoesNotReplayNonTimeoutTransportFailure(t *testing.T) {
	var calls atomic.Int32
	c, err := New(fakeSource{c: Credentials{Authorization: "local-token-not-real"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = "https://example.invalid"
	c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, errors.New("forced offline transport failure")
	})
	_, err = c.List(context.Background(), "/_go_sberdisk_rwtest_mock47/beta", 1, 100)
	if err == nil || calls.Load() != 1 {
		t.Fatalf("unexpected network retry: calls=%d error=%v", calls.Load(), err)
	}
}

func TestV47TransportFailureDoesNotRevealPrivateGETURL(t *testing.T) {
	const marker = "private-filename-never-log"
	var calls atomic.Int32
	c, err := New(fakeSource{c: Credentials{Authorization: "local-token-not-real"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = "https://example.invalid"
	c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: errors.New("failed route")}
	})
	_, err = c.List(context.Background(), "/"+marker, 1, 50)
	if err == nil || strings.Contains(err.Error(), marker) || strings.Contains(err.Error(), "example.invalid") {
		t.Fatalf("transport error exposed URL: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("transport failure retried unexpectedly: %d", calls.Load())
	}
}
