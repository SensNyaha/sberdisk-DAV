package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
)

// subslotCommitWriter is an existing v66 create-only verified stage writer.
// It may return a not-ready piece until the full trusted SHA256 and torrent
// SHA1 agree; it never opens a cloud connection.
type subslotCommitWriter func(context.Context, int, []byte) (SparseStageProgress, error)

func verifySubslotSpec(ctx context.Context, dir, stageDir string,
	ref torrentReceiptExpected, slot int, requestBytes int64) (TorrentSubslotSpec, error) {
	expected, err := checkSubslotAgainstStage(dir, ref, stageDir, slot, requestBytes)
	if err != nil {
		return TorrentSubslotSpec{}, err
	}
	if err := ctx.Err(); err != nil {
		return TorrentSubslotSpec{}, err
	}
	actual, err := readSubslotSpec(dir)
	if err != nil {
		return TorrentSubslotSpec{}, err
	}
	if actual != expected {
		return TorrentSubslotSpec{}, ErrInvalid
	}
	return actual, nil
}
func discardSubslotTemp(dir string) error {
	file := subslotTempPath(dir)
	st, err := os.Lstat(file)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 ||
		st.Size() > DefaultTorrentPeerRequestBytes {
		return ErrInvalid
	}
	if err := os.Remove(file); err != nil {
		return err
	}
	return syncDirectory(dir)
}
func safeReadSubslotFragment(path string, size int64) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 ||
		st.Size() != size {
		return nil, ErrCorrupt
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	now, err := f.Stat()
	if err != nil || !os.SameFile(st, now) {
		_ = f.Close()
		return nil, ErrCorrupt
	}
	data, readErr := io.ReadAll(io.LimitReader(f, size+1))
	closeErr := f.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, err
	}
	if int64(len(data)) != size {
		return nil, ErrCorrupt
	}
	return data, nil
}
func promoteSubslotLocked(ctx context.Context, dir string, s TorrentSubslotSpec,
	writer subslotCommitWriter) (SparseStageProgress, error) {
	progress, err := inspectSubslotLocked(ctx, dir, s)
	if err != nil {
		return SparseStageProgress{}, err
	}
	if !progress.Complete {
		return SparseStageProgress{}, ErrInvalid
	}
	slot := make([]byte, int(s.SlotSize)) // bounded by 1 MiB
	for i := 0; i < subslotFragments(s); i++ {
		if err := ctx.Err(); err != nil {
			return SparseStageProgress{}, err
		}
		fragment, err := safeReadSubslotFragment(subslotFragmentPath(dir, i), subslotFragmentLength(s, i))
		if err != nil {
			return SparseStageProgress{}, err
		}
		start := int64(i) * s.RequestBytes
		copy(slot[int(start):int(start)+len(fragment)], fragment)
	}
	return writer(ctx, s.SlotIndex, slot)
}
func putSubslotFragment(ctx context.Context, dir, stageDir string,
	ref torrentReceiptExpected, slot int, requestBytes int64,
	peerBegin int64, data []byte, writer subslotCommitWriter) (TorrentSubslotProgress, error) {
	var progress TorrentSubslotProgress
	if len(data) == 0 || int64(len(data)) > DefaultTorrentPeerRequestBytes {
		return progress, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return progress, err
	}
	// Stage guard released BEFORE acquiring the subslot guard.
	if err := requirePrivateSubslotDir(dir); err != nil {
		return progress, err
	}
	guard, err := AcquireManifestLock(subslotGuard(dir))
	if err != nil {
		return progress, err
	}
	defer guard.Close()
	spec, err := verifySubslotSpec(ctx, dir, stageDir, ref, slot, requestBytes)
	if err != nil {
		return progress, err
	}
	if peerBegin < spec.SlotBegin || peerBegin >= spec.SlotBegin+spec.SlotSize {
		return progress, ErrInvalid
	}
	at := peerBegin - spec.SlotBegin
	if at%spec.RequestBytes != 0 {
		return progress, ErrInvalid
	}
	index := int(at / spec.RequestBytes)
	if index >= subslotFragments(spec) ||
		int64(len(data)) != subslotFragmentLength(spec, index) {
		return progress, ErrInvalid
	}
	if err := discardSubslotTemp(dir); err != nil {
		return progress, err
	}
	current, err := inspectSubslotLocked(ctx, dir, spec)
	if err != nil {
		return progress, err
	}
	target := subslotFragmentPath(dir, index)
	existing, err := safeReadSubslotFragment(target, int64(len(data)))
	if err == nil {
		if !bytes.Equal(existing, data) {
			return progress, ErrCorrupt
		}
	} else if !os.IsNotExist(err) {
		return progress, err
	} else {
		f, err := os.OpenFile(subslotTempPath(dir), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return progress, err
		}
		n, werr := f.Write(data)
		if werr == nil && n != len(data) {
			werr = io.ErrShortWrite
		}
		if werr == nil {
			werr = f.Sync()
		}
		if err := errors.Join(werr, f.Close()); err != nil {
			return progress, err
		}
		if err := ctx.Err(); err != nil {
			return progress, err
		}
		if _, err := os.Lstat(target); err == nil {
			return progress, ErrInvalid
		} else if !os.IsNotExist(err) {
			return progress, err
		}
		if err := os.Rename(subslotTempPath(dir), target); err != nil {
			return progress, err
		}
		if err := syncDirectory(dir); err != nil {
			return progress, err
		}
		current, err = inspectSubslotLocked(ctx, dir, spec)
		if err != nil {
			return progress, err
		}
	}
	if !current.Complete {
		return current, nil
	}
	stage, err := promoteSubslotLocked(ctx, dir, spec, writer)
	if err != nil {
		return current, err
	}
	current.StageReady = stage.Ready
	return current, nil
}

func PutTorrentV1SinglePeerFragment(ctx context.Context, meta TorrentV1SingleFile,
	piece int, stageDir, subslotDir string, slot int, requestBytes,
	peerBegin int64, data []byte) (TorrentSubslotProgress, error) {
	ref, err := torrentSingleReceiptExpected(meta, piece)
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	writer := func(ctx context.Context, index int, payload []byte) (SparseStageProgress, error) {
		return PutTorrentV1SinglePieceBlock(ctx, meta, piece, stageDir, index, payload)
	}
	return putSubslotFragment(ctx, subslotDir, stageDir, ref, slot, requestBytes, peerBegin, data, writer)
}
func PutTorrentV1MultiPeerFragment(ctx context.Context, meta TorrentV1MultiFile,
	piece int, stageDir, subslotDir string, slot int, requestBytes,
	peerBegin int64, data []byte) (TorrentSubslotProgress, error) {
	ref, err := torrentMultiReceiptExpected(meta, piece)
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	writer := func(ctx context.Context, index int, payload []byte) (SparseStageProgress, error) {
		return PutTorrentV1MultiPieceBlock(ctx, meta, piece, stageDir, index, payload)
	}
	return putSubslotFragment(ctx, subslotDir, stageDir, ref, slot, requestBytes, peerBegin, data, writer)
}

// Promotion is explicitly retryable after a crash in the interval between
// committing the last fragment and the verified stage slot publication.
func promoteSubslot(ctx context.Context, dir, stageDir string,
	ref torrentReceiptExpected, slot int, requestBytes int64,
	writer subslotCommitWriter) (TorrentSubslotProgress, error) {
	if err := requirePrivateSubslotDir(dir); err != nil {
		return TorrentSubslotProgress{}, err
	}
	guard, err := AcquireManifestLock(subslotGuard(dir))
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	defer guard.Close()
	spec, err := verifySubslotSpec(ctx, dir, stageDir, ref, slot, requestBytes)
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	state, err := inspectSubslotLocked(ctx, dir, spec)
	if err != nil {
		return state, err
	}
	if !state.Complete {
		return state, ErrInvalid
	}
	done, err := promoteSubslotLocked(ctx, dir, spec, writer)
	if err != nil {
		return state, err
	}
	state.StageReady = done.Ready
	return state, nil
}
func PromoteTorrentV1SingleSubslot(ctx context.Context, meta TorrentV1SingleFile,
	piece int, stageDir, subslotDir string, slot int, requestBytes int64) (TorrentSubslotProgress, error) {
	ref, err := torrentSingleReceiptExpected(meta, piece)
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	return promoteSubslot(ctx, subslotDir, stageDir, ref, slot, requestBytes,
		func(ctx context.Context, index int, data []byte) (SparseStageProgress, error) {
			return PutTorrentV1SinglePieceBlock(ctx, meta, piece, stageDir, index, data)
		})
}
func PromoteTorrentV1MultiSubslot(ctx context.Context, meta TorrentV1MultiFile,
	piece int, stageDir, subslotDir string, slot int, requestBytes int64) (TorrentSubslotProgress, error) {
	ref, err := torrentMultiReceiptExpected(meta, piece)
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	return promoteSubslot(ctx, subslotDir, stageDir, ref, slot, requestBytes,
		func(ctx context.Context, index int, data []byte) (SparseStageProgress, error) {
			return PutTorrentV1MultiPieceBlock(ctx, meta, piece, stageDir, index, data)
		})
}
