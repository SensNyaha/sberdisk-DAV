package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// FindTrashedObjectByID reads the actual frontend Trash virtual group.
// It does not use the normal /files parent=/trash (which returns HTTP 422).
func (c *Client) FindTrashedObjectByID(ctx context.Context, id int64) (Entry, error) {
	if id <= 0 {
		return Entry{}, errors.New("invalid cloud trash ID")
	}
	var first ListMeta
	seen := make(map[int64]struct{})
	for page := 1; page <= 100; page++ {
		data, err := c.ProbeTrashGroup(ctx, page, 100, "bracket")
		if err != nil {
			return Entry{}, err
		}
		if data.Data == nil || data.Meta.CurrentPage != page || data.Meta.LastPage < page || data.Meta.Total < 0 {
			return Entry{}, errors.New("inconsistent trash pagination")
		}
		if page == 1 {
			first = data.Meta
		} else if data.Meta.LastPage != first.LastPage || data.Meta.Total != first.Total {
			return Entry{}, errors.New("trash pagination changed during lookup")
		}
		for _, e := range data.Data {
			if e.ID == id {
				return e, nil
			}
			if _, duplicate := seen[e.ID]; duplicate || e.ID <= 0 {
				return Entry{}, errors.New("inconsistent trash object IDs")
			}
			seen[e.ID] = struct{}{}
		}
		if data.Meta.LastPage == page {
			if len(seen) != first.Total {
				return Entry{}, errors.New("incomplete trash listing")
			}
			return Entry{}, &APIError{Operation: "trash-find", StatusCode: http.StatusNotFound}
		}
		if len(data.Data) == 0 {
			return Entry{}, errors.New("empty intermediate trash page")
		}
	}
	return Entry{}, errors.New("trash pagination safety limit exceeded")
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
	res, err := w.send(ctx, w.c.endpoint, "/trash/files/delete", "application/json", strings.NewReader(string(body)))
	if err != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, safeUploadTransportError("trash_purge", err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusNoContent {
		return errors.Join(ErrSandboxUploadOutcomeUncertain,
			&APIError{Operation: "/trash/files/delete", StatusCode: res.StatusCode})
	}
	// Do not trust HTTP 200 alone. Keep the quarantine until read-only
	// absence is observed; never resend the POST.
	if _, err = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)); err != nil {
		return ErrSandboxUploadOutcomeUncertain
	}
	var missing bool
	for attempt := 0; attempt < 12; attempt++ {
		_, err = w.c.FindTrashedObjectByID(ctx, id)
		if isLookupNotFound(err, "trash-find") {
			missing = true
			break
		}
		if err != nil {
			return ErrSandboxUploadOutcomeUncertain
		}
		select {
		case <-ctx.Done():
			return ErrSandboxUploadOutcomeUncertain
		case <-time.After(450 * time.Millisecond):
		}
	}
	if !missing {
		return fmt.Errorf("%w: deleted trash object still visible", ErrSandboxUploadOutcomeUncertain)
	}
	_, err = w.c.RecoverOwnedTrashPurge(ctx, w.root, w.journal.dir, original, id, size)
	if err != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	return nil
}
