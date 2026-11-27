// Package filelock implements nonblocking local advisory locks on sidecars.
package filelock

import (
	"errors"
	"os"
	"path/filepath"
)

var (
	ErrBusy            = errors.New("file is locked by another process")
	ErrUnsafeDirectory = errors.New("lock directory must be private")
	ErrUnsafeFile      = errors.New("lock file must be private and regular")
)

// Lock protects a stable sidecar inode. It is released on process exit.
type Lock struct{ file *os.File }

// Acquire opens or creates path in a private local directory and tries to
// acquire its exclusive lock. Callers must never rename or remove the sidecar
// while any process may hold or acquire its lock.
func Acquire(path string) (*Lock, error) {
	info, err := os.Lstat(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !privateMode(info) {
		return nil, ErrUnsafeDirectory
	}
	linkInfo, err := os.Lstat(path)
	if err == nil && !isPrivateRegular(linkInfo) {
		return nil, ErrUnsafeFile
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	closeOnError := func(err error) (*Lock, error) {
		_ = f.Close()
		return nil, err
	}
	linkInfo, err = os.Lstat(path)
	if err != nil {
		return closeOnError(err)
	}
	fdInfo, err := f.Stat()
	if err != nil {
		return closeOnError(err)
	}
	if !isPrivateRegular(linkInfo) || !isPrivateRegular(fdInfo) || !os.SameFile(linkInfo, fdInfo) {
		return closeOnError(ErrUnsafeFile)
	}
	if err = acquire(f); err != nil {
		return closeOnError(err)
	}
	return &Lock{file: f}, nil
}

func isPrivateRegular(info os.FileInfo) bool {
	return info.Mode().IsRegular() && privateMode(info)
}

// Close releases the lock and leaves the stable sidecar in place.
func (l *Lock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	return errors.Join(release(f), f.Close())
}
