//go:build !linux

package chunkmerge

// Linux local filesystem is required for the quota/root safety contract.
func quotaDiskAvailable(root string) (int64, error) { return 0, ErrInvalid }
