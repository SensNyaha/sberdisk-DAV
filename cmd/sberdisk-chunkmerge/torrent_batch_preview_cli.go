package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	merge "example.com/go-sberdisk/pkg/chunkmerge"
)

func runTorrentBatchPreviewCLI(mode, torrentFile, stageDir, root string,
	piece int, requestBytes, budget int64) error {
	if torrentFile == "" || stageDir == "" || root == "" || piece < 0 {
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
		plan, err = merge.PreviewTorrentV1SingleBudget(ctx, meta, piece, stageDir, root, requestBytes, budget)
	case "torrent-multi-peer-batch-preview":
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		plan, err = merge.PreviewTorrentV1MultiBudget(ctx, meta, piece, stageDir, root, requestBytes, budget)
	default:
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	fmt.Printf("TORRENT_BATCH_BUDGET_PREVIEW piece=%d budget=%d planned_bytes=%d unused_bytes=%d planned_requests=%d planned_sessions=%d offline_promotable_slots=%d remaining_requests=%d ready=%t; LOCAL ONLY NO PEER/CLOUD\n",
		plan.PieceIndex, plan.BudgetBytes, plan.PlannedBytes,
		plan.UnusedBytes, plan.PlannedRequests, plan.PlannedPeerSessions,
		plan.OfflinePromotableSlots, plan.RemainingRequests, plan.Ready)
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
