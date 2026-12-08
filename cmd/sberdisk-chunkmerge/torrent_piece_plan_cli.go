package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// runTorrentPiecePlanCommand returns a bounded diagnostic projection.
// No cloud SDK, peer networking or stage mutation is performed.
func runTorrentPiecePlanCommand(mode, torrentFile, stageDir string, index int) error {
	if torrentFile == "" || stageDir == "" || index < 0 {
		return errors.New("torrent-piece-plan requires -torrent-file, -stage-dir and -torrent-piece-index")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	var (
		plan merge.TorrentPiecePlan
		err  error
	)
	if mode == "torrent-piece-plan" {
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		plan, err = merge.PlanTorrentV1SinglePiece(ctx, meta, index, stageDir)
	} else if mode == "torrent-multi-piece-plan" {
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		plan, err = merge.PlanTorrentV1MultiPiece(ctx, meta, index, stageDir)
	} else {
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	missing := plan.MissingBlocks
	truncated := false
	if len(missing) > 64 {
		missing = missing[:64]
		truncated = true
	}
	fmt.Printf("TORRENT_PIECE_PLAN piece=%d offset=%d size=%d block_bytes=%d received=%d remaining=%d slots=%d/%d next=%d ready=%t missing_count=%d missing_first=%v truncated=%t; no cloud access\n",
		plan.PieceIndex, plan.Offset, plan.Size, plan.BlockBytes,
		plan.PresentBytes, plan.RemainingBytes, plan.PresentBlocks,
		plan.TotalBlocks, plan.NextBlock, plan.Ready,
		len(plan.MissingBlocks), missing, truncated)
	return nil
}
