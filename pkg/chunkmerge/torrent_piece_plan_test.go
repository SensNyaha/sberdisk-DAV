package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
)

func TestV68ExactSinglePiecePlanTracksGapsAndCompleteness(t *testing.T) {
	payload := bytes.Repeat([]byte("Z"), 16<<10)
	_, meta := torrentFixture(t, payload)
	stage, _ := v66Stage(t, 0, payload)
	initial, err := PlanTorrentV1SinglePiece(context.Background(), meta, 0, stage)
	if err != nil || initial.Ready || initial.NextBlock != 0 ||
		initial.PresentBlocks != 0 || initial.RemainingBytes != int64(len(payload)) ||
		!reflect.DeepEqual(initial.MissingBlocks, []int{0, 1, 2, 3}) {
		t.Fatalf("initial plan: %+v %v", initial, err)
	}
	for _, i := range []int{3, 1} {
		if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, i, payload[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	middle, err := PlanTorrentV1SinglePiece(context.Background(), meta, 0, stage)
	if err != nil || middle.Ready || middle.NextBlock != 0 ||
		middle.PresentBytes != 8192 || middle.RemainingBytes != 8192 ||
		!reflect.DeepEqual(middle.MissingBlocks, []int{0, 2}) {
		t.Fatalf("partial plan: %+v %v", middle, err)
	}
	for _, i := range []int{2, 0} {
		if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, i, payload[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	final, err := PlanTorrentV1SinglePiece(context.Background(), meta, 0, stage)
	if err != nil || !final.Ready || final.NextBlock != -1 ||
		final.RemainingBytes != 0 || len(final.MissingBlocks) != 0 ||
		final.PresentBlocks != 4 {
		t.Fatalf("complete plan: %+v %v", final, err)
	}
	bad := meta
	bad.PieceHashes = append([][20]byte(nil), meta.PieceHashes...)
	bad.PieceHashes[0][0] ^= 1
	if _, err := PlanTorrentV1SinglePiece(context.Background(), bad, 0, stage); !errors.Is(err, ErrUnverified) {
		t.Fatalf("SHA1 mismatch declared plan ready: %v", err)
	}
}
func TestV68MultiFileGlobalPiecePlanAndShortTail(t *testing.T) {
	_, meta, global := multiTorrentFixture(t)
	piece := global[:16<<10]
	stage, _ := v66Stage(t, 0, piece)
	before, err := PlanTorrentV1MultiPiece(context.Background(), meta, 0, stage)
	if err != nil || before.NextBlock != 0 || before.Size != int64(len(piece)) {
		t.Fatalf("bad multi plan: %+v %v", before, err)
	}
	for _, i := range []int{2, 0, 3, 1} {
		if _, err := PutTorrentV1MultiPieceBlock(context.Background(), meta, 0, stage, i, piece[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	after, err := PlanTorrentV1MultiPiece(context.Background(), meta, 0, stage)
	if err != nil || !after.Ready || after.NextBlock != -1 {
		t.Fatalf("cross-file piece not marked complete: %+v %v", after, err)
	}
	// Wrong global piece offset must not acquire or modify a different stage.
	if _, err := PlanTorrentV1MultiPiece(context.Background(), meta, 1, stage); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong multi-file piece alignment accepted: %v", err)
	}
}
func TestV68RejectMutatedStageHeldGuardAndCancel(t *testing.T) {
	payload := bytes.Repeat([]byte("K"), 16<<10)
	_, meta := torrentFixture(t, payload)
	stage, _ := v66Stage(t, 0, payload)
	guard, err := AcquireManifestLock(sparseGuard(stage))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PlanTorrentV1SinglePiece(context.Background(), meta, 0, stage); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("active stage guard ignored: %v", err)
	}
	if err := guard.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PlanTorrentV1SinglePiece(ctx, meta, 0, stage); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored: %v", err)
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, 0, payload[:4096]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sparseBlockPath(stage, 0), []byte("invalid slot"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanTorrentV1SinglePiece(context.Background(), meta, 0, stage); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt stage was counted: %v", err)
	}
}
