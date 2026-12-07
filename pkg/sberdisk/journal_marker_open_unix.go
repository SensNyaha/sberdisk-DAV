//go:build !windows

package sberdisk

import "os"

func openJournalMarker(path string) (*os.File, error) {
	return os.Open(path)
}
