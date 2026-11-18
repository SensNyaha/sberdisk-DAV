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
	if (pending.Version != 2 && pending.Version != 3) || pending.ExpectedSize != size || !validPendingDigest(pending.SourceSHA256) || pending.CreatedAt.IsZero() {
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
	f, err := os.Open(file)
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
	return out, nil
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
