package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type ledgerAdmissionContext struct {
	context.Context
	once       sync.Once
	firstCheck chan struct{}
}

func (c *ledgerAdmissionContext) Err() error {
	err := c.Context.Err()
	c.once.Do(func() { close(c.firstCheck) })
	return err
}

// Cancellation while another operation owns the durable ledger lock
// must not reserve bytes or dispatch an upload.
func TestTransferBudgetCancellationWhileWaitingForLedger(t *testing.T) {
	root := t.TempDir()
	remote := OfflineStore{Root: filepath.Join(root, "remote")}
	b, err := NewTransferBudget(remote, filepath.Join(root, "state"), "/_go_sberdisk_rwtest_cancelwait", 16384, 4096, 8192)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	before, err := os.ReadFile(b.journalPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"metadata", "upload"} {
		t.Run(op, func(t *testing.T) {
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			ctx := &ledgerAdmissionContext{Context: parent, firstCheck: make(chan struct{})}
			done := make(chan error, 1)
			b.mu.Lock()
			go func() {
				if op == "metadata" {
					done <- b.reserve(ctx, 0)
				} else {
					done <- b.PutOnce(ctx, "chunkfs/canceled", bytes.Repeat([]byte{1}, 4096))
				}
			}()
			select {
			case <-ctx.firstCheck:
			case <-time.After(3 * time.Second):
				cancel()
				b.mu.Unlock()
				t.Fatal("operation never reached ledger admission")
			}
			cancel()
			b.mu.Unlock()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("canceled reservation accepted: %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("operation failed to return after lock release")
			}
			after, err := os.ReadFile(b.journalPath())
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("canceled operation changed durable ledger: %v", err)
			}
			if stats := b.Stats(); stats.ReservedBytes != 0 || stats.AttemptedOps != 0 {
				t.Fatalf("canceled operation consumed transfer budget: %+v", stats)
			}
			exists, err := remote.ChunkExists(t.Context(), "chunkfs/canceled")
			if err != nil || exists {
				t.Fatalf("canceled upload reached backend: %v", err)
			}
		})
	}
}
