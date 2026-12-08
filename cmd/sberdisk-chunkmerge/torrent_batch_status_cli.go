package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// The batch status commands do not initialize an SDK or dial a peer.
// The underlying lock implementation may create .guard files.
func runTorrentBatchStatusCLI(mode, torrentFile, stageDir, root string,
	piece int, requestBytes int64) error {
	if torrentFile == "" || stageDir == "" || root == "" || piece < 0 {
		return errors.New("torrent batch status requires -torrent-file, -stage-dir, -peer-batch-root and -torrent-piece-index")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var (
		snapshot merge.TorrentBatchSnapshot
		err      error
	)
	if mode == "torrent-peer-batch-status" {
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		snapshot, err = merge.InspectTorrentV1SingleBatch(ctx, meta, piece, stageDir, root, requestBytes)
	} else if mode == "torrent-multi-peer-batch-status" {
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		snapshot, err = merge.InspectTorrentV1MultiBatch(ctx, meta, piece, stageDir, root, requestBytes)
	} else {
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	fmt.Printf("TORRENT_BATCH_STATUS piece=%d slots=%d committed=%d missing_slots=%d spools_started=%d spools_complete=%d spool_bytes=%d remaining_network_bytes=%d remaining_network_requests=%d ready=%t; LOCAL ONLY\n",
		snapshot.PieceIndex, snapshot.SlotsTotal, snapshot.SlotsCommitted,
		snapshot.SlotsMissing, snapshot.SpoolsStarted, snapshot.SpoolsComplete,
		snapshot.SpoolReceivedBytes, snapshot.MissingNetworkBytes,
		snapshot.MissingNetworkRequests, snapshot.Ready)
	shown := 0
	for _, s := range snapshot.Slots {
		if s.StageCommitted && !s.SpoolExists {
			continue
		}
		if shown >= 32 {
			break
		}
		fmt.Printf("BATCH_SLOT slot=%d stage_committed=%t spool_exists=%t fragments_complete=%t staged_bytes=%d pending_bytes=%d pending_requests=%d\n",
			s.Index, s.StageCommitted, s.SpoolExists, s.SpoolComplete,
			s.SpoolReceivedBytes, s.MissingNetworkBytes, s.MissingNetworkRequests)
		shown++
	}
	if shown < snapshot.SlotsTotal {
		fmt.Printf("BATCH_SLOT_DETAILS shown=%d total=%d (only first 32 relevant slots, full snapshot in Go API)\n", shown, snapshot.SlotsTotal)
	}
	return nil
}
