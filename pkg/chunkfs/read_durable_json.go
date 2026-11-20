package chunkfs

import (
	"io"
	"os"
)

// readBoundedDurableJSON fails closed before allocating an unexpectedly large
// persisted metadata file. The exclusive owner lock excludes legal writers;
// matching the stat'd length also rejects a concurrent torn replacement.
func readBoundedDurableJSON(path string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxBytes || info.Size() < 0 {
		return nil, ErrCorrupt
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != info.Size() {
		return nil, ErrCorrupt
	}
	return raw, nil
}
