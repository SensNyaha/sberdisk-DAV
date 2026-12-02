package sberdisk

import (
	"context"
	"errors"
	"os"
	"path"
)

func (w *SandboxWriter) recordReplacementCandidate(ctx context.Context, r *replacementRecord, id int64) (Entry, error) {
	receipt, err := w.journal.readOwnedUpload(r.Candidate, id)
	if err != nil || id == r.PreviousID || receipt.Version != 2 || receipt.OwnerSHA256 != r.Transaction ||
		receipt.FileBytes != r.Size {
		return Entry{}, ErrReplacementPending
	}
	entry, digest, err := w.hashReplacementObject(ctx, r.Candidate, id, r.Size)
	if err != nil {
		return Entry{}, err
	}
	if digest != receipt.SourceSHA256 {
		return Entry{}, errors.New("replacement candidate digest differs")
	}
	release, err := PrepareConfirmedSandboxUploadRelease(w.root, w.journal.dir, r.Candidate,
		r.Transaction, id, r.Size, digest)
	if err != nil {
		return Entry{}, err
	}
	if err = ctx.Err(); err != nil {
		return Entry{}, err
	}
	if release != nil {
		if err = release(); err != nil {
			return Entry{}, err
		}
	}
	r.CandidateID, r.SHA256, r.Phase = id, digest, "candidate_verified"
	return entry, w.saveReplacement(*r, false)
}

func (w *SandboxWriter) verifyReplacementContents(ctx context.Context, r replacementRecord, newPath, previousPath string) (ReplacementReceipt, error) {
	current, newSHA, err := w.hashReplacementObject(ctx, newPath, r.CandidateID, r.Size)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	backup, backupSHA, err := w.hashReplacementObject(ctx, previousPath, r.PreviousID, r.PreviousSize)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	if newSHA != r.SHA256 || backupSHA != r.PreviousSHA256 {
		return ReplacementReceipt{}, errors.New("replacement final digest differs")
	}
	return ReplacementReceipt{Transaction: r.Transaction, Current: current, Backup: backup}, nil
}

func (w *SandboxWriter) replacementReservations(r replacementRecord) ([]string, error) {
	type markerSpec struct {
		name string
		size int64
	}
	markers := []markerSpec{{r.Candidate, r.Size}, {r.Backup, r.PreviousSize}, {r.Target, r.PreviousSize}}
	var owned []string
	var missing []markerSpec
	for _, marker := range markers {
		info, err := w.journal.info(marker.name)
		if errors.Is(err, os.ErrNotExist) {
			switch r.Phase {
			case "candidate_verified":
				missing = append(missing, marker)
				owned = append(owned, marker.name)
				continue
			case "verified", "complete":
				continue
			}
		}
		if err != nil || r.Phase == "complete" || info.Version != 3 || info.OwnerSHA256 != r.Transaction ||
			info.ExpectedSize != marker.size || info.SourceSHA256 != "" {
			return nil, ErrReplacementPending
		}
		owned = append(owned, marker.name)
	}
	// All existing claims matched the transaction. Acquire any interrupted
	// reservations in target-first order, keeping the target until release.
	for i := len(missing) - 1; i >= 0; i-- {
		if err := w.journal.acquireWithOwner(missing[i].name, missing[i].size, r.Transaction); err != nil {
			return nil, errors.Join(ErrReplacementPending, err)
		}
	}
	return owned, nil
}

// ResumeReplacement continues a version 2 transaction with fresh proofs of
// both objects. It sends only a rename whose durable intent has not been
// written. Before preparation is complete, the exact owned upload receipt
// must prove the candidate. A previously attempted rename is never replayed.
// Supply the exact transaction ID and keep exclusive access to the names.
func (w *SandboxWriter) ResumeReplacement(ctx context.Context, full, transaction string) (ReplacementReceipt, error) {
	if w.journal == nil || !w.scope(full) || full == w.root || !validPendingDigest(transaction) {
		return ReplacementReceipt{}, ErrWriteContractUnverified
	}
	if err := ctx.Err(); err != nil {
		return ReplacementReceipt{}, err
	}
	release, err := w.lockReplacementTarget(full)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	defer release()
	r, err := w.loadReplacement(full)
	if err != nil || r.Transaction != transaction || r.Version != 2 {
		return ReplacementReceipt{}, ErrReplacementPending
	}
	switch r.Phase {
	case "preparing", "candidate_verified", "reserved":
		receipt, err := w.resumeReplacementBeforeBackup(ctx, r)
		if err != nil {
			return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
		}
		return receipt, nil
	case "old_rename_intent", "old_renamed":
	default:
		return ReplacementReceipt{}, ErrReplacementPending
	}
	owned, err := w.replacementReservations(r)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	proof, err := w.verifyReplacementContents(ctx, r, r.Candidate, r.Backup)
	if err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if err = w.confirmReplacementLayout(ctx, r, r.Candidate, r.Backup, r.Target, proof); err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	// The next durable intent incorporates the proved first rename. A failure
	// before it leaves the previous phase intact and repeatable by fresh GETs.
	receipt, err := w.publishReplacement(ctx, r, owned)
	if err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	return receipt, nil
}

func (w *SandboxWriter) resumeReplacementBeforeBackup(ctx context.Context, r replacementRecord) (ReplacementReceipt, error) {
	if r.Phase == "preparing" {
		candidate, err := w.c.Find(ctx, r.Candidate)
		if err != nil {
			return ReplacementReceipt{}, err
		}
		if _, err = w.recordReplacementCandidate(ctx, &r, candidate.ID); err != nil {
			return ReplacementReceipt{}, err
		}
	}
	proof, err := w.verifyReplacementContents(ctx, r, r.Candidate, r.Target)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	if err = w.confirmReplacementLayout(ctx, r, r.Candidate, r.Target, r.Backup, proof); err != nil {
		return ReplacementReceipt{}, err
	}
	owned, err := w.replacementReservations(r)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	return w.backupReplacement(ctx, r, owned, proof)
}

// RecoverPublishedReplacement settles a version 2 transaction whose last
// rename can be independently proved to have taken effect. It uses only
// provider GETs. Earlier phases and ambiguous layouts remain quarantined.
// Supply the exact transaction ID from InspectReplacement while using the
// original private journal and exclusive access to the affected names.
func (w *SandboxWriter) RecoverPublishedReplacement(ctx context.Context, full, transaction string) (ReplacementReceipt, error) {
	if w.journal == nil || !w.scope(full) || full == w.root || !validPendingDigest(transaction) {
		return ReplacementReceipt{}, ErrWriteContractUnverified
	}
	if err := ctx.Err(); err != nil {
		return ReplacementReceipt{}, err
	}
	release, err := w.lockReplacementTarget(full)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	defer release()
	r, err := w.loadReplacement(full)
	if err != nil || r.Transaction != transaction || r.Version != 2 {
		return ReplacementReceipt{}, ErrReplacementPending
	}
	switch r.Phase {
	case "publish_rename_intent", "published", "verified", "complete":
	default:
		return ReplacementReceipt{}, ErrReplacementPending
	}
	owned, err := w.replacementReservations(r)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	receipt, err := w.verifyReplacementContents(ctx, r, r.Target, r.Backup)
	if err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if err = w.confirmReplacementLayout(ctx, r, r.Target, r.Backup, r.Candidate, receipt); err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if err = ctx.Err(); err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if r.Phase == "complete" {
		return receipt, nil
	}
	if err = w.completeReplacement(r, owned); err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	return receipt, nil
}

func (w *SandboxWriter) completeReplacement(r replacementRecord, owned []string) error {
	if r.Phase != "verified" {
		r.Phase = "verified"
		if err := w.saveReplacement(r, false); err != nil {
			return err
		}
	}
	for _, name := range owned {
		if err := w.journal.release(name); err != nil {
			return err
		}
	}
	r.Phase = "complete"
	return w.saveReplacement(r, false)
}

func (w *SandboxWriter) confirmReplacementLayout(ctx context.Context, r replacementRecord, newPath, previousPath, absentPath string, receipt ReplacementReceipt) error {
	current, backup, absent := path.Base(newPath), path.Base(previousPath), path.Base(absentPath)
	var first ListMeta
	var currentSeen, backupSeen, conflict bool
	ids := make(map[int64]struct{})
	err := w.c.visitFilePages(ctx, path.Dir(r.Target), func(page ListResponse) bool {
		if page.Meta.CurrentPage == 1 {
			first = page.Meta
		} else if page.Meta.Total != first.Total || page.Meta.LastPage != first.LastPage {
			conflict = true
			return true
		}
		for _, entry := range page.Data {
			if _, duplicate := ids[entry.ID]; entry.ID <= 0 || duplicate {
				conflict = true
				return true
			}
			ids[entry.ID] = struct{}{}
			switch entry.Name {
			case absent:
				conflict = true
			case current:
				conflict = currentSeen || !replacementIdentityUnchanged(entry, receipt.Current, newPath)
				currentSeen = true
			case backup:
				conflict = backupSeen || !replacementIdentityUnchanged(entry, receipt.Backup, previousPath)
				backupSeen = true
			}
			if conflict {
				return true
			}
		}
		return false
	})
	if err != nil {
		return err
	}
	if conflict || !currentSeen || !backupSeen || first.Total < 0 || first.Total > 0 && len(ids) != first.Total {
		return ErrReplacementPending
	}
	return nil
}

func replacementIdentityUnchanged(entry, proved Entry, full string) bool {
	return !entry.IsFolder && entry.ID == proved.ID && entry.Bytes == proved.Bytes &&
		recoveryEntryMatchesPath(entry, full) && (proved.ChangedAt == "" || entry.ChangedAt == proved.ChangedAt) &&
		(proved.CreatedAt == "" || entry.CreatedAt == proved.CreatedAt)
}
