package sberdisk

import (
	"context"
	"errors"
	"fmt"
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

// A match establishes presence. Absence requires a consistent, exhausted
// listing. Destructive recovery never uses the ordinary listing fallback.
func findInRemovalListing(maxPages int, load func(int) (ListResponse, error), match func(Entry) bool) (Entry, bool, error) {
	var first ListMeta
	seen := make(map[int64]struct{})
	for page := 1; page <= maxPages; page++ {
		data, err := load(page)
		if err != nil {
			return Entry{}, false, err
		}
		if data.Data == nil || data.Meta.CurrentPage != page || data.Meta.LastPage < page || data.Meta.Total < 0 {
			return Entry{}, false, fmt.Errorf("%w: inconsistent removal listing pagination", ErrInvalidPagination)
		}
		if page == 1 {
			first = data.Meta
		} else if data.Meta.LastPage != first.LastPage || data.Meta.Total != first.Total {
			return Entry{}, false, fmt.Errorf("%w: removal listing pagination changed during lookup", ErrInvalidPagination)
		}
		for _, entry := range data.Data {
			if match(entry) {
				return entry, true, nil
			}
			if _, duplicate := seen[entry.ID]; duplicate || entry.ID <= 0 {
				return Entry{}, false, fmt.Errorf("%w: inconsistent removal listing IDs", ErrInvalidPagination)
			}
			seen[entry.ID] = struct{}{}
		}
		if data.Meta.LastPage == page {
			if len(seen) != first.Total {
				return Entry{}, false, fmt.Errorf("%w: incomplete removal listing", ErrInvalidPagination)
			}
			return Entry{}, false, nil
		}
		if len(data.Data) == 0 {
			return Entry{}, false, fmt.Errorf("%w: empty intermediate removal listing page", ErrInvalidPagination)
		}
	}
	return Entry{}, false, fmt.Errorf("%w: removal listing pagination safety limit exceeded", ErrInvalidPagination)
}

// FindSiblingMetadata resolves exact paths in one parent listing. It
// exhausts pagination and returns name, ID, size and folder flag in input
// order. Download URLs are discarded as each page is checked.
func (c *Client) FindSiblingMetadata(ctx context.Context, paths []string) ([]Entry, error) {
	if c == nil || ctx == nil || len(paths) == 0 || len(paths) > 4096 {
		return nil, errors.New("invalid sibling lookup")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	const pageSize, maxPages = 100, 100
	parent := path.Dir(paths[0])
	indices := make(map[string]int, len(paths))
	for i, full := range paths {
		name := path.Base(full)
		if _, duplicate := indices[name]; duplicate || !validCloudPath(full, false) || path.Dir(full) != parent {
			return nil, errors.New("invalid sibling lookup paths")
		}
		indices[name] = i
	}
	entries := make([]Entry, len(paths))
	duplicate := false
	_, _, err := findInRemovalListing(maxPages, func(page int) (ListResponse, error) {
		listed, err := c.List(ctx, parent, page, pageSize)
		if err == nil && (listed.Meta.Total > maxPages*pageSize || len(listed.Data) > listed.Meta.Total) {
			return ListResponse{}, ErrInvalidPagination
		}
		return listed, err
	}, func(e Entry) bool {
		if i, found := indices[e.Name]; found {
			duplicate = duplicate || entries[i].ID != 0
			entries[i] = Entry{Name: e.Name, ID: e.ID, Bytes: e.Bytes, IsFolder: e.IsFolder}
		}
		return false
	})
	if err != nil {
		return nil, err
	}
	if duplicate {
		return nil, ErrSandboxObjectChanged
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.ID == 0 {
			return nil, &APIError{Operation: "find", StatusCode: http.StatusNotFound}
		}
	}
	return entries, nil
}

// Inspect the original parent for the provider ID even if its basename changed.
// Track reuse of the original path separately from the expected ID's presence.
func (c *Client) inspectActiveRemoval(ctx context.Context, full string, id, size int64) (RemovalObservation, error) {
	var out RemovalObservation
	parent, name := path.Dir(full), path.Base(full)
	active, found, err := findInRemovalListing(maxFileListPages, func(page int) (ListResponse, error) {
		return c.List(ctx, parent, page, 100)
	}, func(entry Entry) bool {
		if entry.Name == name && entry.ID != id {
			out.PathReused = true
		}
		return entry.ID == id
	})
	if err != nil {
		return out, err
	}
	if found && (active.IsFolder || active.Bytes != size) {
		return out, ErrSandboxObjectChanged
	}
	out.ExpectedStillActive = found
	return out, nil
}

// InspectOwnedSoftDelete is GET-only and works without a SandboxWriter.
// It never modifies the durable pre-delete receipt, retries POST, rolls back
// or infers ownership from a generic flattened trash basename.
func (c *Client) InspectOwnedSoftDelete(ctx context.Context, root, journalDir, full string, id, size int64) (RemovalObservation, error) {
	return c.inspectOwnedSoftDelete(ctx, root, journalDir, full, id, size, false)
}

func (c *Client) inspectOwnedSoftDelete(ctx context.Context, root, journalDir, full string, id, size int64, waitForVisibility bool) (RemovalObservation, error) {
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
	if waitForVisibility {
		err = waitMutationVisibility(ctx, func() (bool, error) {
			var err error
			out, err = c.inspectActiveRemoval(ctx, full, id, size)
			return !out.ExpectedStillActive && !out.PathReused, err
		}, nil)
	} else {
		out, err = c.inspectActiveRemoval(ctx, full, id, size)
	}
	if err != nil || out.ExpectedStillActive {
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
