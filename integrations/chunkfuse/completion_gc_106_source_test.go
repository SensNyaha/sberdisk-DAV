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
	"testing"

	"example.com/go-sberdisk/pkg/chunkfs"
)

// Exercise the real GC transaction at the scale of the accepted 384 MiB
// two-file provider's 106 source objects, without cloud mutation or a token.
// The five bounded passes must be durable across owner reopen, must not
// double-dispatch any delete, and must retain the verified ordinary final.
func TestGCExecution106SourcesFiveBoundedOfflinePasses(t *testing.T) {
	const sources = 106
	const blockBytes = 4096
	const passSize = 24
	ctx := t.Context()
	base := t.TempDir()
	state := filepath.Join(base, "state")
	root := filepath.Join(base, "cloud")
	offline := chunkfs.OfflineStore{Root: root}
	n, err := openNamespaceWithConfig(state, offline, blockBytes, 256<<10, 512<<10, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.close)
	qdir := filepath.Join(base, "queue")
	if err := os.Mkdir(qdir, 0700); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(qdir)
	if err != nil {
		t.Fatal(err)
	}
	mnt := filepath.Join(base, "mnt")
	if err := q.prepare(ctx, n, mnt); err != nil {
		t.Fatal(err)
	}
	item, err := n.create(nsRoot, "one.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, sources*blockBytes-17)
	for i := range data {
		data[i] = byte((i/4096*17+i%251)%253 + 1)
	}
	for i := 0; i < sources; i++ {
		start := i * blockBytes
		end := min(start+blockBytes, len(data))
		if _, err = n.WriteAt(ctx, item.ID, data[start:end], int64(start)); err != nil {
			t.Fatalf("original source block %d: %v", i, err)
		}
	}
	raw := completionMetainfo([]string{"one.bin"}, [][]byte{data}, false)
	meta, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.register(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if err = q.enqueue(ctx, meta.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	if err = q.process(ctx, n, meta.InfoHash); err != nil {
		t.Fatal(err)
	}
	store := &gcExecutionStore{OfflineStore: offline}
	plan, err := planCompletionGC(ctx, n, q, meta.InfoHash, store, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if plan.SourceObjects != sources || len(plan.Files) != 1 || plan.FinalBytes != int64(len(data)) ||
		plan.SourceBytes != sources*blockBytes {
		t.Fatalf("expected 106 original sources + one final: count=%d files=%d source_bytes=%d", plan.SourceObjects, len(plan.Files), plan.SourceBytes)
	}
	sha, err := gcPlanSHA(plan)
	if err != nil {
		t.Fatal(err)
	}
	for step, want := range []int{24, 48, 72, 96, 106} {
		if err := executeCompletionGCBounded(ctx, n, q, plan, sha, "", store, noGCQuarantine, step > 0, false, passSize); err != nil {
			t.Fatalf("bounded GC pass %d: %v", step+1, err)
		}
		tx, err := q.readGCTx(sha)
		if err != nil || tx.MaxSourcesPerPass != passSize || len(tx.Attempts) != want || len(store.deletes) != want {
			t.Fatalf("durable pass %d attempts=%d deletes=%d err=%v", step+1, len(tx.Attempts), len(store.deletes), err)
		}
		wantPhase := "paused"
		if want == sources {
			wantPhase = "complete"
		}
		if tx.Phase != wantPhase {
			t.Fatalf("GC pass %d phase=%s expected=%s", step+1, tx.Phase, wantPhase)
		}
		if err := q.gcFence(ctx); want < sources && !errors.Is(err, chunkfs.ErrBusy) || want == sources && err != nil {
			t.Fatalf("GC pass %d fence=%v", step+1, err)
		}
		if want < sources {
			n.close()
			n, err = openNamespaceForReview(state, offline, blockBytes, 256<<10, 512<<10, 0, true)
			if err != nil {
				t.Fatalf("owner cold reopen at pass %d: %v", step+1, err)
			}
			if err = q.prepare(ctx, n, mnt); err != nil {
				t.Fatal(err)
			}
		}
	}
	seen := make(map[string]bool, sources)
	for _, key := range store.deletes {
		if seen[key] {
			t.Fatal("source deletion was dispatched twice", key)
		}
		seen[key] = true
	}
	for _, src := range plan.Files[0].Sources {
		ok, err := store.ChunkExists(ctx, src.Key)
		if err != nil || ok {
			t.Fatal("source still retained after confirmed GC", err)
		}
	}
	if err := executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, false); err != nil || len(store.deletes) != sources {
		t.Fatal("completed GC replayed a source deletion", err)
	}
	n.close()
	n, err = openNamespaceForReview(state, offline, blockBytes, 256<<10, 512<<10, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if err := q.prepare(ctx, n, mnt); err != nil {
		t.Fatal(err)
	}
	v := n.volume(item.ID)
	refs, err := v.InspectReferences()
	if err != nil || !refs.Final.GCDone || len(refs.References) != 0 {
		t.Fatal("cold final retained source dependencies or lost GC state", err)
	}
	received := make([]byte, len(data))
	count, err := v.ReadAt(ctx, received, 0)
	sum := sha256.Sum256(received)
	if err != nil || count != len(data) || !bytes.Equal(data, received) ||
		hex.EncodeToString(sum[:]) != plan.Files[0].Final.SHA256 {
		t.Fatal("cold final SHA/bytes not preserved", count, err)
	}
	t.Logf("GC_106_SOURCE_5_BOUNDED_PASSES_PASS passes=[24,24,24,24,10] bytes=%d original_final_sha=%s", len(data), hex.EncodeToString(sum[:]))
}
