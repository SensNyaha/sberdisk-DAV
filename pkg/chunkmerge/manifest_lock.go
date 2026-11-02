package chunkmerge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrManifestBusy signals that another cooperative compactor is active.
// The lock is OS-managed and released on process exit, including crashes.
var ErrManifestBusy = errors.New("manifest is locked by another process")

// ManifestLock holds an advisory lock on a stable sidecar inode. Do NOT lock
// the manifest itself: SaveAtomic atomically replaces its inode.
type ManifestLock struct{ file *os.File }

// AcquireManifestLock requires a private, local metadata directory. Every
// mutating CLI process acquires this BEFORE reading the manifest and holds
// it until cloud verification, local commit and intent cleanup finish.
// Do not use this as a distributed or cloud-wide lock.
func AcquireManifestLock(manifestPath string) (*ManifestLock, error) {
	dir := filepath.Dir(manifestPath)
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 ||
		!manifestLockPrivateDir(info) {
		return nil, fmt.Errorf("%w: manifest directory must be private", ErrInvalid)
	}
	lockPath := manifestPath + ".guard"
	f, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	closeOnError := func(e error) (*ManifestLock, error) { _ = f.Close(); return nil, e }
	linkInfo, err := os.Lstat(lockPath)
	if err != nil {
		return closeOnError(err)
	}
	fdInfo, err := f.Stat()
	if err != nil {
		return closeOnError(err)
	}
	if !linkInfo.Mode().IsRegular() || !fdInfo.Mode().IsRegular() ||
		!manifestLockPrivateFile(linkInfo) || !os.SameFile(linkInfo, fdInfo) {
		return closeOnError(ErrInvalid)
	}
	if err = lockManifestFile(f); err != nil {
		return closeOnError(err)
	}
	return &ManifestLock{file: f}, nil
}

// Close relinquishes the OS lock. The empty 0600 .guard file is retained so
// waiters always lock the SAME inode. Never unlink it while jobs are active.
func (l *ManifestLock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	return errors.Join(unlockManifestFile(f), f.Close())
}
