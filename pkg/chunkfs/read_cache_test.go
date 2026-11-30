package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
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

func TestReadCacheVerifiedRangeUsesManifestAndKeepsCachePrivate(t *testing.T) {
	ctx := t.Context()
	const blockBytes = 4 << 20
	remote := &countingImmutableStore{OfflineStore: OfflineStore{Root: t.TempDir()}}
	cached, err := NewReadCache(remote, blockBytes)
	if err != nil {
		t.Fatal(err)
	}
	payload := make([]byte, blockBytes)
	payload[16384] = 17
	ref := BlockRef{Key: "chunkfs/range", SHA256: digest(payload)}
	if err := cached.PutOnce(ctx, ref.Key, payload); err != nil {
		t.Fatal(err)
	}
	// A raw Get can populate the same key without knowing the manifest digest.
	if _, err := cached.Get(ctx, ref.Key); err != nil {
		t.Fatal(err)
	}
	wrong := ref
	wrong.SHA256 = digest(payload[:32768]) // Same requested bytes, wrong full block.
	for _, candidate := range []BlockRef{wrong, ref, wrong, ref} {
		got, err := assembleBlockRange(ctx, cached, candidate, blockBytes, 16384, 32768, "", nil, false)
		if candidate == wrong {
			if !errors.Is(err, ErrCorrupt) || len(got) != 0 {
				t.Fatalf("mismatched manifest exposed bytes: len=%d err=%v", len(got), err)
			}
			continue
		}
		if err != nil || !bytes.Equal(got, payload[16384:32768]) {
			t.Fatalf("verified range differs: %v", err)
		}
		got[0] = 0
	}
	if remote.Gets() != 1 || cached.Stats().Bytes != blockBytes {
		t.Fatal("verified warm reads went to the provider or changed the cache size")
	}
}

func BenchmarkReadCacheWarm16KiBRange(b *testing.B) {
	ctx := b.Context()
	const blockBytes = 4 << 20
	cache, err := NewReadCache(OfflineStore{Root: b.TempDir()}, blockBytes)
	if err != nil {
		b.Fatal(err)
	}
	block := make([]byte, blockBytes)
	ref := BlockRef{Key: "chunkfs/benchmark-range", SHA256: digest(block)}
	if err := cache.PutOnce(ctx, ref.Key, block); err != nil {
		b.Fatal(err)
	}
	if _, err := cache.Get(ctx, ref.Key); err != nil {
		b.Fatal(err)
	}
	for _, mode := range []struct {
		name  string
		store Store
	}{
		{"full_block_copy_and_hash", struct{ Store }{cache}},
		{"verified_range", cache},
	} {
		b.Run(mode.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := assembleBlockRange(ctx, mode.store, ref, blockBytes, 16384, 32768, "", nil, false); err != nil {
					b.Fatal(err)
				}
			}
		})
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
	for _, mode := range []string{"full_object", "verified_range"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			store := &delayedImmutableGet{OfflineStore: OfflineStore{Root: t.TempDir()},
				started: make(chan struct{}), resume: make(chan struct{})}
			cache, err := NewReadCache(store, 4096)
			if err != nil {
				t.Fatal(err)
			}
			payload := bytes.Repeat([]byte{1}, 4096)
			ref := BlockRef{Key: "chunkfs/concurrent-immutable", SHA256: digest(payload)}
			if err := cache.PutOnce(ctx, ref.Key, payload); err != nil {
				t.Fatal(err)
			}
			get := func() error {
				if mode == "verified_range" {
					_, err := assembleBlockRange(ctx, cache, ref, 4096, 64, 128, "", nil, false)
					return err
				}
				_, err := cache.Get(ctx, ref.Key)
				return err
			}
			done := make(chan error, 1)
			go func() { done <- get() }()
			<-store.started
			deleteErr := cache.DeleteChunk(ctx, ref.Key)
			close(store.resume)
			if getErr := <-done; getErr != nil || deleteErr != nil {
				t.Fatal(errors.Join(getErr, deleteErr))
			}
			if err := get(); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("completed pre-deletion GET repopulated stale cache: %v", err)
			}
			if stats := cache.Stats(); stats.Entries != 0 {
				t.Fatalf("deleted object still cached: %+v", stats)
			}
		})
	}
}

type pausedCacheRemoval struct {
	OfflineStore
	started chan struct{}
	apply   chan struct{}
	reply   error
}

func (s *pausedCacheRemoval) remove(ctx context.Context, apply func() error) error {
	close(s.started)
	select {
	case <-s.apply:
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := apply(); err != nil {
		return err
	}
	return s.reply
}

func (s *pausedCacheRemoval) DeleteChunk(ctx context.Context, key string) error {
	return s.remove(ctx, func() error { return s.OfflineStore.DeleteChunk(ctx, key) })
}

func (s *pausedCacheRemoval) DeleteChunkExpected(ctx context.Context, key string, id ObjectIdentity) error {
	return s.remove(ctx, func() error { return s.OfflineStore.DeleteChunkExpected(ctx, key, id) })
}

func TestReadCacheClearsGETThatCompletesDuringRemoval(t *testing.T) {
	for _, tc := range []struct {
		name  string
		exact bool
		reply error
	}{
		{name: "path-only"},
		{name: "reviewed", exact: true},
		{name: "reviewed-applied-lost-response", exact: true, reply: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			store := &pausedCacheRemoval{OfflineStore: OfflineStore{Root: t.TempDir()}, started: make(chan struct{}), apply: make(chan struct{}), reply: tc.reply}
			cache, err := NewReadCache(store, 4096)
			if err != nil {
				t.Fatal(err)
			}
			const key = "chunkfs/removal-race"
			payload := bytes.Repeat([]byte{1}, 4096)
			if err := cache.PutOnce(ctx, key, payload); err != nil {
				t.Fatal(err)
			}
			if _, err := cache.Get(ctx, key); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				if tc.exact {
					done <- cache.DeleteChunkExpected(ctx, key, ObjectIdentity{Size: int64(len(payload))})
					return
				}
				done <- cache.DeleteChunk(ctx, key)
			}()
			select {
			case <-store.started:
			case err := <-done:
				t.Fatalf("removal returned before the overlapping GET: %v", err)
			case <-ctx.Done():
				t.Fatal("removal did not reach the backend")
			}
			data, getErr := cache.Get(ctx, key)
			close(store.apply)
			if err := <-done; !errors.Is(err, tc.reply) {
				t.Fatalf("removal result %v, want %v", err, tc.reply)
			}
			if getErr != nil || !bytes.Equal(data, payload) {
				t.Fatalf("GET did not read the still-active object: %v", getErr)
			}
			if _, err := cache.Get(ctx, key); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("GET completed during removal left stale bytes after response: %v", err)
			}
			if stats := cache.Stats(); stats.Entries != 0 || stats.Bytes != 0 {
				t.Fatalf("removed object stayed cached: %+v", stats)
			}
		})
	}
}
