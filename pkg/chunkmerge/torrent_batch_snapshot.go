package chunkmerge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// TorrentBatchSlotSnapshot is local reception status, NOT proof of
// trustworthy content until the complete stage is SHA256+SHA1 checked.
type TorrentBatchSlotSnapshot struct {
	Index                  int
	Offset                 int64
	Size                   int64
	StageCommitted         bool
	SpoolExists            bool
	SpoolComplete          bool
	SpoolReceivedBytes     int64
	MissingNetworkBytes    int64
	MissingNetworkRequests int
}
type TorrentBatchSnapshot struct {
	PieceIndex                               int
	Offset, Size, BlockBytes, RequestBytes   int64
	SlotsTotal, SlotsCommitted, SlotsMissing int
	SpoolsStarted, SpoolsComplete            int
	SpoolReceivedBytes, MissingNetworkBytes  int64
	MissingNetworkRequests                   int64
	Ready                                    bool
	Slots                                    []TorrentBatchSlotSnapshot
}

// InspectTorrentV1SingleBatch and its multi-file counterpart inspect a
// private batch without dialing a peer or touching SberDisk. The only
// allowed local mutation is advisory OS guard-file creation on first use.
func InspectTorrentV1SingleBatch(ctx context.Context, meta TorrentV1SingleFile,
	piece int, stageDir, root string, requestBytes int64) (TorrentBatchSnapshot, error) {
	ref, err := torrentSingleReceiptExpected(meta, piece)
	if err != nil {
		return TorrentBatchSnapshot{}, err
	}
	return inspectTorrentBatch(ctx, ref, stageDir, root, requestBytes,
		func(c context.Context) (TorrentPiecePlan, error) {
			return PlanTorrentV1SinglePiece(c, meta, piece, stageDir)
		})
}
func InspectTorrentV1MultiBatch(ctx context.Context, meta TorrentV1MultiFile,
	piece int, stageDir, root string, requestBytes int64) (TorrentBatchSnapshot, error) {
	ref, err := torrentMultiReceiptExpected(meta, piece)
	if err != nil {
		return TorrentBatchSnapshot{}, err
	}
	return inspectTorrentBatch(ctx, ref, stageDir, root, requestBytes,
		func(c context.Context) (TorrentPiecePlan, error) {
			return PlanTorrentV1MultiPiece(c, meta, piece, stageDir)
		})
}
func inspectTorrentBatch(ctx context.Context, ref torrentReceiptExpected,
	stageDir, root string, requestBytes int64,
	plan func(context.Context) (TorrentPiecePlan, error)) (TorrentBatchSnapshot, error) {
	var result TorrentBatchSnapshot
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if requestBytes < 1024 || requestBytes > DefaultTorrentPeerRequestBytes ||
		requestBytes%1024 != 0 || !filepath.IsAbs(stageDir) ||
		filepath.Clean(stageDir) != stageDir ||
		root == stageDir || isPathUnder(root, stageDir) || isPathUnder(stageDir, root) {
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
	current, err := plan(ctx)
	if err != nil {
		return result, err
	}
	result = TorrentBatchSnapshot{
		PieceIndex: ref.index, Offset: current.Offset, Size: current.Size,
		BlockBytes: current.BlockBytes, RequestBytes: requestBytes,
		SlotsTotal: current.TotalBlocks, SlotsCommitted: current.PresentBlocks,
		SlotsMissing: len(current.MissingBlocks), Ready: current.Ready,
		Slots: make([]TorrentBatchSlotSnapshot, 0, current.TotalBlocks),
	}
	missing := make([]bool, current.TotalBlocks)
	for _, i := range current.MissingBlocks {
		if i < 0 || i >= len(missing) {
			return TorrentBatchSnapshot{}, ErrCorrupt
		}
		missing[i] = true
	}
	// Unexpected or unrelated spool directories are a failure even
	// when the stage itself has already completed.
	entries, err := os.ReadDir(root)
	if err != nil {
		return TorrentBatchSnapshot{}, err
	}
	for _, entry := range entries {
		if entry.Name() == "torrent-batch.guard" {
			continue
		}
		var idx int
		if _, err := fmt.Sscanf(entry.Name(), "slot-%05d", &idx); err != nil ||
			idx < 0 || idx >= current.TotalBlocks ||
			entry.Name() != fmt.Sprintf("slot-%05d", idx) {
			return TorrentBatchSnapshot{}, ErrInvalid
		}
	}
	for i := 0; i < current.TotalBlocks; i++ {
		if err := ctx.Err(); err != nil {
			return TorrentBatchSnapshot{}, err
		}
		at := int64(i) * current.BlockBytes
		size := min(current.BlockBytes, current.Size-at)
		slot := TorrentBatchSlotSnapshot{
			Index: i, Offset: current.Offset + at, Size: size,
			StageCommitted: !missing[i],
		}
		spoolDir := batchSpoolDir(root, i)
		stat, err := os.Lstat(spoolDir)
		switch {
		case os.IsNotExist(err):
			// A missing root/slot is not silently created for a status call.
		case err != nil:
			return TorrentBatchSnapshot{}, err
		default:
			if !stat.IsDir() || stat.Mode()&os.ModeSymlink != 0 {
				return TorrentBatchSnapshot{}, ErrInvalid
			}
			if err := requirePrivateSubslotDir(spoolDir); err != nil {
				return TorrentBatchSnapshot{}, err
			}
			lock, e := AcquireManifestLock(subslotGuard(spoolDir))
			if e != nil {
				return TorrentBatchSnapshot{}, e
			}
			spec, e := verifySubslotSpec(ctx, spoolDir, stageDir, ref, i, requestBytes)
			if e != nil {
				_ = lock.Close()
				return TorrentBatchSnapshot{}, fmt.Errorf("slot %d: %w", i, e)
			}
			progress, e := inspectSubslotLocked(ctx, spoolDir, spec)
			closeErr := lock.Close()
			if err := errors.Join(e, closeErr); err != nil {
				return TorrentBatchSnapshot{}, fmt.Errorf("slot %d: %w", i, err)
			}
			slot.SpoolExists = true
			slot.SpoolComplete = progress.Complete
			slot.SpoolReceivedBytes = progress.Bytes
			result.SpoolsStarted++
			if progress.Complete {
				result.SpoolsComplete++
			}
			result.SpoolReceivedBytes += progress.Bytes
		}
		if missing[i] {
			slot.MissingNetworkBytes = size - slot.SpoolReceivedBytes
			if slot.MissingNetworkBytes < 0 {
				return TorrentBatchSnapshot{}, ErrCorrupt
			}
			// For a partial spool, use the exact number of absent fixed
			// fragments, not simply ceil(missing bytes / request size).
			if slot.SpoolExists {
				lock, e := AcquireManifestLock(subslotGuard(spoolDir))
				if e != nil {
					return TorrentBatchSnapshot{}, e
				}
				spec, e := readSubslotSpec(spoolDir)
				if e == nil {
					for j := 0; j < subslotFragments(spec); j++ {
						_, readErr := safeReadSubslotFragment(subslotFragmentPath(spoolDir, j), subslotFragmentLength(spec, j))
						if os.IsNotExist(readErr) {
							slot.MissingNetworkRequests++
							continue
						}
						if readErr != nil {
							e = readErr
							break
						}
					}
				}
				closeErr := lock.Close()
				if err := errors.Join(e, closeErr); err != nil {
					return TorrentBatchSnapshot{}, err
				}
			} else {
				slot.MissingNetworkRequests = int(1 + (size-1)/requestBytes)
			}
			result.MissingNetworkBytes += slot.MissingNetworkBytes
			result.MissingNetworkRequests += int64(slot.MissingNetworkRequests)
		}
		result.Slots = append(result.Slots, slot)
	}
	if result.Ready && (result.SlotsMissing != 0 || result.MissingNetworkRequests != 0) {
		return TorrentBatchSnapshot{}, ErrCorrupt
	}
	return result, nil
}
func isPathUnder(path, parent string) bool {
	return len(path) > len(parent) && path[:len(parent)] == parent &&
		path[len(parent)] == os.PathSeparator
}
