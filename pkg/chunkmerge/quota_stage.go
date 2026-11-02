package chunkmerge

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// SparseQuotaStatus records RESERVED LOGICAL PAYLOAD, not physical blocks.
// All active stages reserve their full expected size even if no pieces have
// arrived. External fragment input files and filesystem metadata are outside
// the budget and require additional free-space headroom.
type SparseQuotaStatus struct {
	LimitBytes     int64
	ReservedBytes  int64
	AvailableBytes int64
	ActiveStages   int
	PrunedStages   int
}

const DefaultSparseRootQuota int64 = 8 << 30
const MaxQuotaStageDirs = 4096

func validQuotaName(name string) bool {
	if !strings.HasPrefix(name, "stage-") || len(name) < 8 || len(name) > 72 {
		return false
	}
	for _, c := range name[6:] {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}
func openPrivateQuotaRoot(root string) error {
	if runtime.GOOS != "linux" || !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return ErrInvalid
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 ||
		info.Mode().Perm()&0077 != 0 {
		return ErrInvalid
	}
	return nil
}
func quotaGuard(root string) string { return filepath.Join(root, "quota-admission") }

// inspectQuotaLocked validates every entry to avoid silently ignoring
// unknown disk consumers. The caller holds quota-admission.guard.
func inspectQuotaLocked(root string, limit int64) (SparseQuotaStatus, error) {
	var status SparseQuotaStatus
	if limit <= 0 || limit > 1<<40 {
		return status, ErrInvalid
	}
	status.LimitBytes = limit
	entries, err := os.ReadDir(root)
	if err != nil {
		return status, err
	}
	if len(entries) > MaxQuotaStageDirs+1 {
		return status, ErrInvalid
	}
	for _, entry := range entries {
		if entry.Name() == "quota-admission.guard" {
			if !entry.Type().IsRegular() {
				return SparseQuotaStatus{}, ErrInvalid
			}
			continue
		}
		if !validQuotaName(entry.Name()) || !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return SparseQuotaStatus{}, fmt.Errorf("%w: unexpected entry in private quota root", ErrInvalid)
		}
		stage := filepath.Join(root, entry.Name())
		info, err := os.Lstat(stage)
		if err != nil {
			return SparseQuotaStatus{}, err
		}
		if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Mode()&os.ModeSymlink != 0 {
			return SparseQuotaStatus{}, ErrInvalid
		}
		metaInfo, err := os.Lstat(sparseSpecPath(stage))
		if os.IsNotExist(err) {
			// After v61 successful prune, only its permanent guard
			// remains. Empty or orphan directories are refused.
			stageEntries, e := os.ReadDir(stage)
			if e != nil {
				return SparseQuotaStatus{}, e
			}
			if len(stageEntries) != 1 || stageEntries[0].Name() != "sparse.guard" ||
				!stageEntries[0].Type().IsRegular() {
				return SparseQuotaStatus{}, ErrInvalid
			}
			status.PrunedStages++
			continue
		}
		if err != nil {
			return SparseQuotaStatus{}, err
		}
		if !metaInfo.Mode().IsRegular() {
			return SparseQuotaStatus{}, ErrInvalid
		}
		spec, err := loadSparseSpec(stage)
		if err != nil {
			return SparseQuotaStatus{}, err
		}
		// Fail closed on foreign files, malformed slot names and types.
		stageEntries, err := os.ReadDir(stage)
		if err != nil {
			return SparseQuotaStatus{}, err
		}
		foundGuard, foundSpec := false, false
		for _, f := range stageEntries {
			if f.Name() == "sparse.guard" {
				foundGuard = true
			}
			if f.Name() == "sparse.json" {
				foundSpec = true
			}
			name := f.Name()
			if name == "sparse.json" || name == "sparse.guard" {
				if !f.Type().IsRegular() {
					return SparseQuotaStatus{}, ErrInvalid
				}
				continue
			}
			if name == ".sparse-writing" {
				if !f.Type().IsRegular() {
					return SparseQuotaStatus{}, ErrInvalid
				}
				tmpInfo, e := f.Info()
				if e != nil || tmpInfo.Size() > MaxFragmentBytes ||
					tmpInfo.Mode().Perm()&0077 != 0 {
					return SparseQuotaStatus{}, ErrInvalid
				}
				continue
			}
			if !strings.HasPrefix(name, "block-") || !f.Type().IsRegular() {
				return SparseQuotaStatus{}, ErrInvalid
			}
			// All committed blocks are fixed five-digit slot names.
			var index int
			if len(name) != 11 {
				return SparseQuotaStatus{}, ErrInvalid
			}
			for i := 6; i < 11; i++ {
				if name[i] < '0' || name[i] > '9' {
					return SparseQuotaStatus{}, ErrInvalid
				}
				index = index*10 + int(name[i]-'0')
			}
			if index >= sparseBlockCount(spec) {
				return SparseQuotaStatus{}, ErrInvalid
			}
			b, e := f.Info()
			if e != nil || b.Size() != sparseBlockLength(spec, index) ||
				b.Mode().Perm()&0077 != 0 {
				return SparseQuotaStatus{}, ErrInvalid
			}
		}
		if !foundGuard || !foundSpec {
			return SparseQuotaStatus{}, ErrInvalid
		}
		if status.ReservedBytes > limit-spec.Size {
			return SparseQuotaStatus{}, ErrInvalid
		}
		status.ReservedBytes += spec.Size
		status.ActiveStages++
	}
	status.AvailableBytes = limit - status.ReservedBytes
	return status, nil
}

// InspectSparseRootQuota is a local-only snapshot of stages CREATED THROUGH
// THE QUOTA GATE. It never invokes cloud operations or deletes any stage.
// Legacy direct sparse-init outside this root is not part of its budget.
func InspectSparseRootQuota(root string, limit int64) (SparseQuotaStatus, error) {
	if err := openPrivateQuotaRoot(root); err != nil {
		return SparseQuotaStatus{}, err
	}
	lock, err := AcquireManifestLock(quotaGuard(root))
	if err != nil {
		return SparseQuotaStatus{}, err
	}
	defer lock.Close()
	return inspectQuotaLocked(root, limit)
}

// InitializeSparseStageWithQuota atomically admits one new local stage and
// reserves its entire expected chunk size BEFORE any blocks can arrive.
// The root OS guard serializes cooperating admissions across processes.
// Existing stage directories are never overwritten. A crash after creating
// an unpublished .quota-initializing directory fails future admissions
// closed until operator review; no automatic data deletion or overwrite.
func InitializeSparseStageWithQuota(root, name string, spec SparseStageSpec,
	limit, perStageLimit int64) (SparseQuotaStatus, error) {
	if err := openPrivateQuotaRoot(root); err != nil {
		return SparseQuotaStatus{}, err
	}
	if !validQuotaName(name) {
		return SparseQuotaStatus{}, ErrInvalid
	}
	if err := validateSparseSpec(spec, perStageLimit); err != nil {
		return SparseQuotaStatus{}, err
	}
	if spec.Size > limit || limit <= 0 {
		return SparseQuotaStatus{}, ErrInvalid
	}
	lock, err := AcquireManifestLock(quotaGuard(root))
	if err != nil {
		return SparseQuotaStatus{}, err
	}
	defer lock.Close()
	status, err := inspectQuotaLocked(root, limit)
	if err != nil {
		return SparseQuotaStatus{}, err
	}
	if spec.Size > status.AvailableBytes || status.ActiveStages+status.PrunedStages >= MaxQuotaStageDirs {
		return SparseQuotaStatus{}, ErrInvalid
	}
	target := filepath.Join(root, name)
	if _, err := os.Lstat(target); err == nil {
		return SparseQuotaStatus{}, ErrInvalid
	} else if !os.IsNotExist(err) {
		return SparseQuotaStatus{}, err
	}
	tmp, err := os.MkdirTemp(root, ".quota-initializing-")
	if err != nil {
		return SparseQuotaStatus{}, err
	}
	// fsync the containing root before writing new stage content.
	if err := syncDirectory(root); err != nil {
		return SparseQuotaStatus{}, err
	}
	if err := InitializeSparseStage(tmp, spec, perStageLimit); err != nil {
		return SparseQuotaStatus{}, fmt.Errorf("unpublished quota stage requires manual inspection: %w", err)
	}
	if err := syncDirectory(tmp); err != nil {
		return SparseQuotaStatus{}, err
	}
	if _, err := os.Lstat(target); err == nil {
		return SparseQuotaStatus{}, ErrInvalid
	} else if !os.IsNotExist(err) {
		return SparseQuotaStatus{}, err
	}
	if err := os.Rename(tmp, target); err != nil {
		return SparseQuotaStatus{}, err
	}
	if err := syncDirectory(root); err != nil {
		return SparseQuotaStatus{}, err
	}
	status.ReservedBytes += spec.Size
	status.AvailableBytes -= spec.Size
	status.ActiveStages++
	return status, nil
}
