package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestV84ExactInboundOutboundUsefulThreeBudgets(t *testing.T) {
	meta, _, stage, root := v75Fixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		tx                        int64
		requests                  int
		useful, rx, write, unused int64
	}{
		{89, 0, 0, 0, 0, 89},
		{90, 1, 4096, 4188, 90, 0},
		{106, 1, 4096, 4188, 90, 16},
		{107, 2, 8192, 8297, 107, 0},
	} {
		p, err := PreviewTorrentV1SingleBudgetWithWireLimits(ctx, meta, 0,
			stage, root, 4096, 8192, 8297, tc.tx)
		if err != nil || p.PlannedRequests != tc.requests || p.PlannedBytes != tc.useful ||
			p.MinimumWireBytes != tc.rx || p.MinimumWireWrittenBytes != tc.write ||
			p.UnusedWireWriteAtMinimum != tc.unused || p.WireWriteBudget != tc.tx {
			t.Fatalf("triple-budget preview TX=%d incorrect %+v %v", tc.tx, p, err)
		}
	}
}
func TestV84TwoSocketCumulativeTXPreviewAcrossSlots(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	stage := v69CustomStage(t, 0, all[:16<<10], 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	p, err := PreviewTorrentV1MultiBudgetWithWireLimits(context.Background(), meta, 0,
		stage, root, 4096, 16<<10, 16<<10, 180)
	if err != nil || p.PlannedPeerSessions != 2 || p.PlannedRequests != 2 ||
		p.PlannedBytes != 8192 || p.MinimumWireWrittenBytes != 180 ||
		p.UnusedWireWriteAtMinimum != 0 {
		t.Fatalf("two socket TX preview incorrect %+v %v", p, err)
	}
}
func TestV84ShortFinalPieceTXBudget(t *testing.T) {
	all := append(bytes.Repeat([]byte("A"), 16<<10), bytes.Repeat([]byte("B"), 83)...)
	_, meta := torrentFixture(t, all)
	stage := v69CustomStage(t, 16<<10, all[16<<10:], 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, cap := range []struct {
		tx       int64
		requests int
	}{{89, 0}, {90, 1}} {
		p, err := PreviewTorrentV1SingleBudgetWithWireLimits(context.Background(),
			meta, 1, stage, root, 16<<10, 83, 175, cap.tx)
		if err != nil || p.PlannedRequests != cap.requests {
			t.Fatalf("short final at TX=%d incorrect %+v %v", cap.tx, p, err)
		}
		if cap.requests == 1 && (p.MinimumWireWrittenBytes != 90 || p.MinimumWireBytes != 175) {
			t.Fatalf("incorrect full frame costs %+v", p)
		}
	}
}
func TestV84InvalidOutboundLimitsAndNoNetwork(t *testing.T) {
	meta, _, stage, root := v75Fixture(t)
	for _, limit := range []int64{-1, 0, MaxTorrentWireWriteLimit + 1} {
		if _, err := PreviewTorrentV1SingleBudgetWithWireLimits(context.Background(), meta, 0,
			stage, root, 4096, 8192, 8192, limit); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad TX cap %d accepted %v", limit, err)
		}
	}
	p, err := PreviewTorrentV1SingleBudgetWithWireLimits(context.Background(), meta, 0,
		stage, root, 4096, 8192, 8297, 90)
	if err != nil || p.PlannedRequests != 1 {
		t.Fatalf("local-only preview failed: %+v %v", p, err)
	}
	if _, err := os.Stat(batchSpoolDir(root, 0)); !os.IsNotExist(err) {
		t.Fatalf("preview created a spool: %v", err)
	}
}
