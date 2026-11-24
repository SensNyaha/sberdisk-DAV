package chunkfs

import "context"

// ExactGCStore is separate from the legacy path-only GC interface. An
// unmounted, fenced owner supplies approved IDs; reconciliation needs no
// writer and never treats path disappearance alone as real-provider proof.
type ExactGCStore interface {
	DeleteChunkExpected(context.Context, string, ObjectIdentity) error
	InspectChunkRemoval(context.Context, string, ObjectIdentity, string) (bool, error)
}

func (s *SberDiskAdapter) DeleteChunkExpected(ctx context.Context, key string, expected ObjectIdentity) error {
	if s.writer == nil || expected.ID <= 0 || expected.Size <= 0 || expected.Size > s.maxChunk {
		return ErrInvalid
	}
	if !validReviewedChunkKey(key) {
		return ErrInvalid
	}
	full, err := s.target(key)
	if err != nil {
		return err
	}
	if err = s.CheckGCReady(ctx); err != nil {
		return err
	}
	return s.writer.RemoveExpected(ctx, full, expected.ID, expected.Size)
}
func (s *SberDiskAdapter) InspectChunkRemoval(ctx context.Context, key string, expected ObjectIdentity, journal string) (bool, error) {
	if !validReviewedChunkKey(key) || expected.ID <= 0 || expected.Size <= 0 || expected.Size > s.maxChunk {
		return false, ErrInvalid
	}
	full, err := s.target(key)
	if err != nil {
		return false, err
	}
	obs, err := s.client.InspectOwnedSoftDelete(ctx, s.sandbox, journal, full, expected.ID, expected.Size)
	return obs.ExpectedInTrash, err
}
func validReviewedChunkKey(key string) bool { return len(key) > 8 && key[:8] == "chunkfs/" }
func (s OfflineStore) DeleteChunkExpected(ctx context.Context, key string, expected ObjectIdentity) error {
	actual, err := s.InspectObject(ctx, key)
	if err != nil {
		return err
	}
	if expected.ID != 0 || actual != expected {
		return ErrCorrupt
	}
	return s.DeleteChunk(ctx, key)
}
func (s OfflineStore) InspectChunkRemoval(ctx context.Context, key string, expected ObjectIdentity, _ string) (bool, error) {
	if expected.ID != 0 {
		return false, ErrInvalid
	}
	exists, err := s.ChunkExists(ctx, key)
	return !exists, err
}
func (b *TransferBudget) DeleteChunkExpected(ctx context.Context, key string, expected ObjectIdentity) error {
	s, ok := b.underlying.(ExactGCStore)
	if !ok {
		return ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return err
	}
	return s.DeleteChunkExpected(ctx, key, expected)
}
func (b *TransferBudget) InspectChunkRemoval(ctx context.Context, key string, expected ObjectIdentity, journal string) (bool, error) {
	s, ok := b.underlying.(ExactGCStore)
	if !ok {
		return false, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return false, err
	}
	return s.InspectChunkRemoval(ctx, key, expected, journal)
}
func (s *NetworkStore) DeleteChunkExpected(ctx context.Context, key string, expected ObjectIdentity) error {
	underlying, ok := s.underlying.(ExactGCStore)
	if !ok {
		return ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return underlying.DeleteChunkExpected(ctx, key, expected)
}
func (s *NetworkStore) InspectChunkRemoval(ctx context.Context, key string, expected ObjectIdentity, journal string) (bool, error) {
	underlying, ok := s.underlying.(ExactGCStore)
	if !ok {
		return false, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return underlying.InspectChunkRemoval(ctx, key, expected, journal)
}
func (c *ReadCache) DeleteChunkExpected(ctx context.Context, key string, expected ObjectIdentity) error {
	s, ok := c.underlying.(ExactGCStore)
	if !ok {
		return ErrInvalid
	}
	c.invalidate(key)
	defer c.invalidate(key)
	return s.DeleteChunkExpected(ctx, key, expected)
}
func (c *ReadCache) InspectChunkRemoval(ctx context.Context, key string, expected ObjectIdentity, journal string) (bool, error) {
	s, ok := c.underlying.(ExactGCStore)
	if !ok {
		return false, ErrInvalid
	}
	return s.InspectChunkRemoval(ctx, key, expected, journal)
}
