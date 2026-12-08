package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// This CLI mode never opens TCP or touches SberDisk cloud APIs.
func runTorrentPeerDirectPreviewCLI(mode, torrentFile, stageDir, spool string,
	piece, slot int, requestBytes int64, maxRequests int, rx, tx int64) error {
	if torrentFile == "" || stageDir == "" || spool == "" ||
		piece < 0 || slot < 0 || rx <= 0 || tx <= 0 ||
		rx > merge.MaxTorrentWireReadLimit || tx > merge.MaxTorrentWireWriteLimit {
		return errors.New("direct preview requires -torrent-file, -stage-dir, -subslot-dir, piece, slot and positive RX/TX budgets")
	}
	conf := merge.TorrentPeerSessionConfig{
		PieceIndex: piece, SlotIndex: slot, RequestBytes: requestBytes,
		MaxRequests: maxRequests, MaxWireReadBytes: rx, MaxWireWriteBytes: tx,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var (
		result merge.TorrentDirectPeerPreview
		err    error
	)
	switch mode {
	case "torrent-peer-preview":
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		result, err = merge.PreviewTorrentV1SingleDirect(ctx, meta, stageDir, spool, conf)
	case "torrent-multi-peer-preview":
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		result, err = merge.PreviewTorrentV1MultiDirect(ctx, meta, stageDir, spool, conf)
	default:
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	fmt.Printf("TORRENT_DIRECT_PREVIEW pending=%d planned_requests=%d planned_bytes=%d remaining=%d min_wire_rx_bytes=%d min_wire_tx_bytes=%d unused_rx_at_minimum=%d unused_tx_at_minimum=%d offline_promotable=%t; LOCAL ONLY NO PEER/CLOUD\n",
		result.PendingFragments, result.PlannedRequests, result.PlannedUsefulBytes,
		result.RemainingAfterPlanned, result.MinimumWireReadBytes,
		result.MinimumWireWriteBytes, result.UnusedReadAtMinimum,
		result.UnusedWriteAtMinimum, result.OfflinePromotable)
	return nil
}
