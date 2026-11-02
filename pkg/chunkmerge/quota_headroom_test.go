package chunkmerge

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestV63PhysicalHeadroomOverflowSafeBoundaries(t *testing.T) {
	tests := []struct {
		available, reserved, next, minFree, overhead int64
		allowed                                      bool
	}{
		{1024, 100, 200, 300, 400, true},
		{999, 100, 200, 300, 400, false},
		{1024, 100, 200, 300, 401, true},
		{1024, 100, 200, 300, 425, false},
		{math.MaxInt64, math.MaxInt64 - 2, 100, 0, 0, false},
		{math.MaxInt64, 0, 1, math.MaxInt64, 0, false},
		{4096, 0, 4096, 0, 0, true},
		{4096, 0, 4096, 1, 0, false},
		{4096, -1, 1, 0, 0, false},
		{4096, 0, 0, 0, 0, false},
		{-1, 0, 1, 0, 0, false},
		{4096, 0, 1, -1, 0, false},
	}
	for i, tc := range tests {
		got := quotaHasPhysicalHeadroom(tc.available, tc.reserved, tc.next, tc.minFree, tc.overhead)
		if got != tc.allowed {
			t.Fatalf("case %d: got=%t want=%t", i, got, tc.allowed)
		}
	}
}
func TestV63RealStatfsRefusesUnfundedAdmissionWithoutDirectory(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux statfs quota only")
	}
	root, spec := quotaFixture(t)
	available, err := quotaDiskAvailable(root)
	if err != nil {
		t.Fatal(err)
	}
	if available < spec.Size+1<<20 {
		t.Skip("test filesystem has insufficient free space")
	}
	_, err = InitializeSparseStageWithPhysicalHeadroom(root, "stage-blocked", spec, 1<<20,
		DefaultStageLimit, available)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("physical headroom not enforced: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "stage-blocked")); !os.IsNotExist(err) {
		t.Fatalf("headroom rejection created stage directory: %v", err)
	}
	good, err := InitializeSparseStageWithPhysicalHeadroom(root, "stage-accepted", spec, 1<<20,
		DefaultStageLimit, 0)
	if err != nil || good.ReservedBytes != spec.Size || good.DiskAvailableBytes <= 0 {
		t.Fatalf("safe headroom failed: %+v %v", good, err)
	}
	status, err := InspectSparseRootQuota(root, 1<<20)
	if err != nil || status.DiskAvailableBytes <= 0 || status.ActiveStages != 1 {
		t.Fatalf("statfs quota status incorrect: %+v %v", status, err)
	}
}
func TestV63InvalidHeadroomCannotTouchExistingStages(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux statfs quota only")
	}
	root, spec := quotaFixture(t)
	for _, v := range []int64{-1, (1 << 50) + 1} {
		if _, err := InitializeSparseStageWithPhysicalHeadroom(root, "stage-invalid", spec,
			1<<20, DefaultStageLimit, v); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad minfree=%d accepted: %v", v, err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid headroom wrote files: %d %v", len(entries), err)
	}
}
