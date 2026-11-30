package chunkfs

import "context"

// ChunkMetadataBatchInspector observes source IDs and sizes in a shared
// parent. It provides no authority to mutate or skip the content proof.
type ChunkMetadataBatchInspector interface {
	SupportsChunkMetadataBatch() bool
	InspectChunkMetadataBatch(context.Context, []string) ([]ObjectIdentity, error)
}

func supportedChunkMetadataBatch(store Store) (ChunkMetadataBatchInspector, bool) {
	batch, ok := store.(ChunkMetadataBatchInspector)
	return batch, ok && batch.SupportsChunkMetadataBatch()
}

func (s *SberDiskAdapter) SupportsChunkMetadataBatch() bool {
	return s != nil && s.client != nil
}

func (s *SberDiskAdapter) InspectChunkMetadataBatch(ctx context.Context, keys []string) ([]ObjectIdentity, error) {
	if !s.SupportsChunkMetadataBatch() || len(keys) == 0 || len(keys) > MaxCleanupReviewReferences {
		return nil, ErrInvalid
	}
	paths := make([]string, len(keys))
	for i, key := range keys {
		if !validReviewedChunkKey(key) {
			return nil, ErrInvalid
		}
		full, err := s.target(key)
		if err != nil {
			return nil, err
		}
		paths[i] = full
	}
	entries, err := s.client.FindSiblingMetadata(ctx, paths)
	if err != nil {
		return nil, err
	}
	identities := make([]ObjectIdentity, len(entries))
	for i, e := range entries {
		if e.ID <= 0 || e.IsFolder || e.Bytes <= 0 || e.Bytes > s.maxChunk {
			return nil, ErrCorrupt
		}
		identities[i] = ObjectIdentity{ID: e.ID, Size: e.Bytes}
	}
	return identities, nil
}

func (b *TransferBudget) SupportsChunkMetadataBatch() bool {
	if b == nil {
		return false
	}
	_, ok := supportedChunkMetadataBatch(b.underlying)
	return ok
}

func (b *TransferBudget) InspectChunkMetadataBatch(ctx context.Context, keys []string) ([]ObjectIdentity, error) {
	if b == nil {
		return nil, ErrInvalid
	}
	batch, ok := supportedChunkMetadataBatch(b.underlying)
	if !ok {
		return nil, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return nil, err
	}
	return batch.InspectChunkMetadataBatch(ctx, keys)
}

func (s *NetworkStore) SupportsChunkMetadataBatch() bool {
	if s == nil {
		return false
	}
	_, ok := supportedChunkMetadataBatch(s.underlying)
	return ok
}

func (s *NetworkStore) InspectChunkMetadataBatch(ctx context.Context, keys []string) ([]ObjectIdentity, error) {
	if s == nil {
		return nil, ErrInvalid
	}
	batch, ok := supportedChunkMetadataBatch(s.underlying)
	if !ok {
		return nil, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return batch.InspectChunkMetadataBatch(ctx, keys)
}
