//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/go-sberdisk/pkg/chunkfs"
)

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
	for i := 0; i < 3; i++ {
		j, err := q.readJob(meta.InfoHash)
		if err != nil {
			t.Fatal(err)
		}
		j.NotBefore = j.NotBefore.Add(-24 * time.Hour)
		if err = q.save(meta.InfoHash+".job", j, false); err != nil {
			t.Fatal(err)
		}
		err = q.processTracked(ctx, n, meta.InfoHash, nil, true)
		if !errors.Is(err, chunkfs.ErrCorrupt) {
			t.Fatalf("pass %d admitted invalid torrent: %v", i, err)
		}
		if got := len(n.volume(f.ID).RemoteBlocks()); got != 0 {
			t.Fatalf("pass %d uploaded %d blocks", i, got)
		}
		if got := n.volume(f.ID).StageBytes(); got != int64(len(bad)) {
			t.Fatalf("pass %d pruned invalid data: %d", i, got)
		}
	}
	j, err := q.readJob(meta.InfoHash)
	if err != nil || j.State != "blocked" {
		t.Fatalf("invalid job must block: %v %+v", err, j.State)
	}
}
