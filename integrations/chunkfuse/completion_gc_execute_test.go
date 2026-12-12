//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type gcExecutionStore struct {
	chunkfs.OfflineStore
	deletes         []string
	proofFinalOpens int
	failAt          int
	apply           bool
	removalErr      error
	beforeDelete    func(context.Context)
}

func (s *gcExecutionStore) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	s.proofFinalOpens++
	return s.OfflineStore.OpenFinal(ctx, key)
}

func (s *gcExecutionStore) DeleteChunkExpected(ctx context.Context, key string, identity chunkfs.ObjectIdentity) error {
	s.deletes = append(s.deletes, key)
	if s.beforeDelete != nil {
		s.beforeDelete(ctx)
	}
	if s.failAt == len(s.deletes) {
		if s.apply {
			if err := s.OfflineStore.DeleteChunkExpected(ctx, key, identity); err != nil {
				return err
			}
		}
		return errors.New("lost synthetic delete response")
	}
	return s.OfflineStore.DeleteChunkExpected(ctx, key, identity)
}
func (s *gcExecutionStore) InspectChunkRemoval(ctx context.Context, key string, expected chunkfs.ObjectIdentity, journal string) (bool, error) {
	if s.removalErr != nil {
		return false, s.removalErr
	}
	return s.OfflineStore.InspectChunkRemoval(ctx, key, expected, journal)
}
func makeGCExecutionPlan(t *testing.T, multi bool) (*namespace, *completionQueue, completionGCPlan, string, *gcExecutionStore) {
	t.Helper()
	n, q, m, _ := completedGCFixture(t, multi)
	store := &gcExecutionStore{OfflineStore: chunkfs.OfflineStore{Root: n.scope}}
	p, err := planCompletionGC(context.Background(), n, q, m.InfoHash, store, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	sha, err := gcPlanSHA(p)
	if err != nil {
		t.Fatal(err)
	}
	return n, q, p, sha, store
}
func noGCQuarantine(ctx context.Context) error { return ctx.Err() }

func TestGCExecutionDeleteWindowStartsAfterProof(t *testing.T) {
	for _, timeout := range []time.Duration{2 * time.Hour, cleanupEffectHeadroom} {
		t.Run(timeout.String(), func(t *testing.T) {
			parent := t.Context()
			n, q, plan, sha, store := makeGCExecutionPlan(t, false)
			proof, cancel := context.WithTimeout(parent, time.Minute)
			defer cancel()
			proofDeadline, _ := proof.Deadline()
			store.beforeDelete = func(ctx context.Context) {
				if deadline, ok := ctx.Deadline(); !ok || !deadline.After(proofDeadline) {
					t.Fatal("source delete inherited the proof window")
				}
			}
			err := executeCompletionGCMode(proof, n, q, plan, sha, "", store, noGCQuarantine, false, false,
				func(context.Context) (completionGCPlan, error) { return plan, nil },
				nil, false, nil, 0, &cleanupPhaseWindow{parent: parent, timeout: timeout})
			if timeout > cleanupEffectHeadroom {
				if err != nil || len(store.deletes) != plan.SourceObjects {
					t.Fatal("independent effects window did not finish GC", err, len(store.deletes))
				}
				return
			}
			if !errors.Is(err, errGCDeleteWindow) || len(store.deletes) != 0 {
				t.Fatal("closing window must stop before any source delete", err, store.deletes)
			}
			tx, err := q.readGCTx(sha)
			if err != nil || tx.Phase != "blocked" || len(tx.Attempts) != 0 {
				t.Fatal("closing window left a source intent", err, tx.Phase, tx.Attempts)
			}
			file := plan.Files[0]
			view, err := n.volume(file.ID).InspectReferences()
			if err != nil || view.Final == nil || view.Final.GCKey != "" ||
				view.Final.GCDone || len(view.References) != len(file.Sources) {
				t.Fatal("closing window changed source references", err)
			}
			store.beforeDelete = nil
			if err = executeCompletionGC(parent, n, q, plan, sha, "", store, noGCQuarantine, false, true); err != nil || len(store.deletes) != 0 {
				t.Fatal("GET recovery dispatched a delete", err, store.deletes)
			}
			if err = executeCompletionGC(parent, n, q, plan, sha, "", store, noGCQuarantine, true, false); err != nil || len(store.deletes) != plan.SourceObjects {
				t.Fatal("resume could not clean the untouched sources", err, len(store.deletes))
			}
		})
	}
}

func TestManualGCExecutionPreflightsFirstPassBudget(t *testing.T) {
	for _, tc := range []struct {
		name       string
		shortBytes int64
		shortOps   uint64
		passLimit  int
	}{
		{"one_byte_short", 1, 0, 0},
		{"one_operation_short", 0, 1, 0},
		{"exact", 0, 0, 0},
		{"bounded_exact", 0, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			n, q, plan, planSHA, store := makeGCExecutionPlan(t, false)
			state, scope := n.dir, n.scope
			mount := filepath.Join(filepath.Dir(state), "mnt")
			n.close()
			path := privateGCOutput(t)
			if got, err := writeGCPlan(path, plan); err != nil || got != planSHA {
				t.Fatal("write exact plan", err)
			}
			// Each proof reads the final and all sources. The Volume then
			// reads its final once before the serial deletes and confirmations.
			wantCount, wantPhase := plan.SourceObjects, "complete"
			if tc.passLimit != 0 {
				wantCount, wantPhase = tc.passLimit, "paused"
			}
			minimumBytes := 2*plan.SourceBytes + 3*plan.FinalBytes
			minimumOps := uint64(6*(plan.SourceObjects+1) + 1 + 2*wantCount)
			maximum := minimumBytes - tc.shortBytes
			ledgerDir := t.TempDir()
			initial, err := json.Marshal(map[string]any{"Version": 1, "Scope": scope, "MaximumBytes": maximum,
				"ReservedBytes": 0, "AttemptedOps": chunkfs.MaxLiveTransferOps - minimumOps + tc.shortOps})
			if err != nil || os.WriteFile(filepath.Join(ledgerDir, "transfer-budget.json"), initial, 0600) != nil {
				t.Fatal("create carried ledger", err)
			}
			metered, err := chunkfs.NewTransferBudget(store.OfflineStore, ledgerDir, scope, maximum, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = metered.Close() })
			before := metered.Stats()
			err = runGCExecutionAction(ctx, "execute-completion-gc", state, q.dir, mount, "", path, planSHA,
				metered, 4096, 8192, 16384, 0, defaultNetworkPolicy(), tc.passLimit)
			deleted := 0
			for _, source := range plan.Files[0].Sources {
				exists, checkErr := store.OfflineStore.ChunkExists(ctx, source.Key)
				if checkErr != nil {
					t.Fatal(checkErr)
				}
				if !exists {
					deleted++
				}
			}
			if tc.shortBytes != 0 || tc.shortOps != 0 {
				if !errors.Is(err, chunkfs.ErrBudget) || metered.Stats() != before || deleted != 0 ||
					q.gcFence(ctx) != nil {
					t.Fatal("infeasible first pass used budget, entered the fence or dispatched a delete", err, metered.Stats())
				}
				if _, err = q.readGCTx(planSHA); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("infeasible first pass created a transaction", err)
				}
				return
			}
			tx, readErr := q.readGCTx(planSHA)
			if stats := metered.Stats(); err != nil || readErr != nil || tx.Phase != wantPhase ||
				deleted != wantCount || stats.RemainingBytes != 0 || stats.AttemptedOps != chunkfs.MaxLiveTransferOps {
				t.Fatal("exact first-pass budget did not complete GC", err, readErr, stats)
			}
		})
	}
}

type countedOrdinaryGCStore struct {
	gcExecutionStore
	finalKey            string
	opens, observations int
	driftAfterRead      bool
}

func (s *countedOrdinaryGCStore) OpenPublished(ctx context.Context, p chunkfs.Publication) (io.ReadCloser, error) {
	s.opens++
	return s.OfflineStore.OpenPublished(ctx, p)
}

func (s *countedOrdinaryGCStore) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	id, err := s.OfflineStore.InspectObject(ctx, key)
	if key == s.finalKey {
		s.observations++
		if s.driftAfterRead && s.opens > 0 {
			id.ID++
		}
	}
	return id, err
}

func TestGCExecutionOrdinaryResumeReadsFinalOnceAndPreservesIdentityFence(t *testing.T) {
	ctx := t.Context()
	base := t.TempDir()
	state, queue, mount := filepath.Join(base, "state"), filepath.Join(base, "queue"), filepath.Join(base, "mnt")
	store := &countedOrdinaryGCStore{
		gcExecutionStore: gcExecutionStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}},
		finalKey:         "files/one.bin",
	}
	if err := os.Mkdir(queue, 0700); err != nil {
		t.Fatal(err)
	}
	n, err := openNamespaceWithLayout(state, store.OfflineStore, 4096, 8192, 16384, 0, namespaceMount, queue)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.close)
	n.store, err = chunkfs.NewNetworkStore(store, n.networkBudget, n.blocks)
	if err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.prepare(ctx, n, mount); err != nil {
		t.Fatal(err)
	}
	it, err := n.create(nsRoot, "one.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte{51}, 19003)
	if _, err = n.WriteAt(ctx, it.ID, data, 0); err != nil {
		t.Fatal(err)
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
	plan, err := planCompletionGC(ctx, n, q, meta.InfoHash, store, noGCQuarantine)
	if err != nil || plan.PublicationProtocol != 1 || len(plan.Files) != 1 || plan.SourceObjects < 3 {
		t.Fatalf("ordinary GC fixture: %+v %v", plan, err)
	}
	sha, err := gcPlanSHA(plan)
	if err != nil {
		t.Fatal(err)
	}
	run := func(resume bool) error {
		return executeCompletionGCBounded(ctx, n, q, plan, sha, "", store, noGCQuarantine, resume, false, 1)
	}
	if err = run(false); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(queue, gcTxName(sha))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	volume := n.volume(it.ID)
	mf, err := volume.InspectReferences()
	if err != nil {
		t.Fatal(err)
	}
	store.opens, store.observations, store.driftAfterRead = 0, 0, true
	err = run(true)
	if !errors.Is(err, chunkfs.ErrCorrupt) || store.opens != 1 || store.observations != 2 || len(store.deletes) != 1 {
		t.Fatalf("changed final identity allowed a delete: %v opens=%d observations=%d deletes=%d",
			err, store.opens, store.observations, len(store.deletes))
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed identity check changed the paused transaction", err)
	}
	still, err := volume.InspectReferences()
	if err != nil || still.ManifestSHA256 != mf.ManifestSHA256 {
		t.Fatal("failed identity check changed the manifest", err)
	}
	store.opens, store.observations, store.driftAfterRead = 0, 0, false
	if err = run(true); err != nil || store.opens != 1 || store.observations != 2 || len(store.deletes) != 2 ||
		store.deletes[0] == store.deletes[1] {
		t.Fatalf("resume did not prove the final exactly once before one new delete: %v opens=%d observations=%d deletes=%d",
			err, store.opens, store.observations, len(store.deletes))
	}
}

func TestGCExecutionInitialReviewCancelsConcurrentSourceProofBeforeMutation(t *testing.T) {
	n, q, plan, digest, _ := makeGCExecutionPlan(t, false)
	store := &pairedGCReviewStore{
		OfflineStore: chunkfs.OfflineStore{Root: n.scope},
		ready:        make(chan struct{}),
		corrupt:      true,
	}
	budget, err := chunkfs.NewNetworkBudget(2, chunkfs.DefaultNetworkBytesPerSecond)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := chunkfs.NewNetworkStore(store, budget, n.blocks)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	err = executeCompletionGC(ctx, n, q, plan, digest, "", proof, noGCQuarantine, false, false)
	if !errors.Is(err, chunkfs.ErrCorrupt) || ctx.Err() != nil || store.peak.Load() != 2 || store.active.Load() != 0 {
		t.Fatalf("execution preflight did not cancel and join both source proofs: peak=%d active=%d err=%v", store.peak.Load(), store.active.Load(), err)
	}
	if _, err := q.readGCTx(digest); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed source proof left an execution transaction", err)
	}
	for _, file := range plan.Files {
		review, err := n.volume(file.ID).InspectReferences()
		if err != nil || review.ManifestSHA256 != plan.Manifests[file.ID] {
			t.Fatal("failed source proof changed the source manifest", err)
		}
	}
}

func TestGCExecutionResumeCancelsConcurrentProofWithoutNewDeletes(t *testing.T) {
	n, q, plan, digest, first := makeGCExecutionPlan(t, false)
	if err := executeCompletionGCBounded(t.Context(), n, q, plan, digest, "", first, noGCQuarantine, false, false, 1); err != nil {
		t.Fatal(err)
	}
	tx, err := q.readGCTx(digest)
	if err != nil || tx.Phase != "paused" || len(tx.Attempts) != 1 || len(first.deletes) != 1 {
		t.Fatal("first bounded pass did not confirm exactly one source", err)
	}
	txPath := filepath.Join(q.dir, gcTxName(digest))
	before, err := os.ReadFile(txPath)
	if err != nil {
		t.Fatal(err)
	}
	store := &pairedGCReviewStore{
		OfflineStore: first.OfflineStore,
		ready:        make(chan struct{}),
		corrupt:      true,
	}
	budget, err := chunkfs.NewNetworkBudget(2, chunkfs.DefaultNetworkBytesPerSecond)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := chunkfs.NewNetworkStore(store, budget, n.blocks)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	err = executeCompletionGC(ctx, n, q, plan, digest, "", proof, noGCQuarantine, true, false)
	if !errors.Is(err, chunkfs.ErrCorrupt) || ctx.Err() != nil || store.peak.Load() != 2 || store.active.Load() != 0 {
		t.Fatalf("resume proof did not cancel and join both readers: peak=%d active=%d err=%v", store.peak.Load(), store.active.Load(), err)
	}
	after, err := os.ReadFile(txPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed resume proof changed the paused transaction", err)
	}
	for _, obj := range plan.Files[0].Sources {
		exists, err := first.ChunkExists(t.Context(), obj.Key)
		if err != nil || exists != (tx.Attempts[obj.Key] == "") {
			t.Fatal("failed resume proof changed cloud state", err)
		}
	}
}

type gcExecutionInterruptedReadStore struct {
	*gcExecutionStore
	key         string
	reads       atomic.Int32
	interrupted int32
}

func (s *gcExecutionInterruptedReadStore) Get(ctx context.Context, key string) ([]byte, error) {
	if key == s.key {
		// The first read belongs to the initial plan. Later reads prove the
		// same source again before any delete can be dispatched.
		if read := s.reads.Add(1); read > 1 && read <= 1+s.interrupted {
			return nil, chunkfs.ErrBlockReadInterrupted
		}
	}
	return s.gcExecutionStore.Get(ctx, key)
}

func TestGCExecutionRetriesOneInterruptedSourceProofBeforeDeleting(t *testing.T) {
	for _, tc := range []struct {
		name        string
		interrupted int32
	}{{"single interruption", 1}, {"repeated interruption", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			n, q, plan, sha, source := makeGCExecutionPlan(t, false)
			proof := &gcExecutionInterruptedReadStore{gcExecutionStore: source, key: plan.Files[0].Sources[0].Key, interrupted: tc.interrupted}
			err := executeCompletionGC(t.Context(), n, q, plan, sha, "", proof, noGCQuarantine, false, false)
			tx, txErr := q.readGCTx(sha)
			if proof.reads.Load() != 3 || txErr != nil {
				t.Fatalf("source proof or durable transaction differs: reads=%d transaction=%v execution=%v", proof.reads.Load(), txErr, err)
			}
			if tc.interrupted == 1 {
				if err != nil || tx.Phase != "complete" || len(source.deletes) != plan.SourceObjects {
					t.Fatal("one interrupted source proof stopped cleanup", err)
				}
				return
			}
			if !errors.Is(err, chunkfs.ErrBlockReadInterrupted) || tx.Phase != "prepared" || len(tx.Attempts) != 0 || len(source.deletes) != 0 {
				t.Fatal("repeated read failure reached a source mutation", err)
			}
		})
	}
}

func TestGCExecutionFreshPlanRetiresSourcesAndColdReadsFinals(t *testing.T) {
	n, q, p, sha, store := makeGCExecutionPlan(t, true)
	if err := executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, false, false); err != nil {
		t.Fatal(err)
	}
	if len(store.deletes) != p.SourceObjects {
		t.Fatal("wrong delete count", len(store.deletes))
	}
	tx, err := q.readGCTx(sha)
	if err != nil || tx.Phase != "complete" || len(tx.Attempts) != p.SourceObjects {
		t.Fatal("missing completion receipt", err)
	}
	if err = q.gcFence(context.Background()); err != nil {
		t.Fatal("completed fence retained", err)
	}
	for _, file := range p.Files {
		for _, source := range file.Sources {
			exists, e := store.ChunkExists(context.Background(), source.Key)
			if e != nil || exists {
				t.Fatal("source not retired")
			}
		}
	}
	if err = executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, false, false); err != nil || len(store.deletes) != p.SourceObjects {
		t.Fatal("completed plan replayed deletes", err)
	}
	state, scope := n.dir, n.scope
	n.close()
	n, err = openNamespaceForReview(state, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if err = q.prepare(context.Background(), n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
		t.Fatal(err)
	}
	for _, file := range p.Files {
		v := n.volume(file.ID)
		r, err := v.InspectReferences()
		if err != nil || !r.Final.GCDone || len(r.References) != 0 {
			t.Fatal("cold GC state", err)
		}
		data := make([]byte, file.Final.Identity.Size)
		if len(data) > 0 {
			if _, err = v.ReadAt(context.Background(), data, 0); err != nil {
				t.Fatal("cold final-only read", err)
			}
		}
		h := sha256.Sum256(data)
		if hex.EncodeToString(h[:]) != file.Final.SHA256 {
			t.Fatal("cold final-only SHA differs")
		}
	}
}

func TestGCExecutionLostResponseRecoveryAndResumeNeverReplay(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "applied"}[applied], func(t *testing.T) {
			n, q, p, sha, store := makeGCExecutionPlan(t, false)
			store.failAt = 1
			store.apply = applied
			if err := executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, false, false); !errors.Is(err, chunkfs.ErrPending) {
				t.Fatal("lost response did not retain intent", err)
			}
			if len(store.deletes) != 1 {
				t.Fatal("unexpected attempts")
			}
			if err := q.register(context.Background(), completionMetainfo([]string{"other.bin"}, [][]byte{{1}}, false)); !errors.Is(err, chunkfs.ErrBusy) {
				t.Fatal("producer bypassed fence", err)
			}
			var oldSchema struct {
				Version                           int
				State, Backend, Scope, Mountpoint string
			}
			if completionRead(filepath.Join(q.dir, "binding.json"), &oldSchema) == nil {
				t.Fatal("old strict producer could read cleanup binding")
			}
			state, scope := n.dir, n.scope
			n.close()
			var err error
			n, err = openNamespaceForReview(state, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, true)
			if err != nil {
				t.Fatal(err)
			}
			defer n.close()
			if err = q.prepare(context.Background(), n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
				t.Fatal(err)
			}
			store.proofFinalOpens = 0
			err = executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, false, true)
			if err != nil {
				t.Fatal("wrong GET-only recovery result", err)
			}
			if len(store.deletes) != 1 || store.proofFinalOpens != 0 {
				t.Fatal("recovery replayed a delete or redundantly streamed the final before Volume verification", len(store.deletes), store.proofFinalOpens)
			}
			err = executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, true, false)
			if applied {
				if err != nil || len(store.deletes) != p.SourceObjects {
					t.Fatal("untouched remainder did not resume", err, len(store.deletes))
				}
			} else {
				if err != nil || len(store.deletes) != p.SourceObjects {
					t.Fatal("resume did not clean untouched sources around the retained source", err, len(store.deletes))
				}
				tx, txErr := q.readGCTx(sha)
				view, viewErr := n.volume(p.Files[0].ID).InspectReferences()
				if txErr != nil || tx.Phase != "retained" || tx.Attempts[store.deletes[0]] != "retained" ||
					viewErr != nil || view.Final == nil || view.Final.GCDone || len(view.References) != 1 || view.References[0].Key != store.deletes[0] {
					t.Fatalf("resume did not durably retain exactly the unresolved source: tx=%+v view=%+v txErr=%v viewErr=%v", tx, view, txErr, viewErr)
				}
				if err := q.gcFence(context.Background()); err != nil {
					t.Fatalf("settled retained source still fences unrelated GC: %v", err)
				}
			}
			seen := map[string]bool{}
			for _, key := range store.deletes {
				if seen[key] {
					t.Fatal("same source POST replayed")
				}
				seen[key] = true
			}
		})
	}
}

func TestGCExecutionRetainsKnownPresentUncertainSourceAndContinues(t *testing.T) {
	ctx := t.Context()
	n, q, plan, sha, store := makeGCExecutionPlan(t, false)
	store.failAt, store.apply = 1, false
	if err := executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, false); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("fixture did not retain one uncertain delete", err)
	}
	if len(store.deletes) != 1 {
		t.Fatal("fixture did not send exactly one delete", store.deletes)
	}
	uncertainKey := store.deletes[0]
	crashTx, err := q.readGCTx(sha)
	if err != nil {
		t.Fatal("read blocked transaction before retained-source crash point", err)
	}
	crashStore := &completionGCStore{store: store, q: q, tx: &crashTx}
	stillActive, err := crashStore.ChunkExists(ctx, uncertainKey)
	if err != nil || !stillActive || crashTx.Attempts[uncertainKey] != "retained" {
		t.Fatalf("could not establish durable retained-source crash point: active=%t state=%q err=%v", stillActive, crashTx.Attempts[uncertainKey], err)
	}
	if err := executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, true); err != nil {
		t.Fatal("GET-only recovery could not durably retain the known-present source", err)
	}
	tx, err := q.readGCTx(sha)
	if err != nil || tx.Attempts[uncertainKey] != "retained" || tx.Phase != "partial" {
		t.Fatalf("owner did not persist partial retained disposition: err=%v phase=%s status=%q", err, tx.Phase, tx.Attempts[uncertainKey])
	}
	file := plan.Files[0]
	v := n.volume(file.ID)
	review, err := v.InspectReferences()
	if err != nil || review.Final == nil || review.Final.GCKey != "" || review.Final.GCDone || len(review.References) != len(file.Sources) {
		t.Fatalf("recovery changed source references or final state: err=%v review=%+v", err, review)
	}
	if err = executeCompletionGCBounded(ctx, n, q, plan, sha, "", store, noGCQuarantine, true, false, maxCleanupPassSources); err != nil {
		t.Fatal("resume did not clean untouched sources around the retained source", err)
	}
	if len(store.deletes) != len(file.Sources) || store.deletes[0] != uncertainKey {
		t.Fatalf("resume retried the uncertain delete or missed untouched sources: %d deletes for %d sources", len(store.deletes), len(file.Sources))
	}
	tx, err = q.readGCTx(sha)
	if err != nil || tx.Phase != "retained" || tx.Attempts[uncertainKey] != "retained" {
		t.Fatalf("resume lost retained disposition: err=%v phase=%s status=%q", err, tx.Phase, tx.Attempts[uncertainKey])
	}
	if err = q.gcFence(ctx); err != nil {
		t.Fatal("terminal retained source still fences other cleanup", err)
	}
	review, err = v.InspectReferences()
	if err != nil || review.Final == nil || review.Final.GCKey != "" || review.Final.GCDone || len(review.References) != 1 || review.References[0].Key != uncertainKey {
		t.Fatalf("resume did not preserve exactly the uncertain source: err=%v refs=%+v", err, review.References)
	}
	finalBytes := make([]byte, file.Final.Identity.Size)
	if read, readErr := v.ReadAt(ctx, finalBytes, 0); readErr != nil || read != len(finalBytes) {
		t.Fatalf("read published final during partial cleanup: bytes=%d err=%v", read, readErr)
	}
	finalSHA := sha256.Sum256(finalBytes)
	if hex.EncodeToString(finalSHA[:]) != file.Final.SHA256 {
		t.Fatal("published final SHA changed during partial cleanup")
	}
	retained := tx.sources()[uncertainKey]
	if err = store.OfflineStore.DeleteChunkExpected(ctx, uncertainKey, retained.Identity); err != nil {
		t.Fatal("could not simulate independently completed provider removal", err)
	}
	crashTx, err = q.readGCTx(sha)
	if err != nil {
		t.Fatal("read partial transaction before confirmed-source crash point", err)
	}
	crashStore = &completionGCStore{store: store, q: q, tx: &crashTx}
	stillActive, err = crashStore.ChunkExists(ctx, uncertainKey)
	if err != nil || stillActive || crashTx.Attempts[uncertainKey] != "confirmed" {
		t.Fatalf("could not establish durable confirmed-source crash point: active=%t state=%q err=%v", stillActive, crashTx.Attempts[uncertainKey], err)
	}
	if err = executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, true); err != nil {
		t.Fatal("GET-only recovery did not commit the now-absent retained source", err)
	}
	if len(store.deletes) != len(file.Sources) {
		t.Fatal("GET-only reconciliation repeated a source DELETE", store.deletes)
	}
	tx, err = q.readGCTx(sha)
	if err != nil || tx.Phase != "complete" || tx.Attempts[uncertainKey] != "confirmed" {
		t.Fatalf("final owner receipt is not complete: err=%v phase=%s status=%q", err, tx.Phase, tx.Attempts[uncertainKey])
	}
	review, err = v.InspectReferences()
	if err != nil || review.Final == nil || !review.Final.GCDone || len(review.References) != 0 {
		t.Fatalf("GET-only final reconciliation left local sources: err=%v review=%+v", err, review)
	}
}

func TestGCRecoveryReconcilesConfirmedPendingKeyAlongsideRetainedSource(t *testing.T) {
	ctx := t.Context()
	n, q, plan, sha, store := makeGCExecutionPlan(t, false)
	store.failAt, store.apply = 1, false
	if err := executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, false); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("fixture did not preserve the first uncertain source", err)
	}
	tx, err := q.readGCTx(sha)
	if err != nil {
		t.Fatal("read transaction before retaining the active source", err)
	}
	retainedKey := store.deletes[0]
	gc := &completionGCStore{store: store, q: q, tx: &tx}
	active, err := gc.ChunkExists(ctx, retainedKey)
	if err != nil || !active || tx.Attempts[retainedKey] != "retained" {
		t.Fatalf("could not establish retained source: active=%t state=%q err=%v", active, tx.Attempts[retainedKey], err)
	}
	if err = executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, true); err != nil {
		t.Fatal("GET-only recovery did not clear the known-present source intent", err)
	}
	if err = executeCompletionGCBounded(ctx, n, q, plan, sha, "", store, noGCQuarantine, true, false, 1); err != nil {
		t.Fatal("bounded resume did not confirm a second source", err)
	}
	if len(store.deletes) != 2 {
		t.Fatalf("fixture expected exactly two source DELETEs, got %d", len(store.deletes))
	}
	pendingKey := store.deletes[1]
	tx, err = q.readGCTx(sha)
	if err != nil || tx.Attempts[pendingKey] != "confirmed" || tx.Attempts[retainedKey] != "retained" {
		t.Fatalf("fixture lacks confirmed and retained owner records: err=%v tx=%+v", err, tx)
	}

	// Recreate the durable crash cut after the owner receipt was saved but
	// before Volume.commitDeleted cleared Final.GCKey and retired the ref.
	state, scope := n.dir, n.scope
	volumeID := plan.Files[0].ID
	manifestPath := filepath.Join(state, "volumes", volumeID, "manifest.json")
	n.close()
	var manifest map[string]json.RawMessage
	if raw, readErr := os.ReadFile(manifestPath); readErr != nil || json.Unmarshal(raw, &manifest) != nil {
		t.Fatalf("read crash-cut manifest: %v", readErr)
	}
	var final map[string]json.RawMessage
	if err = json.Unmarshal(manifest["Final"], &final); err != nil {
		t.Fatal("decode crash-cut final", err)
	}
	gcKey, _ := json.Marshal(pendingKey)
	final["GCKey"] = gcKey
	manifest["Final"], err = json.Marshal(final)
	if err != nil {
		t.Fatal("encode crash-cut final", err)
	}
	var retired []json.RawMessage
	if raw := manifest["Retired"]; len(raw) != 0 && string(raw) != "null" {
		if err = json.Unmarshal(raw, &retired); err != nil {
			t.Fatal("decode retired references", err)
		}
	}
	var pendingSource completionGCObject
	for _, source := range plan.Files[0].Sources {
		if source.Key == pendingKey {
			pendingSource = source
			break
		}
	}
	if pendingSource.Key == "" {
		t.Fatal("pending crash-cut source is absent from the reviewed plan")
	}
	ref, err := json.Marshal(struct {
		Key    string
		SHA256 string
	}{pendingSource.Key, pendingSource.SHA256})
	if err != nil {
		t.Fatal("encode pending source reference", err)
	}
	retired = append(retired, ref)
	manifest["Retired"], err = json.Marshal(retired)
	if err != nil {
		t.Fatal("encode retired references", err)
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal("encode crash-cut manifest", err)
	}
	if err = os.WriteFile(manifestPath, append(encoded, '\n'), 0600); err != nil {
		t.Fatal("persist crash-cut manifest", err)
	}
	n, err = openNamespaceForReview(state, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, true)
	if err != nil {
		t.Fatal("reopen crash-cut namespace", err)
	}
	t.Cleanup(n.close)
	if err = q.prepare(ctx, n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
		t.Fatal("prepare crash-cut queue", err)
	}
	if err = executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, true); err != nil {
		t.Fatal("GET-only recovery rejected a confirmed key beside a retained source", err)
	}
	view, err := n.volume(volumeID).InspectReferences()
	tx, txErr := q.readGCTx(sha)
	if err != nil || txErr != nil || tx.Phase != "partial" || tx.Attempts[retainedKey] != "retained" ||
		tx.Attempts[pendingKey] != "confirmed" || view.Final == nil || view.Final.GCKey != "" ||
		view.Final.GCDone || len(view.References) != len(plan.Files[0].Sources)-1 || len(store.deletes) != 2 {
		t.Fatalf("GET-only crash recovery did not reconcile only the confirmed source: view=%+v tx=%+v err=%v/%v deletes=%d",
			view, tx, err, txErr, len(store.deletes))
	}
}

func TestGCExecutionBoundedPassPersistsAcrossReopenAndUnknownRecovery(t *testing.T) {
	ctx := t.Context()
	n, q, p, sha, store := makeGCExecutionPlan(t, true)
	if p.SourceObjects != 12 {
		t.Fatalf("unexpected fixture size: %d", p.SourceObjects)
	}
	if err := executeCompletionGCBounded(ctx, n, q, p, sha, "", store, noGCQuarantine, false, false, 5); err != nil {
		t.Fatal(err)
	}
	check := func(phase string, count int) {
		t.Helper()
		tx, err := q.readGCTx(sha)
		if err != nil || tx.Phase != phase || tx.MaxSourcesPerPass != 5 || len(tx.Attempts) != count || len(store.deletes) != count {
			t.Fatalf("unexpected transaction phase or attempts: phase=%q attempts=%d deletes=%d err=%v", tx.Phase, len(tx.Attempts), len(store.deletes), err)
		}
	}
	check("paused", 5)
	for _, file := range p.Files {
		f, _ := n.volume(file.ID).FinalState()
		if !f.Verified || f.GCKey != "" {
			t.Fatal("paused pass left an unresolved deletion")
		}
	}
	if err := q.gcFence(ctx); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("paused pass released its ownership fence", err)
	}
	state, scope := n.dir, n.scope
	n.close()
	n, err := openNamespaceForReview(state, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if err := q.prepare(ctx, n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
		t.Fatal(err)
	}
	if err := executeCompletionGCBounded(ctx, n, q, p, sha, "", store, noGCQuarantine, true, false, 6); !errors.Is(err, errNSInvalid) {
		t.Fatal("resume enlarged the earlier pass bound", err)
	}
	check("paused", 5)
	store.failAt, store.apply = 7, true
	if err := executeCompletionGC(ctx, n, q, p, sha, "", store, noGCQuarantine, true, false); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("temporary loss of a delete response did not block", err)
	}
	check("blocked", 7)
	if err := executeCompletionGC(ctx, n, q, p, sha, "", store, noGCQuarantine, true, false); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("resume bypassed GET-only reconciliation", err)
	}
	check("blocked", 7)
	if err := executeCompletionGC(ctx, n, q, p, sha, "", store, noGCQuarantine, false, true); err != nil {
		t.Fatal(err)
	}
	check("recovered", 7)
	if err := executeCompletionGC(ctx, n, q, p, sha, "", store, noGCQuarantine, true, false); err != nil {
		t.Fatal(err)
	}
	check("complete", 12)
	seen := make(map[string]bool, len(store.deletes))
	for _, key := range store.deletes {
		if seen[key] {
			t.Fatal("the same source deletion was sent twice")
		}
		seen[key] = true
	}
	if err := q.gcFence(ctx); err != nil {
		t.Fatal("completed final pass retained an active fence", err)
	}
}

func TestGCRecoveryDiagnosticsPreserveSourceReconciliationPhase(t *testing.T) {
	ctx := t.Context()
	n, q, plan, digest, store := makeGCExecutionPlan(t, false)
	store.failAt, store.apply = 1, true
	if err := executeCompletionGC(ctx, n, q, plan, digest, "", store, noGCQuarantine, false, false); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("fixture did not retain an uncertain source deletion", err)
	}
	tx, err := q.readGCTx(digest)
	if err != nil || tx.Phase != "blocked" || len(tx.Attempts) != 1 {
		t.Fatal("fixture did not persist its blocked recovery transaction", err, tx.Phase, len(tx.Attempts))
	}
	store.removalErr = errors.New("synthetic provider transport failure")
	metered, err := chunkfs.NewTransferBudget(store, t.TempDir(), plan.Scope, 1_000_000, 4096, 1<<20)
	if err != nil {
		t.Fatal("create transfer-budget wrapper", err)
	}
	defer metered.Close()
	networkBudget, err := chunkfs.NewNetworkBudget(1, chunkfs.DefaultNetworkBytesPerSecond)
	if err != nil {
		t.Fatal("create network budget", err)
	}
	proof, err := chunkfs.NewNetworkStore(metered, networkBudget, 4096)
	if err != nil {
		t.Fatal("create live-shaped store wrapper chain", err)
	}
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	err = executeCompletionGC(ctx, n, q, plan, digest, "", proof, noGCQuarantine, false, true)
	if err == nil || !strings.Contains(logs.String(), "CHUNKFS_GC_RECOVERY_STEP_FAILURE phase=source_reconcile") {
		t.Fatalf("source reconciliation failure lost its phase: log=%q err=%v", logs.String(), err)
	}
	if strings.Contains(logs.String(), "CHUNKFS_GC_RECOVERY_STEP_FAILURE phase=volume_recovery") {
		t.Fatalf("source reconciliation failure fell back to the generic phase: %q", logs.String())
	}
	if len(store.deletes) != 1 {
		t.Fatal("GET-only recovery replayed the uncertain deletion", store.deletes)
	}
}

func TestGCRecoveryClassifiesKnownPresentSourceWithoutProviderFailure(t *testing.T) {
	ctx := t.Context()
	n, q, plan, digest, store := makeGCExecutionPlan(t, false)
	store.failAt, store.apply = 1, false
	if err := executeCompletionGC(ctx, n, q, plan, digest, "", store, noGCQuarantine, false, false); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("fixture did not retain an unapplied uncertain deletion", err)
	}
	if exists, err := store.OfflineStore.ChunkExists(ctx, store.deletes[0]); err != nil || !exists {
		t.Fatalf("fixture source is not still present: exists=%t err=%v", exists, err)
	}

	metered, err := chunkfs.NewTransferBudget(store, t.TempDir(), plan.Scope, 1_000_000, 4096, 1<<20)
	if err != nil {
		t.Fatal("create transfer-budget wrapper", err)
	}
	defer metered.Close()
	networkBudget, err := chunkfs.NewNetworkBudget(1, chunkfs.DefaultNetworkBytesPerSecond)
	if err != nil {
		t.Fatal("create network budget", err)
	}
	proof, err := chunkfs.NewNetworkStore(metered, networkBudget, 4096)
	if err != nil {
		t.Fatal("create live-shaped store wrapper chain", err)
	}
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	err = executeCompletionGC(ctx, n, q, plan, digest, "", proof, noGCQuarantine, false, true)
	if err != nil {
		t.Fatalf("GET-only recovery did not record and retain the known-present source: %v", err)
	}
	if strings.Contains(logs.String(), "CHUNKFS_GC_RECOVERY_STEP_FAILURE") {
		t.Fatalf("known-present source was incorrectly logged as a recovery failure: %q", logs.String())
	}
	if strings.Contains(logs.String(), "CHUNKFS_PROVIDER_FAILURE") {
		t.Fatalf("known-present source was mislabeled as provider failure: %q", logs.String())
	}
	if len(store.deletes) != 1 {
		t.Fatal("GET-only recovery replayed the uncertain deletion", store.deletes)
	}
	tx, err := q.readGCTx(digest)
	view, viewErr := n.volume(plan.Files[0].ID).InspectReferences()
	if err != nil || tx.Phase != "partial" || tx.Attempts[store.deletes[0]] != "retained" ||
		viewErr != nil || view.Final == nil || view.Final.GCKey != "" || view.Final.GCDone || len(view.References) != len(plan.Files[0].Sources) {
		t.Fatalf("GET-only recovery did not durably preserve the active source: tx=%+v view=%+v txErr=%v viewErr=%v", tx, view, err, viewErr)
	}
}

func TestGCSettledRetainedSourceAllowsIndependentCleanup(t *testing.T) {
	ctx := t.Context()
	n, q, first, firstSHA, store := makeGCExecutionPlan(t, false)
	store.failAt, store.apply = 1, false
	if err := executeCompletionGC(ctx, n, q, first, firstSHA, "", store, noGCQuarantine, false, false); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("fixture did not preserve an uncertain delete", err)
	}
	firstKey := store.deletes[0]
	if err := executeCompletionGC(ctx, n, q, first, firstSHA, "", store, noGCQuarantine, false, true); err != nil {
		t.Fatal("GET-only recovery failed", err)
	}
	if err := executeCompletionGC(ctx, n, q, first, firstSHA, "", store, noGCQuarantine, true, false); err != nil {
		t.Fatal("resume failed around the retained source", err)
	}
	firstTx, err := q.readGCTx(firstSHA)
	view, viewErr := n.volume(first.Files[0].ID).InspectReferences()
	if err != nil || !firstTx.valid() || firstTx.Phase != "retained" || firstTx.Attempts[firstKey] != "retained" ||
		viewErr != nil || view.Final == nil || view.Final.GCDone || len(view.References) != 1 || view.References[0].Key != firstKey {
		t.Fatalf("retained transaction did not settle with its source reference intact: tx=%+v view=%+v err=%v", firstTx, view, err)
	}
	if err = q.gcFence(ctx); err != nil {
		t.Fatal("settled source still blocks the shared GC queue", err)
	}
	if err = q.save("gc-active.json", completionGCFence{Version: 1, PlanSHA256: firstSHA}, true); err != nil {
		t.Fatal("could not model a crash after the terminal receipt", err)
	}
	if err = q.gcFence(ctx); err != nil {
		t.Fatal("startup could not clear the stale terminal-retained fence", err)
	}
	if _, err = os.Stat(filepath.Join(q.dir, "gc-active.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale retained fence was not durably removed", err)
	}

	// Prove a second independent job can plan and finish while the first
	// transaction keeps its exact source reference and never retries its POST.
	data := bytes.Repeat([]byte{91}, 24577)
	item, err := n.create(nsRoot, "second.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = n.WriteAt(ctx, item.ID, data, 0); err != nil {
		t.Fatal(err)
	}
	meta := completionMetainfo([]string{"second.bin"}, [][]byte{data}, false)
	second, err := parseCompletionTorrent(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.register(ctx, meta); err != nil {
		t.Fatal("queue registration remains fenced", err)
	}
	if err = q.enqueue(ctx, second.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	if err = q.process(ctx, n, second.InfoHash); err != nil {
		t.Fatal(err)
	}
	proof := &gcExecutionStore{OfflineStore: chunkfs.OfflineStore{Root: n.scope}}
	secondPlan, err := planCompletionGC(ctx, n, q, second.InfoHash, proof, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal("independent GC plan remained blocked", err)
	}
	for _, source := range secondPlan.Files[0].Sources {
		if source.Key == firstKey {
			t.Fatal("fresh plan imported the retained source from another job")
		}
	}
	secondSHA, err := gcPlanSHA(secondPlan)
	if err != nil {
		t.Fatal(err)
	}
	if err = executeCompletionGC(ctx, n, q, secondPlan, secondSHA, "", proof, noGCQuarantine, false, false); err != nil {
		t.Fatal("independent GC execution remained blocked", err)
	}
	secondTx, err := q.readGCTx(secondSHA)
	if err != nil || secondTx.Phase != "complete" || q.gcFence(ctx) != nil {
		t.Fatalf("independent GC did not complete: tx=%+v err=%v", secondTx, err)
	}
	if _, _, _, _, err = q.purgeInputs(ctx, ""); err != nil {
		t.Fatal("terminal retained history blocks an independent purge review", err)
	}
	if len(store.deletes) != first.SourceObjects || store.deletes[0] != firstKey {
		t.Fatal("the first job retried a DELETE after another GC", store.deletes)
	}
	view, viewErr = n.volume(first.Files[0].ID).InspectReferences()
	if viewErr != nil || view.Final == nil || view.Final.GCDone || len(view.References) != 1 || view.References[0].Key != firstKey {
		t.Fatalf("independent GC changed the retained job: view=%+v err=%v", view, viewErr)
	}
}

func TestGCExecutionRejectsStalePlanWithoutPruning(t *testing.T) {
	n, q, p, sha, store := makeGCExecutionPlan(t, false)
	if _, err := n.create(nsRoot, "new.bin", "file"); err != nil {
		t.Fatal(err)
	}
	if err := executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, false, false); err == nil {
		t.Fatal("stale snapshot authorized cleanup")
	}
	if len(store.deletes) != 0 {
		t.Fatal("stale plan reached deletion")
	}
	for _, f := range p.Files {
		final, _ := n.volume(f.ID).FinalState()
		if final.Pruning {
			t.Fatal("stale plan started pruning")
		}
	}
}

func TestGCExecutionCLIUsesExactApprovedFileHash(t *testing.T) {
	n, q, p, sha, _ := makeGCExecutionPlan(t, false)
	state, scope := n.dir, n.scope
	output := privateGCOutput(t)
	actual, err := writeGCPlan(output, p)
	if err != nil || sha != actual {
		t.Fatal(err)
	}
	n.close()
	if err = runGCExecutionAction(context.Background(), "execute-completion-gc", state, q.dir, filepath.Join(filepath.Dir(state), "mnt"), "", output, sha, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, defaultNetworkPolicy(), 0); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(output, append(before, ' '), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err = readApprovedGCPlan(output, sha); err == nil {
		t.Fatal("modified approved bytes accepted")
	}
}

func TestGCExecutionPendingFenceAllowsOnlyROKernelMount(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	n, q, p, sha, store := makeGCExecutionPlan(t, false)
	store.failAt = 1
	store.apply = true
	if err := executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, false, false); err == nil {
		t.Fatal("expected uncertain deletion")
	}
	state, scope := n.dir, n.scope
	n.close()
	original := bytes.Repeat([]byte{17}, 19003)
	mnt := filepath.Join(filepath.Dir(state), "mnt")
	if err := runMultiMountWithCompletion(mnt, state, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, false, q.dir); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("pending GC admitted RW owner", err)
	}
	completionBindingKernelRead(t, state, mnt, chunkfs.OfflineStore{Root: scope}, q, "one.bin", original, true)
}

func TestGCExecutionLiveRoleConsentAndActualOfflineCLI(t *testing.T) {
	c := testLiveConfig(t)
	c.ApproveWrites = false
	for _, action := range []string{"execute-completion-gc", "resume-completion-gc"} {
		c.Action = action
		c.ApproveDeletes = true
		c.ApproveChunkDelete = true
		if validateLiveConfig(c) != nil || !c.needsWriter() || c.uploads() {
			t.Fatal("cleanup role wrong")
		}
		bad := c
		bad.ApproveDeletes = false
		if validateLiveConfig(bad) == nil {
			t.Fatal("live cleanup approval bypassed")
		}
		bad = c
		bad.ApproveChunkDelete = false
		if validateLiveConfig(bad) == nil {
			t.Fatal("second cleanup approval bypassed")
		}
	}
	c.Action = "recover-completion-gc"
	c.ApproveDeletes = false
	c.ApproveChunkDelete = false
	if validateLiveConfig(c) != nil || c.needsWriter() {
		t.Fatal("recovery has writer role")
	}
	cli := currentCompletionCLI(t, false)
	n, q, p, sha, _ := makeGCExecutionPlan(t, false)
	state, scope := n.dir, n.scope
	out := privateGCOutput(t)
	if _, err := writeGCPlan(out, p); err != nil {
		t.Fatal(err)
	}
	n.close()
	args := []string{"-action", "execute-completion-gc", "-multi", "-state", state, "-offline-cloud", scope, "-completion-queue", q.dir, "-mountpoint", filepath.Join(filepath.Dir(state), "mnt"), "-gc-plan-file", out, "-gc-plan-sha256", sha, "-block-bytes", "4096", "-stage-max-bytes", "8192", "-total-stage-max-bytes", "16384"}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, cli, args...).Run() == nil {
		t.Fatal("actual CLI accepted missing deletion consent")
	}
	var binding completionBinding
	if completionRead(filepath.Join(q.dir, "binding.json"), &binding) != nil || binding.GCProtocol != 0 {
		t.Fatal("refused CLI changed protocol")
	}
	result, err := exec.CommandContext(ctx, cli, append(args, "-approve-chunk-delete", "-gc-max-source-deletes=2")...).CombinedOutput()
	if err != nil || !strings.Contains(string(result), "phase=paused") || !strings.Contains(string(result), "confirmed_objects=2") {
		t.Fatal("actual offline CLI did not pause after the approved first pass", err)
	}
	args[1] = "resume-completion-gc"
	result, err = exec.CommandContext(ctx, cli, append(args, "-approve-chunk-delete")...).CombinedOutput()
	if err != nil || !strings.Contains(string(result), "phase=paused") || !strings.Contains(string(result), "confirmed_objects=4") {
		t.Fatal("actual offline CLI resumed without the persisted pass limit", err)
	}
	result, err = exec.CommandContext(ctx, cli, append(args, "-approve-chunk-delete")...).CombinedOutput()
	if err != nil || !strings.Contains(string(result), "complete=true") {
		t.Fatal("actual offline CLI did not complete the final pass", err)
	}
	for _, f := range p.Files {
		for _, source := range f.Sources {
			exists, err := (chunkfs.OfflineStore{Root: scope}).ChunkExists(ctx, source.Key)
			if err != nil || exists {
				t.Fatal("CLI source cleanup not observed")
			}
		}
	}
}
