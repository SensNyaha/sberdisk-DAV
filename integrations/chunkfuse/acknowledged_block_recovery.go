//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const recoverAcknowledgedBlock = "recover-acknowledged-block"

type acknowledgedBlockReview struct {
	Index, ProviderID    int64
	MarkerSHA, LedgerSHA string
}

func runAcknowledgedBlockRecovery(ctx context.Context, cfg liveConfig, queue, file string, stage int64, review acknowledgedBlockReview) error {
	if review.Index < 0 || review.ProviderID <= 0 || !validGCSHA(review.MarkerSHA) || !validGCSHA(review.LedgerSHA) ||
		containedPath(cfg.JournalDir, queue) || containedPath(queue, cfg.JournalDir) || containedPath(cfg.TokenFile, queue) {
		return errNSInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return withRotationLocks(ctx, cfg.State, queue, cfg.SandboxRoot, func(q *completionQueue, ledger *chunkfs.TransferLedger) error {
		var tree nsDisk
		if err := completionRead(filepath.Join(cfg.State, "tree.json"), &tree); err != nil || !validCompletionDisk(tree) ||
			tree.Backend != "sberdisk" || tree.Scope != cfg.SandboxRoot || tree.CompletionQueue != queue {
			return errNSInvalid
		}
		cfg.Publication = tree.Version == 3
		if err := validateLiveConfig(cfg); err != nil {
			return err
		}
		queueID, err := q.identityLocked(false)
		if err != nil || queueID != tree.CompletionQueueID {
			return errNSCompletionRequired
		}
		if err := q.checkGCFenceLocked(); err != nil {
			return err
		}
		id, err := pendingRotationNode(tree, file)
		if err != nil {
			return err
		}
		volumeDir := filepath.Join(cfg.State, "volumes", id)
		lock, err := os.Lstat(filepath.Join(volumeDir, ".volume-lock"))
		if privateDir(filepath.Dir(volumeDir)) != nil || privateDir(volumeDir) != nil || privateDir(filepath.Join(volumeDir, "stage")) != nil ||
			err != nil || !lock.Mode().IsRegular() || lock.Mode().Perm()&0077 != 0 {
			return errNSInvalid
		}
		client, err := sdk.NewReadOnly(privateJSONCredentials{path: cfg.TokenFile})
		if err != nil {
			return err
		}
		var store chunkfs.Store = noCloudRotationStore{}
		if cfg.Publication {
			store, err = chunkfs.NewSberDiskPublicationAdapter(client, nil, cfg.SandboxRoot, cfg.JournalDir, cfg.BlockBytes, cfg.MaxFinalBytes)
			if err != nil {
				return err
			}
		}
		volume, err := chunkfs.OpenExisting(chunkfs.Options{Dir: volumeDir, BlockBytes: cfg.BlockBytes,
			MaxStageBytes: stage, MaxSizeBytes: cfg.MaxFinalBytes, Store: store})
		if err != nil {
			return err
		}
		defer volume.Close()
		ref, err := volume.CommittedBlock(review.Index)
		if err != nil {
			return err
		}
		full := cfg.SandboxRoot + "/" + ref.Key
		pending, err := sdk.ReadSandboxPendingUpload(cfg.SandboxRoot, cfg.JournalDir, full)
		if err != nil || pending.Version != sdk.PendingUploadPrehashedVersion || !pending.MultipartAcknowledged ||
			pending.ExpectedSize != cfg.BlockBytes || pending.SourceSHA256 != ref.SHA256 {
			return chunkfs.ErrPending
		}
		sha, err := rotationFileSHA(filepath.Join(cfg.JournalDir, pending.PathDigest+".pending"))
		if err != nil || sha != review.MarkerSHA {
			return chunkfs.ErrPending
		}
		if err := validateCloudDNS(ctx); err != nil {
			return err
		}
		stats := ledger.Stats()
		// One logical whole-object verification, including its identity GETs.
		// Reserve the extra byte used to detect an overlong provider body.
		if err := ledger.CarryForwardSpend(ctx, review.LedgerSHA, stats.ReservedBytes+cfg.BlockBytes+1, stats.AttemptedOps+1); err != nil {
			return err
		}
		if _, err := client.RecoverAcknowledgedSandboxUpload(ctx, cfg.SandboxRoot, cfg.JournalDir, full, pending, review.ProviderID); err != nil {
			return err
		}
		fmt.Printf("CHUNKFS_ACKNOWLEDGED_BLOCK_RECOVERED index=%d bytes=%d payload_reserved=%d\n", review.Index, cfg.BlockBytes, ledger.Stats().ReservedBytes)
		return nil
	})
}
