package sberdisk

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// A server can leave one HTTP/2 connection alive while requests on it stop
// producing headers. A bounded GET retry should recover on a fresh connection.
func TestMetadataTimeoutRetryDropsStalledHTTP2Connection(t *testing.T) {
	for _, blocked := range []int64{1, 2} {
		t.Run(fmt.Sprintf("blocked_connections=%d", blocked), func(t *testing.T) {
			metadataTimeoutRetryConnection(t, blocked)
		})
	}
}

func TestImmutableMetadataLookupAllowsTwoBoundedTimeoutRetries(t *testing.T) {
	for _, blocked := range []int64{1, 2, 3} {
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
			wantSuccess := blocked <= 2
			wantRequests := blocked + 1
			if !wantSuccess {
				wantRequests = 3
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
