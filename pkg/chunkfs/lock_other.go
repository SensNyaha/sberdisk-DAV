//go:build !linux

package chunkfs

import "os"

// Non-Linux builds do not implement a safe exclusive writer lock.
func lockExclusive(f *os.File) error { return ErrInvalid }
func unlock(f *os.File) error        { return nil }
