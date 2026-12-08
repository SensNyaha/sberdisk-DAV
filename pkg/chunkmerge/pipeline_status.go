package chunkmerge

import (
	"context"
	"errors"
	"os"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// SparsePipelineStatus is a local-only, non-secret overview. It does not
// claim that a remote object is immutable or that an upload is safe to retry.
// In particular, an empty journal is NOT proof that no remote session exists.
type SparsePipelineStatus struct {
	ManifestParts           int
	ManifestVerifiedBytes   int64
	ManifestRemainingBytes  int64
	StageReceivedBytes      int64
	StageTotalBytes         int64
	StagePresentBlocks      int
	StageTotalBlocks        int
	StageReady              bool
	ApplicationPending      bool
	ApplicationPendingMode  string
	ApplicationPendingBytes int64
	SDKPendingCount         int
	SDKPendingBytesKnown    int64
	SDKMissingSourceDigest  int
	SDKOverReviewAge        int
	SDKAlert                bool
	Unresolved              bool
}

// InspectSparsePipelineStatus reads *only local* metadata under their
// existing OS guards. It never accesses the cloud, creates sessions,
// releases quarantine or sets a "safe to upload" flag.
//
// These are separate snapshots, not a distributed atomic transaction.
// An active upload's manifest lock blocks the first phase.
func InspectSparsePipelineStatus(manifestPath, stageDir, root, journalDir string,
	now time.Time) (SparsePipelineStatus, error) {
	var result SparsePipelineStatus
	if now.IsZero() || stageDir == "" || root == "" || journalDir == "" {
		return result, ErrInvalid
	}
	ml, err := AcquireManifestLock(manifestPath)
	if err != nil {
		return result, err
	}
	m, err := Load(manifestPath)
	if err != nil {
		_ = ml.Close()
		return result, err
	}
	progress, err := m.Progress()
	if err != nil {
		_ = ml.Close()
		return result, err
	}
	result.ManifestParts = progress.Parts
	result.ManifestVerifiedBytes = progress.VerifiedBytes
	result.ManifestRemainingBytes = progress.RemainingBytes
	intent, err := InspectIntent(manifestPath)
	switch {
	case err == nil:
		result.ApplicationPending = true
		result.ApplicationPendingMode = intent.Mode
		result.ApplicationPendingBytes = intent.Size
	case errors.Is(err, os.ErrNotExist):
	default:
		_ = ml.Close()
		return SparsePipelineStatus{}, err
	}
	if err := ml.Close(); err != nil {
		return SparsePipelineStatus{}, err
	}
	stage, err := InspectSparseStage(context.Background(), stageDir)
	if err != nil {
		return SparsePipelineStatus{}, err
	}
	result.StageReceivedBytes = stage.ReceivedBytes
	result.StageTotalBytes = stage.Size
	result.StagePresentBlocks = stage.Present
	result.StageTotalBlocks = stage.Blocks
	result.StageReady = stage.Ready
	journal, err := sdk.InspectSandboxQuarantineHealth(root, journalDir, now, time.Hour, 0)
	if err != nil {
		return SparsePipelineStatus{}, err
	}
	result.SDKPendingCount = journal.PendingTotal
	result.SDKPendingBytesKnown = journal.PendingBytesKnown
	result.SDKMissingSourceDigest = journal.MissingSourceSHA256
	result.SDKOverReviewAge = journal.OverReviewAge
	result.SDKAlert = journal.Alert
	result.Unresolved = result.ApplicationPending || journal.PendingTotal > 0
	return result, nil
}
