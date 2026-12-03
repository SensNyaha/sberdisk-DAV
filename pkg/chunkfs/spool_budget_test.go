package chunkfs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestV107SharedSpoolBudgetConcurrentAdmissionAndRelease(t *testing.T) {
	budget, err := NewSpoolBudget(64<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir()
	const n = 16
	var wg sync.WaitGroup
	ready := make(chan struct{})
	type outcome struct {
		release func()
		err     error
	}
	outcomes := make(chan outcome, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-ready
			release, err := budget.reserve(path, 16<<20)
			outcomes <- outcome{release: release, err: err}
		}()
	}
	close(ready)
	wg.Wait()
	close(outcomes)
	releases := []func(){}
	rejected := 0
	for r := range outcomes {
		if r.err == nil {
			releases = append(releases, r.release)
		}
		if errors.Is(r.err, ErrBudget) {
			rejected++
		}
		if r.err != nil && !errors.Is(r.err, ErrBudget) {
			t.Fatal(r.err)
		}
	}
	if len(releases) != 4 || rejected != 12 {
		t.Fatalf("aggregate budget admitted %d rejected %d, expected 4/12",
			len(releases), rejected)
	}
	used, limit := budget.Stats()
	if used != 64<<20 || limit != 64<<20 {
		t.Fatalf("quota oversubscription: used=%d cap=%d", used, limit)
	}
	for _, release := range releases {
		release()
		release()
	}
	used, _ = budget.Stats()
	if used != 0 {
		t.Fatalf("release did not return shared bytes: %d", used)
	}
	acquired, err := budget.reserve(path, 32<<20)
	if err != nil {
		t.Fatalf("stale aggregate reservation remains: %v", err)
	}
	acquired()
	t.Log("V107_CONCURRENT_SHARED_SSD_BUDGET_NEVER_OVERCOMMITS_PASS")
}

func TestV107SpoolPhysicalFreeSpaceGuardFailsClosed(t *testing.T) {
	path := t.TempDir()
	free, err := freeFilesystemBytes(path)
	if err != nil {
		t.Fatal(err)
	}
	if free > uint64(^uint64(0)>>1) {
		t.Skip("filesystem free exceeds signed range")
	}
	budget, err := NewSpoolBudget(64<<20, int64(free))
	if err != nil {
		t.Fatal(err)
	}
	release, err := budget.reserve(path, 9<<20)
	if release != nil || !errors.Is(err, ErrBudget) {
		t.Fatalf("insufficient physical free bytes admitted: %v", err)
	}
	used, _ := budget.Stats()
	if used != 0 {
		t.Fatal("failed physical admission leaked reservation")
	}
	t.Log("V107_DISK_FREE_HEADROOM_GUARD_FAILS_CLOSED_PASS")
}

func TestSpoolPhysicalReserveCountsOutstandingReservations(t *testing.T) {
	const size = 32 << 20
	dir := t.TempDir()
	free, err := freeFilesystemBytes(dir)
	if err != nil {
		t.Fatal(err)
	}
	const headroom = 48 << 20
	if free < headroom || free > uint64(^uint64(0)>>1) {
		t.Skip("physical filesystem headroom unavailable")
	}
	budget, err := NewSpoolBudget(64<<20, int64(free)-headroom)
	if err != nil {
		t.Fatal(err)
	}
	held, err := budget.reserve(dir, size)
	if err != nil {
		t.Fatal("one spool fits the physical headroom", err)
	}
	defer held()
	// The first spool has reserved space before creating its inode. Both
	// callers would still see enough statfs space if they checked alone.
	second, err := budget.reserve(dir, size)
	if second != nil {
		second()
	}
	if !errors.Is(err, ErrBudget) {
		t.Fatalf("concurrent spool overcommitted physical space: %v", err)
	}
	if used, _ := budget.Stats(); used != size {
		t.Fatalf("failed admission changed active reservations: %d", used)
	}
	held()
	second, err = budget.reserve(dir, size)
	if err != nil {
		t.Fatal("released capacity did not admit the next spool", err)
	}
	second()
}

func TestStageWritesAndFinalSpoolsSharePhysicalReserve(t *testing.T) {
	const size = 32 << 20
	const headroom = 48 << 20
	dir := t.TempDir()
	free, err := freeFilesystemBytes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if free <= headroom || free > uint64(^uint64(0)>>1) {
		t.Skip("filesystem cannot supply the physical reserve fixture")
	}
	budget, err := NewSpoolBudget(64<<20, int64(free)-headroom)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		first, second func(string, int64) (func(), error)
	}{
		{"stage before spool", budget.ReserveStageWrite, budget.reserve},
		{"spool before stage", budget.reserve, budget.ReserveStageWrite},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Neither reservation allocates payload yet. Each operation
			// would fit by itself but their combined 64 MiB would not.
			first, err := tc.first(dir, size)
			if err != nil {
				t.Fatal("first reservation should fit", err)
			}
			defer first()
			second, err := tc.second(dir, size)
			if second != nil {
				second()
			}
			if !errors.Is(err, ErrBudget) {
				t.Fatalf("concurrent reservation exceeded physical headroom: %v", err)
			}
			first()
			first()
			second, err = tc.second(dir, size)
			if err != nil {
				t.Fatal("reservation blocked after release", err)
			}
			second()
			if used, limit := budget.Stats(); used != 0 || limit != 64<<20 || budget.staging != 0 {
				t.Fatal("physical reservations changed the spool quota or leaked")
			}
		})
	}
}

func TestV107DeniedSpoolBeforeFinalIntentCanRetryAfterReservationRelease(t *testing.T) {
	v, store, original := v106SpoolVolume(t)
	defer v.Close()
	budget, err := NewSpoolBudget(32<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	v.spoolBudget = budget
	held, err := budget.reserve(v.dir, 32<<20)
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("final/%s/v107-after-reservation.bin", v.m.VolumeID)
	hash := digest(original)
	if err := v.Finalize(context.Background(), key, int64(len(original)), hash); !errors.Is(err, ErrBudget) {
		t.Fatalf("spool admission did not block final: %v", err)
	}
	if _, exists := v.FinalState(); exists {
		t.Fatal("budget denial left final POST intent")
	}
	held()
	if used, _ := budget.Stats(); used != 0 {
		t.Fatal("budget release lost")
	}

	if err := v.Finalize(context.Background(), key, int64(len(original)), hash); err != nil {
		t.Fatalf("safe retry after pre-intent admission failure refused: %v", err)
	}
	if rec, ok := v.FinalState(); !ok || !rec.Verified {
		t.Fatal("subsequent verified final missing")
	}
	if used, _ := budget.Stats(); used != 0 {
		t.Fatal("successful upload failed to release temporary quota")
	}
	// No pending upload markers or file deletion are needed to recover
	// from a BEFORE-intent budget denial.
	got, err := store.OpenFinal(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	_ = got.Close()
	t.Log("V107_PRE_INTENT_SSD_QUOTA_DENIAL_SAFE_RETRY_PASS")
}

func TestV107FailedSpoolReturnsSharedReservation(t *testing.T) {
	v, store, original := v106SpoolVolume(t)
	defer v.Close()
	budget, err := NewSpoolBudget(64<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	v.spoolBudget = budget
	started := new(atomic.Bool)
	v.store = &v106ProviderSource{OfflineStore: store, started: started, failAfter: 11}
	key := fmt.Sprintf("final/%s/v107-get-error.bin", v.m.VolumeID)
	if err := v.Finalize(context.Background(), key, int64(len(original)), digest(original)); err == nil {
		t.Fatal("injected remote GET failure ignored")
	}
	if used, _ := budget.Stats(); used != 0 {
		t.Fatalf("failed GET leaked SSD reservation: %d", used)
	}
	if _, exists := v.FinalState(); exists {
		t.Fatal("remote GET failure created a final intent")
	}
	t.Log("V107_REMOTE_GET_FAILURE_RECLAIMS_SSD_RESERVATION_PASS")
}
