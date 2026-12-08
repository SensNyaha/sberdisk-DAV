//go:build linux

package main

import (
	"errors"
	"io"
	"log"
	"os"
	"syscall"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Verification errors can wrap signed URLs, local paths and provider text.
// Emit only fixed labels, even when the error has no structured SDK type.
func logCompletionVerificationFailure(err error) {
	cause := sdk.TransportFailureKind(err)
	var pieceMismatch *completionPieceMismatch
	if errors.As(err, &pieceMismatch) {
		log.Printf("CHUNKFS_COMPLETION_PIECE_MISMATCH file_index=%d piece_index=%d torrent_offset=%d",
			pieceMismatch.FileIndex, pieceMismatch.PieceIndex, pieceMismatch.TorrentOffset)
	}
	var api *sdk.APIError
	switch {
	case errors.Is(err, chunkfs.ErrPending):
		cause = "pending"
	case errors.Is(err, errCompletionSourceChanged):
		cause = "source_changed"
	case errors.Is(err, chunkfs.ErrCorrupt):
		cause = "corrupt"
	case errors.Is(err, chunkfs.ErrBudget), errors.Is(err, syscall.ENOSPC):
		cause = "budget"
	case errors.Is(err, chunkfs.ErrNetworkBusy):
		cause = "network_busy"
	case errors.Is(err, chunkfs.ErrInvalid), errors.Is(err, errNSInvalid):
		cause = "invalid"
	case errors.Is(err, io.ErrNoProgress):
		cause = "no_progress"
	case errors.Is(err, os.ErrClosed), errors.Is(err, io.ErrClosedPipe):
		cause = "closed"
	case errors.Is(err, os.ErrNotExist):
		cause = "missing"
	case errors.Is(err, errNSMissing):
		cause = "missing"
	case errors.Is(err, syscall.EIO):
		cause = "local_io"
	case errors.As(err, &api):
		cause = "provider_http"
	}
	log.Printf("CHUNKFS_COMPLETION_VERIFICATION_FAILURE cause=%s", cause)
}
