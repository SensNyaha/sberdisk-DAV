package sberdisk

import (
	"context"
	"errors"
	"os"
	"path"

	"example.com/go-sberdisk/internal/filelock"
)

func (w *SandboxWriter) verifyReplacementContents(ctx context.Context, r replacementRecord) (ReplacementReceipt, error) {
	current, newSHA, err := w.hashReplacementObject(ctx, r.Target, r.CandidateID, r.Size)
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
	release, err := w.claimUpload(full)
	if err != nil {
		return ReplacementReceipt{}, err
	}
	defer release()
	lock, err := filelock.Acquire(w.replacementPath(full) + ".guard")
	if err != nil {
		return ReplacementReceipt{}, ErrReplacementPending
	}
	defer lock.Close()
	r, err := w.loadReplacement(full)
	if err != nil || r.Transaction != transaction || r.Version != 2 {
		return ReplacementReceipt{}, ErrReplacementPending
	}
	switch r.Phase {
	case "publish_rename_intent", "published", "verified", "complete":
	default:
		return ReplacementReceipt{}, ErrReplacementPending
	}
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
		if err != nil || r.Phase == "complete" || info.Version != 3 || info.OwnerSHA256 != transaction ||
			info.ExpectedSize != marker.size || info.SourceSHA256 != "" {
			return ReplacementReceipt{}, ErrReplacementPending
		}
		owned = append(owned, marker.name)
	}
	receipt, err := w.verifyReplacementContents(ctx, r)
	if err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if err = w.confirmPublishedReplacementLayout(ctx, r, receipt); err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if err = ctx.Err(); err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	if r.Phase == "complete" {
		return receipt, nil
	}
	if r.Phase != "verified" {
		r.Phase = "verified"
		if err = w.saveReplacement(r, false); err != nil {
			return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
		}
	}
	for _, name := range owned {
		if err = w.journal.release(name); err != nil {
			return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
		}
	}
	r.Phase = "complete"
	if err = w.saveReplacement(r, false); err != nil {
		return ReplacementReceipt{}, errors.Join(ErrReplacementPending, err)
	}
	return receipt, nil
}

func (w *SandboxWriter) confirmPublishedReplacementLayout(ctx context.Context, r replacementRecord, receipt ReplacementReceipt) error {
	entries, err := w.c.ListAll(ctx, path.Dir(r.Target))
	if err != nil {
		return err
	}
	target, backup, candidate := path.Base(r.Target), path.Base(r.Backup), path.Base(r.Candidate)
	var currentSeen, backupSeen bool
	for _, entry := range entries {
		switch entry.Name {
		case candidate:
			return ErrReplacementPending
		case target:
			if currentSeen || !replacementIdentityUnchanged(entry, receipt.Current, r.Target) {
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
