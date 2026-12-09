package sberdisk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMultipartEarlyHTTPStatusRetainedAfterSourceRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		emptyRemoteList(w)
	}))
	defer server.Close()
	writer := offlineUploadWriter(t, server.URL)
	journalDir := t.TempDir()
	if err := os.Chmod(journalDir, 0700); err != nil {
		t.Fatal(err)
	}
	journal, err := openSandboxUploadJournal(safeConcurrentTestRoot, journalDir)
	if err != nil {
		t.Fatal(err)
	}
	writer.journal = journal
	full := safeConcurrentTestRoot + "/early-response.bin"
	payload := bytes.Repeat([]byte("z"), 4096)
	wantSHA := sha256.Sum256(payload)
	var sessions, multipart atomic.Int32
	var completeSource atomic.Bool
	var sourceCheckErr error
	var sourceMarker PendingUploadInfo
	writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		response := func(status int, body string) *http.Response {
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}
		}
		switch r.URL.Path {
		case "/upload/multisessions":
			sessions.Add(1)
			var request struct{ Files []UploadFileSpec }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Files) != 1 || request.Files[0].FilePath != full {
				return nil, errors.New("invalid fixture session request")
			}
			item := request.Files[0]
			return response(http.StatusOK, fmt.Sprintf(`{"sessions":[{"id":%d,"sessionId":"session-fixture","size":%d,"filePath":%q,"fileId":"501"}]}`, item.ID, item.Size, item.FilePath)), nil
		case "/upload/file/session-fixture":
			multipart.Add(1)
			// Read exactly the file header and bytes, without consuming the
			// trailing path field. The producer persists its full source SHA,
			// then closing the pipe makes that trailing write fail.
			header := make([]byte, 0, 512)
			one := make([]byte, 1)
			for !bytes.HasSuffix(header, []byte("\r\n\r\n")) && len(header) < 2048 {
				if _, err := io.ReadFull(r.Body, one); err != nil {
					return nil, err
				}
				header = append(header, one[0])
			}
			if len(header) >= 2048 || !bytes.Contains(header, []byte(`name="file"`)) {
				return nil, errors.New("invalid fixture multipart header")
			}
			if n, err := io.CopyN(io.Discard, r.Body, int64(len(payload))); err != nil || n != int64(len(payload)) {
				return nil, errors.New("fixture source not fully read")
			}
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				info, err := journal.info(full)
				sourceMarker, sourceCheckErr = info, err
				if err == nil && info.SourceSHA256 == hex.EncodeToString(wantSHA[:]) {
					completeSource.Store(true)
					break
				}
				time.Sleep(time.Millisecond)
			}
			_ = r.Body.Close()
			return response(http.StatusServiceUnavailable, `{"message":"fixture early refusal"}`), nil
		default:
			return nil, errors.New("unexpected fixture route")
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = writer.Upload(ctx, full, "application/octet-stream", int64(len(payload)), bytes.NewReader(payload))
	var protocol *UploadProtocolError
	if !completeSource.Load() || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !IsStatus(err, http.StatusServiceUnavailable) ||
		!errors.As(err, &protocol) || protocol.Stage != "multipart_trailer" || protocol.Kind != "write" {
		t.Fatalf("early HTTP status or stream uncertainty lost: source_complete=%t marker_version=%d marker_sha256_present=%t marker_error=%v status503=%t protocol=%v error=%v", completeSource.Load(), sourceMarker.Version, sourceMarker.SourceSHA256 != "", sourceCheckErr, IsStatus(err, http.StatusServiceUnavailable), protocol, err)
	}
	marker, err := journal.info(full)
	if err != nil || marker.ExpectedSize != int64(len(payload)) || marker.SourceSHA256 != hex.EncodeToString(wantSHA[:]) {
		t.Fatal("full source marker not retained", err)
	}
	_, retryErr := writer.Upload(ctx, full, "application/octet-stream", int64(len(payload)), forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) || sessions.Load() != 1 || multipart.Load() != 1 {
		t.Fatal("uncertain multipart was replayed")
	}
}

func TestUploadJournalChecksumReplacementWithConcurrentReaders(t *testing.T) {
	journalDir := newRetryingJournalTestDir(t)
	if err := os.Chmod(journalDir, 0700); err != nil {
		t.Fatal(err)
	}
	journal, err := openSandboxUploadJournal(safeConcurrentTestRoot, journalDir)
	if err != nil {
		t.Fatal(err)
	}
	full := safeConcurrentTestRoot + "/checksum-replacement.bin"
	if err := journal.acquire(full, 4096); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("fixture"))
	checksum := hex.EncodeToString(sum[:])
	baseline := safeConcurrentTestRoot + "/checksum-baseline.bin"
	if err := journal.acquire(baseline, 4096); err != nil {
		t.Fatal(err)
	}
	if err := journal.setSourceChecksum(baseline, checksum); err != nil {
		t.Fatalf("atomic checksum replacement failed without concurrent readers: %v", err)
	}
	t.Cleanup(func() {
		if err := journal.release(full); err != nil {
			t.Errorf("release checksum marker: %v", err)
		}
		if err := journal.release(baseline); err != nil {
			t.Errorf("release baseline marker: %v", err)
		}
	})
	stop := make(chan struct{})
	started := make(chan struct{})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		firstRead := true
		for {
			select {
			case <-stop:
				return
			default:
				if _, err := journal.info(full); err != nil {
					return
				}
				if firstRead {
					close(started)
					firstRead = false
				}
			}
		}
	}()
	<-started
	if err := journal.setSourceChecksum(full, checksum); err != nil {
		close(stop)
		<-readerDone
		t.Fatalf("atomic checksum replacement failed with concurrent readers: %v", err)
	}
	close(stop)
	<-readerDone
	info, err := journal.info(full)
	if err != nil || info.SourceSHA256 != checksum {
		t.Fatalf("checksum proof not visible after replacement: digest_present=%t err=%v", info.SourceSHA256 != "", err)
	}
}

func TestUploadJournalInspectionSerializesCompleteMarkerStates(t *testing.T) {
	journalDir := t.TempDir()
	if err := os.Chmod(journalDir, 0700); err != nil {
		t.Fatal(err)
	}
	journal, err := openSandboxUploadJournal(safeConcurrentTestRoot, journalDir)
	if err != nil {
		t.Fatal(err)
	}
	full := safeConcurrentTestRoot + "/inspection-race.bin"
	sum := sha256.Sum256([]byte("fixture"))
	checksum := hex.EncodeToString(sum[:])
	start := make(chan struct{})
	errorsSeen := make(chan error, 16)
	var readers sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			<-start
			for i := 0; i < 250; i++ {
				if _, err := journal.list(); err != nil {
					errorsSeen <- err
					return
				}
				if _, err := journal.hasAnyPending(t.Context()); err != nil {
					errorsSeen <- err
					return
				}
				if _, err := journal.contains(full); err != nil {
					errorsSeen <- err
					return
				}
			}
		}()
	}
	close(start)
	for i := 0; i < 100; i++ {
		if err := journal.acquire(full, 4096); err != nil {
			t.Fatal(err)
		}
		if err := journal.setSourceChecksum(full, checksum); err != nil {
			t.Fatal(err)
		}
		if err := journal.recordMultipartAcknowledgment(full); err != nil {
			t.Fatal(err)
		}
		if err := journal.release(full); err != nil {
			t.Fatal(err)
		}
	}
	readers.Wait()
	close(errorsSeen)
	for err := range errorsSeen {
		t.Errorf("journal inspection observed a partial marker: %v", err)
	}
}

func TestUploadJournalPersistentWindowsHandleFailsClosed(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows file sharing semantics")
	}
	journalDir := newRetryingJournalTestDir(t)
	journal, err := openSandboxUploadJournal(safeConcurrentTestRoot, journalDir)
	if err != nil {
		t.Fatal(err)
	}
	full := safeConcurrentTestRoot + "/persistent-reader.bin"
	if err := journal.acquire(full, 4096); err != nil {
		t.Fatal(err)
	}
	handle, err := os.Open(journal.marker(full))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("fixture"))
	checksum := hex.EncodeToString(sum[:])
	if err := journal.setSourceChecksum(full, checksum); err == nil {
		_ = handle.Close()
		t.Fatal("persistent external marker handle unexpectedly allowed replacement")
	}
	info, inspectErr := journal.info(full)
	if inspectErr != nil || info.SourceSHA256 != "" {
		_ = handle.Close()
		t.Fatalf("failed replacement changed the old marker: checksum_present=%t err=%v", info.SourceSHA256 != "", inspectErr)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	if err := journal.setSourceChecksum(full, checksum); err != nil {
		t.Fatalf("replacement did not succeed after external handle closed: %v", err)
	}
	if err := journal.release(full); err != nil {
		t.Fatal(err)
	}
}

func newRetryingJournalTestDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		return t.TempDir()
	}
	dir, err := os.MkdirTemp("", "sberdisk-journal-handle-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		deadline := time.Now().Add(2 * time.Second)
		for {
			if err := os.RemoveAll(dir); err == nil {
				return
			} else if time.Now().After(deadline) {
				t.Errorf("remove Windows journal test directory: %v", err)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
	return dir
}

const safeConcurrentTestRoot = "/_go_sberdisk_rwtest_testconcurrency2026"

type blockedUploadSource struct {
	ctx     context.Context
	entered chan struct{}
}

func (s *blockedUploadSource) Read([]byte) (int, error) {
	close(s.entered)
	<-s.ctx.Done()
	return 0, s.ctx.Err()
}

func TestMultipartTransportFailureCancelsOwnedSourceBeforeJoining(t *testing.T) {
	owner := strings.Repeat("a", 64)
	writer, full, payload, posts := ownedUploadFixtureWithOwner(t, false, owner)
	sourceCtx, cancelSource := context.WithCancel(t.Context())
	defer cancelSource()
	source := &blockedUploadSource{ctx: sourceCtx, entered: make(chan struct{})}
	next := writer.c.uploadHTTPClient.Transport
	failed := make(chan struct{})
	var multipartRequests atomic.Int32
	writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(r.URL.Path, "/upload/file/") {
			return next.RoundTrip(r)
		}
		multipartRequests.Add(1)
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil {
			return nil, err
		}
		if _, err := multipart.NewReader(r.Body, params["boundary"]).NextPart(); err != nil {
			return nil, err
		}
		select {
		case <-source.entered:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		close(failed)
		return nil, os.ErrDeadlineExceeded
	})
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	upload := WithMultipartSourceCancel(ctx, cancelSource)
	result := make(chan error, 1)
	go func() {
		_, err := writer.UploadOwnedFor(upload, full, "application/octet-stream", owner, int64(len(payload)), source)
		result <- err
	}()
	select {
	case <-failed:
	case err := <-result:
		t.Fatal("multipart did not start", err)
	case <-ctx.Done():
		t.Fatal("multipart did not reach the failure boundary")
	}
	select {
	case err := <-result:
		var transport *UploadTransportError
		var progress *MultipartSourceProgress
		if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &transport) ||
			transport.Stage != "multipart" || transport.Kind != "timeout" ||
			!errors.As(err, &progress) || ctx.Err() != nil || sourceCtx.Err() != context.Canceled {
			t.Fatalf("transport failure or source cancellation lost: %v", err)
		}
		if reading, observed := progress.ReadingAtTransportFailure(); !observed || !reading {
			t.Fatal("source read was not sampled before the SDK canceled it")
		}
	case <-time.After(2 * time.Second):
		cancelSource()
		<-result
		t.Fatal("upload waited for a source read after the transport failed")
	}
	pending, err := ReadSandboxPendingUpload(writer.journal.root, writer.journal.dir, full)
	if err != nil || pending.Version != 3 || pending.OwnerSHA256 != owner || pending.SourceSHA256 != "" {
		t.Fatal("uncertain pending evidence changed", err)
	}
	_, err = writer.UploadOwnedFor(ctx, full, "application/octet-stream", owner, int64(len(payload)), forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 1 || multipartRequests.Load() != 1 {
		t.Fatal("uncertain multipart was replayed", err)
	}
}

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
	// Even in this legacy offline-only writer without a disk journal,
	// a 409 must quarantine the pathname IN MEMORY. The server's
	// conflict response is NOT proof that its previous session expired.
	_, err := writer.Upload(context.Background(), full, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("409 quarantine bypassed: %v", err)
	}
	if sessions.Load() != 1 || listings.Load() != 1 || multipart.Load() != 0 {
		t.Fatal("409 triggered a duplicate session or metadata GET")
	}
}

// Cancellation after the multipart POST starts must stop streaming, persist
// quarantine, and never transmit another session after writer restart.
func TestSandboxMultipartCancelNoBlindRetry(t *testing.T) {
	for _, tc := range []struct {
		name string
		h2   bool
	}{{name: "http1"}, {name: "http2", h2: true}} {
		t.Run(tc.name, func(t *testing.T) {
			testSandboxMultipartCancelNoBlindRetry(t, tc.h2)
		})
	}
}

func testSandboxMultipartCancelNoBlindRetry(t *testing.T, useHTTP2 bool) {
	t.Helper()
	started := make(chan struct{})
	var gets, sessionPosts, filePosts atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if useHTTP2 && r.ProtoMajor != 2 {
			t.Errorf("expected HTTP/2 request, got %s", r.Proto)
		}
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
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
	server.EnableHTTP2 = useHTTP2
	if useHTTP2 {
		server.StartTLS()
	} else {
		server.Start()
	}
	defer server.Close()
	journalDir := t.TempDir()
	writer := persistentMockWriter(t, server.URL, journalDir)
	if useHTTP2 {
		client := server.Client()
		writer.c.httpClient = client
		writer.c.freshHTTPClient = client
		writer.c.uploadHTTPClient = client
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := writer.UploadOwned(ctx, safeConcurrentTestRoot+"/cancel.bin",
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
	// Reopen the durable journal as a new process would; an in-memory guard is
	// insufficient evidence that a restart cannot repeat the uncertain POST.
	fresh := persistentMockWriter(t, server.URL, journalDir)
	_, retryErr := fresh.UploadOwned(context.Background(), safeConcurrentTestRoot+"/cancel.bin",
		"application/octet-stream", 1<<20, forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("cancellation must quarantine ambiguous outcome: %v", retryErr)
	}
	if gets.Load() != 1 || sessionPosts.Load() != 1 || filePosts.Load() != 1 {
		t.Fatalf("restart retry performed network traffic GET=%d sessions=%d files=%d",
			gets.Load(), sessionPosts.Load(), filePosts.Load())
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
	// Even after a fresh caller context, a second POST to this exact path
	// must be refused while the outcome of the previous session is unknown.
	_, retryErr := writer.Upload(context.Background(), safeConcurrentTestRoot+"/503.bin",
		"application/octet-stream", 32, forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("unsafe retry not quarantined: %v", retryErr)
	}
	if sessions.Load() != 1 || files.Load() != 1 {
		t.Fatal("second attempt repeated an uncertain upload")
	}
	// Missing from GET /files is NOT proof that the server cancelled its
	// upload session. A read-only inspection must retain quarantine.
	status, inspectErr := writer.InspectUncertainUpload(context.Background(),
		safeConcurrentTestRoot+"/503.bin", 32)
	if inspectErr != nil || status != UploadNotVisible {
		t.Fatalf("unexpected reconciliation status %q, err=%v", status, inspectErr)
	}
	_, retryErr = writer.Upload(context.Background(), safeConcurrentTestRoot+"/503.bin",
		"application/octet-stream", 32, forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("inspection incorrectly cleared uncertain-upload quarantine")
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

func TestSandboxSessionHTTP503QuarantinesWithoutMultipart(t *testing.T) {
	var sessions, files, gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/upload/file/session-any":
			files.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected route: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	writer := offlineUploadWriter(t, srv.URL)
	file := safeConcurrentTestRoot + "/session503.bin"
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", 4, strings.NewReader("1234"))
	if !IsStatus(err, http.StatusServiceUnavailable) || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("session 503 must be quarantined: %v", err)
	}
	_, retryErr := writer.Upload(context.Background(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("session 503 was retried: %v", retryErr)
	}
	if sessions.Load() != 1 || files.Load() != 0 || gets.Load() != 1 {
		t.Fatalf("unexpected extra network calls: sessions=%d file=%d gets=%d",
			sessions.Load(), files.Load(), gets.Load())
	}
}

func TestSandboxReconciliationOnlyReadsMetadataNeverClearsQuarantine(t *testing.T) {
	const n int64 = 4
	file := safeConcurrentTestRoot + "/reconcile.bin"
	var sessionPosts, filePosts, gets atomic.Int32
	var state atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			if state.Load() == 0 {
				emptyRemoteList(w)
				return
			}
			size := n
			if state.Load() == 2 {
				size = n - 1
			}
			fmt.Fprintf(w, `{"data":[{"id":200,"name":"reconcile.bin","filePath":%q,"isFolder":false,"bytes":%d}],"meta":{"current_page":1,"last_page":1,"total":1}}`, file, size)
		case "/upload/multisessions":
			sessionPosts.Add(1)
			var body struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Files) != 1 {
				t.Errorf("bad multipart session request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			f := body.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"reconcile-test","size":%d,"filePath":%q,"fileId":"200"}]}`, f.ID, f.Size, f.FilePath)
		case "/upload/file/reconcile-test":
			filePosts.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Errorf("unexpected route: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	writer := offlineUploadWriter(t, srv.URL)
	if _, err := writer.InspectUncertainUpload(context.Background(), file, n); err == nil {
		t.Fatal("inspection without an uncertain upload should fail")
	}
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", n, strings.NewReader("DATA"))
	if !IsStatus(err, http.StatusServiceUnavailable) || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("uncertain POST not detected: %v", err)
	}
	for _, tc := range []struct {
		state int32
		want  UploadReconciliationStatus
	}{
		{0, UploadNotVisible},
		{1, UploadMetadataMatch},
		{2, UploadMetadataMismatch},
	} {
		state.Store(tc.state)
		got, inspectErr := writer.InspectUncertainUpload(context.Background(), file, n)
		if inspectErr != nil || got != tc.want {
			t.Fatalf("reconciliation state %d got=%s err=%v expected=%s",
				tc.state, got, inspectErr, tc.want)
		}
		_, retryErr := writer.Upload(context.Background(), file, "application/octet-stream", n, forbiddenInputReader{})
		if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) {
			t.Fatalf("inspection must not clear quarantine in state %d: %v", tc.state, retryErr)
		}
	}
	if sessionPosts.Load() != 1 || filePosts.Load() != 1 || gets.Load() != 4 {
		t.Fatalf("read-only inspection mutated cloud: sessions=%d files=%d gets=%d",
			sessionPosts.Load(), filePosts.Load(), gets.Load())
	}
}

func TestSandboxLostSessionResponseQuarantinesPath(t *testing.T) {
	var sessions, files, gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			// Simulate server processing a session request but losing its
			// response on the wire: caller cannot prove reservation rolled back.
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Errorf("hijack failed: %v", err)
				return
			}
			_ = conn.Close()
		case "/upload/file/":
			files.Add(1)
		default:
			t.Errorf("unexpected request route %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	writer := offlineUploadWriter(t, srv.URL)
	file := safeConcurrentTestRoot + "/lost-session.bin"
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", 4, strings.NewReader("DATA"))
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("lost create-session response must be uncertain: %v", err)
	}
	_, retryErr := writer.Upload(context.Background(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) ||
		gets.Load() != 1 || sessions.Load() != 1 || files.Load() != 0 {
		t.Fatalf("lost response led to repeat: err=%v GET=%d sessions=%d file=%d",
			retryErr, gets.Load(), sessions.Load(), files.Load())
	}
}

func TestSandboxTruncatedSessionResponseQuarantinesPath(t *testing.T) {
	var sessions, gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Errorf("hijack failed: %v", err)
				return
			}
			// The provider accepted the request and began a success response,
			// but the body is cut before a complete session can be recovered.
			_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 64\r\nConnection: close\r\n\r\n{\"sessions\":[")
			_ = conn.Close()
		default:
			t.Errorf("unexpected request route %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	writer := offlineUploadWriter(t, srv.URL)
	file := safeConcurrentTestRoot + "/truncated-session-response.bin"
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", 4, strings.NewReader("DATA"))
	var protocol *UploadProtocolError
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &protocol) ||
		protocol.Stage != "session_response" {
		t.Fatalf("truncated successful response must remain uncertain: %v", err)
	}
	_, retryErr := writer.Upload(context.Background(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) || gets.Load() != 1 || sessions.Load() != 1 {
		t.Fatalf("truncated response led to mutation replay: err=%v GET=%d sessions=%d",
			retryErr, gets.Load(), sessions.Load())
	}
}

func TestSandboxTruncatedHTTP2SessionResponseQuarantinesPath(t *testing.T) {
	var sessions, gets, http2Sessions atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			if r.ProtoMajor == 2 {
				http2Sessions.Add(1)
			} else {
				t.Errorf("session POST did not use HTTP/2: %s", r.Proto)
			}
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Errorf("read session request: %v", err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			flusher, ok := w.(http.Flusher)
			if !ok {
				t.Error("HTTP/2 response writer does not support flush")
				return
			}
			flusher.Flush()
			_, _ = io.WriteString(w, `{"sessions":[`)
			flusher.Flush()
			panic(http.ErrAbortHandler)
		default:
			t.Errorf("unexpected request route %s", r.URL.Path)
		}
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	writer := offlineUploadWriter(t, srv.URL)
	testClient := srv.Client()
	writer.c.httpClient = testClient
	writer.c.uploadHTTPClient = testClient
	file := safeConcurrentTestRoot + "/truncated-http2-session-response.bin"
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", 4, strings.NewReader("DATA"))
	var protocol *UploadProtocolError
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &protocol) ||
		protocol.Stage != "session_response" || sessions.Load() != 1 || http2Sessions.Load() != 1 {
		t.Fatalf("truncated HTTP/2 success response must remain uncertain: sessions=%d h2=%d error=%v",
			sessions.Load(), http2Sessions.Load(), err)
	}
	_, retryErr := writer.Upload(context.Background(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) || gets.Load() != 1 || sessions.Load() != 1 {
		t.Fatalf("truncated HTTP/2 response led to mutation replay: err=%v GET=%d sessions=%d",
			retryErr, gets.Load(), sessions.Load())
	}
}

func TestSandboxLostMultipartResponseDoesNotLeakSessionID(t *testing.T) {
	const secretSessionID = "secretUPLOADsessionID999"
	var sessions, files atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			var req struct {
				Files []UploadFileSpec `json:"files"`
			}
			if e := json.NewDecoder(r.Body).Decode(&req); e != nil || len(req.Files) != 1 {
				t.Errorf("bad session request: %v", e)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			s := req.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"%s","size":%d,"filePath":%q,"fileId":"77"}]}`,
				s.ID, secretSessionID, s.Size, s.FilePath)
		case "/upload/file/" + secretSessionID:
			files.Add(1)
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Error("multipart request did not reach the response boundary", err)
			}
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Errorf("failed hijack: %v", err)
				return
			}
			_ = conn.Close()
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	writer := offlineUploadWriter(t, srv.URL)
	file := safeConcurrentTestRoot + "/lost-response.bin"
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", 8, strings.NewReader("abcdefgh"))
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("connection lost in multipart upload must be quarantined: %v", err)
	}
	if strings.Contains(err.Error(), secretSessionID) ||
		strings.Contains(err.Error(), "fixture-no-secret") {
		t.Fatal("session identifier or authentication cookie leaked to error")
	}
	var diagnostic *UploadTransportError
	if !errors.As(err, &diagnostic) || diagnostic.Stage != "multipart" {
		t.Fatalf("multipart failure lost its safe stage: %v", err)
	}
	var progress *MultipartSourceProgress
	if !errors.As(err, &progress) || progress.ReadBytes != 8 {
		t.Fatal("completed local source count missing", err)
	}
	if reading, observed := progress.ReadingAtTransportFailure(); !observed || reading {
		t.Fatal("lost response was reported as an unfinished source read")
	}
	_, err = writer.Upload(context.Background(), file, "application/octet-stream", 8, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) ||
		sessions.Load() != 1 || files.Load() != 1 {
		t.Fatalf("multipart transport was retried: err=%v session=%d file=%d",
			err, sessions.Load(), files.Load())
	}
}

func TestSandboxMultipartBodyResetQuarantinesPath(t *testing.T) {
	const payloadSize = 4 << 20
	const providerReadBytes = 32 << 10
	var sessions, bodies atomic.Int32
	var received atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			var request struct{ Files []UploadFileSpec }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Files) != 1 {
				t.Errorf("invalid session request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			file := request.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"body-cut-session","size":%d,"filePath":%q,"fileId":"77"}]}`,
				file.ID, file.Size, file.FilePath)
		case "/upload/file/body-cut-session":
			bodies.Add(1)
			parts, err := r.MultipartReader()
			if err != nil {
				t.Errorf("multipart reader: %v", err)
				return
			}
			part, err := parts.NextPart()
			if err != nil {
				t.Errorf("multipart file part: %v", err)
				return
			}
			n, err := io.CopyN(io.Discard, part, providerReadBytes)
			if err != nil || n != providerReadBytes {
				t.Errorf("read partial multipart body: bytes=%d error=%v", n, err)
				return
			}
			received.Store(n)
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Errorf("hijack failed: %v", err)
				return
			}
			_ = conn.Close()
		default:
			t.Errorf("unexpected request route %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	writer := offlineUploadWriter(t, srv.URL)
	file := safeConcurrentTestRoot + "/multipart-body-cut.bin"
	payload := bytes.Repeat([]byte("m"), payloadSize)
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", int64(len(payload)), bytes.NewReader(payload))
	var transport *UploadTransportError
	var progress *MultipartSourceProgress
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &transport) ||
		transport.Stage != "multipart" || !errors.As(err, &progress) ||
		received.Load() != providerReadBytes || received.Load() >= payloadSize ||
		progress.ReadBytes <= 0 || progress.ReadBytes > payloadSize {
		t.Fatalf("partial multipart body reset was not quarantined: received=%d progress=%+v error=%v",
			received.Load(), progress, err)
	}
	_, retryErr := writer.Upload(context.Background(), file, "application/octet-stream", int64(len(payload)), forbiddenInputReader{})
	if !errors.Is(retryErr, ErrSandboxUploadOutcomeUncertain) || sessions.Load() != 1 || bodies.Load() != 1 {
		t.Fatalf("partial multipart body reset led to replay: err=%v session=%d multipart=%d",
			retryErr, sessions.Load(), bodies.Load())
	}
}
