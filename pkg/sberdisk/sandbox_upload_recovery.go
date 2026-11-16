package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
)

// UploadVerificationStatus is a READ-ONLY observation. No status allows
// automatic retry, server session cancellation, or quarantine clearing.
type UploadVerificationStatus string

const (
	UploadVerificationNotVisible        UploadVerificationStatus = "not_visible"
	UploadVerificationWrongMetadata     UploadVerificationStatus = "metadata_mismatch"
	UploadVerificationNoLocalDigest     UploadVerificationStatus = "source_checksum_unavailable"
	UploadVerificationMismatch          UploadVerificationStatus = "content_mismatch"
	UploadVerificationChangedDuringRead UploadVerificationStatus = "object_changed_during_readback"
	UploadVerificationMatch             UploadVerificationStatus = "content_sha256_verified"
)

// UploadVerification holds only non-secret diagnostics for an operator.
// The raw cloud path is deliberately absent.
type UploadVerification struct {
	Status           UploadVerificationStatus `json:"status"`
	ExpectedSize     int64                    `json:"expectedSize"`
	SourceSHA256     string                   `json:"sourceSha256,omitempty"`
	DownloadedSHA256 string                   `json:"downloadedSha256,omitempty"`
}

// InspectUncertainUploadVerified performs GET/list and (when a complete
// source digest is available) one bounded, independent cloud download.
// It never creates sessions, retries POST, modifies objects, or clears
// the journal marker. Legacy v11 entries have no size/hash and cannot
// be automatically content-verified.
func (w *SandboxWriter) InspectUncertainUploadVerified(ctx context.Context, full string) (UploadVerification, error) {
	if !w.scope(full) || full == w.root || w.journal == nil {
		return UploadVerification{}, ErrWriteContractUnverified
	}
	record, err := w.journal.info(full)
	if err != nil {
		return UploadVerification{}, err
	}
	return w.inspectUncertainWithDigest(ctx, full, record, record.SourceSHA256)
}

// inspectUncertainWithDigest performs ONLY metadata GET and bounded download.
// The candidate digest, if supplied, has been validated against the journal
// by the caller. A match must never automatically release quarantine.
func (w *SandboxWriter) inspectUncertainWithDigest(ctx context.Context, full string, record PendingUploadInfo, sourceDigest string) (UploadVerification, error) {
	result := UploadVerification{
		Status:       UploadVerificationNoLocalDigest,
		ExpectedSize: record.ExpectedSize,
		SourceSHA256: sourceDigest,
	}
	// The size is unknown for old v11 records. They still remain blocked.
	if record.ExpectedSize < 0 {
		return result, nil
	}
	obj, err := w.c.Find(ctx, full)
	if IsStatus(err, http.StatusNotFound) {
		result.Status = UploadVerificationNotVisible
		return result, nil
	}
	if err != nil {
		return UploadVerification{}, err
	}
	if obj.IsFolder || obj.ID <= 0 || obj.Bytes != record.ExpectedSize ||
		!recoveryEntryMatchesPath(obj, full) {
		result.Status = UploadVerificationWrongMetadata
		return result, nil
	}
	if sourceDigest == "" {
		// A dropped source stream cannot be hashed retrospectively.
		return result, nil
	}
	response, err := w.downloadForReadback(ctx, full, obj)
	if err != nil {
		return UploadVerification{}, err
	}
	// Hash via streaming without materializing a whole cloud file in RAM.
	// The caller's context bounds work; CLI tools separately enforce
	// the operator-configured maximum readback size.
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(response.Body, uploadSizePlusOne(record.ExpectedSize)))
	closeErr := response.Body.Close()
	if err != nil || closeErr != nil {
		return UploadVerification{}, fmt.Errorf("read-only recovery download failed: %w", errors.Join(err, closeErr))
	}
	result.DownloadedSHA256 = hex.EncodeToString(hash.Sum(nil))
	if n != record.ExpectedSize || result.DownloadedSHA256 != sourceDigest {
		result.Status = UploadVerificationMismatch
		return result, nil
	}
	// A stable digest alone is not sufficient when the provider can
	// replace/repoint a file while we read it. Re-check identity and
	// revision metadata using GET, never a mutation.
	fresh, err := w.c.Find(ctx, full)
	if IsStatus(err, http.StatusNotFound) {
		result.Status = UploadVerificationChangedDuringRead
		return result, nil
	}
	if err != nil {
		return UploadVerification{}, err
	}
	if fresh.IsFolder || fresh.ID != obj.ID || fresh.Bytes != obj.Bytes ||
		!recoveryEntryMatchesPath(fresh, full) ||
		(obj.ChangedAt != "" && fresh.ChangedAt != obj.ChangedAt) ||
		(obj.CreatedAt != "" && fresh.CreatedAt != obj.CreatedAt) {
		result.Status = UploadVerificationChangedDuringRead
		return result, nil
	}
	result.Status = UploadVerificationMatch
	return result, nil
}

func (w *SandboxWriter) downloadForReadback(ctx context.Context, full string, obj Entry) (DownloadResponse, error) {
	if obj.DownloadURL == "" {
		return w.c.Download(ctx, obj.ID, 0)
	}
	resp, err := w.c.DownloadURL(ctx, obj.DownloadURL, 0)
	if !IsStatus(err, http.StatusUnauthorized) && !IsStatus(err, http.StatusForbidden) {
		return resp, err
	}
	// Signed download links can expire. Refresh metadata once; never
	// accept a changed object ID and never POST to obtain another URL.
	fresh, getErr := w.c.Find(ctx, full)
	if getErr != nil {
		return DownloadResponse{}, getErr
	}
	if fresh.ID != obj.ID || fresh.IsFolder || fresh.Bytes != obj.Bytes || fresh.DownloadURL == "" ||
		!recoveryEntryMatchesPath(fresh, full) {
		return DownloadResponse{}, errors.New("cloud object changed while verifying")
	}
	return w.c.DownloadURL(ctx, fresh.DownloadURL, 0)
}

// Find selects the exact basename from the requested parent listing.
// Actual /files entries report filePath as that PARENT, unlike upload
// session responses, which contain the full destination. Retain support
// for empty/full metadata used by older responses and offline fixtures,
// but never accept an unrelated parent or a different basename.
func recoveryEntryMatchesPath(e Entry, full string) bool {
	return e.Name == path.Base(full) &&
		(e.FilePath == "" || e.FilePath == full || e.FilePath == path.Dir(full))
}
