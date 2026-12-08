package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func persistentMockWriter(t *testing.T, endpoint, journalDir string) *SandboxWriter {
	t.Helper()
	if err := os.Chmod(journalDir, 0700); err != nil {
		t.Fatal(err)
	}
	w := offlineUploadWriter(t, endpoint)
	var err error
	w.journal, err = openSandboxUploadJournal(safeConcurrentTestRoot, journalDir)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestSandboxJournalUploadLookupFailureRequiresDurableRelease(t *testing.T) {
	const file = safeConcurrentTestRoot + "/lookup.bin"
	for _, breakRelease := range []bool{false, true} {
		t.Run(fmt.Sprintf("release-fails=%t", breakRelease), func(t *testing.T) {
			dir := newRetryingJournalTestDir(t)
			journal := sandboxUploadJournal{dir: dir, root: safeConcurrentTestRoot}
			var gets, posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/files" {
					posts.Add(1)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				gets.Add(1)
				marker := journal.marker(file)
				if _, err := os.Stat(marker); err != nil {
					t.Error("lookup started without durable reservation", err)
				}
				if breakRelease {
					// A nonempty directory at this path makes the unlink fail.
					if err := os.Rename(marker, marker+".saved"); err != nil {
						t.Error(err)
					} else if err = os.Mkdir(marker, 0700); err != nil {
						t.Error(err)
					} else if err = os.WriteFile(filepath.Join(marker, "hold"), []byte{1}, 0600); err != nil {
						t.Error(err)
					}
				}
				w.WriteHeader(http.StatusForbidden)
			}))
			defer server.Close()
			writer := persistentMockWriter(t, server.URL, dir)
			_, err := writer.UploadOwned(t.Context(), file, "application/octet-stream", 1, forbiddenInputReader{})
			if !IsStatus(err, http.StatusForbidden) || errors.Is(err, ErrSandboxUploadNotDispatched) == breakRelease ||
				errors.Is(err, ErrSandboxUploadOutcomeUncertain) != breakRelease {
				t.Fatalf("lookup classification: %v", err)
			}
			if retained, err := journal.contains(file); err != nil || retained != breakRelease {
				t.Fatalf("lookup reservation: retained=%t, %v", retained, err)
			}
			if breakRelease {
				fresh := persistentMockWriter(t, server.URL, dir)
				if _, err = fresh.UploadOwned(t.Context(), file, "application/octet-stream", 1, forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
					t.Fatalf("fresh writer lost failed release quarantine: %v", err)
				}
			}
			if gets.Load() != 1 || posts.Load() != 0 {
				t.Fatalf("lookup traffic expanded: GET=%d POST=%d", gets.Load(), posts.Load())
			}
		})
	}
}

func TestSandboxJournalLostResponseSurvivesWriterRestart(t *testing.T) {
	var gets, sessions atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	journalDir := t.TempDir()
	file := safeConcurrentTestRoot + "/uncertain-opaque-name.bin"
	first := persistentMockWriter(t, server.URL, journalDir)
	_, err := first.Upload(context.Background(), file, "application/octet-stream", 4, strings.NewReader("DATA"))
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !IsStatus(err, 503) {
		t.Fatalf("expected uncertain 503, got %v", err)
	}
	st, err := os.Stat(first.journal.marker(file))
	if err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatalf("marker missing/not private: %v %v", st, err)
	}
	if strings.Contains(filepath.Base(first.journal.marker(file)), "uncertain") {
		t.Fatal("cloud pathname leaked into persistent marker")
	}
	// New writer, fresh in-memory state: must refuse without GET or POST.
	second := persistentMockWriter(t, server.URL, journalDir)
	_, err = second.Upload(context.Background(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || gets.Load() != 1 || sessions.Load() != 1 {
		t.Fatalf("restart repeated upload: err=%v GET=%d POST=%d", err, gets.Load(), sessions.Load())
	}
	status, err := second.InspectUncertainUpload(context.Background(), file, 4)
	if err != nil || status != UploadNotVisible {
		t.Fatalf("read-only reconciliation after restart: %q %v", status, err)
	}
	_, err = second.Upload(context.Background(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || sessions.Load() != 1 {
		t.Fatalf("inspection cleared durable quarantine: %v", err)
	}
	if err := second.Remove(context.Background(), file); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("delete of uncertain file allowed: %v", err)
	}
	// A large declared size must never weaken the persistent 409 quarantine.
	_, err = second.Upload(context.Background(), file, "application/octet-stream", 256<<20, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || sessions.Load() != 1 {
		t.Fatalf("large upload bypassed durable quarantine: %v", err)
	}
}

func TestSandboxJournalCrashBeforeSessionFailsClosed(t *testing.T) {
	j := &sandboxUploadJournal{dir: t.TempDir(), root: safeConcurrentTestRoot}
	file := safeConcurrentTestRoot + "/crash.bin"
	if err := j.acquire(file); err != nil {
		t.Fatal(err)
	}
	// Simulate abrupt process termination after durable prepare, before POST.
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(500)
	}))
	defer server.Close()
	newWriter := persistentMockWriter(t, server.URL, j.dir)
	_, err := newWriter.Upload(context.Background(), file, "application/octet-stream", 1, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || requests.Load() != 0 {
		t.Fatalf("post-crash marker ignored: %v requests=%d", err, requests.Load())
	}
}

func TestSandboxJournalConflictRetainsMarkerAcrossRestart(t *testing.T) {
	var sessions, gets atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			w.WriteHeader(http.StatusConflict)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	file := safeConcurrentTestRoot + "/conflict.bin"
	writer := persistentMockWriter(t, server.URL, dir)
	_, err := writer.Upload(context.Background(), file, "application/octet-stream", 1, strings.NewReader("X"))
	if !IsStatus(err, 409) || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("HTTP 409 must remain ambiguous: %v", err)
	}
	has, err := writer.journal.contains(file)
	if err != nil || !has {
		t.Fatalf("409 may be a retained provider session; marker lost: %v %v", has, err)
	}
	beforeGET := gets.Load()
	for i := 0; i < 3; i++ {
		afterRestart := persistentMockWriter(t, server.URL, dir)
		_, err := afterRestart.Upload(context.Background(), file, "application/octet-stream", 1, forbiddenInputReader{})
		if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
			t.Fatalf("restart %d bypassed 409 journal: %v", i, err)
		}
	}
	if sessions.Load() != 1 || gets.Load() != beforeGET {
		t.Fatalf("409 reopened upload session: GET=%d POST=%d", gets.Load(), sessions.Load())
	}
}

func TestSandboxJournalSuccessfulUploadReleasesMarker(t *testing.T) {
	file := safeConcurrentTestRoot + "/confirmed.bin"
	var visible atomic.Bool
	var sessionPosts, filePosts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			if !visible.Load() {
				emptyRemoteList(w)
				return
			}
			fmt.Fprintf(w, "{\"data\":[{\"id\":99,\"name\":\"confirmed.bin\",\"isFolder\":false,\"filePath\":%q,\"bytes\":4}],\"meta\":{\"current_page\":1,\"last_page\":1,\"total\":1}}", file)
		case "/upload/multisessions":
			sessionPosts.Add(1)
			var request struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Files) != 1 {
				t.Errorf("unexpected session request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			s := request.Files[0]
			fmt.Fprintf(w, "{\"sessions\":[{\"id\":%d,\"sessionId\":\"journal-test-session\",\"size\":%d,\"filePath\":%q,\"fileId\":\"99\"}]}", s.ID, s.Size, s.FilePath)
		case "/upload/file/journal-test-session":
			filePosts.Add(1)
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Errorf("invalid multipart stream: %v", err)
			}
			visible.Store(true)
			fmt.Fprint(w, "{\"message\":\"OK\"}")
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	writer := persistentMockWriter(t, server.URL, dir)
	got, err := writer.Upload(context.Background(), file, "application/octet-stream", 4, strings.NewReader("DATA"))
	if err != nil || got.Bytes != 4 {
		t.Fatalf("confirmed upload failed: entry=%+v err=%v", got, err)
	}
	has, err := writer.journal.contains(file)
	if err != nil || has {
		t.Fatalf("successful upload did not clear marker: %v %v", has, err)
	}
	afterRestart := persistentMockWriter(t, server.URL, dir)
	_, err = afterRestart.Upload(context.Background(), file, "application/octet-stream", 4, forbiddenInputReader{})
	if err == nil || !strings.Contains(err.Error(), "refusing overwrite") || sessionPosts.Load() != 1 || filePosts.Load() != 1 {
		t.Fatalf("post-success overwrite not blocked: %v sessions=%d files=%d", err, sessionPosts.Load(), filePosts.Load())
	}
}

func TestSandboxJournalCrossWriterInFlightMarker(t *testing.T) {
	entered := make(chan struct{})
	finish := make(chan struct{})
	var sessions, gets atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			gets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			if sessions.Add(1) == 1 {
				close(entered)
			}
			select {
			case <-finish:
				w.WriteHeader(http.StatusConflict)
			case <-r.Context().Done():
			}
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	file := safeConcurrentTestRoot + "/parallel.bin"
	first := persistentMockWriter(t, server.URL, dir)
	result := make(chan error, 1)
	go func() {
		_, err := first.Upload(context.Background(), file, "application/octet-stream", 1, strings.NewReader("X"))
		result <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(finish)
		t.Fatal("first writer did not reach session creation")
	}
	second := persistentMockWriter(t, server.URL, dir)
	_, err := second.Upload(context.Background(), file, "application/octet-stream", 1, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || gets.Load() != 1 || sessions.Load() != 1 {
		close(finish)
		t.Fatalf("second writer bypassed lock: %v", err)
	}
	close(finish)
	select {
	case err := <-result:
		if !IsStatus(err, 409) {
			t.Fatalf("initial request: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("initial request did not complete")
	}
}

func TestSandboxJournalRequiresPrivatePersistentDirectory(t *testing.T) {
	c, err := New(fakeSource{c: Credentials{Authorization: "fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"relative/not-valid", filepath.Join(t.TempDir(), "missing")} {
		if _, err := NewSandboxWriterWithJournal(c, safeConcurrentTestRoot, dir); err == nil {
			t.Fatalf("unsafe/missing journal accepted: %q", dir)
		}
	}
	dir := t.TempDir()
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if _, err := NewSandboxWriterWithJournal(c, safeConcurrentTestRoot, dir); err == nil {
			t.Fatal("world-readable journal directory accepted")
		}
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := NewSandboxWriterWithJournal(c, safeConcurrentTestRoot, dir); err != nil {
		t.Fatalf("private directory refused: %v", err)
	}
}

func TestSandboxJournalBlocksRemovingFolderWithUncertainChild(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	j, err := openSandboxUploadJournal(safeConcurrentTestRoot, dir)
	if err != nil {
		t.Fatal(err)
	}
	parent := safeConcurrentTestRoot + "/cycle"
	if err := j.acquire(parent + "/incomplete.bin"); err != nil {
		t.Fatal(err)
	}
	var deletes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			fmt.Fprintf(w, "{\"data\":[{\"id\":66,\"name\":\"cycle\",\"isFolder\":true,\"filePath\":%q}],\"meta\":{\"current_page\":1,\"last_page\":1,\"total\":1}}", parent)
		default:
			deletes.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	writer := persistentMockWriter(t, server.URL, dir)
	if err := writer.Remove(context.Background(), parent); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("uncertain child did not block parent deletion: %v", err)
	}
	if deletes.Load() != 0 {
		t.Fatalf("cloud mutation reached with pending child: %d", deletes.Load())
	}
}

func TestSandboxJournalRequiredForCloudSDKUpload(t *testing.T) {
	client, err := New(fakeSource{c: Credentials{Authorization: "fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	writer, err := NewSandboxWriter(client, safeConcurrentTestRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, err = writer.Upload(context.Background(), safeConcurrentTestRoot+"/no-journal.bin", "application/octet-stream", 1, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadJournalRequired) {
		t.Fatalf("cloud upload without durable journal was allowed: %v", err)
	}
}

func TestSandboxJournalOtherSessionErrorsRemainQuarantined(t *testing.T) {
	for _, code := range []int{http.StatusBadRequest, http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			var gets, sessions atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/files":
					gets.Add(1)
					emptyRemoteList(w)
				case "/upload/multisessions":
					sessions.Add(1)
					w.WriteHeader(code)
				default:
					t.Errorf("unexpected route: %s", r.URL.Path)
				}
			}))
			defer server.Close()
			dir := t.TempDir()
			full := safeConcurrentTestRoot + "/indeterminate.bin"
			first := persistentMockWriter(t, server.URL, dir)
			_, err := first.Upload(context.Background(), full, "application/octet-stream", 1, strings.NewReader("X"))
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !IsStatus(err, code) {
				t.Fatalf("HTTP %d must quarantine: %v", code, err)
			}
			second := persistentMockWriter(t, server.URL, dir)
			_, err = second.Upload(context.Background(), full, "application/octet-stream", 1, forbiddenInputReader{})
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || gets.Load() != 1 || sessions.Load() != 1 {
				t.Fatalf("HTTP %d was retried after restart: %v", code, err)
			}
		})
	}
}

func TestSandboxJournalPersistsMultiGiBExpectedSizeWithoutLargeAllocations(t *testing.T) {
	const size int64 = 8 << 30
	j := &sandboxUploadJournal{dir: t.TempDir(), root: safeConcurrentTestRoot}
	file := safeConcurrentTestRoot + "/multigib.bin"
	if err := j.acquire(file, size); err != nil {
		t.Fatalf("acquire multi-GiB metadata: %v", err)
	}
	record, err := j.info(file)
	if err != nil || record.ExpectedSize != size || record.Version != 2 {
		t.Fatalf("journal did not preserve multi-GiB metadata: %+v %v", record, err)
	}
	found, err := j.contains(file)
	if err != nil || !found {
		t.Fatalf("persistent quarantine disappeared for large file: %v", err)
	}
	if err := j.acquire(file, size); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("re-upload must fail closed for all file sizes: %v", err)
	}
}
