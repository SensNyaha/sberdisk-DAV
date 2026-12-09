//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// A torrent piece crosses from a 16,383-byte staged file into the next
// file's first byte. Reject a mismatched cross-file piece before any upload.
func TestCompletionStagedPreflightCrossFileRejectsBeforePUT(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	n, err := openNamespaceWithConfig(filepath.Join(root, "state"), store, 4096, 32768, 65536, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	queuePath := filepath.Join(root, "queue")
	if err := os.Mkdir(queuePath, 0700); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(queuePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.prepare(ctx, n, filepath.Join(root, "mnt")); err != nil {
		t.Fatal(err)
	}
	dir, err := n.create(nsRoot, "Release", "dir")
	if err != nil {
		t.Fatal(err)
	}

	names := []string{"first.bin", "second.bin"}
	good := [][]byte{
		bytes.Repeat([]byte{0x3a}, 16383),
		bytes.Repeat([]byte{0x4b}, 12001),
	}
	ids := make([]string, len(names))
	staged := make([]int64, len(names))
	for i, name := range names {
		entry, err := n.create(dir.ID, name, "file")
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = entry.ID
		payload := append([]byte(nil), good[i]...)
		if i == 1 {
			payload[0] ^= 1
		}
		if got, err := n.WriteAt(ctx, entry.ID, payload, 0); err != nil || got != len(payload) {
			t.Fatalf("staging file %s: %d %v", name, got, err)
		}
		staged[i] = int64(len(payload))
		if blocks := len(n.volume(entry.ID).RemoteBlocks()); blocks != 0 {
			t.Fatalf("unexpected source PUT before completion: file=%s blocks=%d", name, blocks)
		}
	}

	raw := completionMetainfo(names, good, true)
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

	err = q.processTracked(ctx, n, meta.InfoHash, nil, true)
	if !errors.Is(err, chunkfs.ErrCorrupt) {
		t.Fatalf("cross-file piece checksum was not checked before uploading: %v", err)
	}
	for i, id := range ids {
		v := n.volume(id)
		if v.StageBytes() != staged[i] || v.HasPending() || len(v.RemoteBlocks()) != 0 {
			t.Fatalf("invalid torrent changed source state for %s: staged=%d pending=%t remote=%d", names[i], v.StageBytes(), v.HasPending(), len(v.RemoteBlocks()))
		}
		if _, exists := v.FinalState(); exists {
			t.Fatalf("invalid torrent published %s", names[i])
		}
	}
	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "blocked" || job.Attempts != 1 {
		t.Fatalf("invalid staged cross-file job not retained: state=%s attempts=%d err=%v", job.State, job.Attempts, err)
	}
	if err := q.processTracked(ctx, n, meta.InfoHash, nil, true); err != nil {
		t.Fatalf("blocked cross-file job was retried: %v", err)
	}
	job, err = q.readJob(meta.InfoHash)
	if err != nil || job.State != "blocked" || job.Attempts != 1 {
		t.Fatalf("blocked cross-file job changed after poll: state=%s attempts=%d err=%v", job.State, job.Attempts, err)
	}
}
