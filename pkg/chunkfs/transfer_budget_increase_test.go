package chunkfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func budgetReviewSHA(t *testing.T, b *TransferBudget) string {
	t.Helper()
	raw, err := os.ReadFile(b.journalPath())
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func TestTransferBudgetExplicitIncreasePreservesSpendAndSerializes(t *testing.T) {
	const previousMaximum int64 = 2_000_000_000
	const nextMaximum = MaxLiveTransferBudget
	ctx := context.Background()
	dir := t.TempDir()
	b, err := NewTransferBudget(OfflineStore{Root: filepath.Join(dir, "remote")}, filepath.Join(dir, "state"), "/_go_sberdisk_rwtest_increase", previousMaximum, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.reserve(ctx, previousMaximum); err != nil {
		t.Fatal(err)
	}
	sha := budgetReviewSHA(t, b)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- b.IncreaseLimit(ctx, sha, nextMaximum) }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	s := b.Stats()
	if success != 1 || s.MaximumBytes != nextMaximum || s.ReservedBytes != previousMaximum || s.AttemptedOps != 1 {
		t.Fatal("increase reset spend or ran twice", s)
	}
	if err = b.reserve(ctx, nextMaximum-previousMaximum); err != nil {
		t.Fatal(err)
	}
	if err = b.reserve(ctx, 1); !errors.Is(err, ErrBudget) {
		t.Fatal("new ceiling bypassed", err)
	}
	b.Close()
	if _, err = NewTransferBudget(b.underlying, b.dir, s.Scope, nextMaximum-4096, 4096, 4096); !errors.Is(err, ErrInvalid) {
		t.Fatal("constructor silently changed ceiling", err)
	}
	b2, err := NewTransferBudget(b.underlying, b.dir, s.Scope, nextMaximum, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Close()
	if s = b2.Stats(); s.ReservedBytes != nextMaximum || s.AttemptedOps != 2 {
		t.Fatal("restart refunded spend", s)
	}
}

func TestTransferBudgetIncreaseRejectsStaleCancelledAndTamperedLedger(t *testing.T) {
	for _, mode := range []string{"stale", "cancelled", "disk-state", "oversize", "closed"} {
		t.Run(mode, func(t *testing.T) {
			b, err := NewTransferBudget(OfflineStore{Root: t.TempDir()}, t.TempDir(), "/_go_sberdisk_rwtest_increase", 8192, 4096, 4096)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			ctx := context.Background()
			sha := budgetReviewSHA(t, b)
			switch mode {
			case "stale":
				if err = b.reserve(ctx, 4096); err != nil {
					t.Fatal(err)
				}
			case "cancelled":
				c, cancel := context.WithCancel(ctx)
				cancel()
				ctx = c
			case "disk-state":
				if err = os.WriteFile(b.journalPath(), []byte(`{"Version":1,"Scope":"changed","MaximumBytes":8192,"ReservedBytes":0,"AttemptedOps":0}`), 0600); err != nil {
					t.Fatal(err)
				}
				sha = budgetReviewSHA(t, b)
			case "oversize":
				if err = os.WriteFile(b.journalPath(), make([]byte, 4097), 0600); err != nil {
					t.Fatal(err)
				}
				sha = budgetReviewSHA(t, b)
			case "closed":
				b.Close()
			}
			before, _ := os.ReadFile(b.journalPath())
			if err = b.IncreaseLimit(ctx, sha, 16384); err == nil {
				t.Fatal("unsafe increase accepted")
			}
			after, _ := os.ReadFile(b.journalPath())
			if string(before) != string(after) || b.Stats().MaximumBytes != 8192 {
				t.Fatal("refusal rewrote evidence")
			}
		})
	}
}
