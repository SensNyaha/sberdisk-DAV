package chunkfs

import (
	"context"
	"errors"
	"io"
	"net/http"
	"syscall"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const (
	publishedRangeRecoveryThreshold int64 = 128 << 20
	publishedRecoveryRangeBytes     int64 = 8 << 20
)

type publishedRangeRecovery struct {
	openAt func(ctx context.Context, offset, length int64) (io.ReadCloser, error)
	close  func() error
	settle func() error
}

type publishedRangeRecoveryStore interface {
	preparePublishedRangeRecovery(context.Context, Publication) (publishedRangeRecovery, error)
}

func publicationRangeSource(store any, size int64) (publishedRangeRecoveryStore, bool) {
	if size <= publishedRangeRecoveryThreshold {
		return nil, false
	}
	source, ok := store.(publishedRangeRecoveryStore)
	return source, ok
}

// MinimumPublishedReadOps counts ledger charges for one complete successful
// published read, including its own range proof and close. External identity
// checks and extra reads after a failure are charged separately.
func (b *TransferBudget) MinimumPublishedReadOps(size int64) uint64 {
	if _, ok := publicationRangeSource(b.underlying, size); ok {
		ranges := 1 + (size-1)/publishedRecoveryRangeBytes
		return uint64(ranges) + 2
	}
	return 1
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
	closeErr, readErr       error
	rangeRetryCause         error
}

func (r *publishedRangeReader) Read(out []byte) (int, error) {
	if r.closed {
		return 0, io.ErrClosedPipe
	}
	if len(out) == 0 {
		return 0, nil
	}
	if r.readErr != nil {
		return 0, r.readErr
	}
	for {
		if r.body == nil {
			if r.offset == r.size {
				return 0, io.EOF
			}
			if r.remaining == 0 {
				r.remaining = min(publishedRecoveryRangeBytes, r.size-r.offset)
				r.rangeRetryCause = nil
			}
			if err := r.openRemaining(); err != nil {
				if r.canRetry(err) {
					r.rangeRetryCause = err
					continue
				}
				r.readErr = errors.Join(r.rangeRetryCause, err)
				return 0, r.readErr
			}
		}
		n, err := r.body.Read(out[:min(int64(len(out)), r.remaining)])
		r.offset += int64(n)
		r.remaining -= int64(n)
		if err == io.EOF && r.remaining > 0 {
			// A range with unknown Content-Length can end cleanly before
			// the byte count declared in Content-Range.
			err = io.ErrUnexpectedEOF
		}
		if r.remaining > 0 && r.canRetry(err) {
			// A retry must establish fresh ownership for the exact remainder.
			// Preserve a failed close, including any changed identity proof.
			if closeErr := r.closeBody(); closeErr != nil {
				r.readErr = errors.Join(err, closeErr)
				return n, r.readErr
			}
			r.rangeRetryCause = err
			if n == 0 {
				continue
			}
			return n, nil
		}
		err = r.finishRangeRead(err)
		if err != nil {
			r.readErr = errors.Join(r.rangeRetryCause, err)
			return n, r.readErr
		}
		return n, nil
	}
}

func (r *publishedRangeReader) openRemaining() error {
	if err := r.budget.reserve(r.ctx, r.remaining); err != nil {
		return err
	}
	body, err := r.proof.openAt(publicationRangeRetryContext(r.ctx, r.rangeRetryCause), r.offset, r.remaining)
	if err != nil {
		return err
	}
	if body == nil {
		return ErrCorrupt
	}
	r.body = body
	return nil
}

func (r *publishedRangeReader) canRetry(err error) bool {
	if err == nil || r.rangeRetryCause != nil || r.ctx.Err() != nil || errors.Is(err, ErrCorrupt) {
		return false
	}
	return retryablePublicationRange(err)
}

func retryablePublicationRange(err error) bool {
	kind := sdk.TransportFailureKind(err)
	return kind == "unexpected_eof" || kind == "timeout" || kind == "deadline" ||
		errors.Is(err, syscall.ECONNRESET) || sdk.IsSignedDownloadStatus(err, http.StatusBadGateway) ||
		// A signed range may be rejected even after the metadata lookup succeeded.
		// Refresh the exact publication once, never retry a metadata API 422.
		sdk.IsSignedDownloadStatus(err, http.StatusUnprocessableEntity)
}

func publicationRangeRetryContext(ctx context.Context, failure error) context.Context {
	switch sdk.TransportFailureKind(failure) {
	case "timeout", "deadline", "connection_reset":
		return sdk.WithFreshSignedDownloadConnection(ctx)
	default:
		return ctx
	}
}

func (r *publishedRangeReader) finishRangeRead(err error) error {
	if err != nil && err != io.EOF || r.remaining != 0 {
		return err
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
	return errors.Join(err, r.closeBody())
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
