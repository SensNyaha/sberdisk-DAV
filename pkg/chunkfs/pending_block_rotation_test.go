package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type rewriteRotationStore struct {
	OfflineStore
	keys     []string
	gets     int
	failures map[int]error
}

func (s *rewriteRotationStore) PutOnce(ctx context.Context, key string, p []byte) error {
	s.keys = append(s.keys, key)
	if err := s.OfflineStore.PutOnce(ctx, key, p); err != nil {
		return err
	}
	return s.failures[len(s.keys)]
}
func (s *rewriteRotationStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.gets++
	return s.OfflineStore.Get(ctx, key)
}

func TestPendingBlockRotationWithExactPredecessorPreservesUnknownWrites(t *testing.T) {
	const block = 4096
	base := t.TempDir()
	store := &rewriteRotationStore{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}, failures: map[int]error{
		2: &sdk.APIError{Operation: "/upload/file/{sessionId}", StatusCode: 500},
		3: &sdk.APIError{Operation: "/upload/file/{sessionId}", StatusCode: 503},
	}}
	budget, err := NewTransferBudget(store, filepath.Join(base, "budget"), "rewrite-rotation", 20*block, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	dir := filepath.Join(base, "volume")
	v := createVolume(t, dir, budget, block, 2*block)
	defer v.Close()
	original := bytes.Repeat([]byte{31}, block)
	want := bytes.Clone(original)
	if n, err := v.WriteAt(t.Context(), original, 0); err != nil || n != block {
		t.Fatal(n, err)
	}
	if err := v.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	predecessor := v.m.Blocks["0"]
	for _, rec := range []struct {
		offset int64
		data   []byte
	}{
		{97, []byte("first overlapping rewrite")},
		{105, []byte("latest bytes")},
		{block - 9, []byte("tail data")},
	} {
		if n, err := v.WriteAt(t.Context(), rec.data, rec.offset); err != nil || n != len(rec.data) {
			t.Fatal(n, err)
		}
		copy(want[rec.offset:], rec.data)
	}
	for _, status := range []int{500, 503} {
		if err := v.Sync(t.Context()); !errors.Is(err, ErrPending) || !sdk.IsStatus(err, status) {
			t.Fatal("expected uncertain rewrite", err)
		}
		if err := v.Sync(t.Context()); !sdk.IsStatus(err, status) || status == 503 && sdk.IsStatus(err, 500) {
			t.Fatal("a later generation retained the earlier failure cause", err)
		}
		spend, calls, gets := budget.Stats(), len(store.keys), store.gets
		before, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.ReviewPendingBlockRotation(); !errors.Is(err, ErrInvalid) {
			t.Fatal("missing predecessor was accepted", err)
		}
		for _, proof := range [][]byte{original[:block-1], append(bytes.Clone(original), 1), bytes.Repeat([]byte{9}, block)} {
			if _, err := v.ReviewPendingBlockRotation(proof); !errors.Is(err, ErrCorrupt) {
				t.Fatal("wrong predecessor was accepted", err)
			}
		}
		plan, err := v.ReviewPendingBlockRotation(original)
		if err != nil || plan.PredecessorKey != predecessor.Key || plan.PredecessorSHA256 != predecessor.SHA256 || plan.Intent.SHA256 != digest(want) {
			t.Fatal("reconstruction differs from intended bytes", err)
		}
		marker := digest([]byte("exact marker"))
		stale := plan
		stale.PredecessorSHA256 = digest([]byte("foreign"))
		if err := v.ApplyPendingBlockRotation(t.Context(), stale, marker, original); !errors.Is(err, ErrPending) {
			t.Fatal("stale predecessor binding accepted", err)
		}
		if err := v.ApplyPendingBlockRotation(t.Context(), plan, marker, bytes.Repeat([]byte{1}, block)); !errors.Is(err, ErrCorrupt) {
			t.Fatal("apply did not recheck proof", err)
		}
		after, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("refused proof mutated manifest", err)
		}
		if err := v.ApplyPendingBlockRotation(t.Context(), plan, marker, original); err != nil || v.pendingCause != nil {
			t.Fatal("rotation did not clear only the process-local cause", err)
		}
		if budget.Stats() != spend || len(store.keys) != calls || store.gets != gets {
			t.Fatal("local proof or rotation reached Store or ledger")
		}
		if err := v.ApplyPendingBlockRotation(t.Context(), plan, marker, original); !errors.Is(err, ErrPending) {
			t.Fatal("consumed rotation accepted", err)
		}
		if v.m.Blocks["0"] != predecessor {
			t.Fatal("rotation replaced predecessor before verification")
		}
	}
	if err := v.Sync(t.Context()); err != nil || len(store.keys) != 4 || store.gets != 5 || len(v.m.Superseded) != 2 || len(v.m.Retired) != 1 || v.m.Retired[0] != predecessor {
		t.Fatalf("fresh generation did not commit with historical proofs retained: %v puts=%d gets=%d superseded=%d retired=%d", err, len(store.keys), store.gets, len(v.m.Superseded), len(v.m.Retired))
	}
	if got := readAll(t, v, block); !bytes.Equal(got, want) {
		t.Fatal("rewrites or predecessor gaps lost")
	}
	for _, ref := range v.m.Superseded {
		if data, err := store.OfflineStore.Get(t.Context(), ref.Key); err != nil || !bytes.Equal(data, want) {
			t.Fatal("unknown generation was changed", err)
		}
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := createVolume(t, dir, budget, block, 2*block)
	defer reopened.Close()
	if len(reopened.m.Superseded) != 2 || !bytes.Equal(readAll(t, reopened, block), want) {
		t.Fatal("reopen lost rewritten bytes or unresolved intents")
	}
}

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

func TestPendingBlockRotationReviewsPressureSelectedBlock(t *testing.T) {
	const block = 4096
	ctx := t.Context()
	root := t.TempDir()
	store := &ambiguousRotationStore{OfflineStore: OfflineStore{Root: filepath.Join(root, "cloud")}}
	opts := Options{Dir: filepath.Join(root, "volume"), Store: store, BlockBytes: block, MaxStageBytes: 2 * block}
	v, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { v.Close() }()
	want := make([]byte, 3*block)
	want[len(want)-1] = 0x11
	copy(want, bytes.Repeat([]byte{0x6a}, block))
	if n, err := v.WriteAt(ctx, want[len(want)-1:], int64(len(want)-1)); err != nil || n != 1 {
		t.Fatal("stage sparse tail", n, err)
	}
	if n, err := v.WriteAt(ctx, want[:block], 0); err != nil || n != block {
		t.Fatal("stage dense block", n, err)
	}
	if n, err := v.WriteAt(ctx, want[:block], block); n != 0 || !errors.Is(err, ErrPending) ||
		v.m.Pending == nil || v.m.Pending.Block != 0 || v.m.Records[0].Block != 2 {
		t.Fatal("expected uncertain pressure flush behind the first record", n, err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = OpenExisting(opts)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := v.ReviewPendingBlockRotation()
	if err != nil || plan.Intent.Block != 0 || plan.Intent.Key != store.keys[0] || plan.Intent.SHA256 != digest(want[:block]) {
		t.Fatal("pressure-selected block did not match local evidence", err)
	}
	if err := v.ApplyPendingBlockRotation(ctx, plan, digest([]byte("retained marker"))); err != nil {
		t.Fatal(err)
	}
	if len(store.keys) != 1 || store.gets != 0 || v.StageBytes() != block+1 {
		t.Fatal("rotation reached the Store or disturbed acknowledged staging")
	}
	if err := v.Sync(ctx); err != nil || len(store.keys) != 3 || store.keys[2] != plan.NextKey ||
		v.m.Blocks["2"].Key != store.keys[1] || v.m.Blocks["0"].Key != plan.NextKey {
		t.Fatal("flush did not retain journal order and distinct generations", err)
	}
	if !bytes.Equal(readAll(t, v, len(want)), want) {
		t.Fatal("acknowledged blocks changed across rotation and commit")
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
