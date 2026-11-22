package chunkfs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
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
	PublicationKey               string `json:",omitempty"`
}

const (
	MaxCleanupReviewReferences  = 4096
	MaxReadOnlyReviewReferences = 8192
)

// ReferenceReviewLimitError counts references in a volume or namespace at the
// point where cleanup review stopped. It contains no object identities.
type ReferenceReviewLimitError struct {
	Observed int
	Limit    int
}

func (*ReferenceReviewLimitError) Error() string { return "cleanup reference review limit reached" }
func (*ReferenceReviewLimitError) Unwrap() error { return ErrBudget }

// PersistedManifestSHA256 rereads bounded metadata without reconciliation or
// recreation. Irreversible cleanup can detect an on-disk edit after Open,
// rather than trusting only its in-memory manifest under cooperative locks.
func (v *Volume) PersistedManifestSHA256() (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.persistedManifestSHA256()
}

func (v *Volume) persistedManifestSHA256() (string, error) {
	if v.closed {
		return "", io.ErrClosedPipe
	}
	if v.poisoned {
		return "", ErrPending
	}
	file := filepath.Join(v.dir, "manifest.json")
	st, err := os.Lstat(file)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 4<<20 {
		return "", ErrBudget
	}
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return "", ErrInvalid
	}
	b, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil {
		return "", err
	}
	if len(b) > 4<<20 {
		return "", ErrBudget
	}
	var m manifest
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&m) != nil || m.VolumeID != v.m.VolumeID {
		return "", ErrInvalid
	}
	var extra any
	if !errors.Is(d.Decode(&extra), io.EOF) {
		return "", ErrInvalid
	}
	h := sha256.New()
	if err = json.NewEncoder(h).Encode(m); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// InspectReferences does not reconcile, flush, prune or change the manifest.
// Include retired and pending dependencies even for non-selected volumes.
func (v *Volume) InspectReferences() (ReferenceReview, error) {
	return v.InspectReferencesWithLimit(MaxCleanupReviewReferences)
}

// InspectReferencesWithLimit permits larger detached observations without
// changing the source or mutation limits of the cleanup executor.
func (v *Volume) InspectReferencesWithLimit(limit int) (ReferenceReview, error) {
	if limit <= 0 || limit > MaxReadOnlyReviewReferences {
		return ReferenceReview{}, ErrInvalid
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	var out ReferenceReview
	if v.closed {
		return out, io.ErrClosedPipe
	}
	if v.poisoned || len(v.m.Superseded) != 0 {
		return out, ErrPending
	}
	if count := len(v.m.Blocks) + len(v.m.Retired); count > limit {
		return out, &ReferenceReviewLimitError{Observed: count, Limit: limit}
	}
	manifestSHA, err := v.manifestStateSHA()
	if err != nil {
		return out, err
	}
	out = ReferenceReview{VolumeID: v.m.VolumeID, ManifestSHA256: manifestSHA, BlockBytes: v.m.BlockBytes, Size: v.m.Size, DirtyBytes: v.stagedBytes(), PublicationKey: v.m.PublicationKey}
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
