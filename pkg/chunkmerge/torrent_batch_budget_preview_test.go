package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestV78EmptyAndPartialBudgetPreview(t *testing.T) {
	meta, data, stage, root := v75Fixture(t)
	ctx := context.Background()
	empty, err := PreviewTorrentV1SingleBudget(ctx, meta, 0, stage, root, 4096, 8192)
	if err != nil || empty.PlannedBytes != 8192 || empty.UnusedBytes != 0 ||
		empty.PlannedPeerSessions != 1 || empty.PlannedRequests != 2 ||
		empty.RemainingRequests != 16 || len(empty.Slots) != 4 ||
		empty.Slots[0].PlannedRequests != 2 || empty.Slots[1].PlannedRequests != 0 {
		t.Fatalf("wrong empty preview %+v %v", empty, err)
	}
	spool := batchSpoolDir(root, 0)
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(ctx, meta, 0, stage, spool, 0, 4096); err != nil {
		t.Fatal(err)
	}
	if _, err := PutTorrentV1SinglePeerFragment(ctx, meta, 0, stage, spool, 0, 4096, 8192, data[8192:12288]); err != nil {
		t.Fatal(err)
	}
	partial, err := PreviewTorrentV1SingleBudget(ctx, meta, 0, stage, root, 4096, 8192)
	if err != nil || partial.PlannedBytes != 8192 || partial.PlannedRequests != 2 ||
		partial.RemainingRequests != 15 || partial.Slots[0].RemainingRequests != 3 {
		t.Fatalf("wrong partial preview %+v %v", partial, err)
	}
}
func TestV78ShortTail83BytePreflight(t *testing.T) {
	data := append(bytes.Repeat([]byte("Q"), 16<<10), bytes.Repeat([]byte("T"), 83)...)
	_, meta := torrentFixture(t, data)
	stage := v69CustomStage(t, 16<<10, data[16<<10:], 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	p, err := PreviewTorrentV1SingleBudget(context.Background(), meta, 1, stage, root,
		16<<10, 83)
	if err != nil || p.PlannedBytes != 83 || p.PlannedRequests != 1 ||
		p.PlannedPeerSessions != 1 || p.UnusedBytes != 0 || p.Ready {
		t.Fatalf("short final piece preview wrong %+v %v", p, err)
	}
	short, err := PreviewTorrentV1SingleBudget(context.Background(), meta, 1, stage, root,
		16<<10, 82)
	if err != nil || short.PlannedBytes != 0 || short.UnusedBytes != 82 ||
		short.PlannedPeerSessions != 0 {
		t.Fatalf("budget 82 planned full 83-byte response %+v %v", short, err)
	}
	// No spool directories may be created just by previewing.
	if _, err := os.Stat(batchSpoolDir(root, 0)); !os.IsNotExist(err) {
		t.Fatalf("preview modified per-slot spool: %v", err)
	}
}
func TestV78FullyReceivedSpoolPromotableWithoutTCP(t *testing.T) {
	meta, body, stage, root := v76Fixture(t)
	ctx := context.Background()
	dir := batchSpoolDir(root, 0)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(ctx, meta, 0, stage, dir, 0, 4096); err != nil {
		t.Fatal(err)
	}
	v76WriteCrashFragments(t, dir, body, 0, 2)
	p, err := PreviewTorrentV1SingleBudget(ctx, meta, 0, stage, root, 4096, 1)
	if err != nil || p.OfflinePromotableSlots != 1 ||
		!p.Slots[0].PromotableOffline || p.PlannedBytes != 0 ||
		p.PlannedPeerSessions != 0 || p.UnusedBytes != 1 {
		t.Fatalf("local promotion incorrectly scheduled as network %+v %v", p, err)
	}
}
func TestV78MultiFileAndInvalidInputs(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	stage := v69CustomStage(t, 0, all[:16<<10], 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	p, err := PreviewTorrentV1MultiBudget(context.Background(), meta, 0, stage, root, 4096, 8192)
	if err != nil || p.PlannedBytes != 8192 || p.PlannedRequests != 2 ||
		p.PlannedPeerSessions != 2 {
		t.Fatalf("wrong multi preview %+v %v", p, err)
	}
	for _, n := range []int64{0, -1, MaxAuthorizedTorrentPeerSessionBytes + 1} {
		if _, err := PreviewTorrentV1MultiBudget(context.Background(), meta, 0, stage, root, 4096, n); !errors.Is(err, ErrInvalid) {
			t.Fatalf("budget %d accepted %v", n, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PreviewTorrentV1MultiBudget(ctx, meta, 0, stage, root, 4096, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored %v", err)
	}
}
