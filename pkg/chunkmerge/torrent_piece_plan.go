package chunkmerge

import (
	"context"
)

// TorrentPiecePlan is a local-only snapshot of missing fixed sparse slots
// for one exact v1 torrent piece. Present bytes are not trusted until the
// whole stage independently matches BOTH SHA256 and the torrent SHA1.
type TorrentPiecePlan struct {
	PieceIndex     int
	Offset         int64
	Size           int64
	BlockBytes     int64
	TotalBlocks    int
	PresentBlocks  int
	PresentBytes   int64
	MissingBlocks  []int
	RemainingBytes int64
	NextBlock      int // -1 only when complete
	Ready          bool
}

// PlanTorrentV1SinglePiece maps v56 sparse slots to a selected v1 piece.
// The stage OS guard is held through all local checks; no cloud SDK, peers,
// tracker network or local file mutation is involved.
func PlanTorrentV1SinglePiece(ctx context.Context, meta TorrentV1SingleFile,
	index int, stageDir string) (TorrentPiecePlan, error) {
	ref, err := torrentSingleReceiptExpected(meta, index)
	if err != nil {
		return TorrentPiecePlan{}, err
	}
	return planTorrentPiece(ctx, stageDir, ref)
}
func PlanTorrentV1MultiPiece(ctx context.Context, meta TorrentV1MultiFile,
	index int, stageDir string) (TorrentPiecePlan, error) {
	ref, err := torrentMultiReceiptExpected(meta, index)
	if err != nil {
		return TorrentPiecePlan{}, err
	}
	return planTorrentPiece(ctx, stageDir, ref)
}
func planTorrentPiece(ctx context.Context, dir string,
	expected torrentReceiptExpected) (TorrentPiecePlan, error) {
	if dir == "" {
		return TorrentPiecePlan{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return TorrentPiecePlan{}, err
	}
	guard, err := AcquireManifestLock(sparseGuard(dir))
	if err != nil {
		return TorrentPiecePlan{}, err
	}
	defer guard.Close()
	spec, err := loadSparseSpec(dir)
	if err != nil {
		return TorrentPiecePlan{}, err
	}
	if spec.Offset != expected.piece.offset || spec.Size != expected.piece.size {
		return TorrentPiecePlan{}, ErrInvalid
	}
	progress, err := inspectSparseLocked(ctx, dir, spec, true)
	if err != nil {
		return TorrentPiecePlan{}, err
	}
	result := TorrentPiecePlan{
		PieceIndex: expected.index, Offset: spec.Offset, Size: spec.Size,
		BlockBytes: spec.BlockBytes, TotalBlocks: progress.Blocks,
		PresentBlocks: progress.Present, PresentBytes: progress.ReceivedBytes,
		MissingBlocks:  append([]int(nil), progress.Missing...),
		RemainingBytes: progress.Size - progress.ReceivedBytes,
		NextBlock:      -1, Ready: progress.Ready,
	}
	if !progress.Ready {
		if len(result.MissingBlocks) == 0 {
			return TorrentPiecePlan{}, ErrCorrupt
		}
		result.NextBlock = result.MissingBlocks[0]
		return result, nil
	}
	if err := verifySparseTorrentSHA1(ctx, dir, spec, -1, nil, expected.piece.sha1); err != nil {
		return TorrentPiecePlan{}, err
	}
	return result, nil
}
