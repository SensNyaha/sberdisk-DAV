package chunkfs

import (
	"context"
	"errors"
	"io"
)

func publicationStore(store any, key string) (PublicationStore, error) {
	s, ok := store.(PublicationStore)
	if !ok {
		return nil, ErrInvalid
	}
	if err := s.CheckPublicationRoute(key); err != nil {
		return nil, err
	}
	return s, nil
}

func openPublishedRecovery(ctx context.Context, store PublicationStore, p Publication) (io.ReadCloser, func() error, error) {
	if recovery, ok := store.(publicationRecoveryStore); ok {
		return recovery.OpenPublishedRecovery(ctx, p)
	}
	r, err := store.OpenPublished(ctx, p)
	return r, nil, err
}

func (c *ReadCache) CheckPublicationRoute(key string) error {
	_, err := publicationStore(c.underlying, key)
	return err
}
func (c *ReadCache) PreflightPublication(ctx context.Context, p Publication, existing bool) error {
	s, err := publicationStore(c.underlying, p.Key)
	if err != nil {
		return err
	}
	return s.PreflightPublication(ctx, p, existing)
}
func (c *ReadCache) PutPublishedOnce(ctx context.Context, p Publication, r io.Reader) error {
	s, err := publicationStore(c.underlying, p.Key)
	if err != nil {
		return err
	}
	return s.PutPublishedOnce(ctx, p, r)
}
func (c *ReadCache) OpenPublished(ctx context.Context, p Publication) (io.ReadCloser, error) {
	s, err := publicationStore(c.underlying, p.Key)
	if err != nil {
		return nil, err
	}
	return s.OpenPublished(ctx, p)
}
func (c *ReadCache) OpenPublishedRecovery(ctx context.Context, p Publication) (io.ReadCloser, func() error, error) {
	s, err := publicationStore(c.underlying, p.Key)
	if err != nil {
		return nil, nil, err
	}
	return openPublishedRecovery(ctx, s, p)
}
func (c *ReadCache) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	s, err := publicationStore(c.underlying, p.Key)
	if err != nil {
		return 0, err
	}
	return c.readPublishedCached(ctx, s, p, out, off)
}

func (b *TransferBudget) CheckPublicationRoute(key string) error {
	_, err := publicationStore(b.underlying, key)
	return err
}
func (b *TransferBudget) PreflightPublication(ctx context.Context, p Publication, existing bool) error {
	s, err := publicationStore(b.underlying, p.Key)
	if err != nil {
		return err
	}
	if !p.valid() || p.Size > b.maxFinal {
		return ErrInvalid
	}
	if err = b.reserve(ctx, 0); err != nil {
		return err
	}
	return s.PreflightPublication(ctx, p, existing)
}
func (b *TransferBudget) PutPublishedOnce(ctx context.Context, p Publication, r io.Reader) error {
	s, err := publicationStore(b.underlying, p.Key)
	if err != nil {
		return err
	}
	if !p.valid() || p.Size > b.maxFinal || r == nil {
		return ErrInvalid
	}
	if err = b.reserve(ctx, p.Size); err != nil {
		return errors.Join(errPutNotDispatched, err)
	}
	return s.PutPublishedOnce(ctx, p, r)
}
func (b *TransferBudget) OpenPublished(ctx context.Context, p Publication) (io.ReadCloser, error) {
	r, _, err := b.openPublished(ctx, p, false)
	return r, err
}
func (b *TransferBudget) OpenPublishedRecovery(ctx context.Context, p Publication) (io.ReadCloser, func() error, error) {
	return b.openPublished(ctx, p, true)
}
func (b *TransferBudget) openPublished(ctx context.Context, p Publication, recovery bool) (io.ReadCloser, func() error, error) {
	s, err := publicationStore(b.underlying, p.Key)
	if err != nil {
		return nil, nil, err
	}
	if !p.valid() || p.Size > b.maxFinal {
		return nil, nil, ErrInvalid
	}
	if source, ok := publicationRangeSource(s, p.Size); ok {
		return b.openPublishedRangeRecovery(ctx, p, source)
	}
	// The trusted manifest size bounds this whole read before metadata/GET.
	if err = b.reserve(ctx, p.Size); err != nil {
		return nil, nil, err
	}
	if recovery {
		return openPublishedRecovery(ctx, s, p)
	}
	r, err := s.OpenPublished(ctx, p)
	return r, nil, err
}
func (b *TransferBudget) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	return b.readPublishedAt(ctx, p, out, off, nil, nil)
}

func (b *TransferBudget) readPinnedPublishedAt(ctx context.Context, p Publication, out []byte, off int64, expected publicationRevision) (int, error) {
	return b.readPublishedAt(ctx, p, out, off, nil, &expected)
}

func (b *TransferBudget) readPublishedAt(ctx context.Context, p Publication, out []byte, off int64, paceRetry func(context.Context, int64) error, expected *publicationRevision) (int, error) {
	s, err := publicationStore(b.underlying, p.Key)
	if err != nil {
		return 0, err
	}
	if !p.valid() || p.Size > b.maxFinal || off < 0 || int64(len(out)) > b.maxFinal {
		return 0, ErrInvalid
	}
	adapter, sdkBacked := s.(*SberDiskAdapter)
	if expected != nil && !sdkBacked {
		return 0, errPinnedPublicationRangeUnsupported
	}
	if err = b.reserve(ctx, int64(len(out))); err != nil {
		return 0, err
	}
	if sdkBacked {
		return adapter.readPublishedAt(ctx, p, out, off, func(bytes int64) error {
			if paceRetry != nil {
				if err := paceRetry(ctx, bytes); err != nil {
					return err
				}
			}
			return b.reserve(ctx, bytes)
		}, expected)
	}
	return s.ReadPublishedAt(ctx, p, out, off)
}

func (b *TransferBudget) observePublicationRevision(ctx context.Context, p Publication) (publicationRevision, error) {
	s, ok := b.underlying.(publicationRevisionObserver)
	if !ok {
		return publicationRevision{}, nil
	}
	if !p.valid() || p.Size > b.maxFinal {
		return publicationRevision{}, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return publicationRevision{}, err
	}
	return s.observePublicationRevision(ctx, p)
}

func (s *NetworkStore) CheckPublicationRoute(key string) error {
	_, err := publicationStore(s.underlying, key)
	return err
}
func (s *NetworkStore) PreflightPublication(ctx context.Context, p Publication, existing bool) error {
	f, err := publicationStore(s.underlying, p.Key)
	if err != nil {
		return err
	}
	if !p.valid() {
		return ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return f.PreflightPublication(ctx, p, existing)
}
func (s *NetworkStore) PutPublishedOnce(ctx context.Context, p Publication, r io.Reader) error {
	f, err := publicationStore(s.underlying, p.Key)
	if err != nil {
		return err
	}
	if !p.valid() || r == nil {
		return ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return errors.Join(errPutNotDispatched, err)
	}
	defer release()
	return f.PutPublishedOnce(ctx, p, &networkUploadReader{source: r, budget: s.budget, ctx: ctx})
}
func (s *NetworkStore) OpenPublished(ctx context.Context, p Publication) (io.ReadCloser, error) {
	r, _, err := s.openPublished(ctx, p, false)
	return r, err
}
func (s *NetworkStore) OpenPublishedRecovery(ctx context.Context, p Publication) (io.ReadCloser, func() error, error) {
	return s.openPublished(ctx, p, true)
}
func (s *NetworkStore) openPublished(ctx context.Context, p Publication, recovery bool) (io.ReadCloser, func() error, error) {
	f, err := publicationStore(s.underlying, p.Key)
	if err != nil {
		return nil, nil, err
	}
	if !p.valid() {
		return nil, nil, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return nil, nil, err
	}
	var r io.ReadCloser
	var settle func() error
	if recovery {
		r, settle, err = openPublishedRecovery(ctx, f, p)
	} else {
		r, err = f.OpenPublished(ctx, p)
	}
	if err != nil {
		release()
		return nil, nil, err
	}
	if r == nil {
		release()
		return nil, nil, ErrCorrupt
	}
	return &networkReadCloser{reader: r, budget: s.budget, ctx: ctx, release: release}, settle, nil
}
func (s *NetworkStore) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	return s.readPublishedAt(ctx, p, out, off, nil)
}

func (s *NetworkStore) readPinnedPublishedAt(ctx context.Context, p Publication, out []byte, off int64, expected publicationRevision) (int, error) {
	return s.readPublishedAt(ctx, p, out, off, &expected)
}

func (s *NetworkStore) readPublishedAt(ctx context.Context, p Publication, out []byte, off int64, expected *publicationRevision) (int, error) {
	f, err := publicationStore(s.underlying, p.Key)
	if err != nil {
		return 0, err
	}
	if !p.valid() || off < 0 {
		return 0, ErrInvalid
	}
	metered, hasLedger := f.(*TransferBudget)
	pinned, canPin := f.(pinnedPublicationRangeReader)
	if expected != nil {
		if hasLedger {
			_, canPin = metered.underlying.(*SberDiskAdapter)
		}
		if !canPin {
			return 0, errPinnedPublicationRangeUnsupported
		}
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	if err = s.budget.Pace(ctx, int64(len(out))); err != nil {
		return 0, err
	}
	if hasLedger {
		return metered.readPublishedAt(ctx, p, out, off, s.budget.Pace, expected)
	}
	if expected != nil {
		return pinned.readPinnedPublishedAt(ctx, p, out, off, *expected)
	}
	return f.ReadPublishedAt(ctx, p, out, off)
}

func (s *NetworkStore) observePublicationRevision(ctx context.Context, p Publication) (publicationRevision, error) {
	f, ok := s.underlying.(publicationRevisionObserver)
	if !ok {
		return publicationRevision{}, nil
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return publicationRevision{}, err
	}
	defer release()
	return f.observePublicationRevision(ctx, p)
}

var _ PublicationStore = (*ReadCache)(nil)
var _ PublicationStore = (*TransferBudget)(nil)
var _ PublicationStore = (*NetworkStore)(nil)
