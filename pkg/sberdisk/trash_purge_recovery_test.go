package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type ownedPurgeFixture struct {
	c               *Client
	w               *SandboxWriter
	root, full, dir string
	active, trash   *Entry
	posts           int
	apply           bool
	status          int
	onTrashRead     func()
}

func newOwnedPurgeFixture(t *testing.T) *ownedPurgeFixture {
	t.Helper()
	f := &ownedPurgeFixture{root: "/_go_sberdisk_rwtest_purgerecovery", dir: t.TempDir(), apply: true, status: 200}
	if os.Chmod(f.dir, 0700) != nil {
		t.Fatal("private fixture")
	}
	f.full = f.root + "/chunkfs/owner/block-000000000000-gen-00000000000000000001"
	f.trash = &Entry{ID: 701, Name: path.Base(f.full), FilePath: "/", Bytes: 4096}
	f.c = &Client{endpoint: APIEndpoint, uploadEndpoint: UploadAPIEndpoint, source: trashTestCredentials{}}
	f.c.httpClient = &http.Client{Transport: trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "apigw.sberdisk.ru" {
			t.Fatal("unexpected provider host")
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/files":
			entries := []Entry{}
			entry := f.active
			if r.URL.Query().Get("filesGroups[]") == "Trash" {
				entry = f.trash
			}
			if entry != nil {
				entries = append(entries, *entry)
			}
			b, _ := json.Marshal(map[string]any{"data": entries, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(entries)}})
			if r.URL.Query().Get("filesGroups[]") == "Trash" && f.onTrashRead != nil {
				f.onTrashRead()
			}
			return trashReply(200, string(b))
		case r.Method == "POST" && r.URL.Path == "/trash/files/delete":
			f.posts++
			var body struct {
				IDs []string `json:"fileIds"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.IDs) != 1 || body.IDs[0] != strconv.FormatInt(701, 10) {
				t.Fatal("purge escaped the single reviewed ID")
			}
			if _, err := ReadSandboxPendingUpload(f.root, f.dir, f.full); err == nil {
				t.Fatal("purge reused the source-upload marker")
			}
			if f.w.journal.readPurgeRecord(f.full, 701, 4096, "attempted") != nil {
				t.Fatal("POST preceded immutable attempted receipt")
			}
			pending, err := f.w.journal.info(ownedPurgeIntent(f.full, 701))
			if err != nil || pending.ExpectedSize != 4096 || pending.Version != 2 {
				t.Fatal("POST preceded durable exact pending intent")
			}
			if f.apply {
				f.trash = nil
			}
			return trashReply(f.status, `{}`)
		default:
			t.Fatal("unexpected route/method; account-wide trash is forbidden")
		}
		return trashReply(500, `{}`)
	})}
	var err error
	f.w, err = NewSandboxWriterWithJournal(f.c, f.root, f.dir)
	if err != nil || f.w.journal.recordSoftDelete(f.full, 701, 4096) != nil {
		t.Fatal("owned fixture unavailable")
	}
	return f
}

func TestOwnedPurgeLostResponseWriterFreeRecoveryNeverResends(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(strconv.FormatBool(applied), func(t *testing.T) {
			f := newOwnedPurgeFixture(t)
			f.apply, f.status = applied, 503
			ctx := context.Background()
			if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatal(err)
			}
			w, err := NewSandboxWriterWithJournal(f.c, f.root, f.dir)
			if err != nil {
				t.Fatal(err)
			}
			if err = w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
				t.Fatal("restart replayed purge", err)
			}
			intent := f.w.journal.marker(ownedPurgeIntent(f.full, 701))
			before, _ := os.ReadFile(intent)
			obs, err := f.c.InspectOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
			after, _ := os.ReadFile(intent)
			if err != nil || !obs.AttemptRecorded || !obs.PendingRecorded || obs.CompletionRecorded || obs.ExpectedAbsent != applied || string(before) != string(after) {
				t.Fatal("read-only observation changed or fabricated evidence", err)
			}
			obs, err = f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
			if applied {
				if err != nil || !obs.CompletionRecorded || obs.PendingRecorded {
					t.Fatal("GET-only applied recovery", err)
				}
				if w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true) != nil {
					t.Fatal("completed receipt not idempotent")
				}
			} else {
				if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !obs.ExpectedInTrash {
					t.Fatal("unapplied outcome falsely recovered", err)
				}
				if _, err := os.Stat(intent); err != nil {
					t.Fatal("pending evidence removed", err)
				}
			}
			if f.posts != 1 {
				t.Fatal("recovery sent POST")
			}
		})
	}
}

func TestOwnedPurgeAbsenceNeedsIntentAndKeepsForeignQuarantine(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	f.trash = nil
	ctx := context.Background()
	if _, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("absence without attempt accepted", err)
	}
	// Recover a legacy exact v1-purpose intent without instantiating a writer.
	if err := f.w.journal.acquire(ownedPurgeIntent(f.full, 701), 4096); err != nil {
		t.Fatal(err)
	}
	foreign := f.root + "/chunkfs/other/upload.bin"
	if err := f.w.journal.acquire(foreign, 8192); err != nil {
		t.Fatal(err)
	}
	obs, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
	if err != nil || !obs.AttemptRecorded || !obs.CompletionRecorded || f.posts != 0 {
		t.Fatal("legacy GET-only recovery", err)
	}
	if exists, err := f.w.journal.contains(foreign); err != nil || !exists {
		t.Fatal("foreign quarantine cleared", err)
	}
	if err := f.w.CheckCleanupReady(ctx); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("foreign pending no longer blocks cleanup", err)
	}
}

func TestOwnedPurgeRejectsChangedRestoredAndCorruptEvidence(t *testing.T) {
	for _, mode := range []string{"restored", "size", "name", "folder", "attempt-corrupt", "completion-without-attempt", "pending-corrupt", "pending-symlink", "foreign-pending"} {
		t.Run(mode, func(t *testing.T) {
			f := newOwnedPurgeFixture(t)
			j := f.w.journal
			switch mode {
			case "restored":
				e := *f.trash
				e.FilePath = path.Dir(f.full)
				f.active = &e
			case "size":
				f.trash.Bytes++
			case "name":
				f.trash.Name = "foreign.bin"
			case "folder":
				f.trash.IsFolder = true
			case "attempt-corrupt":
				if os.WriteFile(j.purgeRecordPath(f.full, 701, "attempted"), []byte(`{}`), 0600) != nil {
					t.Fatal("fixture")
				}
			case "completion-without-attempt":
				if j.ensurePurgeRecord(f.full, 701, 4096, "absent") != nil {
					t.Fatal("fixture")
				}
			case "pending-corrupt":
				if os.WriteFile(j.marker(ownedPurgeIntent(f.full, 701)), []byte(`{}`), 0600) != nil {
					t.Fatal("fixture")
				}
			case "pending-symlink":
				if runtime.GOOS == "windows" {
					t.Skip("Linux private-file policy")
				}
				outside := filepath.Join(t.TempDir(), "outside")
				if os.WriteFile(outside, []byte(`{}`), 0600) != nil || os.Symlink(outside, j.marker(ownedPurgeIntent(f.full, 701))) != nil {
					t.Fatal("fixture")
				}
			case "foreign-pending":
				if j.acquire(f.root+"/other.bin", 8192) != nil {
					t.Fatal("fixture")
				}
			}
			if err := f.w.PurgeTrashedOwned(context.Background(), f.full, 701, 4096, true); err == nil || f.posts != 0 {
				t.Fatal("unsafe purge passed preflight", err)
			}
		})
	}
}

func TestOwnedPurgeDurableCompletionDoesNotRepost(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	ctx := context.Background()
	if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal(err)
	}
	w, err := NewSandboxWriterWithJournal(f.c, f.root, f.dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal("durably completed purge should verify without another POST", err)
	}
	if f.posts != 1 {
		t.Fatal("completed purge replayed POST")
	}
}

func TestOwnedPurgeStalePreflightCannotReplayAfterAnotherOwnerCompletes(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	defer release()
	var calls atomic.Int32
	f.onTrashRead = func() {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("preflight not reached")
	}
	other, err := NewSandboxWriterWithJournal(f.c, f.root, f.dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = other.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal(err)
	}
	release()
	select {
	case err = <-done:
		if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
			t.Fatal("stale preflight accepted", err)
		}
	case <-ctx.Done():
		t.Fatal("first owner did not terminate")
	}
	if f.posts != 1 {
		t.Fatal("stale preflight replayed a permanent POST")
	}
	if _, err = f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096); err != nil {
		t.Fatal("late pending-marker reconciliation", err)
	}
}

func TestOwnedPurgeRecoveryAfterCompletionReceiptBeforeIntentRetirement(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	f.trash = nil
	j := f.w.journal
	intent := ownedPurgeIntent(f.full, 701)
	if j.acquire(intent, 4096) != nil || j.ensurePurgeRecord(f.full, 701, 4096, "attempted") != nil || j.ensurePurgeRecord(f.full, 701, 4096, "absent") != nil {
		t.Fatal("receipt-before-retirement crash-state fixture")
	}
	obs, err := f.c.InspectOwnedTrashPurge(context.Background(), f.root, f.dir, f.full, 701, 4096)
	if err != nil || !obs.PendingRecorded || !obs.CompletionRecorded {
		t.Fatal("incomplete local retirement was hidden", err)
	}
	obs, err = f.c.RecoverOwnedTrashPurge(context.Background(), f.root, f.dir, f.full, 701, 4096)
	if err != nil || obs.PendingRecorded || !obs.CompletionRecorded || f.posts != 0 {
		t.Fatal("GET-only local retirement", err)
	}
	if j.readPurgeRecord(f.full, 701, 4096, "attempted") != nil || j.readPurgeRecord(f.full, 701, 4096, "absent") != nil {
		t.Fatal("durable evidence was removed")
	}
}

func TestOwnedPurgeCompletedObservationRejectsReappearanceAndPreservesNewPathID(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	ctx := context.Background()
	if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal(err)
	}
	f.trash = &Entry{ID: 701, Bytes: 4096, Name: path.Base(f.full), FilePath: "/"}
	if _, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("reappeared trash ID ignored", err)
	}
	f.trash = nil
	f.active = &Entry{ID: 999, Bytes: 17, Name: path.Base(f.full), FilePath: path.Dir(f.full)}
	obs, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
	if err != nil || !obs.PathReused || !obs.ExpectedAbsent || f.active.ID != 999 || f.posts != 1 {
		t.Fatal("new active ID touched or original replayed", err)
	}
}
