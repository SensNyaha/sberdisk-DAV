package sberdisk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMetadataTimeoutRetryWithActiveHTTP2Body(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		t.Run(fmt.Sprintf("read_only=%t", readOnly), func(t *testing.T) {
			type connKey struct{}
			var connections, requests atomic.Int64
			var heldConnection atomic.Int64
			var h2 atomic.Bool
			release := make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id := r.Context().Value(connKey{}).(int64)
				h2.Store(r.ProtoMajor == 2)
				if r.URL.Path == "/hold" {
					heldConnection.Store(id)
					fmt.Fprint(w, "a")
					w.(http.Flusher).Flush()
					select {
					case <-release:
						fmt.Fprint(w, "z")
					case <-r.Context().Done():
					}
					return
				}
				requests.Add(1)
				if id == heldConnection.Load() {
					<-r.Context().Done()
					return
				}
				fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1}}`)
			}))
			srv.EnableHTTP2 = true
			srv.Config.ConnContext = func(ctx context.Context, _ net.Conn) context.Context {
				return context.WithValue(ctx, connKey{}, connections.Add(1))
			}
			srv.StartTLS()
			defer srv.Close()
			defer unblock()
			var c *Client
			var err error
			source := fakeSource{Credentials{Authorization: "only-local-fixture"}}
			if readOnly {
				c, err = NewReadOnly(source)
			} else {
				c, err = New(source)
			}
			if err != nil {
				t.Fatal(err)
			}
			tr := srv.Client().Transport.(*http.Transport).Clone()
			tr.ForceAttemptHTTP2 = true
			tr.ResponseHeaderTimeout = 150 * time.Millisecond
			c.httpClient.Transport = tr
			if readOnly {
				c.httpClient.Transport = readOnlyTransport{base: tr}
			}
			defer c.httpClient.CloseIdleConnections()
			c.endpoint = srv.URL
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/hold", nil)
			held, err := c.httpClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer held.Body.Close()
			var first [1]byte
			if _, err = io.ReadFull(held.Body, first[:]); err != nil || first[0] != 'a' {
				t.Fatal("held response did not start", err)
			}
			_, err = c.List(ctx, "/fixture", 1, 100)
			if err != nil || requests.Load() != 2 || connections.Load() != 2 || !h2.Load() {
				t.Fatalf("retry reused the busy HTTP/2 connection: requests=%d connections=%d h2=%t err=%v", requests.Load(), connections.Load(), h2.Load(), err)
			}
			unblock()
			rest, err := io.ReadAll(held.Body)
			if err != nil || string(rest) != "z" {
				t.Fatalf("retry interrupted the other active body: bytes=%q err=%v", rest, err)
			}
		})
	}
}

// A server can leave one HTTP/2 connection alive while requests on it stop
// producing headers. A bounded GET retry should recover on a fresh connection.
func TestMetadataTimeoutRetryDropsStalledHTTP2Connection(t *testing.T) {
	for _, blocked := range []int64{1, 2} {
		t.Run(fmt.Sprintf("blocked_connections=%d", blocked), func(t *testing.T) {
			metadataTimeoutRetryConnection(t, blocked)
		})
	}
}

func TestImmutableMetadataLookupAllowsThreeBoundedTimeoutRetries(t *testing.T) {
	for _, blocked := range []int64{1, 2, 3, 4} {
		t.Run(fmt.Sprintf("blocked_connections=%d", blocked), func(t *testing.T) {
			type connectionKey struct{}
			var connections, requests atomic.Int64
			var h2 atomic.Bool
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				h2.Store(r.ProtoMajor == 2)
				if r.Context().Value(connectionKey{}).(int64) <= blocked {
					<-r.Context().Done()
					return
				}
				fmt.Fprint(w, `{"data":[{"id":123,"name":"target.bin","bytes":4194304}],"meta":{"current_page":1,"last_page":1}}`)
			}))
			srv.EnableHTTP2 = true
			srv.Config.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
				return context.WithValue(ctx, connectionKey{}, connections.Add(1))
			}
			srv.StartTLS()
			defer srv.Close()
			c, err := New(fakeSource{Credentials{Authorization: "only-local-fixture"}})
			if err != nil {
				t.Fatal(err)
			}
			tr := srv.Client().Transport.(*http.Transport).Clone()
			tr.ForceAttemptHTTP2 = true
			tr.ResponseHeaderTimeout = 150 * time.Millisecond
			c.httpClient.Transport = tr
			defer c.httpClient.CloseIdleConnections()
			c.endpoint = srv.URL
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			entry, err := c.FindFirst(ctx, "/docs/target.bin")
			wantSuccess := blocked <= 3
			wantRequests := blocked + 1
			if !wantSuccess {
				wantRequests = 4
			}
			if (err == nil) != wantSuccess || wantSuccess && entry.ID != 123 ||
				!wantSuccess && TransportFailureKind(err) != "timeout" ||
				requests.Load() != wantRequests || connections.Load() != wantRequests || !h2.Load() {
				t.Fatalf("immutable metadata timeout budget mismatch: blocked=%d requests=%d connections=%d h2=%t entry=%+v error=%v",
					blocked, requests.Load(), connections.Load(), h2.Load(), entry, err)
			}
		})
	}
}

func TestImmutableMetadataExtraRetryRequiresConsecutiveTimeouts(t *testing.T) {
	var requests atomic.Int64
	c, err := New(fakeSource{c: Credentials{Authorization: "only-local-fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = "https://example.invalid"
	c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		switch requests.Add(1) {
		case 1, 3:
			return nil, context.DeadlineExceeded
		case 2:
			return &http.Response{StatusCode: http.StatusInternalServerError, Header: make(http.Header),
				Body: io.NopCloser(strings.NewReader("{}")), Request: req}, nil
		default:
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
				Body: io.NopCloser(strings.NewReader(`{"data":[{"id":123,"name":"target.bin","bytes":4194304}],"meta":{"current_page":1,"last_page":1}}`)), Request: req}, nil
		}
	})
	if _, err = c.FindFirst(t.Context(), "/docs/target.bin"); !errors.Is(err, context.DeadlineExceeded) || requests.Load() != 3 {
		t.Fatalf("non-consecutive timeouts received the extra retry: requests=%d error=%v", requests.Load(), err)
	}
}

func metadataTimeoutRetryConnection(t *testing.T, blockedConnections int64) {
	t.Helper()
	type connectionKey struct{}
	var connections, requests atomic.Int64
	var h2 atomic.Bool
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		h2.Store(r.ProtoMajor == 2)
		if r.Context().Value(connectionKey{}).(int64) <= blockedConnections {
			<-r.Context().Done()
			return
		}
		fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1}}`)
	}))
	srv.EnableHTTP2 = true
	srv.Config.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
		return context.WithValue(ctx, connectionKey{}, connections.Add(1))
	}
	srv.StartTLS()
	defer srv.Close()
	c, err := New(fakeSource{Credentials{Authorization: "only-local-fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.ForceAttemptHTTP2 = true
	tr.ResponseHeaderTimeout = 150 * time.Millisecond
	c.httpClient.Transport = tr
	defer c.httpClient.CloseIdleConnections()
	c.endpoint = srv.URL
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = c.List(ctx, "/fixture", 1, 100)
	wantSuccess := blockedConnections == 1
	if (err == nil) != wantSuccess || !wantSuccess && TransportFailureKind(err) != "timeout" || requests.Load() != 2 || connections.Load() != 2 || !h2.Load() {
		t.Fatalf("metadata GET did not recover on fresh HTTP/2 connection: requests=%d connections=%d h2=%t error=%v", requests.Load(), connections.Load(), h2.Load(), err)
	}
}
