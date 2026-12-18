package chunkfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
)

// FinalDiskSpoolMaxBytes caps the total temporary local disk required
// by ONE finalization. Small/medium files can be fully fetched BEFORE
// starting multipart POST, avoiding stalls on the provider's body reader.
// Larger files keep the streaming path unless disk spool is opted in.
const FinalDiskSpoolMaxBytes int64 = 32 << 20

// SpoolFinalBody validates an independent cloud-backed snapshot on local
// disk without retaining the entire file in memory. The scratch inode is
// unlinked immediately on Linux and is always cleaned at normal exit.
// It takes ownership of src, including on failure. The caller must invoke
// cleanup after success. Callers admit scratch space before invoking it;
// this helper reads/writes at most size+1 bytes to detect an oversized source.
func SpoolFinalBody(ctx context.Context, src io.ReadCloser, dir string, size int64, expectedSHA string) (*os.File, func(), error) {
	return spoolFinalBody(ctx, src, dir, size, expectedSHA, FinalDiskSpoolMaxBytes)
}

// The extended entry point is used only after a namespace budget reservation.
func spoolFinalBody(ctx context.Context, src io.ReadCloser, dir string, size int64, expectedSHA string, maxSize int64) (*os.File, func(), error) {
	if src == nil || ctx == nil || dir == "" || size < 0 || size > maxSize || maxSize > MaxLivePublicationBytes ||
		!validDigest(expectedSHA) {
		if src != nil {
			_ = src.Close()
		}
		return nil, nil, ErrInvalid
	}
	defer src.Close()
	f, err := os.CreateTemp(dir, ".final-spool-*")
	if err != nil {
		return nil, nil, err
	}
	removed := os.Remove(f.Name()) == nil // POSIX anonymous temporary inode
	clean := func() {
		_ = f.Close()
		if !removed {
			_ = os.Remove(f.Name())
		}
	}
	if err = f.Chmod(0600); err != nil {
		clean()
		return nil, nil, err
	}
	h := sha256.New()
	n, err := io.CopyBuffer(io.MultiWriter(f, h), io.LimitReader(&contextReader{ctx: ctx, reader: src}, size+1), make([]byte, 256<<10))
	if err != nil {
		clean()
		return nil, nil, err
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != expectedSHA {
		clean()
		return nil, nil, errors.Join(ErrCorrupt, errors.New("temporary final body does not match independently verified source"))
	}
	if err = f.Sync(); err != nil {
		clean()
		return nil, nil, err
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		clean()
		return nil, nil, err
	}
	return f, clean, nil
}
