package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

type v108ChunkStore struct {
	blocks    map[string][]byte
	delay     time.Duration
	calls     atomic.Int64
	active    atomic.Int64
	peak      atomic.Int64
	corrupted string
	failKey   string
}

func (s *v108ChunkStore) PutOnce(context.Context, string, []byte) error { return ErrInvalid }
func (s *v108ChunkStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.calls.Add(1)
	cur := s.active.Add(1)
	for {
		old := s.peak.Load()
		if old >= cur || s.peak.CompareAndSwap(old, cur) {
			break
		}
	}
	defer s.active.Add(-1)
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if key == s.failKey {
		return nil, errors.New("injected immutable GET failure")
	}
	raw, ok := s.blocks[key]
	if !ok {
		return nil, errors.New("missing immutable chunk")
	}
	out := append([]byte(nil), raw...)
	if key == s.corrupted {
		out[0] ^= 0xff
	}
	return out, nil
}
func v108SourceFixture(t *testing.T, block, blockCount, tail int) (*v108ChunkStore, map[string]BlockRef, []byte) {
	t.Helper()
	data := make([]byte, blockCount*block+tail)
	refs := make(map[string]BlockRef, blockCount+1)
	store := &v108ChunkStore{blocks: make(map[string][]byte, blockCount+1), delay: 14 * time.Millisecond}
	for i := 0; i < len(data); i++ {
		data[i] = byte((i*17 + (i>>16)*23 + 71) % 251)
	}
	blocks := (len(data) + block - 1) / block
	for i := 0; i < blocks; i++ {
		key := fmt.Sprintf("chunkfs/v108/part-%03d", i)
		body := make([]byte, block)
		begin := i * block
		end := begin + block
		if end > len(data) {
			end = len(data)
		}
		copy(body, data[begin:end])
		refs[strconv.Itoa(i)] = BlockRef{Key: key, SHA256: digest(body)}
		store.blocks[key] = body
	}
	return store, refs, data
}
func TestV108OrderedParallelImmutableGETBoundedInflight(t *testing.T) {
	store, refs, want := v108SourceFixture(t, 1<<20, 35, 1357)
	const capInflight = parallelFinalReadMaxWorkers
	reader, err := newParallelFinalSource(context.Background(), store, refs, int64(len(want)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	// No consumer is reading. The admission token MUST bound cloud GETs
	// even if the file has 35+ chunks and all workers finish quickly.
	time.Sleep(120 * time.Millisecond)
	if calls := store.calls.Load(); calls > capInflight {
		t.Fatalf("parallel cloud read-ahead exceeded hard cap without consumer: %d", calls)
	}
	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("out-of-order immutable GET changed POSIX bytes")
	}
	if peak := store.peak.Load(); peak < 2 || peak > capInflight {
		t.Fatalf("expected concurrent GETs with <=4 workers, peak=%d", peak)
	}
	if n := store.calls.Load(); n != 36 {
		t.Fatalf("unexpected remote block count: %d", n)
	}
	t.Logf("V108_36_BLOCK_ORDERED_PARALLEL_GET_BYTE_EXACT_PASS peak_concurrent=%d", store.peak.Load())
}

func TestFourMiBParallelSourceUsesTwoSlotsAndPreservesOrder(t *testing.T) {
	const block = 4 << 20
	store, refs, want := v108SourceFixture(t, block, 4, 1357)
	reader, err := newParallelFinalSource(t.Context(), store, refs, int64(len(want)), block)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if slots := cap(reader.tokens); slots != 2 || int64(slots)*block != parallelFinalReadWindowBytes {
		t.Fatalf("4 MiB source used %d slots for an 8 MiB window", slots)
	}
	got, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(got, want) || store.calls.Load() != 5 {
		t.Fatalf("bounded source did not return the exact stream: %v", err)
	}
}

func TestV108CorruptChunkNeverExposedInOrderedStream(t *testing.T) {
	store, refs, want := v108SourceFixture(t, 1<<20, 5, 0)
	store.corrupted = refs["2"].Key
	reader, err := newParallelFinalSource(context.Background(), store, refs, int64(len(want)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	got, err := io.ReadAll(reader)
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt out-of-order chunk was accepted: %v", err)
	}
	if !bytes.Equal(got, want[:2<<20]) {
		t.Fatalf("corrupt chunk bytes exposed or earlier correct bytes lost: n=%d", len(got))
	}
	if _, err := reader.Read(make([]byte, 10)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt chunk was skipped on subsequent Read: %v", err)
	}
	t.Log("V108_PARALLEL_SHA256_CORRUPTION_FAILS_CLOSED_PASS")
}
func TestV108CancelledParallelGETReleasesWorkers(t *testing.T) {
	store, refs, want := v108SourceFixture(t, 1<<20, 38, 0)
	store.delay = 5 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	reader, err := newParallelFinalSource(ctx, store, refs, int64(len(want)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	cancel()
	done := make(chan struct{})
	go func() { _ = reader.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("remote GET cancellation failed to release workers")
	}
	if store.active.Load() != 0 {
		t.Fatal("parallel fetch workers escaped cancellation")
	}
	t.Log("V108_PARALLEL_GET_CANCEL_AND_WORKER_RECLAMATION_PASS")
}
func TestV108SparseSourceAndPartialBlockPreserved(t *testing.T) {
	store, refs, want := v108SourceFixture(t, 1<<20, 3, 55)
	delete(refs, "1")
	for i := 1 << 20; i < 2<<20; i++ {
		want[i] = 0
	}
	reader, err := newParallelFinalSource(context.Background(), store, refs, int64(len(want)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	dst := make([]byte, 70777)
	var buf bytes.Buffer
	for {
		n, err := reader.Read(dst)
		if n > 0 {
			buf.Write(dst[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatal("sparse hole or last partial block differs")
	}
	if store.calls.Load() != 3 {
		t.Fatalf("sparse holes were downloaded: %d", store.calls.Load())
	}
	t.Log("V108_PARALLEL_SPARSE_HOLE_AND_PARTIAL_BLOCK_BYTE_EXACT_PASS")
}
func TestV108ParallelSourceRejectsUnboundedBlock(t *testing.T) {
	store := &v108ChunkStore{blocks: map[string][]byte{}}
	for _, n := range []int64{0, 4095, 3 << 20, 8 << 20, 16 << 20} {
		if _, err := newParallelFinalSource(context.Background(), store, nil, 40<<20, n); !errors.Is(err, ErrInvalid) {
			t.Fatalf("unbounded/invalid cloud block %d admitted: %v", n, err)
		}
	}
}
