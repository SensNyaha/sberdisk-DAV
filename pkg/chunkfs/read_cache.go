package chunkfs

import (
	"container/list"
	"context"
	"io"
	"sync"
)

// ReadCache is a bounded, process-local LRU cache for verified-by-caller
// immutable cloud chunks, shared by all file volumes in a FUSE namespace.
// Every cached result is copied before it is returned, so callers cannot
// modify another reader's bytes. No disk-based copies or credentials.
type ReadCache struct {
	underlying Store
	maxBytes   int64
	mu         sync.Mutex
	lru        *list.List
	objects    map[string]*list.Element
	used       int64
	epoch      uint64
	hits       uint64
	misses     uint64
	evictions  uint64
}
type cacheItem struct {
	key  string
	data []byte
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
		if e, ok := c.objects[key]; ok {
			c.lru.MoveToFront(e)
		} else {
			value := append([]byte(nil), remote...)
			e := c.lru.PushFront(cacheItem{key: key, data: value})
			c.objects[key] = e
			c.used += int64(len(value))
			for c.used > c.maxBytes {
				last := c.lru.Back()
				if last == nil {
					break
				}
				c.dropLocked(last.Value.(cacheItem).key)
				c.evictions++
			}
		}
	}
	c.mu.Unlock()
	return remote, nil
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
	// Invalidate BEFORE deletion, including when its response is ambiguous.
	// Without this a concurrent GET could resurrect a stale immutable chunk.
	c.invalidate(key)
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
