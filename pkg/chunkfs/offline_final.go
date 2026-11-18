package chunkfs

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// PutStreamOnce emulates a complete one-object upload without ever
// allocating a byte slice of the eventual final file size.
func (s OfflineStore) PutStreamOnce(ctx context.Context, key string, size int64, reader io.Reader) error {
	if !strings.HasPrefix(key, "final/") || size < 0 {
		return ErrInvalid
	}
	return s.putFinalStream(ctx, key, size, reader)
}

func (s OfflineStore) putFinalStream(ctx context.Context, key string, size int64, reader io.Reader) error {
	target, err := s.target(key)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".final-upload-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	n, err := io.CopyN(f, &contextReader{ctx: ctx, reader: reader}, size)
	if err != nil || n != size {
		f.Close()
		if err != nil {
			return err
		}
		return io.ErrUnexpectedEOF
	}
	var extra [1]byte
	nExtra, e := reader.Read(extra[:])
	if nExtra != 0 || e != io.EOF {
		f.Close()
		if e != nil {
			return e
		}
		return ErrInvalid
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
func (s OfflineStore) FinalSize(ctx context.Context, key string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if !strings.HasPrefix(key, "final/") {
		return 0, ErrInvalid
	}
	target, err := s.target(key)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, ErrCorrupt
	}
	return info.Size(), nil
}
func (s OfflineStore) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(key, "final/") {
		return nil, ErrInvalid
	}
	return s.openFinalStream(key)
}

func (s OfflineStore) openFinalStream(key string) (io.ReadCloser, error) {
	target, err := s.target(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, ErrCorrupt
	}
	return f, nil
}
func (s OfflineStore) ReadFinalAt(ctx context.Context, key string, p []byte, off int64) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if off < 0 {
		return 0, ErrInvalid
	}
	file, err := s.OpenFinal(ctx, key)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return file.(*os.File).ReadAt(p, off)
}
func (s OfflineStore) DeleteChunk(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !strings.HasPrefix(key, "chunkfs/") {
		return ErrInvalid
	}
	target, err := s.target(key)
	if err != nil {
		return err
	}
	if err = os.Remove(target); err != nil {
		return err
	}
	return syncDir(filepath.Dir(target))
}
func (s OfflineStore) ChunkExists(ctx context.Context, key string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !strings.HasPrefix(key, "chunkfs/") {
		return false, ErrInvalid
	}
	target, err := s.target(key)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, ErrCorrupt
	}
	return true, nil
}
