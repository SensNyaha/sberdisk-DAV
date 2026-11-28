//go:build linux

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Stock can remain in shutdown retrying a failed save instead of exiting.
// Acceptance must fail on application EIO and let the owned-child teardown
// close the process and mount. Never log provider/client output here.
func stockApplicationIOFailure(logPath string) (bool, error) {
	f, err := os.Open(logPath)
	if err != nil {
		return false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false, err
	}
	const window = 64 << 10
	var tail [window]byte
	n, err := f.ReadAt(tail[:], max(0, st.Size()-window))
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	for _, row := range bytes.FieldsFunc(tail[:n], func(r rune) bool { return r == '\r' || r == '\n' }) {
		if bytes.Contains(row, []byte("Couldn't save '")) && bytes.Contains(row, []byte("': Input/output error (5)")) {
			return true, nil
		}
	}
	return false, nil
}

func TestLargeStockDetectsApplicationEIOInBoundedLogTail(t *testing.T) {
	for _, tc := range []struct {
		name, tail string
		failed     bool
	}{
		{"progress", "Progress: 93.5%, dl from 0 peers\r", false},
		{"paused-write-error", "[time] private.bin: Couldn't save 'private.bin': Input/output error (5)\nPausing torrent\n", true},
		{"split-lines", "Couldn't save 'private.bin'\n': Input/output error (5)\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "stock.log")
			data := append(bytes.Repeat([]byte("Progress: 50%\r"), 20000), []byte(tc.tail)...)
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			failed, err := stockApplicationIOFailure(file)
			if err != nil || failed != tc.failed {
				t.Fatal("unexpected bounded application EIO observation", failed, err)
			}
		})
	}
	if _, err := stockApplicationIOFailure(filepath.Join(t.TempDir(), "missing.log")); err == nil {
		t.Fatal("unavailable child log was silently accepted")
	}
}
