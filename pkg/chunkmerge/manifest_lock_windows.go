//go:build windows

package chunkmerge

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

const lockfileExclusiveLock = 0x00000002
const lockfileFailImmediately = 0x00000001

var (
	modKernel32      = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = modKernel32.NewProc("LockFileEx")
	procUnlockFileEx = modKernel32.NewProc("UnlockFileEx")
)

// Windows FileMode permission bits do not expose effective NTFS ACLs.
// The sidecar contains no credentials; ACL enforcement for the enclosing
// manifest and token remains an independent deployment requirement.
func manifestLockPrivateDir(info os.FileInfo) bool  { return info.IsDir() }
func manifestLockPrivateFile(info os.FileInfo) bool { return info.Mode().IsRegular() }

func lockManifestFile(f *os.File) error {
	var overlapped syscall.Overlapped
	r, _, err := procLockFileEx.Call(f.Fd(), lockfileExclusiveLock|lockfileFailImmediately, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if r != 0 {
		return nil
	}
	if errors.Is(err, syscall.Errno(33)) { // ERROR_LOCK_VIOLATION
		return ErrManifestBusy
	}
	return err
}
func unlockManifestFile(f *os.File) error {
	var overlapped syscall.Overlapped
	r, _, err := procUnlockFileEx.Call(f.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if r != 0 {
		return nil
	}
	return err
}
