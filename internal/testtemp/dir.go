// Package testtemp provides temporary directories for test fixtures.
package testtemp

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// Dir arranges a bounded retry for ERROR_DIR_NOT_EMPTY on Windows. The
// standard testing cleanup still reports failures that leave files behind.
func Dir(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS != "windows" {
		return dir
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil || !filepath.IsAbs(root) {
		return dir
	}
	t.Cleanup(func() {
		current, err := filepath.EvalSymlinks(dir)
		if err != nil || current != root {
			return
		}
		const directoryNotEmpty = syscall.Errno(145)
		// Windows can briefly report a directory as nonempty after deleting
		// its last file. The testing package retries other transient errors.
		for _, delay := range []time.Duration{0, time.Millisecond, 5 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond} {
			time.Sleep(delay)
			if err := os.RemoveAll(root); !errors.Is(err, directoryNotEmpty) {
				return
			}
		}
	})
	return dir
}
