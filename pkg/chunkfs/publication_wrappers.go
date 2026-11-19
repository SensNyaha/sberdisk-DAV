package chunkfs

import (
	"context"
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
func (c *ReadCache) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	s, err := publicationStore(c.underlying, p.Key)
	if err != nil {
		return 0, err
	}
	return s.ReadPublishedAt(ctx, p, out, off)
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
		return err
	}
	return s.PutPublishedOnce(ctx, p, r)
}
func (b *TransferBudget) OpenPublished(ctx context.Context, p Publication) (io.ReadCloser, error) {
	s, err := publicationStore(b.underlying, p.Key)
	if err != nil {
		return nil, err
	}
	if !p.valid() || p.Size > b.maxFinal {
		return nil, ErrInvalid
	}
	// The trusted manifest size bounds this whole read before metadata/GET.
	if err = b.reserve(ctx, p.Size); err != nil {
		return nil, err
	}
	return s.OpenPublished(ctx, p)
}
func (b *TransferBudget) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	s, err := publicationStore(b.underlying, p.Key)
	if err != nil {
		return 0, err
	}
	if !p.valid() || p.Size > b.maxFinal || off < 0 || int64(len(out)) > b.maxFinal {
		return 0, ErrInvalid
	}
	if err = b.reserve(ctx, int64(len(out))); err != nil {
		return 0, err
	}
	return s.ReadPublishedAt(ctx, p, out, off)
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
		return err
	}
	defer release()
	return f.PutPublishedOnce(ctx, p, &networkUploadReader{source: r, budget: s.budget, ctx: ctx})
}
func (s *NetworkStore) OpenPublished(ctx context.Context, p Publication) (io.ReadCloser, error) {
	f, err := publicationStore(s.underlying, p.Key)
	if err != nil {
		return nil, err
	}
	if !p.valid() {
		return nil, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return nil, err
	}
	r, err := f.OpenPublished(ctx, p)
	if err != nil {
		release()
		return nil, err
	}
	if r == nil {
		release()
		return nil, ErrCorrupt
	}
	return &networkReadCloser{reader: r, budget: s.budget, ctx: ctx, release: release}, nil
}
func (s *NetworkStore) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	f, err := publicationStore(s.underlying, p.Key)
	if err != nil {
		return 0, err
	}
	if !p.valid() || off < 0 {
		return 0, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	if err = s.budget.Pace(ctx, int64(len(out))); err != nil {
		return 0, err
	}
	return f.ReadPublishedAt(ctx, p, out, off)
}

var _ PublicationStore = (*ReadCache)(nil)
var _ PublicationStore = (*TransferBudget)(nil)
var _ PublicationStore = (*NetworkStore)(nil)
