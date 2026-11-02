package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func v76Fixture(t *testing.T) (TorrentV1SingleFile, []byte, string, string) {
	t.Helper()
	payload := bytes.Repeat([]byte("R"), 16<<10)
	_, meta := torrentFixture(t, payload)
	stage := v69CustomStage(t, 0, payload, 8192)
	root := filepath.Join(t.TempDir(), "batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	return meta, payload, stage, root
}
func v76WriteCrashFragments(t *testing.T, dir string, payload []byte, slot int, fragments int) {
	t.Helper()
	for i := 0; i < fragments; i++ {
		begin := slot*8192 + i*4096
		if err := os.WriteFile(subslotFragmentPath(dir, i), payload[begin:begin+4096], 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := syncDirectory(dir); err != nil {
		t.Fatal(err)
	}
}
func TestV76OfflinePromotesTwoCrashCompleteSlots(t *testing.T) {
	meta, body, stage, root := v76Fixture(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		dir := batchSpoolDir(root, i)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := InitializeTorrentV1SingleSubslot(ctx, meta, 0, stage, dir, i, 4096); err != nil {
			t.Fatal(err)
		}
		v76WriteCrashFragments(t, dir, body, i, 2)
	}
	before, err := InspectTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096)
	if err != nil || before.Ready || before.SpoolsComplete != 2 ||
		before.SlotsMissing != 2 || before.MissingNetworkBytes != 0 {
		t.Fatalf("crash-spools not recognized %+v %v", before, err)
	}
	recovered, err := RecoverTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096)
	if err != nil || recovered.PromotedSlots != 2 || recovered.RemainingSlots != 0 ||
		!recovered.Ready || recovered.CompleteSpools != 2 {
		t.Fatalf("offline recovery failed %+v %v", recovered, err)
	}
	if err := VerifyTorrentV1SparsePiece(ctx, meta, 0, stage); err != nil {
		t.Fatal(err)
	}
	again, err := RecoverTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096)
	if err != nil || again.PromotedSlots != 0 || !again.Ready {
		t.Fatalf("idempotent recovery failed %+v %v", again, err)
	}
}
func TestV76LeavesIncompleteSpoolUnmodified(t *testing.T) {
	meta, body, stage, root := v76Fixture(t)
	ctx := context.Background()
	dir := batchSpoolDir(root, 0)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(ctx, meta, 0, stage, dir, 0, 4096); err != nil {
		t.Fatal(err)
	}
	v76WriteCrashFragments(t, dir, body, 0, 1)
	out, err := RecoverTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096)
	if err != nil || out.PromotedSlots != 0 || out.RemainingSlots != 2 || out.Ready {
		t.Fatalf("incomplete source was promoted %+v %v", out, err)
	}
	if _, err := os.Stat(sparseBlockPath(stage, 0)); !os.IsNotExist(err) {
		t.Fatalf("incomplete spool wrote stage slot: %v", err)
	}
}
func TestV76WrongHashKeepsFinalStageSlotUncommitted(t *testing.T) {
	meta, body, stage, root := v76Fixture(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		dir := batchSpoolDir(root, i)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := InitializeTorrentV1SingleSubslot(ctx, meta, 0, stage, dir, i, 4096); err != nil {
			t.Fatal(err)
		}
		v76WriteCrashFragments(t, dir, body, i, 2)
	}
	wrong := batchSpoolDir(root, 1)
	if err := os.WriteFile(subslotFragmentPath(wrong, 1), bytes.Repeat([]byte("X"), 4096), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RecoverTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupted spool promoted trusted stage %v", err)
	}
	if _, err := os.Lstat(sparseBlockPath(stage, 1)); !os.IsNotExist(err) {
		t.Fatalf("final wrong slot committed: %v", err)
	}
}
func TestV76MultiFileOfflineRecoveryCrossBoundary(t *testing.T) {
	_, meta, body := multiTorrentFixture(t)
	chunk := body[:16<<10]
	ctx := context.Background()
	stage := v69CustomStage(t, 0, chunk, 8192)
	root := filepath.Join(t.TempDir(), "batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		dir := batchSpoolDir(root, i)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := InitializeTorrentV1MultiSubslot(ctx, meta, 0, stage, dir, i, 4096); err != nil {
			t.Fatal(err)
		}
		v76WriteCrashFragments(t, dir, chunk, i, 2)
	}
	report, err := RecoverTorrentV1MultiBatch(ctx, meta, 0, stage, root, 4096)
	if err != nil || !report.Ready || report.PromotedSlots != 2 {
		t.Fatalf("multi-file crossing piece not recovered: %+v %v", report, err)
	}
}
func TestV76RejectForeignRootLockedAndCancellation(t *testing.T) {
	meta, _, stage, root := v76Fixture(t)
	ctx := context.Background()
	guard, err := AcquireManifestLock(filepath.Join(root, "torrent-batch"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecoverTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("guard ignored: %v", err)
	}
	if err := guard.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := RecoverTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "unapproved.txt"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RecoverTorrentV1SingleBatch(context.Background(), meta, 0, stage, root, 4096); !errors.Is(err, ErrInvalid) {
		t.Fatalf("foreign root file accepted: %v", err)
	}
}
