package sberdisk

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// OwnedUploadInfo records the SDK-observed successful upload and complete
// local source checksum. It contains no raw path, URL, session or credential.
// A consumer still needs fresh independent cloud integrity/reference proof
// and its own mutation authorization; this receipt alone is not GC consent.
type OwnedUploadInfo struct {
	Version      int       `json:"version"`
	PathDigest   string    `json:"pathDigest"`
	FileID       int64     `json:"fileId"`
	FileBytes    int64     `json:"fileBytes"`
	SourceSHA256 string    `json:"sourceSha256"`
	CreatedAt    time.Time `json:"createdAt"`
	ConfirmedAt  time.Time `json:"confirmedAt"`
	OwnerSHA256  string    `json:"ownerSha256,omitempty"`
}

func (j *sandboxUploadJournal) ownedUploadPath(full string, id int64) string {
	return filepath.Join(j.dir, j.digest(full)+"-"+strconv.FormatInt(id, 10)+".upload-owned")
}

func (r OwnedUploadInfo) valid(digest string, id int64) bool {
	versionOK := r.Version == 1 && r.OwnerSHA256 == "" || r.Version == 2 && validPendingDigest(r.OwnerSHA256)
	return versionOK && r.PathDigest == digest && r.FileID == id && id > 0 && r.FileBytes >= 0 && validPendingDigest(r.SourceSHA256) && !r.CreatedAt.IsZero() && !r.ConfirmedAt.IsZero()
}

func (j *sandboxUploadJournal) recordOwnedUpload(full string, id, size int64) error {
	if j == nil || id <= 0 || size < 0 {
		return ErrWriteContractUnverified
	}
	pending, err := j.info(full)
	if err != nil {
		return err
	}
	if (pending.Version != 2 && pending.Version != 3 && pending.Version != PendingUploadPrehashedVersion) || pending.ExpectedSize != size || !validPendingDigest(pending.SourceSHA256) || pending.CreatedAt.IsZero() {
		return ErrSandboxUploadOutcomeUncertain
	}
	record := OwnedUploadInfo{Version: 1, PathDigest: j.digest(full), FileID: id, FileBytes: size, SourceSHA256: pending.SourceSHA256, CreatedAt: pending.CreatedAt, ConfirmedAt: time.Now().UTC()}
	if pending.Version == 3 {
		record.Version, record.OwnerSHA256 = 2, pending.OwnerSHA256
	}
	blob, err := json.Marshal(record)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(j.ownedUploadPath(full, id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	_, err = f.Write(append(blob, '\n'))
	if err == nil {
		err = f.Sync()
	}
	closed := f.Close()
	if err != nil || closed != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, err, closed)
	}
	return j.syncDirectory()
}

func (j *sandboxUploadJournal) readOwnedUpload(full string, id int64) (OwnedUploadInfo, error) {
	return j.readOwnedUploadSync(full, id, false)
}

func (j *sandboxUploadJournal) readOwnedUploadSync(full string, id int64, durable bool) (OwnedUploadInfo, error) {
	var out OwnedUploadInfo
	if j == nil || id <= 0 {
		return out, ErrWriteContractUnverified
	}
	file := j.ownedUploadPath(full, id)
	st, err := os.Lstat(file)
	if err != nil {
		return out, err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 2048 || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return out, ErrSandboxUploadOutcomeUncertain
	}
	flags := os.O_RDONLY
	if durable {
		flags = os.O_RDWR
	}
	f, err := os.OpenFile(file, flags, 0)
	if err != nil {
		return out, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return out, ErrSandboxUploadOutcomeUncertain
	}
	d := json.NewDecoder(io.LimitReader(f, 2049))
	d.DisallowUnknownFields()
	if d.Decode(&out) != nil || !out.valid(j.digest(full), id) {
		return OwnedUploadInfo{}, ErrSandboxUploadOutcomeUncertain
	}
	var extra any
	if !errors.Is(d.Decode(&extra), io.EOF) {
		return OwnedUploadInfo{}, ErrSandboxUploadOutcomeUncertain
	}
	if durable {
		if err := f.Sync(); err != nil {
			return OwnedUploadInfo{}, err
		}
	}
	return out, nil
}

// PrepareConfirmedSandboxUploadRelease binds a residual pending3 marker to
// the original durable owner receipt. The returned operation does local IO
// only, and may be called only after fresh verification of this exact object
// and its complete digest. The caller must hold exclusive namespace/journal
// ownership and establish that the original upload process has terminated.
// A missing pending marker returns nil; no receipt or ownership is created.
func PrepareConfirmedSandboxUploadRelease(root, dir, full, owner string, id, size int64, sourceSHA string) (func() error, error) {
	if err := validateSandboxRoot(root); err != nil {
		return nil, err
	}
	j, err := openSandboxUploadJournal(root, dir)
	if err != nil {
		return nil, err
	}
	return j.prepareConfirmedUploadRelease(full, owner, id, size, sourceSHA)
}

func (j *sandboxUploadJournal) prepareConfirmedUploadRelease(full, owner string, id, size int64, sourceSHA string) (func() error, error) {
	if !validCloudPath(full, false) || (j.root != "/" && !strings.HasPrefix(full, j.root+"/")) ||
		id <= 0 || size < 0 || !validPendingDigest(owner) || !validPendingDigest(sourceSHA) {
		return nil, ErrWriteContractUnverified
	}
	marker := j.marker(full)
	st, err := os.Lstat(marker)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	pending, err := j.info(full)
	if err != nil || pending.Version != 3 || pending.OwnerSHA256 != owner || pending.ExpectedSize != size || pending.SourceSHA256 != sourceSHA {
		return nil, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	receipt, err := j.readOwnedUpload(full, id)
	if err != nil || receipt.Version != 2 || receipt.OwnerSHA256 != owner || receipt.FileBytes != size || receipt.SourceSHA256 != sourceSHA || !receipt.CreatedAt.Equal(pending.CreatedAt) || receipt.ConfirmedAt.Before(receipt.CreatedAt) {
		return nil, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	return func() error {
		current, err := os.Lstat(marker)
		if err != nil || !os.SameFile(st, current) || st.Mode() != current.Mode() {
			return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		now, err := j.info(full)
		if err != nil || now != pending {
			return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		durable, err := j.readOwnedUploadSync(full, id, true)
		if err != nil || durable != receipt {
			return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		if err := j.syncDirectory(); err != nil {
			return err
		}
		return j.release(full)
	}, nil
}

// ReadSandboxOwnedUpload performs local bounded receipt verification only.
// Missing historical provenance is an error; no cloud object/name/content is
// scanned or automatically adopted and no SDK writer is constructed.
func ReadSandboxOwnedUpload(root, dir, full string, id int64) (OwnedUploadInfo, error) {
	if err := validateSandboxRoot(root); err != nil {
		return OwnedUploadInfo{}, err
	}
	if id <= 0 || !validCloudPath(full, false) || full == root || !strings.HasPrefix(full, root+"/") {
		return OwnedUploadInfo{}, ErrWriteContractUnverified
	}
	j, err := openSandboxUploadJournal(root, dir)
	if err != nil {
		return OwnedUploadInfo{}, err
	}
	return j.readOwnedUpload(full, id)
}

// ReadSandboxOwnedUploadFor additionally requires an exact caller context.
// A legacy receipt or matching content alone cannot establish this binding.
// It performs local inspection only; owner is not deletion/upload authority.
func ReadSandboxOwnedUploadFor(root, dir, full string, id int64, owner string) (OwnedUploadInfo, error) {
	if !validPendingDigest(owner) {
		return OwnedUploadInfo{}, ErrWriteContractUnverified
	}
	r, err := ReadSandboxOwnedUpload(root, dir, full, id)
	if err != nil {
		return OwnedUploadInfo{}, err
	}
	if r.Version != 2 || r.OwnerSHA256 != owner {
		return OwnedUploadInfo{}, ErrSandboxUploadOutcomeUncertain
	}
	return r, nil
}
