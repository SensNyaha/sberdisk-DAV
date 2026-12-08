package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

func runTorrentBatchPreviewCLI(mode, torrentFile, stageDir, root string,
	piece int, requestBytes, budget, wireLimit, writeLimit int64) error {
	if wireLimit <= 0 || wireLimit > merge.MaxTorrentWireReadLimit || writeLimit <= 0 || writeLimit > merge.MaxTorrentWireWriteLimit || torrentFile == "" || stageDir == "" || root == "" || piece < 0 {
		return errors.New("torrent budget preview requires -torrent-file, -stage-dir, -peer-batch-root and -torrent-piece-index")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var (
		plan merge.TorrentBatchBudgetPreview
		err  error
	)
	switch mode {
	case "torrent-peer-batch-preview":
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		plan, err = merge.PreviewTorrentV1SingleBudgetWithWireLimits(ctx, meta, piece, stageDir, root, requestBytes, budget, wireLimit, writeLimit)
	case "torrent-multi-peer-batch-preview":
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		plan, err = merge.PreviewTorrentV1MultiBudgetWithWireLimits(ctx, meta, piece, stageDir, root, requestBytes, budget, wireLimit, writeLimit)
	default:
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	fmt.Printf("TORRENT_BATCH_BUDGET_PREVIEW piece=%d budget=%d planned_bytes=%d unused_bytes=%d planned_requests=%d planned_sessions=%d offline_promotable_slots=%d remaining_requests=%d ready=%t wire_rx_budget=%d min_wire_rx_bytes=%d unused_wire_rx_at_minimum=%d wire_tx_budget=%d min_wire_tx_bytes=%d unused_wire_tx_at_minimum=%d; LOCAL ONLY NO PEER/CLOUD\n",
		plan.PieceIndex, plan.BudgetBytes, plan.PlannedBytes,
		plan.UnusedBytes, plan.PlannedRequests, plan.PlannedPeerSessions,
		plan.OfflinePromotableSlots, plan.RemainingRequests, plan.Ready,
		plan.WireReadBudget, plan.MinimumWireBytes, plan.UnusedWireAtMinimum,
		plan.WireWriteBudget, plan.MinimumWireWrittenBytes, plan.UnusedWireWriteAtMinimum)
	shown := 0
	for _, item := range plan.Slots {
		if shown >= 32 {
			break
		}
		fmt.Printf("PREVIEW_SLOT slot=%d planned_requests=%d planned_sessions=%d planned_bytes=%d offline_promotable=%t remaining_requests=%d\n",
			item.Index, item.PlannedRequests, item.PlannedPeerSessions,
			item.PlannedBytes, item.PromotableOffline, item.RemainingRequests)
		shown++
	}
	if shown < len(plan.Slots) {
		fmt.Printf("PREVIEW_DETAILS shown=%d total=%d truncated=true\n", shown, len(plan.Slots))
	}
	return nil
}
