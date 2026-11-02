package chunkmerge

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func quotaFixture(t *testing.T) (string, SparseStageSpec) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "private-root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(make([]byte, 8192))
	return root, SparseStageSpec{Version: 1, Offset: 1024, Size: 8192,
		SHA256: hex.EncodeToString(digest[:]), BlockBytes: 4096}
}
func TestV62ReserveBeforeWritesAndRejectOverQuota(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux quota gate")
	}
	root, spec := quotaFixture(t)
	const budget = 2 * 8192
	first, err := InitializeSparseStageWithQuota(root, "stage-alpha", spec, budget, DefaultStageLimit)
	if err != nil || first.ReservedBytes != spec.Size || first.AvailableBytes != spec.Size ||
		first.ActiveStages != 1 {
		t.Fatalf("first admission %+v %v", first, err)
	}
	if _, err := os.Stat(sparseSpecPath(filepath.Join(root, "stage-alpha"))); err != nil {
		t.Fatal(err)
	}
	// Reservation is FULL chunk size even before the first block arrives.
	second, err := InitializeSparseStageWithQuota(root, "stage-beta", spec, budget, DefaultStageLimit)
	if err != nil || second.ReservedBytes != budget || second.AvailableBytes != 0 {
		t.Fatalf("second admission %+v %v", second, err)
	}
	if _, err := InitializeSparseStageWithQuota(root, "stage-gamma", spec, budget, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
		t.Fatalf("third stage exceeded budget: %v", err)
	}
	current, err := InspectSparseRootQuota(root, budget)
	if err != nil || current.ActiveStages != 2 || current.AvailableBytes != 0 {
		t.Fatalf("quota status incorrect %+v %v", current, err)
	}
	if _, err := os.Stat(filepath.Join(root, "stage-gamma")); !os.IsNotExist(err) {
		t.Fatalf("failed admission created stage: %v", err)
	}
}
func TestV62PrunedStageFreesReservationButRetainsGuard(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux quota gate")
	}
	root, spec := quotaFixture(t)
	if _, err := InitializeSparseStageWithQuota(root, "stage-first", spec, spec.Size, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "stage-first")
	// Test-only simulation of a completed v61 prune: stage block files
	// are absent because no blocks arrived, metadata is removed, guard remains.
	if err := os.Remove(sparseSpecPath(dir)); err != nil {
		t.Fatal(err)
	}
	free, err := InspectSparseRootQuota(root, spec.Size)
	if err != nil || free.PrunedStages != 1 || free.ReservedBytes != 0 || free.AvailableBytes != spec.Size {
		t.Fatalf("pruned quota not reclaimed: %+v %v", free, err)
	}
	admitted, err := InitializeSparseStageWithQuota(root, "stage-next", spec, spec.Size, DefaultStageLimit)
	if err != nil || admitted.ActiveStages != 1 || admitted.PrunedStages != 1 {
		t.Fatalf("reclaimed capacity unavailable %+v %v", admitted, err)
	}
	if _, err := os.Stat(sparseGuard(dir) + ".guard"); err != nil {
		t.Fatal("stable old lock unexpectedly deleted", err)
	}
}
func TestV62RejectsUnknownFilesSymlinksAndOrphanDirs(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux quota gate")
	}
	root, spec := quotaFixture(t)
	if err := os.WriteFile(filepath.Join(root, "unknown.data"), []byte("not accounted"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSparseRootQuota(root, 1<<20); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unaccounted file ignored %v", err)
	}
	if err := os.Remove(filepath.Join(root, "unknown.data")); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(root, ".quota-initializing-dead")
	if err := os.Mkdir(orphan, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeSparseStageWithQuota(root, "stage-new", spec, 1<<20, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
		t.Fatalf("orphan temporary admitted future stages %v", err)
	}
	if err := os.Remove(orphan); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "stage-malicious")
	if err := os.Symlink(filepath.Join(t.TempDir(), "outside"), link); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSparseRootQuota(root, 1<<20); !errors.Is(err, ErrInvalid) {
		t.Fatalf("symlink admitted %v", err)
	}
}
func TestV62RejectsUnsafeNameCapacityAndDuplicates(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux quota gate")
	}
	root, spec := quotaFixture(t)
	for _, name := range []string{"", "stage-x", "../escape", "stage-../bad", "stage-x y", "Stage-ok", ".quota-initializing-01"} {
		if _, err := InitializeSparseStageWithQuota(root, name, spec, 1<<20, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
			t.Fatalf("unsafe name %q accepted: %v", name, err)
		}
	}
	if _, err := InitializeSparseStageWithQuota(root, "stage-okay", spec, spec.Size-1, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
		t.Fatalf("insufficient budget accepted: %v", err)
	}
	if _, err := InitializeSparseStageWithQuota(root, "stage-okay", spec, spec.Size, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeSparseStageWithQuota(root, "stage-okay", spec, spec.Size*2, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate destination overwritten: %v", err)
	}
}
func TestV62QuotaGuardSerializesAdmissions(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux quota gate")
	}
	root, spec := quotaFixture(t)
	lock, err := AcquireManifestLock(quotaGuard(root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeSparseStageWithQuota(root, "stage-one", spec, 1<<20, DefaultStageLimit); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("admission ignored held guard: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeSparseStageWithQuota(root, "stage-one", spec, 1<<20, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
}
func TestV62HardExitPreservesAdmissionReservation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux quota gate")
	}
	const env = "V62_EXIT_QUOTA_ROOT"
	if root := os.Getenv(env); root != "" {
		d := sha256.Sum256(make([]byte, 8192))
		spec := SparseStageSpec{Version: 1, Size: 8192, SHA256: hex.EncodeToString(d[:]), BlockBytes: 4096}
		if _, err := InitializeSparseStageWithQuota(root, "stage-child", spec, 8192, DefaultStageLimit); err != nil {
			os.Exit(71)
		}
		os.Exit(0)
	}
	root, _ := quotaFixture(t)
	child := exec.Command(os.Args[0], "-test.run=^TestV62HardExitPreservesAdmissionReservation$")
	child.Env = append(os.Environ(), env+"="+root)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child failed: %v %s", err, out)
	}
	status, err := InspectSparseRootQuota(root, 8192)
	if err != nil || status.ActiveStages != 1 || status.ReservedBytes != 8192 {
		t.Fatalf("lost reserved stage after exit: %+v %v", status, err)
	}
}
