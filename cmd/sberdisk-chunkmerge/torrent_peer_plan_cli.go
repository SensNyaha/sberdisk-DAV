package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

const torrentPeerCLIPrintLimit = 32

// runTorrentPeerPlan is a read-only translation from v68 sparse slots
// to BEP3 request frames. It opens no socket and commits no received bytes.
func runTorrentPeerPlan(mode, torrentFile, stageDir string,
	pieceIndex int, requestBytes int64, maxRequests int) error {
	if torrentFile == "" || stageDir == "" || pieceIndex < 0 {
		return errors.New("torrent peer request plan requires -torrent-file, -stage-dir and -torrent-piece-index")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	var (
		plan merge.TorrentPeerRequestPlan
		err  error
	)
	if mode == "torrent-peer-plan" {
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		plan, err = merge.PlanTorrentV1SinglePeerRequests(ctx, meta, pieceIndex, stageDir, requestBytes, maxRequests)
	} else if mode == "torrent-multi-peer-plan" {
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		plan, err = merge.PlanTorrentV1MultiPeerRequests(ctx, meta, pieceIndex, stageDir, requestBytes, maxRequests)
	} else {
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	toShow := min(len(plan.Requests), torrentPeerCLIPrintLimit)
	fmt.Printf("TORRENT_PEER_REQUEST_PLAN piece=%d offset=%d size=%d missing_blocks=%d pending_requests=%d returned_requests=%d printed_requests=%d truncated=%t ready=%t; no network/cloud access\n",
		plan.PieceIndex, plan.Offset, plan.Size, plan.MissingBlocks,
		plan.PendingCount, len(plan.Requests), toShow, plan.Truncated, plan.Ready)
	for i := 0; i < toShow; i++ {
		request := plan.Requests[i]
		wire, e := merge.EncodeTorrentPeerRequest(request)
		if e != nil {
			return e
		}
		fmt.Printf("PEER_REQUEST seq=%d begin=%d length=%d sparse_block=%d block_offset=%d wire_hex=%s\n",
			i, request.Begin, request.Length,
			request.SparseBlockIndex, request.BlockOffset, hex.EncodeToString(wire[:]))
	}
	if toShow < len(plan.Requests) {
		fmt.Println("NOTE: CLI limits displayed request details to 32; Go API retains the entire bounded returned batch")
	}
	return nil
}
