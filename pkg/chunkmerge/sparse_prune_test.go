package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type v61RO struct{ *stageMockStore }

func (s *v61RO) Open(_ context.Context, id string) (io.ReadCloser, error) {
	b, ok := s.objects[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func v61PruneFixture(t *testing.T) (string, string, string, SparseStageSpec, *v61RO) {
	t.Helper()
	manifest, stage, raw, spec, store := stageUploadFixture(t)
	store.objects[testStageTarget] = raw
	m, err := Load(manifest)
	if err != nil {
		t.Fatal(err)
	}
	m.Parts = []Part{{ID: testStageTarget, Offset: spec.Offset, Size: spec.Size, SHA256: spec.SHA256, Verified: true}}
	if err := SaveAtomic(manifest, m); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(filepath.Dir(manifest), "sdk-journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	return manifest, stage, journal, spec, &v61RO{stageMockStore: store}
}

func TestV61DryRunPreservesStageAndOptInPruneReclaimsBlocks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux local durable prune accepted")
	}
	manifest, stage, journal, spec, store := v61PruneFixture(t)
	plan, err := CheckSparsePruneEligible(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit)
	if err != nil || !plan.CloudReadbackVerified || !plan.ManifestRecordVerified ||
		!plan.NoSDKPending || !plan.NoLocalPending || plan.Bytes != spec.Size ||
		plan.Blocks != sparseBlockCount(spec) {
		t.Fatalf("incorrect safe plan %+v %v", plan, err)
	}
	if _, err := os.Stat(sparseBlockPath(stage, 0)); err != nil {
		t.Fatal("dry-run removed blocks", err)
	}
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, false); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unapproved cleanup executed %v", err)
	}
	done, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, true)
	if err != nil || done.Bytes != spec.Size {
		t.Fatalf("local cleanup failed %+v %v", done, err)
	}
	if _, err := os.Stat(sparseSpecPath(stage)); !os.IsNotExist(err) {
		t.Fatalf("stage descriptor remains %v", err)
	}
	if _, err := os.Stat(sparseBlockPath(stage, 0)); !os.IsNotExist(err) {
		t.Fatalf("stage blocks remain %v", err)
	}
	if _, err := os.Stat(sparseGuard(stage) + ".guard"); err != nil {
		t.Fatalf("stable guard removed: %v", err)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 1 || m.Parts[0].ID != testStageTarget {
		t.Fatalf("manifest removed remote reference %+v %v", m, err)
	}
	if store.uploads != 0 || store.verifies != 2 {
		t.Fatalf("unexpected cloud activity uploads=%d verifies=%d", store.uploads, store.verifies)
	}
}
func TestV61SDKQuarantineBlocksPruneEvenForUnrelatedPath(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	manifest, stage, journal, spec, store := v61PruneFixture(t)
	pending := filepath.Join(journal, "abcdef.pending")
	if err := os.WriteFile(pending, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, true); err == nil {
		t.Fatal("malformed SDK quarantine ignored")
	}
	if err := os.Remove(pending); err != nil {
		t.Fatal(err)
	}
	// Real valid pending marker of another cloud object also blocks.
	writeV61OtherSDKMarker(t, journal, spec.Size)
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, true); !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("unrelated SDK quarantine ignored: %v", err)
	}
	if store.verifies != 0 {
		t.Fatal("cloud GET occurred after SDK marker")
	}
	if _, err := os.Stat(sparseSpecPath(stage)); err != nil {
		t.Fatal("unsafe deletion happened", err)
	}
}
func writeV61OtherSDKMarker(t *testing.T, journal string, size int64) {
	t.Helper()
	// Existing test helper produces a valid marker for the exact target,
	// which is enough to exercise the stronger any-pending barrier.
	digest := sha256.Sum256([]byte("sberdisk-sandbox-upload-v1\x00" + testStageRoot + "\x00" + testStageTarget))
	marker := filepath.Join(journal, hex.EncodeToString(digest[:])+".pending")
	writeV60Marker(t, marker, SparseStageSpec{Size: size}, "")
}
func TestV61ApplicationPendingBlocksPruneBeforeCloudGET(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	manifest, stage, journal, spec, store := v61PruneFixture(t)
	if err := os.WriteFile(intentPath(manifest), []byte("pending-uncertain"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, true); !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("application intent ignored: %v", err)
	}
	if store.verifies != 0 {
		t.Fatal("GET happened with uncertain app intent")
	}
	if _, err := os.Stat(sparseBlockPath(stage, 0)); err != nil {
		t.Fatal("local block deleted", err)
	}
	_ = spec
}
func TestV61RemoteMissingOrBadStageNeverPruned(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	manifest, stage, journal, _, store := v61PruneFixture(t)
	delete(store.objects, testStageTarget)
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, true); !errors.Is(err, ErrUnverified) {
		t.Fatalf("missing cloud accepted: %v", err)
	}
	if _, err := os.Stat(sparseSpecPath(stage)); err != nil {
		t.Fatal("removed on remote failure", err)
	}
	if err := os.WriteFile(sparseBlockPath(stage, 0), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	oldReads := store.verifies
	if _, err := CheckSparsePruneEligible(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt staged bytes accepted: %v", err)
	}
	if store.verifies != oldReads {
		t.Fatal("GET after local hash failure")
	}
}
func TestV61UnknownFileAndWrongManifestPartBlockPrune(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	manifest, stage, journal, _, store := v61PruneFixture(t)
	extra := filepath.Join(stage, "not-owned-by-chunk")
	if err := os.WriteFile(extra, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, true); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown stage file ignored: %v", err)
	}
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	m, err := Load(manifest)
	if err != nil {
		t.Fatal(err)
	}
	m.Parts[0].Level = 1
	if err := SaveAtomic(manifest, m); err != nil {
		t.Fatal(err)
	}
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, true); !errors.Is(err, ErrInvalid) {
		t.Fatalf("compacted-only part authorized raw pruning: %v", err)
	}
	if store.verifies != 0 {
		t.Fatal("cloud GET on invalid manifest or unknown stage files")
	}
}
func TestV61GuardAndBudgetPreventRemoval(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	manifest, stage, journal, spec, store := v61PruneFixture(t)
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, spec.Size-1, true); !errors.Is(err, ErrInvalid) {
		t.Fatalf("budget ignored %v", err)
	}
	guard, err := AcquireManifestLock(sparseGuard(stage))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit, true); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("active stage guard ignored %v", err)
	}
	if err := guard.Close(); err != nil {
		t.Fatal(err)
	}
	if store.verifies != 0 {
		t.Fatal("GET occurred despite early refusal")
	}
}
