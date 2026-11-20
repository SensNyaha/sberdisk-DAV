package chunkfs

import (
	"context"
	"encoding/json"
	"io"
	"path"
	"strings"
	"unicode/utf8"
)

// An older owner must refuse a manifest that can retain staging alongside
// an unresolved final, or that requires reads from the confirmed final.
const manifestWithStagedPublication = 4

// Publication identifies one caller-owned immutable ordinary final. Its caller
// context includes the VolumeID, canonical key and independently trusted bytes.
// It is an integrity binding, not authority to mutate/delete cloud objects.
type Publication struct {
	VolumeID string
	Key      string
	Size     int64
	SHA256   string
}

func validPublicationKey(key string) bool {
	if !utf8.ValidString(key) || !strings.HasPrefix(key, "files/") || len(key) >= 256 ||
		path.Clean(key) != key || strings.ContainsAny(key, "\\\x00\r\n") {
		return false
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func (p Publication) valid() bool {
	return len(p.VolumeID) == 32 && isLowerHex(p.VolumeID) &&
		validPublicationKey(p.Key) && p.Size >= 0 && validDigest(p.SHA256)
}

// OwnerSHA256 is stable across restart. JSON's fixed struct encoding separates
// the fields unambiguously; the domain distinguishes it from source receipts.
func (p Publication) OwnerSHA256() (string, error) {
	if !p.valid() {
		return "", ErrInvalid
	}
	body, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return digest(append([]byte("chunkfs-publication-owner-v1\x00"), body...)), nil
}

// PublicationStore never adopts an ordinary object from matching content alone.
// All three operations must use/require the exact durable caller receipt.
// OpenPublished callers must check Close: it also verifies post-read identity.
// Legacy FinalStore methods keep their old final/<VolumeID>/... contract.
type PublicationStore interface {
	CheckPublicationRoute(string) error                            // local capability/path preflight; no network IO
	PreflightPublication(context.Context, Publication, bool) error // GET-only; existing requires original provenance
	PutPublishedOnce(context.Context, Publication, io.Reader) error
	OpenPublished(context.Context, Publication) (io.ReadCloser, error)
	ReadPublishedAt(context.Context, Publication, []byte, int64) (int, error)
}

// publicationRecoveryStore can settle an original confirmed upload's local
// journal after the caller verifies the exact stream and checks Close.
type publicationRecoveryStore interface {
	OpenPublishedRecovery(context.Context, Publication) (io.ReadCloser, func() error, error)
}

// BindPublication irreversibly binds a clean Volume before its first final
// intent. Namespace callers must first attest the original path/seal and the
// entire list of routes. This method alone does not grant namespace authority.
// Manifest2 fences older Volume implementations, even before Final exists.
func (v *Volume) BindPublication(ctx context.Context, key string) error {
	return v.bindPublication(ctx, key, false)
}

// SupportsStagedPublication identifies large volumes that fit the ordered
// read-ahead window. A namespace still has to verify and seal the file.
func (v *Volume) SupportsStagedPublication() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.supportsStagedPublication()
}

func (v *Volume) supportsStagedPublication() bool {
	return v.m.Size > FinalDiskSpoolMaxBytes && v.m.BlockBytes <= parallelFinalMaxBlockBytes
}

// BindStagedPublication freezes acknowledged source records in a verified
// namespace file. The final still requires an independent SHA-256 and readback.
func (v *Volume) BindStagedPublication(ctx context.Context, key string) error {
	return v.bindPublication(ctx, key, true)
}

func (v *Volume) bindPublication(ctx context.Context, key string, staged bool) error {
	if ctx == nil || !validPublicationKey(key) {
		return ErrInvalid
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return io.ErrClosedPipe
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if v.poisoned || v.m.Pending != nil || !staged && len(v.m.Records) != 0 {
		return ErrPending
	}
	if staged && (!v.supportsStagedPublication() || len(v.m.Records) == 0 || v.m.Final != nil) {
		return ErrInvalid
	}
	store, ok := v.finalStore.(PublicationStore)
	if !ok {
		return ErrInvalid
	}
	if err := store.CheckPublicationRoute(key); err != nil {
		return err
	}
	if v.m.PublicationKey != "" {
		if v.m.PublicationKey == key && (!staged || v.m.Version == manifestWithStagedPublication) {
			return nil
		}
		return ErrInvalid
	}
	if (v.m.Version != 1 && v.m.Version != manifestWithSupersededBlocks) || v.m.Final != nil {
		return ErrPending
	}
	m := v.m
	if staged {
		m.Version = manifestWithStagedPublication
	} else if m.Version == 1 {
		m.Version = 2
	}
	m.PublicationKey = key
	return v.save(m)
}

// An ordinary staged final becomes the read source at verification. Earlier
// filesystem reads still depend on the acknowledged local records.
func (v *Volume) finalReadRequired() bool {
	return v.m.Final != nil && (v.m.Final.Pruning || v.m.Version == manifestWithStagedPublication && v.m.Final.Verified)
}

// PublicationKey returns the persisted immutable route, not a proposed path.
func (v *Volume) PublicationKey() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.m.PublicationKey
}

func (v *Volume) acceptsFinalKey(key string) bool {
	if v.m.PublicationKey != "" {
		return validPublicationKey(v.m.PublicationKey) && key == v.m.PublicationKey
	}
	return (v.m.Version == 1 || v.m.Version == manifestWithSupersededBlocks) && validFinalKey(key, v.m.VolumeID)
}

func (v *Volume) publication(rec FinalRecord) Publication {
	return Publication{VolumeID: v.m.VolumeID, Key: rec.Key, Size: rec.Size, SHA256: rec.SHA256}
}

func (v *Volume) openFinal(ctx context.Context, rec FinalRecord) (io.ReadCloser, error) {
	if v.m.PublicationKey != "" {
		store, ok := v.finalStore.(PublicationStore)
		if !ok || !v.acceptsFinalKey(rec.Key) {
			return nil, ErrInvalid
		}
		return store.OpenPublished(ctx, v.publication(rec))
	}
	return v.finalStore.OpenFinal(ctx, rec.Key)
}

func (v *Volume) readFinalAt(ctx context.Context, rec FinalRecord, p []byte, off int64) (int, error) {
	if v.m.PublicationKey != "" {
		store, ok := v.finalStore.(PublicationStore)
		if !ok || !v.acceptsFinalKey(rec.Key) {
			return 0, ErrInvalid
		}
		return store.ReadPublishedAt(ctx, v.publication(rec), p, off)
	}
	return v.finalStore.ReadFinalAt(ctx, rec.Key, p, off)
}

func (v *Volume) putFinal(ctx context.Context, rec FinalRecord, source io.Reader) error {
	if v.m.PublicationKey != "" {
		store, ok := v.finalStore.(PublicationStore)
		if !ok || !v.acceptsFinalKey(rec.Key) {
			return ErrInvalid
		}
		return store.PutPublishedOnce(ctx, v.publication(rec), source)
	}
	return v.finalStore.PutStreamOnce(ctx, rec.Key, rec.Size, source)
}
