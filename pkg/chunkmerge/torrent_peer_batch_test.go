package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func v74Server(t *testing.T, infohash string, payload []byte, connections int) (string, <-chan error, func()) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		defer close(done)
		for i := 0; i < connections; i++ {
			conn, e := listener.Accept()
			if e != nil {
				done <- e
				return
			}
			if e := serveV72Peer(conn, infohash, payload, 1, "bitfield"); e != nil {
				done <- e
				return
			}
		}
		done <- nil
	}()
	return listener.Addr().String(), done, func() { _ = listener.Close() }
}
func v74Config(budget int64) TorrentPinnedBatchConfig {
	return TorrentPinnedBatchConfig{
		PieceIndex: 0, RequestBytes: 4096,
		MaxNetworkBytes: budget, LocalPeerID: peerFixtureID(),
	}
}
func TestV74BudgetedWholePieceAutoSpoolsAndResumesAcrossCalls(t *testing.T) {
	payload := bytes.Repeat([]byte("B"), 16<<10)
	meta, stage, _ := v70Setup(t, payload, 4096, 4096)
	root := filepath.Join(t.TempDir(), "private-batch-root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	target, done, shutdown := v74Server(t, meta.InfoHash, payload, 4)
	defer shutdown()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	first, err := RunTorrentV1SinglePinnedBatch(ctx, target, "127.0.0.1", stage, root,
		true, meta, v74Config(8192))
	if err != nil || first.Sessions != 2 || first.NetworkBytes != 8192 ||
		first.SlotsCompleted != 2 || first.SlotsRemaining != 2 || first.Ready {
		t.Fatalf("bounded first half failed: %+v %v", first, err)
	}
	for i := 0; i < 2; i++ {
		spool := batchSpoolDir(root, i)
		state, err := InspectTorrentSubslot(ctx, spool)
		if err != nil || !state.Complete {
			t.Fatalf("slot %d not durable %+v %v", i, state, err)
		}
	}
	second, err := RunTorrentV1SinglePinnedBatch(ctx, target, "127.0.0.1", stage, root,
		true, meta, v74Config(8192))
	if err != nil || second.Sessions != 2 || second.NetworkBytes != 8192 ||
		second.SlotsCompleted != 2 || second.SlotsRemaining != 0 || !second.Ready {
		t.Fatalf("resume failed: %+v %v", second, err)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if err := VerifyTorrentV1SparsePiece(ctx, meta, 0, stage); err != nil {
		t.Fatal(err)
	}
	// All slots now pass the trusted hash; no dial is needed.
	doneResult, err := RunTorrentV1SinglePinnedBatch(ctx, "127.0.0.1:1", "127.0.0.1",
		stage, root, true, meta, v74Config(4096))
	if err != nil || !doneResult.Ready || doneResult.Sessions != 0 || doneResult.NetworkBytes != 0 {
		t.Fatalf("verified completion should be offline: %+v %v", doneResult, err)
	}
}
func TestV74MultiFileCrossBoundaryWholePiece(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	piece := all[:16<<10]
	stage := v69CustomStage(t, 0, piece, 4096)
	root := filepath.Join(t.TempDir(), "private-batch-root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	target, done, shutdown := v74Server(t, meta.InfoHash, piece, 4)
	defer shutdown()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := RunTorrentV1MultiPinnedBatch(ctx, target, "127.0.0.1",
		stage, root, true, meta, v74Config(16<<10))
	if err != nil || result.Sessions != 4 || result.NetworkBytes != 16<<10 ||
		result.SlotsCompleted != 4 || result.SlotsRemaining != 0 || !result.Ready {
		t.Fatalf("cross-file piece not verified: %+v %v", result, err)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
func TestV74RefuseUnapprovedExtraFilesAndUnsafeSpoolRoots(t *testing.T) {
	payload := bytes.Repeat([]byte("C"), 16<<10)
	meta, stage, _ := v70Setup(t, payload, 4096, 4096)
	root := filepath.Join(t.TempDir(), "private-batch-root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := RunTorrentV1SinglePinnedBatch(ctx, "127.0.0.1:9", "127.0.0.1",
		stage, root, false, meta, v74Config(16384)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unapproved batch accepted: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "unowned.tmp"), []byte("unexpected"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunTorrentV1SinglePinnedBatch(ctx, "127.0.0.1:9", "127.0.0.1",
		stage, root, true, meta, v74Config(16384)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown private-root file accepted: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "unowned.tmp")); err != nil {
		t.Fatal(err)
	}
	for _, amount := range []int64{0, 100, MaxAuthorizedTorrentPeerSessionBytes + 1} {
		if _, err := RunTorrentV1SinglePinnedBatch(ctx, "127.0.0.1:9", "127.0.0.1",
			stage, root, true, meta, v74Config(amount)); !errors.Is(err, ErrInvalid) {
			t.Fatalf("unsafe budget %d accepted %v", amount, err)
		}
	}
	if _, err := RunTorrentV1SinglePinnedBatch(ctx, "127.0.0.1:9", "127.0.0.1",
		stage, stage, true, meta, v74Config(16<<10)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("stage reused as batch root: %v", err)
	}
}
