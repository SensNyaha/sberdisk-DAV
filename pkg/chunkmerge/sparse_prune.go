package chunkmerge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// SparsePruneAssessment proves that one exact verified cloud part is
// durably recorded and the matching local stage can be considered for
// deletion. It is NOT a guarantee that a provider object stays immutable.
type SparsePruneAssessment struct {
	Bytes                  int64
	Blocks                 int
	CloudReadbackVerified  bool
	ManifestRecordVerified bool
	NoLocalPending         bool
	NoSDKPending           bool
}

// CheckSparsePruneEligible performs an independent read-only cloud GET,
// without touching local staged data or any quarantine journal.
// Rejects any SDK pending marker, including those for unrelated objects.
func CheckSparsePruneEligible(ctx context.Context, manifestPath, stageDir, root, journalDir string,
	s ReadOnlyStore, maxBytes int64) (SparsePruneAssessment, error) {
	return inspectSparsePrune(ctx, manifestPath, stageDir, root, journalDir, s, maxBytes, false)
}

// PruneVerifiedSparseStage DELETES local block files and sparse.json only
// after a complete independent cloud verification, exact manifest record,
// both empty pending barriers, and an explicit caller approval. The
// operation refuses Windows and non-local/network filesystem guarantees.
// It never modifies cloud objects or either upload journal.
//
// A process crash midway through deletion can leave an incomplete local
// stage; the remote verified manifest record remains intact. No automatic
// second deletion or remote upload is ever attempted.
func PruneVerifiedSparseStage(ctx context.Context, manifestPath, stageDir, root, journalDir string,
	s ReadOnlyStore, maxBytes int64, approveLocalPrune bool) (SparsePruneAssessment, error) {
	if !approveLocalPrune {
		return SparsePruneAssessment{}, ErrInvalid
	}
	return inspectSparsePrune(ctx, manifestPath, stageDir, root, journalDir, s, maxBytes, true)
}

func inspectSparsePrune(ctx context.Context, manifestPath, stageDir, root, journalDir string,
	s ReadOnlyStore, maxBytes int64, prune bool) (SparsePruneAssessment, error) {
	var result SparsePruneAssessment
	if s == nil || maxBytes <= 0 || stageDir == "" || journalDir == "" ||
		runtime.GOOS != "linux" {
		return result, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	manifestLock, err := AcquireManifestLock(manifestPath)
	if err != nil {
		return result, err
	}
	defer manifestLock.Close()
	stageLock, err := AcquireManifestLock(sparseGuard(stageDir))
	if err != nil {
		return result, err
	}
	defer stageLock.Close()

	if err := refusePending(manifestPath); err != nil {
		return result, err
	}
	m, err := Load(manifestPath)
	if err != nil {
		return result, err
	}
	manifestHash, err := ManifestDigest(m)
	if err != nil {
		return result, err
	}
	spec, err := loadSparseSpec(stageDir)
	if err != nil {
		return result, err
	}
	if spec.Size > maxBytes {
		return result, ErrInvalid
	}
	stage, err := inspectSparseLocked(ctx, stageDir, spec, true)
	if err != nil {
		return result, err
	}
	if !stage.Ready {
		return result, ErrInvalid
	}
	if spec.Offset > m.Size || spec.Size > m.Size-spec.Offset {
		return result, ErrInvalid
	}

	// Only a level-zero exact original part in the verified manifest
	// qualifies; a compacted group or merely overlapping range does not.
	var part Part
	count := 0
	for _, candidate := range m.Parts {
		if candidate.Offset == spec.Offset && candidate.Size == spec.Size &&
			candidate.SHA256 == spec.SHA256 && candidate.Verified && candidate.Level == 0 &&
			validateStageUploadTarget(candidate.ID, root) == nil {
			part = candidate
			count++
		}
	}
	if count != 1 {
		return result, ErrInvalid
	}

	// No SDK pending marker of ANY path may exist. The SDK journal is
	// a separate failure barrier and does not share the manifest lock.
	if err := requireEmptySDKPruneJournal(root, journalDir); err != nil {
		return result, err
	}

	// No unknown files can be deleted or ignored during cleanup.
	if err := checkSparsePruneDirectory(stageDir, spec); err != nil {
		return result, err
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := s.Verify(ctx, part.ID, part.Size, part.SHA256); err != nil {
		return result, errors.Join(ErrUnverified, err)
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}

	// Recheck after network access before unlinking any local bytes.
	if err := refusePending(manifestPath); err != nil {
		return result, err
	}
	current, err := Load(manifestPath)
	if err != nil {
		return result, err
	}
	freshHash, err := ManifestDigest(current)
	if err != nil {
		return result, err
	}
	if freshHash != manifestHash {
		return result, ErrPendingOperation
	}
	if err := requireEmptySDKPruneJournal(root, journalDir); err != nil {
		return result, err
	}
	if err := checkSparsePruneDirectory(stageDir, spec); err != nil {
		return result, err
	}

	result = SparsePruneAssessment{
		Bytes: spec.Size, Blocks: sparseBlockCount(spec),
		CloudReadbackVerified: true, ManifestRecordVerified: true,
		NoLocalPending: true, NoSDKPending: true,
	}
	if !prune {
		return result, nil
	}
	for i := 0; i < sparseBlockCount(spec); i++ {
		if err := os.Remove(sparseBlockPath(stageDir, i)); err != nil {
			return SparsePruneAssessment{}, fmt.Errorf("partial local stage cleanup; manual inspection required: %w", err)
		}
	}
	if err := syncDirectory(stageDir); err != nil {
		return SparsePruneAssessment{}, err
	}
	// Only remove the stage descriptor once every local block is gone.
	if err := os.Remove(sparseSpecPath(stageDir)); err != nil {
		return SparsePruneAssessment{}, fmt.Errorf("stage metadata cleanup incomplete: %w", err)
	}
	if err := syncDirectory(stageDir); err != nil {
		return SparsePruneAssessment{}, err
	}
	return result, nil
}

func requireEmptySDKPruneJournal(root, journalDir string) error {
	markers, err := sdk.ListSandboxPendingUploads(root, journalDir)
	if err != nil {
		return err
	}
	if len(markers) > 0 {
		return ErrPendingOperation
	}
	return nil
}

func checkSparsePruneDirectory(dir string, spec SparseStageSpec) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	expected := make(map[string]bool, sparseBlockCount(spec)+2)
	expected["sparse.json"] = true
	expected["sparse.guard"] = true
	for i := 0; i < sparseBlockCount(spec); i++ {
		expected[filepath.Base(sparseBlockPath(dir, i))] = true
	}
	if len(entries) != len(expected) {
		return ErrInvalid
	}
	for _, entry := range entries {
		if !expected[entry.Name()] || !entry.Type().IsRegular() {
			return ErrInvalid
		}
	}
	for i := 0; i < sparseBlockCount(spec); i++ {
		info, err := os.Lstat(sparseBlockPath(dir, i))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
			info.Size() != sparseBlockLength(spec, i) {
			return ErrCorrupt
		}
	}
	return nil
}
