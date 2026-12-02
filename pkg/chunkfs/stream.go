package chunkfs

import (
	"context"
	"errors"
	"io"
	"sync"
)

// Stream is a consistent read-only snapshot of a clean logical file. Each
// immutable remote block is independently SHA256-verified before exposure.
// An ordinary stream holds one block. Large verification streams can use
// bounded read-ahead under the shared finalization budget.
type Stream struct {
	mu         sync.Mutex // Close waits for an in-flight Read before releasing its pin
	ctx        context.Context
	store      Store
	blockSize  int64
	size       int64
	pos        int64
	snapshot   blockSnapshot
	blockIndex int64
	data       []byte
	closed     bool
	readAhead  io.ReadCloser
	onClose    func() error
}

// OpenStream requires Sync completion and no pending upload. It DOES NOT
// assert the torrent is complete; an external client completion signal and
// expected final hash must gate publication of the final cloud object.
// The caller must Close the stream, including after EOF/cancellation: its
// source-generation pin blocks GC and retains a closed Volume's owner lock.
func (v *Volume) OpenStream(ctx context.Context) (*Stream, error) {
	return v.openStream(ctx, false, false)
}

// OpenVerificationStream uses bounded, ordered read-ahead for large clean
// files while retaining the same snapshot checks and source-generation pin.
// It allows one budgeted retry for a signed download body timeout.
// The caller must Close even after EOF or cancellation.
func (v *Volume) OpenVerificationStream(ctx context.Context) (*Stream, error) {
	return v.openStream(ctx, true, false)
}

// OpenStagedVerificationStream includes acknowledged staging in a completion
// read. Compare StagedVerificationRevision before the read and after Close
// under the caller's write admission. Concurrent staging changes can make
// the read fail and must invalidate an otherwise successful verification.
func (v *Volume) OpenStagedVerificationStream(ctx context.Context) (*Stream, error) {
	return v.openStream(ctx, true, true)
}

// VerificationRevision identifies the current clean source state of this open
// Volume. Compare revisions only on the same Volume after excluding writers.
func (v *Volume) VerificationRevision() (uint64, error) {
	return v.verificationRevision(false)
}

func (v *Volume) StagedVerificationRevision() (uint64, error) {
	return v.verificationRevision(true)
}

func (v *Volume) verificationRevision(includeStaging bool) (uint64, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return 0, io.ErrClosedPipe
	}
	if v.poisoned || v.m.Pending != nil || !includeStaging && len(v.m.Records) != 0 || v.m.Final != nil {
		return 0, ErrPending
	}
	return v.revision, nil
}

func (v *Volume) openStream(ctx context.Context, verify, includeStaging bool) (*Stream, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return nil, io.ErrClosedPipe
	}
	if ctx == nil {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if v.poisoned || v.m.Pending != nil {
		return nil, ErrPending
	}
	staged := includeStaging && len(v.m.Records) != 0
	if (!includeStaging && len(v.m.Records) != 0) || v.finalReadRequired() {
		return nil, ErrInvalid
	}
	parallel := verify && v.m.Size > FinalDiskSpoolMaxBytes && v.m.BlockBytes <= parallelFinalMaxBlockBytes
	if parallel || staged {
		releaseRAM, err := v.finalRAMBudget.reserve(v.finalRAMBytesLocked(staged))
		if err != nil {
			return nil, err
		}
		store := finalReadLimitedStore{Store: v.store, budget: v.finalRAMBudget}
		snapshot := snapshotBlocks(v.m.Blocks, v.m.Records, v.stage)
		snapshot.retrySignedTimeout = verify
		var source io.ReadCloser
		if parallel {
			source, err = newParallelBlockStream(ctx, store, snapshot, v.m.Size, v.m.BlockBytes)
		} else {
			s := v.snapshotStreamLocked(ctx, snapshot)
			s.store = store
			source = s
		}
		if err != nil {
			releaseRAM()
			return nil, err
		}
		v.streamReaders++
		return &Stream{ctx: ctx, readAhead: source, onClose: func() error {
			defer releaseRAM()
			return errors.Join(source.Close(), v.releaseStream())
		}}, nil
	}
	snapshot := snapshotBlocks(v.m.Blocks, nil, "")
	snapshot.retrySignedTimeout = verify
	s := v.snapshotStreamLocked(ctx, snapshot)
	v.streamReaders++
	s.onClose = v.releaseStream
	return s, nil
}
func (v *Volume) snapshotStreamLocked(ctx context.Context, snapshot blockSnapshot) *Stream {
	return &Stream{ctx: ctx, store: v.store, blockSize: v.m.BlockBytes, size: v.m.Size, snapshot: snapshot, blockIndex: -1}
}
func (s *Stream) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, io.ErrClosedPipe
	}
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	if s.readAhead != nil {
		return s.readAhead.Read(p)
	}
	if s.pos >= s.size {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && s.pos < s.size {
		idx := s.pos / s.blockSize
		if s.data == nil || s.blockIndex != idx {
			data, err := s.snapshot.read(s.ctx, s.store, idx, s.blockSize)
			if err != nil {
				return n, err
			}
			s.data = data
			s.blockIndex = idx
		}
		start := s.pos % s.blockSize
		take := int(s.blockSize - start)
		if take > len(p)-n {
			take = len(p) - n
		}
		if int64(take) > s.size-s.pos {
			take = int(s.size - s.pos)
		}
		copy(p[n:n+take], s.data[start:start+int64(take)])
		n += take
		s.pos += int64(take)
	}
	return n, nil
}
func (s *Stream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	s.data = nil
	s.snapshot = blockSnapshot{}
	s.readAhead = nil
	if s.onClose != nil {
		release := s.onClose
		s.onClose = nil
		return release()
	}
	return nil
}
