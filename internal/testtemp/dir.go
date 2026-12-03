// Package testtemp provides temporary directories for test fixtures.
package testtemp

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// Dir arranges a bounded retry for ERROR_DIR_NOT_EMPTY on Windows.
func Dir(t testing.TB) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		return t.TempDir()
	}
	// Own the whole tree. With t.TempDir the testing package can hit the
	// same Windows removal race again while removing its outer directory.
	dir, err := os.MkdirTemp("", "sberdisk-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		const (
			accessDenied      = syscall.Errno(5)
			sharingViolation  = syscall.Errno(32)
			directoryNotEmpty = syscall.Errno(145)
		)
		// Keep the Windows testing package's retries for transient sharing
		// errors and also handle delayed removal of a directory's last file.
		deadline := time.Now().Add(2 * time.Second)
		for delay := time.Millisecond; ; delay = min(2*delay, 100*time.Millisecond) {
			err := os.RemoveAll(dir)
			if err == nil {
				return
			}
			retryable := errors.Is(err, accessDenied) || errors.Is(err, sharingViolation) || errors.Is(err, directoryNotEmpty)
			if !retryable || time.Until(deadline) <= delay {
				t.Errorf("temporary directory cleanup: %v", err)
				return
			}
			time.Sleep(delay)
		}
	})
	return dir
}
