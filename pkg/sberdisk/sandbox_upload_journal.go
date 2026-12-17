package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// PendingUploadPrehashedVersion marks a source digest computed before session
// dispatch. Its presence says nothing about bytes sent to the provider.
const PendingUploadPrehashedVersion = 4

// PendingUploadInfo is safe for diagnostic output: it contains NO raw
// cloud pathname, bearer token, signed URL or upload session ID.
type PendingUploadInfo struct {
	Version               int       `json:"version"`
	PathDigest            string    `json:"pathDigest"`
	ExpectedSize          int64     `json:"expectedSize"`           // -1 for legacy v11 markers
	SourceSHA256          string    `json:"sourceSha256,omitempty"` // after a complete source read, or prepared before dispatch in v4
	CreatedAt             time.Time `json:"createdAt,omitempty"`
	OwnerSHA256           string    `json:"ownerSha256,omitempty"`           // opaque caller integrity context, never authorization
	MultipartAcknowledged bool      `json:"multipartAcknowledged,omitempty"` // complete successful response, not an ownership receipt
}

type sandboxUploadJournal struct {
	dir  string
	root string
	mu   sync.RWMutex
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

func (j *sandboxUploadJournal) digest(full string) string {
	sum := sha256.Sum256([]byte("sberdisk-sandbox-upload-v1\x00" + j.root + "\x00" + full))
	return hex.EncodeToString(sum[:])
}

func (j *sandboxUploadJournal) marker(full string) string {
	return filepath.Join(j.dir, j.digest(full)+".pending")
}

func (j *sandboxUploadJournal) syncDirectory() error {
	if runtime.GOOS == "windows" {
		// Linux is the supported crash-durable FUSE target.
		return nil
	}
	d, err := os.Open(j.dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// acquire writes and fsyncs a privacy-preserving marker BEFORE the session
// POST. O_EXCL also prevents concurrent writers from claiming the same path.
// Optional size allows legacy in-package tests using acquire(full).
func (j *sandboxUploadJournal) acquire(full string, sizes ...int64) error {
	if len(sizes) > 1 {
		return errors.New("invalid pending upload size arguments")
	}
	size := int64(-1)
	if len(sizes) == 1 {
		size = sizes[0]
	}
	if size < -1 {
		return errors.New("invalid pending upload size")
	}
	return j.acquireWithOwner(full, size, "")
}

func (j *sandboxUploadJournal) acquireWithOwner(full string, size int64, owner string) error {
	return j.acquireUpload(full, size, owner, "")
}

func (j *sandboxUploadJournal) acquireUpload(full string, size int64, owner, preparedSHA string) error {
	if size < -1 || owner != "" && (size < 0 || !validPendingDigest(owner)) ||
		preparedSHA != "" && (owner != "" || size < 0 || !validPendingDigest(preparedSHA)) {
		return ErrWriteContractUnverified
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	f, err := os.OpenFile(j.marker(full), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return ErrSandboxUploadOutcomeUncertain
	}
	if err != nil {
		// Windows may report an existing directory at this pathname as
		// ERROR_ACCESS_DENIED instead of ERROR_FILE_EXISTS. Any existing
		// marker path must quarantine the upload, regardless of its type.
		if _, statErr := os.Lstat(j.marker(full)); statErr == nil {
			return ErrSandboxUploadOutcomeUncertain
		}
		return fmt.Errorf("sandbox upload journal acquire failed: %w", err)
	}
	record := PendingUploadInfo{
		Version: 2, PathDigest: j.digest(full), ExpectedSize: size,
		CreatedAt: time.Now().UTC(),
	}
	if owner != "" {
		record.Version, record.OwnerSHA256 = 3, owner
	}
	if preparedSHA != "" {
		record.Version, record.SourceSHA256 = PendingUploadPrehashedVersion, preparedSHA
	}
	body, marshalErr := json.Marshal(record)
	var writeErr error
	if marshalErr == nil {
		_, writeErr = f.Write(append(body, '\n'))
	}
	if marshalErr != nil || writeErr != nil {
		writeErr = errors.Join(marshalErr, writeErr)
	}
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		// Fail closed: the marker may be partially written; never delete it.
		return errors.Join(errors.New("sandbox upload journal durability failed"), writeErr, closeErr)
	}
	if err := j.syncDirectory(); err != nil {
		return fmt.Errorf("sandbox upload journal directory sync failed: %w", err)
	}
	return nil
}

func validPendingDigest(digest string) bool {
	if len(digest) != sha256.Size*2 {
		return false
	}
	for _, c := range digest {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func (j *sandboxUploadJournal) readMarker(marker, digest string) (PendingUploadInfo, error) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.readMarkerLocked(marker, digest)
}

func (j *sandboxUploadJournal) readMarkerLocked(marker, digest string) (PendingUploadInfo, error) {
	result := PendingUploadInfo{PathDigest: digest, ExpectedSize: -1}
	st, err := os.Lstat(marker)
	if err != nil {
		return result, err
	}
	if !st.Mode().IsRegular() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return result, ErrSandboxUploadOutcomeUncertain
	}
	f, err := os.Open(marker)
	if err != nil {
		return result, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) || st.Mode() != opened.Mode() {
		return result, ErrSandboxUploadOutcomeUncertain
	}
	// Bound the untrusted local marker before allocating bytes.
	body, err := io.ReadAll(io.LimitReader(f, 2049))
	if err != nil {
		return result, err
	}
	// Backward-compatibility: v11 markers have no recorded size or hash.
	if string(body) == "sberdisk-sandbox-pending-v1\n" {
		result.Version = 1
		return result, nil
	}
	if len(body) > 2048 || len(body) == 0 {
		return result, errors.New("invalid journal marker length; quarantine retained")
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return PendingUploadInfo{}, errors.New("invalid journal marker; quarantine retained")
	}
	validVersion := result.Version == 2 && result.OwnerSHA256 == "" ||
		result.Version == 3 && validPendingDigest(result.OwnerSHA256) && result.ExpectedSize >= 0 && !result.CreatedAt.IsZero() ||
		result.Version == PendingUploadPrehashedVersion && result.OwnerSHA256 == "" && result.ExpectedSize >= 0 && !result.CreatedAt.IsZero() && validPendingDigest(result.SourceSHA256)
	if !validVersion || result.PathDigest != digest || result.ExpectedSize < -1 ||
		(result.SourceSHA256 != "" && !validPendingDigest(result.SourceSHA256)) {
		return PendingUploadInfo{}, errors.New("invalid journal metadata; quarantine retained")
	}
	if result.MultipartAcknowledged && (result.ExpectedSize < 0 || result.CreatedAt.IsZero() || !validPendingDigest(result.SourceSHA256)) {
		return PendingUploadInfo{}, errors.New("invalid multipart acknowledgment; quarantine retained")
	}
	return result, nil
}

// info returns the expected metadata for one path if its marker exists.
// A missing entry is NOT proof that a remote upload session is absent.
func (j *sandboxUploadJournal) info(full string) (PendingUploadInfo, error) {
	return j.readMarker(j.marker(full), j.digest(full))
}

// list is a local operation only: it never calls the cloud.
func (j *sandboxUploadJournal) list() ([]PendingUploadInfo, error) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	entries, err := os.ReadDir(j.dir)
	if err != nil {
		return nil, fmt.Errorf("sandbox journal scan failed: %w", err)
	}
	result := make([]PendingUploadInfo, 0)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".pending") {
			continue
		}
		digest := strings.TrimSuffix(name, ".pending")
		if !validPendingDigest(digest) || !entry.Type().IsRegular() {
			return nil, errors.New("invalid pending marker type or name; quarantine retained")
		}
		info, err := j.readMarkerLocked(filepath.Join(j.dir, name), digest)
		if err != nil {
			return nil, err
		}
		result = append(result, info)
	}
	return result, nil
}

func (j *sandboxUploadJournal) hasAnyPending(ctx context.Context) (bool, error) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	dir, err := os.Open(j.dir)
	if err != nil {
		return false, fmt.Errorf("sandbox upload journal scan failed: %w", err)
	}
	defer dir.Close()

	// Receipts accumulate throughout the life of a volume. The cleanup
	// fence only needs to know whether any pending name exists.
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		names, err := dir.Readdirnames(128)
		if err != nil && err != io.EOF {
			return false, fmt.Errorf("sandbox upload journal scan failed: %w", err)
		}
		for _, name := range names {
			if filepath.Ext(name) == ".pending" {
				return true, nil
			}
		}
		if err == io.EOF {
			return false, ctx.Err()
		}
	}
}

func (j *sandboxUploadJournal) contains(full string) (bool, error) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	_, err := os.Lstat(j.marker(full))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, fmt.Errorf("sandbox upload journal inspection failed: %w", err)
}

// setSourceChecksum atomically updates metadata. If interrupted, the old
// marker survives and still blocks any retry. This never clears quarantine.
func (j *sandboxUploadJournal) setSourceChecksum(full, digest string) error {
	if !validPendingDigest(digest) {
		return errors.New("invalid source SHA-256")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	info, err := j.readMarkerLocked(j.marker(full), j.digest(full))
	if err != nil {
		return err
	}
	if info.Version != 2 && info.Version != 3 || info.MultipartAcknowledged {
		return errors.New("cannot update source checksum in this pending marker")
	}
	info.SourceSHA256 = digest
	return j.replacePendingRecordLocked(full, info)
}

func (j *sandboxUploadJournal) recordMultipartAcknowledgment(full string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	info, err := j.readMarkerLocked(j.marker(full), j.digest(full))
	if err != nil {
		return err
	}
	if info.Version < 2 || info.ExpectedSize < 0 || info.CreatedAt.IsZero() ||
		!validPendingDigest(info.SourceSHA256) || info.MultipartAcknowledged {
		return errors.New("cannot record multipart acknowledgment in this pending marker")
	}
	info.MultipartAcknowledged = true
	return j.replacePendingRecordLocked(full, info)
}

func (j *sandboxUploadJournal) replacePendingRecord(full string, info PendingUploadInfo) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.replacePendingRecordLocked(full, info)
}

func (j *sandboxUploadJournal) replacePendingRecordLocked(full string, info PendingUploadInfo) error {
	body, err := json.Marshal(info)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(j.dir, ".pending-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	_, writeErr := tmp.Write(append(body, '\n'))
	if writeErr == nil {
		writeErr = tmp.Sync()
	}
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		return errors.Join(writeErr, closeErr)
	}
	if err := renameJournalMarker(tmp.Name(), j.marker(full)); err != nil {
		return err
	}
	return j.syncDirectory()
}

// A marker is removed ONLY on confirmed success or before the first
// potentially mutating session POST. Even HTTP 409 after session POST
// is ambiguous. An unresolved request must keep its marker. Recovery of a
// confirmed owner receipt uses PrepareConfirmedSandboxUploadRelease first.
func (j *sandboxUploadJournal) release(full string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := os.Remove(j.marker(full)); err != nil {
		return fmt.Errorf("sandbox upload journal release failed: %w", err)
	}
	if err := j.syncDirectory(); err != nil {
		return fmt.Errorf("sandbox upload journal release sync failed: %w", err)
	}
	return nil
}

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

// NewAccountWriterWithJournal explicitly enables account-root mutations.
// Do not use a sandbox journal here: account and sandbox receipts have
// different scope bindings. Root creation/removal stays forbidden.
func NewAccountWriterWithJournal(c *Client, accountWrites bool, journalDir string) (*SandboxWriter, error) {
	if !accountWrites {
		return nil, ErrWriteContractUnverified
	}
	w, err := newMutationWriter(c, "/")
	if err != nil {
		return nil, err
	}
	j, err := openSandboxUploadJournal("/", journalDir)
	if err != nil {
		return nil, err
	}
	w.journal = j
	return w, nil
}

// ListAccountPendingUploads scans local account-root journal markers only.
func ListAccountPendingUploads(journalDir string) ([]PendingUploadInfo, error) {
	j, err := openSandboxUploadJournal("/", journalDir)
	if err != nil {
		return nil, err
	}
	return j.list()
}

// ListSandboxPendingUploads only scans private local journal markers.
// No credentials or cloud network access are needed.
func ListSandboxPendingUploads(root, journalDir string) ([]PendingUploadInfo, error) {
	if err := validateSandboxRoot(root); err != nil {
		return nil, err
	}
	j, err := openSandboxUploadJournal(root, journalDir)
	if err != nil {
		return nil, err
	}
	return j.list()
}

// ReadAccountPendingUpload inspects a single private account journal marker.
func ReadAccountPendingUpload(journalDir, full string) (PendingUploadInfo, error) {
	if !validCloudPath(full, false) {
		return PendingUploadInfo{}, ErrWriteContractUnverified
	}
	j, err := openSandboxUploadJournal("/", journalDir)
	if err != nil {
		return PendingUploadInfo{}, err
	}
	return j.info(full)
}

// ReadSandboxPendingUpload resolves one operator-provided full path to its
// digest marker. It never stores or prints that path.
func ReadSandboxPendingUpload(root, journalDir, full string) (PendingUploadInfo, error) {
	if err := validateSandboxRoot(root); err != nil {
		return PendingUploadInfo{}, err
	}
	if !validCloudPath(full, false) || (full != root && !strings.HasPrefix(full, root+"/")) || full == root {
		return PendingUploadInfo{}, ErrWriteContractUnverified
	}
	j, err := openSandboxUploadJournal(root, journalDir)
	if err != nil {
		return PendingUploadInfo{}, err
	}
	return j.info(full)
}
