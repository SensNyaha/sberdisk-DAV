package sberdisk

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCleanupAdmissionRetainsAnySDKQuarantineWithoutClient(t *testing.T) {
	ctx := context.Background()
	w := &SandboxWriter{journal: &sandboxUploadJournal{dir: t.TempDir(), root: "/_go_sberdisk_rwtest_cleanupguard"}}
	if err := w.CheckCleanupReady(ctx); err != nil {
		t.Fatal(err)
	}
	if err := w.journal.acquire("unrelated-final", 17); err != nil {
		t.Fatal(err)
	}
	name := w.journal.marker("unrelated-final")
	before, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.CheckCleanupReady(ctx); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("pending final allowed cleanup", err)
	}
	after, err := os.ReadFile(name)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("admission changed quarantine")
	}
	if err = os.Remove(name); err != nil {
		t.Fatal(err)
	} // fixture-only removal, no cloud/session exists
	if err = os.WriteFile(filepath.Join(w.journal.dir, "corrupt.pending"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = w.CheckCleanupReady(ctx); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("corrupt pending name ignored", err)
	}
	if err = (&SandboxWriter{}).CheckCleanupReady(ctx); !errors.Is(err, ErrSandboxUploadJournalRequired) {
		t.Fatal("journal-free cleanup allowed", err)
	}
}
func TestCleanupAdmissionRejectsInflightMissingJournalAndCancellation(t *testing.T) {
	w := &SandboxWriter{journal: &sandboxUploadJournal{dir: t.TempDir()}}
	release, err := w.claimUpload("preparing")
	if err != nil {
		t.Fatal(err)
	}
	if err = w.CheckCleanupReady(context.Background()); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("pre-session active owner ignored", err)
	}
	release()
	if err = w.CheckCleanupReady(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = w.CheckCleanupReady(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel ignored")
	}
	w.journal.dir = filepath.Join(w.journal.dir, "missing")
	if err = w.CheckCleanupReady(context.Background()); err == nil {
		t.Fatal("missing journal admitted cleanup")
	}
}
