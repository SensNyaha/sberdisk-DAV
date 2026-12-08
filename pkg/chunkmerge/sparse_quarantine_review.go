package chunkmerge

import (
	"context"
	"errors"
	"io"
	"os"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// SparseQuarantineReview is a privacy-safe, strictly READ-ONLY diagnostic.
// It NEVER authorizes retry, mutation, journal deletion, or release.
//
// SDKQuarantine values:
//
//	recorded_match: SDK marker has same size and trusted source digest
//	recorded_unknown_source: marker exists but lacks a source digest
//	recorded_conflict: marker size or digest conflicts with app intent
//	not_recorded: no SDK marker for this path (not proof of no session)
//
// CloudVerification values:
//
//	verified: remote target matches trusted size and SHA256 right now
//	not_verified: remote GET failed or bytes did not match
//	not_checked: untrusted/incomplete local state or SDK conflict
type SparseQuarantineReview struct {
	PendingMode          string
	PendingBytes         int64
	LocalSourceVerified  bool
	SDKQuarantine        string
	SDKPendingTotal      int
	CloudVerification    string
	ManualReviewRequired bool
}

// ReviewSparseUploadQuarantine reads the exact app intent, independently
// verifies the complete local stage, correlates the matching SDK journal
// marker and optionally GET+hashes the remote target. No writable SDK
// interface is accepted; every result retains ManualReviewRequired=true.
//
// All operations are guarded against cooperative manifest/stage writers.
// The SDK journal cannot be transactionally locked with those guards;
// a matching marker is re-read and compared after cloud verification.
func ReviewSparseUploadQuarantine(ctx context.Context, manifestPath, stageDir, root, journalDir string,
	s ReadOnlyStore, maxBytes int64) (SparseQuarantineReview, error) {
	result := SparseQuarantineReview{
		SDKQuarantine:        "not_recorded",
		CloudVerification:    "not_checked",
		ManualReviewRequired: true,
	}
	if s == nil || maxBytes <= 0 || journalDir == "" || stageDir == "" {
		return result, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	lock, err := AcquireManifestLock(manifestPath)
	if err != nil {
		return result, err
	}
	defer lock.Close()

	intent, err := InspectIntent(manifestPath)
	if err != nil {
		return result, err
	}
	if intent.Mode != "stage-upload" || intent.Size > maxBytes ||
		validateStageUploadTarget(intent.Target, root) != nil {
		return result, ErrInvalid
	}
	m, err := Load(manifestPath)
	if err != nil {
		return result, err
	}
	digest, err := ManifestDigest(m)
	if err != nil {
		return result, err
	}
	if digest != intent.ManifestSHA256 {
		return result, ErrPendingOperation
	}
	part := Part{ID: intent.Target, Offset: intent.Offset, Size: intent.Size,
		SHA256: intent.SHA256, Verified: true}
	if err := validateStageCandidate(m, part); err != nil {
		return result, err
	}
	result.PendingMode = intent.Mode
	result.PendingBytes = intent.Size

	reader, spec, err := OpenSparseVerifiedReader(ctx, stageDir)
	if err != nil {
		return result, err
	}
	// Hold the stage guard through the remote readback and the final
	// journal consistency check; cooperating append/replacement is blocked.
	defer reader.Close()
	if spec.Offset != part.Offset || spec.Size != part.Size || spec.SHA256 != part.SHA256 {
		_ = reader.Close()
		return result, ErrCorrupt
	}
	_, readErr := io.Copy(io.Discard, reader)
	if readErr != nil {
		return result, readErr
	}
	result.LocalSourceVerified = true

	// Read the complete local journal first so an unrelated/corrupt
	// marker cannot be hidden just because this target's marker exists.
	pending, err := sdk.ListSandboxPendingUploads(root, journalDir)
	if err != nil {
		return result, err
	}
	result.SDKPendingTotal = len(pending)

	marker, err := sdk.ReadSandboxPendingUpload(root, journalDir, intent.Target)
	hadMarker := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	if hadMarker {
		if marker.Version != 2 || marker.ExpectedSize != intent.Size ||
			(marker.SourceSHA256 != "" && marker.SourceSHA256 != intent.SHA256) {
			result.SDKQuarantine = "recorded_conflict"
			return result, nil // never GET when the journals disagree
		}
		result.SDKQuarantine = "recorded_unknown_source"
		if marker.SourceSHA256 != "" {
			result.SDKQuarantine = "recorded_match"
		}
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := s.Verify(ctx, intent.Target, intent.Size, intent.SHA256); err != nil {
		if e := ctx.Err(); e != nil {
			return result, e
		}
		result.CloudVerification = "not_verified"
	} else {
		result.CloudVerification = "verified"
	}

	// Re-read both journals after potentially lengthy network activity.
	// Never return a trusted classification based on stale local data.
	latestIntent, err := InspectIntent(manifestPath)
	if err != nil || latestIntent != intent {
		return result, ErrPendingOperation
	}
	latestManifest, err := Load(manifestPath)
	if err != nil {
		return result, err
	}
	latestDigest, err := ManifestDigest(latestManifest)
	if err != nil {
		return result, err
	}
	if latestDigest != intent.ManifestSHA256 {
		return result, ErrPendingOperation
	}
	latestPending, err := sdk.ListSandboxPendingUploads(root, journalDir)
	if err != nil {
		return result, err
	}
	if len(latestPending) != len(pending) {
		return result, ErrPendingOperation
	}
	latestMarker, err := sdk.ReadSandboxPendingUpload(root, journalDir, intent.Target)
	if hadMarker {
		if err != nil || latestMarker != marker {
			return result, ErrPendingOperation
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, ErrPendingOperation
	}
	if err := reader.Close(); err != nil {
		return result, err
	}
	return result, nil
}
