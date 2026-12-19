package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

const trashPurgeRoute = "/trash/files/delete"

// FindTrashedObjectByID reads the actual frontend Trash virtual group.
// It does not use the normal /files parent=/trash (which returns HTTP 422).
func (c *Client) FindTrashedObjectByID(ctx context.Context, id int64) (Entry, error) {
	if id <= 0 {
		return Entry{}, errors.New("invalid cloud trash ID")
	}
	entry, found, err := findInRemovalListing(100, func(page int) (ListResponse, error) {
		return c.ProbeTrashGroup(ctx, page, 100, "bracket")
	}, func(entry Entry) bool { return entry.ID == id })
	if err == nil && !found {
		err = &APIError{Operation: "trash-find", StatusCode: http.StatusNotFound}
	}
	return entry, err
}

// An endpoint's HTTP 404 does not establish an exact Trash lookup's absence.
func trashLookupMiss(err error) bool {
	var api *APIError
	return errors.As(err, &api) && api.StatusCode == http.StatusNotFound && api.Operation == "trash-find"
}

// HasOwnedTrashReceipt verifies the immutable original cloud ID that was
// recorded BEFORE the first soft-delete POST. It does not contact the API.
func (w *SandboxWriter) HasOwnedTrashReceipt(original string, id, size int64) bool {
	if w == nil || w.journal == nil || id <= 0 || size < 0 || !w.scope(original) {
		return false
	}
	rec, err := w.journal.readSoftDelete(original)
	return err == nil && rec.FileID == id && rec.FileBytes == size
}

// PurgeTrashedOwned irreversibly deletes one exact, previously owned trash
// ID. It requires explicit consent and cooperating exclusive ownership.
// A durable pending marker and never-reused attempt receipt precede the
// one POST. Uncertain attempts require separate GET-only recovery; only
// completed receipts can be reverified idempotently. No account-wide trash
// operation, automatic POST retry, or quota-reclamation inference is made.
func (w *SandboxWriter) PurgeTrashedOwned(ctx context.Context, original string, id, size int64, allow bool) error {
	if w == nil || w.c == nil || ctx == nil || w.journal == nil || !allow || id <= 0 || size <= 0 ||
		!w.scope(original) || original == w.root || path.Base(original) == "" {
		return ErrWriteContractUnverified
	}
	if err := w.ensureEndpoint(w.c.endpoint); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Never infer the owner from a flattened TrashPage basename. The
	// SDK must have recorded this exact ID while the file still lived
	// under the strictly bound SberDisk sandbox, before soft-delete.
	owned, err := w.journal.readSoftDelete(original)
	if err != nil || owned.FileID != id || owned.FileBytes != size {
		return ErrWriteContractUnverified
	}
	evidence, err := w.journal.inspectPurgeEvidence(original, id, size)
	if err != nil {
		return err
	}
	if evidence.CompletionRecorded {
		_, err = w.c.RecoverOwnedTrashPurge(ctx, w.root, w.journal.dir, original, id, size)
		return err
	}
	if evidence.AttemptRecorded || evidence.PendingRecorded {
		return ErrSandboxUploadOutcomeUncertain
	}
	if err = w.CheckCleanupReady(ctx); err != nil {
		return err
	}
	release, err := w.claimUpload(original)
	if err != nil {
		return err
	}
	defer release()
	observed, err := w.c.InspectOwnedTrashPurge(ctx, w.root, w.journal.dir, original, id, size)
	if err != nil {
		return err
	}
	if !observed.ExpectedInTrash || observed.ExpectedStillActive {
		return ErrSandboxObjectChanged
	}
	// Distinct from an upload marker on the same original pathname.
	intent := ownedPurgeIntent(original, id)
	if err := w.journal.acquire(intent, size); err != nil {
		return err
	}
	// Never reuse an attempt receipt: another owner may have completed and
	// retired its pending marker after our preflight. Existing means no POST.
	if err = w.journal.writePurgeRecord(original, id, size, "attempted", false); err != nil {
		return err
	}
	// Marker stays until the exact ID has disappeared independently.
	ids := struct {
		FileIDs []string `json:"fileIds"`
	}{[]string{strconv.FormatInt(id, 10)}}
	body, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	res, err := w.send(ctx, w.c.endpoint, trashPurgeRoute, "application/json", strings.NewReader(string(body)))
	if err != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, safeUploadTransportError("trash_purge", err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusNoContent {
		return errors.Join(ErrSandboxUploadOutcomeUncertain,
			&APIError{Operation: trashPurgeRoute, StatusCode: res.StatusCode})
	}
	// Do not trust HTTP 200 alone. Keep the quarantine until read-only
	// absence is observed; never resend the POST.
	if _, err = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)); err != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, safeUploadTransportError("trash_purge_response", err))
	}
	for attempt := 0; attempt < 12; attempt++ {
		obs, err := w.c.RecoverOwnedTrashPurge(ctx, w.root, w.journal.dir, original, id, size)
		if err == nil {
			return nil
		}
		// Only an exact, still-visible Trash object with our attempt intact
		// can wait for visibility. Any other failure preserves quarantine.
		if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !obs.ExpectedInTrash ||
			!obs.AttemptRecorded || !obs.PendingRecorded || obs.CompletionRecorded {
			return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		select {
		case <-ctx.Done():
			return errors.Join(ErrSandboxUploadOutcomeUncertain, safeUploadTransportError("trash_purge_confirmation", ctx.Err()))
		case <-time.After(450 * time.Millisecond):
		}
	}
	return errors.Join(ErrSandboxUploadOutcomeUncertain, &UploadProtocolError{Stage: "trash_purge_confirmation", Kind: "not_visible"})
}

// PurgeAccountTrashedOwned irreversibly removes one exact owned test object
// created through an account-root writer. Its journal is account-root bound,
// but the original pathname must remain under the supplied unique disposable
// sandbox. It never accepts arbitrary account paths or account-wide trash.
func (w *SandboxWriter) PurgeAccountTrashedOwned(ctx context.Context, sandboxRoot, original string, id, size int64, allow bool) error {
	if w == nil || w.c == nil || ctx == nil || w.journal == nil || w.root != "/" || w.journal.root != "/" || !allow ||
		id <= 0 || size <= 0 || validateSandboxRoot(sandboxRoot) != nil || !w.scope(original) ||
		!validCloudPath(original, false) || path.Clean(original) != original || !strings.HasPrefix(original, sandboxRoot+"/") {
		return ErrWriteContractUnverified
	}
	if err := w.ensureEndpoint(w.c.endpoint); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	owned, err := w.journal.readSoftDelete(original)
	if err != nil || owned.FileID != id || owned.FileBytes != size {
		return ErrWriteContractUnverified
	}
	evidence, err := w.journal.inspectPurgeEvidence(original, id, size)
	if err != nil {
		return err
	}
	if evidence.CompletionRecorded {
		_, err = w.c.RecoverAccountOwnedTrashPurge(ctx, sandboxRoot, w.journal.dir, original, id, size)
		return err
	}
	if evidence.AttemptRecorded || evidence.PendingRecorded {
		return ErrSandboxUploadOutcomeUncertain
	}
	if err = w.CheckCleanupReady(ctx); err != nil {
		return err
	}
	release, err := w.claimUpload(original)
	if err != nil {
		return err
	}
	defer release()
	observed, err := w.c.InspectAccountOwnedTrashPurge(ctx, sandboxRoot, w.journal.dir, original, id, size)
	if err != nil {
		return err
	}
	if !observed.ExpectedInTrash || observed.ExpectedStillActive || observed.PathReused {
		return ErrSandboxObjectChanged
	}
	intent := ownedPurgeIntent(original, id)
	if err := w.journal.acquire(intent, size); err != nil {
		return err
	}
	if err = w.journal.writePurgeRecord(original, id, size, "attempted", false); err != nil {
		return err
	}
	ids := struct {
		FileIDs []string `json:"fileIds"`
	}{[]string{strconv.FormatInt(id, 10)}}
	body, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	res, err := w.send(ctx, w.c.endpoint, trashPurgeRoute, "application/json", strings.NewReader(string(body)))
	if err != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, safeUploadTransportError("trash_purge", err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusNoContent {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, &APIError{Operation: trashPurgeRoute, StatusCode: res.StatusCode})
	}
	if _, err = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)); err != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, safeUploadTransportError("trash_purge_response", err))
	}
	for attempt := 0; attempt < 12; attempt++ {
		obs, err := w.c.RecoverAccountOwnedTrashPurge(ctx, sandboxRoot, w.journal.dir, original, id, size)
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !obs.ExpectedInTrash ||
			!obs.AttemptRecorded || !obs.PendingRecorded || obs.CompletionRecorded {
			return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		select {
		case <-ctx.Done():
			return errors.Join(ErrSandboxUploadOutcomeUncertain, safeUploadTransportError("trash_purge_confirmation", ctx.Err()))
		case <-time.After(450 * time.Millisecond):
		}
	}
	return errors.Join(ErrSandboxUploadOutcomeUncertain, &UploadProtocolError{Stage: "trash_purge_confirmation", Kind: "not_visible"})
}
