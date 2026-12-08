package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// runTorrentSubslotCLI handles local create-only fragment assembly.
// The subslot directory must exist and be private, OUTSIDE the v62 quota
// root. No network operations or cloud SDK clients are constructed.
func runTorrentSubslotCLI(mode, torrentFile, stageDir, subslotDir,
	fragmentFile string, pieceIndex, slotIndex int,
	requestBytes, peerBegin int64) error {
	if subslotDir == "" {
		return errors.New("subslot command requires -subslot-dir")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	if mode == "torrent-subslot-status" {
		status, err := merge.InspectTorrentSubslot(ctx, subslotDir)
		if err != nil {
			return err
		}
		fmt.Printf("TORRENT_SUBSLOT_STATUS fragments=%d/%d received=%d complete=%t; local-only\n",
			status.Present, status.Total, status.Bytes, status.Complete)
		return nil
	}
	if torrentFile == "" || stageDir == "" || pieceIndex < 0 || slotIndex < 0 {
		return errors.New("torrent subslot requires -torrent-file, -stage-dir, -torrent-piece-index and -block-index")
	}
	multi := strings.HasPrefix(mode, "torrent-multi-subslot-")
	action := strings.TrimPrefix(mode, "torrent-subslot-")
	if multi {
		action = strings.TrimPrefix(mode, "torrent-multi-subslot-")
	}
	var (
		single   merge.TorrentV1SingleFile
		multiple merge.TorrentV1MultiFile
		err      error
	)
	if multi {
		multiple, err = merge.ReadTorrentV1MultiFile(torrentFile)
	} else {
		single, err = merge.ReadTorrentV1SingleFile(torrentFile)
	}
	if err != nil {
		return err
	}
	switch action {
	case "init":
		if multi {
			err = merge.InitializeTorrentV1MultiSubslot(ctx, multiple, pieceIndex,
				stageDir, subslotDir, slotIndex, requestBytes)
		} else {
			err = merge.InitializeTorrentV1SingleSubslot(ctx, single, pieceIndex,
				stageDir, subslotDir, slotIndex, requestBytes)
		}
		if err == nil {
			fmt.Println("TORRENT_SUBSLOT_INITIALIZED local-only")
		}
		return err
	case "put", "promote":
		var progress merge.TorrentSubslotProgress
		if action == "put" {
			if peerBegin < 0 || fragmentFile == "" {
				return errors.New("torrent subslot put requires -peer-begin and -fragment-file")
			}
			st, e := os.Lstat(fragmentFile)
			if e != nil {
				return e
			}
			if !st.Mode().IsRegular() || st.Size() <= 0 ||
				st.Size() > merge.DefaultTorrentPeerRequestBytes {
				return merge.ErrInvalid
			}
			f, e := os.Open(fragmentFile)
			if e != nil {
				return e
			}
			now, e := f.Stat()
			if e != nil || !os.SameFile(st, now) {
				_ = f.Close()
				return merge.ErrInvalid
			}
			body, readErr := io.ReadAll(io.LimitReader(f, merge.DefaultTorrentPeerRequestBytes+1))
			closeErr := f.Close()
			if e := errors.Join(readErr, closeErr); e != nil {
				return e
			}
			if int64(len(body)) != st.Size() {
				return merge.ErrCorrupt
			}
			if multi {
				progress, err = merge.PutTorrentV1MultiPeerFragment(ctx, multiple, pieceIndex,
					stageDir, subslotDir, slotIndex, requestBytes, peerBegin, body)
			} else {
				progress, err = merge.PutTorrentV1SinglePeerFragment(ctx, single, pieceIndex,
					stageDir, subslotDir, slotIndex, requestBytes, peerBegin, body)
			}
		} else {
			if multi {
				progress, err = merge.PromoteTorrentV1MultiSubslot(ctx, multiple,
					pieceIndex, stageDir, subslotDir, slotIndex, requestBytes)
			} else {
				progress, err = merge.PromoteTorrentV1SingleSubslot(ctx, single,
					pieceIndex, stageDir, subslotDir, slotIndex, requestBytes)
			}
		}
		if err != nil {
			return err
		}
		fmt.Printf("TORRENT_SUBSLOT_PROGRESS action=%s piece=%d slot=%d fragments=%d/%d received=%d complete=%t stage_ready=%t; no cloud access\n",
			action, pieceIndex, slotIndex, progress.Present, progress.Total,
			progress.Bytes, progress.Complete, progress.StageReady)
		return nil
	default:
		return merge.ErrInvalid
	}
}
