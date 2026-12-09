package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestV99TransferBudgetDurabilityAndFailClosed(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	remote := OfflineStore{Root: filepath.Join(root, "remote")}
	state := filepath.Join(root, "state")
	b, err := NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v99safety", 12288, 4096, 8192)
	if err != nil {
		t.Fatal(err)
	}
	key := "chunkfs/test-object"
	payload := bytes.Repeat([]byte{0xB1}, 4096)
	if err := b.PutOnce(ctx, key, payload); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get(ctx, key); err != nil {
		t.Fatal(err)
	}
	if err := b.PutOnce(ctx, key, payload); !errors.Is(err, ErrPending) {
		t.Fatalf("immutable write should fail but its budget is reserved: %v", err)
	}
	if got := b.Stats(); got.ReservedBytes != 12288 || got.RemainingBytes != 0 || got.AttemptedOps != 3 {
		t.Fatalf("unexpected durable admission: %+v", got)
	}
	if err := b.PutOnce(ctx, "chunkfs/other", payload); !errors.Is(err, ErrBudget) {
		t.Fatalf("budget bypass: %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	b, err = NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v99safety", 12288, 4096, 8192)
	if err != nil {
		t.Fatal(err)
	}
	if b.Stats().ReservedBytes != 12288 {
		t.Fatal("transfer ledger reset across restart")
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v99another", 12288, 4096, 8192); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ledger re-bound to another sandbox: %v", err)
	}
	if _, err := NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v99safety", 16384, 4096, 8192); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ledger limit silently increased: %v", err)
	}
	if err := os.Remove(filepath.Join(state, "transfer-budget.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "tree.json"), []byte("existing-tree"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v99safety", 12288, 4096, 8192); !errors.Is(err, ErrInvalid) {
		t.Fatalf("deleted ledger reset after existing namespace: %v", err)
	}
}
func TestV99TransferBudgetStreamsReserveKnownFullSize(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	remote := OfflineStore{Root: filepath.Join(root, "remote")}
	state := filepath.Join(root, "state")
	b, err := NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v99streams", 40_000, 4096, 10000)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	key := "final/test-volume/file.bin"
	data := bytes.Repeat([]byte{0xBC}, 7000)
	if err := b.PutStreamOnce(ctx, key, int64(len(data)), bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	reader, err := b.OpenFinal(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("wrong final read: %v", err)
	}
	reader.Close()
	// The budget reserves 7000 bytes, not the 10000-byte test ceiling.
	if stats := b.Stats(); stats.ReservedBytes != 14000 {
		t.Fatalf("stream reservation used fixed max rather than object size: %+v", stats)
	}
	if n, err := b.ReadFinalAt(ctx, key, make([]byte, 500), 50); err != nil || n != 500 {
		t.Fatalf("random final range read: %d %v", n, err)
	}
	if stats := b.Stats(); stats.ReservedBytes != 14500 {
		t.Fatalf("range bytes not reserved: %+v", stats)
	}
}
func TestV99TransferBudgetConcurrentWritersAndLock(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	state := filepath.Join(root, "state")
	remote := OfflineStore{Root: filepath.Join(root, "remote")}
	b, err := NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v99parallel", 4096*24, 4096, 8192)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v99parallel", 4096*24, 4096, 8192); !errors.Is(err, ErrBusy) {
		t.Fatalf("double writer not rejected: %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 60)
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := b.PutOnce(ctx, fmt.Sprintf("chunkfs/key-%03d", i), bytes.Repeat([]byte{byte(i)}, 4096))
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	success := 0
	for err := range errs {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrBudget) {
			t.Fatal(err)
		}
	}
	if success != 24 {
		t.Fatalf("admitted %d writes, expected 24", success)
	}
	stats := b.Stats()
	if stats.ReservedBytes != 4096*24 || stats.AttemptedOps != 24 {
		t.Fatalf("concurrent over-admission: %+v", stats)
	}
}
func TestV99TransferBudgetNoOvercommitFromCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	root := t.TempDir()
	b, err := NewTransferBudget(OfflineStore{Root: filepath.Join(root, "cloud")}, filepath.Join(root, "state"), "scope", 4096, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := b.PutOnce(ctx, "chunkfs/unused", bytes.Repeat([]byte{1}, 4096)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if b.Stats().ReservedBytes != 0 {
		t.Fatal("cancelled request consumed budget")
	}
	if _, err := NewTransferBudget(OfflineStore{Root: t.TempDir()}, t.TempDir(), "scope", MaxLiveTransferBudget+1, 4096, 4096); !errors.Is(err, ErrInvalid) {
		t.Fatal("maximum budget not capped")
	}

}

func TestV99SDKTransferBudgetCannotBeBoundToWrongSandbox(t *testing.T) {
	client, err := sdk.New(noNetworkSource{})
	if err != nil {
		t.Fatal(err)
	}
	remote, err := NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_v99scopeone", 4096, 10000)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewTransferBudget(remote, t.TempDir(), "/_go_sberdisk_rwtest_v99scopetwo", 100000, 4096, 10000)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("cross-sandbox ledger was accepted: %v", err)
	}
}
