package sberdisk

import (
	"context"
	"errors"
	"os"
	"path"
)

func (w *SandboxWriter) verifyReplacementContents(ctx context.Context, r replacementRecord, newPath string) (ReplacementReceipt, error) {
	current, newSHA, err := w.hashReplacementObject(ctx, newPath, r.CandidateID, r.Size)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	backup, backupSHA, err := w.hashReplacementObject(ctx, r.Backup, r.PreviousID, r.PreviousSize)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	if newSHA != r.SHA256 || backupSHA != r.PreviousSHA256 {
		return ReplacementReceipt{}, errors.New("replacement final digest differs")
	}
	return ReplacementReceipt{Transaction: r.Transaction, Current: current, Backup: backup}, nil
}

func (w *SandboxWriter) replacementReservations(r replacementRecord) ([]string, error) {
	markers := []struct {
		name string
		size int64
	}{{r.Candidate, r.Size}, {r.Backup, r.PreviousSize}, {r.Target, r.PreviousSize}}
	var owned []string
	for _, marker := range markers {
		info, err := w.journal.info(marker.name)
		if errors.Is(err, os.ErrNotExist) && (r.Phase == "verified" || r.Phase == "complete") {
			continue
		}
		if err != nil || r.Phase == "complete" || info.Version != 3 || info.OwnerSHA256 != r.Transaction ||
			info.ExpectedSize != marker.size || info.SourceSHA256 != "" {
			return nil, ErrReplacementPending
		}
		owned = append(owned, marker.name)
	}
	return owned, nil
}

// ResumeReplacement publishes a previously verified candidate after proving
// that the original is at its backup name and the target is still vacant.
// Only version 2 records before the publication intent can reach this POST.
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
	if err != nil || r.Transaction != transaction || r.Version != 2 ||
		(r.Phase != "old_rename_intent" && r.Phase != "old_renamed") {
		return ReplacementReceipt{}, ErrReplacementPending
	}
	owned, err := w.replacementReservations(r)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	proof, err := w.verifyReplacementContents(ctx, r, r.Candidate)
	if err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if err = w.confirmReplacementLayout(ctx, r, r.Candidate, r.Target, proof); err != nil {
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
	receipt, err := w.verifyReplacementContents(ctx, r, r.Target)
	if err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if err = w.confirmReplacementLayout(ctx, r, r.Target, r.Candidate, receipt); err != nil {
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

func (w *SandboxWriter) confirmReplacementLayout(ctx context.Context, r replacementRecord, newPath, absentPath string, receipt ReplacementReceipt) error {
	entries, err := w.c.ListAll(ctx, path.Dir(r.Target))
	if err != nil {
		return err
	}
	current, backup, absent := path.Base(newPath), path.Base(r.Backup), path.Base(absentPath)
	var currentSeen, backupSeen bool
	for _, entry := range entries {
		switch entry.Name {
		case absent:
			return ErrReplacementPending
		case current:
			if currentSeen || !replacementIdentityUnchanged(entry, receipt.Current, newPath) {
				return ErrReplacementPending
			}
			currentSeen = true
		case backup:
			if backupSeen || !replacementIdentityUnchanged(entry, receipt.Backup, r.Backup) {
				return ErrReplacementPending
			}
			backupSeen = true
		}
	}
	if !currentSeen || !backupSeen {
		return ErrReplacementPending
	}
	return nil
}

func replacementIdentityUnchanged(entry, proved Entry, full string) bool {
	return !entry.IsFolder && entry.ID == proved.ID && entry.Bytes == proved.Bytes &&
		recoveryEntryMatchesPath(entry, full) && (proved.ChangedAt == "" || entry.ChangedAt == proved.ChangedAt)
}
