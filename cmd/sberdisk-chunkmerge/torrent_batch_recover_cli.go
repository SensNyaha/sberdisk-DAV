package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// This command promotes complete local, trusted fragments into v56
// sparse stage slots. It never constructs a peer connection or SDK.
func runTorrentBatchRecoverCLI(mode, torrentFile, stageDir, root string,
	piece int, requestBytes int64) error {
	if torrentFile == "" || stageDir == "" || root == "" || piece < 0 {
		return errors.New("torrent batch recovery requires -torrent-file, -stage-dir, -peer-batch-root and -torrent-piece-index")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var (
		result merge.TorrentBatchRecovery
		err    error
	)
	if mode == "torrent-peer-batch-recover" {
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		result, err = merge.RecoverTorrentV1SingleBatch(ctx, meta, piece, stageDir, root, requestBytes)
	} else if mode == "torrent-multi-peer-batch-recover" {
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		result, err = merge.RecoverTorrentV1MultiBatch(ctx, meta, piece, stageDir, root, requestBytes)
	} else {
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	fmt.Printf("TORRENT_BATCH_RECOVERY piece=%d examined_spools=%d complete_spools=%d promoted_slots=%d remaining_slots=%d ready=%t; NO PEER OR CLOUD NETWORK\n",
		piece, result.ExaminedSpools, result.CompleteSpools, result.PromotedSlots,
		result.RemainingSlots, result.Ready)
	return nil
}
