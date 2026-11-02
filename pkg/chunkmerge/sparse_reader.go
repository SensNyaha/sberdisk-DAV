package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"os"
)

// SparseVerifiedReader streams one previously SHA256-verified staged chunk
// without a second assembled file. A stage lock is held until Close, and
// bytes are rehashed while streaming. Close must always be called.
type SparseVerifiedReader struct {
	ctx            context.Context
	dir            string
	spec           SparseStageSpec
	lock           *ManifestLock
	current        *os.File
	index          int
	blockRemaining int64
	remaining      int64
	hash           hash.Hash
	finished       bool
	closed         bool
}

// OpenSparseVerifiedReader requires FULL local coverage and a trusted whole
// chunk digest BEFORE giving a downstream uploader any bytes. It does not
// construct network clients or perform any provider mutation.
func OpenSparseVerifiedReader(ctx context.Context, dir string) (*SparseVerifiedReader, SparseStageSpec, error) {
	if err := ctx.Err(); err != nil {
		return nil, SparseStageSpec{}, err
	}
	lock, err := AcquireManifestLock(sparseGuard(dir))
	if err != nil {
		return nil, SparseStageSpec{}, err
	}
	spec, err := loadSparseSpec(dir)
	if err != nil {
		_ = lock.Close()
		return nil, SparseStageSpec{}, err
	}
	progress, err := inspectSparseLocked(ctx, dir, spec, true)
	if err != nil {
		_ = lock.Close()
		return nil, SparseStageSpec{}, err
	}
	if !progress.Ready {
		_ = lock.Close()
		return nil, SparseStageSpec{}, ErrInvalid
	}
	return &SparseVerifiedReader{ctx: ctx, dir: dir, spec: spec, lock: lock,
		remaining: spec.Size, hash: sha256.New()}, spec, nil
}
func (r *SparseVerifiedReader) openNext() error {
	if r.index >= sparseBlockCount(r.spec) {
		return ErrCorrupt
	}
	file := sparseBlockPath(r.dir, r.index)
	info, err := os.Lstat(file)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
		info.Size() != sparseBlockLength(r.spec, r.index) {
		return ErrCorrupt
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	fdInfo, err := f.Stat()
	if err != nil || !os.SameFile(info, fdInfo) {
		_ = f.Close()
		return ErrCorrupt
	}
	r.current = f
	r.blockRemaining = info.Size()
	r.index++
	return nil
}
func (r *SparseVerifiedReader) completeBlock() error {
	var tail [1]byte
	n, err := r.current.Read(tail[:])
	closeErr := r.current.Close()
	r.current = nil
	if n != 0 || (err != nil && !errors.Is(err, io.EOF)) || closeErr != nil {
		return ErrCorrupt
	}
	return nil
}

// Read rehashes each delivered byte; the last nonempty read checks the final
// digest and returns ErrCorrupt instead of silently declaring completion.
// A bad source can still cause the downstream to receive partial bytes;
// callers MUST honor the final Read/Close result and never release an
// uncertain cloud upload session as verified without independent readback.
func (r *SparseVerifiedReader) Read(p []byte) (int, error) {
	if r == nil || r.closed {
		return 0, os.ErrClosed
	}
	if r.finished {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if r.current == nil {
		if err := r.openNext(); err != nil {
			return 0, err
		}
	}
	if int64(len(p)) > r.blockRemaining {
		p = p[:int(r.blockRemaining)]
	}
	n, err := r.current.Read(p)
	if n > 0 {
		_, _ = r.hash.Write(p[:n])
		r.remaining -= int64(n)
		r.blockRemaining -= int64(n)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return n, err
	}
	if n == 0 && r.blockRemaining > 0 {
		return 0, ErrCorrupt
	}
	if r.blockRemaining == 0 {
		if err := r.completeBlock(); err != nil {
			return n, err
		}
	}
	if r.remaining == 0 {
		if hex.EncodeToString(r.hash.Sum(nil)) != r.spec.SHA256 {
			return n, ErrCorrupt
		}
		r.finished = true
		return n, nil
	}
	if errors.Is(err, io.EOF) {
		return n, ErrCorrupt
	}
	return n, nil
}

// Close always releases the local OS guard. Closing before the fully
// verified end of stream reports ErrUnverified, to prevent treating a
// partial consumer as a successful local transfer.
func (r *SparseVerifiedReader) Close() error {
	if r == nil {
		return nil
	}
	if r.closed {
		return nil
	}
	r.closed = true
	var result error
	if r.current != nil {
		result = r.current.Close()
		r.current = nil
	}
	if !r.finished {
		result = errors.Join(result, ErrUnverified)
	}
	if r.lock != nil {
		result = errors.Join(result, r.lock.Close())
		r.lock = nil
	}
	return result
}
