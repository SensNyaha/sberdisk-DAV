package sberdisk

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"

	"example.com/go-sberdisk/internal/filelock"
)

// ErrReplacementPending forbids restarting a multi-step replacement.
// Inspection is read-only; neither a missing name nor a visible candidate
// authorizes replaying a mutation whose response may have been lost.
var ErrReplacementPending = errors.New("sandbox replacement requires read-only reconciliation")

type ReplacementReceipt struct {
	Transaction string
	Current     Entry
	Backup      Entry
}

// Private local record: paths never enter diagnostic errors or public logs.
// Previous content is retained under Backup; no cloud DELETE is performed.
type replacementRecord struct {
	Version        int    `json:"version"`
	Transaction    string `json:"transaction"`
	Target         string `json:"target"`
	Candidate      string `json:"candidate"`
	Backup         string `json:"backup"`
	PreviousID     int64  `json:"previousId"`
	PreviousSize   int64  `json:"previousSize"`
	PreviousSHA256 string `json:"previousSha256"`
	CandidateID    int64  `json:"candidateId"`
	Size           int64  `json:"size"`
	SHA256         string `json:"sha256"`
	Phase          string `json:"phase"`
}

func (w *SandboxWriter) replacementPath(full string) string {
	return filepath.Join(w.journal.dir, w.journal.digest(full)+".replacement")
}

func (w *SandboxWriter) saveReplacement(r replacementRecord, exclusive bool) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	name := w.replacementPath(r.Target)
	if exclusive {
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if errors.Is(err, os.ErrExist) {
			return ErrReplacementPending
		}
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		err = errors.Join(err, f.Sync(), f.Close())
		if err != nil {
			return err
		}
		return w.journal.syncDirectory()
	}
	f, err := os.CreateTemp(w.journal.dir, ".replacement-update-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, err = f.Write(data)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	if err = os.Rename(tmp, name); err != nil {
		return err
	}
	return w.journal.syncDirectory()
}

func (w *SandboxWriter) loadReplacement(full string) (replacementRecord, error) {
	var r replacementRecord
	name := w.replacementPath(full)
	info, err := os.Lstat(name)
	if err != nil {
		return r, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 8192 {
		return r, ErrReplacementPending
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(data, &r) != nil || (r.Version != 1 && r.Version != 2) || r.Target != full || !validPendingDigest(r.Transaction) || r.Candidate != path.Join(path.Dir(full), ".go-sberdisk-new-"+r.Transaction+".bin") || r.Backup != path.Join(path.Dir(full), ".go-sberdisk-previous-"+r.Transaction+".bin") || r.PreviousID <= 0 || r.PreviousSize < 0 || r.Size < 0 || !validPendingDigest(r.PreviousSHA256) {
		return replacementRecord{}, ErrReplacementPending
	}
	switch r.Phase {
	case "preparing":
		if r.CandidateID != 0 || r.SHA256 != "" {
			return replacementRecord{}, ErrReplacementPending
		}
	case "candidate_verified", "reserved", "old_renamed", "published", "verified", "complete", "old_rename_intent", "publish_rename_intent":
		if r.CandidateID <= 0 || r.CandidateID == r.PreviousID || !validPendingDigest(r.SHA256) {
			return replacementRecord{}, ErrReplacementPending
		}
		if r.Version == 1 && (r.Phase == "old_rename_intent" || r.Phase == "publish_rename_intent") {
			return replacementRecord{}, ErrReplacementPending
		}
	default:
		return replacementRecord{}, ErrReplacementPending
	}
	return r, nil
}

// hashReplacementObject checks identity/size/path on both sides of a bounded
// streaming download. No local whole-file buffer or raw response is retained.
func (w *SandboxWriter) hashReplacementObject(ctx context.Context, full string, id, size int64) (Entry, string, error) {
	e, err := w.c.Find(ctx, full)
	if err != nil {
		return Entry{}, "", err
	}
	valid := func(e Entry) bool {
		return !e.IsFolder && e.ID == id && e.Bytes == size && recoveryEntryMatchesPath(e, full)
	}
	if !valid(e) {
		return Entry{}, "", errors.New("replacement object identity changed")
	}
	r, err := w.downloadForReadback(ctx, full, e)
	if err != nil {
		return Entry{}, "", err
	}
	h := sha256.New()
	n, err := io.CopyBuffer(h, io.LimitReader(r.Body, uploadSizePlusOne(size)), make([]byte, 64<<10))
	closeErr := r.Body.Close()
	if err != nil || closeErr != nil {
		return Entry{}, "", errors.New("replacement readback failed")
	}
	if n != size {
		return Entry{}, "", errors.New("replacement readback length differs")
	}
	after, err := w.c.Find(ctx, full)
	if err != nil {
		return Entry{}, "", err
	}
	if !valid(after) || e.ChangedAt != "" && after.ChangedAt != e.ChangedAt {
		return Entry{}, "", errors.New("replacement object changed during readback")
	}
	return after, hex.EncodeToString(h.Sum(nil)), nil
}

// ReplaceWithBackup implements NON-ATOMIC client-managed replacement using
// only create-only upload and the observed exact-name rename API. It requires
// an expected existing ID, retains the old content, and never rolls back or
// retries after an uncertain response. The target is briefly absent between
// the two renames; this is not a provider overwrite/CAS primitive.
func (w *SandboxWriter) ReplaceWithBackup(ctx context.Context, full string, expectedID int64, mime string, size int64, source io.Reader) (receipt ReplacementReceipt, err error) {
	if w.journal == nil || !w.scope(full) || full == w.root || !validFileName(path.Base(full)) || expectedID <= 0 || source == nil || size < 0 {
		return receipt, ErrWriteContractUnverified
	}
	if err = ctx.Err(); err != nil {
		return receipt, err
	}
	release, err := w.claimUpload(full)
	if err != nil {
		return receipt, err
	}
	defer release()
	lock, err := filelock.Acquire(w.replacementPath(full) + ".guard")
	if err != nil {
		return receipt, ErrReplacementPending
	}
	defer lock.Close()
	if pending, e := w.journal.hasAnyPending(); e != nil || pending {
		return receipt, ErrReplacementPending
	}
	if old, e := w.loadReplacement(full); e == nil {
		if old.Phase != "complete" {
			return receipt, ErrReplacementPending
		}
		current, e := w.c.Find(ctx, full)
		if e != nil {
			return receipt, e
		}
		if current.IsFolder || current.ID != expectedID {
			return receipt, errors.New("replacement expected object differs")
		}
		// Completed receipts are archived locally before a later independent
		// replacement. An O_EXCL archive prevents racing owners from clearing
		// a newly created active transaction.
		archive := filepath.Join(w.journal.dir, w.journal.digest(full)+"."+old.Transaction+".completed-replacement")
		data, _ := json.Marshal(old)
		f, e := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return receipt, ErrReplacementPending
		}
		_, e = f.Write(data)
		e = errors.Join(e, f.Sync(), f.Close())
		if e != nil {
			return receipt, e
		}
		if e = os.Remove(w.replacementPath(full)); e != nil {
			return receipt, e
		}
		if e = w.journal.syncDirectory(); e != nil {
			return receipt, e
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return receipt, ErrReplacementPending
	}
	original, err := w.c.Find(ctx, full)
	if err != nil {
		return receipt, err
	}
	if original.IsFolder || original.ID != expectedID || original.Bytes < 0 {
		return receipt, errors.New("replacement expected object differs")
	}
	_, oldSHA, err := w.hashReplacementObject(ctx, full, original.ID, original.Bytes)
	if err != nil {
		return receipt, err
	}
	var nonce [32]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return receipt, err
	}
	tx := hex.EncodeToString(nonce[:])
	parent := path.Dir(full)
	r := replacementRecord{Version: 2, Transaction: tx, Target: full, Candidate: path.Join(parent, ".go-sberdisk-new-"+tx+".bin"), Backup: path.Join(parent, ".go-sberdisk-previous-"+tx+".bin"), PreviousID: original.ID, PreviousSize: original.Bytes, PreviousSHA256: oldSHA, Size: size, Phase: "preparing"}
	if err = w.saveReplacement(r, true); err != nil {
		return receipt, err
	}
	// Once an active transaction is durable, every failure requires explicit
	// inspection, including failures before either rename. Never start again.
	defer func() {
		if err != nil {
			err = errors.Join(ErrReplacementPending, err)
		}
	}()
	h := sha256.New()
	candidate, err := w.Upload(ctx, r.Candidate, mime, size, io.TeeReader(source, h))
	if err != nil {
		return receipt, err
	}
	r.CandidateID, r.SHA256 = candidate.ID, hex.EncodeToString(h.Sum(nil))
	_, got, err := w.hashReplacementObject(ctx, r.Candidate, candidate.ID, size)
	if err != nil {
		return receipt, err
	}
	if got != r.SHA256 {
		return receipt, errors.New("replacement candidate digest differs")
	}
	r.Phase = "candidate_verified"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	// Reserve all names before the first rename. SDK operations that inspect
	// these existing path reservations cannot create/delete/move through the
	// publication gap. External cloud clients still require exclusive use.
	for _, p := range []struct {
		name string
		size int64
	}{{full, original.Bytes}, {r.Backup, original.Bytes}, {r.Candidate, size}} {
		if err = w.journal.acquireWithOwner(p.name, p.size, r.Transaction); err != nil {
			return receipt, err
		}
	}
	if _, got, err = w.hashReplacementObject(ctx, full, original.ID, original.Bytes); err != nil {
		return receipt, err
	}
	if got != oldSHA {
		return receipt, errors.New("replacement original content changed")
	}
	if _, e := w.c.Find(ctx, r.Backup); !IsStatus(e, 404) {
		return receipt, errors.New("replacement backup name not confirmed absent")
	}
	r.Phase = "reserved"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	mutation, err := BuildRenameMutation(original.ID, path.Base(r.Backup), false)
	if err != nil {
		return receipt, err
	}
	// Once the intent is durable, the request must be treated as possibly
	// dispatched even if no response is available after restart.
	r.Phase = "old_rename_intent"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	if _, err = w.sendMutation(ctx, mutation); err != nil {
		return receipt, err
	}
	if _, err = w.awaitObject(ctx, full, false); err != nil {
		return receipt, err
	}
	if _, got, err = w.hashReplacementObject(ctx, r.Backup, original.ID, original.Bytes); err != nil {
		return receipt, err
	}
	if got != oldSHA {
		return receipt, errors.New("replacement backup differs")
	}
	r.Phase = "old_renamed"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	mutation, err = BuildRenameMutation(candidate.ID, path.Base(full), false)
	if err != nil {
		return receipt, err
	}
	r.Phase = "publish_rename_intent"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	if _, err = w.sendMutation(ctx, mutation); err != nil {
		return receipt, err
	}
	if _, err = w.awaitObject(ctx, r.Candidate, false); err != nil {
		return receipt, err
	}
	if _, err = w.awaitObject(ctx, full, true); err != nil {
		return receipt, err
	}
	r.Phase = "published"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	current, newSHA, err := w.hashReplacementObject(ctx, full, candidate.ID, size)
	if err != nil {
		return receipt, err
	}
	backup, backupSHA, err := w.hashReplacementObject(ctx, r.Backup, original.ID, original.Bytes)
	if err != nil {
		return receipt, err
	}
	if newSHA != r.SHA256 || backupSHA != oldSHA {
		return receipt, errors.New("replacement final digest differs")
	}
	r.Phase = "verified"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	for _, name := range []string{r.Candidate, r.Backup, full} {
		if err = w.journal.release(name); err != nil {
			return receipt, err
		}
	}
	r.Phase = "complete"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	return ReplacementReceipt{Transaction: tx, Current: current, Backup: backup}, nil
}

// ReplacementInspection contains no paths, cookies, session IDs or raw bodies.
// False means a match was not proven (including an unavailable candidate
// digest before preparation completed); it is not proof that a name is absent.
// It never clears markers or resumes a transaction, even if both hashes match.
type ReplacementInspection struct {
	Phase                string
	TargetMatchesNew     bool
	BackupMatchesOld     bool
	OriginalStillPresent bool
	CandidateMatchesNew  bool
}

func (w *SandboxWriter) InspectReplacement(ctx context.Context, full string) (ReplacementInspection, error) {
	var out ReplacementInspection
	if w.journal == nil || !w.scope(full) || full == w.root {
		return out, ErrWriteContractUnverified
	}
	r, err := w.loadReplacement(full)
	if err != nil {
		return out, err
	}
	out.Phase = r.Phase
	check := func(p string, id, size int64, hash string) (bool, error) {
		if id <= 0 || !validPendingDigest(hash) {
			return false, nil
		}
		e, e1 := w.c.Find(ctx, p)
		if IsStatus(e1, 404) {
			return false, nil
		}
		if e1 != nil {
			return false, e1
		}
		if e.IsFolder || e.ID != id || e.Bytes != size || !recoveryEntryMatchesPath(e, p) {
			return false, nil
		}
		_, actual, e1 := w.hashReplacementObject(ctx, p, id, size)
		return e1 == nil && actual == hash, e1
	}
	if out.TargetMatchesNew, err = check(full, r.CandidateID, r.Size, r.SHA256); err != nil {
		return out, err
	}
	if out.OriginalStillPresent, err = check(full, r.PreviousID, r.PreviousSize, r.PreviousSHA256); err != nil {
		return out, err
	}
	if out.BackupMatchesOld, err = check(r.Backup, r.PreviousID, r.PreviousSize, r.PreviousSHA256); err != nil {
		return out, err
	}
	if out.CandidateMatchesNew, err = check(r.Candidate, r.CandidateID, r.Size, r.SHA256); err != nil {
		return out, err
	}
	return out, nil
}
