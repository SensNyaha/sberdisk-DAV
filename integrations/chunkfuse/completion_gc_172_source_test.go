//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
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
	var progress bytes.Buffer
	logger := log.Writer()
	log.SetOutput(&progress)
	defer log.SetOutput(logger)
	fields := fmt.Sprintf(" source_objects=%d source_bytes=%d final_bytes=%d", sources, plan.SourceBytes, plan.FinalBytes)
	actualProgress := func() []string {
		var phases []string
		for _, line := range strings.Split(progress.String(), "\n") {
			if _, message, found := strings.Cut(line, "CHUNKFS_GC_PROGRESS phase="); found {
				phases = append(phases, message)
			}
		}
		return phases
	}
	var previous []byte
	confirmed := 0
	for pass, want := range []int{24, 48, 72, 96, 120, 144, 168, 172} {
		if pass == 6 {
			checkInterruptedGC172BatchReview(t, n, q, plan, sha, store)
		}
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
			progress.Reset()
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
			if phases := actualProgress(); !slices.Equal(phases, []string{"verification" + fields}) {
				t.Fatal("metadata 502 announced execution or confirmation", phases)
			}
			proof.unavailable.Store(false)
		}
		progress.Reset()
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
		var expected []string
		if pass == 0 {
			expected = append(expected, "planning"+fields)
		}
		expected = append(expected, "verification"+fields, "executing"+fields)
		for count := confirmed + 1; count <= want; count++ {
			if count == confirmed+1 || count%32 == 0 || count == sources {
				expected = append(expected, fmt.Sprintf("confirmed confirmed_objects=%d source_objects=%d", count, sources))
			}
		}
		confirmed = want
		if phases := actualProgress(); !slices.Equal(phases, expected) {
			t.Fatalf("pass %d progress %v, want %v", pass+1, phases, expected)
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
	progress.Reset()
	if e := executeCompletionGC(ctx, n, q, plan, sha, "", proof, noGCQuarantine, false, false); e != nil || len(store.deletes) != sources || len(actualProgress()) != 0 {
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

type gc172BatchProof struct {
	*gcExecutionStore
	sizes           []int
	targets         []chunkfs.GCRemovalTarget
	singles, failAt int
}

func (s *gc172BatchProof) SupportsGCRemovalBatch() bool { return true }

func (s *gc172BatchProof) InspectChunkRemoval(ctx context.Context, key string, identity chunkfs.ObjectIdentity, journal string) (bool, error) {
	s.singles++
	return s.gcExecutionStore.InspectChunkRemoval(ctx, key, identity, journal)
}

func (s *gc172BatchProof) InspectChunkRemovalBatch(ctx context.Context, targets []chunkfs.GCRemovalTarget, journal string) ([]bool, error) {
	s.sizes = append(s.sizes, len(targets))
	s.targets = append(s.targets, targets...)
	if len(targets) == 0 || len(targets) > 64 {
		return nil, chunkfs.ErrInvalid
	}
	if len(s.sizes) == s.failAt {
		return nil, &sdk.APIError{Operation: "batch-trash-list", StatusCode: http.StatusBadGateway}
	}
	results := make([]bool, len(targets))
	for i, target := range targets {
		ok, err := s.gcExecutionStore.InspectChunkRemoval(ctx, target.Key, target.Identity, journal)
		if err != nil {
			return nil, err
		}
		results[i] = ok
	}
	return results, nil
}

// A 144-confirmed / 28-active checkpoint crosses two batch boundaries.
// A failure in batch two must invalidate the entire read-only observation,
// not silently retry individual IDs or persist a partial review.
func checkInterruptedGC172BatchReview(t *testing.T, n *namespace, q *completionQueue, plan completionGCPlan, sha string, store *gcExecutionStore) {
	t.Helper()
	ctx := t.Context()
	tx, err := q.readGCTx(sha)
	if err != nil || len(tx.Attempts) != 144 || tx.Phase != "paused" {
		t.Fatalf("expected 144 confirmed sources: %v", err)
	}
	paths := []string{
		filepath.Join(q.dir, gcTxName(sha)),
		filepath.Join(q.dir, "gc-active.json"),
		filepath.Join(n.dir, "volumes", plan.Files[0].ID, "manifest.json"),
	}
	before := make([][]byte, len(paths))
	for i, path := range paths {
		before[i], err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	var expected []chunkfs.GCRemovalTarget
	for _, f := range plan.Files {
		for _, source := range f.Sources {
			if tx.Attempts[source.Key] == "confirmed" {
				expected = append(expected, chunkfs.GCRemovalTarget{Key: source.Key, Identity: source.Identity})
			}
		}
	}
	for _, failAt := range []int{2, 0} {
		proof := &gc172BatchProof{gcExecutionStore: store, failAt: failAt}
		got, err := reviewInterruptedCompletionGC(ctx, n, q, sha, "", proof, noGCQuarantine)
		if failAt != 0 {
			if !sdk.IsStatus(err, http.StatusBadGateway) || got != (interruptedGCReview{}) ||
				len(proof.sizes) != 2 || len(proof.targets) != 128 {
				t.Fatalf("failed second batch returned partial proof: %+v %v batches=%v", got, err, proof.sizes)
			}
		} else if err != nil || got.Phase != "paused" || got.Finals != 1 ||
			got.TrashedSources != 144 || got.ActiveSources != 28 ||
			got.TrashedSourceBytes != 144*4096 || got.ActiveSourceBytes != 28*4096 ||
			len(proof.sizes) != 3 || len(proof.targets) != 144 || proof.sizes[2] != 16 {
			t.Fatalf("incorrect 144-source proof: %+v %v batches=%v", got, err, proof.sizes)
		}
		if proof.sizes[0] != 64 || proof.sizes[1] != 64 || proof.singles != 0 || len(store.deletes) != 144 {
			t.Fatalf("batch boundary/fallback/delete mismatch: %v singles=%d deletes=%d", proof.sizes, proof.singles, len(store.deletes))
		}
		for i, target := range proof.targets {
			if target != expected[i] {
				t.Fatalf("changed original identity at batch position %d", i)
			}
		}
		for i, path := range paths {
			after, e := os.ReadFile(path)
			if e != nil || !bytes.Equal(before[i], after) {
				t.Fatalf("GET-only review changed %s: %v", filepath.Base(path), e)
			}
		}
		if e := q.gcFence(ctx); !errors.Is(e, chunkfs.ErrBusy) {
			t.Fatalf("GET-only review cleared fence: %v", e)
		}
	}
	t.Log("GC_172_INTERRUPTED_BATCH_REVIEW_PASS confirmed=144 active=28 batches=64,64,16 second_batch_502_no_fallback=true receipts_unchanged=true")
}
