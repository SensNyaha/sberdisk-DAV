package sberdisk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RecoverAcknowledgedSandboxUpload completes one prepared immutable upload's
// local receipt. The caller must exclusively own the namespace and journal,
// establish that the original writer is terminal, and supply its exact pending
// marker and independently reviewed ID. Use only in a dedicated scope where
// no other writer could have created or replaced that generation. Provider
// access is limited to metadata GETs and one bounded whole-object proof.
func (c *Client) RecoverAcknowledgedSandboxUpload(ctx context.Context, root, dir, full string, pending PendingUploadInfo, id int64) (OwnedUploadInfo, error) {
	if c == nil || id <= 0 || pending.Version != PendingUploadPrehashedVersion || !pending.MultipartAcknowledged ||
		pending.ExpectedSize < 4096 || pending.ExpectedSize > 16<<20 || !validPendingDigest(pending.SourceSHA256) {
		return OwnedUploadInfo{}, ErrWriteContractUnverified
	}
	if err := checkPendingUnchanged(root, dir, full, pending); err != nil {
		return OwnedUploadInfo{}, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	j, err := openSandboxUploadJournal(root, dir)
	if err != nil {
		return OwnedUploadInfo{}, err
	}
	marker := j.marker(full)
	st, err := os.Lstat(marker)
	if err != nil {
		return OwnedUploadInfo{}, err
	}
	f, err := os.Open(marker)
	if err != nil {
		return OwnedUploadInfo{}, err
	}
	opened, statErr := f.Stat()
	closeErr := f.Close()
	if statErr != nil || closeErr != nil || st.Mode() != opened.Mode() || !os.SameFile(st, opened) {
		return OwnedUploadInfo{}, errors.Join(ErrSandboxUploadOutcomeUncertain, statErr, closeErr)
	}
	checkMarker := func() error {
		current, err := os.Lstat(marker)
		if err != nil || opened.Mode() != current.Mode() || !os.SameFile(opened, current) {
			return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		return checkPendingUnchanged(root, dir, full, pending)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return OwnedUploadInfo{}, err
	}
	receiptName := filepath.Base(j.ownedUploadPath(full, id))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, pending.PathDigest+"-") && strings.HasSuffix(name, ".upload-owned") &&
			name != receiptName {
			return OwnedUploadInfo{}, ErrSandboxUploadOutcomeUncertain
		}
	}
	readReceipt := func() (OwnedUploadInfo, error) {
		receipt, err := j.readOwnedUploadSync(full, id, true)
		if err != nil {
			return OwnedUploadInfo{}, err
		}
		if receipt.Version != 1 || receipt.FileBytes != pending.ExpectedSize || receipt.SourceSHA256 != pending.SourceSHA256 ||
			!receipt.CreatedAt.Equal(pending.CreatedAt) || receipt.ConfirmedAt.Before(receipt.CreatedAt) {
			return OwnedUploadInfo{}, ErrSandboxUploadOutcomeUncertain
		}
		return receipt, nil
	}
	receipt, err := readReceipt()
	createReceipt := errors.Is(err, os.ErrNotExist)
	if err != nil && !createReceipt {
		return OwnedUploadInfo{}, err
	}
	proof, err := c.inspectExactUpload(ctx, full, pending, pending.SourceSHA256, id)
	if err != nil {
		return OwnedUploadInfo{}, err
	}
	if proof.Status != UploadVerificationMatch {
		return OwnedUploadInfo{}, fmt.Errorf("%w: acknowledged upload proof %s", ErrSandboxUploadOutcomeUncertain, proof.Status)
	}
	if err := ctx.Err(); err != nil {
		return OwnedUploadInfo{}, err
	}
	if err := checkMarker(); err != nil {
		return OwnedUploadInfo{}, err
	}
	if createReceipt {
		if err := j.recordOwnedUpload(full, id, pending.ExpectedSize); err != nil {
			return OwnedUploadInfo{}, err
		}
	}
	durable, err := readReceipt()
	if err != nil || !createReceipt && durable != receipt {
		return OwnedUploadInfo{}, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	if err := j.syncDirectory(); err != nil {
		return OwnedUploadInfo{}, err
	}
	if err := checkMarker(); err != nil {
		return OwnedUploadInfo{}, err
	}
	if err := j.release(full); err != nil {
		return OwnedUploadInfo{}, err
	}
	return durable, nil
}
