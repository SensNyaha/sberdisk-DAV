package chunkfs

import (
	"context"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// GCRemovalTarget is the exact source identity approved by the original
// sealed completion plan, not a path-only deletion request.
type GCRemovalTarget struct {
	Key      string
	Identity ObjectIdentity
}

// ExactGCBatchInspector is an optional GET-only fast path. A single
// provider Trash snapshot proves multiple original IDs consistently.
// Older/offline stores retain their individually inspected fallback.
type ExactGCBatchInspector interface {
	InspectChunkRemovalBatch(context.Context, []GCRemovalTarget, string) ([]bool, error)
}

// A method exposed by an adapter or wrapper does not by itself mean its
// underlying store supports the operation. Require explicit capability.
type gcRemovalBatchCapability interface {
	ExactGCBatchInspector
	SupportsGCRemovalBatch() bool
}

func supportedGCRemovalBatch(store Store) (gcRemovalBatchCapability, bool) {
	batch, ok := store.(gcRemovalBatchCapability)
	return batch, ok && batch.SupportsGCRemovalBatch()
}

func (s *SberDiskAdapter) InspectChunkRemovalBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]bool, error) {
	if s == nil || s.client == nil || len(targets) == 0 || len(targets) > 64 {
		return nil, ErrInvalid
	}
	cloud := make([]sdk.OwnedSoftDeleteTarget, 0, len(targets))
	for _, obj := range targets {
		if !validReviewedChunkKey(obj.Key) ||
			obj.Identity.ID <= 0 || obj.Identity.Size <= 0 ||
			obj.Identity.Size > s.maxChunk {
			return nil, ErrInvalid
		}
		full, err := s.target(obj.Key)
		if err != nil {
			return nil, err
		}
		cloud = append(cloud, sdk.OwnedSoftDeleteTarget{
			FullPath: full, ID: obj.Identity.ID, Size: obj.Identity.Size,
		})
	}
	observations, err := s.client.InspectOwnedSoftDeletes(ctx, s.sandbox, journal, cloud)
	if err != nil {
		return nil, err
	}
	if len(observations) != len(targets) {
		return nil, ErrCorrupt
	}
	verified := make([]bool, len(observations))
	for i, item := range observations {
		verified[i] = item.ExpectedInTrash && !item.ExpectedStillActive
	}
	return verified, nil
}
func (b *TransferBudget) InspectChunkRemovalBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]bool, error) {
	if b == nil {
		return nil, ErrInvalid
	}
	s, ok := supportedGCRemovalBatch(b.underlying)
	if !ok {
		return nil, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return nil, err
	}
	return s.InspectChunkRemovalBatch(ctx, targets, journal)
}
func (s *NetworkStore) InspectChunkRemovalBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]bool, error) {
	if s == nil {
		return nil, ErrInvalid
	}
	batch, ok := supportedGCRemovalBatch(s.underlying)
	if !ok {
		return nil, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return batch.InspectChunkRemovalBatch(ctx, targets, journal)
}

func (s *SberDiskAdapter) SupportsGCRemovalBatch() bool {
	return s != nil && s.client != nil
}
func (b *TransferBudget) SupportsGCRemovalBatch() bool {
	if b == nil {
		return false
	}
	_, ok := supportedGCRemovalBatch(b.underlying)
	return ok
}
func (s *NetworkStore) SupportsGCRemovalBatch() bool {
	if s == nil {
		return false
	}
	_, ok := supportedGCRemovalBatch(s.underlying)
	return ok
}
