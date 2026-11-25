package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type v109BlockingGET struct {
	started chan struct{}
	release chan struct{}
	active  atomic.Int64
	peak    atomic.Int64
}

func (s *v109BlockingGET) PutOnce(context.Context, string, []byte) error { return nil }
func (s *v109BlockingGET) Get(ctx context.Context, key string) ([]byte, error) {
	n := s.active.Add(1)
	for {
		old := s.peak.Load()
		if old >= n || s.peak.CompareAndSwap(old, n) {
			break
		}
	}
	defer s.active.Add(-1)
	select {
	case s.started <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-s.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return []byte{42}, nil
}

func TestV109ConcurrentRAMReservationNeverOvercommits(t *testing.T) {
	b, err := NewFinalRAMBudget(64<<20, 8)
	if err != nil {
		t.Fatal(err)
	}
	const n = 25
	var wg sync.WaitGroup
	start := make(chan struct{})
	outcomes := make(chan func(), n)
	blocked := atomic.Int64{}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			release, e := b.reserve(24 << 20)
			if errors.Is(e, ErrBudget) {
				blocked.Add(1)
				return
			}
			if e != nil {
				t.Errorf("unexpected reserve failure: %v", e)
				return
			}
			outcomes <- release
		}()
	}
	close(start)
	wg.Wait()
	close(outcomes)
	releases := []func(){}
	for release := range outcomes {
		releases = append(releases, release)
	}
	if len(releases) != 2 || blocked.Load() != 23 {
		t.Fatalf("memory admission overcommitted count=%d denied=%d", len(releases), blocked.Load())
	}
	used, limit, active, _ := b.Stats()
	if used != 48<<20 || limit != 64<<20 || active != 0 {
		t.Fatalf("bad aggregate stats: %d/%d gets=%d", used, limit, active)
	}
	for _, release := range releases {
		release()
		release()
	}
	used, _, _, _ = b.Stats()
	if used != 0 {
		t.Fatal("idempotent release left reservation")
	}
	t.Log("V109_SHARED_64MIB_RAM_CONCURRENT_ADMISSION_PASS")
}

func TestV109ImmutableGETGlobalPermitLimitAndCancellation(t *testing.T) {
	b, err := NewFinalRAMBudget(64<<20, 3)
	if err != nil {
		t.Fatal(err)
	}
	store := &v109BlockingGET{started: make(chan struct{}, 24), release: make(chan struct{})}
	limited := finalReadLimitedStore{Store: store, budget: b}
	ctx, cancel := context.WithCancel(context.Background())
	const n = 16
	var wg sync.WaitGroup
	wg.Add(n)
	failed := atomic.Int64{}
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			_, err := limited.Get(ctx, "test")
			if !errors.Is(err, context.Canceled) {
				failed.Add(1)
			}
		}()
	}
	for i := 0; i < 3; i++ {
		select {
		case <-store.started:
		case <-time.After(3 * time.Second):
			t.Fatal("expected three active remote GETs")
		}
	}
	// All additional workers must wait, not create extra provider GETs.
	time.Sleep(60 * time.Millisecond)
	if peak := store.peak.Load(); peak != 3 {
		t.Fatalf("GET cap ineffective: peak=%d", peak)
	}
	_, _, active, seenPeak := b.Stats()
	if active != 3 || seenPeak != 3 {
		t.Fatalf("GET permit accounting: active=%d peak=%d", active, seenPeak)
	}
	cancel()
	finished := make(chan struct{})
	go func() { wg.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled GET tasks leaked")
	}
	_, _, active, _ = b.Stats()
	if active != 0 || store.active.Load() != 0 || failed.Load() != 0 {
		t.Fatalf("GET cancellation leak: permits=%d provider=%d unexpected=%d", active, store.active.Load(), failed.Load())
	}
	t.Log("V109_GLOBAL_GET_PERMITS_CAP_THREE_AND_RELEASE_ON_CANCEL_PASS")
}

func TestV109ReservationCostForFinalizerModes(t *testing.T) {
	cases := []struct{ size, block, cost int64 }{
		{0, 16 << 20, 12 << 20},
		{2 << 20, 1 << 20, 12 << 20},
		{2 << 20, 16 << 20, (18 << 20) + (256 << 10)},
		{19 << 20, 1 << 20, 8 << 20},
		{19 << 20, 4 << 20, (8 << 20) + (256 << 10)},
		{12 << 20, 16 << 20, (16 << 20) + (256 << 10)},
		{19 << 20, 16 << 20, (32 << 20) + (256 << 10)},
		{35 << 20, 1 << 20, 24 << 20},
		{35 << 20, 4 << 20, 24 << 20},
		{35 << 20, 8 << 20, 40 << 20},
	}
	for _, tc := range cases {
		if got := finalRAMReservation(tc.size, tc.block); got != tc.cost {
			t.Fatalf("final mode reserve wrong size=%d block=%d got=%d expected=%d", tc.size, tc.block, got, tc.cost)
		}
	}
	for _, tc := range []struct {
		limit   int64
		maxGets int
	}{
		{0, 1}, {7 << 20, 2}, {65 << 30, 8}, {64 << 20, 0}, {64 << 20, 33},
	} {
		if _, err := NewFinalRAMBudget(tc.limit, tc.maxGets); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid resource policy admitted: %+v %v", tc, err)
		}
	}
}

func TestFinalRAMAdmissionAccountsForBlockLargerThanFile(t *testing.T) {
	const block = 16 << 20
	root := t.TempDir()
	cloud := OfflineStore{Root: filepath.Join(root, "cloud")}
	budget, err := NewFinalRAMBudget(block, 2)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Open(Options{Dir: filepath.Join(root, "vol"), Store: cloud, BlockBytes: block, MaxStageBytes: block, FinalRAMBudget: budget})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	payload := bytes.Repeat([]byte{43}, 2<<20)
	ctx := t.Context()
	if n, err := v.WriteAt(ctx, payload, 0); err != nil || n != len(payload) {
		t.Fatal("write fixture", n, err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal("commit padded immutable block", err)
	}
	reads := &v106ProviderSource{OfflineStore: cloud, started: new(atomic.Bool)}
	uploader := &v108CountingFinalStore{FinalStore: cloud}
	v.store, v.finalStore = reads, uploader
	key := fmt.Sprintf("final/%s/using-large-block.bin", v.VolumeID())
	if err := v.Finalize(ctx, key, int64(len(payload)), digest(payload)); !errors.Is(err, ErrBudget) {
		t.Fatalf("undersized RAM budget admitted padded source block and publication: %v", err)
	}
	if _, exists := v.FinalState(); exists || reads.gets.Load() != 0 || uploader.uploads.Load() != 0 {
		t.Fatal("failed admission accessed the provider or recorded an intent")
	}
	v.finalRAMBudget, err = NewFinalRAMBudget(32<<20, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Finalize(ctx, key, int64(len(payload)), digest(payload)); err != nil {
		t.Fatal("sufficient RAM did not allow normal publication", err)
	}
	final, exists := v.FinalState()
	if !exists || !final.Verified || uploader.uploads.Load() != 1 {
		t.Fatal("verified final or exactly one upload is missing")
	}
}

func TestV109RAMAdmissionBeforeGETAndReleaseOnUncertainPOST(t *testing.T) {
	v, offline, original := v108VolumeFixture(t)
	defer v.Close()
	b, err := NewFinalRAMBudget(24<<20, 3)
	if err != nil {
		t.Fatal(err)
	}
	v.finalRAMBudget = b
	hold, err := b.reserve(24 << 20)
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("final/%s/v109-no-retry.bin", v.m.VolumeID)
	hash := digest(original)
	if err := v.Finalize(context.Background(), key, int64(len(original)), hash); !errors.Is(err, ErrBudget) {
		t.Fatalf("RAM admission did not fail BEFORE provider GET: %v", err)
	}
	if _, exists := v.FinalState(); exists {
		t.Fatal("denied RAM reservation produced final upload intent")
	}
	hold()
	// Return a valid first read pass, but fail a later parallel remote
	// GET after the multipart POST has begun.
	v.store = &v108SecondPassFaultStore{
		OfflineStore: offline, totalBlocks: 35, failKey: v.m.Blocks["25"].Key,
	}
	uploader := &v108CountingFinalStore{FinalStore: offline}
	v.finalStore = uploader
	if err := v.Finalize(context.Background(), key, int64(len(original)), hash); !errors.Is(err, ErrPending) {
		t.Fatalf("late source read failure not quarantined: %v", err)
	}
	used, _, active, _ := b.Stats()
	if used != 0 || active != 0 {
		t.Fatalf("uncertain multipart retained aggregate RAM or GET permits: %d %d", used, active)
	}
	if uploader.uploads.Load() != 1 {
		t.Fatalf("expected one multipart POST: %d", uploader.uploads.Load())
	}
	if err := v.Finalize(context.Background(), key, int64(len(original)), hash); !errors.Is(err, ErrPending) {
		t.Fatalf("unapproved repeat POST was possible: %v", err)
	}
	if uploader.uploads.Load() != 1 {
		t.Fatal("quarantine allowed duplicate upload")
	}
	t.Log("V109_RAM_AND_GET_PERMITS_RETURNED_AFTER_UNCERTAIN_POST_NO_RETRY_PASS")
}
