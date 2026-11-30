package sberdisk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

func TestCleanupAdmissionWithRetainedReceipts(t *testing.T) {
	dir := t.TempDir()
	w := &SandboxWriter{journal: &sandboxUploadJournal{dir: dir}}
	for i := 0; i < 400; i++ {
		name := filepath.Join(dir, fmt.Sprintf("%064x.upload-owned", i))
		if err := os.WriteFile(name, []byte("receipt fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.CheckCleanupReady(t.Context()); err != nil {
		t.Fatal("receipts blocked cleanup admission", err)
	}

	// Any pending name remains a fence, including one with the wrong type.
	pending := filepath.Join(dir, "malformed.pending")
	if err := os.Mkdir(pending, 0700); err != nil {
		t.Fatal(err)
	}
	if err := w.CheckCleanupReady(t.Context()); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("cleanup admitted with a pending name", err)
	}
	if info, err := os.Lstat(pending); err != nil || !info.IsDir() {
		t.Fatal("cleanup admission modified the pending directory", err)
	}
}
