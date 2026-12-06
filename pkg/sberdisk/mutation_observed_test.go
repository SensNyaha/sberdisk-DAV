package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestObservedMutationExactJSONFixtures(t *testing.T) {
	tests := []struct {
		name  string
		build func() (ObservedMutation, error)
		route string
		body  string
	}{
		{"rename", func() (ObservedMutation, error) { return BuildRenameMutation(42, "new.txt", false) },
			"/files/rename/42", `{"fileName":"new.txt","autoRename":false}`},
		{"move", func() (ObservedMutation, error) {
			return BuildTransferMutation(MutationMove,
				[]MutationFile{{FromPath: "/a.txt", ToPath: "/folder"}}, false)
		},
			"/files/move", `{"files":[{"fromPath":"/a.txt","toPath":"/folder"}],"autoRename":false}`},
		{"copy", func() (ObservedMutation, error) {
			return BuildTransferMutation(MutationCopy,
				[]MutationFile{{FromPath: "/folder/a.txt", ToPath: "/"}}, true)
		},
			"/files/copy", `{"files":[{"fromPath":"/folder/a.txt","toPath":"/"}],"autoRename":true}`},
		{"delete", func() (ObservedMutation, error) { return BuildDeleteMutation([]string{"123", "456"}) },
			"/files/delete", `{"fileIds":["123","456"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload, err := tt.build()
			if err != nil {
				t.Fatal(err)
			}
			if payload.Route.Path != tt.route || payload.Route.Method != "POST" || payload.Route.SuccessStatus != 200 {
				t.Fatalf("wrong route: %+v", payload.Route)
			}
			if string(payload.Body) != tt.body {
				t.Fatalf("wrong JSON: %s", payload.Body)
			}
			if !json.Valid(payload.Body) {
				t.Fatal("invalid JSON")
			}
		})
	}
}

func TestObservedMutationBadInputDenied(t *testing.T) {
	for _, name := range []string{"", ".", "..", "a/b", "a\\b", strings.Repeat("x", 256)} {
		if _, err := BuildRenameMutation(1, name, false); err == nil {
			t.Errorf("bad filename accepted")
		}
	}
	if _, err := BuildRenameMutation(0, "valid", false); err == nil {
		t.Fatal("zero ID accepted")
	}
	for _, v := range []string{"", "relative", "/a/../b", "/a//b", "/a/./b", "/a\\b", "/", "/a\x00b"} {
		if _, err := BuildTransferMutation(MutationMove, []MutationFile{{FromPath: v, ToPath: "/folder"}}, false); err == nil {
			t.Errorf("unsafe from path accepted %q", v)
		}
	}
	for _, id := range []string{"", "0", "01", "-1", "+1", "a", "1/2", " 12", "9223372036854775808"} {
		if _, err := BuildDeleteMutation([]string{id}); err == nil {
			t.Errorf("bad ID accepted %q", id)
		}
	}
	if _, err := BuildTransferMutation(MutationCreateFolder, []MutationFile{{FromPath: "/a", ToPath: "/b"}}, false); err == nil {
		t.Fatal("unsupported create accepted")
	}
	if _, err := BuildDeleteMutation(nil); err == nil {
		t.Fatal("empty delete accepted")
	}
}

func TestOfflineMutationHTTPContractAndNoRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.URL.Path != "/files/delete" {
			t.Errorf("method/path %s %s", r.Method, r.URL.Path)
		}
		auth, e := r.Cookie("Authorization")
		if e != nil || auth.Value != "fixture-jwt" {
			t.Error("missing auth cookie")
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Error("invalid JSON MIME")
		}
		var request struct {
			FileIDs []string `json:"fileIds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.FileIDs) != 1 || request.FileIDs[0] != "123" {
			t.Errorf("invalid request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"operationId":"op-fixture","payload":{"message":"queued"}}`)
	}))
	defer server.Close()
	c, e := New(fakeSource{c: Credentials{Authorization: "fixture-jwt"}})
	if e != nil {
		t.Fatal(e)
	}
	c.endpoint = server.URL
	req, e := BuildDeleteMutation([]string{"123"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e := c.ExecuteObservedMutationOffline(context.Background(), req, false); !errors.Is(e, ErrWriteContractUnverified) {
		t.Fatalf("missing offline opt-in should be rejected: %v", e)
	}
	if calls.Load() != 0 {
		t.Fatal("mutation dispatched without opt-in")
	}
	rcpt, e := c.ExecuteObservedMutationOffline(context.Background(), req, true)
	if e != nil || rcpt.OperationID != "op-fixture" || rcpt.Payload.Message != "queued" {
		t.Fatalf("receipt: %+v error=%v", rcpt, e)
	}
	if calls.Load() != 1 {
		t.Fatalf("unexpected number of POST attempts %d", calls.Load())
	}
	c.endpoint = APIEndpoint
	if _, e := c.ExecuteObservedMutationOffline(context.Background(), req, true); !errors.Is(e, ErrWriteContractUnverified) {
		t.Fatalf("real server was not blocked: %v", e)
	}
	if calls.Load() != 1 {
		t.Fatal("replayed mutation unexpectedly")
	}
}

func TestOfflineMutationErrorDoesNotRetryOrLeakSecret(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "VERY-PRIVATE-SERVER-SECRET", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c, _ := New(fakeSource{c: Credentials{Authorization: "fixture-jwt"}})
	c.endpoint = srv.URL
	r, _ := BuildRenameMutation(42, "a.txt", false)
	_, err := c.ExecuteObservedMutationOffline(context.Background(), r, true)
	if err == nil || !IsStatus(err, 503) {
		t.Fatalf("expected status error, got %v", err)
	}
	if strings.Contains(err.Error(), "VERY-PRIVATE") || strings.Contains(err.Error(), "fixture-jwt") {
		t.Fatal("sensitive response leaked through error")
	}
	if calls.Load() != 1 {
		t.Fatalf("write retried on 503; calls=%d", calls.Load())
	}
}

func TestOfflineEndpointStrictlyLocal(t *testing.T) {
	for _, u := range []string{"", APIEndpoint, "http://127.0.0.1.evil:8000", "https://127.0.0.1.evil:8000",
		"http://example.com:8000", "http://127.0.0.1:8000/path", "http://user@localhost:8000",
		"https://example.com:8000", "https://user@localhost:8000", "http://localhost:8000?token=thing",
		"http://localhost", "file:///localhost"} {
		if isOfflineMutationEndpoint(u) {
			t.Errorf("accepted external endpoint %q", u)
		}
	}
	for _, u := range []string{"http://127.0.0.1:8123", "http://localhost:9999", "http://[::1]:8123",
		"https://127.0.0.1:8123", "https://localhost:9999", "https://[::1]:8123"} {
		if !isOfflineMutationEndpoint(u) {
			t.Errorf("rejected loopback %q", u)
		}
	}
}

func TestAllObservedMutationsAgainstOfflineHTTPMock(t *testing.T) {
	tests := []struct {
		name string
		make func() (ObservedMutation, error)
	}{
		{"rename", func() (ObservedMutation, error) { return BuildRenameMutation(123, "renamed.txt", false) }},
		{"move", func() (ObservedMutation, error) {
			return BuildTransferMutation(MutationMove, []MutationFile{{FromPath: "/old", ToPath: "/new"}}, false)
		}},
		{"copy", func() (ObservedMutation, error) {
			return BuildTransferMutation(MutationCopy, []MutationFile{{FromPath: "/old", ToPath: "/"}}, true)
		}},
		{"delete", func() (ObservedMutation, error) { return BuildDeleteMutation([]string{"123"}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			mutation, err := tt.make()
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != mutation.Route.Path || r.Method != http.MethodPost {
					t.Errorf("wrong method/path %s %s", r.Method, r.URL.Path)
				}
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("body: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"operationId":"operation-fixture","payload":{"message":"accepted"}}`)
			}))
			defer server.Close()
			c, _ := New(fakeSource{c: Credentials{Authorization: "jwt-test"}})
			c.endpoint = server.URL
			r, err := c.ExecuteObservedMutationOffline(context.Background(), mutation, true)
			if err != nil || r.OperationID != "operation-fixture" {
				t.Fatalf("request result %+v: %v", r, err)
			}
			if requests.Load() != 1 {
				t.Fatalf("expected one POST, got %d", requests.Load())
			}
		})
	}
}

func TestMutationReceiptRequiresOperationID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"payload":{"message":"accepted"}}`)
	}))
	defer srv.Close()
	c, _ := New(fakeSource{c: Credentials{Authorization: "jwt-test"}})
	c.endpoint = srv.URL
	m, _ := BuildRenameMutation(10, "test.txt", false)
	if _, err := c.ExecuteObservedMutationOffline(context.Background(), m, true); err == nil {
		t.Fatal("HTTP 200 with missing operationId falsely treated as complete")
	}
}
