package chunkmerge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// TorrentBatchRecovery contains actual local stage promotions.
// Empty/incomplete spools are never invented, deleted or downloaded.
type TorrentBatchRecovery struct {
	ExaminedSpools int
	CompleteSpools int
	PromotedSlots  int
	RemainingSlots int
	Ready          bool
}

// RecoverTorrentV1SingleBatch/RecoverTorrentV1MultiBatch recover
// durable, fully received v70 spools after a crash between fragment
// fsync and v66 stage-slot publication. No network/cloud access.
func RecoverTorrentV1SingleBatch(ctx context.Context, meta TorrentV1SingleFile,
	piece int, stageDir, root string, requestBytes int64) (TorrentBatchRecovery, error) {
	ref, err := torrentSingleReceiptExpected(meta, piece)
	if err != nil {
		return TorrentBatchRecovery{}, err
	}
	return recoverTorrentBatch(ctx, ref, stageDir, root, requestBytes,
		func(ctx context.Context) (TorrentPiecePlan, error) {
			return PlanTorrentV1SinglePiece(ctx, meta, piece, stageDir)
		},
		func(ctx context.Context, slot int, dir string) (TorrentSubslotProgress, error) {
			return PromoteTorrentV1SingleSubslot(ctx, meta, piece, stageDir, dir, slot, requestBytes)
		})
}
func RecoverTorrentV1MultiBatch(ctx context.Context, meta TorrentV1MultiFile,
	piece int, stageDir, root string, requestBytes int64) (TorrentBatchRecovery, error) {
	ref, err := torrentMultiReceiptExpected(meta, piece)
	if err != nil {
		return TorrentBatchRecovery{}, err
	}
	return recoverTorrentBatch(ctx, ref, stageDir, root, requestBytes,
		func(ctx context.Context) (TorrentPiecePlan, error) {
			return PlanTorrentV1MultiPiece(ctx, meta, piece, stageDir)
		},
		func(ctx context.Context, slot int, dir string) (TorrentSubslotProgress, error) {
			return PromoteTorrentV1MultiSubslot(ctx, meta, piece, stageDir, dir, slot, requestBytes)
		})
}
func recoverTorrentBatch(ctx context.Context, ref torrentReceiptExpected,
	stageDir, root string, requestBytes int64,
	plan func(context.Context) (TorrentPiecePlan, error),
	promote func(context.Context, int, string) (TorrentSubslotProgress, error),
) (TorrentBatchRecovery, error) {
	var result TorrentBatchRecovery
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if requestBytes < 1024 || requestBytes > DefaultTorrentPeerRequestBytes ||
		requestBytes%1024 != 0 || !filepath.IsAbs(stageDir) ||
		filepath.Clean(stageDir) != stageDir || root == stageDir ||
		isPathUnder(root, stageDir) || isPathUnder(stageDir, root) {
		return result, ErrInvalid
	}
	if err := requirePrivateSubslotDir(root); err != nil {
		return result, err
	}
	guard, err := AcquireManifestLock(filepath.Join(root, "torrent-batch"))
	if err != nil {
		return result, err
	}
	defer guard.Close()
	if err := inspectBatchRootLocked(root); err != nil {
		return result, err
	}
	initial, err := plan(ctx)
	if err != nil {
		return result, err
	}
	// Validate every existing spool against the exact trusted stage,
	// including those whose stage slot was previously committed.
	entries, err := os.ReadDir(root)
	if err != nil {
		return result, err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if entry.Name() == "torrent-batch.guard" {
			continue
		}
		var slot int
		if _, err := fmt.Sscanf(entry.Name(), "slot-%05d", &slot); err != nil ||
			entry.Name() != fmt.Sprintf("slot-%05d", slot) ||
			slot < 0 || slot >= initial.TotalBlocks {
			return result, ErrInvalid
		}
		dir := batchSpoolDir(root, slot)
		lock, err := AcquireManifestLock(subslotGuard(dir))
		if err != nil {
			return result, err
		}
		spec, err := verifySubslotSpec(ctx, dir, stageDir, ref, slot, requestBytes)
		if err != nil {
			_ = lock.Close()
			return result, fmt.Errorf("batch spool %d: %w", slot, err)
		}
		progress, readErr := inspectSubslotLocked(ctx, dir, spec)
		closeErr := lock.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return result, fmt.Errorf("batch spool %d: %w", slot, err)
		}
		result.ExaminedSpools++
		if !progress.Complete {
			continue
		}
		result.CompleteSpools++
		current, err := plan(ctx)
		if err != nil {
			return result, err
		}
		if current.Ready {
			continue
		}
		missing := false
		for _, index := range current.MissingBlocks {
			if index == slot {
				missing = true
				break
			}
		}
		if !missing {
			continue
		}
		state, err := promote(ctx, slot, dir)
		if err != nil {
			return result, fmt.Errorf("batch spool %d promote: %w", slot, err)
		}
		if !state.Complete {
			return result, ErrCorrupt
		}
		result.PromotedSlots++
	}
	final, err := plan(ctx)
	if err != nil {
		return result, err
	}
	result.RemainingSlots = len(final.MissingBlocks)
	result.Ready = final.Ready
	return result, nil
}
