package sberdisk

import (
	"bytes"
	"context"
	"encoding/json"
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

const safeConcurrentTestRoot = "/_go_sberdisk_rwtest_testconcurrency2026"

func offlineUploadWriter(t *testing.T, url string) *SandboxWriter {
	t.Helper()
	client, err := New(fakeSource{c: Credentials{Authorization: "fixture-no-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	client.endpoint = url
	client.uploadEndpoint = url
	return &SandboxWriter{c: client, root: safeConcurrentTestRoot, offlineTest: true}
}

func emptyRemoteList(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
}

// A cloud listing is not a distributed lock. Overlapping uploads of the
// exact same path on one writer must not both create upload sessions.
func TestSandboxSamePathConcurrentUploadRejectedBeforeNetwork(t *testing.T) {
	entered := make(chan struct{})
	unblock := make(chan struct{})
	var listings, sessions, multipart atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			listings.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			if sessions.Add(1) == 1 {
				close(entered)
			}
			select {
			case <-unblock:
				w.WriteHeader(http.StatusConflict)
			case <-r.Context().Done():
				return
			}
		case "/upload/file/session-fixture":
			multipart.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request route: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writer := offlineUploadWriter(t, server.URL)
	full := safeConcurrentTestRoot + "/same-name.bin"
	first := make(chan error, 1)
	go func() {
		_, err := writer.Upload(context.Background(), full, "application/octet-stream", 4, strings.NewReader("test"))
		first <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(unblock)
		t.Fatal("first upload never reached session endpoint")
	}
	_, duplicateErr := writer.Upload(context.Background(), full, "application/octet-stream", 4, strings.NewReader("test"))
	if duplicateErr == nil || !strings.Contains(duplicateErr.Error(), "already in progress") {
		close(unblock)
		t.Fatalf("duplicate in-flight upload was not refused: %v", duplicateErr)
	}
	if listings.Load() != 1 || sessions.Load() != 1 || multipart.Load() != 0 {
		close(unblock)
		t.Fatal("duplicate triggered network activity")
	}
	close(unblock)
	select {
	case err := <-first:
		if !IsStatus(err, http.StatusConflict) {
			t.Fatalf("first request: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first upload did not finish")
	}
	// Lock must be released on *any* error. A later attempt gets its own
	// session rather than a permanent locally blocked filename.
	_, err := writer.Upload(context.Background(), full, "application/octet-stream", 4, strings.NewReader("test"))
	if !IsStatus(err, http.StatusConflict) {
		t.Fatalf("upload path remained locked after error: %v", err)
	}
	if sessions.Load() != 2 || listings.Load() != 2 || multipart.Load() != 0 {
		t.Fatal("unexpected session retry or multipart upload")
	}
}

// Cancellation after the multipart POST starts must stop streaming and not
// automatically create or transmit any second upload session.
func TestSandboxMultipartCancelNoBlindRetry(t *testing.T) {
	started := make(chan struct{})
	var sessionPosts, filePosts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessionPosts.Add(1)
			var request struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Files) != 1 {
				t.Errorf("invalid session request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			item := request.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"session-cancel","size":%d,"filePath":%q,"fileId":"1001"}]}`, item.ID, item.Size, item.FilePath)
		case "/upload/file/session-cancel":
			if filePosts.Add(1) == 1 {
				close(started)
			}
			_, _ = io.CopyN(io.Discard, r.Body, 1024)
			// A server that stops consuming a request body does not always
			// observe the client disconnect promptly. Bound the mock's own
			// wait so httptest.Server.Close never hangs on an active handler.
			select {
			case <-r.Context().Done():
			case <-time.After(400 * time.Millisecond):
			}
			w.WriteHeader(http.StatusRequestTimeout)
		default:
			t.Errorf("unexpected route: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writer := offlineUploadWriter(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := writer.Upload(ctx, safeConcurrentTestRoot+"/cancel.bin",
			"application/octet-stream", 1<<20, bytes.NewReader(bytes.Repeat([]byte("X"), 1<<20)))
		result <- err
	}()
	select {
	case <-started:
		cancel()
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("multipart request was not started")
	}
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("upload succeeded after context cancellation")
		}
		if !errors.Is(err, context.Canceled) && !strings.Contains(err.Error(), "canceled") {
			t.Fatalf("unexpected cancellation result: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation left an upload goroutine blocked")
	}
	if sessionPosts.Load() != 1 || filePosts.Load() != 1 {
		t.Fatalf("unsafe blind retry after cancellation sessions=%d filePosts=%d",
			sessionPosts.Load(), filePosts.Load())
	}
}

func TestSandboxPreCancelledContextZeroRequests(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	writer := offlineUploadWriter(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := writer.Upload(ctx, safeConcurrentTestRoot+"/cancelled.bin",
		"application/octet-stream", 4, strings.NewReader("test"))
	if !errors.Is(err, context.Canceled) || count.Load() != 0 {
		t.Fatalf("cancelled context should not access cloud: err=%v networkCalls=%d", err, count.Load())
	}
}

func TestSandboxMultipartHTTP503NeverRetried(t *testing.T) {
	var sessions, files atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			var request struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Files) != 1 {
				t.Errorf("bad session request: %v", err)
				return
			}
			s := request.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"session-503","size":%d,"filePath":%q,"fileId":"23"}]}`, s.ID, s.Size, s.FilePath)
		case "/upload/file/session-503":
			files.Add(1)
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Errorf("failed to read file request: %v", err)
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"secret":"not-in-error"}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writer := offlineUploadWriter(t, server.URL)
	_, err := writer.Upload(context.Background(), safeConcurrentTestRoot+"/503.bin",
		"application/octet-stream", 32, strings.NewReader(strings.Repeat("x", 32)))
	if !IsStatus(err, http.StatusServiceUnavailable) {
		t.Fatalf("expected HTTP 503, got %v", err)
	}
	if strings.Contains(err.Error(), "not-in-error") {
		t.Fatal("server response leaked")
	}
	if sessions.Load() != 1 || files.Load() != 1 {
		t.Fatalf("multipart POST was retried sessions=%d files=%d", sessions.Load(), files.Load())
	}
}

func TestSandboxShortSourceDoesNotPretendSuccess(t *testing.T) {
	var sessions, files atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			var req struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Files) != 1 {
				t.Errorf("bad session request: %v", err)
				return
			}
			s := req.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"short-source","size":%d,"filePath":%q,"fileId":"23"}]}`, s.ID, s.Size, s.FilePath)
		case "/upload/file/short-source":
			files.Add(1)
			// HTTP body ends before declared Content-Length. Handler can get
			// unexpected EOF; it must never acknowledge a valid cloud file.
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusBadRequest)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	writer := offlineUploadWriter(t, server.URL)
	_, err := writer.Upload(context.Background(), safeConcurrentTestRoot+"/short.bin",
		"application/octet-stream", 64, strings.NewReader("too short"))
	if err == nil {
		t.Fatal("declared 64 bytes but 9-byte reader was marked success")
	}
	if sessions.Load() != 1 || files.Load() > 1 {
		t.Fatalf("unexpected network retry sessions=%d filePosts=%d", sessions.Load(), files.Load())
	}
	if errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected cancellation: %v", err)
	}
}

type forbiddenInputReader struct{}

func (forbiddenInputReader) Read([]byte) (int, error) {
	panic("attempted to read source for a forbidden overwrite")
}

// Overwrite is not just disabled in rclone Object.Update: it is rejected
// by the SDK before a new upload session, even when a caller uses Upload directly.
func TestSandboxPreExistingFileIsNeverOverwritten(t *testing.T) {
	var mutations atomic.Int32
	target := safeConcurrentTestRoot + "/already.bin"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/files" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"data":[{"id":900,"name":"already.bin","filePath":%q,"isFolder":false,"bytes":32}],"meta":{"current_page":1,"last_page":1,"total":1}}`, safeConcurrentTestRoot)
			return
		}
		mutations.Add(1)
		t.Errorf("overwriting an existing file called %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusConflict)
	}))
	defer srv.Close()
	writer := offlineUploadWriter(t, srv.URL)
	_, err := writer.Upload(context.Background(), target, "application/octet-stream", 32, forbiddenInputReader{})
	if err == nil || !strings.Contains(err.Error(), "refusing overwrite") {
		t.Fatalf("existing cloud file should block upload before source read: %v", err)
	}
	if mutations.Load() != 0 {
		t.Fatal("existing file triggered an upload mutation")
	}
}
