package sberdisk

import (
	"bytes"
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
	"runtime"
	"strings"

	"github.com/SensNyaha/sberdisk-DAV/internal/filelock"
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

func (w *SandboxWriter) lockReplacementTarget(full string) (func(), error) {
	release, err := w.claimUpload(full)
	if err != nil {
		return nil, err
	}
	lock, err := filelock.Acquire(w.replacementPath(full) + ".guard")
	if err != nil {
		release()
		return nil, ErrReplacementPending
	}
	return func() { _ = lock.Close(); release() }, nil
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
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 8192 || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return r, ErrReplacementPending
	}
	f, err := os.Open(name)
	if err != nil {
		return r, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) || runtime.GOOS != "windows" && opened.Mode().Perm()&0077 != 0 {
		return r, ErrReplacementPending
	}
	data, err := io.ReadAll(io.LimitReader(f, 8193))
	if err != nil || len(data) == 0 || len(data) > 8192 {
		return r, ErrReplacementPending
	}
	if decodeReplacementRecord(data, &r) != nil || (r.Version != 1 && r.Version != 2) || r.Target != full || !validPendingDigest(r.Transaction) || !validReplacementPaths(r) || r.PreviousID <= 0 || r.PreviousSize < 0 || r.Size < 0 || !validPendingDigest(r.PreviousSHA256) {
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

func decodeReplacementRecord(data []byte, out *replacementRecord) error {
	check := json.NewDecoder(bytes.NewReader(data))
	opening, err := check.Token()
	if err != nil || opening != json.Delim('{') {
		return ErrReplacementPending
	}
	seen := make(map[string]struct{})
	for check.More() {
		field, err := check.Token()
		name, ok := field.(string)
		if err != nil || !ok {
			return ErrReplacementPending
		}
		key := strings.ToLower(name)
		if _, duplicate := seen[key]; duplicate {
			return ErrReplacementPending
		}
		seen[key] = struct{}{}
		var value json.RawMessage
		if err := check.Decode(&value); err != nil {
			return err
		}
	}
	closing, err := check.Token()
	if err != nil || closing != json.Delim('}') {
		return ErrReplacementPending
	}
	var extra any
	if !errors.Is(check.Decode(&extra), io.EOF) {
		return ErrReplacementPending
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return ErrReplacementPending
	}
	return nil
}

func (w *SandboxWriter) archiveCompletedReplacement(r replacementRecord) error {
	archive := filepath.Join(w.journal.dir, w.journal.digest(r.Target)+"."+r.Transaction+".completed-replacement")
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	created := err == nil
	if errors.Is(err, os.ErrExist) {
		// A crash during the first write can leave a strict prefix. Resume only
		// from the active completed record's exact bytes; conflicting evidence
		// remains quarantined. Keep the opened inode through validation/write.
		info, inspectErr := os.Lstat(archive)
		if inspectErr != nil || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > int64(len(data)) || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
			return ErrReplacementPending
		}
		f, err = os.OpenFile(archive, os.O_RDWR|os.O_APPEND, 0)
		if err != nil {
			return ErrReplacementPending
		}
		opened, statErr := f.Stat()
		if statErr != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) || runtime.GOOS != "windows" && opened.Mode().Perm()&0077 != 0 {
			return errors.Join(ErrReplacementPending, f.Close())
		}
		existing, readErr := io.ReadAll(io.LimitReader(f, int64(len(data))+1))
		if readErr != nil || len(existing) > len(data) || !bytes.Equal(existing, data[:len(existing)]) {
			return errors.Join(ErrReplacementPending, f.Close())
		}
		if len(existing) < len(data) {
			n, writeErr := f.Write(data[len(existing):])
			if writeErr != nil || n != len(data)-len(existing) {
				if writeErr == nil {
					writeErr = io.ErrShortWrite
				}
				return errors.Join(writeErr, f.Close())
			}
		}
	} else if err != nil {
		return err
	}
	if created {
		n, writeErr := f.Write(data)
		if writeErr != nil || n != len(data) {
			if writeErr == nil {
				writeErr = io.ErrShortWrite
			}
			return errors.Join(writeErr, f.Close())
		}
	}
	if err = errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = w.journal.syncDirectory(); err != nil {
		return err
	}
	if err = os.Remove(w.replacementPath(r.Target)); err != nil {
		return err
	}
	return w.journal.syncDirectory()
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
	r, err := w.c.downloadForReadback(ctx, full, e)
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
	if !replacementIdentityUnchanged(after, e, full) {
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
	release, err := w.lockReplacementTarget(full)
	if err != nil {
		return receipt, err
	}
	defer release()
	if pending, e := w.journal.hasAnyPending(ctx); e != nil || pending {
		return receipt, ErrReplacementPending
	}
	previous, loadErr := w.loadReplacement(full)
	if (loadErr == nil && previous.Phase != "complete") || (loadErr != nil && !errors.Is(loadErr, os.ErrNotExist)) {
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
	candidatePath, backupPath := replacementPaths(full, tx)
	if !validCloudPath(candidatePath, false) || !validCloudPath(backupPath, false) ||
		!validFileName(path.Base(candidatePath)) || !validFileName(path.Base(backupPath)) {
		return receipt, ErrWriteContractUnverified
	}
	r := replacementRecord{Version: 2, Transaction: tx, Target: full, Candidate: candidatePath, Backup: backupPath, PreviousID: original.ID, PreviousSize: original.Bytes, PreviousSHA256: oldSHA, Size: size, Phase: "preparing"}
	if loadErr == nil {
		if err = w.archiveCompletedReplacement(previous); err != nil {
			return receipt, err
		}
	}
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
	candidate, err := w.UploadOwnedFor(ctx, r.Candidate, mime, r.Transaction, size, source)
	if err != nil {
		return receipt, err
	}
	candidate, err = w.recordReplacementCandidate(ctx, &r, candidate.ID)
	if err != nil {
		return receipt, err
	}
	owned, err := w.replacementReservations(r)
	if err != nil {
		return receipt, err
	}
	original, got, err := w.hashReplacementObject(ctx, full, original.ID, original.Bytes)
	if err != nil {
		return receipt, err
	}
	if got != oldSHA {
		return receipt, errors.New("replacement original content changed")
	}
	return w.backupReplacement(ctx, r, owned, ReplacementReceipt{
		Transaction: r.Transaction, Current: candidate, Backup: original,
	})
}

// The caller holds the target guard and has the complete proof of both
// objects. Only phases before the first intent have a backup dispatch slot.
func replacementPaths(target, tx string) (candidate, backup string) {
	suffix := path.Ext(target)
	prefix := ".go-sberdisk-"
	if suffix == "" {
		prefix = "go-sberdisk-"
	}
	dir := path.Dir(target)
	return path.Join(dir, prefix+"new-"+tx+suffix), path.Join(dir, prefix+"previous-"+tx+suffix)
}

func validReplacementPaths(r replacementRecord) bool {
	candidate, backup := replacementPaths(r.Target, r.Transaction)
	if r.Candidate == candidate && r.Backup == backup {
		return true
	}
	// Previously written journals always used .bin. Preserve their exact
	// paths for read-only inspection; never reinterpret an in-flight intent.
	dir := path.Dir(r.Target)
	return r.Candidate == path.Join(dir, ".go-sberdisk-new-"+r.Transaction+".bin") &&
		r.Backup == path.Join(dir, ".go-sberdisk-previous-"+r.Transaction+".bin")
}

func (w *SandboxWriter) backupReplacement(ctx context.Context, r replacementRecord, owned []string, proof ReplacementReceipt) (ReplacementReceipt, error) {
	var receipt ReplacementReceipt
	if err := w.confirmReplacementLayout(ctx, r, r.Candidate, r.Target, r.Backup, proof); err != nil {
		return receipt, err
	}
	if err := ctx.Err(); err != nil {
		return receipt, err
	}
	if r.Phase != "reserved" {
		r.Phase = "reserved"
		if err := w.saveReplacement(r, false); err != nil {
			return receipt, err
		}
	}
	mutation, err := BuildRenameMutation(r.PreviousID, path.Base(r.Backup), false)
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
	if _, err = w.awaitObject(ctx, r.Target, false); err != nil {
		return receipt, err
	}
	backup, got, err := w.hashReplacementObject(ctx, r.Backup, r.PreviousID, r.PreviousSize)
	if err != nil {
		return receipt, err
	}
	if got != r.PreviousSHA256 {
		return receipt, errors.New("replacement backup differs")
	}
	r.Phase = "old_renamed"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	proof.Backup = backup
	if err = w.confirmReplacementLayout(ctx, r, r.Candidate, r.Backup, r.Target, proof); err != nil {
		return receipt, err
	}
	return w.publishReplacement(ctx, r, owned)
}

// The caller holds the target guard and has proved that publication was
// never attempted. Saving its intent closes that dispatch slot for restart.
func (w *SandboxWriter) publishReplacement(ctx context.Context, r replacementRecord, owned []string) (ReplacementReceipt, error) {
	var receipt ReplacementReceipt
	if err := ctx.Err(); err != nil {
		return receipt, err
	}
	mutation, err := BuildRenameMutation(r.CandidateID, path.Base(r.Target), false)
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
	if _, err = w.awaitObject(ctx, r.Target, true); err != nil {
		return receipt, err
	}
	r.Phase = "published"
	if err = w.saveReplacement(r, false); err != nil {
		return receipt, err
	}
	verified, err := w.verifyReplacementContents(ctx, r, r.Target, r.Backup)
	if err != nil {
		return receipt, err
	}
	if err = w.confirmReplacementLayout(ctx, r, r.Target, r.Backup, r.Candidate, verified); err != nil {
		return receipt, err
	}
	if err = w.completeReplacement(r, owned); err != nil {
		return receipt, err
	}
	return verified, nil
}

// ReplacementInspection contains no paths, cookies, session IDs or raw bodies.
// False means a match was not proven (including an unavailable candidate
// digest before preparation completed); it is not proof that a name is absent.
// It never clears markers or resumes a transaction, even if both hashes match.
type ReplacementInspection struct {
	Transaction          string
	Phase                string
	TargetMatchesNew     bool
	BackupMatchesOld     bool
	OriginalStillPresent bool
	CandidateMatchesNew  bool
}

// SandboxReplacementInspector exposes replacement inspection without
// granting callers a SandboxWriter. Its client is required to reject every
// non-GET request on all SDK transports.
type SandboxReplacementInspector struct {
	writer *SandboxWriter
}

// NewSandboxReplacementInspectorWithJournal opens an existing replacement
// journal for read-only inspection. It rejects ordinary clients so the
// inspector cannot dispatch cloud mutations.
func NewSandboxReplacementInspectorWithJournal(c *Client, root, journalDir string) (*SandboxReplacementInspector, error) {
	if c == nil || c.httpClient == nil || c.freshHTTPClient == nil || c.uploadHTTPClient == nil ||
		c.endpoint != APIEndpoint || c.uploadEndpoint != UploadAPIEndpoint {
		return nil, ErrWriteContractUnverified
	}
	if _, ok := c.httpClient.Transport.(readOnlyTransport); !ok {
		return nil, ErrReadOnlyClient
	}
	if _, ok := c.freshHTTPClient.Transport.(readOnlyTransport); !ok {
		return nil, ErrReadOnlyClient
	}
	if _, ok := c.uploadHTTPClient.Transport.(readOnlyTransport); !ok {
		return nil, ErrReadOnlyClient
	}
	if err := validateSandboxRoot(root); err != nil {
		return nil, err
	}
	j, err := openSandboxUploadJournal(root, journalDir)
	if err != nil {
		return nil, err
	}
	return &SandboxReplacementInspector{writer: &SandboxWriter{c: c, root: root, journal: j}}, nil
}

func (i *SandboxReplacementInspector) InspectReplacement(ctx context.Context, full string) (ReplacementInspection, error) {
	if i == nil || i.writer == nil {
		return ReplacementInspection{}, ErrWriteContractUnverified
	}
	return i.writer.InspectReplacement(ctx, full)
}

// RecoverPublishedReplacement records a fully GET-verified published
// transaction in the local journal. The inspector's read-only client prevents
// cloud mutations throughout recovery.
func (i *SandboxReplacementInspector) RecoverPublishedReplacement(ctx context.Context, full, transaction string) (ReplacementReceipt, error) {
	if i == nil || i.writer == nil {
		return ReplacementReceipt{}, ErrWriteContractUnverified
	}
	return i.writer.RecoverPublishedReplacement(ctx, full, transaction)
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
	out.Transaction, out.Phase = r.Transaction, r.Phase
	check := func(p string, id, size int64, hash string) (bool, error) {
		if id <= 0 || !validPendingDigest(hash) {
			return false, nil
		}
		e, e1 := w.c.Find(ctx, p)
		if IsPathMissing(e1) {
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
