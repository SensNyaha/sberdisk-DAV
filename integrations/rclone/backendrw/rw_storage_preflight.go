package backendrw

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// RWStoragePreflight is local-only; all fields are safe to output.
type RWStoragePreflight struct {
	JournalFilesystemAllowed  bool `json:"journalFilesystemAllowed"`
	VFSCacheFilesystemAllowed bool `json:"vfsCacheFilesystemAllowed"`
	PendingUploads            int  `json:"pendingUploads"`
}

// InspectRWStorage performs no cloud GET or POST. It refuses a dangerous
// cache/journal overlap, symlinked roots, insecure permissions and known
// ephemeral filesystems. Storage durability beyond the OS-visible mount
// still depends on the operator's actual host volume configuration.
func InspectRWStorage(root, journalDir, vfsCacheDir string) (RWStoragePreflight, error) {
	return inspectRWStorage(root, journalDir, vfsCacheDir, false)
}

func inspectRWStorage(root, journalDir, vfsCacheDir string, account bool) (RWStoragePreflight, error) {
	if journalDir == "" || vfsCacheDir == "" {
		return RWStoragePreflight{}, errors.New("both journal directory and VFS cache directory are required")
	}
	for _, dir := range []string{journalDir, vfsCacheDir} {
		if !filepath.IsAbs(dir) {
			return RWStoragePreflight{}, errors.New("storage paths must be absolute")
		}
		st, err := os.Lstat(dir)
		if err != nil {
			return RWStoragePreflight{}, fmt.Errorf("storage directory unavailable: %w", err)
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return RWStoragePreflight{}, errors.New("storage paths must be real directories")
		}
		if st.Mode().Perm()&0077 != 0 {
			return RWStoragePreflight{}, errors.New("private RW storage directories must not be accessible by group or others")
		}
	}
	// Reject ambiguous nested paths even when a parent component is a
	// symlink. The journal must never be inside the VFS cache.
	realJournal, err := filepath.EvalSymlinks(journalDir)
	if err != nil {
		return RWStoragePreflight{}, fmt.Errorf("journal real path unavailable: %w", err)
	}
	realCache, err := filepath.EvalSymlinks(vfsCacheDir)
	if err != nil {
		return RWStoragePreflight{}, fmt.Errorf("VFS cache real path unavailable: %w", err)
	}
	if isSubpath(realJournal, realCache) || isSubpath(realCache, realJournal) {
		return RWStoragePreflight{}, errors.New("journal and VFS cache directories must not overlap")
	}
	if err := ValidateJournalStorage(journalDir); err != nil {
		return RWStoragePreflight{}, fmt.Errorf("journal storage: %w", err)
	}
	if err := ValidateJournalStorage(vfsCacheDir); err != nil {
		return RWStoragePreflight{}, fmt.Errorf("VFS cache storage: %w", err)
	}
	var entries []sdk.PendingUploadInfo
	if account {
		entries, err = sdk.ListAccountPendingUploads(journalDir)
	} else {
		entries, err = sdk.ListSandboxPendingUploads(root, journalDir)
	}
	if err != nil {
		return RWStoragePreflight{}, err
	}
	return RWStoragePreflight{
		JournalFilesystemAllowed:  true,
		VFSCacheFilesystemAllowed: true,
		PendingUploads:            len(entries),
	}, nil
}

func isSubpath(base, candidate string) bool {
	rel, err := filepath.Rel(filepath.Clean(base), filepath.Clean(candidate))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
