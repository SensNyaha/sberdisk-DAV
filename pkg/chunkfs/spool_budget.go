package chunkfs

import (
	"sync"
)

// SpoolBudget caps the total size of finalization spools in one namespace.
// A configured free-space floor also accounts for outstanding stage writes.
// These in-process reservations protect local disk space, not cloud quota.
type SpoolBudget struct {
	mu           sync.Mutex
	limit        int64
	perFile      int64
	minFreeBytes int64
	used         int64
	staging      uint64
}

// NewSpoolBudget rejects unbounded or nonsensical admission caps.
// minFreeBytes is an additional physical free-space safety margin.
func NewSpoolBudget(limit, minFreeBytes int64) (*SpoolBudget, error) {
	if limit < FinalDiskSpoolMaxBytes || limit > 1<<30 || minFreeBytes < 0 {
		return nil, ErrInvalid
	}
	return &SpoolBudget{limit: limit, perFile: FinalDiskSpoolMaxBytes, minFreeBytes: minFreeBytes}, nil
}

// NewLargeFinalSpoolBudget opts into full local assembly before final POST.
// Require physical headroom and retain the existing safe default elsewhere.
func NewLargeFinalSpoolBudget(limit, minFreeBytes int64) (*SpoolBudget, error) {
	if limit <= FinalDiskSpoolMaxBytes || limit > MaxLivePublicationBytes || minFreeBytes < 2<<30 {
		return nil, ErrInvalid
	}
	return &SpoolBudget{limit: limit, perFile: limit, minFreeBytes: minFreeBytes}, nil
}

func (b *SpoolBudget) maxFinalSize() int64 {
	if b == nil || b.perFile == 0 {
		return FinalDiskSpoolMaxBytes
	}
	return b.perFile
}

func (b *SpoolBudget) Stats() (used, limit int64) {
	if b == nil {
		return 0, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.used, b.limit
}

// ReserveStageWrite holds physical space for an admitted stage operation
// until it finishes. Its caller supplies the temporary record and metadata
// allowance. A zero free-space floor leaves stage allocation to the OS.
func (b *SpoolBudget) ReserveStageWrite(dir string, bytes int64) (func(), error) {
	if b == nil || dir == "" || bytes <= 0 {
		return nil, ErrInvalid
	}
	if b.minFreeBytes == 0 {
		return func() {}, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.checkFreeSpaceLocked(dir, uint64(bytes)); err != nil {
		return nil, err
	}
	b.staging += uint64(bytes)
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			b.staging -= uint64(bytes)
			b.mu.Unlock()
		})
	}, nil
}

// reserve is nonblocking: no lock is held across remote GET or HTTP POST.
// Lack of space MUST fail before creating a durable cloud upload intent.
func (b *SpoolBudget) reserve(dir string, size int64) (func(), error) {
	if b == nil || dir == "" || size <= 0 || size > b.maxFinalSize() {
		return nil, ErrInvalid
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.used > b.limit-size {
		return nil, ErrBudget
	}
	if err := b.checkFreeSpaceLocked(dir, uint64(size)); err != nil {
		return nil, err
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

func (b *SpoolBudget) checkFreeSpaceLocked(dir string, bytes uint64) error {
	available, err := freeFilesystemBytes(dir)
	if err != nil {
		return err
	}
	// An admitted operation may not have allocated its pages yet. Charge
	// spools and stage writes conservatively until their callers release them.
	spoolAndFloor := uint64(b.minFreeBytes) + uint64(b.used)
	if spoolAndFloor > available || b.staging > available-spoolAndFloor ||
		bytes > available-spoolAndFloor-b.staging {
		return ErrBudget
	}
	return nil
}

// A missing budget is not silently unlimited: isolated standalone volumes
// are limited to ONE max-size spool each. Namespaces inject a shared one.
func defaultSpoolBudget() *SpoolBudget {
	return &SpoolBudget{limit: FinalDiskSpoolMaxBytes, perFile: FinalDiskSpoolMaxBytes}
}
