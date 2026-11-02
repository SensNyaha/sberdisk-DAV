package chunkmerge

import (
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"errors"
	"io"
)

// VerifyTorrentV1SparsePiece requires a COMPLETE v56 sparse stage that
// matches EXACTLY one torrent v1 piece's logical offset and byte count.
// Preexisting trusted SHA-256 is checked before the reader exposes bytes,
// then SHA-1 is checked against the torrent's piece list independently.
// This neither derives a trusted SHA-256 from SHA-1 nor writes to cloud.
// A torrent piece must never be conflated with an arbitrary cloud chunk.
func VerifyTorrentV1SparsePiece(ctx context.Context, meta TorrentV1SingleFile,
	index int, stageDir string) error {
	if index < 0 || index >= len(meta.PieceHashes) || stageDir == "" ||
		meta.PieceLength < 16<<10 || meta.PieceLength > 64<<20 ||
		meta.PieceLength&(meta.PieceLength-1) != 0 || meta.Length <= 0 ||
		meta.Length > MaxTorrentV1FileBytes ||
		int64(len(meta.PieceHashes)) != 1+(meta.Length-1)/meta.PieceLength {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	expectedOffset := int64(index) * meta.PieceLength
	expectedSize := meta.PieceLength
	if expectedSize > meta.Length-expectedOffset {
		expectedSize = meta.Length - expectedOffset
	}
	reader, spec, err := OpenSparseVerifiedReader(ctx, stageDir)
	if err != nil {
		return err
	}
	defer reader.Close()
	if spec.Offset != expectedOffset || spec.Size != expectedSize {
		return ErrInvalid
	}
	h := sha1.New()
	n, readErr := io.CopyBuffer(h, reader, make([]byte, 128<<10))
	closeErr := reader.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return err
	}
	if n != expectedSize {
		return ErrCorrupt
	}
	if subtle.ConstantTimeCompare(h.Sum(nil), meta.PieceHashes[index][:]) != 1 {
		return ErrUnverified
	}
	return nil
}
