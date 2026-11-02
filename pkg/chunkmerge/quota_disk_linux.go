//go:build linux

package chunkmerge

import (
	"math"
	"syscall"
)

// quotaDiskAvailable returns bytes that a non-root process may allocate,
// rather than total/free blocks. This is a point-in-time filesystem sample,
// not a reservation against unrelated writers.
func quotaDiskAvailable(root string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(root, &stat); err != nil {
		return 0, err
	}
	if stat.Bsize <= 0 {
		return 0, ErrInvalid
	}
	blockSize := uint64(stat.Bsize)
	if stat.Bavail > uint64(math.MaxInt64)/blockSize {
		return 0, ErrInvalid
	}
	return int64(stat.Bavail * blockSize), nil
}
