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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestLargeOwnedCleanupRequiresExplicitFormat(t *testing.T) {
	o := completionCleanupOwnedPolicy{State: "/state", Queue: "/queue", Scope: "/_go_sberdisk_rwtest_large_policy", QueueID: "0123456789abcdef0123456789abcdef", MaxJobs: 1, MaxSourceObjects: 507, MaxSourceBytes: 507 * (2 << 20)}
	for _, tc := range []struct {
		name    string
		version int
		mode    string
		limit   int64
		objects int
		valid   bool
	}{
		{"legacy-cap", 3, "owned-soft-delete-scoped", legacyOwnedCleanupSourceBytes, 507, true},
		{"legacy-large-refused", 3, "owned-soft-delete-scoped", o.MaxSourceBytes, 507, false},
		{"explicit-real-512-sources", 4, "owned-soft-delete-scoped-large", o.MaxSourceBytes, 507, true},
		{"technical-ceiling", 4, "owned-soft-delete-scoped-large", largeOwnedCleanupSourceBytes, chunkfs.MaxCleanupReviewReferences, true},
		{"bytes-over-ceiling", 4, "owned-soft-delete-scoped-large", largeOwnedCleanupSourceBytes + 1, 507, false},
		{"objects-over-ceiling", 4, "owned-soft-delete-scoped-large", o.MaxSourceBytes, chunkfs.MaxCleanupReviewReferences + 1, false},
		{"old-version-new-mode", 3, "owned-soft-delete-scoped-large", o.MaxSourceBytes, 507, false},
		{"new-version-old-mode", 4, "owned-soft-delete-scoped", 4096, 1, false},
		{"zero", 4, "owned-soft-delete-scoped-large", 0, 507, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := o
			copy.MaxSourceBytes, copy.MaxSourceObjects = tc.limit, tc.objects
			p := completionCleanupPolicy{Version: tc.version, Mode: tc.mode, Owned: &copy}
			if p.valid() != tc.valid {
				t.Fatalf("valid=%v, want %v", p.valid(), tc.valid)
			}
		})
	}
	if o.valid() {
		t.Fatal("legacy owned validation expanded")
	}
	if (completionCleanupPolicy{Version: 4, Mode: "owned-soft-delete-scoped-large"}).valid() {
		t.Fatal("nil authority accepted")
	}
	for _, tc := range []struct {
		version int
		mode    string
		valid   bool
	}{
		{1, "owned-scoped-purge", false}, {2, "owned-scoped-purge-large", true},
		{1, "owned-scoped-purge-large", false}, {2, "owned-scoped-purge", false},
	} {
		p := completionOwnerPurgePolicy{Version: tc.version, Mode: tc.mode, GCPolicySHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Owned: o}
		if p.valid() != tc.valid {
			t.Fatalf("purge version %d mode %s accepted incorrectly", tc.version, tc.mode)
		}
		p.GCPolicySHA256 = ""
		if p.valid() {
			t.Fatal("purge accepted without GC binding")
		}
	}
}

func TestLargeOwnedCleanupPassRemainsBounded(t *testing.T) {
	for _, tc := range []struct {
		name     string
		duration time.Duration
		want     time.Duration
	}{
		{"legacy-gc", (completionCleanupPolicy{}).attemptTimeout(), 10 * time.Minute},
		{"legacy-purge", (completionOwnerPurgePolicy{}).attemptTimeout(), 10 * time.Minute},
		{"large-gc", (completionCleanupPolicy{Version: 4, Mode: "owned-soft-delete-scoped-large", Owned: &completionCleanupOwnedPolicy{}}).attemptTimeout(), 12 * time.Hour},
		{"large-purge", (completionOwnerPurgePolicy{Version: 2, Mode: "owned-scoped-purge-large"}).attemptTimeout(), 12 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.duration != tc.want {
				t.Fatalf("timeout %v, want %v", tc.duration, tc.want)
			}
			parent, cancelParent := context.WithCancel(context.Background())
			child, cancelChild := context.WithTimeout(parent, tc.duration)
			defer cancelChild()
			cancelParent()
			if child.Err() != context.Canceled {
				t.Fatal("parent cancellation lost")
			}
		})
	}
}

type heldLargeSourceInspection struct {
	*chunkfs.TransferBudget
	entered chan string
	fail    chan struct{}
	first   atomic.Bool
}

func (s *heldLargeSourceInspection) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	if !strings.HasPrefix(key, "chunkfs/") {
		return s.TransferBudget.InspectObject(ctx, key)
	}
	fails := s.first.CompareAndSwap(false, true)
	select {
	case s.entered <- key:
	case <-ctx.Done():
		return chunkfs.ObjectIdentity{}, ctx.Err()
	}
	if fails {
		select {
		case <-s.fail:
			return chunkfs.ObjectIdentity{}, chunkfs.ErrCorrupt
		case <-ctx.Done():
		}
	} else {
		<-ctx.Done()
	}
	return chunkfs.ObjectIdentity{}, ctx.Err()
}

func TestLargeOwnedCleanupPreflightLeavesNetworkSlotAndJoinsFailedChecks(t *testing.T) {
	const limit = 5_000_000
	f := newEmptyPurgeFixture(t, purgeFixtureOptions{}, limit)
	f.reopenLimit(t, true, false, limit, networkPolicy{MaxRequests: 3, BytesPerSecond: chunkfs.DefaultNetworkBytesPerSecond})
	f.addJobWithGC(t, "large.bin", bytes.Repeat([]byte{23}, 9001), false)
	v, _, err := f.n.completionVolume("large.bin")
	if err != nil {
		t.Fatal(err)
	}
	final, ok := v.FinalState()
	if !ok || !final.Verified {
		t.Fatal("fixture final not verified")
	}
	cfg := ownedConsumerConfig(t, f)
	cfg.Policy.Version, cfg.Policy.Mode = 4, "owned-soft-delete-scoped-large"
	cfg = rehashOwnedConfig(t, cfg)
	held := &heldLargeSourceInspection{TransferBudget: f.budget, entered: make(chan string, 3), fail: make(chan struct{})}
	proof, err := chunkfs.NewNetworkStore(held, f.n.networkBudget, 4096)
	if err != nil {
		t.Fatal(err)
	}
	w := &completionCleanupWorker{cfg: cfg, proof: proof, done: map[string]bool{}}
	before := f.budget.Stats().ReservedBytes
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan error, 1)
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		done <- w.ready(ctx, f.n, f.q)
	}()
	defer func() { cancel(); <-exited }()
	keys := make(map[string]bool)
	for range 2 {
		select {
		case key := <-held.entered:
			keys[key] = true
		case <-ctx.Done():
			t.Fatal("two source metadata reads did not overlap")
		}
	}
	if len(keys) != 2 || f.n.networkBudget.Stats().Active != 2 || !f.n.ioMu.TryLock() {
		t.Fatal("preflight did not hold exactly two permits outside namespace admission")
	}
	f.n.ioMu.Unlock()
	foreground, stop := context.WithTimeout(ctx, 2*time.Second)
	identity, err := proof.InspectObject(foreground, final.Key)
	stop()
	if err != nil || identity.ID <= 0 || identity.Size != final.Size {
		t.Fatal("foreground metadata request was blocked or changed", err)
	}
	close(held.fail)
	select {
	case err = <-done:
		if !errors.Is(err, chunkfs.ErrCorrupt) || f.n.networkBudget.Stats().Active != 0 {
			t.Fatal("failed preflight did not join its workers", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failed metadata proof did not cancel the other check")
	}
	if f.budget.Stats().ReservedBytes != before || len(ownedLedger(t, f.q).Admissions) != 0 ||
		f.cloud.deletes != 0 || f.posts.Load() != 0 || f.q.gcFence(t.Context()) != nil {
		t.Fatal("failed metadata proof admitted cleanup or spent payload")
	}
}

func TestLargeOwnedCleanupBatchesOneParentAndRequiresEveryReceipt(t *testing.T) {
	const block, sourceCount = 4096, 101
	f := newEmptyPurgeFixture(t, purgeFixtureOptions{}, 5_000_000)
	name := "large.bin"
	data := bytes.Repeat([]byte{31}, sourceCount*block-37)
	f.addJobWithGC(t, name, data, false)
	meta, err := parseCompletionTorrent(completionMetainfo([]string{name}, [][]byte{data}, false))
	if err != nil {
		t.Fatal(err)
	}
	cfg := ownedConsumerConfig(t, f)
	cfg.Policy.Version, cfg.Policy.Mode = 4, "owned-soft-delete-scoped-large"
	cfg.Policy.Owned.MaxSourceObjects, cfg.Policy.Owned.MaxSourceBytes = sourceCount, sourceCount*block
	cfg = rehashOwnedConfig(t, cfg)
	w := &completionCleanupWorker{cfg: cfg, proof: f.proof}
	ctx := t.Context()
	if err = w.prepareOwned(ctx, f.n, f.q); err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
	f.n.ioMu.Lock()
	plan, err := captureCompletionGCAdmitted(ctx, f.n, f.q, meta.InfoHash, check, f.q.gcFence, false)
	f.n.ioMu.Unlock()
	if err != nil || plan.SourceObjects != sourceCount {
		t.Fatal("fixture did not retain exactly 101 sources", plan.SourceObjects, err)
	}
	before := f.budget.Stats()
	if err = w.ownedSources(ctx, &plan, true, 2); err != nil {
		t.Fatal(err)
	}
	if after := f.budget.Stats(); after.AttemptedOps-before.AttemptedOps != 1 || after.ReservedBytes != before.ReservedBytes {
		t.Fatal("metadata check did not use exactly one accounted batch", after, before)
	}
	receipts, err := filepath.Glob(filepath.Join(f.journal, "*.upload-owned"))
	if err != nil || len(receipts) != sourceCount {
		t.Fatal("fixture source receipts differ", len(receipts), err)
	}
	if err = os.Rename(receipts[0], receipts[0]+".retained"); err != nil {
		t.Fatal(err)
	}
	if err = w.ownedSources(ctx, &plan, true, 2); !errors.Is(err, errCleanupNotOwned) {
		t.Fatal("missing receipt accepted during batch", err)
	}
	if after := f.budget.Stats(); after.AttemptedOps-before.AttemptedOps != 2 || after.ReservedBytes != before.ReservedBytes ||
		len(ownedLedger(t, f.q).Admissions) != 0 || f.cloud.deletes != 0 || f.posts.Load() != 0 || f.q.gcFence(ctx) != nil {
		t.Fatal("missing receipt consumed payload proof or admitted cleanup", after)
	}
	if err = os.Rename(receipts[0]+".retained", receipts[0]); err != nil {
		t.Fatal(err)
	}
	sources := plan.Files[0].Sources
	before = f.budget.Stats()
	if err = proveCompletionGCSources(ctx, plan, sources, f.proof, f.proof, 2, false); err != nil {
		t.Fatal(err)
	}
	if after := f.budget.Stats(); after.AttemptedOps-before.AttemptedOps != sourceCount+2 ||
		after.ReservedBytes-before.ReservedBytes != sourceCount*block || sources[0].Identity.ID <= 0 || sources[0].PathDigest == "" {
		t.Fatal("content proof did not use two batch observations around metered reads", after, before)
	}
	for _, tc := range []struct {
		phase      int
		wantOps    uint64
		wantBlocks int64
	}{
		{1, 2, 1},                         // changed between the initial batch and first payload lookup
		{2, sourceCount + 2, sourceCount}, // changed after all bytes were verified
	} {
		changed := &changedChunkBatchIdentity{NetworkStore: f.proof, phase: tc.phase}
		withoutProof := slices.Clone(sources)
		for i := range withoutProof {
			withoutProof[i].Identity.ID = 0
			withoutProof[i].PathDigest = ""
		}
		original := slices.Clone(withoutProof)
		before = f.budget.Stats()
		err = proveCompletionGCSources(ctx, plan, withoutProof, changed, changed, 1, false)
		after := f.budget.Stats()
		if !errors.Is(err, chunkfs.ErrBusy) || !slices.Equal(withoutProof, original) ||
			after.AttemptedOps-before.AttemptedOps != tc.wantOps || after.ReservedBytes-before.ReservedBytes != tc.wantBlocks*block {
			t.Fatal("changed identity yielded a partial content proof", tc.phase, err, after, before)
		}
	}
}

type changedChunkBatchIdentity struct {
	*chunkfs.NetworkStore
	phase, batches int
}

func (s *changedChunkBatchIdentity) InspectChunkMetadataBatch(ctx context.Context, keys []string) ([]chunkfs.ObjectIdentity, error) {
	ids, err := s.NetworkStore.InspectChunkMetadataBatch(ctx, keys)
	s.batches++
	if err == nil && s.batches == s.phase {
		ids[0].ID++
	}
	return ids, err
}

func TestLargeGCReviewAdmitsExactBatchedOperationBudget(t *testing.T) {
	const block, sourceCount = 4096, 101
	const proofOps = sourceCount + 2 + 3 // source reads, two listings, full final proof
	name := "large.bin"
	data := bytes.Repeat([]byte{31}, sourceCount*block-37)
	for _, tc := range []struct {
		name      string
		remaining uint64
	}{
		{"one_short", proofOps - 1},
		{"exact", proofOps},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newEmptyPurgeFixture(t, purgeFixtureOptions{publication: true}, 5_000_000)
			f.addJobWithGC(t, name, data, false)
			meta, err := parseCompletionTorrent(completionMetainfo([]string{name}, [][]byte{data}, false))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(f.state, "transfer-budget.json"))
			if err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			if err := f.budget.CarryForwardSpend(ctx, fmt.Sprintf("%x", sha256.Sum256(raw)),
				f.budget.Stats().ReservedBytes, chunkfs.MaxLiveTransferOps-tc.remaining); err != nil {
				t.Fatal(err)
			}
			before := f.budget.Stats()
			check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
			plan, err := planCompletionGCReview(ctx, f.n, f.q, meta.InfoHash, f.proof, check, f.q.gcFence, 2, false, f.budget)
			after := f.budget.Stats()
			if f.cloud.deletes != 0 || f.posts.Load() != 0 {
				t.Fatal("read-only review attempted mutation")
			}
			if tc.remaining < proofOps {
				if !errors.Is(err, chunkfs.ErrBudget) || before != after || plan.Version != 0 {
					t.Fatal("infeasible proof used credit or returned a plan", err, before, after)
				}
				return
			}
			if err != nil || plan.SourceObjects != sourceCount || plan.MutationAuthorized ||
				after.AttemptedOps != chunkfs.MaxLiveTransferOps ||
				after.ReservedBytes-before.ReservedBytes != int64(sourceCount*block+len(data)) {
				t.Fatal("exact batched operation budget must admit proof", err, before, after)
			}
		})
	}
}

func TestLargeGCReviewCountsFinalRanges(t *testing.T) {
	const size, block, sources = (1 << 30) - 37, 4 << 20, 937
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	const scope = "/_go_sberdisk_rwtest_gc_budget"
	journal := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, scope, journal, block, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := chunkfs.NewTransferBudget(adapter, t.TempDir(), scope, 64_000_000_000, block, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ledger.Close() })
	plan := completionGCPlan{Backend: "sberdisk", PublicationProtocol: 1, FinalBytes: size, SourceObjects: sources,
		Files: []completionGCFile{{Final: completionGCObject{Identity: chunkfs.ObjectIdentity{Size: size}},
			Sources: make([]completionGCObject, sources)}}}
	want := uint64(sources + 2 + 128 + 2 + 2) // source proofs, 128 ranges and four final identity operations
	if got := minimumGCProofOps(plan, ledger, ledger); got != want || ledger.Stats().AttemptedOps != 0 {
		t.Fatalf("large final review operation floor = %d, want %d and no spent operations", got, want)
	}
}

func TestMountedOwnedCleanupChecksCombinedTransferBudget(t *testing.T) {
	const file = "owned.bin"
	const block = 4096
	const sources = 3
	data := bytes.Repeat([]byte{42}, sources*block-37)
	minimumBytes := int64(3*len(data) + 2*sources*block)
	minimumProofOps := uint64(7 + 8*sources)
	minimumOwnerOps := minimumProofOps + sources
	for _, tc := range []struct {
		name         string
		bytes        int64
		ops, wantOps uint64
		complete     bool
	}{
		{"one_byte_short", minimumBytes - 1, minimumOwnerOps, 0, false},
		{"one_proof_operation_short", minimumBytes, minimumProofOps - 1, 0, false},
		{"one_owner_operation_short", minimumBytes, minimumOwnerOps - 1, sources, false},
		{"exact", minimumBytes, minimumOwnerOps, minimumOwnerOps, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			f := newEmptyPurgeFixture(t, purgeFixtureOptions{publication: true}, 5_000_000)
			f.addJobWithGC(t, file, data, false)
			cfg := ownedConsumerConfig(t, f)
			cfg.Policy.Version, cfg.Policy.Mode = 4, "owned-soft-delete-scoped-large"
			cfg = rehashOwnedConfig(t, cfg)
			w := &completionCleanupWorker{cfg: cfg, proof: f.proof, ledger: f.budget, done: map[string]bool{}}
			v, _, err := f.n.completionVolume(file)
			if err != nil {
				t.Fatal(err)
			}
			original, err := v.InspectReferences()
			if err != nil || len(original.References) != sources || original.Final == nil || !original.Final.Verified {
				t.Fatal("expected exact original sources and a verified final", err)
			}
			raw, err := os.ReadFile(filepath.Join(f.state, "transfer-budget.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = f.budget.CarryForwardSpend(ctx, fmt.Sprintf("%x", sha256.Sum256(raw)),
				f.budget.Stats().MaximumBytes-tc.bytes, chunkfs.MaxLiveTransferOps-tc.ops); err != nil {
				t.Fatal(err)
			}
			before := f.budget.Stats()
			var progress bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&progress)
			defer log.SetOutput(previous)
			if err = w.ready(ctx, f.n, f.q); err != nil || w.stopped.Load() {
				t.Fatal("preflight should release the owner to other candidates", err)
			}
			after := f.budget.Stats()
			if after.AttemptedOps-before.AttemptedOps != tc.wantOps {
				t.Fatal("unexpected metered operations", before, after)
			}
			view, err := v.InspectReferences()
			if err != nil || view.Final == nil || view.Final.Key != original.Final.Key || view.Final.SHA256 != original.Final.SHA256 {
				t.Fatal("verified final changed", err)
			}
			if tc.complete {
				if len(view.References) != 0 || !view.Final.GCDone || f.cloud.deletes != sources ||
					w.completed.Load() != 1 || after.RemainingBytes != 0 || after.AttemptedOps != chunkfs.MaxLiveTransferOps {
					t.Fatal("exact budget must complete mounted cleanup", after)
				}
				fields := fmt.Sprintf(" source_objects=%d source_bytes=%d final_bytes=%d", sources, sources*block, len(data))
				var phases []string
				for _, line := range strings.Split(progress.String(), "\n") {
					if _, message, found := strings.Cut(line, "CHUNKFS_GC_PROGRESS phase="); found {
						phases = append(phases, message)
					}
				}
				if !slices.Equal(phases, []string{"verification" + fields, "executing" + fields}) {
					t.Fatal("expected only the ordered aggregate verification and execution events", phases)
				}
				return
			}
			if strings.Contains(progress.String(), "CHUNKFS_GC_PROGRESS") {
				t.Fatal("refused cleanup emitted execution progress")
			}
			txs, err := filepath.Glob(filepath.Join(f.q.dir, "gc-tx-*.json"))
			if err != nil || len(txs) != 0 || len(ownedLedger(t, f.q).Admissions) != 0 ||
				after.ReservedBytes != before.ReservedBytes || f.cloud.deletes != 0 || len(w.done) != 1 ||
				view.ManifestSHA256 != original.ManifestSHA256 {
				t.Fatal("infeasible mounted cleanup consumed payload, changed sources or created an intent", err, before, after)
			}
		})
	}
}

func TestLargeOwnedCleanupAutomaticLifecycleAndRestart(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	gc := ownedConsumerConfig(t, f)
	gc.Policy.Version, gc.Policy.Mode = 4, "owned-soft-delete-scoped-large"
	gc.Policy.Owned.MaxSourceBytes = 507 * (2 << 20)
	gc = rehashOwnedConfig(t, gc)
	wgc := &completionCleanupWorker{cfg: gc, proof: f.proof, done: map[string]bool{}}
	if e := wgc.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	if f.cloud.deletes != 5 || wgc.completed.Load() != 2 {
		t.Fatal("large policy did not clean exact owned sources")
	}
	p := completionOwnerPurgePolicy{Version: 2, Mode: "owned-scoped-purge-large", GCPolicySHA256: gc.SHA256, Owned: *gc.Policy.Owned}
	b, e := ownerPurgePolicyBytes(p)
	if e != nil || !p.valid() {
		t.Fatal("invalid large purge policy", e)
	}
	h := sha256.Sum256(b)
	cfg := completionOwnerPurgeConfig{Policy: p, SHA256: hex.EncodeToString(h[:]), Journal: f.journal}
	w := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e = w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	if f.posts.Load() != 5 || f.cloud.purges != 5 || w.completed.Load() != 2 || f.q.gcFence(context.Background()) != nil {
		t.Fatal("large policy escaped owned admission")
	}
	gcPath, purgePath := filepath.Join(f.q.dir, ownedCleanupLedgerName), filepath.Join(f.q.dir, ownerPurgeLedgerName)
	gcBefore, _ := os.ReadFile(gcPath)
	purgeBefore, _ := os.ReadFile(purgePath)
	f.reopen(t, false, true)
	wgc = &completionCleanupWorker{cfg: gc, proof: f.proof, done: map[string]bool{}}
	if e = wgc.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	w = &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e = w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	gcAfter, _ := os.ReadFile(gcPath)
	purgeAfter, _ := os.ReadFile(purgePath)
	if !bytes.Equal(gcBefore, gcAfter) || !bytes.Equal(purgeBefore, purgeAfter) || f.posts.Load() != 5 || f.cloud.deletes != 5 {
		t.Fatal("nil-writer restart replayed or reset authority")
	}
	f.verifyFinals(t)
	if _, ok := f.cloud.trash[900001]; !ok {
		t.Fatal("foreign trash removed")
	}
}

func TestLargeOwnedCleanupCannotAdoptLegacyLedger(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := ownedConsumerConfig(t, f)
	w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.prepareOwned(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(f.q.dir, ownedCleanupLedgerName)
	before, _ := os.ReadFile(p)
	cfg.Policy.Version, cfg.Policy.Mode = 4, "owned-soft-delete-scoped-large"
	cfg.Policy.Owned.MaxSourceBytes = 507 * (2 << 20)
	cfg = rehashOwnedConfig(t, cfg)
	w = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.prepareOwned(context.Background(), f.n, f.q); e == nil {
		t.Fatal("legacy ledger silently adopted")
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) || f.cloud.deletes != 0 || f.posts.Load() != 0 {
		t.Fatal("legacy authority changed")
	}
}
