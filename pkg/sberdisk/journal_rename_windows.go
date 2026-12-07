//go:build windows

package sberdisk

import (
	"errors"
	"os"
	"syscall"
	"time"
)

const windowsSharingViolation syscall.Errno = 32

func renameJournalMarker(source, target string) error {
	const attempts = 8
	var last error
	for attempt := 0; attempt < attempts; attempt++ {
		last = os.Rename(source, target)
		if last == nil {
			return nil
		}
		var code syscall.Errno
		if !errors.As(last, &code) || (code != syscall.ERROR_ACCESS_DENIED && code != windowsSharingViolation) {
			return last
		}
		if attempt+1 < attempts {
			time.Sleep(time.Duration(attempt+1) * 5 * time.Millisecond)
		}
	}
	return last
}
