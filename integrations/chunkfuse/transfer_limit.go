//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

const (
	increaseTransferLimitAction        = "increase-transfer-limit"
	reserveReadbackBudgetAction        = "reserve-readback-budget"
	readbackOperations          uint64 = 3 // Two identity listings and one bounded copy.
)

func increaseTransferLimit(ctx context.Context, state, queue, scope, ledgerSHA string, maximum, maxFile int64) (chunkfs.TransferBudgetStats, chunkfs.TransferBudgetStats, error) {
	if maximum < 4096 || maximum > chunkfs.LiveTransferBudgetLimit(maxFile) {
		return chunkfs.TransferBudgetStats{}, chunkfs.TransferBudgetStats{}, errNSInvalid
	}
	return reviewTransferLedger(ctx, state, queue, scope, ledgerSHA, maxFile, func(_ *completionQueue, ledger *chunkfs.TransferLedger, _ chunkfs.TransferBudgetStats) error {
		return ledger.IncreaseLimit(ctx, ledgerSHA, maximum)
	})
}

// Reserve only a bounded external read; this is conservative local accounting,
// not evidence of a provider call or authorization to mutate cloud data.
func reserveReadbackBudget(ctx context.Context, state, queue, scope, ledgerSHA string, fileBytes, maxFile int64) (chunkfs.TransferBudgetStats, chunkfs.TransferBudgetStats, error) {
	if fileBytes <= 0 || fileBytes > maxFile || maxFile > chunkfs.MaxLivePublicationBytes {
		return chunkfs.TransferBudgetStats{}, chunkfs.TransferBudgetStats{}, errNSInvalid
	}
	return reviewTransferLedger(ctx, state, queue, scope, ledgerSHA, maxFile, func(q *completionQueue, ledger *chunkfs.TransferLedger, before chunkfs.TransferBudgetStats) error {
		if err := q.checkGCFenceLocked(); err != nil {
			return err
		}
		payload := fileBytes + 1
		if before.RemainingBytes < payload || before.AttemptedOps > chunkfs.MaxLiveTransferOps-readbackOperations {
			return chunkfs.ErrBudget
		}
		return ledger.CarryForwardSpend(ctx, ledgerSHA, before.ReservedBytes+payload, before.AttemptedOps+readbackOperations)
	})
}

func reviewTransferLedger(ctx context.Context, state, queue, scope, ledgerSHA string, maxFile int64, apply func(*completionQueue, *chunkfs.TransferLedger, chunkfs.TransferBudgetStats) error) (chunkfs.TransferBudgetStats, chunkfs.TransferBudgetStats, error) {
	var before, after chunkfs.TransferBudgetStats
	if ctx == nil || !validGCSHA(ledgerSHA) || !filepath.IsAbs(state) || filepath.Clean(state) != state ||
		!filepath.IsAbs(queue) || filepath.Clean(queue) != queue || validateLiveSandboxRoot(scope) != nil ||
		maxFile < 4096 || maxFile > chunkfs.MaxLivePublicationBytes {
		return before, after, errNSInvalid
	}
	// An operator review may not create a replacement lock in a missing or
	// unrelated queue. The original owner already installed this file.
	info, err := os.Lstat(filepath.Join(queue, ".completion-lock"))
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return before, after, errNSCompletionRequired
	}
	err = withNamespaceLedgerLocks(ctx, state, queue, scope, maxFile, func(q *completionQueue, ledger *chunkfs.TransferLedger) error {
		var tree nsDisk
		if err := completionRead(filepath.Join(state, "tree.json"), &tree); err != nil {
			return err
		}
		if !validCompletionDisk(tree) || tree.Backend != "sberdisk" || tree.Scope != scope || tree.CompletionQueue != queue ||
			tree.CompletionQueueID == "" || tree.Version != 3 && maxFile > chunkfs.DefaultLiveObjectMax {
			return errNSCompletionRequired
		}
		id, err := q.identityLocked(false)
		if err != nil || id != tree.CompletionQueueID {
			return errNSCompletionRequired
		}
		var binding completionBinding
		if err := completionRead(filepath.Join(queue, "binding.json"), &binding); err != nil {
			return err
		}
		if binding.Version != 1 && binding.Version != completionBindingVersion || !validPublicationBindingFields(binding) ||
			binding.State != state || binding.Backend != tree.Backend ||
			binding.Scope != scope || binding.PublicationPrefix != tree.PublicationPrefix {
			return errNSCompletionRequired
		}
		if err := q.checkPolicyRotationFenceLocked(); err != nil {
			return err
		}
		before = ledger.Stats()
		if err := apply(q, ledger, before); err != nil {
			return err
		}
		after = ledger.Stats()
		return nil
	})
	return before, after, err
}
