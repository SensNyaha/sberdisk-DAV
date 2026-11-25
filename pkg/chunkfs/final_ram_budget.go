package chunkfs

import (
	"context"
	"sync"
)

// FinalRAMBudget is shared by all volumes under one exclusively locked
// namespace. It limits admitted finalization read-ahead memory and the
// number of concurrent immutable source block GET operations.
// Neither limit covers Go runtime, HTTP internal buffers, staging or
// the separately accounted 16-MiB shared cache.
type FinalRAMBudget struct {
	mu         sync.Mutex
	limit      int64
	used       int64
	peakBytes  int64
	getSlots   chan struct{}
	activeGets int64
	peakGets   int64
}

// NewFinalRAMBudget bounds the aggregate finalization reservation.
// A 64-MiB namespace budget and eight source GET permits are the
// default production policy; callers may select smaller test limits.
func NewFinalRAMBudget(limit int64, maxGets int) (*FinalRAMBudget, error) {
	if limit < 8<<20 || limit > 1<<30 || maxGets < 1 || maxGets > 32 {
		return nil, ErrInvalid
	}
	return &FinalRAMBudget{limit: limit, getSlots: make(chan struct{}, maxGets)}, nil
}

func (b *FinalRAMBudget) Stats() (used, limit, activeGets, peakGets int64) {
	if b == nil {
		return 0, 0, 0, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.used, b.limit, b.activeGets, b.peakGets
}

// reserve fails immediately while no upload/session intent exists.
// The caller MUST hold the reservation until its finalizer has
// terminated, including when remote POST outcome is uncertain.
func (b *FinalRAMBudget) reserve(bytes int64) (func(), error) {
	if b == nil || bytes <= 0 {
		return nil, ErrInvalid
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if bytes > b.limit || b.used > b.limit-bytes {
		return nil, ErrBudget
	}
	b.used += bytes
	if b.used > b.peakBytes {
		b.peakBytes = b.used
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			b.used -= bytes
			b.mu.Unlock()
		})
	}, nil
}

// PeakBytes reports the highest aggregate admitted finalizer reservation.
// This is an application estimate, not process memory usage.
func (b *FinalRAMBudget) PeakBytes() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.peakBytes
}

func (b *FinalRAMBudget) immutableGet(ctx context.Context, store Store, key string) ([]byte, error) {
	if b == nil || ctx == nil || store == nil {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case b.getSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	b.mu.Lock()
	b.activeGets++
	if b.activeGets > b.peakGets {
		b.peakGets = b.activeGets
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.activeGets--
		b.mu.Unlock()
		<-b.getSlots
	}()
	// If cancellation races acquiring an available permit, fail
	// before calling a provider that may not honor ctx promptly.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return store.Get(ctx, key)
}

type finalReadLimitedStore struct {
	Store
	budget *FinalRAMBudget
}

func (s finalReadLimitedStore) Get(ctx context.Context, key string) ([]byte, error) {
	return s.budget.immutableGet(ctx, s.Store, key)
}

// Cost estimates cover fixed finalizer-owned payload queues and
// scratch copies, NOT total Go process RSS or SDK/TLS internals.
func finalRAMReservation(size, block int64) int64 {
	switch {
	case size > FinalDiskSpoolMaxBytes && block <= parallelFinalMaxBlockBytes:
		return 24 << 20
	case size > FinalDiskSpoolMaxBytes:
		return 40 << 20
	case size == 0:
		return 12 << 20
	}
	// The sequential stream reads a whole padded block even for a tiny
	// file, and retains the previous block while fetching its successor.
	sourceBytes := block
	if size > block {
		sourceBytes += block
	}
	if size > FinalPrefetchBytes {
		return max(8<<20, sourceBytes+prefetchPartBytes)
	}
	return max(12<<20, sourceBytes+size+prefetchPartBytes)
}

// FinalRAMBytes is the fixed reservation required by this volume's current
// finalization strategy. It excludes process RSS, cache and HTTP buffers.
// A batch scheduler can use it to avoid launching a group that cannot fit.
func (v *Volume) FinalRAMBytes() int64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.finalRAMBytesLocked(len(v.m.Records) != 0)
}

func (v *Volume) finalRAMBytesLocked(staged bool) int64 {
	bytes := finalRAMReservation(v.m.Size, v.m.BlockBytes)
	if staged {
		// Overlay copies and bounded record reads are in addition to the
		// ordinary source and downstream read-ahead buffers.
		if v.m.Size > FinalDiskSpoolMaxBytes && v.m.BlockBytes <= parallelFinalMaxBlockBytes {
			return bytes + 2*parallelFinalReadWindowBytes
		}
		return bytes + 2*v.m.BlockBytes
	}
	return bytes
}
func defaultFinalRAMBudget() *FinalRAMBudget {
	b, _ := NewFinalRAMBudget(64<<20, 8)
	return b
}
