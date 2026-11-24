//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"example.com/go-sberdisk/pkg/chunkfs"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

// The 512 MiB live provider inventory has 172 original source objects.
// This hermetic test exercises the full eight-pass transactional lifecycle
// with a 24-POST bound, durable cold reopen after every pause, and a
// non-mutating metadata HTTP 502 at pass five. It never calls SberDisk.
func TestGCExecution172SourcesEightBoundedOfflinePasses(t *testing.T) {
	const sources, blockBytes, limit = 172, 4096, 24
	ctx := t.Context()
	base := t.TempDir()
	state, queue, mnt := filepath.Join(base, "state"), filepath.Join(base, "queue"), filepath.Join(base, "mnt")
	offline := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	n, err := openNamespaceWithConfig(state, offline, blockBytes, 256<<10, 512<<10, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { n.close() })
	if err = os.Mkdir(queue, 0700); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.prepare(ctx, n, mnt); err != nil {
		t.Fatal(err)
	}
	item, err := n.create(nsRoot, "large512.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, sources*blockBytes-17)
	for i := range data {
		data[i] = byte((i/31+i%179)%251 + 1)
	}
	for i := 0; i < sources; i++ {
		start := i * blockBytes
		end := min(start+blockBytes, len(data))
		if _, err = n.WriteAt(ctx, item.ID, data[start:end], int64(start)); err != nil {
			t.Fatalf("source block %d: %v", i, err)
		}
	}
	raw := completionMetainfo([]string{"large512.bin"}, [][]byte{data}, false)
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
	if plan.SourceObjects != sources || plan.SourceBytes != sources*blockBytes ||
		len(plan.Files) != 1 || plan.FinalBytes != int64(len(data)) {
		t.Fatalf("512-tier source inventory mismatch: objects=%d bytes=%d finals=%d", plan.SourceObjects, plan.SourceBytes, len(plan.Files))
	}
	sha, err := gcPlanSHA(plan)
	if err != nil {
		t.Fatal(err)
	}
	proof := &gcMetadata502ProofStore{gcExecutionStore: store, failKey: plan.Files[0].Final.Key}
	var previous []byte
	for pass, want := range []int{24, 48, 72, 96, 120, 144, 168, 172} {
		if pass == 4 {
			path := filepath.Join(q.dir, gcTxName(sha))
			prior, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			if len(store.deletes) != 96 {
				t.Fatal("preflight baseline not 96")
			}
			proof.unavailable.Store(true)
			e = executeCompletionGCBounded(ctx, n, q, plan, sha, "", proof, noGCQuarantine, true, false, limit)
			if !sdk.IsStatus(e, http.StatusBadGateway) || proof.rejected.Load() == 0 {
				t.Fatalf("HTTP 502 preflight accepted or reclassified: %v", e)
			}
			after, e := os.ReadFile(path)
			if e != nil || !bytes.Equal(prior, after) || len(store.deletes) != 96 {
				t.Fatalf("HTTP 502 changed durable 96-ID receipt or replayed DELETE: %v", e)
			}
			if e = q.gcFence(ctx); !errors.Is(e, chunkfs.ErrBusy) {
				t.Fatalf("metadata 502 removed GC fence: %v", e)
			}
			proof.unavailable.Store(false)
		}
		if err = executeCompletionGCBounded(ctx, n, q, plan, sha, "", proof, noGCQuarantine, pass > 0, false, limit); err != nil {
			t.Fatalf("pass %d of eight: %v", pass+1, err)
		}
		tx, e := q.readGCTx(sha)
		if e != nil {
			t.Fatal(e)
		}
		phase := "paused"
		if want == sources {
			phase = "complete"
		}
		if tx.Phase != phase || tx.MaxSourcesPerPass != limit || len(tx.Attempts) != want || len(store.deletes) != want {
			t.Fatalf("pass %d phase=%s attempts=%d sent=%d want=%d", pass+1, tx.Phase, len(tx.Attempts), len(store.deletes), want)
		}
		for _, status := range tx.Attempts {
			if status != "confirmed" {
				t.Fatal("unknown source outcome admitted")
			}
		}
		current, e := os.ReadFile(filepath.Join(q.dir, gcTxName(sha)))
		if e != nil || len(current) == 0 || bytes.Equal(previous, current) {
			t.Fatal("bounded GC failed to advance durable receipt", e)
		}
		previous = current
		if e = q.gcFence(ctx); want < sources && !errors.Is(e, chunkfs.ErrBusy) || want == sources && e != nil {
			t.Fatalf("pass %d fence=%v", pass+1, e)
		}
		if want < sources {
			n.close()
			n, err = openNamespaceForReview(state, offline, blockBytes, 256<<10, 512<<10, 0, true)
			if err != nil {
				t.Fatal("cold owner reopen", err)
			}
			if e = q.prepare(ctx, n, mnt); e != nil {
				t.Fatal("queue reopen", e)
			}
		}
	}
	seen := make(map[string]bool, sources)
	for _, key := range store.deletes {
		if seen[key] {
			t.Fatal("original source DELETE was replayed", key)
		}
		seen[key] = true
	}
	for _, original := range plan.Files[0].Sources {
		exists, e := store.ChunkExists(ctx, original.Key)
		if e != nil || exists || !seen[original.Key] {
			t.Fatal("unreclaimed original", original.Key, e)
		}
	}
	if e := executeCompletionGC(ctx, n, q, plan, sha, "", proof, noGCQuarantine, false, false); e != nil || len(store.deletes) != sources {
		t.Fatal("complete GC replayed DELETE", e)
	}
	n.close()
	n, err = openNamespaceForReview(state, offline, blockBytes, 256<<10, 512<<10, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if e := q.prepare(ctx, n, mnt); e != nil {
		t.Fatal(e)
	}
	review, e := n.volume(item.ID).InspectReferences()
	if e != nil || review.Final == nil || !review.Final.GCDone || len(review.References) != 0 {
		t.Fatal("cold final still references GC sources", e)
	}
	got := make([]byte, len(data))
	read, e := n.volume(item.ID).ReadAt(ctx, got, 0)
	sum := sha256.Sum256(got)
	if e != nil || read != len(data) || !bytes.Equal(got, data) || hex.EncodeToString(sum[:]) != plan.Files[0].Final.SHA256 {
		t.Fatalf("cold final content changed after 172 source deletions: read=%d err=%v", read, e)
	}
	t.Logf("GC_172_SOURCE_8_BOUNDED_PASSES_PASS steps=24,24,24,24,24,24,24,4 metadata_502_no_replay=true sha=%s", hex.EncodeToString(sum[:]))
}
