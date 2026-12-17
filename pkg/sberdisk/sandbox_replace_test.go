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
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/filelock"
	"github.com/SensNyaha/sberdisk-DAV/internal/testtemp"
)

type replaceFixture struct {
	mu       sync.Mutex
	root     string
	entries  map[string]Entry
	bytes    map[int64][]byte
	sessions map[string]struct {
		spec UploadFileSpec
		id   int64
	}
	next                      int64
	renames, uploads, deletes int
	failRename                int
	rejectRename              int
	lists, rejectList         int
	corrupt                   bool
	changeOriginalRevision    bool
	onRename                  func(int)
	requests                  int
}

func newReplaceFixture(t *testing.T, failRename int, corrupt bool) (*SandboxWriter, *replaceFixture) {
	t.Helper()
	return newReplaceFixtureAt(t, "/_go_sberdisk_rwtest_replace123fixture", "file.bin", failRename, corrupt)
}

func newReplaceFixtureAt(t *testing.T, root, filename string, failRename int, corrupt bool) (*SandboxWriter, *replaceFixture) {
	t.Helper()
	dir := testtemp.Dir(t)
	entries := map[string]Entry{path.Join(root, filename): {ID: 10, Name: filename, FilePath: root, Bytes: 11}}
	if root != "/" {
		entries[root] = Entry{ID: 1, Name: path.Base(root), FilePath: "/", IsFolder: true}
	}
	f := &replaceFixture{root: root, entries: entries, bytes: map[int64][]byte{10: []byte("old-content")}, sessions: map[string]struct {
		spec UploadFileSpec
		id   int64
	}{}, next: 10, failRename: failRename, corrupt: corrupt}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.requests++
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/files":
			f.lists++
			if f.lists == f.rejectList {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var list []Entry
			for full, e := range f.entries {
				if path.Dir(full) == r.URL.Query().Get("parent") {
					list = append(list, e)
				}
			}
			if list == nil {
				list = []Entry{}
			}
			json.NewEncoder(w).Encode(map[string]any{"data": list, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(list)}})
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/download/file/"):
			id, _ := strconv.ParseInt(path.Base(r.URL.Path), 10, 64)
			p, ok := f.bytes[id]
			if !ok {
				w.WriteHeader(404)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(p)
			if f.changeOriginalRevision && id == 10 {
				full := path.Join(f.root, "file.bin")
				entry := f.entries[full]
				entry.ChangedAt = "second-revision"
				f.entries[full] = entry
			}
		case r.Method == "POST" && r.URL.Path == "/upload/multisessions":
			var input struct{ Files []UploadFileSpec }
			if json.NewDecoder(r.Body).Decode(&input) != nil || len(input.Files) != 1 {
				w.WriteHeader(400)
				return
			}
			spec := input.Files[0]
			if spec.AutoRename {
				t.Error("unexpected auto rename")
			}
			if _, ok := f.entries[spec.FilePath]; ok {
				w.WriteHeader(409)
				return
			}
			f.next++
			sid := fmt.Sprintf("session-%d", f.next)
			f.sessions[sid] = struct {
				spec UploadFileSpec
				id   int64
			}{spec, f.next}
			json.NewEncoder(w).Encode(UploadSessionsResponse{Sessions: []UploadSession{{ID: spec.ID, SessionID: sid, Size: spec.Size, FilePath: spec.FilePath, FileID: strconv.FormatInt(f.next, 10)}}})
		case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/upload/file/"):
			u, ok := f.sessions[path.Base(r.URL.Path)]
			if !ok {
				w.WriteHeader(404)
				return
			}
			mr, e := r.MultipartReader()
			if e != nil {
				w.WriteHeader(400)
				return
			}
			part, e := mr.NextPart()
			if e != nil || part.FormName() != "file" {
				w.WriteHeader(400)
				return
			}
			p, e := io.ReadAll(part)
			if e != nil || int64(len(p)) != u.spec.Size {
				w.WriteHeader(400)
				return
			}
			part, e = mr.NextPart()
			if e != nil || part.FormName() != "path" {
				w.WriteHeader(400)
				return
			}
			parent, _ := io.ReadAll(part)
			if string(parent) != f.root {
				w.WriteHeader(400)
				return
			}
			if f.corrupt && len(p) > 0 {
				p[0] ^= 1
			}
			f.entries[u.spec.FilePath] = Entry{ID: u.id, Name: path.Base(u.spec.FilePath), FilePath: f.root, Bytes: int64(len(p))}
			f.bytes[u.id] = p
			f.uploads++
			fmt.Fprint(w, `{"message":"ok"}`)
		case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/files/rename/"):
			id, _ := strconv.ParseInt(path.Base(r.URL.Path), 10, 64)
			var input struct {
				FileName   string
				AutoRename bool
			}
			if json.NewDecoder(r.Body).Decode(&input) != nil || input.AutoRename {
				w.WriteHeader(400)
				return
			}
			if f.onRename != nil {
				f.onRename(f.renames + 1)
			}
			if f.rejectRename == f.renames+1 {
				f.renames++
				w.WriteHeader(503)
				return
			}
			for old, e := range f.entries {
				if e.ID == id {
					// Observed live: rename retains the provider-side extension.
					if ext := path.Ext(input.FileName); ext != path.Ext(old) {
						input.FileName = strings.TrimSuffix(input.FileName, ext) + path.Ext(old)
					}
					dest := path.Join(path.Dir(old), input.FileName)
					if _, exists := f.entries[dest]; exists {
						w.WriteHeader(409)
						return
					}
					delete(f.entries, old)
					e.Name = input.FileName
					f.entries[dest] = e
					f.renames++
					if f.failRename == f.renames {
						w.WriteHeader(503)
						return
					}
					fmt.Fprint(w, `{"operationId":"fixture","payload":{"message":"ok"}}`)
					return
				}
			}
			w.WriteHeader(404)
		case r.Method == "POST" && r.URL.Path == "/files/delete":
			f.deletes++
			t.Error("replacement deleted a file")
			w.WriteHeader(400)
		default:
			t.Errorf("unexpected fixture request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(s.Close)
	c, err := New(fakeSource{c: Credentials{Authorization: "offline-only"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint, c.uploadEndpoint = s.URL, s.URL
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	journal, err := openSandboxUploadJournal(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	w := &SandboxWriter{c: c, root: root, offlineTest: true, journal: journal}
	return w, f
}

func TestV123ReplaceRetainsOldContentAndSupportsIndependentNextGeneration(t *testing.T) {
	w, f := newReplaceFixture(t, 0, false)
	full := path.Join(f.root, "file.bin")
	next := []byte("new-content-is-different")
	r, err := w.ReplaceWithBackup(context.Background(), full, 10, "application/octet-stream", int64(len(next)), bytes.NewReader(next))
	if err != nil {
		t.Fatal(err)
	}
	if r.Current.ID == 10 || r.Backup.ID != 10 {
		t.Fatal("replacement receipt identities")
	}
	if !bytes.Equal(f.bytes[r.Backup.ID], []byte("old-content")) || !bytes.Equal(f.bytes[r.Current.ID], next) || f.deletes != 0 || f.renames != 2 {
		t.Fatal("old or new contents not retained")
	}
	completed, err := w.loadReplacement(full)
	if err != nil || completed.Version != 2 {
		t.Fatal("completed replacement record", err)
	}
	completed.Version = 1
	if err = w.saveReplacement(completed, false); err != nil {
		t.Fatal(err)
	}
	inspection, err := w.InspectReplacement(context.Background(), full)
	if err != nil || !inspection.TargetMatchesNew || !inspection.BackupMatchesOld || inspection.CandidateMatchesNew || inspection.Phase != "complete" {
		t.Fatal("read-only completed inspection", inspection, err)
	}
	if pending, err := w.journal.hasAnyPending(t.Context()); err != nil || pending {
		t.Fatal("successful reservations leaked")
	}
	third := []byte("third-version")
	completedBefore, _ := os.ReadFile(w.replacementPath(full))
	if _, err = w.ReplaceWithBackup(context.Background(), full, 10, "application/octet-stream", int64(len(third)), bytes.NewReader(third)); err == nil {
		t.Fatal("stale completed generation accepted")
	}
	completedAfter, _ := os.ReadFile(w.replacementPath(full))
	if !bytes.Equal(completedBefore, completedAfter) {
		t.Fatal("stale update rotated the completed receipt")
	}
	archive := filepath.Join(w.journal.dir, w.journal.digest(full)+"."+completed.Transaction+".completed-replacement")
	different := bytes.Clone(completedBefore)
	different[0] = '['
	if err = os.WriteFile(archive, different, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = w.ReplaceWithBackup(t.Context(), full, r.Current.ID, "application/octet-stream", int64(len(third)), bytes.NewReader(third)); !errors.Is(err, ErrReplacementPending) {
		t.Fatal("conflicting archive accepted", err)
	}
	active, activeErr := os.ReadFile(w.replacementPath(full))
	retained, archiveErr := os.ReadFile(archive)
	if activeErr != nil || archiveErr != nil || !bytes.Equal(active, completedBefore) || !bytes.Equal(retained, different) || f.uploads != 1 || f.renames != 2 {
		t.Fatal("conflicting archive or active journal changed", activeErr, archiveErr)
	}
	// A crash during the archive write leaves only a prefix. It can be resumed
	// from the exact active completed record before the next generation starts.
	if err = os.WriteFile(archive, completedBefore[:len(completedBefore)/2], 0600); err != nil {
		t.Fatal(err)
	}
	r2, err := w.ReplaceWithBackup(context.Background(), full, r.Current.ID, "application/octet-stream", int64(len(third)), bytes.NewReader(third))
	if err != nil {
		t.Fatal("exact archive prefix prevented next generation", err)
	}
	retained, archiveErr = os.ReadFile(archive)
	if archiveErr != nil || !bytes.Equal(retained, completedBefore) {
		t.Fatal("archive prefix recovery differs from active completed record", archiveErr)
	}
	completed2, err := w.loadReplacement(full)
	if err != nil || completed2.Phase != "complete" {
		t.Fatal("second completed generation missing", err)
	}
	completed2Bytes, err := os.ReadFile(w.replacementPath(full))
	if err != nil {
		t.Fatal(err)
	}
	archive2 := filepath.Join(w.journal.dir, w.journal.digest(full)+"."+completed2.Transaction+".completed-replacement")
	if err = os.WriteFile(archive2, completed2Bytes, 0600); err != nil {
		t.Fatal(err)
	}
	fourth := []byte("fourth-version")
	if _, err = w.ReplaceWithBackup(context.Background(), full, r2.Current.ID, "application/octet-stream", int64(len(fourth)), bytes.NewReader(fourth)); err != nil {
		t.Fatal("exact completed archive prevented next generation", err)
	}
	retained, archiveErr = os.ReadFile(archive2)
	if archiveErr != nil || !bytes.Equal(retained, completed2Bytes) {
		t.Fatal("exact completed archive changed", archiveErr)
	}
	history, _ := filepath.Glob(filepath.Join(w.journal.dir, "*.completed-replacement"))
	if len(history) != 2 || f.uploads != 3 || f.renames != 6 || f.deletes != 0 {
		t.Fatal("independent replacement history or operations incorrect")
	}
}

func TestV123LostRenameResponsesRemainBlockedAcrossWriterRestart(t *testing.T) {
	for _, fail := range []int{1, 2} {
		t.Run(strconv.Itoa(fail), func(t *testing.T) {
			w, f := newReplaceFixture(t, fail, false)
			full := path.Join(f.root, "file.bin")
			p := []byte("replacement")
			phases := []string{"old_rename_intent", "publish_rename_intent"}
			f.onRename = func(step int) {
				if step < 1 || step > len(phases) {
					t.Error("unexpected extra rename", step)
					return
				}
				record, err := w.loadReplacement(full)
				if err != nil || record.Version != 2 || record.Phase != phases[step-1] {
					t.Error("rename arrived without the matching durable intent", err)
					return
				}
				markers, err := w.journal.list()
				if err != nil || len(markers) != 3 {
					t.Error("rename arrived without three path reservations", err)
					return
				}
				for _, marker := range markers {
					if marker.Version != 3 || marker.OwnerSHA256 != record.Transaction {
						t.Error("rename reservation not owned by the exact transaction")
					}
				}
			}
			_, err := w.ReplaceWithBackup(context.Background(), full, 10, "application/octet-stream", int64(len(p)), bytes.NewReader(p))
			if !errors.Is(err, ErrReplacementPending) || !IsStatus(err, 503) {
				t.Fatal("lost outcome not preserved", err)
			}
			before, err := os.ReadFile(w.replacementPath(full))
			if err != nil {
				t.Fatal(err)
			}
			second := &SandboxWriter{c: w.c, root: w.root, offlineTest: true, journal: w.journal}
			if _, err = second.ReplaceWithBackup(context.Background(), full, 10, "application/octet-stream", int64(len(p)), bytes.NewReader(p)); !errors.Is(err, ErrReplacementPending) {
				t.Fatal("transaction restarted")
			}
			inspection, err := second.InspectReplacement(context.Background(), full)
			if err != nil || inspection.Phase != phases[fail-1] || !inspection.BackupMatchesOld || inspection.OriginalStillPresent || inspection.TargetMatchesNew != (fail == 2) || inspection.CandidateMatchesNew != (fail == 1) {
				t.Fatal("read-only reconciliation", inspection, err)
			}
			after, _ := os.ReadFile(w.replacementPath(full))
			pending, _ := w.journal.list()
			if !bytes.Equal(before, after) || len(pending) != 3 || f.renames != fail || f.uploads != 1 || f.deletes != 0 {
				t.Fatal("inspection/restart replayed a POST or cleared evidence")
			}
		})
	}
}

func TestReplacementRejectsRevisionChangeDuringOriginalReadback(t *testing.T) {
	w, f := newReplaceFixture(t, 0, false)
	full := path.Join(f.root, "file.bin")
	e := f.entries[full]
	e.ChangedAt = "first-revision"
	f.entries[full] = e
	f.changeOriginalRevision = true
	_, err := w.ReplaceWithBackup(t.Context(), full, e.ID, "application/octet-stream", 1, strings.NewReader("x"))
	if err == nil || f.uploads != 0 || f.renames != 0 || f.deletes != 0 {
		t.Fatal("identity-matched new revision started a replacement", err)
	}
	if _, err := os.Stat(w.replacementPath(full)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("revision check created a replacement record", err)
	}
}

func TestReplacementRefusesSecondJournalOwnerBeforeLookup(t *testing.T) {
	w, f := newReplaceFixture(t, 0, false)
	full := path.Join(f.root, "file.bin")
	guard, err := filelock.Acquire(w.replacementPath(full) + ".guard")
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Close()
	if _, err := w.ReplaceWithBackup(t.Context(), full, 10, "application/octet-stream", 1, strings.NewReader("x")); !errors.Is(err, ErrReplacementPending) {
		t.Fatal("accepted a second owner", err)
	}
	if f.requests != 0 {
		t.Fatal("busy replacement contacted the provider")
	}
	if _, err := os.Stat(w.replacementPath(full)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("busy replacement created a record", err)
	}
	if err := guard.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.ReplaceWithBackup(t.Context(), full, 10, "application/octet-stream", 1, strings.NewReader("x")); err != nil {
		t.Fatal("replacement failed after lock release", err)
	}
}

func TestReplacementRefusesCrossProcessJournalOwnerBeforeLookup(t *testing.T) {
	if lockPath := os.Getenv("SBERDISK_REPLACEMENT_LOCK_HELPER"); lockPath != "" {
		lock, err := filelock.Acquire(lockPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(os.Getenv("SBERDISK_REPLACEMENT_LOCK_READY"), []byte("ready"), 0600); err != nil {
			_ = lock.Close()
			t.Fatal(err)
		}
		for {
			if _, err := os.Stat(os.Getenv("SBERDISK_REPLACEMENT_LOCK_RELEASE")); err == nil {
				// Simulate a process crash: the OS must release the advisory lock.
				os.Exit(0)
			} else if !errors.Is(err, os.ErrNotExist) {
				_ = lock.Close()
				t.Fatal("inspect lock release:", err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	w, f := newReplaceFixture(t, 0, false)
	full := path.Join(f.root, "file.bin")
	ready := filepath.Join(w.journal.dir, "replacement-lock-ready")
	releaseOwner := filepath.Join(w.journal.dir, "replacement-lock-release")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestReplacementRefusesCrossProcessJournalOwnerBeforeLookup$")
	cmd.Env = append(os.Environ(),
		"SBERDISK_REPLACEMENT_LOCK_HELPER="+w.replacementPath(full)+".guard",
		"SBERDISK_REPLACEMENT_LOCK_READY="+ready,
		"SBERDISK_REPLACEMENT_LOCK_RELEASE="+releaseOwner,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal("start lock owner process:", err)
	}
	waited := false
	defer func() {
		if !waited {
			_ = os.WriteFile(releaseOwner, []byte("release"), 0600)
			_ = cmd.Wait()
		}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatal("inspect lock owner readiness:", err)
		}
		if time.Now().After(deadline) {
			t.Fatal("lock owner process did not become ready")
		}
		if err := ctx.Err(); err != nil {
			t.Fatal("lock owner process ended early:", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := w.ReplaceWithBackup(ctx, full, 10, "application/octet-stream", 1, strings.NewReader("x")); !errors.Is(err, ErrReplacementPending) {
		t.Fatal("cross-process owner did not block replacement:", err)
	}
	if f.requests != 0 {
		t.Fatal("busy replacement contacted the provider:", f.requests)
	}
	if err := os.WriteFile(releaseOwner, []byte("release"), 0600); err != nil {
		t.Fatal("release lock owner process:", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal("lock owner process failed:", err)
	}
	waited = true
	if _, err := w.ReplaceWithBackup(ctx, full, 10, "application/octet-stream", 1, strings.NewReader("x")); err != nil {
		t.Fatal("replacement failed after cross-process owner exited:", err)
	}
}

func TestV123CandidateDigestFailureDoesNotRenameOriginal(t *testing.T) {
	w, f := newReplaceFixture(t, 0, true)
	p := []byte("replacement")
	_, err := w.ReplaceWithBackup(context.Background(), f.root+"/file.bin", 10, "application/octet-stream", int64(len(p)), bytes.NewReader(p))
	if !errors.Is(err, ErrReplacementPending) || f.renames != 0 || f.entries[f.root+"/file.bin"].ID != 10 || !bytes.Equal(f.bytes[10], []byte("old-content")) {
		t.Fatal("corrupt candidate changed original", err)
	}
	fresh := &SandboxWriter{c: w.c, root: w.root, offlineTest: true, journal: w.journal}
	if err := fresh.Remove(context.Background(), f.root+"/file.bin"); !errors.Is(err, ErrReplacementPending) || f.deletes != 0 {
		t.Fatal("failed-write cleanup could delete original before first rename", err)
	}
}

func TestV123StaleExpectedIDDoesNotStartUpload(t *testing.T) {
	w, f := newReplaceFixture(t, 0, false)
	p := []byte("replacement")
	if _, err := w.ReplaceWithBackup(context.Background(), f.root+"/file.bin", 999, "application/octet-stream", int64(len(p)), bytes.NewReader(p)); err == nil || f.uploads != 0 || f.renames != 0 {
		t.Fatal("stale identity accepted")
	}
	if _, err := os.Stat(w.replacementPath(path.Join(f.root, "file.bin"))); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale preflight created transaction")
	}
}

type v123BlockingReader struct {
	source  io.Reader
	entered chan struct{}
	release <-chan struct{}
	once    sync.Once
}

func (r *v123BlockingReader) Read(p []byte) (int, error) {
	r.once.Do(func() { close(r.entered); <-r.release })
	return r.source.Read(p)
}

func TestV123RemoveCannotRaceSameWriterReplacementPreparation(t *testing.T) {
	w, f := newReplaceFixture(t, 0, false)
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	reader := &v123BlockingReader{source: strings.NewReader("replacement"), entered: make(chan struct{}), release: release}
	done := make(chan error, 1)
	go func() {
		_, err := w.ReplaceWithBackup(context.Background(), f.root+"/file.bin", 10, "application/octet-stream", 11, reader)
		done <- err
	}()
	<-reader.entered
	if err := w.Remove(context.Background(), f.root+"/file.bin"); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatal("same-writer Remove entered replacement preparation", err)
	}
	unblock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if f.deletes != 0 {
		t.Fatal("original was deleted during replacement")
	}
}

func TestV123CorruptActiveRecordNeverStartsReplacement(t *testing.T) {
	w, f := newReplaceFixture(t, 0, false)
	full := path.Join(f.root, "file.bin")
	if os.WriteFile(w.replacementPath(full), []byte(`{"version":1,"phase":"complete"}`), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := w.ReplaceWithBackup(context.Background(), full, 10, "application/octet-stream", 1, strings.NewReader("x")); !errors.Is(err, ErrReplacementPending) || f.uploads != 0 || f.renames != 0 {
		t.Fatal("corrupt transaction was ignored", err)
	}
}

func TestAccountWriterReplacementKeepsPreviousVersion(t *testing.T) {
	w, f := newReplaceFixtureAt(t, "/", "file.txt", 0, false)
	input := []byte("new account-root bytes")
	receipt, err := w.ReplaceWithBackup(t.Context(), "/file.txt", 10, "application/octet-stream", int64(len(input)), bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Backup.ID != 10 || receipt.Current.ID == 10 ||
		!bytes.Equal(f.bytes[receipt.Backup.ID], []byte("old-content")) ||
		!bytes.Equal(f.bytes[receipt.Current.ID], input) || f.deletes != 0 {
		t.Fatalf("previous bytes not preserved: %+v", receipt)
	}
	if p, err := w.journal.hasAnyPending(t.Context()); err != nil || p {
		t.Fatalf("verified replacement left an active claim: pending=%v error=%v", p, err)
	}
}
