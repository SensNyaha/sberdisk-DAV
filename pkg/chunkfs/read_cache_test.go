package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type countingImmutableStore struct {
	OfflineStore
	mu   sync.Mutex
	gets int
}

func (s *countingImmutableStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	s.gets++
	s.mu.Unlock()
	return s.OfflineStore.Get(ctx, key)
}
func (s *countingImmutableStore) Gets() int { s.mu.Lock(); defer s.mu.Unlock(); return s.gets }

func TestReadCacheAvoidsRepeatedRemoteGetsAcrossFileVolumes(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	remote := &countingImmutableStore{OfflineStore: OfflineStore{Root: filepath.Join(root, "cloud")}}
	cached, err := NewReadCache(remote, 8192)
	if err != nil {
		t.Fatal(err)
	}
	a := createVolume(t, filepath.Join(root, "a"), cached, 4096, 4096)
	b := createVolume(t, filepath.Join(root, "b"), cached, 4096, 4096)
	defer a.Close()
	defer b.Close()
	for _, v := range []*Volume{a, b} {
		data := bytes.Repeat([]byte{byte(v.m.VolumeID[0])}, 4096)
		if _, err := v.WriteAt(ctx, data, 0); err != nil {
			t.Fatal(err)
		}
		if err := v.Sync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	before := remote.Gets()
	for i := 0; i < 30; i++ {
		for _, v := range []*Volume{a, b} {
			data := make([]byte, 1024)
			if _, err := v.ReadAt(ctx, data, int64((i%4)*1024)); err != nil {
				t.Fatal(err)
			}
		}
	}
	stats := cached.Stats()
	if remote.Gets() != before {
		t.Fatalf("repeated partial reads issued more remote GETs: before=%d after=%d", before, remote.Gets())
	}
	if stats.Entries != 2 || stats.Bytes != 8192 || stats.Hits < 50 {
		t.Fatalf("unexpected bounded cache metrics: %+v", stats)
	}
}
func TestReadCacheLRUAndMissOnDeletedObject(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	remote := &countingImmutableStore{OfflineStore: OfflineStore{Root: filepath.Join(root, "cloud")}}
	cache, err := NewReadCache(remote, 4096)
	if err != nil {
		t.Fatal(err)
	}
	a := bytes.Repeat([]byte{1}, 4096)
	b := bytes.Repeat([]byte{2}, 4096)
	for key, p := range map[string][]byte{"chunkfs/item-a": a, "chunkfs/item-b": b} {
		if err := cache.PutOnce(ctx, key, p); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"chunkfs/item-a", "chunkfs/item-a", "chunkfs/item-b", "chunkfs/item-a"} {
		if _, err := cache.Get(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	st := cache.Stats()
	if st.Bytes > 4096 || st.Entries > 1 || st.Evictions < 2 || st.Hits == 0 {
		t.Fatalf("LRU budget broken: %+v", st)
	}
	if err := cache.DeleteChunk(ctx, "chunkfs/item-a"); err != nil {
		t.Fatal(err)
	}
	exists, err := cache.ChunkExists(ctx, "chunkfs/item-a")
	if err != nil || exists {
		t.Fatal("deleted object still reported on remote")
	}
	if _, err := cache.Get(ctx, "chunkfs/item-a"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale cache resurrected deleted chunk: %v", err)
	}
}
func TestReadCacheDefensiveCopyAndImmutableKeyReplacement(t *testing.T) {
	ctx := context.Background()
	base := OfflineStore{Root: t.TempDir()}
	cached, err := NewReadCache(base, 4096)
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0xAB}, 4096)
	if err := cached.PutOnce(ctx, "chunkfs/version-1", payload); err != nil {
		t.Fatal(err)
	}
	first, err := cached.Get(ctx, "chunkfs/version-1")
	if err != nil {
		t.Fatal(err)
	}
	first[0] = 0
	second, err := cached.Get(ctx, "chunkfs/version-1")
	if err != nil || second[0] != 0xAB {
		t.Fatal("cache let caller mutate future data")
	}
	if err := cached.PutOnce(ctx, "chunkfs/version-1", bytes.Repeat([]byte{0xBB}, 4096)); err == nil {
		t.Fatal("immutable object overwritten")
	}
	after, err := cached.Get(ctx, "chunkfs/version-1")
	if err != nil || after[0] != 0xAB {
		t.Fatal("cache changed after rejected PUT")
	}
}
func TestReadCacheBoundedAndRespectsCancellation(t *testing.T) {
	cache, err := NewReadCache(OfflineStore{Root: t.TempDir()}, 8192)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cache.Get(ctx, "chunkfs/not-used"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, n := range []int64{-1, 0, 257 << 20} {
		if _, err := NewReadCache(OfflineStore{Root: t.TempDir()}, n); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad cache budget %d accepted", n)
		}
	}
}

type delayedImmutableGet struct {
	OfflineStore
	started chan struct{}
	resume  chan struct{}
	once    sync.Once
}

func (s *delayedImmutableGet) Get(ctx context.Context, key string) ([]byte, error) {
	p, err := s.OfflineStore.Get(ctx, key)
	s.once.Do(func() { close(s.started); <-s.resume })
	return p, err
}
func TestReadCacheDeletionCannotResurrectInFlightGET(t *testing.T) {
	ctx := context.Background()
	store := &delayedImmutableGet{OfflineStore: OfflineStore{Root: t.TempDir()},
		started: make(chan struct{}), resume: make(chan struct{})}
	cache, err := NewReadCache(store, 4096)
	if err != nil {
		t.Fatal(err)
	}
	key := "chunkfs/concurrent-immutable"
	if err := cache.PutOnce(ctx, key, bytes.Repeat([]byte{1}, 4096)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := cache.Get(ctx, key); done <- err }()
	<-store.started
	if err := cache.DeleteChunk(ctx, key); err != nil {
		t.Fatal(err)
	}
	close(store.resume)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Get(ctx, key); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("completed pre-deletion GET repopulated stale cache: %v", err)
	}
	if stats := cache.Stats(); stats.Entries != 0 {
		t.Fatalf("deleted object still cached: %+v", stats)
	}
}
