package chunkmerge

import (
	"context"
	"errors"
	"os"
)

type TorrentBatchBudgetSlot struct {
	Index               int
	PlannedRequests     int
	PlannedPeerSessions int
	PlannedBytes        int64
	PromotableOffline   bool
	RemainingRequests   int
}
type TorrentBatchBudgetPreview struct {
	PieceIndex               int
	BudgetBytes              int64
	WireReadBudget           int64 // zero: historical useful-only preview
	WireWriteBudget          int64 // zero: historical RX/useful-only preview
	MinimumWireWrittenBytes  int64 // min userspace TCP TX, not ISP traffic
	UnusedWireWriteAtMinimum int64
	MinimumWireBytes         int64 // minimum userspace RX, not billed traffic
	UnusedWireAtMinimum      int64
	PlannedBytes             int64
	UnusedBytes              int64
	PlannedRequests          int
	PlannedPeerSessions      int
	OfflinePromotableSlots   int
	RemainingRequests        int64
	Ready                    bool
	Slots                    []TorrentBatchBudgetSlot
}

// PreviewTorrentV1SingleBudget and PreviewTorrentV1MultiBudget model v77's
// current one-piece, IP-pinned batch request order. No peer dial, token,
// cloud SDK or fragment creation. Results are only a local snapshot, not
// a guarantee that the remote peer offers or successfully sends the data.
func PreviewTorrentV1SingleBudget(ctx context.Context, meta TorrentV1SingleFile,
	piece int, stageDir, root string, requestBytes, budget int64) (TorrentBatchBudgetPreview, error) {
	s, err := InspectTorrentV1SingleBatch(ctx, meta, piece, stageDir, root, requestBytes)
	if err != nil {
		return TorrentBatchBudgetPreview{}, err
	}
	return previewTorrentBudget(ctx, s, root, requestBytes, budget, 0, 0, len(meta.PieceHashes))
}
func PreviewTorrentV1MultiBudget(ctx context.Context, meta TorrentV1MultiFile,
	piece int, stageDir, root string, requestBytes, budget int64) (TorrentBatchBudgetPreview, error) {
	s, err := InspectTorrentV1MultiBatch(ctx, meta, piece, stageDir, root, requestBytes)
	if err != nil {
		return TorrentBatchBudgetPreview{}, err
	}
	return previewTorrentBudget(ctx, s, root, requestBytes, budget, 0, 0, len(meta.PieceHashes))
}
func PreviewTorrentV1SingleBudgetWithWireLimit(ctx context.Context, meta TorrentV1SingleFile,
	piece int, stageDir, root string, requestBytes, budget, wireLimit int64) (TorrentBatchBudgetPreview, error) {
	if wireLimit <= 0 {
		return TorrentBatchBudgetPreview{}, ErrInvalid
	}
	s, err := InspectTorrentV1SingleBatch(ctx, meta, piece, stageDir, root, requestBytes)
	if err != nil {
		return TorrentBatchBudgetPreview{}, err
	}
	return previewTorrentBudget(ctx, s, root, requestBytes, budget, wireLimit, 0, len(meta.PieceHashes))
}
func PreviewTorrentV1MultiBudgetWithWireLimit(ctx context.Context, meta TorrentV1MultiFile,
	piece int, stageDir, root string, requestBytes, budget, wireLimit int64) (TorrentBatchBudgetPreview, error) {
	if wireLimit <= 0 {
		return TorrentBatchBudgetPreview{}, ErrInvalid
	}
	s, err := InspectTorrentV1MultiBatch(ctx, meta, piece, stageDir, root, requestBytes)
	if err != nil {
		return TorrentBatchBudgetPreview{}, err
	}
	return previewTorrentBudget(ctx, s, root, requestBytes, budget, wireLimit, 0, len(meta.PieceHashes))
}

// WithWireLimits adds an independent outbound cap to v82's local-only
// planning. All other historical preview APIs remain available.
func PreviewTorrentV1SingleBudgetWithWireLimits(ctx context.Context, meta TorrentV1SingleFile,
	piece int, stageDir, root string, requestBytes, budget, rxLimit, txLimit int64) (TorrentBatchBudgetPreview, error) {
	if rxLimit <= 0 || txLimit <= 0 {
		return TorrentBatchBudgetPreview{}, ErrInvalid
	}
	s, err := InspectTorrentV1SingleBatch(ctx, meta, piece, stageDir, root, requestBytes)
	if err != nil {
		return TorrentBatchBudgetPreview{}, err
	}
	return previewTorrentBudget(ctx, s, root, requestBytes, budget, rxLimit, txLimit, len(meta.PieceHashes))
}
func PreviewTorrentV1MultiBudgetWithWireLimits(ctx context.Context, meta TorrentV1MultiFile,
	piece int, stageDir, root string, requestBytes, budget, rxLimit, txLimit int64) (TorrentBatchBudgetPreview, error) {
	if rxLimit <= 0 || txLimit <= 0 {
		return TorrentBatchBudgetPreview{}, ErrInvalid
	}
	s, err := InspectTorrentV1MultiBatch(ctx, meta, piece, stageDir, root, requestBytes)
	if err != nil {
		return TorrentBatchBudgetPreview{}, err
	}
	return previewTorrentBudget(ctx, s, root, requestBytes, budget, rxLimit, txLimit, len(meta.PieceHashes))
}
func previewTorrentBudget(ctx context.Context, s TorrentBatchSnapshot,
	root string, requestBytes, budget, wireLimit, writeLimit int64, pieceCount int) (TorrentBatchBudgetPreview, error) {
	var result TorrentBatchBudgetPreview
	if budget < 1 || budget > MaxAuthorizedTorrentPeerSessionBytes ||
		requestBytes < 1024 || requestBytes > DefaultTorrentPeerRequestBytes ||
		requestBytes%1024 != 0 || wireLimit < 0 || wireLimit > MaxTorrentWireReadLimit || writeLimit < 0 || writeLimit > MaxTorrentWireWriteLimit ||
		pieceCount <= 0 || pieceCount > MaxTorrentV1Pieces {
		return result, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result = TorrentBatchBudgetPreview{
		PieceIndex: s.PieceIndex, BudgetBytes: budget, UnusedBytes: budget,
		WireReadBudget: wireLimit, UnusedWireAtMinimum: wireLimit,
		WireWriteBudget: writeLimit, UnusedWireWriteAtMinimum: writeLimit,
		RemainingRequests: s.MissingNetworkRequests, Ready: s.Ready,
		Slots: make([]TorrentBatchBudgetSlot, 0, len(s.Slots)),
	}
	for _, slot := range s.Slots {
		if err := ctx.Err(); err != nil {
			return TorrentBatchBudgetPreview{}, err
		}
		if slot.StageCommitted {
			continue
		}
		detail := TorrentBatchBudgetSlot{Index: slot.Index, RemainingRequests: slot.MissingNetworkRequests}
		if slot.SpoolExists && slot.SpoolComplete {
			detail.PromotableOffline = true
			result.OfflinePromotableSlots++
			result.Slots = append(result.Slots, detail)
			continue
		}
		if result.PlannedPeerSessions >= MaxTorrentPinnedBatchSessions {
			result.Slots = append(result.Slots, detail)
			continue
		}
		count := int(1 + (slot.Size-1)/requestBytes)
		var present []bool
		if slot.SpoolExists {
			dir := batchSpoolDir(root, slot.Index)
			guard, err := AcquireManifestLock(subslotGuard(dir))
			if err != nil {
				return TorrentBatchBudgetPreview{}, err
			}
			spec, err := readSubslotSpec(dir)
			if err != nil {
				_ = guard.Close()
				return TorrentBatchBudgetPreview{}, err
			}
			if spec.RequestBytes != requestBytes || spec.SlotSize != slot.Size ||
				subslotFragments(spec) != count {
				_ = guard.Close()
				return TorrentBatchBudgetPreview{}, ErrCorrupt
			}
			present = make([]bool, count)
			for i := 0; i < count; i++ {
				if e := ctx.Err(); e != nil {
					err = e
					break
				}
				_, e := safeReadSubslotFragment(subslotFragmentPath(dir, i), subslotFragmentLength(spec, i))
				if e == nil {
					present[i] = true
				} else if !os.IsNotExist(e) {
					err = e
					break
				}
			}
			err = errors.Join(err, guard.Close())
			if err != nil {
				return TorrentBatchBudgetPreview{}, err
			}
		}
		// Match v77: schedule the ordered missing prefix for this slot,
		// capped at 64 requests per one socket, and then continue to the
		// next slot. A later slot may contain a shorter final fragment.
		sessionRequests := 0
		for i := 0; i < count; i++ {
			if len(present) > 0 && present[i] {
				continue
			}
			at := int64(i) * requestBytes
			need := min(requestBytes, slot.Size-at)
			if need > result.UnusedBytes {
				break
			}
			if sessionRequests == 0 && result.PlannedPeerSessions >= MaxTorrentPinnedBatchSessions {
				break
			}
			wireNeeded := int64(13) + need
			if sessionRequests == 0 {
				proof := int64(9)
				if b := int64(5 + (pieceCount+7)/8); b < proof {
					proof = b
				}
				wireNeeded += 68 + 5 + proof
			}
			if wireLimit > 0 && wireNeeded > wireLimit-result.MinimumWireBytes {
				break
			}
			writeNeeded := int64(17)
			if sessionRequests == 0 {
				writeNeeded += 68 + 5
			}
			if writeLimit > 0 && writeNeeded > writeLimit-result.MinimumWireWrittenBytes {
				break
			}
			result.MinimumWireWrittenBytes += writeNeeded
			if writeLimit > 0 {
				result.UnusedWireWriteAtMinimum = writeLimit - result.MinimumWireWrittenBytes
			}
			result.MinimumWireBytes += wireNeeded
			if wireLimit > 0 {
				result.UnusedWireAtMinimum = wireLimit - result.MinimumWireBytes
			}
			if sessionRequests == 0 {
				result.PlannedPeerSessions++
				detail.PlannedPeerSessions++
			}
			detail.PlannedRequests++
			detail.PlannedBytes += need
			result.PlannedBytes += need
			result.UnusedBytes -= need
			result.PlannedRequests++
			sessionRequests = (sessionRequests + 1) % MaxTorrentPeerSessionBatch
		}
		result.Slots = append(result.Slots, detail)
	}
	return result, nil
}
