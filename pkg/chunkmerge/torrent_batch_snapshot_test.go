package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func v75Fixture(t *testing.T) (TorrentV1SingleFile, []byte, string, string) {
	t.Helper()
	data := bytes.Repeat([]byte("V"), 64<<10)
	h := sha1.Sum(data)
	meta := TorrentV1SingleFile{Name: "fixture.bin", Length: 64 << 10,
		PieceLength: 64 << 10, PieceHashes: [][20]byte{h}, InfoHash: strings.Repeat("c", 40)}
	stage := v69CustomStage(t, 0, data, 16<<10)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	return meta, data, stage, root
}
func TestV75AccurateMissingPeerPayloadAndSlotsAfterRestart(t *testing.T) {
	meta, data, stage, root := v75Fixture(t)
	ctx := context.Background()
	check, err := InspectTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096)
	if err != nil || check.Ready || check.SlotsTotal != 4 ||
		check.SlotsMissing != 4 || check.MissingNetworkBytes != 64<<10 ||
		check.MissingNetworkRequests != 16 || check.SpoolsStarted != 0 {
		t.Fatalf("empty piece snapshot %+v %v", check, err)
	}
	spool0 := batchSpoolDir(root, 0)
	if err := os.Mkdir(spool0, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(ctx, meta, 0, stage, spool0, 0, 4096); err != nil {
		t.Fatal(err)
	}
	if _, err := PutTorrentV1SinglePeerFragment(ctx, meta, 0, stage, spool0, 0, 4096, 8192, data[8192:12288]); err != nil {
		t.Fatal(err)
	}
	partial, err := InspectTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096)
	if err != nil || partial.SpoolsStarted != 1 || partial.SpoolsComplete != 0 ||
		partial.SpoolReceivedBytes != 4096 || partial.MissingNetworkBytes != 60<<10 ||
		partial.MissingNetworkRequests != 15 || partial.Slots[0].StageCommitted ||
		partial.Slots[0].MissingNetworkRequests != 3 {
		t.Fatalf("partial piece snapshot %+v %v", partial, err)
	}
	// Fill one local slot; independent trusted SHA256 and torrent SHA1
	// still cannot mark the WHOLE piece verified yet.
	for _, at := range []int64{0, 4096, 12288} {
		if _, err := PutTorrentV1SinglePeerFragment(ctx, meta, 0, stage, spool0, 0, 4096, at, data[at:at+4096]); err != nil {
			t.Fatal(err)
		}
	}
	after, err := InspectTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096)
	if err != nil || after.Ready || after.SlotsCommitted != 1 ||
		after.SpoolsComplete != 1 || after.MissingNetworkBytes != 48<<10 ||
		after.MissingNetworkRequests != 12 {
		t.Fatalf("after slot promotion %+v %v", after, err)
	}
}
func TestV75MultiFileCommittedStageWithUnstartedSpools(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	body := all[:16<<10]
	stage := v69CustomStage(t, 0, body, 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	first, err := InspectTorrentV1MultiBatch(context.Background(), meta, 0, stage, root, 1024)
	if err != nil || first.MissingNetworkRequests != 16 || first.MissingNetworkBytes != 16<<10 {
		t.Fatalf("multi piece initial status %+v %v", first, err)
	}
	for i := 0; i < 4; i++ {
		if _, err := PutTorrentV1MultiPieceBlock(context.Background(), meta, 0, stage, i, body[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	done, err := InspectTorrentV1MultiBatch(context.Background(), meta, 0, stage, root, 1024)
	if err != nil || !done.Ready || done.SlotsCommitted != 4 ||
		done.MissingNetworkRequests != 0 || done.MissingNetworkBytes != 0 {
		t.Fatalf("completed multi piece status %+v %v", done, err)
	}
}
func TestV75FailClosedForeignAndMalformedSpool(t *testing.T) {
	meta, data, stage, root := v75Fixture(t)
	ctx := context.Background()
	dir := batchSpoolDir(root, 0)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(ctx, meta, 0, stage, dir, 0, 4096); err != nil {
		t.Fatal(err)
	}
	wrongHash := meta
	wrongHash.InfoHash = strings.Repeat("d", 40)
	if _, err := InspectTorrentV1SingleBatch(ctx, wrongHash, 0, stage, root, 4096); !errors.Is(err, ErrInvalid) {
		t.Fatalf("foreign torrent metadata accepted %v", err)
	}
	if _, err := InspectTorrentV1SingleBatch(ctx, meta, 0, stage, root, 1024); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong request size accepted for existing spool %v", err)
	}
	if _, err := PutTorrentV1SinglePeerFragment(ctx, meta, 0, stage, dir, 0, 4096, 0, data[:4096]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(subslotFragmentPath(dir, 0), []byte("wrong length"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("broken existing fragment accepted %v", err)
	}
	if err := os.Remove(subslotFragmentPath(dir, 0)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "slot-99999"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unexpected slot index accepted %v", err)
	}
}
func TestV75LockCancelAndNoNetworking(t *testing.T) {
	meta, _, stage, root := v75Fixture(t)
	guard, err := AcquireManifestLock(filepath.Join(root, "torrent-batch"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectTorrentV1SingleBatch(context.Background(), meta, 0, stage, root, 4096); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("batch guard ignored %v", err)
	}
	if err := guard.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := InspectTorrentV1SingleBatch(ctx, meta, 0, stage, root, 4096); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled status accepted %v", err)
	}
	for _, count := range []int64{0, 1000, 16385} {
		if _, err := InspectTorrentV1SingleBatch(context.Background(), meta, 0, stage, root, count); !errors.Is(err, ErrInvalid) {
			t.Fatalf("unsafe request size %d accepted: %v", count, err)
		}
	}
}
