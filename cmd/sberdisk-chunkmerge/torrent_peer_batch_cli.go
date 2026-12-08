package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// runTorrentPeerBatchCLI is an explicitly opt-in, one-piece,
// bounded networking operation. No tracker or SberDisk SDK calls.
func runTorrentPeerBatchCLI(mode, torrentFile, stageDir, spoolRoot string,
	piece int, requestBytes, networkBudget int64,
	endpoint, allowedIP string, approve bool, wireLimit, writeLimit int64) error {
	if wireLimit <= 0 || wireLimit > merge.MaxTorrentWireReadLimit ||
		writeLimit <= 0 || writeLimit > merge.MaxTorrentWireWriteLimit || !approve || torrentFile == "" || stageDir == "" || spoolRoot == "" ||
		endpoint == "" || allowedIP == "" || piece < 0 {
		return errors.New("torrent peer batch requires positive -peer-wire-rx-limit, -peer-wire-tx-limit and -approve-peer-network, -peer-address, -peer-allow-ip, -torrent-file, -stage-dir, -peer-batch-root and -torrent-piece-index")
	}
	if _, err := merge.ValidateAuthorizedTorrentPeerAddress(endpoint, allowedIP, approve); err != nil {
		return err
	}
	var id [20]byte
	copy(id[:], "-SDV74-")
	if _, err := rand.Read(id[7:]); err != nil {
		return err
	}
	conf := merge.TorrentPinnedBatchConfig{
		PieceIndex: piece, RequestBytes: requestBytes,
		MaxNetworkBytes: networkBudget, LocalPeerID: id,
		MaxWireReceivedBytes: wireLimit, MaxWireWrittenBytes: writeLimit,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var (
		report merge.TorrentPinnedBatchProgress
		err    error
	)
	switch mode {
	case "torrent-peer-batch":
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		report, err = merge.RunTorrentV1SinglePinnedBatch(ctx, endpoint, allowedIP, stageDir, spoolRoot, true, meta, conf)
	case "torrent-multi-peer-batch":
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		report, err = merge.RunTorrentV1MultiPinnedBatch(ctx, endpoint, allowedIP, stageDir, spoolRoot, true, meta, conf)
	default:
		return merge.ErrInvalid
	}
	status := "success"
	remaining := fmt.Sprintf("%d", report.SlotsRemaining)
	if err != nil {
		status = "failed"
		remaining = "unknown" // early failures have no final stage snapshot
	}
	fmt.Printf("TORRENT_PEER_BATCH status=%s piece=%d sessions=%d network_bytes=%d wire_rx_bytes=%d wire_tx_bytes=%d slots_completed=%d slots_remaining=%s ready=%t; approved pinned peer; no cloud access\n",
		status, piece, report.Sessions, report.NetworkBytes,
		report.WireReceivedBytes, report.WireWrittenBytes,
		report.SlotsCompleted, remaining, report.Ready)
	return err
}
