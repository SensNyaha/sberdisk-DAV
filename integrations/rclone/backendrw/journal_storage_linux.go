//go:build linux

package backendrw

import (
	"errors"
	"fmt"
	"syscall"
)

// The RW journal must be stored on a persistent host filesystem or Docker
// volume. Container overlayfs/ram-backed storage disappears when the
// container is replaced; restart survival of such a journal is an illusion.
const (
	linuxOverlayFSMagic int64 = 0x794c7630
	linuxTmpFSMagic     int64 = 0x01021994
	linuxRamFSMagic     int64 = 0x858458f6
)

var ErrEphemeralJournalStorage = errors.New("experimental RW requires a persistent host-mounted journal; overlayfs/tmpfs/ramfs refused")

func ephemeralJournalFSType(t int64) bool {
	switch t {
	case linuxOverlayFSMagic, linuxTmpFSMagic, linuxRamFSMagic:
		return true
	}
	return false
}

// ValidateJournalStorage inspects the filesystem containing the existing
// journal directory without writing data or contacting SberDisk. This
// rejects KNOWN ephemeral filesystems, but cannot prove a mount will
// remain available after a machine crash. Operators must still provision
// a durable host mount and back it up.
func ValidateJournalStorage(dir string) error {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return fmt.Errorf("cannot inspect journal storage: %w", err)
	}
	if ephemeralJournalFSType(int64(stat.Type)) {
		return ErrEphemeralJournalStorage
	}
	return nil
}
