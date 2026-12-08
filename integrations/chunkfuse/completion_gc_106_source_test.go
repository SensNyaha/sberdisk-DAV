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

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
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

// Mirror the two independent final files and 34/72 source-object distribution
// of the accepted 384 MiB provider inventory. This test is offline: it does
// not assert that remote source IDs are currently safe to delete.
func TestGCExecution106SourcesTwoFinalsFiveBoundedOfflinePasses(t *testing.T) {
	const blockBytes = 4096
	const passSize = 24
	ctx := t.Context()
	base := t.TempDir()
	state := filepath.Join(base, "state")
	offline := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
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
	parent, err := n.create(nsRoot, "Release", "dir")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"alpha.bin", "beta.bin"}
	sourceCounts := []int{34, 72}
	data := make([][]byte, 2)
	ids := make([]string, 2)
	for file := range names {
		item, err := n.create(parent.ID, names[file], "file")
		if err != nil {
			t.Fatal(err)
		}
		ids[file] = item.ID
		payload := make([]byte, sourceCounts[file]*blockBytes-17-file*19)
		for i := range payload {
			payload[i] = byte((i/47+file*97+i%239)%251 + 1)
		}
		data[file] = payload
		for b := 0; b < sourceCounts[file]; b++ {
			begin := b * blockBytes
			end := min(begin+blockBytes, len(payload))
			if _, err := n.WriteAt(ctx, item.ID, payload[begin:end], int64(begin)); err != nil {
				t.Fatalf("source file=%d block=%d: %v", file, b, err)
			}
		}
	}
	raw := completionMetainfo(names, data, true)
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
	if err := q.process(ctx, n, meta.InfoHash); err != nil {
		t.Fatal(err)
	}
	store := &gcExecutionStore{OfflineStore: offline}
	plan, err := planCompletionGC(ctx, n, q, meta.InfoHash, store, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if plan.SourceObjects != 106 || plan.SourceBytes != 106*blockBytes || len(plan.Files) != 2 {
		t.Fatalf("unexpected two-final GC plan: objects=%d bytes=%d files=%d",
			plan.SourceObjects, plan.SourceBytes, len(plan.Files))
	}
	gotCounts := make(map[int]bool)
	finalSHA := make(map[string]bool, 2)
	for _, file := range plan.Files {
		gotCounts[len(file.Sources)] = true
		if file.Final.Key == "" || finalSHA[file.Final.SHA256] {
			t.Fatal("duplicate or missing protected final")
		}
		finalSHA[file.Final.SHA256] = true
	}
	if !gotCounts[34] || !gotCounts[72] || len(finalSHA) != 2 {
		t.Fatalf("source distribution differs from real two-file inventory: %v", gotCounts)
	}
	sha, err := gcPlanSHA(plan)
	if err != nil {
		t.Fatal(err)
	}
	for step, want := range []int{24, 48, 72, 96, 106} {
		if err := executeCompletionGCBounded(ctx, n, q, plan, sha, "", store, noGCQuarantine, step > 0, false, passSize); err != nil {
			t.Fatalf("two-final pass %d: %v", step+1, err)
		}
		tx, err := q.readGCTx(sha)
		if err != nil {
			t.Fatal(err)
		}
		phase := "paused"
		if want == 106 {
			phase = "complete"
		}
		if tx.Phase != phase || tx.MaxSourcesPerPass != passSize || len(tx.Attempts) != want || len(store.deletes) != want {
			t.Fatalf("two-final pass=%d phase=%s attempts=%d deletes=%d", step+1, tx.Phase, len(tx.Attempts), len(store.deletes))
		}
		if err := q.gcFence(ctx); want < 106 && !errors.Is(err, chunkfs.ErrBusy) || want == 106 && err != nil {
			t.Fatalf("GC fence at pass %d: %v", step+1, err)
		}
		// A bounded pass may not damage either protected ordinary final.
		for file := range ids {
			received := make([]byte, len(data[file]))
			count, err := n.volume(ids[file]).ReadAt(ctx, received, 0)
			if err != nil || count != len(received) || !bytes.Equal(received, data[file]) {
				t.Fatalf("final changed during pass=%d file=%d read=%d err=%v", step+1, file, count, err)
			}
		}
		if want < 106 {
			n.close()
			n, err = openNamespaceForReview(state, offline, blockBytes, 256<<10, 512<<10, 0, true)
			if err != nil {
				t.Fatal(err)
			}
			if err := q.prepare(ctx, n, mnt); err != nil {
				t.Fatal(err)
			}
		}
	}
	seen := make(map[string]bool, 106)
	for _, key := range store.deletes {
		if seen[key] {
			t.Fatal("duplicate deletion dispatch", key)
		}
		seen[key] = true
	}
	for _, file := range plan.Files {
		for _, src := range file.Sources {
			exists, err := store.ChunkExists(ctx, src.Key)
			if err != nil || exists || !seen[src.Key] {
				t.Fatalf("unaccounted source %s: exists=%v err=%v", src.Key, exists, err)
			}
		}
	}
	if err := executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, false); err != nil || len(store.deletes) != 106 {
		t.Fatal("completed GC replayed delete", err)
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
	for file := range ids {
		v := n.volume(ids[file])
		refs, err := v.InspectReferences()
		if err != nil || refs.Final == nil || !refs.Final.GCDone || len(refs.References) != 0 {
			t.Fatalf("cold final file %d retained source dependency: %v", file, err)
		}
		received := make([]byte, len(data[file]))
		count, err := v.ReadAt(ctx, received, 0)
		digest := sha256.Sum256(received)
		if err != nil || count != len(received) || !bytes.Equal(received, data[file]) ||
			!finalSHA[hex.EncodeToString(digest[:])] {
			t.Fatalf("cold final %d failed checksum: read=%d err=%v", file, count, err)
		}
	}
	t.Log("GC_106_TWO_FINALS_34_72_5_PASSES_PASS")
}
