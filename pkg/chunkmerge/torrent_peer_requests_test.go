package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func v69CustomStage(t *testing.T, at int64, payload []byte, blockBytes int64) string {
	t.Helper()
	stage := filepath.Join(t.TempDir(), "private-stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(payload)
	spec := SparseStageSpec{Version: 1, Offset: at, Size: int64(len(payload)),
		BlockBytes: blockBytes, SHA256: hex.EncodeToString(digest[:])}
	if err := InitializeSparseStage(stage, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	return stage
}
func TestV69SplitOne64KiBSparseSlotIntoFourPeerRequests(t *testing.T) {
	bytes64 := bytes.Repeat([]byte("A"), 64<<10)
	digest := sha1.Sum(bytes64)
	meta := TorrentV1SingleFile{Length: int64(len(bytes64)), PieceLength: 64 << 10,
		PieceHashes: [][20]byte{digest}, InfoHash: strings.Repeat("a", 40)}
	stage := v69CustomStage(t, 0, bytes64, 64<<10)
	plan, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage,
		DefaultTorrentPeerRequestBytes, 8)
	if err != nil || plan.Ready || plan.PendingCount != 4 || plan.Truncated ||
		len(plan.Requests) != 4 || plan.MissingBlocks != 1 {
		t.Fatalf("bad request plan %+v %v", plan, err)
	}
	for i, r := range plan.Requests {
		if r.PieceIndex != 0 || r.Begin != int64(i)*(16<<10) ||
			r.Length != 16<<10 || r.SparseBlockIndex != 0 ||
			r.BlockOffset != r.Begin {
			t.Fatalf("invalid wire request %+v", r)
		}
		wire, err := EncodeTorrentPeerRequest(r)
		if err != nil || binary.BigEndian.Uint32(wire[0:4]) != 13 ||
			wire[4] != 6 || binary.BigEndian.Uint32(wire[5:9]) != 0 ||
			binary.BigEndian.Uint32(wire[9:13]) != uint32(r.Begin) ||
			binary.BigEndian.Uint32(wire[13:17]) != 16<<10 {
			t.Fatalf("wrong BEP3 request frame: %x %v", wire, err)
		}
	}
	capped, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage, 16<<10, 2)
	if err != nil || capped.PendingCount != 4 || !capped.Truncated ||
		len(capped.Requests) != 2 {
		t.Fatalf("request budget ignored %+v %v", capped, err)
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, 0, bytes64); err != nil {
		t.Fatal(err)
	}
	done, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage, 16<<10, 2)
	if err != nil || !done.Ready || done.PendingCount != 0 ||
		len(done.Requests) != 0 || done.Truncated {
		t.Fatalf("finished stage was re-requested %+v %v", done, err)
	}
}
func TestV69SparseMissingOnlyAndShortFinalPiece(t *testing.T) {
	all := bytes.Repeat([]byte("Q"), 16<<10+83)
	_, meta := torrentFixture(t, all)
	piece := all[16<<10:]
	stage := v69CustomStage(t, 16<<10, piece, 4096)
	plan, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 1, stage, 16<<10, 8)
	if err != nil || plan.PendingCount != 1 || plan.Requests[0].Length != 83 ||
		plan.Requests[0].Begin != 0 {
		t.Fatalf("final short torrent piece request invalid %+v %v", plan, err)
	}
	head := all[:16<<10]
	stage2 := v69CustomStage(t, 0, head, 4096)
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage2, 1, head[4096:8192]); err != nil {
		t.Fatal(err)
	}
	p, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage2, 4096, 8)
	if err != nil || p.PendingCount != 3 || !reflect.DeepEqual(
		[]int{p.Requests[0].SparseBlockIndex, p.Requests[1].SparseBlockIndex, p.Requests[2].SparseBlockIndex},
		[]int{0, 2, 3}) {
		t.Fatalf("already committed slot requested %+v %v", p, err)
	}
}
func TestV69MultiFileCrossBoundaryRangeMapping(t *testing.T) {
	_, meta, data := multiTorrentFixture(t)
	piece := data[:16<<10]
	stage := v69CustomStage(t, 0, piece, 16384)
	plan, err := PlanTorrentV1MultiPeerRequests(context.Background(), meta, 0, stage, 8192, 4)
	if err != nil || plan.PendingCount != 2 || len(plan.Requests) != 2 ||
		plan.Requests[1].Begin != 8192 || plan.Requests[1].Length != 8192 {
		t.Fatalf("cross-file piece peer wire mapping wrong %+v %v", plan, err)
	}
	if _, err := PlanTorrentV1MultiPeerRequests(context.Background(), meta, 1, stage, 8192, 4); !errors.Is(err, ErrInvalid) {
		t.Fatalf("mismatched multi piece accepted %v", err)
	}
}
func TestV69InputBoundsAndStageSafety(t *testing.T) {
	payload := bytes.Repeat([]byte("R"), 16<<10)
	_, meta := torrentFixture(t, payload)
	stage := v69CustomStage(t, 0, payload, 4096)
	for _, tc := range []struct {
		size int64
		max  int
	}{
		{0, 1}, {1, 1}, {1001, 1}, {16385, 1}, {16384, 0}, {16384, MaxTorrentPeerRequestBatch + 1},
	} {
		if _, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage, tc.size, tc.max); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid limit %+v accepted: %v", tc, err)
		}
	}
	for _, wire := range []TorrentPeerRequest{
		{PieceIndex: -1, Begin: 0, Length: 1024},
		{PieceIndex: 0, Begin: -1, Length: 1024},
		{PieceIndex: 0, Begin: 0, Length: 0},
		{PieceIndex: 0, Begin: 0, Length: 16385},
		{PieceIndex: 0, Begin: 64 << 20, Length: 1},
	} {
		if _, err := EncodeTorrentPeerRequest(wire); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid wire %+v accepted: %v", wire, err)
		}
	}
	guard, err := AcquireManifestLock(sparseGuard(stage))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage, 16<<10, 4); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("active stage lock ignored %v", err)
	}
	if err := guard.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PlanTorrentV1SinglePeerRequests(ctx, meta, 0, stage, 16<<10, 4); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored %v", err)
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, 2, payload[8192:12288]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sparseBlockPath(stage, 2), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage, 16<<10, 4); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt stage accepted %v", err)
	}
}
