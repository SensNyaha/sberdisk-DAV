package sberdisk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// PurgeObservation describes a bounded GET observation, not global account
// absence or reclaimed quota. ExpectedAbsent means not at the original path
// and not in Trash. A cooperating exclusive owner must exclude restore/move.
type PurgeObservation struct {
	AttemptRecorded, CompletionRecorded, PendingRecorded bool
	ExpectedStillActive, ExpectedInTrash, ExpectedAbsent bool
	PathReused                                           bool
	PendingPathDigest                                    string // only a validated exact purge marker; no raw pathname
}

type ownedPurgeRecord struct {
	Version                             int
	Phase, OriginalDigest, IntentDigest string
	FileID, FileBytes                   int64
}

func ownedPurgeIntent(full string, id int64) string {
	return "trash-permanent-v1:" + full + ":" + strconv.FormatInt(id, 10)
}
func (j *sandboxUploadJournal) purgeRecord(full string, id, size int64, phase string) ownedPurgeRecord {
	return ownedPurgeRecord{1, phase, j.digest(full), j.digest(ownedPurgeIntent(full, id)), id, size}
}
func (j *sandboxUploadJournal) purgeRecordPath(full string, id int64, phase string) string {
	return filepath.Join(j.dir, j.digest(ownedPurgeIntent(full, id))+".trash-purge-"+phase)
}

// Do not follow symlinks or parse a growing/unbounded local receipt. Neither
// raw path nor provider response/session data is stored in purge evidence.
func readPrivatePurgeBlob(file string) ([]byte, error) {
	st, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 2048 || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil, ErrSandboxUploadOutcomeUncertain
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return nil, ErrSandboxUploadOutcomeUncertain
	}
	b, err := io.ReadAll(io.LimitReader(f, 2049))
	if err != nil || len(b) > 2048 || len(b) == 0 {
		return nil, ErrSandboxUploadOutcomeUncertain
	}
	return b, nil
}
func (j *sandboxUploadJournal) readPurgeRecord(full string, id, size int64, phase string) error {
	b, err := readPrivatePurgeBlob(j.purgeRecordPath(full, id, phase))
	if err != nil {
		return err
	}
	var record ownedPurgeRecord
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&record) != nil || record != j.purgeRecord(full, id, size, phase) {
		return ErrSandboxUploadOutcomeUncertain
	}
	var extra any
	if !errors.Is(d.Decode(&extra), io.EOF) {
		return ErrSandboxUploadOutcomeUncertain
	}
	return nil
}
func (j *sandboxUploadJournal) ensurePurgeRecord(full string, id, size int64, phase string) error {
	return j.writePurgeRecord(full, id, size, phase, true)
}

func (j *sandboxUploadJournal) writePurgeRecord(full string, id, size int64, phase string, allowExisting bool) error {
	file := j.purgeRecordPath(full, id, phase)
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		if !allowExisting {
			return ErrSandboxUploadOutcomeUncertain
		}
		if err = j.readPurgeRecord(full, id, size, phase); err != nil {
			return err
		}
		// Re-establish durability after a previous fsync/receipt observation
		// failure; do not overwrite an existing immutable record.
		f, err = os.OpenFile(file, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		return errors.Join(f.Sync(), f.Close(), j.syncDirectory())
	}
	if err != nil {
		return err
	}
	b, err := json.Marshal(j.purgeRecord(full, id, size, phase))
	if err == nil {
		_, err = f.Write(append(b, '\n'))
	}
	if err == nil {
		err = f.Sync()
	}
	closed := f.Close()
	if err != nil || closed != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, err, closed)
	}
	return j.syncDirectory()
}
func (j *sandboxUploadJournal) inspectPurgeEvidence(full string, id, size int64) (PurgeObservation, error) {
	var out PurgeObservation
	owned, err := j.readSoftDelete(full)
	if err != nil || owned.FileID != id || owned.FileBytes != size {
		return out, ErrWriteContractUnverified
	}
	for _, phase := range []string{"attempted", "absent"} {
		err = j.readPurgeRecord(full, id, size, phase)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return out, err
		}
		if phase == "attempted" {
			out.AttemptRecorded = err == nil
		} else {
			out.CompletionRecorded = err == nil
		}
	}
	intent := ownedPurgeIntent(full, id)
	_, err = readPrivatePurgeBlob(j.marker(intent))
	if err == nil {
		info, e := j.info(intent)
		if e != nil || info.Version != 2 || info.ExpectedSize != size || info.SourceSHA256 != "" {
			return out, ErrSandboxUploadOutcomeUncertain
		}
		out.PendingRecorded = true
		out.PendingPathDigest = j.digest(intent)
	} else if !errors.Is(err, os.ErrNotExist) {
		return out, err
	}
	if out.CompletionRecorded && !out.AttemptRecorded {
		return out, ErrSandboxUploadOutcomeUncertain
	}
	return out, nil
}

func (c *Client) purgeJournal(ctx context.Context, root, dir, full string, id, size int64) (*sandboxUploadJournal, error) {
	if c == nil || ctx == nil || id <= 0 || size <= 0 || validateSandboxRoot(root) != nil || !validCloudPath(full, false) || full == root || !strings.HasPrefix(full, root+"/") {
		return nil, ErrWriteContractUnverified
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return openSandboxUploadJournal(root, dir)
}

// accountPurgeJournal binds the account-root journal used by an explicitly
// enabled account writer to one exact disposable top-level test namespace.
// It deliberately does not make the account journal interchangeable with a
// sandbox-root journal.
func (c *Client) accountPurgeJournal(ctx context.Context, sandboxRoot, dir, full string, id, size int64) (*sandboxUploadJournal, error) {
	if c == nil || ctx == nil || id <= 0 || size <= 0 || validateSandboxRoot(sandboxRoot) != nil ||
		!validCloudPath(full, false) || path.Clean(full) != full || !strings.HasPrefix(full, sandboxRoot+"/") {
		return nil, ErrWriteContractUnverified
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return openSandboxUploadJournal("/", dir)
}

// InspectOwnedTrashPurge is strictly read-only (GET plus local reads), with
// no SandboxWriter. Missing trash alone is never authorization for POST.
func (c *Client) InspectOwnedTrashPurge(ctx context.Context, root, dir, full string, id, size int64) (PurgeObservation, error) {
	j, err := c.purgeJournal(ctx, root, dir, full, id, size)
	if err != nil {
		return PurgeObservation{}, err
	}
	out, err := j.inspectPurgeEvidence(full, id, size)
	if err != nil {
		return out, err
	}
	active, err := c.inspectActiveRemoval(ctx, full, id, size)
	out.ExpectedStillActive, out.PathReused = active.ExpectedStillActive, active.PathReused
	if err != nil || out.ExpectedStillActive {
		return out, err
	}
	trash, err := c.FindTrashedObjectByID(ctx, id)
	if trashLookupMiss(err) {
		out.ExpectedAbsent = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if trash.ID != id || trash.IsFolder || trash.Bytes != size || trash.Name != path.Base(full) {
		return out, ErrSandboxObjectChanged
	}
	out.ExpectedInTrash = true
	return out, nil
}

// InspectAccountOwnedTrashPurge is the read-only counterpart for an exact
// disposable object created by an account-root RW writer. The journal remains
// bound to account root, while the path must be inside one dedicated test root.
func (c *Client) InspectAccountOwnedTrashPurge(ctx context.Context, sandboxRoot, dir, full string, id, size int64) (PurgeObservation, error) {
	j, err := c.accountPurgeJournal(ctx, sandboxRoot, dir, full, id, size)
	if err != nil {
		return PurgeObservation{}, err
	}
	out, err := j.inspectPurgeEvidence(full, id, size)
	if err != nil {
		return out, err
	}
	active, err := c.inspectActiveRemoval(ctx, full, id, size)
	out.ExpectedStillActive, out.PathReused = active.ExpectedStillActive, active.PathReused
	if err != nil || out.ExpectedStillActive {
		return out, err
	}
	trash, err := c.FindTrashedObjectByID(ctx, id)
	if trashLookupMiss(err) {
		out.ExpectedAbsent = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if trash.ID != id || trash.IsFolder || trash.Bytes != size || trash.Name != path.Base(full) {
		return out, ErrSandboxObjectChanged
	}
	out.ExpectedInTrash = true
	return out, nil
}

// RecoverOwnedTrashPurge sends only GETs. It can durably commit observed
// absence and retire ONLY this exact purge's pending marker, never the owned
// soft-delete receipt, attempted/completed records or other quarantine.
// The caller must hold exclusive namespace ownership and confirm any earlier
// mutation process/request has ended; visibility is not a liveness test.
func (c *Client) RecoverOwnedTrashPurge(ctx context.Context, root, dir, full string, id, size int64) (PurgeObservation, error) {
	out, err := c.InspectOwnedTrashPurge(ctx, root, dir, full, id, size)
	if err != nil {
		return out, err
	}
	if !out.ExpectedAbsent || !out.AttemptRecorded && !out.PendingRecorded {
		return out, ErrSandboxUploadOutcomeUncertain
	}
	// The ID can be restored while the Trash listing is being read. Check
	// its original active parent again before committing the absence.
	active, err := c.inspectActiveRemoval(ctx, full, id, size)
	out.ExpectedStillActive = active.ExpectedStillActive
	out.PathReused = out.PathReused || active.PathReused
	if err != nil || out.ExpectedStillActive {
		out.ExpectedAbsent = false
		return out, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	j, err := c.purgeJournal(ctx, root, dir, full, id, size)
	if err != nil {
		return out, err
	}
	// A legacy trash-permanent-v1 purpose with a size-bound v2 marker may
	// predate the durable attempt receipt. It proves a possible request, not
	// permission to resend. Preserve/upgrade it before recording absence.
	if err = j.ensurePurgeRecord(full, id, size, "attempted"); err != nil {
		return out, err
	}
	if err = j.ensurePurgeRecord(full, id, size, "absent"); err != nil {
		return out, err
	}
	if out.PendingRecorded {
		if _, err = j.inspectPurgeEvidence(full, id, size); err != nil {
			return out, err
		}
		if err = j.release(ownedPurgeIntent(full, id)); err != nil {
			return out, err
		}
	}
	out.AttemptRecorded, out.CompletionRecorded, out.PendingRecorded = true, true, false
	out.PendingPathDigest = ""
	return out, nil
}

// RecoverAccountOwnedTrashPurge performs GET-only reconciliation against an
// account-root writer's journal, scoped to one exact disposable test root.
func (c *Client) RecoverAccountOwnedTrashPurge(ctx context.Context, sandboxRoot, dir, full string, id, size int64) (PurgeObservation, error) {
	out, err := c.InspectAccountOwnedTrashPurge(ctx, sandboxRoot, dir, full, id, size)
	if err != nil {
		return out, err
	}
	if !out.ExpectedAbsent || !out.AttemptRecorded && !out.PendingRecorded {
		return out, ErrSandboxUploadOutcomeUncertain
	}
	active, err := c.inspectActiveRemoval(ctx, full, id, size)
	out.ExpectedStillActive = active.ExpectedStillActive
	out.PathReused = out.PathReused || active.PathReused
	if err != nil || out.ExpectedStillActive {
		out.ExpectedAbsent = false
		return out, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	j, err := c.accountPurgeJournal(ctx, sandboxRoot, dir, full, id, size)
	if err != nil {
		return out, err
	}
	if err = j.ensurePurgeRecord(full, id, size, "attempted"); err != nil {
		return out, err
	}
	if err = j.ensurePurgeRecord(full, id, size, "absent"); err != nil {
		return out, err
	}
	if out.PendingRecorded {
		if _, err = j.inspectPurgeEvidence(full, id, size); err != nil {
			return out, err
		}
		if err = j.release(ownedPurgeIntent(full, id)); err != nil {
			return out, err
		}
	}
	out.AttemptRecorded, out.CompletionRecorded, out.PendingRecorded = true, true, false
	out.PendingPathDigest = ""
	return out, nil
}
