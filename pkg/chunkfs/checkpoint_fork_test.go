package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestGenerationFloorCannotClearAnUnknownPut(t *testing.T) {
	base := t.TempDir()
	store := &failedImmutableStore{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}, cause: io.ErrUnexpectedEOF}
	v := createVolume(t, filepath.Join(base, "volume"), store, 4096, 8192)
	defer v.Close()
	if _, err := v.WriteAt(t.Context(), make([]byte, 4096), 0); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(t.Context()); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	sha, err := v.PersistedManifestSHA256()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.AdvanceGenerationFloor(t.Context(), sha, 100); !errors.Is(err, ErrPending) || !v.HasPending() || store.puts != 1 {
		t.Fatal("floor cleared uncertainty or retried upload", err)
	}
}

func TestCarryForwardSpendRejectsAlteredLedgerAndClosedHandle(t *testing.T) {
	base := t.TempDir()
	store := OfflineStore{Root: filepath.Join(base, "cloud")}
	dir := filepath.Join(base, "budget")
	b, err := NewTransferBudget(store, dir, "scope", 5*4096, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	file := filepath.Join(dir, "transfer-budget.json")
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Replace(original, []byte(`"ReservedBytes":0`), []byte(`"ReservedBytes":4096`), 1)
	if bytes.Equal(tampered, original) {
		t.Fatal("fixture did not change disk state")
	}
	if err := os.WriteFile(file, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	if err := b.CarryForwardSpend(t.Context(), digest(tampered), 8192, 2); !errors.Is(err, ErrPending) || b.Stats().ReservedBytes != 0 {
		t.Fatal("altered ledger was silently adopted", err)
	}
	if err := os.WriteFile(file, original, 0600); err != nil {
		t.Fatal(err)
	}
	b.Close()
	if err := b.CarryForwardSpend(t.Context(), digest(original), 8192, 2); !errors.Is(err, ErrPending) {
		t.Fatal("closed ledger changed", err)
	}
}

func TestGenerationFloorPreservesCheckpointAndUsesUnusedNames(t *testing.T) {
	base := t.TempDir()
	store := &rewriteRotationStore{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}}
	dir := filepath.Join(base, "volume")
	v := createVolume(t, dir, store, 4096, 8192)
	defer v.Close()
	want := bytes.Repeat([]byte{31}, 4096)
	if _, err := v.WriteAt(t.Context(), want, 0); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	oldKey := v.RemoteBlocks()[0]
	sha, err := v.PersistedManifestSHA256()
	if err != nil {
		t.Fatal(err)
	}
	stream, err := v.OpenStream(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := v.AdvanceGenerationFloor(t.Context(), sha, 100); !errors.Is(err, ErrBusy) {
		t.Fatal("live stream was not fenced", err)
	}
	stream.Close()
	if _, err := v.WriteAt(t.Context(), []byte{42}, 4096); err != nil {
		t.Fatal(err)
	}
	sha, err = v.PersistedManifestSHA256()
	if err != nil {
		t.Fatal(err)
	}
	before := v.m
	calls, gets := len(store.keys), store.gets
	if err := v.AdvanceGenerationFloor(t.Context(), digest([]byte("stale")), 100); !errors.Is(err, ErrPending) {
		t.Fatal("stale checkpoint accepted", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := v.AdvanceGenerationFloor(ctx, sha, 100); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled floor applied", err)
	}
	for _, floor := range []uint64{v.m.Seq, 0, ^uint64(0) - 1, ^uint64(0)} {
		if err := v.AdvanceGenerationFloor(t.Context(), sha, floor); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid floor accepted", floor, err)
		}
	}
	if err := v.AdvanceGenerationFloor(t.Context(), sha, 100); err != nil {
		t.Fatal(err)
	}
	expected := before
	expected.Seq = 100
	if !reflect.DeepEqual(v.m, expected) || len(store.keys) != calls || store.gets != gets {
		t.Fatal("floor changed checkpoint data or called Store")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, dir, store, 4096, 8192)
	defer v.Close()
	if v.m.Seq != 100 || v.StageBytes() != 1 {
		t.Fatal("floor or staged byte lost on reopen")
	}
	if err := v.Sync(t.Context()); err != nil || store.keys[len(store.keys)-1] != immutableBlockKey(v.m.VolumeID, 1, 101) {
		t.Fatal("new PUT reused an old generation", err)
	}
	if p, err := store.OfflineStore.Get(t.Context(), oldKey); err != nil || !bytes.Equal(p, want) {
		t.Fatal("old object changed", err)
	}
	if got := readAll(t, v, 4097); !bytes.Equal(got, append(want, 42)) {
		t.Fatal("ACK bytes changed")
	}
}

func TestCarryForwardSpendPreservesLimitsAndCannotRefundOrReplay(t *testing.T) {
	base := t.TempDir()
	store := &rewriteRotationStore{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}}
	dir := filepath.Join(base, "budget")
	b, err := NewTransferBudget(store, dir, "fork-scope", 20*4096, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := b.PutOnce(t.Context(), "chunkfs/data", make([]byte, 4096)); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "transfer-budget.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	sha := digest(raw)
	before := b.Stats()
	for _, next := range []struct {
		bytes int64
		ops   uint64
	}{{4095, 3}, {8192, 0}, {4096, 1}, {20*4096 + 1, 3}, {8192, MaxLiveTransferOps + 1}} {
		if err := b.CarryForwardSpend(t.Context(), sha, next.bytes, next.ops); !errors.Is(err, ErrInvalid) {
			t.Fatal("refund or invalid totals accepted", next, err)
		}
	}
	if err := b.CarryForwardSpend(t.Context(), digest([]byte("stale")), 12288, 3); !errors.Is(err, ErrBusy) {
		t.Fatal("stale ledger accepted", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := b.CarryForwardSpend(ctx, sha, 12288, 3); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled carry applied", err)
	}
	if b.Stats() != before {
		t.Fatal("refusals changed spend")
	}
	if err := b.CarryForwardSpend(t.Context(), sha, 12288, 3); err != nil {
		t.Fatal(err)
	}
	after := b.Stats()
	if after.Scope != before.Scope || after.MaximumBytes != before.MaximumBytes || after.ReservedBytes != 12288 || after.AttemptedOps != 3 || len(store.keys) != 1 || store.gets != 0 {
		t.Fatal("carry changed authority or called Store", after)
	}
	if err := b.CarryForwardSpend(t.Context(), sha, 16384, 4); !errors.Is(err, ErrBusy) {
		t.Fatal("consumed plan replayed", err)
	}
	b.Close()
	b, err = NewTransferBudget(store, dir, "fork-scope", 20*4096, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.Stats() != after {
		t.Fatal("joined spend lost on restart")
	}
	if _, err := b.Get(t.Context(), "chunkfs/data"); err != nil || b.Stats().ReservedBytes != 16384 || b.Stats().AttemptedOps != 4 {
		t.Fatal("normal reservations did not follow carry", err)
	}
}
