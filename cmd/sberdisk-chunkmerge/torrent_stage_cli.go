package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// runTorrentStagePut does not load the SberDisk manifest, construct an SDK
// client, use a token, contact trackers/peers, or mutate cloud state.
// All input is a bounded local regular file; existing stage guards and
// create-only write protocol perform the atomic commit.
func runTorrentStagePut(mode, torrentFile, stageDir, fragmentFile string,
	pieceIndex, blockIndex int) error {
	if torrentFile == "" || stageDir == "" || fragmentFile == "" ||
		pieceIndex < 0 || blockIndex < 0 {
		return errors.New("torrent stage put requires -torrent-file, -stage-dir, -fragment-file, -torrent-piece-index and -block-index")
	}
	info, err := os.Lstat(fragmentFile)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 ||
		info.Size() > merge.MaxFragmentBytes {
		return errors.New("torrent piece fragment must be a regular file of 1..1048576 bytes")
	}
	f, err := os.Open(fragmentFile)
	if err != nil {
		return err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = f.Close()
		return errors.New("torrent piece fragment changed during open")
	}
	data, readErr := io.ReadAll(io.LimitReader(f, merge.MaxFragmentBytes+1))
	closeErr := f.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return err
	}
	if int64(len(data)) != info.Size() {
		return errors.New("torrent piece fragment changed during read")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	var progress merge.SparseStageProgress
	if mode == "torrent-stage-put" {
		meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
		if e != nil {
			return e
		}
		progress, err = merge.PutTorrentV1SinglePieceBlock(ctx, meta, pieceIndex, stageDir, blockIndex, data)
	} else if mode == "torrent-multi-stage-put" {
		meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
		if e != nil {
			return e
		}
		progress, err = merge.PutTorrentV1MultiPieceBlock(ctx, meta, pieceIndex, stageDir, blockIndex, data)
	} else {
		return merge.ErrInvalid
	}
	if err != nil {
		return err
	}
	fmt.Printf("TORRENT_V1_STAGE_PROGRESS piece=%d block=%d received=%d total=%d slots=%d/%d ready=%t; no cloud access\n",
		pieceIndex, blockIndex, progress.ReceivedBytes, progress.Size,
		progress.Present, progress.Blocks, progress.Ready)
	return nil
}
