//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"example.com/go-sberdisk/pkg/chunkfs"
)

// Simulates a failed acknowledgement from an immutable cloud block upload.
// The first variant committed to the server; the second did not. In neither
// case is a blind retry permitted after a FUSE namespace restart.
type receiptFaultStore struct {
	chunkfs.OfflineStore
	committed bool
	puts      int
	lastKey   string
}

func (s *receiptFaultStore) PutOnce(ctx context.Context, key string, p []byte) error {
	s.puts++
	s.lastKey = key
	if s.committed {
		if err := s.OfflineStore.PutOnce(ctx, key, p); err != nil {
			return err
		}
	}
	return io.ErrUnexpectedEOF
}

func createNamespacePendingBlock(t *testing.T, committed bool) (state, cloud, id string, fault *receiptFaultStore, expected []byte) {
	t.Helper()
	base := t.TempDir()
	state = filepath.Join(base, "state")
	cloud = filepath.Join(base, "cloud")
	offline := chunkfs.OfflineStore{Root: cloud}
	n, err := openNamespaceWithConfig(state, offline, 4096, 8192, 8192, 0)
	if err != nil {
		t.Fatal(err)
	}
	item, err := n.create(nsRoot, "interrupted.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	id = item.ID
	volumePath := n.volumePath(id)
	n.close()
	fault = &receiptFaultStore{OfflineStore: offline, committed: committed}
	v, err := chunkfs.Open(chunkfs.Options{Dir: volumePath, Store: fault,
		BlockBytes: 4096, MaxStageBytes: 8192})
	if err != nil {
		t.Fatal(err)
	}
	expected = bytes.Repeat([]byte{0xa5}, 4096)
	if nr, err := v.WriteAt(context.Background(), expected, 0); err != nil || nr != len(expected) {
		t.Fatalf("staged write before crash: %d %v", nr, err)
	}
	if err := v.Sync(context.Background()); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("lost PUT response did not quarantine volume: %v", err)
	}
	if fault.puts != 1 {
		t.Fatalf("expected one PUT, got %d", fault.puts)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	return
}
func TestV103NamespaceReadOnlyReconcilesCommittedPendingOnRestart(t *testing.T) {
	state, cloud, id, fault, expected := createNamespacePendingBlock(t, true)
	n, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 8192, 0)
	if err != nil {
		t.Fatalf("committed remote block was not recovered: %v", err)
	}
	defer n.close()
	v := n.volume(id)
	if v == nil || v.HasPending() {
		t.Fatal("recovered namespace still has uncertain block")
	}
	got := make([]byte, 4096)
	nr, err := v.ReadAt(context.Background(), got, 0)
	if err != nil || nr != len(expected) || !bytes.Equal(got, expected) {
		t.Fatalf("read after durable namespace restart: %d %v", nr, err)
	}
	if fault.puts != 1 {
		t.Fatalf("recovery retried committed PUT %d times", fault.puts)
	}
	if err := v.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Log("V103_PENDING_COMMITTED_BLOCK_READONLY_RECONCILED_PASS")
}
func TestV103NamespaceRefusesToRetryMissingUncertainPUT(t *testing.T) {
	state, cloud, _, fault, _ := createNamespacePendingBlock(t, false)
	for i := 0; i < 3; i++ {
		n, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 8192, 0)
		if n != nil {
			n.close()
			t.Fatal("missing cloud PUT incorrectly admitted on mount")
		}
		if !errors.Is(err, chunkfs.ErrPending) {
			t.Fatalf("missing remote block not quarantined: %v", err)
		}
	}
	if fault.puts != 1 {
		t.Fatalf("missing block silently retried PUT %d times", fault.puts)
	}
	if _, err := os.Stat(filepath.Join(cloud, filepath.FromSlash(fault.lastKey))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("remote object unexpectedly exists: %v", err)
	}
	t.Log("V103_MISSING_UNCERTAIN_PUT_FAILS_CLOSED_PASS")
}
func TestV103NamespaceRejectsCorruptRemoteUncertainPUT(t *testing.T) {
	state, cloud, _, fault, expected := createNamespacePendingBlock(t, true)
	target := filepath.Join(cloud, filepath.FromSlash(fault.lastKey))
	bad := append([]byte(nil), expected...)
	bad[0] ^= 0xff
	if err := os.WriteFile(target, bad, 0600); err != nil {
		t.Fatal(err)
	}
	n, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 8192, 0)
	if n != nil {
		n.close()
		t.Fatal("corrupt cloud PUT incorrectly admitted on mount")
	}
	if !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal(fmt.Errorf("corrupt uncertain block was not quarantined: %w", err))
	}
	if fault.puts != 1 {
		t.Fatal("corrupt block was blindly re-uploaded")
	}
	t.Log("V103_CORRUPT_UNCERTAIN_PUT_FAILS_CLOSED_PASS")
}
