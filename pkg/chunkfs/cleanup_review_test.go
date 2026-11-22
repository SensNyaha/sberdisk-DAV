package chunkfs

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestReferenceReviewDetachedBoundedAndPreservesEvidence(t *testing.T) {
	v, _, original, dir := finalFixture(t)
	defer v.Close()
	if err := v.Finalize(context.Background(), "final/"+v.VolumeID()+"/test.bin", int64(len(original)), digest(original)); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	r, err := v.InspectReferences()
	if err != nil {
		t.Fatal(err)
	}
	if r.DirtyBytes != 0 || r.Pending != nil || r.Final == nil || !r.Final.Verified || len(r.ManifestSHA256) != 64 || len(r.References) != len(v.RemoteBlocks())+len(v.RetiredBlocks()) {
		t.Fatal("review omitted evidence")
	}
	sha := r.ManifestSHA256
	r.References[0].Key = "modified"
	r.Final.Verified = false
	copy, err := v.InspectReferences()
	if err != nil || copy.ManifestSHA256 != sha || !copy.Final.Verified || copy.References[0].Key == "modified" {
		t.Fatal("review aliases live state")
	}
	after, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if string(before) != string(after) {
		t.Fatal("review changed manifest")
	}
	v.mu.Lock()
	old := v.m.Retired
	v.m.Retired = make([]BlockRef, MaxCleanupReviewReferences+1)
	count := len(v.m.Blocks) + len(v.m.Retired)
	v.mu.Unlock()
	var limit *ReferenceReviewLimitError
	if rejected, err := v.InspectReferences(); !errors.Is(err, ErrBudget) || !errors.As(err, &limit) ||
		limit.Observed != count || limit.Limit != MaxCleanupReviewReferences || len(rejected.References) != 0 {
		t.Fatal("unbounded snapshot", err)
	}
	if observed, err := v.InspectReferencesWithLimit(MaxReadOnlyReviewReferences); err != nil || len(observed.References) != count {
		t.Fatal("bounded detached observation must include all references", err)
	}
	if _, err := v.InspectReferencesWithLimit(MaxReadOnlyReviewReferences + 1); !errors.Is(err, ErrInvalid) {
		t.Fatal("review accepted an unbounded cap", err)
	}
	v.mu.Lock()
	v.m.Retired = old
	v.poisoned = true
	v.mu.Unlock()
	if _, err = v.InspectReferences(); !errors.Is(err, ErrPending) {
		t.Fatal("poison ignored", err)
	}
	v.Close()
	if _, err = v.InspectReferences(); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("closed ignored", err)
	}
}

func TestObjectInspectionUsesSharedMetadataAdmission(t *testing.T) {
	v, store, _, _ := finalFixture(t)
	defer v.Close()
	key := v.RemoteBlocks()[0]
	b, err := NewTransferBudget(store, t.TempDir(), "cleanup-review", 8192, 4096, 8192)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	net, err := NewNetworkBudget(1, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	bounded, err := NewNetworkStore(b, net, 4096)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := NewReadCache(bounded, 4096)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		id, e := cache.InspectObject(context.Background(), key)
		if e != nil || id.ID != 0 || id.Size != 4096 {
			t.Fatal("metadata observation", id, e)
		}
	}
	if _, err = cache.Get(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	s := b.Stats()
	if s.ReservedBytes != 4096 || s.AttemptedOps != 3 {
		t.Fatal("inspection bypassed durable op admission", s)
	}
	n := net.Stats()
	if n.Peak != 1 || n.Active != 0 {
		t.Fatal("metadata admission leaked", n)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = cache.InspectObject(ctx, key); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel ignored", err)
	}
	if b.Stats().AttemptedOps != 3 {
		t.Fatal("canceled metadata consumed admission")
	}
}
