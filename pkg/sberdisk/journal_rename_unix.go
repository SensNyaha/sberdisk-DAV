//go:build !windows

package sberdisk

import "os"

func renameJournalMarker(source, target string) error {
	return os.Rename(source, target)
}
