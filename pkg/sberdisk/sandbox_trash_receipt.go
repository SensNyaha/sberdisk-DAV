package sberdisk

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// softDeleteReceipt is a privacy-preserving, crash-durable record of the
// EXACT cloud ID before the first POST /files/delete. Without this record,
// a name-only flattened trash listing cannot prove ownership safely.
type softDeleteReceipt struct {
	Version    int    `json:"version"`
	PathDigest string `json:"pathDigest"`
	FileID     int64  `json:"fileId"`
	FileBytes  int64  `json:"fileBytes"`
}

func (j *sandboxUploadJournal) softDeletePath(full string) string {
	return filepath.Join(j.dir, j.digest(full)+".trash-owned")
}
func (j *sandboxUploadJournal) recordSoftDelete(full string, id, size int64) error {
	if j == nil || id <= 0 || size < 0 {
		return ErrWriteContractUnverified
	}
	target := j.softDeletePath(full)
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return ErrSandboxUploadOutcomeUncertain
	}
	if err != nil {
		return err
	}
	record := softDeleteReceipt{Version: 1, PathDigest: j.digest(full), FileID: id, FileBytes: size}
	blob, err := json.Marshal(record)
	if err == nil {
		_, err = f.Write(append(blob, '\n'))
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		// Never remove a partially written marker after a failed fsync.
		return errors.Join(ErrSandboxUploadOutcomeUncertain, err, closeErr)
	}
	if err := j.syncDirectory(); err != nil {
		return err
	}
	return nil
}
func (j *sandboxUploadJournal) readSoftDelete(full string) (softDeleteReceipt, error) {
	if j == nil {
		return softDeleteReceipt{}, ErrWriteContractUnverified
	}
	file := j.softDeletePath(full)
	st, err := os.Lstat(file)
	if err != nil {
		return softDeleteReceipt{}, err
	}
	if !st.Mode().IsRegular() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return softDeleteReceipt{}, ErrSandboxUploadOutcomeUncertain
	}
	f, err := os.Open(file)
	if err != nil {
		return softDeleteReceipt{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return softDeleteReceipt{}, ErrSandboxUploadOutcomeUncertain
	}
	body, err := io.ReadAll(io.LimitReader(f, 2049))
	if err != nil || len(body) == 0 || len(body) > 2048 {
		return softDeleteReceipt{}, ErrSandboxUploadOutcomeUncertain
	}
	var record softDeleteReceipt
	if json.Unmarshal(body, &record) != nil || record.Version != 1 ||
		record.PathDigest != j.digest(full) || record.FileID <= 0 || record.FileBytes < 0 {
		return softDeleteReceipt{}, ErrSandboxUploadOutcomeUncertain
	}
	return record, nil
}
