package sberdisk

import (
	"context"
	"errors"
	"path"
	"strings"
)

// OwnedSoftDeleteTarget identifies the ORIGINAL, pre-DELETE provider object.
// Path-only checks or matches on flattened Trash names never establish ownership.
type OwnedSoftDeleteTarget struct {
	FullPath string
	ID       int64
	Size     int64
}

// InspectOwnedSoftDeletes is an independent GET-only observation of up to
// 64 original IDs. It validates ALL immutable pre-DELETE receipts before any
// request, reads each original active parent once, then exhausts ONE
// consistently paginated Trash snapshot. It never instantiates a writer.
// A changed listing, missing receipt, restored object or absent original ID
// fails closed; it cannot imply success from filename/path disappearance.
func (c *Client) InspectOwnedSoftDeletes(ctx context.Context, root, journalDir string, targets []OwnedSoftDeleteTarget) ([]RemovalObservation, error) {
	return c.inspectOwnedRemovalBatch(ctx, root, journalDir, targets, true)
}

func (c *Client) inspectOwnedRemovalBatch(ctx context.Context, root, journalDir string, targets []OwnedSoftDeleteTarget, expectInTrash bool) ([]RemovalObservation, error) {
	if c == nil || ctx == nil || validateSandboxRoot(root) != nil ||
		len(targets) == 0 || len(targets) > 64 {
		return nil, ErrWriteContractUnverified
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	j, err := openSandboxUploadJournal(root, journalDir)
	if err != nil {
		return nil, err
	}
	seenPaths := make(map[string]bool, len(targets))
	seenIDs := make(map[int64]bool, len(targets))
	parents := make(map[string][]int)
	for i, t := range targets {
		if t.ID <= 0 || t.Size <= 0 || !validCloudPath(t.FullPath, false) ||
			t.FullPath == root || !strings.HasPrefix(t.FullPath, root+"/") ||
			seenPaths[t.FullPath] || seenIDs[t.ID] {
			return nil, ErrWriteContractUnverified
		}
		seenPaths[t.FullPath], seenIDs[t.ID] = true, true
		rec, e := j.readSoftDelete(t.FullPath)
		if e != nil || rec.FileID != t.ID || rec.FileBytes != t.Size {
			return nil, ErrSandboxUploadOutcomeUncertain
		}
		parents[path.Dir(t.FullPath)] = append(parents[path.Dir(t.FullPath)], i)
	}

	out := make([]RemovalObservation, len(targets))
	for parent, indices := range parents {
		active := make(map[int64]Entry)
		_, _, err := findInRemovalListing(maxFileListPages, func(page int) (ListResponse, error) {
			return c.List(ctx, parent, page, 100)
		}, func(e Entry) bool {
			active[e.ID] = e
			return false // Exhaust every page, even after the first target match.
		})
		if err != nil {
			return nil, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		for _, i := range indices {
			t := targets[i]
			if e, found := active[t.ID]; found {
				if e.IsFolder || e.Bytes != t.Size {
					return nil, ErrSandboxObjectChanged
				}
				out[i].ExpectedStillActive = true
				return nil, ErrSandboxUploadOutcomeUncertain
			}
			for id, e := range active {
				if id != t.ID && e.Name == path.Base(t.FullPath) {
					out[i].PathReused = true
				}
			}
		}
	}

	// The provider exposes one flattened Trash group; read the whole
	// pagination stream ONCE to prove all exact IDs came from one
	// consistent listing. A partial/moving listing cannot prove absence.
	trash := make(map[int64]Entry, len(targets))
	_, _, err = findInRemovalListing(100, func(page int) (ListResponse, error) {
		return c.ProbeTrashGroup(ctx, page, 100, "bracket")
	}, func(e Entry) bool {
		if seenIDs[e.ID] {
			trash[e.ID] = e
		}
		return false
	})
	if err != nil {
		return nil, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	for i, t := range targets {
		e, found := trash[t.ID]
		if !expectInTrash {
			if found {
				return nil, ErrSandboxUploadOutcomeUncertain
			}
			continue
		}
		if !found || e.ID != t.ID || e.IsFolder || e.Bytes != t.Size ||
			e.Name != path.Base(t.FullPath) {
			return nil, ErrSandboxUploadOutcomeUncertain
		}
		out[i].ExpectedInTrash = true
	}
	// A restored source might reappear after the initial parent scan.
	// Require its original ID still absent from the ACTIVE parent after
	// completing the entire Trash scan. Extra GETs, never a replayed POST.
	for parent, indices := range parents {
		activeIDs := make(map[int64]bool)
		activeNames := make(map[string]bool)
		_, _, err := findInRemovalListing(maxFileListPages, func(page int) (ListResponse, error) {
			return c.List(ctx, parent, page, 100)
		}, func(e Entry) bool {
			activeIDs[e.ID] = true
			activeNames[e.Name] = true
			return false
		})
		if err != nil {
			return nil, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		for _, i := range indices {
			if activeIDs[targets[i].ID] {
				return nil, ErrSandboxUploadOutcomeUncertain
			}
			out[i].PathReused = out[i].PathReused || activeNames[path.Base(targets[i].FullPath)]
		}
	}
	return out, nil
}

// InspectUntouchedTrashPurgeBatch proves exact eligibility for a new purge
// attempt. A target with prior purge evidence requires individual recovery.
func (c *Client) InspectUntouchedTrashPurgeBatch(ctx context.Context, root, dir string, targets []OwnedSoftDeleteTarget) ([]PurgeObservation, error) {
	return c.inspectTrashPurgeBatch(ctx, root, dir, targets, false)
}

// InspectConfirmedTrashPurgeBatch rechecks completed purge receipts against
// exact provider absence. Unresolved purge attempts still require individual
// recovery. Reuse of the old name by another ID never proves absence.
func (c *Client) InspectConfirmedTrashPurgeBatch(ctx context.Context, root, dir string, targets []OwnedSoftDeleteTarget) ([]PurgeObservation, error) {
	return c.inspectTrashPurgeBatch(ctx, root, dir, targets, true)
}

func (c *Client) inspectTrashPurgeBatch(ctx context.Context, root, dir string, targets []OwnedSoftDeleteTarget, confirmed bool) ([]PurgeObservation, error) {
	if len(targets) == 0 || len(targets) > 64 {
		return nil, ErrWriteContractUnverified
	}
	out := make([]PurgeObservation, len(targets))
	for i, t := range targets {
		j, err := c.purgeJournal(ctx, root, dir, t.FullPath, t.ID, t.Size)
		if err != nil {
			return nil, err
		}
		evidence, err := j.inspectPurgeEvidence(t.FullPath, t.ID, t.Size)
		if err != nil {
			return nil, err
		}
		if confirmed && (!evidence.AttemptRecorded || !evidence.CompletionRecorded) ||
			!confirmed && (evidence.AttemptRecorded || evidence.PendingRecorded || evidence.CompletionRecorded) {
			return nil, ErrSandboxUploadOutcomeUncertain
		}
		out[i] = evidence
	}
	observations, err := c.inspectOwnedRemovalBatch(ctx, root, dir, targets, !confirmed)
	if err != nil {
		return nil, err
	}
	for i, item := range observations {
		out[i].ExpectedInTrash = item.ExpectedInTrash
		out[i].ExpectedStillActive = item.ExpectedStillActive
		out[i].PathReused = item.PathReused
		out[i].ExpectedAbsent = confirmed
	}
	return out, nil
}
