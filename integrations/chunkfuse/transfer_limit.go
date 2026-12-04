//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"

	"example.com/go-sberdisk/pkg/chunkfs"
)

const increaseTransferLimitAction = "increase-transfer-limit"

func increaseTransferLimit(ctx context.Context, state, queue, scope, ledgerSHA string, maximum, maxFile int64) (chunkfs.TransferBudgetStats, chunkfs.TransferBudgetStats, error) {
	var before, after chunkfs.TransferBudgetStats
	if !validGCSHA(ledgerSHA) || !filepath.IsAbs(state) || filepath.Clean(state) != state ||
		!filepath.IsAbs(queue) || filepath.Clean(queue) != queue || validateLiveSandboxRoot(scope) != nil ||
		maxFile < 4096 || maxFile > chunkfs.MaxLivePublicationBytes || maximum < 4096 || maximum > chunkfs.LiveTransferBudgetLimit(maxFile) {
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
		if err := ledger.IncreaseLimit(ctx, ledgerSHA, maximum); err != nil {
			return err
		}
		after = ledger.Stats()
		return nil
	})
	return before, after, err
}
