package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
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
	if w == nil || w.journal == nil {
		return UploadVerification{}, ErrWriteContractUnverified
	}
	if w.root == "/" {
		_, result, err := w.c.InspectAccountPendingUploadVerified(ctx, w.journal.dir, full, math.MaxInt64)
		return result, err
	}
	_, result, err := w.c.InspectSandboxPendingUploadVerified(ctx, w.root, w.journal.dir, full, math.MaxInt64)
	return result, err
}

// InspectSandboxPendingUploadVerified checks one durable pending path without
// a SandboxWriter. The download limit is checked against the exact marker
// used for verification. A successful response leaves the marker intact.
func (c *Client) InspectSandboxPendingUploadVerified(ctx context.Context, root, journalDir, full string, maxDownload int64) (PendingUploadInfo, UploadVerification, error) {
	record, err := readPendingForReview(root, journalDir, full, maxDownload)
	if err != nil {
		return PendingUploadInfo{}, UploadVerification{}, err
	}
	result, err := c.inspectUncertainWithDigest(ctx, full, record, record.SourceSHA256)
	if err != nil {
		return PendingUploadInfo{}, UploadVerification{}, err
	}
	if err := checkPendingUnchanged(root, journalDir, full, record); err != nil {
		return PendingUploadInfo{}, UploadVerification{}, err
	}
	return record, result, nil
}

// InspectAccountPendingUploadVerified performs the same bounded GET-only
// check as the sandbox inspector; it cannot clear or replay the upload.
func (c *Client) InspectAccountPendingUploadVerified(ctx context.Context, journalDir, full string, maxDownload int64) (PendingUploadInfo, UploadVerification, error) {
	record, err := ReadAccountPendingUpload(journalDir, full)
	if err != nil {
		return PendingUploadInfo{}, UploadVerification{}, err
	}
	if maxDownload < 0 || record.ExpectedSize > maxDownload {
		return PendingUploadInfo{}, UploadVerification{}, errors.New("pending upload exceeds configured read-only download limit")
	}
	result, err := c.inspectUncertainWithDigest(ctx, full, record, record.SourceSHA256)
	if err != nil {
		return PendingUploadInfo{}, UploadVerification{}, err
	}
	latest, err := ReadAccountPendingUpload(journalDir, full)
	if err != nil {
		return PendingUploadInfo{}, UploadVerification{}, err
	}
	if latest != record {
		return PendingUploadInfo{}, UploadVerification{}, errors.New("pending journal changed during read-only reconciliation")
	}
	return record, result, nil
}

func readPendingForReview(root, journalDir, full string, maxDownload int64) (PendingUploadInfo, error) {
	record, err := ReadSandboxPendingUpload(root, journalDir, full)
	if err != nil {
		return PendingUploadInfo{}, err
	}
	if maxDownload < 0 || record.ExpectedSize > maxDownload {
		return PendingUploadInfo{}, errors.New("pending upload exceeds configured read-only download limit")
	}
	return record, nil
}

func checkPendingUnchanged(root, journalDir, full string, record PendingUploadInfo) error {
	latest, err := ReadSandboxPendingUpload(root, journalDir, full)
	if err != nil {
		return err
	}
	if latest.Version != record.Version || latest.PathDigest != record.PathDigest ||
		latest.ExpectedSize != record.ExpectedSize || latest.SourceSHA256 != record.SourceSHA256 ||
		latest.OwnerSHA256 != record.OwnerSHA256 || latest.MultipartAcknowledged != record.MultipartAcknowledged ||
		!latest.CreatedAt.Equal(record.CreatedAt) {
		return errors.New("pending journal changed during read-only reconciliation")
	}
	return nil
}

// inspectUncertainWithDigest performs ONLY metadata GET and bounded download.
// The candidate digest, if supplied, has been validated against the journal
// by the caller. A match must never automatically release quarantine.
func (c *Client) inspectUncertainWithDigest(ctx context.Context, full string, record PendingUploadInfo, sourceDigest string) (UploadVerification, error) {
	return c.inspectExactUpload(ctx, full, record, sourceDigest, 0)
}

func (c *Client) inspectExactUpload(ctx context.Context, full string, record PendingUploadInfo, sourceDigest string, expectedID int64) (UploadVerification, error) {
	result := UploadVerification{
		Status:       UploadVerificationNoLocalDigest,
		ExpectedSize: record.ExpectedSize,
		SourceSHA256: sourceDigest,
	}
	// The size is unknown for old v11 records. They still remain blocked.
	if record.ExpectedSize < 0 {
		return result, nil
	}
	obj, err := c.Find(ctx, full)
	if IsPathMissing(err) {
		result.Status = UploadVerificationNotVisible
		return result, nil
	}
	if err != nil {
		return UploadVerification{}, err
	}
	if obj.IsFolder || obj.ID <= 0 || (expectedID > 0 && obj.ID != expectedID) || obj.Bytes != record.ExpectedSize ||
		!recoveryEntryMatchesPath(obj, full) {
		result.Status = UploadVerificationWrongMetadata
		return result, nil
	}
	if sourceDigest == "" {
		// A dropped source stream cannot be hashed retrospectively.
		return result, nil
	}
	response, err := c.downloadForReadback(ctx, full, obj)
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
	fresh, err := c.Find(ctx, full)
	if IsPathMissing(err) {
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

func (c *Client) downloadForReadback(ctx context.Context, full string, obj Entry) (DownloadResponse, error) {
	if obj.DownloadURL == "" {
		return c.Download(ctx, obj.ID, 0)
	}
	resp, err := c.DownloadURL(ctx, obj.DownloadURL, 0)
	if !IsStatus(err, http.StatusUnauthorized) && !IsStatus(err, http.StatusForbidden) {
		return resp, err
	}
	// Signed download links can expire. Refresh metadata once; never
	// accept a changed object ID and never POST to obtain another URL.
	fresh, getErr := c.Find(ctx, full)
	if getErr != nil {
		return DownloadResponse{}, getErr
	}
	if fresh.ID != obj.ID || fresh.IsFolder || fresh.Bytes != obj.Bytes || fresh.DownloadURL == "" ||
		!recoveryEntryMatchesPath(fresh, full) {
		return DownloadResponse{}, errors.New("cloud object changed while verifying")
	}
	return c.DownloadURL(ctx, fresh.DownloadURL, 0)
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
