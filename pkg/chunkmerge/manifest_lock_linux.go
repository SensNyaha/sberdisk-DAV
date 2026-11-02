//go:build linux

package chunkmerge

import (
	"errors"
	"os"
	"syscall"
)

func manifestLockPrivateDir(info os.FileInfo) bool  { return info.Mode().Perm()&0077 == 0 }
func manifestLockPrivateFile(info os.FileInfo) bool { return info.Mode().Perm()&0077 == 0 }

func lockManifestFile(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return ErrManifestBusy
	}
	return err
}
func unlockManifestFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
