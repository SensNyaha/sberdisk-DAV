//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"reflect"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func verifyPurgeFinals(ctx context.Context, n *namespace, p completionPurgePlan, proof chunkfs.Store) error {
	if n.dir != p.State || n.scope != p.Scope || n.backend != p.Backend || n.completionQueueID != p.QueueID {
		return errNSInvalid
	}
	for _, c := range p.Contexts {
		for _, file := range c.Files {
			v, id, err := n.completionVolume(file.File)
			if err != nil || id != file.ID {
				return errNSInvalid
			}
			r, err := v.InspectReferences()
			if err != nil {
				return err
			}
			if r.Final == nil || !r.Final.GCDone || !r.Final.Pruning || len(r.References) != 0 || r.Pending != nil || r.DirtyBytes != 0 || r.Final.GCKey != "" || r.Final.Key != file.Final.Key || r.Final.SHA256 != file.Final.SHA256 || r.Final.Size != file.Final.Identity.Size {
				return chunkfs.ErrPending
			}
		}
		if err := verifyGCExecutionObjects(ctx, n, &completionGCTx{Plan: c}, proof, false); err != nil {
			return err
		}
	}
	return nil
}
func validatePurgeStates(tx *completionPurgeTx, states map[string]sdk.PurgeObservation, allowRetainUnsent bool) error {
	for _, source := range tx.Plan.Sources {
		obs, ok := states[source.Key]
		if !ok || obs.ExpectedStillActive {
			return chunkfs.ErrPending
		}
		switch tx.Attempts[source.Key] {
		case "":
			if !chunkfs.UntouchedOwnedPurge(obs) {
				return chunkfs.ErrPending
			}
		case "intent":
			if !obs.AttemptRecorded && !obs.PendingRecorded && !(allowRetainUnsent && chunkfs.UntouchedOwnedPurge(obs)) {
				return chunkfs.ErrPending
			}
		case "confirmed":
			if !chunkfs.ConfirmedOwnedPurge(obs) {
				return chunkfs.ErrPending
			}
		case "retained":
			if !chunkfs.UntouchedOwnedPurge(obs) {
				return chunkfs.ErrPending
			}
		default:
			return errNSInvalid
		}
	}
	return nil
}
func finishPurgeTx(ctx context.Context, n *namespace, q *completionQueue, tx *completionPurgeTx, proof chunkfs.Store, store chunkfs.OwnedPurgeStore) error {
	if err := verifyPurgeFinals(ctx, n, tx.Plan, proof); err != nil {
		return &cleanupStageError{"result", err}
	}
	if tx.Phase != "complete" {
		quotaCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		quota, err := store.ReadQuota(quotaCtx)
		cancel()
		// Deletion receipts and quota are distinct evidence. A failed
		// or inconsistent observation cannot establish returned capacity,
		// but must not cause another permanent-delete request.
		tx.QuotaAfter, tx.QuotaObserved = chunkfs.QuotaSnapshot{}, false
		if err == nil && quota.Valid() {
			tx.QuotaAfter, tx.QuotaObserved = quota, true
		}
		tx.Phase = "complete"
		if err = q.savePurgeTx(ctx, tx); err != nil {
			return err
		}
	}
	return q.clearPurgeFence(ctx, tx.PlanSHA256)
}

// The namespace remains unmounted and exclusively owned. Existing intents
// require separate GET-only recovery; resume dispatches untouched IDs only.
func executeCompletionPurge(ctx context.Context, n *namespace, q *completionQueue, p completionPurgePlan, sha, journal string, proof chunkfs.Store, resume, recoverOnly bool) (err error) {
	return executeCompletionPurgeMode(ctx, n, q, p, sha, journal, proof, resume, recoverOnly, nil, 0)
}

type ownerPurgeHooks struct {
	Scope         *ownerPurgeScope
	Review        func(context.Context) (completionPurgePlan, error)
	AdmissionHeld func() bool
	Admitted      func() error
	Window        *cleanupPhaseWindow
}

var errPurgeEffectWindow = errors.New("permanent purge window has insufficient time for another source")

func logLargePurgePhase(phase string, plan completionPurgePlan) {
	log.Printf("CHUNKFS_PURGE_PROGRESS phase=%s source_objects=%d source_bytes=%d final_bytes=%d",
		phase, plan.SourceObjects, plan.SourceBytes, plan.FinalBytes)
}

func executeCompletionPurgeMode(ctx context.Context, n *namespace, q *completionQueue, p completionPurgePlan, sha, journal string, proof chunkfs.Store, resume, recoverOnly bool, hooks *ownerPurgeHooks, maxSources int) (err error) {
	if !p.valid() {
		return errNSInvalid
	}
	if maxSources < 0 || maxSources > maxCleanupPassSources || maxSources > 0 && (recoverOnly || hooks != nil) {
		return errNSInvalid
	}
	if s, e := purgePlanSHA(p); e != nil || s != sha {
		return errNSInvalid
	}
	store, ok := proof.(chunkfs.OwnedPurgeStore)
	if !ok {
		return chunkfs.ErrInvalid
	}
	tx, err := q.readPurgeTx(sha)
	preparedNow := false
	if errors.Is(err, os.ErrNotExist) {
		if resume || recoverOnly {
			return errNSInvalid
		}
		var fresh completionPurgePlan
		var e error
		if hooks != nil {
			fresh, e = hooks.Review(ctx)
		} else {
			fresh, e = planCompletionPurge(ctx, n, q, proof, journal)
		}
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(normalizePurgePlan(fresh, ""), normalizePurgePlan(p, "")) {
			return chunkfs.ErrBusy
		}
		var scope *ownerPurgeScope
		if hooks != nil {
			scope = hooks.Scope
		}
		tx, err = q.beginPurgeTxMode(ctx, p, sha, fresh.Quota, scope, maxSources)
		if err != nil {
			return err
		}
		preparedNow = true
	} else if err != nil {
		return err
	} else if tx.Phase != "complete" && !resume && !recoverOnly {
		return chunkfs.ErrPending
	}
	if tx.Scoped != nil && maxSources > 0 || hooks != nil && tx.MaxSourcesPerPass > 0 {
		return errNSInvalid
	}
	maxSources, err = effectiveCleanupPassLimit(tx.MaxSourcesPerPass, maxSources)
	if err != nil {
		return err
	}
	if tx.MaxSourcesPerPass == 0 {
		tx.MaxSourcesPerPass = maxSources
	}
	if err = q.ownPurgeFence(ctx, sha); err != nil {
		return err
	}
	defer func() {
		if err != nil && tx.Phase != "complete" {
			tx.Phase = "blocked"
			saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = q.savePurgeTx(saveCtx, &tx)
		}
	}()
	validate := func() error {
		if tx.Scoped == nil {
			return validatePurgeFrames(ctx, n, q, p, tx.ExecutionQueueSHA256)
		}
		if hooks == nil || !hooks.AdmissionHeld() {
			n.ioMu.Lock()
			defer n.ioMu.Unlock()
		}
		return validateOwnerPurgeProgressAdmitted(ctx, n, q, &tx, journal)
	}
	if tx.Scoped != nil {
		if err = validate(); err != nil {
			return err
		}
	}
	var window *cleanupPhaseWindow
	if !recoverOnly && tx.Scoped != nil && tx.Phase != "complete" && hooks != nil && hooks.Window != nil {
		window = hooks.Window
		logLargePurgePhase("verification", p)
	}
	workers := 1
	if hooks == nil {
		workers = n.gcReviewWorkers()
	}
	states, err := collectPurgeStates(ctx, p, store, journal, workers, tx.Attempts)
	if err != nil {
		return err
	}
	if err = validatePurgeStates(&tx, states, recoverOnly); err != nil {
		return err
	}
	check := purgeJournalCheck(p, journal, tx.Attempts, states)
	if err = check(ctx); err != nil {
		return err
	}
	if tx.Phase == "complete" {
		return finishPurgeTx(ctx, n, q, &tx, proof, store)
	}
	// Fresh whole-list final/dependency checks also apply after restart.
	if !preparedNow && tx.Scoped == nil {
		fresh, e := reviewCompletionPurge(ctx, n, q, proof, check, sha)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(normalizePurgePlan(fresh, tx.ExecutionQueueSHA256), normalizePurgePlan(p, tx.ExecutionQueueSHA256)) {
			return chunkfs.ErrBusy
		}
	}
	if err = validate(); err != nil {
		return err
	}
	if hooks != nil {
		if err = hooks.Admitted(); err != nil {
			return err
		}
	}
	if tx.Scoped != nil {
		if err = verifyPurgeFinals(ctx, n, p, proof); err != nil {
			return err
		}
	}
	if !recoverOnly {
		for _, state := range tx.Attempts {
			if state == "intent" {
				return chunkfs.ErrPending
			}
		}
	}
	var stopBefore time.Time
	if window != nil {
		if err = ctx.Err(); err != nil {
			return err
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(window.parent, window.timeout)
		defer cancel()
		deadline, _ := ctx.Deadline()
		stopBefore = deadline.Add(-cleanupEffectHeadroom)
	}
	tx.Phase = "executing"
	if err = q.savePurgeTx(ctx, &tx); err != nil {
		return err
	}
	initialAttempts := len(tx.Attempts)
	initialConfirmed := 0
	for _, state := range tx.Attempts {
		if state == "confirmed" {
			initialConfirmed++
		}
	}
	if window != nil {
		logLargePurgePhase("executing", p)
	}
	for _, source := range p.Sources {
		if err = ctx.Err(); err != nil {
			return err
		}
		state := tx.Attempts[source.Key]
		if state == "confirmed" || state == "retained" {
			continue
		}
		if recoverOnly {
			if state == "" {
				continue
			}
			if state == "intent" && !states[source.Key].AttemptRecorded && !states[source.Key].PendingRecorded && chunkfs.UntouchedOwnedPurge(states[source.Key]) {
				// The exact original ID is still in Trash and the SDK has no
				// attempt or pending receipt. Retain it in this transaction;
				// this observation must never trigger another POST.
				tx.Attempts[source.Key] = "retained"
				if err = q.savePurgeTx(ctx, &tx); err != nil {
					return err
				}
				continue
			}
			var obs sdk.PurgeObservation
			obs, err = store.RecoverOwnedPurge(ctx, source.Key, source.Identity, journal)
			if err != nil {
				return err
			}
			if !chunkfs.ConfirmedOwnedPurge(obs) {
				return chunkfs.ErrPending
			}
		} else {
			if maxSources > 0 && len(tx.Attempts)-initialAttempts == maxSources {
				break
			}
			if err = checkPurgeJournal(ctx, p.Scope, journal, nil); err != nil {
				return err
			}
			if err = validate(); err != nil {
				return err
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			if !stopBefore.IsZero() && !time.Now().Before(stopBefore) {
				return &cleanupStageError{"execute", errPurgeEffectWindow}
			}
			tx.Attempts[source.Key] = "intent"
			if err = q.savePurgeTx(ctx, &tx); err != nil {
				return err
			}
			if err = chunkfs.PurgeAndConfirmOwned(ctx, store, source.Key, source.Identity, journal); err != nil {
				return &cleanupStageError{"execute", err}
			}
		}
		tx.Attempts[source.Key] = "confirmed"
		if err = q.savePurgeTx(ctx, &tx); err != nil {
			return err
		}
		if window != nil {
			// Existing attempts were all confirmed before entering the effects
			// window. The current effect now has a durable confirmation too.
			confirmed := 0
			retained := 0
			for _, state := range tx.Attempts {
				switch state {
				case "confirmed":
					confirmed++
				case "retained":
					retained++
				}
			}
			if confirmed == initialConfirmed+1 || confirmed%32 == 0 || len(tx.Attempts) == p.SourceObjects {
				log.Printf("CHUNKFS_PURGE_PROGRESS phase=confirmed confirmed_objects=%d retained_objects=%d source_objects=%d",
					confirmed, retained, p.SourceObjects)
			}
		}
	}
	complete := len(tx.Attempts) == p.SourceObjects
	for _, state := range tx.Attempts {
		if state != "confirmed" && state != "retained" {
			complete = false
		}
	}
	if complete {
		if window != nil {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(window.parent, window.timeout)
			defer cancel()
			logLargePurgePhase("result", p)
		}
		if err = validate(); err != nil {
			return err
		}
		return finishPurgeTx(ctx, n, q, &tx, proof, store)
	}
	tx.Phase = "paused"
	if recoverOnly {
		tx.Phase = "recovered"
	}
	return q.savePurgeTx(ctx, &tx)
}

// A first pass needs two untouched Trash observations, its exact purge
// and confirmation pairs, and the fresh plan's final proof and quota read.
// A completing pass also needs the final proof and quota read afterward.
func manualPurgeExecutionFits(plan completionPurgePlan, proof chunkfs.Store, ledger *chunkfs.TransferBudget, maxSources int) bool {
	count := plan.SourceObjects
	if maxSources > 0 {
		count = min(count, maxSources)
	}
	proofs := uint64(1)
	if count == plan.SourceObjects {
		proofs++
	}
	stats := ledger.Stats()
	if plan.FinalBytes < 0 || plan.FinalBytes > stats.RemainingBytes/int64(proofs) {
		return false
	}
	observations := plan.SourceObjects
	if batch, ok := proof.(chunkfs.UntouchedPurgeBatchInspector); ok && batch.SupportsUntouchedPurgeBatch() {
		observations = (observations + purgeObservationBatchSize - 1) / purgeObservationBatchSize
	}
	finalOps := uint64(1) // quota snapshot
	for _, frame := range plan.Contexts {
		finalOps += minimumGCProofOps(frame, proof, ledger)
	}
	return 2*uint64(observations+count)+proofs*finalOps <= chunkfs.MaxLiveTransferOps-stats.AttemptedOps
}

func runPurgeAction(ctx context.Context, action, state, queue, mount, journal, output, planFile, sha string, store chunkfs.Store, block, budget, total, max int64, network networkPolicy, maxSources int) error {
	if action == "plan-completion-purge" && (containedPath(output, state) || containedPath(output, queue) || containedPath(output, mount) || containedPath(output, journal)) {
		return errNSInvalid
	}
	var approved completionPurgePlan
	var err error
	if action != "plan-completion-purge" {
		approved, err = readApprovedPurgePlan(planFile, sha)
		if err != nil {
			return err
		}
		if approved.State != state || approved.Queue != queue {
			return errNSInvalid
		}
	}
	n, err := openNamespaceForReview(state, store, block, budget, total, max, true, network)
	if err != nil {
		return err
	}
	defer n.close()
	q, err := openCompletionQueue(queue)
	if err != nil {
		return err
	}
	q.reviewOnly = action == "plan-completion-purge"
	if err = q.prepare(ctx, n, mount); err != nil {
		return err
	}
	proof, err := chunkfs.NewNetworkStore(store, n.networkBudget, block)
	if err != nil {
		return err
	}
	if action == "plan-completion-purge" {
		p, err := planCompletionPurge(ctx, n, q, proof, journal)
		if err != nil {
			return err
		}
		sha, err := writePurgePlan(output, p)
		if err != nil {
			return err
		}
		fmt.Printf("CHUNKFS_PURGE_PLAN_READONLY_PASS source_objects=%d source_bytes=%d final_bytes=%d plan_sha256=%s mutation_authorized=false\n", p.SourceObjects, p.SourceBytes, p.FinalBytes, sha)
		return nil
	}
	if ledger, ok := store.(*chunkfs.TransferBudget); ok && action == "execute-completion-purge" {
		if _, err := q.readPurgeTx(sha); errors.Is(err, os.ErrNotExist) && !manualPurgeExecutionFits(approved, proof, ledger, maxSources) {
			return chunkfs.ErrBudget
		}
	}
	if err = executeCompletionPurgeMode(ctx, n, q, approved, sha, journal, proof, action == "resume-completion-purge", action == "recover-completion-purge", nil, maxSources); err != nil {
		return err
	}
	tx, err := q.readPurgeTx(sha)
	if err != nil {
		return err
	}
	confirmed := 0
	retained := 0
	for _, state := range tx.Attempts {
		switch state {
		case "confirmed":
			confirmed++
		case "retained":
			retained++
		}
	}
	delta := int64(0)
	if tx.QuotaObserved {
		delta = tx.QuotaAfter.AvailableBytes - tx.QuotaBefore.AvailableBytes
	}
	fmt.Printf("CHUNKFS_PURGE_LOCAL_COMMIT phase=%s source_objects=%d confirmed_objects=%d retained_objects=%d complete=%t quota_observed=%t observed_available_delta=%d\n", tx.Phase, approved.SourceObjects, confirmed, retained, tx.Phase == "complete", tx.QuotaObserved, delta)
	return nil
}
