package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math"
)

// CandidateReviewStatus is not an instruction to retry or release a
// quarantined path. A VFS disk cache is only a candidate for the bytes
// originally sent: its content can be modified after the first failure.
type CandidateReviewStatus string

const (
	CandidateUnprovenOrigin CandidateReviewStatus = "candidate_origin_unproven"
	CandidateMatchesJournal CandidateReviewStatus = "candidate_matches_recorded_source_sha256"
	CandidateSizeMismatch   CandidateReviewStatus = "candidate_size_mismatch"
	CandidateDigestMismatch CandidateReviewStatus = "candidate_conflicts_with_journal_sha256"
)

type UploadCandidateReview struct {
	Pending              PendingUploadInfo     `json:"pending"`
	CandidateStatus      CandidateReviewStatus `json:"candidateStatus"`
	CandidateSize        int64                 `json:"candidateSize"`
	CandidateSHA256      string                `json:"candidateSha256,omitempty"`
	Cloud                *UploadVerification   `json:"cloud,omitempty"`
	QuarantineRetained   bool                  `json:"quarantineRetained"`
	ManualReviewRequired bool                  `json:"manualReviewRequired"`
}

// InspectUncertainUploadWithCandidate is a strictly read-only
// reconciliation aid. It hashes at most ExpectedSize+1 bytes of the
// caller-supplied LOCAL candidate, then performs only GET/list and a
// bounded download of the remote object. It NEVER writes to the journal,
// retries an upload or clears a marker, regardless of the result.
//
// If the original session failed before any file bytes were read,
// SourceSHA256 in the journal is missing. Therefore an identical remote
// digest proves a match with this LOCAL candidate, NOT with the bytes
// of the original upload/session. This cannot authorize automatic retry.
func (w *SandboxWriter) InspectUncertainUploadWithCandidate(ctx context.Context, full string, local io.Reader) (UploadCandidateReview, error) {
	if w == nil || w.journal == nil {
		return UploadCandidateReview{}, ErrWriteContractUnverified
	}
	return w.c.InspectSandboxPendingUploadWithCandidate(ctx, w.root, w.journal.dir, full, local, math.MaxInt64)
}

// InspectSandboxPendingUploadWithCandidate performs the candidate review
// without a writer and checks the read limit against the marker in use.
func (c *Client) InspectSandboxPendingUploadWithCandidate(ctx context.Context, root, journalDir, full string, local io.Reader, maxDownload int64) (UploadCandidateReview, error) {
	if local == nil {
		return UploadCandidateReview{}, ErrWriteContractUnverified
	}
	record, err := readPendingForReview(root, journalDir, full, maxDownload)
	if err != nil {
		return UploadCandidateReview{}, err
	}
	if record.Version != 2 || record.ExpectedSize < 0 {
		return UploadCandidateReview{}, errors.New("candidate review requires v2 journal with known expected size")
	}
	result := UploadCandidateReview{Pending: record, ManualReviewRequired: true}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	digest := sha256.New()
	n, err := io.Copy(digest, io.LimitReader(local, uploadSizePlusOne(record.ExpectedSize)))
	if err != nil {
		return result, err
	}
	result.CandidateSize = n
	result.CandidateSHA256 = hex.EncodeToString(digest.Sum(nil))
	if n != record.ExpectedSize {
		result.CandidateStatus = CandidateSizeMismatch
	} else if record.SourceSHA256 != "" && result.CandidateSHA256 != record.SourceSHA256 {
		result.CandidateStatus = CandidateDigestMismatch
	} else {
		result.CandidateStatus = CandidateUnprovenOrigin
		if record.SourceSHA256 != "" {
			result.CandidateStatus = CandidateMatchesJournal
		}
		cloud, err := c.inspectUncertainWithDigest(ctx, full, record, result.CandidateSHA256)
		if err != nil {
			return result, err
		}
		result.Cloud = &cloud
	}
	// Re-read after the potentially long download. External changes to the
	// quarantine must be surfaced as errors, never silently accepted.
	if err := checkPendingUnchanged(root, journalDir, full, record); err != nil {
		return result, err
	}
	result.QuarantineRetained = true
	return result, nil
}
