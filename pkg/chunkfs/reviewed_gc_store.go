package chunkfs

import "context"

// ExactGCStore is separate from the legacy path-only GC interface. An
// unmounted, fenced owner supplies approved IDs; reconciliation needs no
// writer and never treats path disappearance alone as real-provider proof.
type ExactGCStore interface {
	DeleteChunkExpected(context.Context, string, ObjectIdentity) error
	InspectChunkRemoval(context.Context, string, ObjectIdentity, string) (bool, error)
}

// DeleteAndConfirmChunk runs one reviewed removal and confirms it from
// provider state. Stores may combine the checks without repeating a parent
// listing. A caller reconciling an old intent must use InspectChunkRemoval.
func DeleteAndConfirmChunk(ctx context.Context, s ExactGCStore, key string, expected ObjectIdentity, journal string) error {
	// Preserve overrides on decorators that embed one of these stores.
	switch store := s.(type) {
	case *SberDiskAdapter:
		return store.deleteAndConfirmChunk(ctx, key, expected, journal)
	case *TransferBudget:
		return store.deleteAndConfirmChunk(ctx, key, expected, journal)
	case *NetworkStore:
		return store.deleteAndConfirmChunk(ctx, key, expected, journal)
	case *ReadCache:
		return store.deleteAndConfirmChunk(ctx, key, expected, journal)
	}
	if err := s.DeleteChunkExpected(ctx, key, expected); err != nil {
		return err
	}
	removed, err := s.InspectChunkRemoval(ctx, key, expected, journal)
	if err == nil && !removed {
		return ErrPending
	}
	return err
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
func (s *SberDiskAdapter) deleteAndConfirmChunk(ctx context.Context, key string, expected ObjectIdentity, journal string) error {
	if s.writer == nil || expected.ID <= 0 || expected.Size <= 0 || expected.Size > s.maxChunk || !validReviewedChunkKey(key) {
		return ErrInvalid
	}
	full, err := s.target(key)
	if err != nil {
		return err
	}
	return s.writer.RemoveExpectedConfirmed(ctx, full, expected.ID, expected.Size, journal)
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
func (b *TransferBudget) deleteAndConfirmChunk(ctx context.Context, key string, expected ObjectIdentity, journal string) error {
	s, ok := b.underlying.(ExactGCStore)
	if !ok {
		return ErrInvalid
	}
	// Keep the mutation and its confirmation charged as separate operations
	// and admit both before the first possible side effect.
	if err := b.reserveOperations(ctx, 0, 2); err != nil {
		return err
	}
	return DeleteAndConfirmChunk(ctx, s, key, expected, journal)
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
func (s *NetworkStore) deleteAndConfirmChunk(ctx context.Context, key string, expected ObjectIdentity, journal string) error {
	underlying, ok := s.underlying.(ExactGCStore)
	if !ok {
		return ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return DeleteAndConfirmChunk(ctx, underlying, key, expected, journal)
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
func (c *ReadCache) deleteAndConfirmChunk(ctx context.Context, key string, expected ObjectIdentity, journal string) error {
	s, ok := c.underlying.(ExactGCStore)
	if !ok {
		return ErrInvalid
	}
	c.invalidate(key)
	defer c.invalidate(key)
	return DeleteAndConfirmChunk(ctx, s, key, expected, journal)
}
