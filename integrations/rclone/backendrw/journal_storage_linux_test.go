//go:build linux

package backendrw

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestEphemeralJournalFSTypes(t *testing.T) {
	for _, id := range []int64{linuxOverlayFSMagic, linuxTmpFSMagic, linuxRamFSMagic} {
		if !ephemeralJournalFSType(id) {
			t.Fatalf("ephemeral filesystem magic not rejected: %x", id)
		}
	}
	for _, id := range []int64{0xef53, 0x58465342, 0x9123683e} {
		if ephemeralJournalFSType(id) {
			t.Fatalf("durable filesystem magic rejected: %x", id)
		}
	}
}

func TestJournalStorageInCurrentContainer(t *testing.T) {
	dir := t.TempDir()
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		t.Fatal(err)
	}
	err := ValidateJournalStorage(dir)
	if ephemeralJournalFSType(int64(st.Type)) {
		if !errors.Is(err, ErrEphemeralJournalStorage) {
			t.Fatalf("ephemeral backing filesystem accepted: %v", err)
		}
	} else if err != nil {
		t.Fatalf("non-ephemeral filesystem rejected: %v", err)
	}
	// A missing journal directory cannot be accepted.
	if err := ValidateJournalStorage(dir + "/no-such-directory"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing directory should fail: %v", err)
	}
}
