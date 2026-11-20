package chunkfs

import (
	"context"
	"errors"
	"io"
)

const (
	publishedRangeRecoveryThreshold int64 = 128 << 20
	publishedRecoveryRangeBytes     int64 = 8 << 20
)

type publishedRangeRecovery struct {
	openAt func(offset, length int64) (io.ReadCloser, error)
	close  func() error
	settle func() error
}

type publishedRangeRecoveryStore interface {
	preparePublishedRangeRecovery(context.Context, Publication) (publishedRangeRecovery, error)
}

// Each range gets its own durable payload reservation. The single active
// body streams through the network pacer to whole-file verification.
func (b *TransferBudget) openPublishedRangeRecovery(ctx context.Context, p Publication, source publishedRangeRecoveryStore) (io.ReadCloser, func() error, error) {
	if p.Size > b.Stats().RemainingBytes {
		return nil, nil, ErrBudget
	}
	if err := b.reserve(ctx, 0); err != nil {
		return nil, nil, err
	}
	proof, err := source.preparePublishedRangeRecovery(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	r := &publishedRangeReader{ctx: ctx, budget: b, proof: proof, size: p.Size}
	return r, proof.settle, nil
}

type publishedRangeReader struct {
	ctx                     context.Context
	budget                  *TransferBudget
	proof                   publishedRangeRecovery
	body                    io.ReadCloser
	size, offset, remaining int64
	closed                  bool
	closeErr                error
}

func (r *publishedRangeReader) Read(out []byte) (int, error) {
	if r.closed {
		return 0, io.ErrClosedPipe
	}
	if len(out) == 0 {
		return 0, nil
	}
	if r.body == nil {
		if r.offset == r.size {
			return 0, io.EOF
		}
		r.remaining = min(publishedRecoveryRangeBytes, r.size-r.offset)
		if err := r.budget.reserve(r.ctx, r.remaining); err != nil {
			return 0, err
		}
		body, err := r.proof.openAt(r.offset, r.remaining)
		if err != nil {
			return 0, err
		}
		if body == nil {
			return 0, ErrCorrupt
		}
		r.body = body
	}
	n, err := r.body.Read(out[:min(int64(len(out)), r.remaining)])
	r.offset += int64(n)
	r.remaining -= int64(n)
	if err == io.EOF && r.remaining != 0 {
		return n, io.ErrUnexpectedEOF
	}
	if err != nil && err != io.EOF || r.remaining != 0 {
		return n, err
	}
	if err == io.EOF {
		err = nil
	} else {
		var extra [1]byte
		read, endErr := io.ReadFull(r.body, extra[:])
		if read != 0 {
			err = ErrCorrupt
		} else if endErr != io.EOF {
			err = endErr
		}
	}
	return n, errors.Join(err, r.closeBody())
}

func (r *publishedRangeReader) closeBody() error {
	if r.body == nil {
		return nil
	}
	err := r.body.Close()
	r.body = nil
	return err
}

func (r *publishedRangeReader) Close() error {
	if !r.closed {
		r.closed = true
		bodyErr := r.closeBody()
		pinErr := r.budget.reserve(r.ctx, 0)
		if pinErr == nil {
			pinErr = r.proof.close()
		}
		r.closeErr = errors.Join(bodyErr, pinErr)
	}
	return r.closeErr
}
