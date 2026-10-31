package sberdisk

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// sandboxUploadJournal is an optional, fail-closed on-disk write-ahead
// quarantine. Each hashed pathname has an O_EXCL marker, shared across
// SDK instances and processes using the same persistent directory.
// No cloud path, session identifier or credentials are written to disk.
type sandboxUploadJournal struct {
	dir  string
	root string
}

func openSandboxUploadJournal(root, dir string) (*sandboxUploadJournal, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("sandbox upload journal directory must be absolute")
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return nil, fmt.Errorf("sandbox upload journal unavailable: %w", err)
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("sandbox upload journal must be a real directory")
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("sandbox upload journal requires directory mode 0700")
	}
	return &sandboxUploadJournal{dir: dir, root: root}, nil
}

func (j *sandboxUploadJournal) marker(full string) string {
	sum := sha256.Sum256([]byte("sberdisk-sandbox-upload-v1\x00" + j.root + "\x00" + full))
	return filepath.Join(j.dir, hex.EncodeToString(sum[:])+".pending")
}

func (j *sandboxUploadJournal) syncDirectory() error {
	if runtime.GOOS == "windows" {
		// Go/Windows cannot fsync a directory handle. Linux is the
		// supported FUSE target; Windows has weaker crash guarantees.
		return nil
	}
	d, err := os.Open(j.dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// acquire MUST precede any cloud mutation. A crash after writing this
// marker conservatively blocks the pathname even if no request was sent.
func (j *sandboxUploadJournal) acquire(full string) error {
	f, err := os.OpenFile(j.marker(full), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return ErrSandboxUploadOutcomeUncertain
	}
	if err != nil {
		return fmt.Errorf("sandbox upload journal acquire failed: %w", err)
	}
	_, writeErr := f.Write([]byte("sberdisk-sandbox-pending-v1\n"))
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		// Leave the marker in place: a subsequent call must fail closed.
		return errors.Join(errors.New("sandbox upload journal durability failed"), writeErr, closeErr)
	}
	if err := j.syncDirectory(); err != nil {
		return fmt.Errorf("sandbox upload journal directory sync failed: %w", err)
	}
	return nil
}

// hasAnyPending prevents deletion of a containing folder while a session
// may still refer to a hidden/pending child. Keep one journal per sandbox.
func (j *sandboxUploadJournal) hasAnyPending() (bool, error) {
	entries, err := os.ReadDir(j.dir)
	if err != nil {
		return false, fmt.Errorf("sandbox upload journal scan failed: %w", err)
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".pending" {
			return true, nil
		}
	}
	return false, nil
}

func (j *sandboxUploadJournal) contains(full string) (bool, error) {
	_, err := os.Lstat(j.marker(full))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, fmt.Errorf("sandbox upload journal inspection failed: %w", err)
}

// release is allowed ONLY after a verified success or prior to the
// first mutating POST (or a definitive, pre-session HTTP conflict).
// Uncertain outcomes deliberately retain the persistent marker.
func (j *sandboxUploadJournal) release(full string) error {
	if err := os.Remove(j.marker(full)); err != nil {
		return fmt.Errorf("sandbox upload journal release failed: %w", err)
	}
	if err := j.syncDirectory(); err != nil {
		return fmt.Errorf("sandbox upload journal release sync failed: %w", err)
	}
	return nil
}

// NewSandboxWriterWithJournal enables crash-persistent, cross-process
// pathname reservations in a pre-created, private, PERSISTENT directory.
// Every instance writing the same sandbox root must share this directory.
// An absent or inaccessible journal MUST prevent uploads, not fall back
// to the in-memory-only writer.
func NewSandboxWriterWithJournal(c *Client, root, journalDir string) (*SandboxWriter, error) {
	w, err := NewSandboxWriter(c, root)
	if err != nil {
		return nil, err
	}
	j, err := openSandboxUploadJournal(root, journalDir)
	if err != nil {
		return nil, err
	}
	w.journal = j
	return w, nil
}
