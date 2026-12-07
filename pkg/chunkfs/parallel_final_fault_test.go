package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type v108SecondPassFaultStore struct {
	OfflineStore
	calls       atomic.Int64
	totalBlocks int64
	failKey     string
	corrupt     bool
}

func (s *v108SecondPassFaultStore) Get(ctx context.Context, key string) ([]byte, error) {
	call := s.calls.Add(1)
	if call > s.totalBlocks && key == s.failKey {
		if s.corrupt {
			b, err := s.OfflineStore.Get(ctx, key)
			if err != nil {
				return nil, err
			}
			b[0] ^= 0xa5
			return b, nil
		}
		return nil, errors.New("injected cloud GET failure after initial independent digest")
	}
	return s.OfflineStore.Get(ctx, key)
}

type v108CountingFinalStore struct {
	FinalStore
	uploads atomic.Int64
}

func (s *v108CountingFinalStore) PutStreamOnce(ctx context.Context, key string, n int64, src io.Reader) error {
	s.uploads.Add(1)
	return s.FinalStore.PutStreamOnce(ctx, key, n, src)
}
func v108VolumeFixture(t *testing.T) (*Volume, OfflineStore, []byte) {
	t.Helper()
	const block = 1 << 20
	const count = 34
	base := t.TempDir()
	store := OfflineStore{Root: filepath.Join(base, "cloud")}
	v, err := Open(Options{Dir: filepath.Join(base, "volume"), Store: store, BlockBytes: block, MaxStageBytes: 2 << 20})
	if err != nil {
		t.Fatalf("open parallel-final fixture volume: %v", err)
	}
	want := make([]byte, count*block+123)
	for i := range want {
		want[i] = byte((i*31 + 7 + (i >> 15)) % 251)
	}
	for off := 0; off < len(want); off += block {
		end := off + block
		if end > len(want) {
			end = len(want)
		}
		n, err := v.WriteAt(context.Background(), want[off:end], int64(off))
		if err != nil || n != end-off {
			t.Fatalf("write parallel-final fixture block at %d n=%d: %v", off, n, err)
		}
	}
	if err := v.Sync(context.Background()); err != nil {
		t.Fatalf("sync parallel-final fixture volume: %v", err)
	}
	return v, store, want
}

type digestConcurrencyProbe struct {
	OfflineStore
	reads  atomic.Int64
	paired chan struct{}
}

func (s *digestConcurrencyProbe) Get(ctx context.Context, key string) ([]byte, error) {
	position := s.reads.Add(1)
	if position == 2 {
		close(s.paired)
	}
	if position <= 2 {
		select {
		case <-s.paired:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return s.OfflineStore.Get(ctx, key)
}

func TestLargeFinalDigestReadsInParallelBeforeIntent(t *testing.T) {
	v, offline, want := v108VolumeFixture(t)
	defer v.Close()
	remote := &digestConcurrencyProbe{OfflineStore: offline, paired: make(chan struct{})}
	final := &v108CountingFinalStore{FinalStore: offline}
	budget, err := NewFinalRAMBudget(24<<20, 2)
	if err != nil {
		t.Fatal(err)
	}
	v.store, v.finalStore, v.finalRAMBudget = remote, final, budget
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	key := fmt.Sprintf("final/%s/parallel-digest.bin", v.VolumeID())
	if err := v.Finalize(ctx, key, int64(len(want)), digest(want[:len(want)-1])); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("independent digest must reach the deliberate SHA mismatch: %v", err)
	}
	if _, exists := v.FinalState(); exists || final.uploads.Load() != 0 {
		t.Fatal("digest mismatch admitted a final intent or upload")
	}
	used, _, active, peak := budget.Stats()
	if used != 0 || active != 0 || peak != 2 || remote.reads.Load() != int64(len(v.RemoteBlocks())) {
		t.Fatalf("independent digest resource accounting: used=%d active=%d peak=%d reads=%d", used, active, peak, remote.reads.Load())
	}
}

func TestLargeVerificationStreamUsesBoundedSnapshot(t *testing.T) {
	v, offline, want := v108VolumeFixture(t)
	defer v.Close()
	remote := &digestConcurrencyProbe{OfflineStore: offline, paired: make(chan struct{})}
	budget, err := NewFinalRAMBudget(24<<20, 2)
	if err != nil {
		t.Fatal(err)
	}
	v.store, v.finalRAMBudget = remote, budget
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stream, err := v.OpenVerificationStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if used, _, _, _ := budget.Stats(); used != 24<<20 || v.streamReaders != 1 {
		t.Fatal("verification did not reserve RAM and pin its source generation")
	}
	count, sha, err := digestStream(ctx, stream)
	if err != nil || count != int64(len(want)) || sha != digest(want) {
		t.Fatal("parallel verification stream differs from original bytes", err)
	}
	if err = stream.Close(); err != nil {
		t.Fatal(err)
	}
	used, _, active, peak := budget.Stats()
	if used != 0 || active != 0 || peak != 2 || v.streamReaders != 0 || remote.reads.Load() != int64(len(v.RemoteBlocks())) {
		t.Fatalf("verification resources after close: ram=%d active=%d peak=%d pins=%d reads=%d", used, active, peak, v.streamReaders, remote.reads.Load())
	}

	held := &streamHeldGet{Store: offline, entered: make(chan struct{}), release: make(chan struct{})}
	v.store = held
	interrupted, stop := context.WithCancel(ctx)
	defer stop()
	stream, err = v.OpenVerificationStream(interrupted)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	select {
	case <-held.entered:
	case <-ctx.Done():
		t.Fatal("source reader did not reach the controlled GET")
	}
	stop()
	if _, err = stream.Read(make([]byte, 4096)); !errors.Is(err, context.Canceled) {
		t.Fatal("interrupted read did not preserve cancellation", err)
	}
	if err = stream.Close(); err != nil {
		t.Fatal(err)
	}
	used, _, active, _ = budget.Stats()
	if used != 0 || active != 0 || v.streamReaders != 0 {
		t.Fatal("canceled verification leaked RAM, GET permits or a snapshot pin")
	}
}

func TestV108CorruptEarlyParallelGETNeverCreatesFinalIntent(t *testing.T) {
	v, offline, want := v108VolumeFixture(t)
	defer v.Close()
	remote := &v108SecondPassFaultStore{
		OfflineStore: offline, totalBlocks: 35,
		failKey: v.m.Blocks["2"].Key, corrupt: true,
	}
	final := &v108CountingFinalStore{FinalStore: offline}
	v.store = remote
	v.finalStore = final
	key := fmt.Sprintf("final/%s/v108-early-corruption.bin", v.m.VolumeID)
	err := v.Finalize(context.Background(), key, int64(len(want)), digest(want))
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt early parallel GET not rejected: %v", err)
	}
	if final.uploads.Load() != 0 {
		t.Fatal("multipart sent before complete warm window")
	}
	if _, found := v.FinalState(); found {
		t.Fatal("pre-warm corruption created a durable final intent")
	}
	t.Log("V108_EARLY_PARALLEL_CORRUPTION_FAILS_BEFORE_POST_PASS")
}
func TestV108LateParallelGETFailureKeepsUncertainFinalQuarantined(t *testing.T) {
	v, offline, want := v108VolumeFixture(t)
	defer v.Close()
	remote := &v108SecondPassFaultStore{
		OfflineStore: offline, totalBlocks: 35,
		failKey: v.m.Blocks["22"].Key,
	}
	final := &v108CountingFinalStore{FinalStore: offline}
	v.store = remote
	v.finalStore = final
	key := fmt.Sprintf("final/%s/v108-late-uncertain.bin", v.m.VolumeID)
	err := v.Finalize(context.Background(), key, int64(len(want)), digest(want))
	if !errors.Is(err, ErrPending) {
		t.Fatalf("late cloud read should quarantine final: %v", err)
	}
	if final.uploads.Load() != 1 {
		t.Fatalf("expected a single started multipart POST, got %d", final.uploads.Load())
	}
	state, found := v.FinalState()
	if !found || state.Verified || state.Key != key {
		t.Fatalf("uncertain final journal unexpectedly cleared: %+v", state)
	}
	if err := v.Finalize(context.Background(), key, int64(len(want)), digest(want)); !errors.Is(err, ErrPending) {
		t.Fatalf("blind retry of uncertain remote POST allowed: %v", err)
	}
	if final.uploads.Load() != 1 {
		t.Fatal("uncertain final was POSTed a second time")
	}
	if _, err := offline.OpenFinal(context.Background(), key); err == nil {
		t.Fatal("fault-injected incomplete cloud final appeared complete")
	}
	if got, err := v.ReadAt(context.Background(), make([]byte, 10), 0); err != nil || got != 10 {
		t.Fatalf("quarantined final corrupted retained original file: %d %v", got, err)
	}
	t.Log("V108_LATE_PARALLEL_READ_FAILURE_ONE_POST_NO_BLIND_RETRY_PASS")
}
func TestV108SourceCounterNoReadFullBuffer(t *testing.T) {
	data := bytes.Repeat([]byte{0x7a}, 1<<20)
	source := &countedFinalSource{source: io.NopCloser(bytes.NewReader(data))}
	dst := make([]byte, 15)
	if n, e := source.Read(dst); e != nil || n != 15 || source.count.Load() != 15 {
		t.Fatal("final source count incorrectly reports buffered but not yet consumed bytes")
	}
	_ = source.Close()
}
