package chunkmerge

import (
	"context"
	"io"
)

// TorrentPieceRangeAudit is evidence for one contiguous piece interval.
// SnapshotSHA256 covers only the interval's bytes, never the whole file.
// Reports from separate reads require a stable independently bound snapshot.
type TorrentPieceRangeAudit struct {
	FirstPiece int
	EndPiece   int
	Offset     int64
	Length     int64
	Audit      TorrentPieceAudit
}

// AuditTorrentV1RangeStream checks an exact, piece-aligned interval [first,end).
// src must start at the first piece's byte offset and end at the interval end.
// No result escapes a failed interval. A successful interval is not a full
// file verification or authorization to mutate or resume the torrent.
func AuditTorrentV1RangeStream(ctx context.Context, meta TorrentV1SingleFile, first, end int, src io.Reader) (TorrentPieceRangeAudit, error) {
	var zero TorrentPieceRangeAudit
	if ctx == nil || src == nil || meta.Length <= 0 || meta.Length > MaxTorrentV1FileBytes ||
		meta.PieceLength < 16<<10 || meta.PieceLength > 64<<20 || meta.PieceLength&(meta.PieceLength-1) != 0 ||
		len(meta.PieceHashes) == 0 || len(meta.PieceHashes) > MaxTorrentV1Pieces ||
		int64(len(meta.PieceHashes)) != 1+(meta.Length-1)/meta.PieceLength ||
		first < 0 || end <= first || end > len(meta.PieceHashes) {
		return zero, ErrInvalid
	}
	off := int64(first) * meta.PieceLength
	length := min(int64(end)*meta.PieceLength, meta.Length) - off
	interval := meta
	interval.Length = length
	interval.PieceHashes = meta.PieceHashes[first:end]
	a, err := AuditTorrentV1Stream(ctx, interval, src)
	if err != nil {
		return zero, err
	}
	return TorrentPieceRangeAudit{FirstPiece: first, EndPiece: end, Offset: off, Length: length, Audit: a}, nil
}

// TorrentPieceCoverage contains only the joined verified piece map. It has
// no full-file digest because independent interval hashes cannot derive one.
type TorrentPieceCoverage struct {
	Verified       []bool
	VerifiedPieces int
	VerifiedBytes  int64
}

// JoinTorrentPieceRangeAudits validates exact ordered coverage and aggregates
// independently observed piece results. It cannot reconstruct a full SHA-256
// from interval hashes. The caller must first verify the reports belong to
// the same frozen snapshot; no trust in received claims is implied.
func JoinTorrentPieceRangeAudits(meta TorrentV1SingleFile, ranges []TorrentPieceRangeAudit) (TorrentPieceCoverage, error) {
	var zero TorrentPieceCoverage
	if meta.Length <= 0 || meta.Length > MaxTorrentV1FileBytes ||
		meta.PieceLength < 16<<10 || meta.PieceLength > 64<<20 || meta.PieceLength&(meta.PieceLength-1) != 0 ||
		len(meta.PieceHashes) == 0 || len(meta.PieceHashes) > MaxTorrentV1Pieces ||
		int64(len(meta.PieceHashes)) != 1+(meta.Length-1)/meta.PieceLength ||
		len(ranges) == 0 || len(ranges) > len(meta.PieceHashes) {
		return zero, ErrInvalid
	}
	out := TorrentPieceCoverage{Verified: make([]bool, len(meta.PieceHashes))}
	next := 0
	for _, r := range ranges {
		if r.FirstPiece != next || r.EndPiece <= next || r.EndPiece > len(meta.PieceHashes) ||
			r.Offset != int64(next)*meta.PieceLength || r.Length != min(int64(r.EndPiece)*meta.PieceLength, meta.Length)-r.Offset ||
			len(r.Audit.Verified) != r.EndPiece-next || !validRangeDigest(r.Audit.SnapshotSHA256) {
			return zero, ErrInvalid
		}
		count := 0
		var total int64
		for i, ok := range r.Audit.Verified {
			if ok {
				count++
				total += min(meta.PieceLength, meta.Length-int64(next+i)*meta.PieceLength)
			}
		}
		if count != r.Audit.VerifiedPieces || total != r.Audit.VerifiedBytes {
			return zero, ErrInvalid
		}
		copy(out.Verified[next:r.EndPiece], r.Audit.Verified)
		out.VerifiedPieces += count
		out.VerifiedBytes += total
		next = r.EndPiece
	}
	if next != len(meta.PieceHashes) {
		return zero, ErrInvalid
	}
	// Concatenated interval digests are NOT file SHA-256.
	return out, nil
}
func validRangeDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
