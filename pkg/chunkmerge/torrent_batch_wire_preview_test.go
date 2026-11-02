package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestV82WireAwarePreviewExactOneAndTwoFrames(t *testing.T) {
	meta, _, stage, root := v75Fixture(t)
	ctx := context.Background()
	oneShort, err := PreviewTorrentV1SingleBudgetWithWireLimit(ctx, meta, 0, stage, root, 4096, 8192, 4187)
	if err != nil || oneShort.PlannedRequests != 0 || oneShort.MinimumWireBytes != 0 ||
		oneShort.WireReadBudget != 4187 || oneShort.UnusedWireAtMinimum != 4187 {
		t.Fatalf("underfloor preview planned a network request %+v %v", oneShort, err)
	}
	exact, err := PreviewTorrentV1SingleBudgetWithWireLimit(ctx, meta, 0, stage, root, 4096, 8192, 4188)
	if err != nil || exact.PlannedRequests != 1 || exact.PlannedBytes != 4096 ||
		exact.MinimumWireBytes != 4188 || exact.UnusedWireAtMinimum != 0 ||
		exact.PlannedPeerSessions != 1 {
		t.Fatalf("wire 4188 should fit exactly one response %+v %v", exact, err)
	}
	both, err := PreviewTorrentV1SingleBudgetWithWireLimit(ctx, meta, 0, stage, root, 4096, 8192, 8297)
	if err != nil || both.PlannedRequests != 2 || both.PlannedBytes != 8192 ||
		both.MinimumWireBytes != 8297 || both.UnusedWireAtMinimum != 0 ||
		both.PlannedPeerSessions != 1 {
		t.Fatalf("wire 8297 should fit exactly two responses %+v %v", both, err)
	}
}
func TestV82ShortFinal83ByteMinimumSocketPreview(t *testing.T) {
	source := append(bytes.Repeat([]byte("A"), 16<<10), bytes.Repeat([]byte("B"), 83)...)
	_, meta := torrentFixture(t, source)
	stage := v69CustomStage(t, 16<<10, source[16<<10:], 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		wire    int64
		req     int
		minimum int64
	}{
		{174, 0, 0}, {175, 1, 175},
	} {
		got, err := PreviewTorrentV1SingleBudgetWithWireLimit(context.Background(), meta, 1,
			stage, root, 16<<10, 83, tc.wire)
		if err != nil || got.PlannedRequests != tc.req || got.MinimumWireBytes != tc.minimum {
			t.Fatalf("short final wire allowance %d wrong %+v %v", tc.wire, got, err)
		}
	}
}
func TestV82WireBudgetPreviewMultiAndInvalid(t *testing.T) {
	_, meta, global := multiTorrentFixture(t)
	stage := v69CustomStage(t, 0, global[:16<<10], 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	got, err := PreviewTorrentV1MultiBudgetWithWireLimit(context.Background(),
		meta, 0, stage, root, 4096, 8192, 2*(68+11+13+4096))
	if err != nil || got.PlannedPeerSessions != 2 || got.PlannedRequests != 2 ||
		got.MinimumWireBytes != 2*(68+11+13+4096) {
		t.Fatalf("multi-file wire prediction failed %+v %v", got, err)
	}
	for _, bad := range []int64{0, -1, MaxTorrentWireReadLimit + 1} {
		if _, err := PreviewTorrentV1MultiBudgetWithWireLimit(context.Background(),
			meta, 0, stage, root, 4096, 8192, bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("wire budget %d unexpectedly allowed %v", bad, err)
		}
	}
}
