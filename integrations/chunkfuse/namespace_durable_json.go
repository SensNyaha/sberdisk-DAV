//go:build linux

package main

import (
	"encoding/json"
	"io"
	"os"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// Namespace metadata may contain many files, but no single tree can be
// accepted above this explicit memory/serialization budget.
const maxNamespaceTreeBytes int64 = 64 << 20

func readNamespaceTree(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() <= 0 || before.Size() > maxNamespaceTreeBytes {
		return nil, errNSInvalid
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
	if !os.SameFile(before, info) || info.Size() != before.Size() {
		return nil, errNSInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, maxNamespaceTreeBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() {
		return nil, errNSInvalid
	}
	return data, nil
}

func marshalNamespaceTree(disk nsDisk) ([]byte, error) {
	data, err := json.Marshal(disk)
	if err != nil {
		return nil, err
	}
	limit := maxNamespaceTreeBytes
	if disk.CompletionQueue != "" {
		// Producers and maintenance commands also reload queue-bound trees.
		limit = maxCompletionRecordBytes
	}
	if int64(len(data)) > limit {
		return nil, chunkfs.ErrBudget
	}
	return data, nil
}
