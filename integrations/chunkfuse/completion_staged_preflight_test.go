//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type stagedPutProbe struct {
	chunkfs.OfflineStore
	putCalls atomic.Int64
}

func (s *stagedPutProbe) PutOnce(ctx context.Context, key string, payload []byte) error {
	s.putCalls.Add(1)
	return s.OfflineStore.PutOnce(ctx, key, payload)
}

// This runs on a real local filesystem and its files persist through the
// closed/reopened volume owner. No provider PUT is allowed for a false event.
func TestCompletionStagedPreflightRejectsFalsePieceBeforeCloudPut(t *testing.T) {
	base := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	n, err := openNamespaceWithConfig(filepath.Join(base, "state"), store, 65536, 131072, 131072, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	qdir := filepath.Join(base, "queue")
	if err := os.Mkdir(qdir, 0700); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(qdir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := q.prepare(ctx, n, filepath.Join(base, "mnt")); err != nil {
		t.Fatal(err)
	}
	f, err := n.create(nsRoot, "unclean.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	good := bytes.Repeat([]byte{0x36}, 19003)
	bad := append([]byte(nil), good...)
	bad[18000] ^= 1
	if nr, err := n.WriteAt(ctx, f.ID, bad, 0); err != nil || nr != len(bad) {
		t.Fatalf("write: %d %v", nr, err)
	}
	if got := len(n.volume(f.ID).RemoteBlocks()); got != 0 {
		t.Fatalf("source uploaded during staging: %d", got)
	}
	raw := completionMetainfo([]string{"unclean.bin"}, [][]byte{good}, false)
	meta, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.register(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if err := q.enqueue(ctx, meta.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	if err := q.processTracked(ctx, n, meta.InfoHash, nil, true); !errors.Is(err, chunkfs.ErrCorrupt) {
		t.Fatalf("invalid torrent was not rejected: %v", err)
	}
	j, err := q.readJob(meta.InfoHash)
	if err != nil || j.State != "blocked" || j.Attempts != 1 {
		t.Fatalf("invalid job must block on first pass: state=%s attempts=%d err=%v", j.State, j.Attempts, err)
	}
	if got := len(n.volume(f.ID).RemoteBlocks()); got != 0 {
		t.Fatalf("invalid torrent uploaded %d blocks", got)
	}
	if got := n.volume(f.ID).StageBytes(); got != int64(len(bad)) {
		t.Fatalf("invalid torrent pruned staged data: %d", got)
	}
	if err := q.processTracked(ctx, n, meta.InfoHash, nil, true); err != nil {
		t.Fatalf("blocked invalid job did not remain inert: %v", err)
	}
	j, err = q.readJob(meta.InfoHash)
	if err != nil || j.State != "blocked" || j.Attempts != 1 {
		t.Fatalf("blocked invalid job changed after poll: state=%s attempts=%d err=%v", j.State, j.Attempts, err)
	}
	if got := len(n.volume(f.ID).RemoteBlocks()); got != 0 {
		t.Fatalf("blocked invalid job uploaded %d blocks", got)
	}
	if got := n.volume(f.ID).StageBytes(); got != int64(len(bad)) {
		t.Fatalf("blocked invalid job pruned staged data: %d", got)
	}
}

// The explicit Store probe is tested on a standalone Volume because namespace
// identity deliberately rejects arbitrary wrappers around cloud credentials.
func TestStagedCompletionPieceReaderDispatchesNoPUT(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	store := &stagedPutProbe{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}}
	v, err := chunkfs.Open(chunkfs.Options{Dir: filepath.Join(base, "volume"), Store: store, BlockBytes: 65536, MaxStageBytes: 65536})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	good := bytes.Repeat([]byte{0x73}, 31011)
	if n, err := v.WriteAt(ctx, good, 0); n != len(good) || err != nil {
		t.Fatalf("write: %d %v", n, err)
	}
	meta, err := parseCompletionTorrent(completionMetainfo([]string{"stage.bin"}, [][]byte{good}, false))
	if err != nil {
		t.Fatal(err)
	}
	entries := []completionEntry{{File: "stage.bin", Size: int64(len(good))}}
	if err = readCompletionPieces(ctx, meta, []*chunkfs.Volume{v}, entries, true); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(good)
	if entries[0].SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatal("staged file digest")
	}
	bad := append([]byte(nil), good...)
	bad[len(bad)-1] ^= 0xff
	wrong, err := parseCompletionTorrent(completionMetainfo([]string{"stage.bin"}, [][]byte{bad}, false))
	if err != nil {
		t.Fatal(err)
	}
	if err = readCompletionPieces(ctx, wrong, []*chunkfs.Volume{v}, entries, true); !errors.Is(err, chunkfs.ErrCorrupt) {
		t.Fatalf("incorrect torrent piece was accepted: %v", err)
	}
	var mismatch *completionPieceMismatch
	if !errors.As(err, &mismatch) || mismatch.FileIndex != 0 || mismatch.PieceIndex != 1 || mismatch.TorrentOffset != 16384 {
		t.Fatalf("piece mismatch location was not retained: %#v", mismatch)
	}
	if got := store.putCalls.Load(); got != 0 {
		t.Fatalf("verification dispatched %d immutable uploads", got)
	}
}
