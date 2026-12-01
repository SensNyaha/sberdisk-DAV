package chunkmerge

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

// TorrentPieceAudit describes a complete scan of a stable single-file snapshot.
// A false bit means a hash mismatch, not a transport failure. SnapshotSHA256
// describes the observed bytes (including holes), not an expected final hash.
// This is diagnostic evidence, not publication or resume authorization.
type TorrentPieceAudit struct {
	Verified       []bool
	VerifiedPieces int
	VerifiedBytes  int64
	SnapshotSHA256 string
}

// AuditTorrentV1Stream reads each byte exactly once in logical order, with
// bounded memory. Unlike final verification it records mismatching pieces and
// continues. A short read, extra byte, I/O error or cancellation invalidates
// the entire result; no partial bitmap can be accidentally used as proof.
// The caller must exclude writes and bind the result to the exact snapshot.
func AuditTorrentV1Stream(ctx context.Context, meta TorrentV1SingleFile, src io.Reader) (TorrentPieceAudit, error) {
	var zero TorrentPieceAudit
	if ctx == nil || src == nil || meta.Length <= 0 || meta.Length > MaxTorrentV1FileBytes ||
		meta.PieceLength < 16<<10 || meta.PieceLength > 64<<20 || meta.PieceLength&(meta.PieceLength-1) != 0 ||
		len(meta.PieceHashes) == 0 || len(meta.PieceHashes) > MaxTorrentV1Pieces ||
		int64(len(meta.PieceHashes)) != 1+(meta.Length-1)/meta.PieceLength {
		return zero, ErrInvalid
	}
	result := TorrentPieceAudit{Verified: make([]bool, len(meta.PieceHashes))}
	buf := make([]byte, 128<<10)
	full, piece := sha256.New(), sha1.New()
	var offset int64
	for i, want := range meta.PieceHashes {
		size := min(meta.PieceLength, meta.Length-offset)
		piece.Reset()
		for remaining := size; remaining > 0; {
			if err := ctx.Err(); err != nil {
				return zero, err
			}
			span := buf[:min(int64(len(buf)), remaining)]
			n, err := src.Read(span)
			if n < 0 || n > len(span) {
				return zero, ErrCorrupt
			}
			if n > 0 {
				piece.Write(span[:n])
				full.Write(span[:n])
				remaining -= int64(n)
				offset += int64(n)
			}
			if err != nil && !(err == io.EOF && offset == meta.Length && remaining == 0) {
				if err == io.EOF {
					return zero, fmt.Errorf("piece %d: %w", i, io.ErrUnexpectedEOF)
				}
				return zero, fmt.Errorf("piece %d: %w", i, err)
			}
			if n == 0 {
				return zero, io.ErrNoProgress
			}
		}
		var got [sha1.Size]byte
		copy(got[:], piece.Sum(nil))
		if got == want {
			result.Verified[i] = true
			result.VerifiedPieces++
			result.VerifiedBytes += size
		}
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	n, err := src.Read(buf[:1])
	if n != 0 {
		return zero, ErrCorrupt
	}
	if err == nil {
		return zero, io.ErrNoProgress
	}
	if err != io.EOF {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	result.SnapshotSHA256 = hex.EncodeToString(full.Sum(nil))
	return result, nil
}
