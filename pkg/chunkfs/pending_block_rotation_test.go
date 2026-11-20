package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type ambiguousRotationStore struct {
	OfflineStore
	keys []string
	gets int
}

func (s *ambiguousRotationStore) PutOnce(ctx context.Context, key string, p []byte) error {
	s.keys = append(s.keys, key)
	if err := s.OfflineStore.PutOnce(ctx, key, p); err != nil {
		return err
	}
	if len(s.keys) == 1 {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (s *ambiguousRotationStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.gets++
	return s.OfflineStore.Get(ctx, key)
}

func TestPendingBlockRotationPreservesAnAppliedButUnknownGeneration(t *testing.T) {
	const block = 4096
	ctx := t.Context()
	base := t.TempDir()
	store := &ambiguousRotationStore{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}}
	budget, err := NewTransferBudget(store, filepath.Join(base, "ledger"), "rotation", 20*block, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	dir := filepath.Join(base, "volume")
	opts := Options{Dir: dir, Store: budget, BlockBytes: block, MaxStageBytes: 2 * block}
	v, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { v.Close() }()
	want := bytes.Repeat([]byte{0x6a}, block)
	if n, err := v.WriteAt(ctx, want, 0); err != nil || n != block {
		t.Fatal("acknowledged staging failed", err)
	}
	if err := v.Sync(ctx); !errors.Is(err, ErrPending) || len(store.keys) != 1 || store.gets != 0 {
		t.Fatal("lost response did not preserve a pending intent", err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = OpenExisting(opts)
	if err != nil {
		t.Fatal(err)
	}
	spend := budget.Stats()
	plan, err := v.ReviewPendingBlockRotation()
	if err != nil || plan.Intent.Key != store.keys[0] || plan.NextKey == plan.Intent.Key || plan.Intent.SHA256 != digest(want) {
		t.Fatal("exact local recovery proof unavailable", err)
	}
	marker := digest([]byte("exact retained marker"))
	incorrect := plan
	incorrect.NextKey = plan.Intent.Key
	if err := v.ApplyPendingBlockRotation(ctx, incorrect, marker); !errors.Is(err, ErrPending) || !v.HasPending() {
		t.Fatal("stale plan changed the manifest", err)
	}
	if err := v.ApplyPendingBlockRotation(ctx, plan, marker); err != nil || v.HasPending() || v.StageBytes() != block {
		t.Fatal("reviewed local rotation failed or lost data", err)
	}
	if budget.Stats() != spend || len(store.keys) != 1 || store.gets != 0 {
		t.Fatal("local rotation reached the Store or changed the ledger")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.ApplyPendingBlockRotation(ctx, plan, marker); !errors.Is(err, ErrPending) {
		t.Fatal("consumed plan remained replayable", err)
	}
	if len(v.m.Superseded) != 1 || v.m.Superseded[0] != (SupersededBlockIntent{Intent: plan.Intent, MarkerSHA256: marker}) {
		t.Fatal("reopen lost exact unresolved generation")
	}
	if err := v.Sync(ctx); err != nil || len(store.keys) != 2 || store.keys[1] != plan.NextKey || store.gets != 1 || v.RemoteBlocks()[0] != plan.NextKey {
		t.Fatal("next upload did not use the different key", err)
	}
	if err := v.BindPublication(ctx, "files/recovered.bin"); err != nil {
		t.Fatal(err)
	}
	if err := v.Finalize(ctx, "files/recovered.bin", block, digest(want)); err != nil {
		t.Fatal("ordinary publication after rotation did not verify", err)
	}
	if err := v.GarbageCollect(ctx); !errors.Is(err, ErrPending) {
		t.Fatal("unresolved old generation did not fence cleanup", err)
	}
	if _, err := v.InspectReferences(); !errors.Is(err, ErrPending) {
		t.Fatal("cleanup review missed the unresolved old generation", err)
	}
	if old, err := store.OfflineStore.Get(ctx, plan.Intent.Key); err != nil || !bytes.Equal(old, want) {
		t.Fatal("the uncertain remote generation was modified", err)
	}
}

func TestOpenExistingPreservesUnreferencedStaging(t *testing.T) {
	dir := t.TempDir()
	opts := Options{Dir: dir, Store: OfflineStore{Root: filepath.Join(t.TempDir(), "objects")}}
	if _, err := OpenExisting(opts); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("review opened missing metadata", err)
	}
	v, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(dir, "stage", "record-00000000000000000001.bin")
	if err := os.WriteFile(orphan, []byte("unreferenced evidence"), 0600); err != nil {
		t.Fatal(err)
	}
	v, err = OpenExisting(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if p, err := os.ReadFile(orphan); err != nil || string(p) != "unreferenced evidence" {
		t.Fatal("maintenance open removed local evidence", err)
	}
}
