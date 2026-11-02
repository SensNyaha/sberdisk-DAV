package chunkmerge

import (
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"errors"
	"io"
	"os"
)

// torrentPieceReference binds one exact global v1 piece's range and SHA-1
// to the independently trusted SHA-256 stored in a v56 sparse stage.
type torrentPieceReference struct {
	offset int64
	size   int64
	sha1   [20]byte
}

func torrentPieceReferenceAt(total, pieceLength int64, hashes [][20]byte, index int) (torrentPieceReference, error) {
	var ref torrentPieceReference
	if total <= 0 || total > MaxTorrentV1FileBytes ||
		pieceLength < 16<<10 || pieceLength > 64<<20 ||
		pieceLength&(pieceLength-1) != 0 ||
		len(hashes) == 0 || len(hashes) > MaxTorrentV1Pieces ||
		int64(len(hashes)) != 1+(total-1)/pieceLength ||
		index < 0 || index >= len(hashes) {
		return ref, ErrInvalid
	}
	ref.offset = int64(index) * pieceLength
	if ref.offset < 0 || ref.offset >= total {
		return torrentPieceReference{}, ErrInvalid
	}
	ref.size = pieceLength
	if ref.size > total-ref.offset {
		ref.size = total - ref.offset
	}
	ref.sha1 = hashes[index]
	return ref, nil
}

// PutTorrentV1SinglePieceBlock accepts one fixed v56 sparse slot for
// a SINGLE-file torrent piece. On the final missing slot, both trusted
// SHA-256 and v1 SHA-1 must match BEFORE the slot is durably committed.
// Pieces and cloud chunks must have exactly the same logical range.
// A wrong torrent hash never causes a completed bad stage to be published.
func PutTorrentV1SinglePieceBlock(ctx context.Context, meta TorrentV1SingleFile,
	pieceIndex int, dir string, blockIndex int, data []byte) (SparseStageProgress, error) {
	ref, err := torrentPieceReferenceAt(meta.Length, meta.PieceLength, meta.PieceHashes, pieceIndex)
	if err != nil {
		return SparseStageProgress{}, err
	}
	return putSparseBlockChecked(ctx, dir, blockIndex, data, &ref)
}

// PutTorrentV1MultiPieceBlock treats the multi-file torrent as a single
// BEP3 logical byte stream. No individual source files need be opened:
// a caller supplies raw fixed-slot bytes for one global piece index.
// This is *not* a peer network interface or a source-authentication API.
func PutTorrentV1MultiPieceBlock(ctx context.Context, meta TorrentV1MultiFile,
	pieceIndex int, dir string, blockIndex int, data []byte) (SparseStageProgress, error) {
	ref, err := torrentPieceReferenceAt(meta.TotalLength, meta.PieceLength, meta.PieceHashes, pieceIndex)
	if err != nil {
		return SparseStageProgress{}, err
	}
	return putSparseBlockChecked(ctx, dir, blockIndex, data, &ref)
}

// verifySparseTorrentSHA1 re-reads already committed blocks and optionally
// substitutes the not-yet-committed proposed last block. The caller MUST
// hold the stage OS guard. Every local file is checked before hashing and
// memory usage stays bounded by the fixed 128 KiB copy buffer.
func verifySparseTorrentSHA1(ctx context.Context, dir string, spec SparseStageSpec,
	substituteIndex int, substitute []byte, expected [20]byte) error {
	h := sha1.New()
	buf := make([]byte, 128<<10)
	for i := 0; i < sparseBlockCount(spec); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i == substituteIndex {
			if int64(len(substitute)) != sparseBlockLength(spec, i) {
				return ErrInvalid
			}
			_, _ = h.Write(substitute)
			continue
		}
		file := sparseBlockPath(dir, i)
		before, err := os.Lstat(file)
		if err != nil {
			return err
		}
		if !before.Mode().IsRegular() || before.Mode().Perm()&0077 != 0 ||
			before.Size() != sparseBlockLength(spec, i) {
			return ErrCorrupt
		}
		opened, err := os.Open(file)
		if err != nil {
			return err
		}
		after, err := opened.Stat()
		if err != nil || !os.SameFile(before, after) {
			_ = opened.Close()
			return ErrCorrupt
		}
		n, readErr := io.CopyBuffer(h, io.LimitReader(opened, before.Size()+1), buf)
		closeErr := opened.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return err
		}
		if n != before.Size() {
			return ErrCorrupt
		}
	}
	if subtle.ConstantTimeCompare(h.Sum(nil), expected[:]) != 1 {
		return ErrUnverified
	}
	return nil
}
