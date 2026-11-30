package chunkfs

import (
	"container/list"
	"context"
	"io"
	"sync"
)

// ReadCache is a bounded, process-local LRU cache for verified-by-caller
// immutable cloud chunks and revision-checked published ranges, shared by
// all file volumes in a FUSE namespace.
// Every cached result is copied before it is returned, so callers cannot
// modify another reader's bytes. No disk-based copies or credentials.
type ReadCache struct {
	underlying Store
	maxBytes   int64
	mu         sync.Mutex
	lru        *list.List
	objects    map[string]*list.Element
	used       int64
	reserved   int64 // buffers for published ranges being read
	epoch      uint64
	hits       uint64
	misses     uint64
	evictions  uint64
	// One bounded hint shared by the namespace; interleaved files simply
	// lose prefetch eligibility. Payload/provenance never comes from it.
	publishedReadOwner    string
	publishedReadEnd      int64
	publishedReadEpoch    uint64
	publishedReadWasLarge bool
}
type cacheItem struct {
	key            string
	data           []byte
	revision       publicationRevision
	verifiedSHA256 string
}
type ReadCacheStats struct {
	Entries       int
	Bytes         int64
	CapacityBytes int64
	Hits          uint64
	Misses        uint64
	Evictions     uint64
}

func NewReadCache(underlying Store, maxBytes int64) (*ReadCache, error) {
	if underlying == nil || maxBytes < 4096 || maxBytes > 256<<20 {
		return nil, ErrInvalid
	}
	return &ReadCache{underlying: underlying, maxBytes: maxBytes,
		lru: list.New(), objects: make(map[string]*list.Element)}, nil
}
func (c *ReadCache) Stats() ReadCacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return ReadCacheStats{Entries: len(c.objects), Bytes: c.used,
		CapacityBytes: c.maxBytes, Hits: c.hits, Misses: c.misses, Evictions: c.evictions}
}
func (c *ReadCache) dropLocked(key string) {
	if e, ok := c.objects[key]; ok {
		c.used -= int64(len(e.Value.(cacheItem).data))
		delete(c.objects, key)
		c.lru.Remove(e)
	}
}
func (c *ReadCache) invalidate(key string) {
	c.mu.Lock()
	c.epoch++
	c.dropLocked(key)
	c.mu.Unlock()
}
func (c *ReadCache) makeRoomLocked(size int64) {
	for c.used+c.reserved+size > c.maxBytes {
		last := c.lru.Back()
		c.dropLocked(last.Value.(cacheItem).key)
		c.evictions++
	}
}

func (c *ReadCache) insertLocked(item cacheItem) {
	if existing := c.objects[item.key]; existing != nil {
		c.lru.MoveToFront(existing)
		return
	}
	size := int64(len(item.data))
	if size+c.reserved > c.maxBytes {
		return
	}
	c.makeRoomLocked(size)
	c.objects[item.key] = c.lru.PushFront(item)
	c.used += size
}

func (c *ReadCache) PutOnce(ctx context.Context, key string, p []byte) error {
	c.invalidate(key)
	return c.underlying.PutOnce(ctx, key, p)
}
func (c *ReadCache) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if e, ok := c.objects[key]; ok {
		c.hits++
		c.lru.MoveToFront(e)
		copied := append([]byte(nil), e.Value.(cacheItem).data...)
		c.mu.Unlock()
		return copied, nil
	}
	c.misses++
	epoch := c.epoch
	c.mu.Unlock()

	remote, err := c.underlying.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	// A block too large for the cache remains a valid store result.
	if len(remote) == 0 || int64(len(remote)) > c.maxBytes {
		return remote, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	// A concurrent Put/Delete makes this GET snapshot potentially obsolete.
	if c.epoch == epoch {
		if existing := c.objects[key]; existing != nil {
			c.lru.MoveToFront(existing)
		} else if int64(len(remote))+c.reserved <= c.maxBytes {
			c.insertLocked(cacheItem{key: key, data: append([]byte(nil), remote...)})
		}
	}
	c.mu.Unlock()
	return remote, nil
}

// readVerifiedRange checks the complete immutable block once per cached
// payload and returns a private copy of only the requested range. A raw
// cache hit does not establish a match with the caller's manifest.
func (c *ReadCache) readVerifiedRange(ctx context.Context, ref BlockRef, blockBytes, start, end int64, retrySignedTimeout bool) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if entry := c.objects[ref.Key]; entry != nil {
		item := entry.Value.(cacheItem)
		c.hits++
		c.lru.MoveToFront(entry)
		if int64(len(item.data)) != blockBytes {
			c.mu.Unlock()
			return nil, ErrCorrupt
		}
		if item.verifiedSHA256 == "" {
			item.verifiedSHA256 = digest(item.data)
			entry.Value = item
		}
		if item.verifiedSHA256 != ref.SHA256 {
			c.mu.Unlock()
			return nil, ErrCorrupt
		}
		data := append([]byte(nil), item.data[start:end]...)
		c.mu.Unlock()
		return data, nil
	}
	c.misses++
	epoch := c.epoch
	c.mu.Unlock()

	block, err := readBlockRef(ctx, c.underlying, ref, blockBytes, retrySignedTimeout)
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.epoch == epoch && int64(len(block))+c.reserved <= c.maxBytes {
		if existing := c.objects[ref.Key]; existing != nil {
			c.lru.MoveToFront(existing)
		} else {
			c.insertLocked(cacheItem{key: ref.Key, data: append([]byte(nil), block...), verifiedSHA256: ref.SHA256})
		}
	}
	c.mu.Unlock()
	return append([]byte(nil), block[start:end]...), nil
}
func (c *ReadCache) PutStreamOnce(ctx context.Context, key string, size int64, r io.Reader) error {
	f, ok := c.underlying.(FinalStore)
	if !ok {
		return ErrInvalid
	}
	return f.PutStreamOnce(ctx, key, size, r)
}
func (c *ReadCache) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	f, ok := c.underlying.(FinalStore)
	if !ok {
		return nil, ErrInvalid
	}
	return f.OpenFinal(ctx, key)
}
func (c *ReadCache) ReadFinalAt(ctx context.Context, key string, p []byte, off int64) (int, error) {
	f, ok := c.underlying.(FinalStore)
	if !ok {
		return 0, ErrInvalid
	}
	return f.ReadFinalAt(ctx, key, p, off)
}
func (c *ReadCache) DeleteChunk(ctx context.Context, key string) error {
	gc, ok := c.underlying.(GCStore)
	if !ok {
		return ErrInvalid
	}
	// Invalidate on admission and on return, including an ambiguous reply.
	// A GET that overlaps removal can otherwise cache the old object.
	c.invalidate(key)
	defer c.invalidate(key)
	return gc.DeleteChunk(ctx, key)
}

func (c *ReadCache) CheckGCReady(ctx context.Context) error { return checkGCReady(ctx, c.underlying) }
func (c *ReadCache) ChunkExists(ctx context.Context, key string) (bool, error) {
	gc, ok := c.underlying.(GCStore)
	if !ok {
		return false, ErrInvalid
	}
	// Must never infer remote existence from cached bytes.
	return gc.ChunkExists(ctx, key)
}

var _ Store = (*ReadCache)(nil)
var _ FinalStore = (*ReadCache)(nil)
var _ GCStore = (*ReadCache)(nil)
