package chunkfs

import (
	"sync"
)

// SpoolBudget protects aggregate temporary finalization SSD usage across
// all file volumes in ONE namespace. The namespace holds an exclusive
// cross-process lock, so a shared pointer serializes all in-process finalizers.
// These are scratch reservations, not durable source or cloud quota.
type SpoolBudget struct {
	mu           sync.Mutex
	limit        int64
	minFreeBytes int64
	used         int64
}

// NewSpoolBudget rejects unbounded or nonsensical admission caps.
// minFreeBytes is an additional physical free-space safety margin.
func NewSpoolBudget(limit, minFreeBytes int64) (*SpoolBudget, error) {
	if limit < FinalDiskSpoolMaxBytes || limit > 1<<30 || minFreeBytes < 0 {
		return nil, ErrInvalid
	}
	return &SpoolBudget{limit: limit, minFreeBytes: minFreeBytes}, nil
}

func (b *SpoolBudget) Stats() (used, limit int64) {
	if b == nil {
		return 0, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.used, b.limit
}

// reserve is nonblocking: no lock is held across remote GET or HTTP POST.
// Lack of space MUST fail before creating a durable cloud upload intent.
func (b *SpoolBudget) reserve(dir string, size int64) (func(), error) {
	if b == nil || dir == "" || size <= 0 || size > FinalDiskSpoolMaxBytes {
		return nil, ErrInvalid
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.used > b.limit-size {
		return nil, ErrBudget
	}
	available, err := freeFilesystemBytes(dir)
	if err != nil {
		return nil, err
	}
	// Active reservations may not have allocated their scratch pages yet.
	// Charge them conservatively until each spool is closed and released.
	if available < uint64(b.minFreeBytes) ||
		uint64(b.used+size) > available-uint64(b.minFreeBytes) {
		return nil, ErrBudget
	}
	b.used += size
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			b.used -= size
			b.mu.Unlock()
		})
	}, nil
}

// A missing budget is not silently unlimited: isolated standalone volumes
// are limited to ONE max-size spool each. Namespaces inject a shared one.
func defaultSpoolBudget() *SpoolBudget {
	return &SpoolBudget{limit: FinalDiskSpoolMaxBytes}
}
