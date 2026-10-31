//go:build !linux

package backendrw

import "errors"

// RW FUSE with a crash-durable journal is only supported on Linux.
// Return an explicit error rather than implying that Windows/macOS
// directory fsync or persistence was verified.
var ErrEphemeralJournalStorage = errors.New("experimental RW durable journal requires Linux")

func ValidateJournalStorage(string) error {
	return ErrEphemeralJournalStorage
}
