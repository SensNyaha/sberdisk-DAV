package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// runTorrentReceiptCommand is strictly local. It never constructs SDK
// credentials or opens a cloud network transport. Creating an evidence file
// is create-only and confined to a preexisting private Linux directory.
func runTorrentReceiptCommand(mode, torrentFile, stageDir, receiptFile string, index int) error {
	if torrentFile == "" || stageDir == "" || receiptFile == "" || index < 0 {
		return errors.New("torrent proof command requires -torrent-file, -stage-dir, -receipt-file and -torrent-piece-index")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	var (
		receipt merge.TorrentPieceReceipt
		err     error
	)
	switch mode {
	case "torrent-proof-create", "torrent-proof-verify":
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		if mode == "torrent-proof-create" {
			receipt, err = merge.AttestTorrentV1SingleSparsePiece(ctx, meta, index, stageDir, receiptFile)
		} else {
			receipt, err = merge.VerifyTorrentV1SingleSparseReceipt(ctx, meta, index, stageDir, receiptFile)
		}
	case "torrent-multi-proof-create", "torrent-multi-proof-verify":
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		if mode == "torrent-multi-proof-create" {
			receipt, err = merge.AttestTorrentV1MultiSparsePiece(ctx, meta, index, stageDir, receiptFile)
		} else {
			receipt, err = merge.VerifyTorrentV1MultiSparseReceipt(ctx, meta, index, stageDir, receiptFile)
		}
	default:
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	fmt.Printf("TORRENT_PIECE_PROOF mode=%s piece=%d offset=%d size=%d infohash=%s sha1=%s sha256=%s; local-only\n",
		mode, receipt.PieceIndex, receipt.Offset, receipt.Size, receipt.InfoHash, receipt.SHA1, receipt.SHA256)
	return nil
}
