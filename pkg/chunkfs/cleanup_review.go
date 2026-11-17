package chunkfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"sort"
)

// ReferenceReview is a detached observation, never permission to delete.
// A future executor must obtain exclusive ownership and revalidate it.
type ReferenceReview struct {
	VolumeID, ManifestSHA256     string
	BlockBytes, Size, DirtyBytes int64
	References                   []BlockRef
	Pending                      *Intent
	Final                        *FinalRecord
}

const MaxCleanupReviewReferences = 4096

// InspectReferences does not reconcile, flush, prune or change the manifest.
// Include retired and pending dependencies even for non-selected volumes.
func (v *Volume) InspectReferences() (ReferenceReview, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out ReferenceReview
	if v.closed {
		return out, io.ErrClosedPipe
	}
	if v.poisoned {
		return out, ErrPending
	}
	if len(v.m.Blocks) > MaxCleanupReviewReferences || len(v.m.Retired) > MaxCleanupReviewReferences-len(v.m.Blocks) {
		return out, ErrBudget
	}
	manifestSHA, err := v.manifestStateSHA()
	if err != nil {
		return out, err
	}
	out = ReferenceReview{VolumeID: v.m.VolumeID, ManifestSHA256: manifestSHA, BlockBytes: v.m.BlockBytes, Size: v.m.Size, DirtyBytes: v.stagedBytes()}
	for _, ref := range v.m.Blocks {
		out.References = append(out.References, ref)
	}
	out.References = append(out.References, v.m.Retired...)
	sort.Slice(out.References, func(i, j int) bool { return out.References[i].Key < out.References[j].Key })
	if v.m.Pending != nil {
		p := *v.m.Pending
		out.Pending = &p
	}
	if v.m.Final != nil {
		f := *v.m.Final
		out.Final = &f
	}
	return out, nil
}

func (v *Volume) manifestStateSHA() (string, error) {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(v.m); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ObjectIdentity is a current metadata observation. ID is positive for
// SberDisk, zero for the explicit offline emulator. No signed URL escapes.
type ObjectIdentity struct{ ID, Size int64 }
type ObjectInspector interface {
	InspectObject(context.Context, string) (ObjectIdentity, error)
}

func (s *SberDiskAdapter) InspectObject(ctx context.Context, key string) (ObjectIdentity, error) {
	e, err := s.object(ctx, key)
	if err != nil {
		return ObjectIdentity{}, err
	}
	if e.Bytes < 0 {
		return ObjectIdentity{}, ErrCorrupt
	}
	return ObjectIdentity{ID: e.ID, Size: e.Bytes}, nil
}
func (s OfflineStore) InspectObject(ctx context.Context, key string) (ObjectIdentity, error) {
	if err := ctx.Err(); err != nil {
		return ObjectIdentity{}, err
	}
	target, err := s.target(key)
	if err != nil {
		return ObjectIdentity{}, err
	}
	st, err := os.Lstat(target)
	if err != nil {
		return ObjectIdentity{}, err
	}
	if !st.Mode().IsRegular() {
		return ObjectIdentity{}, ErrCorrupt
	}
	return ObjectIdentity{Size: st.Size()}, nil
}
func (b *TransferBudget) InspectObject(ctx context.Context, key string) (ObjectIdentity, error) {
	s, ok := b.underlying.(ObjectInspector)
	if !ok {
		return ObjectIdentity{}, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return ObjectIdentity{}, err
	}
	return s.InspectObject(ctx, key)
}
func (s *NetworkStore) InspectObject(ctx context.Context, key string) (ObjectIdentity, error) {
	underlying, ok := s.underlying.(ObjectInspector)
	if !ok {
		return ObjectIdentity{}, ErrInvalid
	}
	release, err := s.budget.acquire(ctx)
	if err != nil {
		return ObjectIdentity{}, err
	}
	defer release()
	return underlying.InspectObject(ctx, key)
}
func (c *ReadCache) InspectObject(ctx context.Context, key string) (ObjectIdentity, error) {
	s, ok := c.underlying.(ObjectInspector)
	if !ok {
		return ObjectIdentity{}, ErrInvalid
	}
	return s.InspectObject(ctx, key)
}
