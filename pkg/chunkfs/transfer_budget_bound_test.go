package chunkfs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransferBudgetRejectsOversizedJournalWithoutReset(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "state")
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	const scope = "bounded-ledger-proof"
	const limit int64 = 16384

	b, err := NewTransferBudget(store, dir, scope, limit, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	// This reserves durable local budget without dispatching a provider POST.
	if err := b.reserve(context.Background(), 4096); err != nil {
		t.Fatal(err)
	}
	before := b.Stats()
	if before.ReservedBytes != 4096 || before.AttemptedOps != 1 {
		t.Fatalf("unexpected ledger checkpoint: %+v", before)
	}
	journal := filepath.Join(dir, "transfer-budget.json")
	original, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}

	if err := os.Truncate(journal, 128<<20); err != nil {
		t.Fatal(err)
	}
	next, err := NewTransferBudget(store, dir, scope, limit, 4096, 4096)
	if next != nil {
		next.Close()
		t.Fatal("oversized ledger accepted")
	}
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("oversized journal classification: %v", err)
	}
	if info, err := os.Stat(journal); err != nil || info.Size() != 128<<20 {
		t.Fatalf("failed open changed durable evidence: %v", err)
	}

	// Reconciliation explicitly restores the saved matching ledger. Reopen
	// must preserve the already-reserved bytes and prior attempt count.
	if err := os.WriteFile(journal, original, 0600); err != nil {
		t.Fatal(err)
	}
	recovered, err := NewTransferBudget(store, dir, scope, limit, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	if got := recovered.Stats(); got != before {
		t.Fatalf("restored transfer budget was silently reset: before=%+v after=%+v", before, got)
	}
}

func TestTransferBudgetCannotPersistUnreopenableScope(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "ledger")
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	tooLong := strings.Repeat("s", int(maxTransferBudgetJSONBytes))
	b, err := NewTransferBudget(store, dir, tooLong, 8192, 4096, 4096)
	if b != nil {
		b.Close()
		t.Fatal("unreopenable large ledger was persisted")
	}
	if !errors.Is(err, ErrBudget) {
		t.Fatalf("oversized ledger writer error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "transfer-budget.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed initial ledger write created unreadable state: %v", err)
	}
}
