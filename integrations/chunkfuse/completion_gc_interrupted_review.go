//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// This is a separate GET-only gate, NOT GC recovery or execution.
// It does not save transaction/manifest state, release the fence, or call
// DeleteChunkExpected. Never interpret this review as deletion approval.
type interruptedGCReview struct {
	Phase                                 string
	Finals, ActiveSources, TrashedSources int
	ActiveSourceBytes, TrashedSourceBytes int64
}

func reviewInterruptedCompletionGC(ctx context.Context, n *namespace, q *completionQueue, sha, journal string, proof chunkfs.Store, check func(context.Context) error) (interruptedGCReview, error) {
	var report interruptedGCReview
	if ctx == nil || n == nil || q == nil || !validGCSHA(sha) || check == nil {
		return report, errNSInvalid
	}
	if err := check(ctx); err != nil {
		return report, err
	}
	txPath := filepath.Join(q.dir, gcTxName(sha))
	txBefore, err := os.ReadFile(txPath)
	if err != nil {
		return report, err
	}
	fencePath := filepath.Join(q.dir, "gc-active.json")
	fenceBefore, err := os.ReadFile(fencePath)
	if err != nil {
		return report, err
	}
	var fence completionGCFence
	if err = completionRead(fencePath, &fence); err != nil ||
		fence.Version != 1 || fence.PlanSHA256 != sha {
		return report, errNSInvalid
	}
	tx, err := q.readGCTx(sha)
	if err != nil {
		return report, err
	}
	owned := tx.OwnedPolicySHA256 != ""
	if (tx.Phase != "blocked" && tx.Phase != "paused") ||
		tx.PlanSHA256 != sha || tx.MaxSourcesPerPass == 0 && !owned ||
		len(tx.Attempts) == 0 || len(tx.Attempts) >= tx.Plan.SourceObjects {
		return report, chunkfs.ErrPending
	}
	for _, state := range tx.Attempts {
		if state != "confirmed" {
			return report, chunkfs.ErrPending // unknown POST: recover separately
		}
	}
	validate := func() error {
		if owned {
			if err := q.locked(ctx, q.checkOwnedLedgerLocked); err != nil {
				return err
			}
			if err := verifyOwnedGCOrigins(tx, journal); err != nil {
				return err
			}
		}
		_, err := validateGCProgress(ctx, n, q, &tx)
		return err
	}
	manifestPaths := make([]string, 0, len(tx.Plan.Files))
	manifestBefore := make([][]byte, 0, len(tx.Plan.Files))
	for _, file := range tx.Plan.Files {
		path := filepath.Join(n.dir, "volumes", file.ID, "manifest.json")
		raw, e := os.ReadFile(path)
		if e != nil {
			return report, e
		}
		manifestPaths = append(manifestPaths, path)
		manifestBefore = append(manifestBefore, raw)
	}
	// Validate exact durable namespace and queue ownership without changing
	// paused/blocked status. A completed first final is still protected.
	if err = validate(); err != nil {
		return report, err
	}
	// Full independent SHA-256 and exact before/after provider identity for
	// each final and each source not yet soft-deleted.
	if err = verifyGCExecutionObjects(ctx, n, &tx, proof, true); err != nil {
		return report, err
	}
	exact, ok := proof.(chunkfs.ExactGCStore)
	if !ok {
		return report, chunkfs.ErrInvalid
	}
	var confirmed []chunkfs.GCRemovalTarget
	for _, file := range tx.Plan.Files {
		report.Finals++
		for _, source := range file.Sources {
			if tx.Attempts[source.Key] == "" {
				report.ActiveSources++
				report.ActiveSourceBytes += source.Identity.Size
				continue
			}
			confirmed = append(confirmed, chunkfs.GCRemovalTarget{
				Key: source.Key, Identity: source.Identity,
			})
		}
	}
	// A writer-free SberDisk adapter can verify up to 64 original IDs
	// against ONE complete, consistently paginated Trash snapshot. It
	// checks all pre-delete receipts before networking. Never downgrade a
	// failing batch to individual lookups: that could hide a changed listing.
	if capability, supported := proof.(interface{ SupportsGCRemovalBatch() bool }); supported && capability.SupportsGCRemovalBatch() {
		batch, ok := proof.(chunkfs.ExactGCBatchInspector)
		if !ok {
			return interruptedGCReview{}, chunkfs.ErrInvalid
		}
		for start := 0; start < len(confirmed); start += 64 {
			end := min(start+64, len(confirmed))
			results, e := batch.InspectChunkRemovalBatch(ctx, confirmed[start:end], journal)
			if e != nil {
				return interruptedGCReview{}, e
			}
			if len(results) != end-start {
				return interruptedGCReview{}, chunkfs.ErrCorrupt
			}
			for i, removed := range results {
				if !removed {
					return interruptedGCReview{}, chunkfs.ErrPending
				}
				report.TrashedSources++
				report.TrashedSourceBytes += confirmed[start+i].Identity.Size
			}
		}
	} else {
		// Offline/emulated stores retain the legacy exact-ID GET-only path.
		for _, source := range confirmed {
			removed, e := exact.InspectChunkRemoval(ctx, source.Key, source.Identity, journal)
			if e != nil {
				return interruptedGCReview{}, e
			}
			if !removed {
				return interruptedGCReview{}, chunkfs.ErrPending
			}
			report.TrashedSources++
			report.TrashedSourceBytes += source.Identity.Size
		}
	}
	if report.Finals != len(tx.Plan.Files) ||
		report.ActiveSources+report.TrashedSources != tx.Plan.SourceObjects ||
		report.TrashedSources != len(tx.Attempts) {
		return interruptedGCReview{}, errNSInvalid
	}
	// Revalidate the complete queue/namespace dependency graph after every
	// remote GET; job or binding drift must invalidate the observation.
	if err = validate(); err != nil {
		return interruptedGCReview{}, err
	}
	if err = check(ctx); err != nil {
		return interruptedGCReview{}, err
	}
	txAfter, err := os.ReadFile(txPath)
	if err != nil {
		return interruptedGCReview{}, err
	}
	fenceAfter, err := os.ReadFile(fencePath)
	if err != nil {
		return interruptedGCReview{}, err
	}
	if !bytes.Equal(txBefore, txAfter) || !bytes.Equal(fenceBefore, fenceAfter) {
		return interruptedGCReview{}, chunkfs.ErrBusy
	}
	for i, path := range manifestPaths {
		after, e := os.ReadFile(path)
		if e != nil {
			return interruptedGCReview{}, e
		}
		if !bytes.Equal(manifestBefore[i], after) {
			return interruptedGCReview{}, chunkfs.ErrBusy
		}
	}
	report.Phase = tx.Phase
	return report, nil
}

// CLI uses only the original approved plan and a writer-free exact store.
// On a native Docker copy, the cumulative TransferBudget meters the final
// and source GETs; this action never sends a soft-delete or purge POST.
func runGCInterruptedReviewAction(ctx context.Context, state, queue, mount, journal, planFile, sha string, store chunkfs.Store, block, budget, total, max int64, network networkPolicy) error {
	plan, err := readApprovedGCPlan(planFile, sha)
	if err != nil {
		return err
	}
	if plan.State != state || plan.Queue != queue {
		return errNSInvalid
	}
	check := func(ctx context.Context) error {
		if plan.Backend == "sberdisk" {
			return checkGCReviewJournal(ctx, plan.Scope, journal)
		}
		return ctx.Err()
	}
	if err = check(ctx); err != nil {
		return err
	}
	n, err := openNamespaceForReview(state, store, block, budget, total, max, true, network)
	if err != nil {
		return err
	}
	defer n.close()
	q, err := openCompletionQueueForReview(queue)
	if err != nil {
		return err
	}
	if err = q.prepare(ctx, n, mount); err != nil {
		return err
	}
	proof, err := chunkfs.NewNetworkStore(store, n.networkBudget, block)
	if err != nil {
		return err
	}
	result, err := reviewInterruptedCompletionGC(ctx, n, q, sha, journal, proof, check)
	if err != nil {
		return err
	}
	if result.Finals != len(plan.Files) {
		return errors.New("interrupted GC review final count differs")
	}
	fmt.Printf("CHUNKFS_GC_INTERRUPTED_GET_ONLY_PASS phase=%s finals=%d active_sources=%d trashed_sources=%d active_source_bytes=%d trash_source_bytes=%d cloud_mutations=0 resume_authorized=false\n",
		result.Phase, result.Finals, result.ActiveSources, result.TrashedSources,
		result.ActiveSourceBytes, result.TrashedSourceBytes)
	return nil
}
