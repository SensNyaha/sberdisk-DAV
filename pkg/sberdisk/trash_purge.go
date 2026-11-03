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
	for page := 1; page <= 100; page++ {
		data, err := c.ProbeTrashGroup(ctx, page, 100, "bracket")
		if err != nil {
			return Entry{}, err
		}
		for _, e := range data.Data {
			if e.ID == id {
				return e, nil
			}
		}
		if data.Meta.LastPage <= page {
			return Entry{}, &APIError{Operation: "trash-find", StatusCode: http.StatusNotFound}
		}
		if len(data.Data) == 0 {
			return Entry{}, errors.New("empty intermediate trash page")
		}
	}
	return Entry{}, errors.New("trash pagination safety limit exceeded")
}

// PurgeTrashedOwned is a narrowly scoped irreversible operation for an
// already soft-deleted, independently accounted test chunk. The caller
// supplies its exact original sandbox pathname, exact trash ID and size,
// and explicitly permits the action. No account-wide trash operation
// or retry of an ambiguous POST is possible through this method.
//
// The SDK journal records a distinct irrevocable delete intent BEFORE
// sending a request. On a lost response it remains quarantined.
// HasOwnedTrashReceipt verifies the immutable original cloud ID that was
// recorded BEFORE the first soft-delete POST. It does not contact the API.
func (w *SandboxWriter) HasOwnedTrashReceipt(original string, id, size int64) bool {
	if w == nil || w.journal == nil || id <= 0 || size < 0 || !w.scope(original) {
		return false
	}
	rec, err := w.journal.readSoftDelete(original)
	return err == nil && rec.FileID == id && rec.FileBytes == size
}
func (w *SandboxWriter) PurgeTrashedOwned(ctx context.Context, original string, id, size int64, allow bool) error {
	if w == nil || w.journal == nil || !allow || id <= 0 || size <= 0 ||
		!w.scope(original) || original == w.root || path.Base(original) == "" {
		return ErrWriteContractUnverified
	}
	if err := w.ensureEndpoint(w.c.endpoint); err != nil {
		return err
	}
	// Never infer the owner from a flattened TrashPage basename. The
	// SDK must have recorded this exact ID while the file still lived
	// under the strictly bound SberDisk sandbox, before soft-delete.
	owned, err := w.journal.readSoftDelete(original)
	if err != nil || owned.FileID != id || owned.FileBytes != size {
		return ErrWriteContractUnverified
	}
	entry, err := w.c.FindTrashedObjectByID(ctx, id)
	if err != nil {
		return err
	}
	if entry.IsFolder || entry.Name != path.Base(original) || entry.Bytes != size {
		return errors.New("trash object does not match the owned exact name and size")
	}
	// Distinct from an upload marker on the same original pathname.
	intent := "trash-permanent-v1:" + original + ":" + strconv.FormatInt(id, 10)
	if err := w.journal.acquire(intent, size); err != nil {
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
		return ErrSandboxUploadOutcomeUncertain
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusNoContent {
		return errors.Join(ErrSandboxUploadOutcomeUncertain,
			&APIError{Operation: "/trash/files/delete", StatusCode: res.StatusCode})
	}
	// Do not trust HTTP 200 alone. Keep the quarantine until read-only
	// absence is observed; never resend the POST.
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	var missing bool
	for attempt := 0; attempt < 12; attempt++ {
		_, err = w.c.FindTrashedObjectByID(ctx, id)
		if IsStatus(err, http.StatusNotFound) {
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
	return w.journal.release(intent)
}
