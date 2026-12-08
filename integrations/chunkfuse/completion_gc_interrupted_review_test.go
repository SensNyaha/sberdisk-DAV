//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func pausedGCReviewFixture(t *testing.T) (*namespace, *completionQueue, completionGCPlan, string, *gcExecutionStore) {
	t.Helper()
	n, q, plan, sha, store := makeGCExecutionPlan(t, true)
	if plan.SourceObjects != 12 {
		t.Fatal("unexpected source fixture")
	}
	if err := executeCompletionGCBounded(t.Context(), n, q, plan, sha, "", store, noGCQuarantine, false, false, 5); err != nil {
		t.Fatal(err)
	}
	return n, q, plan, sha, store
}

func TestInterruptedGCReviewIndependentlyProvesFinalsActiveAndTrashWithoutDelete(t *testing.T) {
	n, q, p, sha, store := pausedGCReviewFixture(t)
	ctx := t.Context()
	txPath := filepath.Join(q.dir, gcTxName(sha))
	beforeTx, e := os.ReadFile(txPath)
	if e != nil {
		t.Fatal(e)
	}
	beforeFence, e := os.ReadFile(filepath.Join(q.dir, "gc-active.json"))
	if e != nil {
		t.Fatal(e)
	}
	initialDeletes := len(store.deletes)
	result, e := reviewInterruptedCompletionGC(ctx, n, q, sha, "", store, noGCQuarantine)
	if e != nil || result.Phase != "paused" || result.Finals != len(p.Files) ||
		result.TrashedSources != 5 || result.ActiveSources != 7 ||
		result.TrashedSourceBytes != 5*4096 || result.ActiveSourceBytes != 7*4096 {
		t.Fatalf("incorrect read-only proof: %+v %v", result, e)
	}
	afterTx, e := os.ReadFile(txPath)
	if e != nil || !bytes.Equal(beforeTx, afterTx) {
		t.Fatal("review modified tx")
	}
	afterFence, e := os.ReadFile(filepath.Join(q.dir, "gc-active.json"))
	if e != nil || !bytes.Equal(beforeFence, afterFence) {
		t.Fatal("review changed GC fence")
	}
	if len(store.deletes) != initialDeletes {
		t.Fatal("GET-only review sent a delete")
	}
	if err := q.gcFence(ctx); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatalf("review lost GC fence: %v", err)
	}
}

func TestInterruptedGCReviewRefusesAbsentUnconfirmedSourceWithoutMutation(t *testing.T) {
	n, q, p, sha, store := pausedGCReviewFixture(t)
	tx, e := q.readGCTx(sha)
	if e != nil {
		t.Fatal(e)
	}
	var remaining string
	for _, file := range p.Files {
		for _, obj := range file.Sources {
			if tx.Attempts[obj.Key] == "" {
				remaining = obj.Key
				break
			}
		}
		if remaining != "" {
			break
		}
	}
	if remaining == "" {
		t.Fatal("no unattempted source")
	}
	if e := store.OfflineStore.DeleteChunk(t.Context(), remaining); e != nil {
		t.Fatal(e)
	}
	initialDeletes := len(store.deletes)
	_, e = reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", store, noGCQuarantine)
	if e == nil || len(store.deletes) != initialDeletes {
		t.Fatalf("vanished unattempted object was accepted or deleted: %v", e)
	}
}

func TestInterruptedGCReviewRefusesOriginalTrashIDReappearingActive(t *testing.T) {
	n, q, p, sha, store := pausedGCReviewFixture(t)
	tx, e := q.readGCTx(sha)
	if e != nil {
		t.Fatal(e)
	}
	var first completionGCObject
	for _, file := range p.Files {
		for _, obj := range file.Sources {
			if tx.Attempts[obj.Key] == "confirmed" {
				first = obj
				break
			}
		}
		if first.Key != "" {
			break
		}
	}
	if first.Key == "" {
		t.Fatal("no confirmed original")
	}
	if e = store.OfflineStore.PutOnce(t.Context(), first.Key, make([]byte, first.Identity.Size)); e != nil {
		t.Fatal(e)
	}
	initialDeletes := len(store.deletes)
	_, e = reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", store, noGCQuarantine)
	if e == nil || len(store.deletes) != initialDeletes {
		t.Fatalf("reappearing confirmed source accepted or deleted: %v", e)
	}
}

func TestInterruptedGCReviewFailClosedOnHTTP502WithoutNewDeletes(t *testing.T) {
	n, q, p, sha, store := pausedGCReviewFixture(t)
	proof := &gcMetadata502ProofStore{gcExecutionStore: store, failKey: p.Files[0].Final.Key}
	proof.unavailable.Store(true)
	initialDeletes := len(store.deletes)
	_, e := reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", proof, noGCQuarantine)
	if !sdk.IsStatus(e, http.StatusBadGateway) || proof.rejected.Load() == 0 ||
		len(store.deletes) != initialDeletes {
		t.Fatalf("metadata 502 incorrectly accepted or retried deletes: %v", e)
	}
	tx, err := q.readGCTx(sha)
	if err != nil || tx.Phase != "paused" || len(tx.Attempts) != 5 {
		t.Fatalf("failing GET changed paused GC: %v", err)
	}
}

func TestInterruptedGCReviewRefusesUncertainGCIntent(t *testing.T) {
	n, q, p, sha, store := pausedGCReviewFixture(t)
	tx, e := q.readGCTx(sha)
	if e != nil {
		t.Fatal(e)
	}
	var next string
	for _, f := range p.Files {
		for _, obj := range f.Sources {
			if tx.Attempts[obj.Key] == "" {
				next = obj.Key
				break
			}
		}
		if next != "" {
			break
		}
	}
	tx.Phase = "blocked"
	tx.Attempts[next] = "intent"
	if e = q.saveGCTx(t.Context(), &tx); e != nil {
		t.Fatal(e)
	}
	deletes := len(store.deletes)
	_, e = reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", store, noGCQuarantine)
	if !errors.Is(e, chunkfs.ErrPending) || len(store.deletes) != deletes {
		t.Fatalf("unknown intent admitted as reviewed: %v", e)
	}
}

func TestInterruptedGCReviewCLIExactApprovalAndNoDelete(t *testing.T) {
	n, q, p, sha, store := pausedGCReviewFixture(t)
	dir, scope := n.dir, n.scope
	out := privateGCOutput(t)
	if _, e := writeGCPlan(out, p); e != nil {
		t.Fatal(e)
	}
	n.close()
	if e := runGCInterruptedReviewAction(context.Background(), dir, q.dir,
		filepath.Join(filepath.Dir(dir), "mnt"), "", out, sha,
		chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0,
		defaultNetworkPolicy()); e != nil {
		t.Fatalf("read-only CLI core failed: %v", e)
	}
	if len(store.deletes) != 5 {
		t.Fatal("review replayed deletions")
	}
	wrongSHA := strings.Repeat("0", 64)
	if wrongSHA == sha {
		wrongSHA = strings.Repeat("1", 64)
	}
	t.Logf("INTERRUPTED_GC_DISTINCT_APPROVAL original_starts_zero=%t", strings.HasPrefix(sha, "0"))
	if e := runGCInterruptedReviewAction(context.Background(), dir, q.dir,
		filepath.Join(filepath.Dir(dir), "mnt"), "", out, wrongSHA,
		chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0,
		defaultNetworkPolicy()); e == nil {
		t.Fatal("wrong approved plan SHA admitted")
	}
}

func TestInterruptedGCReviewActualCLIRoleForbidsMutationApprovals(t *testing.T) {
	cli := currentCompletionCLI(t, false)
	n, q, plan, sha, store := pausedGCReviewFixture(t)
	dir, scope := n.dir, n.scope
	out := privateGCOutput(t)
	if _, err := writeGCPlan(out, plan); err != nil {
		t.Fatal(err)
	}
	n.close()
	common := []string{
		"-multi",
		"-state=" + dir, "-offline-cloud=" + scope,
		"-completion-queue=" + q.dir,
		"-mountpoint=" + filepath.Join(filepath.Dir(dir), "mnt"),
		"-gc-plan-file=" + out,
		"-block-bytes=4096", "-stage-max-bytes=8192",
		"-total-stage-max-bytes=16384",
	}
	args := append([]string{"-action=review-interrupted-completion-gc", "-gc-plan-sha256=" + sha}, common...)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	result, e := exec.CommandContext(ctx, cli, args...).CombinedOutput()
	if e != nil || !strings.Contains(string(result), "CHUNKFS_GC_INTERRUPTED_GET_ONLY_PASS") ||
		!strings.Contains(string(result), "active_sources=7") ||
		!strings.Contains(string(result), "trashed_sources=5") ||
		!strings.Contains(string(result), "cloud_mutations=0") ||
		!strings.Contains(string(result), "resume_authorized=false") {
		t.Fatalf("actual GET-only CLI refused offline review or misstated result: %v %s", e, result)
	}
	if len(store.deletes) != 5 {
		t.Fatal("GET-only CLI changed source delete count")
	}
	txBefore, e := os.ReadFile(filepath.Join(q.dir, gcTxName(sha)))
	if e != nil {
		t.Fatal(e)
	}
	for _, forbidden := range []string{
		"-approve-chunk-delete",
		"-approve-live-cleanup",
		"-approve-live-writes",
		"-approve-trash-purge",
		"-gc-max-source-deletes=1",
	} {
		output, err := exec.CommandContext(ctx, cli, append(append([]string{}, args...), forbidden)...).CombinedOutput()
		if err == nil || strings.Contains(string(output), "CHUNKFS_GC_INTERRUPTED_GET_ONLY_PASS") {
			t.Fatalf("read-only role accepted unsafe flag %s: %v", forbidden, err)
		}
		after, e := os.ReadFile(filepath.Join(q.dir, gcTxName(sha)))
		if e != nil || !bytes.Equal(txBefore, after) {
			t.Fatal("unsafe rejected role modified retained transaction", e)
		}
	}
	wrongSHA := strings.Repeat("0", 64)
	if sha == wrongSHA {
		wrongSHA = strings.Repeat("1", 64)
	}
	for _, action := range []struct {
		name, stage string
		approve     bool
	}{
		{"review-interrupted-completion-gc", "review", false},
		{"resume-completion-gc", "execute", true},
	} {
		command := append([]string{"-action=" + action.name, "-gc-plan-sha256=" + wrongSHA}, common...)
		if action.approve {
			command = append(command, "-approve-chunk-delete")
		}
		output, err := exec.CommandContext(ctx, cli, command...).CombinedOutput()
		if err == nil || !strings.Contains(string(output), "CHUNKFS_CLEANUP_FAILURE stage="+action.stage+" cause=invalid") ||
			strings.Contains(string(output), out) || strings.Contains(string(output), sha) || strings.Contains(string(output), wrongSHA) {
			t.Fatalf("missing or unsafe cleanup refusal diagnostic for %s: %v %s", action.name, err, output)
		}
		after, e := os.ReadFile(filepath.Join(q.dir, gcTxName(sha)))
		if e != nil || !bytes.Equal(txBefore, after) {
			t.Fatal("rejected plan modified retained transaction", e)
		}
	}
}

type interruptedGCTrash502Store struct {
	*gcExecutionStore
	failKey string
}

func (s *interruptedGCTrash502Store) InspectChunkRemoval(ctx context.Context, key string, id chunkfs.ObjectIdentity, journal string) (bool, error) {
	if key == s.failKey {
		return false, &sdk.APIError{Operation: "trash-lookup", StatusCode: http.StatusBadGateway}
	}
	return s.gcExecutionStore.InspectChunkRemoval(ctx, key, id, journal)
}

func TestInterruptedGCReviewAcceptsBlockedNoUnknownIntentWithoutResuming(t *testing.T) {
	n, q, _, sha, store := pausedGCReviewFixture(t)
	tx, e := q.readGCTx(sha)
	if e != nil {
		t.Fatal(e)
	}
	tx.Phase = "blocked"
	if e = q.saveGCTx(t.Context(), &tx); e != nil {
		t.Fatal(e)
	}
	deletes := len(store.deletes)
	report, e := reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", store, noGCQuarantine)
	if e != nil || report.Phase != "blocked" || report.TrashedSources != 5 ||
		len(store.deletes) != deletes {
		t.Fatalf("read-only review changed blocked transaction: %+v %v", report, e)
	}
	after, e := q.readGCTx(sha)
	if e != nil || after.Phase != "blocked" {
		t.Fatalf("review automatically recovered or resumed blocked tx: %v", e)
	}
}

func TestInterruptedGCReviewLargeOwnedConfirmedPrefix(t *testing.T) {
	var deletes atomic.Int64
	f := newEmptyPurgeFixture(t, purgeFixtureOptions{publication: true, interceptDelete: func(w http.ResponseWriter, r *http.Request, cloud *v96Cloud) bool {
		if deletes.Add(1) != 2 {
			return false
		}
		cloud.ServeHTTP(httptest.NewRecorder(), r)
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}}, 5_000_000)
	f.addJobWithGC(t, "large.bin", bytes.Repeat([]byte{93}, 4*4096-37), false)
	cfg := ownedConsumerConfig(t, f)
	cfg.Policy.Version, cfg.Policy.Mode = 4, "owned-soft-delete-scoped-large"
	cfg = rehashOwnedConfig(t, cfg)
	worker := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	ctx := t.Context()
	if err := worker.ready(ctx, f.n, f.q); !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) || deletes.Load() != 2 {
		t.Fatal("scoped worker did not leave the original uncertain attempt", err)
	}
	tx := singleScopedTx(t, f.q)
	f.reopen(t, false, true)
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
	before := f.budget.Stats()
	if _, err := reviewInterruptedCompletionGC(ctx, f.n, f.q, tx.PlanSHA256, f.journal, f.proof, check); !errors.Is(err, chunkfs.ErrPending) || f.budget.Stats() != before {
		t.Fatal("an undocumented POST outcome was reviewed instead of refused", err)
	}
	if err := executeCompletionGC(ctx, f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, check, false, true); err != nil {
		t.Fatal("reconcile applied fixture POST without a writer", err)
	}
	tx = singleScopedTx(t, f.q)
	if tx.Phase != "recovered" || tx.MaxSourcesPerPass != 0 || len(tx.Attempts) != 2 || tx.OwnedPolicySHA256 != cfg.SHA256 {
		t.Fatal("fixture did not retain the expected owned confirmed prefix")
	}
	// Model the same durable prefix after a stop between two delete attempts.
	// The recovery above already proved and committed both original effects.
	tx.Phase = "blocked"
	if err := f.q.saveGCTx(ctx, &tx); err != nil {
		t.Fatal(err)
	}
	base := filepath.Dir(f.state)
	original, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	result, err := reviewInterruptedCompletionGC(ctx, f.n, f.q, tx.PlanSHA256, f.journal, f.proof, check)
	if err != nil || result.Phase != "blocked" || result.Finals != 1 || result.ActiveSources != 2 || result.TrashedSources != 2 ||
		result.ActiveSourceBytes != 8192 || result.TrashedSourceBytes != 8192 {
		t.Fatalf("bad large owned GET review: %+v %v", result, err)
	}
	after, err := gcEvidenceDigest(base)
	if err != nil || after != original || deletes.Load() != 2 || f.posts.Load() != 0 || !errors.Is(f.q.gcFence(ctx), chunkfs.ErrBusy) {
		t.Fatal("GET review changed non-budget evidence, dispatched a POST, or released the fence", err)
	}
	source := tx.Plan.Files[0].Sources[0]
	full := tx.Plan.Scope + "/" + source.Key
	originDigest := sha256.Sum256([]byte("sberdisk-sandbox-upload-v1\x00" + tx.Plan.Scope + "\x00" + full))
	origin := filepath.Join(f.journal, hex.EncodeToString(originDigest[:])+"-"+strconv.FormatInt(source.Identity.ID, 10)+".upload-owned")
	for _, evidence := range []string{origin, filepath.Join(f.q.dir, ownedCleanupLedgerName)} {
		if _, err := os.Stat(evidence); err != nil {
			t.Fatal("fixture lacks exact immutable ownership evidence", err)
		}
		before := f.budget.Stats()
		if err := os.Rename(evidence, evidence+".held"); err != nil {
			t.Fatal(err)
		}
		_, err = reviewInterruptedCompletionGC(ctx, f.n, f.q, tx.PlanSHA256, f.journal, f.proof, check)
		if restore := os.Rename(evidence+".held", evidence); restore != nil {
			t.Fatal(restore)
		}
		if err == nil || f.budget.Stats() != before || deletes.Load() != 2 || f.posts.Load() != 0 {
			t.Fatalf("review did not refuse missing evidence without side effects: err=%v budget_before=%+v budget_after=%+v deletes=%d posts=%d evidence=%s", err, before, f.budget.Stats(), deletes.Load(), f.posts.Load(), evidence)
		}
	}
}

func TestInterruptedGCReviewTrashMetadata502RetainsFenceAndReceipts(t *testing.T) {
	n, q, plan, sha, store := pausedGCReviewFixture(t)
	tx, e := q.readGCTx(sha)
	if e != nil {
		t.Fatal(e)
	}
	var confirmed string
	for _, file := range plan.Files {
		for _, source := range file.Sources {
			if tx.Attempts[source.Key] == "confirmed" {
				confirmed = source.Key
				break
			}
		}
		if confirmed != "" {
			break
		}
	}
	if confirmed == "" {
		t.Fatal("no confirmed source")
	}
	fail := &interruptedGCTrash502Store{gcExecutionStore: store, failKey: confirmed}
	before, e := os.ReadFile(filepath.Join(q.dir, gcTxName(sha)))
	if e != nil {
		t.Fatal(e)
	}
	_, e = reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", fail, noGCQuarantine)
	if !sdk.IsStatus(e, http.StatusBadGateway) || len(store.deletes) != 5 {
		t.Fatalf("trash lookup HTTP 502 accepted or mutated cleanup: %v", e)
	}
	after, e := os.ReadFile(filepath.Join(q.dir, gcTxName(sha)))
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("trash GET failure changed tx")
	}
	if e = q.gcFence(t.Context()); !errors.Is(e, chunkfs.ErrBusy) {
		t.Fatalf("trash GET failure dropped fence: %v", e)
	}
}

func TestInterruptedGCReviewLiveConfigCannotAcquireWriter(t *testing.T) {
	c := testLiveConfig(t)
	c.Action = "review-interrupted-completion-gc"
	c.ApproveWrites = false
	c.ApproveDeletes = false
	c.ApproveChunkDelete = false
	c.ApprovePurge = false
	if e := validateLiveConfig(c); e != nil || c.needsWriter() ||
		c.uploads() || c.deletes() || c.purges() {
		t.Fatalf("GET-only live reviewer acquired writer role: %v", e)
	}
	for _, modify := range []func(*liveConfig){
		func(c *liveConfig) { c.ApproveWrites = true },
		func(c *liveConfig) { c.ApproveDeletes = true },
		func(c *liveConfig) { c.ApproveChunkDelete = true },
		func(c *liveConfig) { c.ApprovePurge = true },
		func(c *liveConfig) { c.ReadOnly = true },
	} {
		bad := c
		modify(&bad)
		if e := validateLiveConfig(bad); e == nil {
			t.Fatal("live GC reviewer accepted non-review role")
		}
	}
}

type interruptedGCQueueDriftStore struct {
	*gcExecutionStore
	q    *completionQueue
	once sync.Once
	err  error
}

func (s *interruptedGCQueueDriftStore) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	s.once.Do(func() {
		var b completionBinding
		if s.err = completionRead(filepath.Join(s.q.dir, "binding.json"), &b); s.err != nil {
			return
		}
		b.GCProtocol++
		s.err = s.q.save("binding.json", b, false)
	})
	if s.err != nil {
		return chunkfs.ObjectIdentity{}, s.err
	}
	return s.gcExecutionStore.InspectObject(ctx, key)
}

func TestInterruptedGCReviewRejectsQueueDriftBetweenIndependentGETs(t *testing.T) {
	n, q, _, sha, store := pausedGCReviewFixture(t)
	drift := &interruptedGCQueueDriftStore{gcExecutionStore: store, q: q}
	deletes := len(store.deletes)
	_, err := reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", drift, noGCQuarantine)
	if err == nil || drift.err != nil || len(store.deletes) != deletes {
		t.Fatalf("queue drift was accepted or caused cloud mutation: error=%v injection=%v", err, drift.err)
	}
	tx, e := q.readGCTx(sha)
	if e != nil || tx.Phase != "paused" || len(tx.Attempts) != 5 {
		t.Fatalf("queue drift changed GC transaction: %v", e)
	}
}

type gcBatchReviewProof struct {
	*gcExecutionStore
	batches, individual    int
	supported, fail, short bool
}

func (s *gcBatchReviewProof) SupportsGCRemovalBatch() bool { return s.supported }

func (s *gcBatchReviewProof) InspectChunkRemoval(ctx context.Context, key string, expected chunkfs.ObjectIdentity, journal string) (bool, error) {
	s.individual++
	return s.gcExecutionStore.InspectChunkRemoval(ctx, key, expected, journal)
}
func (s *gcBatchReviewProof) InspectChunkRemovalBatch(ctx context.Context, targets []chunkfs.GCRemovalTarget, journal string) ([]bool, error) {
	s.batches++
	if s.fail {
		return nil, &sdk.APIError{Operation: "batch-trash-list", StatusCode: http.StatusBadGateway}
	}
	if len(targets) > 64 {
		return nil, chunkfs.ErrInvalid
	}
	results := make([]bool, 0, len(targets))
	for _, target := range targets {
		ok, e := s.gcExecutionStore.InspectChunkRemoval(ctx, target.Key, target.Identity, journal)
		if e != nil {
			return nil, e
		}
		results = append(results, ok)
	}
	if s.short {
		results = results[:len(results)-1]
	}
	return results, nil
}

func TestInterruptedGCReviewUsesSingleExactBatchForFiveConfirmedSources(t *testing.T) {
	n, q, _, sha, store := pausedGCReviewFixture(t)
	batch := &gcBatchReviewProof{gcExecutionStore: store, supported: true}
	deletes := len(store.deletes)
	got, e := reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", batch, noGCQuarantine)
	if e != nil || got.TrashedSources != 5 || got.ActiveSources != 7 ||
		batch.batches != 1 || batch.individual != 0 || len(store.deletes) != deletes {
		t.Fatalf("provider batch/fallback unexpected: %+v %v batches=%d single=%d", got, e, batch.batches, batch.individual)
	}
}
func TestInterruptedGCReviewBatchHTTP502CannotFallBackToIndividual(t *testing.T) {
	n, q, _, sha, store := pausedGCReviewFixture(t)
	batch := &gcBatchReviewProof{gcExecutionStore: store, supported: true, fail: true}
	deletes := len(store.deletes)
	_, e := reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", batch, noGCQuarantine)
	if !sdk.IsStatus(e, http.StatusBadGateway) || batch.batches != 1 ||
		batch.individual != 0 || len(store.deletes) != deletes {
		t.Fatalf("uncertain batch silently downgraded: %v batches=%d single=%d", e, batch.batches, batch.individual)
	}
	if e = q.gcFence(t.Context()); !errors.Is(e, chunkfs.ErrBusy) {
		t.Fatalf("batch failure cleared GC fence: %v", e)
	}
}
func TestInterruptedGCReviewBatchResultCountMismatchedFailsClosed(t *testing.T) {
	n, q, _, sha, store := pausedGCReviewFixture(t)
	batch := &gcBatchReviewProof{gcExecutionStore: store, supported: true, short: true}
	_, e := reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", batch, noGCQuarantine)
	if !errors.Is(e, chunkfs.ErrCorrupt) || batch.individual != 0 || len(store.deletes) != 5 {
		t.Fatalf("short batch accepted or replayed: %v", e)
	}
}
func TestInterruptedGCReviewNoBatchSupportUsesExactSingleFallback(t *testing.T) {
	n, q, _, sha, store := pausedGCReviewFixture(t)
	batch := &gcBatchReviewProof{gcExecutionStore: store, supported: false}
	got, e := reviewInterruptedCompletionGC(t.Context(), n, q, sha, "", batch, noGCQuarantine)
	if e != nil || got.TrashedSources != 5 || batch.batches != 0 || batch.individual != 5 {
		t.Fatalf("offline fallback broken: %+v %v batches=%d single=%d", got, e, batch.batches, batch.individual)
	}
}
