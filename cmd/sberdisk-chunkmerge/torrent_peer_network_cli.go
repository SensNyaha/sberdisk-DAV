package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// runTorrentPeerNetworkCLI is the ONLY v73 CLI entry point with a dial.
// User must explicitly approve one exact literal peer IP and endpoint.
// This code never reads the SberDisk token or initiates cloud operations.
func runTorrentPeerNetworkCLI(mode, torrentFile, stageDir, subslotDir string,
	piece, slot int, requestBytes int64, requestLimit int,
	endpoint, allowIP string, approve bool, wireLimit, writeLimit int64) error {
	if wireLimit <= 0 || wireLimit > merge.MaxTorrentWireReadLimit ||
		writeLimit <= 0 || writeLimit > merge.MaxTorrentWireWriteLimit || !approve || torrentFile == "" || stageDir == "" || subslotDir == "" ||
		endpoint == "" || allowIP == "" || piece < 0 || slot < 0 {
		return errors.New("torrent peer dial requires positive -peer-wire-rx-limit, -peer-wire-tx-limit and -approve-peer-network, -peer-address, -peer-allow-ip, -torrent-file, -stage-dir, -subslot-dir, -torrent-piece-index and -block-index")
	}
	if _, err := merge.ValidateAuthorizedTorrentPeerAddress(endpoint, allowIP, approve); err != nil {
		return err
	}
	var peerID [20]byte
	copy(peerID[:], "-SDV73-")
	if _, err := rand.Read(peerID[7:]); err != nil {
		return err
	}
	conf := merge.TorrentPeerSessionConfig{
		PieceIndex: piece, SlotIndex: slot, RequestBytes: requestBytes,
		MaxRequests: requestLimit, LocalPeerID: peerID, MaxWireReadBytes: wireLimit, MaxWireWriteBytes: writeLimit,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var (
		result merge.TorrentPeerSessionResult
		err    error
	)
	if mode == "torrent-peer-run" {
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		result, err = merge.ConnectTorrentV1SinglePeer(ctx, endpoint, allowIP, approve,
			meta, stageDir, subslotDir, conf)
	} else if mode == "torrent-multi-peer-run" {
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		result, err = merge.ConnectTorrentV1MultiPeer(ctx, endpoint, allowIP, approve,
			meta, stageDir, subslotDir, conf)
	} else {
		return merge.ErrInvalid
	}
	status := "success"
	if err != nil {
		status = "failed"
	}
	// Always publish measured wire traffic after an attempted peer session,
	// including interrupted sessions. Never print credentials or peer IDs.
	fmt.Printf("TORRENT_PEER_NETWORK_SESSION status=%s piece=%d slot=%d requests=%d bytes=%d wire_rx_bytes=%d wire_tx_bytes=%d remaining=%d subslot_complete=%t stage_ready=%t; peer endpoint explicitly approved; NO SberDisk cloud access\n",
		status, piece, slot, result.Requested, result.ReceivedBytes,
		result.WireReceivedBytes, result.WireWrittenBytes,
		result.RemainingFragments, result.SubslotComplete, result.StageReady)
	return err
}
