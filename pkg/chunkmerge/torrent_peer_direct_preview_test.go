package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestV88OfflineDirectPreviewRespectsExactBudgets(t *testing.T) {
	body := bytes.Repeat([]byte("Z"), 16<<10)
	meta, stage, spool := v70Setup(t, body, 16<<10, 4096)
	for _, tc := range []struct {
		rx, tx         int64
		wanted         int
		rxCost, txCost int64
	}{
		{4187, 90, 0, 0, 0},
		{4188, 89, 0, 0, 0},
		{4188, 90, 1, 4188, 90},
		{8297, 107, 2, 8297, 107},
		{8297, 90, 1, 4188, 90},
	} {
		cfg := v72Config(4)
		cfg.MaxWireReadBytes = tc.rx
		cfg.MaxWireWriteBytes = tc.tx
		p, err := PreviewTorrentV1SingleDirect(context.Background(), meta, stage, spool, cfg)
		if err != nil || p.PlannedRequests != tc.wanted ||
			p.PendingFragments != 4 || p.RemainingAfterPlanned != 4-tc.wanted ||
			p.PlannedUsefulBytes != int64(tc.wanted*4096) ||
			p.MinimumWireReadBytes != tc.rxCost ||
			p.MinimumWireWriteBytes != tc.txCost ||
			p.UnusedWriteAtMinimum != tc.tx-tc.txCost {
			t.Fatalf("RX=%d TX=%d wrong direct preview %+v %v", tc.rx, tc.tx, p, err)
		}
	}
	check, e := InspectTorrentSubslot(context.Background(), spool)
	if e != nil || check.Present != 0 {
		t.Fatalf("preview wrote a fragment %+v %v", check, e)
	}
}
func TestV88OfflineDirectPreviewAfterPartiallyReceivedSpool(t *testing.T) {
	body := bytes.Repeat([]byte("P"), 16<<10)
	meta, stage, spool := v70Setup(t, body, 16<<10, 4096)
	if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096, 0, body[:4096]); err != nil {
		t.Fatal(err)
	}
	cfg := v72Config(4)
	cfg.MaxWireReadBytes = 4188
	cfg.MaxWireWriteBytes = 90
	p, err := PreviewTorrentV1SingleDirect(context.Background(), meta, stage, spool, cfg)
	if err != nil || p.PendingFragments != 3 || p.PlannedRequests != 1 ||
		p.RemainingAfterPlanned != 2 || p.OfflinePromotable {
		t.Fatalf("partial spool preview wrong %+v %v", p, err)
	}
	for i := 1; i < 4; i++ {
		at := int64(i * 4096)
		if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096, at, body[at:at+4096]); err != nil {
			t.Fatal(err)
		}
	}
	finished, e := PreviewTorrentV1SingleDirect(context.Background(), meta, stage, spool, cfg)
	if e != nil || !finished.OfflinePromotable || finished.PendingFragments != 0 ||
		finished.MinimumWireReadBytes != 0 || finished.MinimumWireWriteBytes != 0 {
		t.Fatalf("complete local spool still costs peer traffic %+v %v", finished, e)
	}
}
func TestV88MultiDirectPreviewAndInvalidInput(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	stage := v69CustomStage(t, 0, all[:16<<10], 16<<10)
	spool := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1MultiSubslot(context.Background(), meta, 0, stage, spool, 0, 4096); err != nil {
		t.Fatal(err)
	}
	cfg := v72Config(4)
	cfg.MaxWireReadBytes = 8297
	cfg.MaxWireWriteBytes = 90
	p, e := PreviewTorrentV1MultiDirect(context.Background(), meta, stage, spool, cfg)
	if e != nil || p.PlannedRequests != 1 || p.PlannedUsefulBytes != 4096 {
		t.Fatalf("multi preview %+v %v", p, e)
	}
	for _, bad := range []int64{0, -1, MaxTorrentWireWriteLimit + 1} {
		c := cfg
		c.MaxWireWriteBytes = bad
		if _, e := PreviewTorrentV1MultiDirect(context.Background(), meta, stage, spool, c); !errors.Is(e, ErrInvalid) {
			t.Fatalf("bad TX cap %d accepted: %v", bad, e)
		}
	}
}
