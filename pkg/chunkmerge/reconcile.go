package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
)

// ReadOnlyStore is the narrow interface required to reconcile an uncertain
// upload. In particular it does not expose Upload, Remove or Rename.
type ReadOnlyStore interface {
	Open(context.Context, string) (io.ReadCloser, error)
	Verify(context.Context, string, int64, string) error
}

// ReconcilePending verifies a possibly completed remote upload without making
// ANY provider mutation. It checks every original source hash, reconstructs
// the expected concatenated SHA-256, independently downloads and hashes the
// target, then commits the verified target to the local manifest and releases
// the intent. Failed/ambiguous checks leave both the manifest and intent
// untouched. Original cloud objects are never removed.
//
// This may download up to twice the group size; callers should arrange a
// suitable traffic budget and context deadline before invoking it.
func ReconcilePending(ctx context.Context, manifestPath string, s ReadOnlyStore, bufferBytes int) (Part, error) {
	return ReconcilePendingBounded(ctx, manifestPath, s, bufferBytes, math.MaxInt64)
}

// ReconcilePendingBounded serializes the entire verification and local commit
// against cooperative CLI writers and enforces the network-read size limit
// AFTER acquiring the lock and reading the exact pending operation.
func ReconcilePendingBounded(ctx context.Context, manifestPath string, s ReadOnlyStore, bufferBytes int, maxBytes int64) (Part, error) {
	if s == nil || bufferBytes < 4096 || bufferBytes > 1<<20 || maxBytes <= 0 {
		return Part{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	lock, err := AcquireManifestLock(manifestPath)
	if err != nil {
		return Part{}, err
	}
	defer lock.Close()
	return reconcilePendingLocked(ctx, manifestPath, s, bufferBytes, maxBytes)
}

func reconcilePendingLocked(ctx context.Context, manifestPath string, s ReadOnlyStore, bufferBytes int, maxBytes int64) (Part, error) {
	if s == nil || bufferBytes < 4096 || bufferBytes > 1<<20 {
		return Part{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	intent, err := InspectIntent(manifestPath)
	if err != nil {
		return Part{}, err
	}
	if intent.Mode == "stage-upload" {
		return Part{}, fmt.Errorf("%w: use sparse-reconcile for a staged upload", ErrInvalid)
	}
	if intent.Size > maxBytes {
		return Part{}, fmt.Errorf("%w: pending object exceeds read-only reconciliation budget", ErrInvalid)
	}
	m, err := Load(manifestPath)
	if err != nil {
		return Part{}, err
	}
	digest, err := ManifestDigest(m)
	if err != nil {
		return Part{}, err
	}
	if digest != intent.ManifestSHA256 {
		return Part{}, fmt.Errorf("%w: manifest changed since upload intent", ErrPendingOperation)
	}
	if intent.Mode == "final" && (intent.Offset != 0 || intent.Size != m.Size) {
		return Part{}, ErrInvalid
	}
	if intent.Offset > m.Size || intent.Size > m.Size-intent.Offset {
		return Part{}, ErrInvalid
	}
	var sources []Part
	for _, p := range m.Parts {
		if p.ID == intent.Target {
			return Part{}, ErrInvalid
		}
		if p.Offset < intent.Offset+intent.Size && p.Offset+p.Size > intent.Offset {
			sources = append(sources, p)
		}
	}
	g, err := PlanFinalAt(sources, intent.Offset, intent.Size)
	if err != nil {
		return Part{}, err
	}
	// Validate the complete source content before trusting the output.
	h := sha256.New()
	buf := make([]byte, bufferBytes)
	level := 0
	for _, p := range g.Parts {
		if err := ctx.Err(); err != nil {
			return Part{}, err
		}
		reader, err := s.Open(ctx, p.ID)
		if err != nil {
			return Part{}, fmt.Errorf("source read failed: %w", err)
		}
		partHash := sha256.New()
		n, readErr := io.CopyBuffer(io.MultiWriter(h, partHash), io.LimitReader(reader, p.Size+1), buf)
		closeErr := reader.Close()
		if readErr != nil {
			return Part{}, fmt.Errorf("source read failed: %w", readErr)
		}
		if closeErr != nil {
			return Part{}, fmt.Errorf("source close failed: %w", closeErr)
		}
		if n != p.Size || hex.EncodeToString(partHash.Sum(nil)) != p.SHA256 {
			return Part{}, ErrCorrupt
		}
		if p.Level > level {
			level = p.Level
		}
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	outputDigest := hex.EncodeToString(h.Sum(nil))
	if err := s.Verify(ctx, intent.Target, g.Size, outputDigest); err != nil {
		return Part{}, fmt.Errorf("%w: pending cloud output was not verified: %v", ErrUnverified, err)
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	result := Part{ID: intent.Target, Offset: g.Offset, Size: g.Size, SHA256: outputDigest, Level: level + 1, Verified: true}

	// Recheck that the local manifest has not changed during the potentially
	// long readback. No cloud operation is repeated if this check fails.
	current, err := Load(manifestPath)
	if err != nil {
		return Part{}, err
	}
	now, err := ManifestDigest(current)
	if err != nil {
		return Part{}, err
	}
	if now != intent.ManifestSHA256 {
		return Part{}, fmt.Errorf("%w: manifest changed during read-only verification", ErrPendingOperation)
	}
	latestIntent, err := InspectIntent(manifestPath)
	if err != nil || latestIntent != intent {
		return Part{}, ErrPendingOperation
	}
	if intent.Mode == "final" {
		current.Parts = []Part{result}
	} else if err := current.ReplaceGroup(g, result); err != nil {
		return Part{}, err
	}
	if err := SaveAtomic(manifestPath, current); err != nil {
		return Part{}, err
	}
	if err := CompleteIntent(manifestPath, intent, result); err != nil {
		return Part{}, err
	}
	return result, nil
}

var _ ReadOnlyStore = (*SberDiskStore)(nil)
