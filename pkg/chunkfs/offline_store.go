package chunkfs

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// OfflineStore emulates cloud object creation on a separate local directory.
// It is NOT the production SberDisk adapter. It refuses overwrite and path
// traversal; publication uses atomic hard-link creation and directory fsync.
type OfflineStore struct{ Root string }

func (s OfflineStore) target(key string) (string, error) {
	if s.Root == "" || key == "" || strings.Contains(key, "\\") || strings.ContainsRune(key, 0) ||
		filepath.IsAbs(key) || !filepath.IsLocal(key) {
		return "", ErrInvalid
	}
	path := filepath.Join(s.Root, filepath.FromSlash(key))
	if path == s.Root {
		return "", ErrInvalid
	}
	return path, nil
}
func (s OfflineStore) PutOnce(ctx context.Context, key string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := s.target(key)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".upload-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Link(temp, target); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrPending
		}
		return err
	}
	return syncDir(filepath.Dir(target))
}
func (s OfflineStore) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, err := s.target(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return nil, ErrCorrupt
	}
	data, err := io.ReadAll(io.LimitReader(f, 16<<20+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 16<<20 {
		return nil, ErrCorrupt
	}
	return data, nil
}
