//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Exact-ID allowlist for this first experimental consumer. The policy hash is
// an integrity binding, not consent: mount also requires deletion approvals.
// Purge is deliberately not a mode of this soft-delete-only worker.
type completionCleanupPolicy struct {
	Version int
	Mode    string
	Plans   []completionGCPlan
	Owned   *completionCleanupOwnedPolicy `json:",omitempty"`
}

func (p completionCleanupPolicy) scoped() bool {
	return p.Version == 2 && p.Mode == "exact-owned-soft-delete-scoped" || p.owned()
}

func (p completionCleanupPolicy) valid() bool {
	if p.owned() {
		ceiling := legacyOwnedCleanupSourceBytes
		if p.largeOwned() {
			ceiling = largeOwnedCleanupSourceBytes
		}
		return p.Owned.validWithSourceCeiling(ceiling) && len(p.Plans) == 0
	}
	if p.Owned != nil {
		return false
	}
	if !(p.Version == 1 && p.Mode == "exact-owned-soft-delete" || p.scoped()) || len(p.Plans) == 0 || len(p.Plans) > 64 {
		return false
	}
	first := p.Plans[0]
	if first.Backend != "sberdisk" || !filepath.IsAbs(first.State) || !filepath.IsAbs(first.Queue) || len(first.QueueID) != 32 || !isHexID(first.QueueID) || path.Clean(first.Scope) != first.Scope || path.Dir(first.Scope) != "/" {
		return false
	}
	hashes, volumes, ids, keys := map[string]bool{}, map[string]bool{}, map[int64]bool{}, map[string]bool{}
	files, objects := 0, 0
	for _, c := range p.Plans {
		if c.Version != 1 || !validPublicationPlan(c) || !c.DryRun || c.MutationAuthorized || !c.RequiresFreshReview || c.Backend != first.Backend || c.State != first.State || c.Queue != first.Queue || c.Scope != first.Scope || c.QueueID != first.QueueID || !validCompletionHash(c.InfoHash) || hashes[c.InfoHash] || len(c.Files) == 0 || c.SourceObjects <= 0 {
			return false
		}
		hashes[c.InfoHash] = true
		var sourceBytes, finalBytes int64
		count := 0
		for _, f := range c.Files {
			if len(f.ID) != 32 || !isHexID(f.ID) || len(f.VolumeID) != 32 || !isHexID(f.VolumeID) || volumes[f.VolumeID] || f.Final.Identity.ID <= 0 || ids[f.Final.Identity.ID] || f.Final.Identity.Size < 0 || f.Final.Identity.Size > reviewedFinalCeiling(c) || !validGCSHA(f.Final.SHA256) {
				return false
			}
			volumes[f.VolumeID], ids[f.Final.Identity.ID] = true, true
			files++
			finalBytes += f.Final.Identity.Size
			for _, s := range f.Sources {
				if !reviewSourceKey(s.Key, f.VolumeID) || keys[s.Key] || s.Identity.ID <= 0 || ids[s.Identity.ID] || s.Identity.Size <= 0 || s.Identity.Size > 16<<20 || !validGCSHA(s.SHA256) {
					return false
				}
				d := sha256.Sum256([]byte(c.Scope + "\x00" + s.Key))
				if hex.EncodeToString(d[:]) != s.PathDigest {
					return false
				}
				keys[s.Key], ids[s.Identity.ID] = true, true
				count++
				sourceBytes += s.Identity.Size
			}
		}
		if count != c.SourceObjects || sourceBytes != c.SourceBytes || finalBytes != c.FinalBytes {
			return false
		}
		objects += count
	}
	return files <= 128 && objects <= chunkfs.MaxCleanupReviewReferences
}

func cleanupPolicyBytes(p completionCleanupPolicy) ([]byte, error) {
	b, err := json.MarshalIndent(p, "", "  ")
	return append(b, '\n'), err
}

func readCleanupPolicy(file, sha string) (completionCleanupPolicy, error) {
	var p completionCleanupPolicy
	if !validGCSHA(sha) {
		return p, errNSInvalid
	}
	if err := completionRead(file, &p); err != nil {
		return p, err
	}
	f, err := os.Open(file)
	if err != nil {
		return p, err
	}
	b, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	closed := f.Close()
	canonical, e := cleanupPolicyBytes(p)
	h, c := sha256.Sum256(b), sha256.Sum256(canonical)
	if err != nil || closed != nil || e != nil || len(b) > 4<<20 || hex.EncodeToString(h[:]) != sha || h != c || !p.valid() {
		return completionCleanupPolicy{}, errNSInvalid
	}
	return p, nil
}

type completionCleanupConfig struct {
	Policy          completionCleanupPolicy
	SHA256, Journal string
	ResumeRecovered bool // explicit startup admission, never automatic intent recovery
}

type completionCleanupResult struct {
	Version                                        int
	EventSHA256, PolicySHA256, GCPlanSHA256, Phase string
}

type cleanupStageError struct {
	stage string
	cause error
}

func (e *cleanupStageError) Error() string { return "owner cleanup stopped" }
func (e *cleanupStageError) Unwrap() error { return e.cause }

// Only fixed labels are emitted: never Error(), file names, IDs, hashes,
// policy contents, or provider URLs. Keep the original error chain intact.
func logCleanupFailure(err error) {
	stage, cause := "other", "other"
	httpStatus := 0
	var e *cleanupStageError
	if errors.As(err, &e) {
		switch e.stage {
		case "guard", "event", "fence", "review", "targets", "execute", "result":
			stage = e.stage
		}
	}
	switch {
	case errors.Is(err, context.Canceled):
		cause = "cancelled"
	case errors.Is(err, chunkfs.ErrSignedBlockReadTimeout):
		cause = "timeout"
	case errors.Is(err, sdk.ErrInvalidPagination):
		cause = "pagination"
	case errors.Is(err, context.DeadlineExceeded):
		cause = "deadline"
	case errors.Is(err, errGCDeleteWindow):
		cause = "delete_window"
	case errors.Is(err, errPurgeEffectWindow):
		cause = "purge_window"
	case errors.Is(err, chunkfs.ErrPending):
		cause = "pending"
	case errors.Is(err, chunkfs.ErrBusy), errors.Is(err, errNSBusy):
		cause = "busy"
	case errors.Is(err, chunkfs.ErrCorrupt):
		cause = "corrupt"
	case errors.Is(err, chunkfs.ErrBudget):
		cause = "budget"
	case errors.Is(err, chunkfs.ErrInvalid), errors.Is(err, errNSInvalid):
		cause = "invalid"
	case errors.Is(err, errNSCompletionRequired):
		cause = "binding"
	case errors.Is(err, os.ErrNotExist):
		cause = "missing"
	case errors.Is(err, os.ErrPermission):
		cause = "permission"
	case errors.Is(err, io.ErrUnexpectedEOF):
		cause = "unexpected_eof"
	case errors.Is(err, io.EOF):
		cause = "eof"
	}
	// APIError exposes only the numeric status as safe diagnostic data. Keep
	// Operation out of the log because it may contain provider-specific text.
	var apiErr *sdk.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode >= 100 && apiErr.StatusCode <= 599 {
		cause = "provider_http"
		httpStatus = apiErr.StatusCode
	} else if cause == "other" {
		// Expose only the SDK's fixed transport category. This lets operators
		// distinguish a timeout/TLS/network failure from an unclassified error
		// without logging provider text, URLs, paths, or credentials.
		cause = safeProviderLabel(sdk.TransportFailureKind(err))
	}
	object, step := "other", "other"
	var review *gcObjectReviewError
	if errors.As(err, &review) {
		switch review.kind {
		case "source", "final":
			object = review.kind
		}
		switch review.step {
		case "metadata_before", "payload", "payload_open", "payload_read", "payload_close", "integrity", "metadata_after", "identity":
			step = review.step
		}
	}
	var refs *chunkfs.ReferenceReviewLimitError
	if errors.As(err, &refs) {
		log.Printf("CHUNKFS_CLEANUP_FAILURE stage=%s cause=%s object=%s step=%s observed_source_references=%d max_source_references=%d", stage, cause, object, step, refs.Observed, refs.Limit)
		return
	}
	if phase := chunkfs.BlockReadFailurePhase(err); phase != "" {
		log.Printf("CHUNKFS_CLEANUP_FAILURE stage=%s cause=%s object=%s step=%s read_phase=%s http=%d", stage, cause, object, step, phase, httpStatus)
		return
	}
	log.Printf("CHUNKFS_CLEANUP_FAILURE stage=%s cause=%s object=%s step=%s http=%d", stage, cause, object, step, httpStatus)
}

type completionCleanupWorker struct {
	cfg       completionCleanupConfig
	proof     chunkfs.Store
	ledger    *chunkfs.TransferBudget
	done      map[string]bool
	stopped   atomic.Bool
	completed atomic.Int32
	reviews   map[string]cleanupReviewRetry // bounded by policy jobs or the queue/history ceilings
	limited   map[string]bool               // one aggregate warning per job/owner; same bounded candidate set
}

var errCleanupTransferBudget = fmt.Errorf("remaining transfer budget cannot cover new cleanup: %w", chunkfs.ErrBudget)

func (w *completionCleanupWorker) checkInitialExecutionBudget(p completionGCPlan, proofPasses int64) error {
	if w.ledger != nil && !initialGCExecutionFits(p, w.proof, w.ledger, 0, proofPasses) {
		return errCleanupTransferBudget
	}
	return nil
}

type cleanupReviewRetry struct {
	after time.Time
	delay time.Duration
}

func cleanupResultName(hash string) string { return "cleanup-gc-result-" + hash + ".json" }
func cleanupIntentName(hash string) string { return "cleanup-gc-intent-" + hash + ".json" }

func cleanupSameTargets(a, b completionGCPlan) bool {
	return a.PublicationProtocol == b.PublicationProtocol && a.PublicationPrefix == b.PublicationPrefix && a.Backend == b.Backend && a.State == b.State && a.Queue == b.Queue && a.Scope == b.Scope && a.QueueID == b.QueueID && a.InfoHash == b.InfoHash && a.SourceObjects == b.SourceObjects && a.SourceBytes == b.SourceBytes && a.FinalBytes == b.FinalBytes && reflect.DeepEqual(a.Files, b.Files)
}

// Caller is the one namespace owner. Existing manual complete GC is adopted
// by exact target identity, not replayed. Unknown intents require separate
// unmounted GET recovery/resume; this worker never retries or reconciles POST.
func (w *completionCleanupWorker) process(parent context.Context, n *namespace, q *completionQueue, allowed completionGCPlan) (err error) {
	timeout := w.cfg.Policy.attemptTimeout()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var deleteWindow *cleanupPhaseWindow
	if w.cfg.Policy.largeOwned() {
		deleteWindow = &cleanupPhaseWindow{parent: parent, timeout: timeout}
	}
	stage := "guard"
	defer func() {
		if err != nil {
			err = &cleanupStageError{stage, err}
		}
	}()
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, n.scope, w.cfg.Journal) }
	// Complete/recovered transactions retain the existing locked path. For a
	// new job only, perform the independent network preflight on a detached
	// observation before acquiring the long-lived transaction admission.
	var observed *completionGCPlan
	var existing bool
	stage = "fence"
	err = q.locked(ctx, func() error {
		txs, e := q.gcReceiptsLocked()
		if e != nil {
			return e
		}
		for _, tx := range txs {
			if tx.Plan.InfoHash == allowed.InfoHash {
				existing = true
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !existing {
		stage = "review"
		workers := 1
		if w.cfg.Policy.largeOwned() {
			// Keep one network permit available to mounted readers/writers
			// whenever possible, within the existing source proof RAM limit.
			workers = max(1, min(n.gcReviewWorkers(), n.networkBudget.Stats().Limit-1))
		}
		verify := func(c context.Context, p *completionGCPlan) error {
			if err := w.checkInitialExecutionBudget(*p, 2); err != nil {
				return err
			}
			if !w.cfg.Policy.owned() {
				return nil
			}
			e := w.ownedSources(c, p, true, workers)
			if errors.Is(e, errCleanupNotOwned) && allowed.SourceObjects > 0 {
				return chunkfs.ErrPending
			}
			if e != nil {
				return e
			}
			return w.checkInitialExecutionBudget(*p, 2)
		}
		p, e := planCompletionGCOptimisticChecked(ctx, n, q, allowed.InfoHash, w.proof, check, workers, verify)
		if e != nil {
			return e
		}
		observed = &p
		if w.cfg.Policy.owned() && allowed.SourceObjects == 0 {
			allowed = p
		}
	}
	n.ioMu.Lock()
	locked := true
	defer func() {
		if locked {
			n.ioMu.Unlock()
		}
	}()
	if err = n.completionGuard(); err != nil {
		return err
	}
	if n.dir != allowed.State || n.scope != allowed.Scope || n.backend != allowed.Backend || n.completionQueueID != allowed.QueueID || q.dir != allowed.Queue {
		return errNSInvalid
	}
	var event completionCleanupEvent
	var eventSHA string
	var prior *completionGCTx
	stage = "event"
	err = q.locked(ctx, func() error {
		j, e := q.readJob(allowed.InfoHash)
		if e != nil {
			return e
		}
		want, e := q.cleanupEventLocked(j)
		if e != nil {
			return e
		}
		event, e = readCleanupEvent(filepath.Join(q.dir, cleanupEventName(allowed.InfoHash)))
		if e != nil || event != want {
			return errNSInvalid
		}
		eventSHA, e = reviewDigest(event)
		if e != nil {
			return e
		}
		txs, e := q.gcReceiptsLocked()
		if e != nil {
			return e
		}
		for _, tx := range txs {
			if tx.Plan.InfoHash != allowed.InfoHash {
				continue
			}
			if prior != nil || !cleanupSameTargets(tx.Plan, allowed) || tx.Phase != "complete" && (!w.cfg.ResumeRecovered || !cleanupTxRecovered(tx)) {
				return chunkfs.ErrPending
			}
			if tx.Phase != "complete" && (tx.Scoped != nil) != w.cfg.Policy.scoped() {
				return chunkfs.ErrPending
			}
			copy := tx
			prior = &copy
		}
		var intent completionCleanupResult
		e = completionRead(filepath.Join(q.dir, cleanupIntentName(allowed.InfoHash)), &intent)
		if e == nil {
			if prior == nil || intent.Version != 1 || intent.EventSHA256 != eventSHA || !validGCSHA(intent.PolicySHA256) || intent.GCPlanSHA256 != prior.PlanSHA256 || intent.Phase != "admitted" {
				return chunkfs.ErrPending
			}
			if prior.Phase != "complete" && intent.PolicySHA256 != w.cfg.SHA256 {
				return chunkfs.ErrPending
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		} else if prior != nil && prior.Phase != "complete" {
			return chunkfs.ErrPending
		}
		var receipt completionCleanupResult
		e = completionRead(filepath.Join(q.dir, cleanupResultName(allowed.InfoHash)), &receipt)
		if e == nil {
			if receipt.Version != 1 || receipt.EventSHA256 != eventSHA || !validGCSHA(receipt.PolicySHA256) || prior == nil || prior.Phase != "complete" || receipt.GCPlanSHA256 != prior.PlanSHA256 || receipt.Phase != "soft-delete-complete" {
				return errNSInvalid
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		return nil
	})
	if err != nil {
		return err
	}
	stage = "fence"
	resume := prior != nil && prior.Phase != "complete"
	// Only the separately GET-recovered, exact-policy transaction may own its
	// fence. A pending source intent, other tx or purge quarantine still blocks.
	if resume {
		if err = q.locked(ctx, q.checkPurgeFenceLocked); err == nil {
			err = q.ownGCFence(ctx, prior.PlanSHA256)
		}
	} else {
		err = q.gcFence(ctx)
	}
	if err != nil {
		return err
	}
	defer func() {
		guardCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err != nil && !w.cfg.Policy.scoped() && q.gcFence(guardCtx) != nil {
			// Preserve the transaction's whole-namespace snapshot on a live
			// mount too. Final reads remain possible; reject later mutations.
			n.mu.Lock()
			n.poison = true
			n.mu.Unlock()
		}
	}()
	selected := allowed
	sha := ""
	if prior != nil {
		selected, sha = prior.Plan, prior.PlanSHA256
	} else {
		stage = "review"
		// Reacquiring admission must not silently reuse an outdated snapshot.
		// This check and the executor's pre-admission callback do no cloud IO;
		// its independent post-intent proofs remain unchanged and locked.
		if observed == nil {
			return chunkfs.ErrPending
		}
		selected = *observed
		err = validateCompletionGCObservationAdmitted(ctx, n, q, selected, check, q.gcFence)
		if err != nil {
			return err
		}
		if !cleanupSameTargets(selected, allowed) {
			stage = "targets"
			return chunkfs.ErrBusy
		}
		if err = w.checkInitialExecutionBudget(selected, 1); err != nil {
			return err
		}
		sha, err = gcPlanSHA(selected)
		if err != nil {
			return err
		}
	}
	if w.cfg.Policy.owned() {
		if err = w.ownedSources(ctx, &selected, false, 1); err != nil {
			return err
		}
		if err = w.admitOwned(ctx, n, q, selected, eventSHA); err != nil {
			return err
		}
	}
	stage = "execute"
	err = executeCompletionGCMode(ctx, n, q, selected, sha, w.cfg.Journal, w.proof, check, resume, false, func(ctx context.Context) (completionGCPlan, error) {
		return selected, validateCompletionGCObservationAdmitted(ctx, n, q, selected, check, q.gcFence)
	}, func(tx *completionGCTx) error {
		intent := completionCleanupResult{1, eventSHA, w.cfg.SHA256, tx.PlanSHA256, "admitted"}
		return q.locked(ctx, func() error {
			if w.cfg.Policy.owned() {
				if tx.OwnedPolicySHA256 != "" && tx.OwnedPolicySHA256 != w.cfg.SHA256 {
					return chunkfs.ErrPending
				}
				tx.OwnedPolicySHA256 = w.cfg.SHA256
				if !tx.valid() {
					return errNSInvalid
				}
				if e := q.save(gcTxName(tx.PlanSHA256), tx, false); e != nil {
					return e
				}
			}
			var old completionCleanupResult
			e := completionRead(filepath.Join(q.dir, cleanupIntentName(allowed.InfoHash)), &old)
			if e == nil {
				if old != intent {
					return chunkfs.ErrPending
				}
				return syncCompletionDir(q.dir)
			}
			if !errors.Is(e, os.ErrNotExist) {
				return e
			}
			return q.save(cleanupIntentName(allowed.InfoHash), intent, true)
		})
	}, w.cfg.Policy.scoped(), func(tx *completionGCTx) error {
		if tx.Scoped != nil {
			// Selected durable seals and per-VolumeID reference ownership
			// have just been validated. Recovery uses that explicit scope,
			// so unrelated namespace changes cannot invalidate its receipt.
			n.ioMu.Unlock()
			locked = false
		}
		return nil
	}, 0, deleteWindow)
	if err != nil {
		return err
	}
	result := completionCleanupResult{1, eventSHA, w.cfg.SHA256, sha, "soft-delete-complete"}
	stage = "result"
	if deleteWindow != nil {
		// The initial proof deadline can elapse during successful deletion.
		// Persist the local result under a fresh bound on the same owner.
		resultCtx, stop := context.WithTimeout(parent, 5*time.Second)
		defer stop()
		ctx = resultCtx
	}
	return q.locked(ctx, func() error {
		file := filepath.Join(q.dir, cleanupResultName(allowed.InfoHash))
		var old completionCleanupResult
		e := completionRead(file, &old)
		if e == nil {
			if old.EventSHA256 != eventSHA || old.GCPlanSHA256 != sha || old.Version != 1 || old.Phase != "soft-delete-complete" || !validGCSHA(old.PolicySHA256) {
				return errNSInvalid
			}
			return syncCompletionDir(q.dir)
		}
		if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		return q.save(cleanupResultName(allowed.InfoHash), result, true)
	})
}

func cleanupTxRecovered(tx completionGCTx) bool {
	if tx.Phase != "recovered" || !tx.valid() {
		return false
	}
	for _, state := range tx.Attempts {
		if state != "confirmed" {
			return false
		}
	}
	return true
}

// Finish only one explicitly recovered matching transaction before exposing
// a new kernel mount. Inspect the entire local unfinished set first; a second
// or foreign transaction/marker blocks before any source POST can be sent.
func (w *completionCleanupWorker) resumeStartup(ctx context.Context, n *namespace, q *completionQueue) error {
	if w == nil || !w.cfg.ResumeRecovered {
		return q.gcFence(ctx)
	}
	if w.cfg.Policy.owned() {
		if err := w.prepareOwned(ctx, n, q); err != nil {
			return err
		}
	}
	var pending *completionGCTx
	var allowed completionGCPlan
	err := q.locked(ctx, func() error {
		if err := q.checkPurgeFenceLocked(); err != nil {
			return err
		}
		txs, err := q.gcReceiptsLocked()
		if err != nil {
			return err
		}
		for _, tx := range txs {
			if tx.Phase == "complete" {
				continue
			}
			if pending != nil || !cleanupTxRecovered(tx) {
				return chunkfs.ErrPending
			}
			found := false
			plans := w.cfg.Policy.Plans
			if w.cfg.Policy.owned() {
				ledger, e := q.readOwnedLedgerLocked()
				if e != nil {
					return e
				}
				plans = nil
				for _, a := range ledger.Admissions {
					plans = append(plans, a.Plan)
				}
			}
			for _, p := range plans {
				if cleanupSameTargets(p, tx.Plan) {
					allowed = p
					found = true
					break
				}
			}
			if !found {
				return chunkfs.ErrPending
			}
			copy := tx
			pending = &copy
		}
		if pending == nil {
			return q.checkSourceGCFenceLocked()
		}
		var fence completionGCFence
		err = completionRead(filepath.Join(q.dir, "gc-active.json"), &fence)
		if err == nil && (fence.Version != 1 || fence.PlanSHA256 != pending.PlanSHA256) {
			return chunkfs.ErrPending
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	})
	if err != nil || pending == nil {
		return err
	}
	if err = w.process(ctx, n, q, allowed); err != nil {
		return err
	}
	w.done[allowed.InfoHash] = true
	w.completed.Add(1)
	log.Printf("CHUNKFS_COMPLETION_CLEANUP_RECOVERED_STARTUP_COMPLETE files=%d source_objects=%d", len(allowed.Files), allowed.SourceObjects)
	return q.gcFence(ctx)
}

func (w *completionCleanupWorker) ready(ctx context.Context, n *namespace, q *completionQueue) error {
	if w == nil || w.stopped.Load() {
		return nil
	}
	plans := w.cfg.Policy.Plans
	if w.cfg.Policy.owned() {
		var err error
		plans, err = w.ownedCandidates(ctx, n, q)
		if err != nil {
			w.stopped.Store(true)
			return err
		}
	}
	for _, p := range plans {
		if w.done[p.InfoHash] {
			continue
		}
		if time.Now().Before(w.reviews[p.InfoHash].after) {
			continue
		}
		_, err := os.Lstat(filepath.Join(q.dir, cleanupEventName(p.InfoHash)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			w.stopped.Store(true)
			return err
		}
		err = w.process(ctx, n, q, p)
		if errors.Is(err, errCleanupNotOwned) {
			w.done[p.InfoHash] = true
			continue
		}
		if errors.Is(err, errCleanupTransferBudget) {
			w.done[p.InfoHash] = true
			log.Print("CHUNKFS_COMPLETION_CLEANUP_TRANSFER_BUDGET_DEFERRED")
			continue
		}
		if errors.Is(err, errCleanupOwnedLimit) {
			if !w.limited[p.InfoHash] {
				if w.limited == nil {
					w.limited = map[string]bool{}
				}
				w.limited[p.InfoHash] = true
				var limit *cleanupOwnedCapacityError
				if errors.As(err, &limit) {
					log.Printf("CHUNKFS_COMPLETION_CLEANUP_LIMIT_REACHED required_jobs=%d max_jobs=%d required_source_objects=%d max_source_objects=%d required_source_bytes=%d max_source_bytes=%d", limit.jobs, limit.maxJobs, limit.objects, limit.maxObjects, limit.bytes, limit.maxBytes)
				} else {
					log.Print("CHUNKFS_COMPLETION_CLEANUP_LIMIT_REACHED")
				}
			}
			continue
		}
		if errors.Is(err, errCleanupReviewChanged) {
			// No durable tx was admitted. Back off this job (1s..1m) to
			// bound wasted proof traffic during a busy download, without
			// making later jobs wait through a sleep in the owner loop.
			if w.reviews == nil {
				w.reviews = map[string]cleanupReviewRetry{}
			}
			delay := w.reviews[p.InfoHash].delay * 2
			if delay < time.Second {
				delay = time.Second
			}
			if delay > time.Minute {
				delay = time.Minute
			}
			w.reviews[p.InfoHash] = cleanupReviewRetry{after: time.Now().Add(delay), delay: delay}
			return nil
		}
		if err != nil {
			w.stopped.Store(true)
			return err
		}
		if w.cfg.Policy.owned() {
			err = q.locked(ctx, func() error {
				l, e := q.readOwnedLedgerLocked()
				if e != nil {
					return e
				}
				for _, a := range l.Admissions {
					if a.Plan.InfoHash == p.InfoHash {
						p = a.Plan
						return nil
					}
				}
				return errNSInvalid
			})
			if err != nil {
				w.stopped.Store(true)
				return err
			}
		}
		w.done[p.InfoHash] = true
		delete(w.limited, p.InfoHash)
		delete(w.reviews, p.InfoHash)
		w.completed.Add(1)
		log.Printf("CHUNKFS_COMPLETION_CLEANUP_SOFT_DELETE_COMPLETE files=%d source_objects=%d", len(p.Files), p.SourceObjects)
	}
	return nil
}
