package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func finalFixture(t *testing.T) (*Volume, OfflineStore, []byte, string) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	v, err := Open(Options{Dir: filepath.Join(root, "volume"), Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	expected := make([]byte, 4*4096+53)
	if err := v.Truncate(ctx, int64(len(expected))); err != nil {
		t.Fatal(err)
	}
	for i := 3; i >= 0; i-- {
		part := bytes.Repeat([]byte{byte(25 + i)}, 4096)
		_, err := v.WriteAt(ctx, part, int64(i*4096))
		if err != nil {
			t.Fatal(err)
		}
		copy(expected[i*4096:], part)
	}
	copy(expected[len(expected)-3:], []byte("END"))
	if _, err := v.WriteAt(ctx, []byte("END"), int64(len(expected)-3)); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	return v, store, expected, filepath.Join(root, "volume")
}
func TestFinalStreamingVerificationAndCleanup(t *testing.T) {
	ctx := context.Background()
	v, store, expected, path := finalFixture(t)
	key := fmt.Sprintf("final/%s/complete.bin", v.m.VolumeID)
	oldKeys := v.RemoteBlocks()
	if len(oldKeys) == 0 {
		t.Fatal("no source chunks")
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest([]byte("wrong"))); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("bad trusted SHA accepted: %v", err)
	}
	if _, ok := v.FinalState(); ok {
		t.Fatal("bad digest created remote mutation intent")
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	rec, ok := v.FinalState()
	if !ok || !rec.Verified || rec.Pruning {
		t.Fatalf("final unverified: %+v", rec)
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal("repeated exact final receipt must be idempotent:", err)
	}
	actual, err := os.ReadFile(filepath.Join(store.Root, filepath.FromSlash(key)))
	if err != nil || !bytes.Equal(actual, expected) {
		t.Fatalf("final file wrong: %v", err)
	}
	if _, err := v.WriteAt(ctx, []byte("no"), 0); !errors.Is(err, ErrPending) {
		t.Fatal("finalized source not sealed")
	}
	if err := v.GarbageCollect(ctx); err != nil {
		t.Fatal(err)
	}
	rec, ok = v.FinalState()
	if !ok || !rec.Verified || !rec.Pruning || !rec.GCDone {
		t.Fatalf("GC status %+v", rec)
	}
	if len(v.RemoteBlocks()) != 0 || len(v.RetiredBlocks()) != 0 {
		t.Fatal("source chunks remain referenced")
	}
	for _, old := range oldKeys {
		exists, err := store.ChunkExists(ctx, old)
		if err != nil || exists {
			t.Fatalf("source not deleted %v %v", old, err)
		}
	}
	got := make([]byte, len(expected))
	n, err := v.ReadAt(ctx, got, 0)
	if err != nil || n != len(got) || !bytes.Equal(got, expected) {
		t.Fatalf("readback from final %d %v", n, err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = Open(Options{Dir: path, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.GarbageCollect(ctx); err != nil {
		t.Fatal("idempotent GC:", err)
	}
	n, err = v.ReadAt(ctx, got, 0)
	if err != nil || n != len(got) || !bytes.Equal(got, expected) {
		t.Fatal("final object lost after restart")
	}
}

func TestFinalizedSyncPreservesPoisonCloseAndCancellation(t *testing.T) {
	v, _, expected, _ := finalFixture(t)
	defer v.Close()
	key := fmt.Sprintf("final/%s/fsync.bin", v.VolumeID())
	ctx := context.Background()
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal("healthy verified final fsync", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := v.Sync(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled finalized fsync accepted", err)
	}
	v.mu.Lock()
	v.poisoned = true
	v.mu.Unlock()
	if err := v.Sync(ctx); !errors.Is(err, ErrPending) {
		t.Fatal("finalized fsync hid poisoned state", err)
	}
	v.mu.Lock()
	v.poisoned = false
	v.mu.Unlock()
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); !errors.Is(err, os.ErrClosed) {
		t.Fatal("finalized fsync hid closed state", err)
	}
}

type uncertainFinalStore struct {
	FinalStore
	count int
}

func (s *uncertainFinalStore) PutStreamOnce(ctx context.Context, k string, n int64, r io.Reader) error {
	s.count++
	if err := s.FinalStore.PutStreamOnce(ctx, k, n, r); err != nil {
		return err
	}
	return errors.New("transport lost response after publish")
}
func TestFinalUploadUncertainNeverRetries(t *testing.T) {
	ctx := context.Background()
	v, store, expected, path := finalFixture(t)
	key := fmt.Sprintf("final/%s/complete.bin", v.m.VolumeID)
	// The uploader simulates successful publication followed by a lost reply.
	f := &uncertainFinalStore{FinalStore: store}
	v.finalStore = f
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); !errors.Is(err, ErrPending) {
		t.Fatalf("uncertain upload: %v", err)
	}
	if f.count != 1 {
		t.Fatal("unexpected final POST count")
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); !errors.Is(err, ErrPending) {
		t.Fatal("retried an uncertain final upload")
	}
	if f.count != 1 {
		t.Fatal("repeated final POST")
	}
	v.Close()
	v, err := Open(Options{Dir: path, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.RecoverFinal(ctx); err != nil {
		t.Fatal("read-only final recovery:", err)
	}
	rec, ok := v.FinalState()
	if !ok || !rec.Verified {
		t.Fatal("verified final not committed")
	}
}

type ambiguousDeleteStore struct {
	OfflineStore
	count int
}

func (s *ambiguousDeleteStore) DeleteChunk(ctx context.Context, key string) error {
	s.count++
	if err := s.OfflineStore.DeleteChunk(ctx, key); err != nil {
		return err
	}
	if s.count == 1 {
		return errors.New("simulated lost delete reply")
	}
	return nil
}
func TestDeleteQuarantineAndReadOnlyReconciliation(t *testing.T) {
	ctx := context.Background()
	v, store, expected, path := finalFixture(t)
	key := fmt.Sprintf("final/%s/complete.bin", v.m.VolumeID)
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	amb := &ambiguousDeleteStore{OfflineStore: store}
	v.store = amb
	if err := v.GarbageCollect(ctx); !errors.Is(err, ErrPending) {
		t.Fatalf("delete should be uncertain: %v", err)
	}
	if amb.count != 1 {
		t.Fatal("unexpected delete call count")
	}
	if err := v.GarbageCollect(ctx); !errors.Is(err, ErrPending) || amb.count != 1 {
		t.Fatal("uncertain delete retried")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err := Open(Options{Dir: path, Store: amb, FinalStore: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.RecoverGC(ctx); err != nil {
		t.Fatal("read-only GC reconciliation:", err)
	}
	if err := v.GarbageCollect(ctx); err != nil {
		t.Fatal("resume other objects:", err)
	}
	rec, _ := v.FinalState()
	if !rec.GCDone {
		t.Fatal("delete quarantine stalled cleanup")
	}
	got := make([]byte, len(expected))
	if n, e := v.ReadAt(ctx, got, 0); e != nil || n != len(got) || !bytes.Equal(got, expected) {
		t.Fatal("GC damaged readable final")
	}
}
