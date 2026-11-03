package chunkfs

import (
	"context"
	"io"
	"strconv"
)

// Stream is a consistent read-only snapshot of a clean logical file. Each
// immutable remote block is independently SHA256-verified before exposure.
// It only holds one block in memory, never the entire destination file.
type Stream struct {
	ctx        context.Context
	store      Store
	blockSize  int64
	size       int64
	pos        int64
	refs       map[string]BlockRef
	blockIndex int64
	data       []byte
	closed     bool
}

// OpenStream requires Sync completion and no pending upload. It DOES NOT
// assert the torrent is complete; an external client completion signal and
// expected final hash must gate publication of the final cloud object.
func (v *Volume) OpenStream(ctx context.Context) (*Stream, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return nil, io.ErrClosedPipe
	}
	if v.poisoned || v.m.Pending != nil {
		return nil, ErrPending
	}
	if len(v.m.Records) != 0 || v.m.Final != nil && v.m.Final.Pruning {
		return nil, ErrInvalid
	}
	return v.snapshotStreamLocked(ctx), nil
}
func (v *Volume) snapshotStreamLocked(ctx context.Context) *Stream {
	refs := make(map[string]BlockRef, len(v.m.Blocks))
	for k, ref := range v.m.Blocks {
		refs[k] = ref
	}
	return &Stream{ctx: ctx, store: v.store, blockSize: v.m.BlockBytes, size: v.m.Size, refs: refs, blockIndex: -1}
}
func (s *Stream) Read(p []byte) (int, error) {
	if s.closed {
		return 0, io.ErrClosedPipe
	}
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	if s.pos >= s.size {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && s.pos < s.size {
		idx := s.pos / s.blockSize
		if s.data == nil || s.blockIndex != idx {
			data := make([]byte, int(s.blockSize))
			if ref, ok := s.refs[strconv.FormatInt(idx, 10)]; ok {
				raw, err := s.store.Get(s.ctx, ref.Key)
				if err != nil {
					return n, err
				}
				if int64(len(raw)) != s.blockSize || digest(raw) != ref.SHA256 {
					return n, ErrCorrupt
				}
				copy(data, raw)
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
	s.closed = true
	s.data = nil
	return nil
}
