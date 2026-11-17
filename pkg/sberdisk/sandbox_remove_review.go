package sberdisk

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"
)

// RemovalObservation contains no paths, session IDs or credentials. A path
// disappearing alone cannot prove that an exact provider ID was soft-deleted.
type RemovalObservation struct {
	ExpectedStillActive bool
	ExpectedInTrash     bool
	PathReused          bool
}

// InspectOwnedSoftDelete is GET-only and works without a SandboxWriter.
// It never modifies the durable pre-delete receipt, retries POST, rolls back
// or infers ownership from a generic flattened trash basename.
func (c *Client) InspectOwnedSoftDelete(ctx context.Context, root, journalDir, full string, id, size int64) (RemovalObservation, error) {
	var out RemovalObservation
	if c == nil || ctx == nil || id <= 0 || size <= 0 || validateSandboxRoot(root) != nil || !validCloudPath(full, false) || full == root || !strings.HasPrefix(full, root+"/") {
		return out, ErrWriteContractUnverified
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	j, err := openSandboxUploadJournal(root, journalDir)
	if err != nil {
		return out, err
	}
	receipt, err := j.readSoftDelete(full)
	if err != nil || receipt.FileID != id || receipt.FileBytes != size {
		return out, ErrSandboxUploadOutcomeUncertain
	}
	active, err := c.Find(ctx, full)
	if err == nil {
		if active.ID == id {
			if active.IsFolder || active.Bytes != size {
				return out, ErrSandboxObjectChanged
			}
			out.ExpectedStillActive = true
			return out, nil
		}
		out.PathReused = true
	} else if !IsStatus(err, http.StatusNotFound) {
		return out, err
	}
	trashed, err := c.FindTrashedObjectByID(ctx, id)
	if err != nil {
		return out, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	if trashed.IsFolder || trashed.ID != id || trashed.Bytes != size || trashed.Name != path.Base(full) {
		return out, ErrSandboxUploadOutcomeUncertain
	}
	out.ExpectedInTrash = true
	return out, nil
}
