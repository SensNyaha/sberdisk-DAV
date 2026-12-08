package chunkmerge

import (
	"errors"
	"fmt"

	"github.com/SensNyaha/sberdisk-DAV/internal/filelock"
)

// ErrManifestBusy signals that another cooperative compactor is active.
// The lock is OS-managed and released on process exit, including crashes.
var ErrManifestBusy = errors.New("manifest is locked by another process")

// ManifestLock holds an advisory lock on a stable sidecar inode. Do NOT lock
// the manifest itself: SaveAtomic atomically replaces its inode.
type ManifestLock struct{ lock *filelock.Lock }

// AcquireManifestLock requires a private, local metadata directory. Every
// mutating CLI process acquires this BEFORE reading the manifest and holds
// it until cloud verification, local commit and intent cleanup finish.
// Do not use this as a distributed or cloud-wide lock.
func AcquireManifestLock(manifestPath string) (*ManifestLock, error) {
	lock, err := filelock.Acquire(manifestPath + ".guard")
	switch {
	case errors.Is(err, filelock.ErrUnsafeDirectory):
		return nil, fmt.Errorf("%w: manifest directory must be private", ErrInvalid)
	case errors.Is(err, filelock.ErrUnsafeFile):
		return nil, ErrInvalid
	case errors.Is(err, filelock.ErrBusy):
		return nil, ErrManifestBusy
	case err != nil:
		return nil, err
	default:
		return &ManifestLock{lock: lock}, nil
	}
}

// Close relinquishes the OS lock. The empty 0600 .guard file is retained so
// waiters always lock the SAME inode. Never unlink it while jobs are active.
func (l *ManifestLock) Close() error {
	if l == nil {
		return nil
	}
	return l.lock.Close()
}
