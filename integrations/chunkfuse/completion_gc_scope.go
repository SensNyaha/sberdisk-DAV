//go:build linux

package main

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// Version 2 txs explicitly stop requiring an unchanged whole namespace/queue.
// Their completed job, queue ownership, selected seals and exclusive immutable
// VolumeID source namespaces remain fixed and are revalidated on recovery.
type completionGCScope struct {
	Version                int
	JobSHA256, OwnerSHA256 string
}

func (s completionGCScope) valid() bool {
	return s.Version == 1 && validGCSHA(s.JobSHA256) && validGCSHA(s.OwnerSHA256)
}

func gcOwnerSHA(b completionBinding) (string, error) {
	if !validPublicationBindingFields(b) {
		return "", errNSInvalid
	}
	if b.Version != completionBindingVersion || !(b.GCProtocol == 2 && b.OwnedCleanupProtocol == 0 || b.GCProtocol == 3 && b.OwnedCleanupProtocol >= 1 && b.OwnedCleanupProtocol <= 2) || b.PurgeProtocol < 0 || b.PurgeProtocol > 2 || (b.PurgeProtocol == 2) != (b.OwnedPurgeProtocol >= 1 && b.OwnedPurgeProtocol <= 2) || b.OwnedPurgeProtocol < 0 || b.OwnedPurgeProtocol > 2 {
		return "", errNSInvalid
	}
	// Monotonic capability upgrades do not change queue ownership. A later
	// independently authorized purge must not invalidate completed GC history.
	b.GCProtocol, b.PurgeProtocol, b.OwnedCleanupProtocol, b.OwnedPurgeProtocol = 0, 0, 0, 0
	return reviewDigest(b)
}

func (q *completionQueue) captureGCScopeLocked(p completionGCPlan, b completionBinding) (*completionGCScope, error) {
	if !validPublicationPlan(p) || b.PublicationProtocol != p.PublicationProtocol || b.PublicationPrefix != p.PublicationPrefix {
		return nil, errNSInvalid
	}
	if b.State != p.State || b.Backend != p.Backend || b.Scope != p.Scope || p.Backend != "sberdisk" || len(p.Files) == 0 || len(p.Files) > 128 {
		return nil, errNSInvalid
	}
	j, err := q.readJob(p.InfoHash)
	if err != nil || j.State != "complete" || len(j.Entries) != len(p.Files) {
		return nil, errNSInvalid
	}
	for i, f := range p.Files {
		e := j.Entries[i]
		if e.File != f.File || e.ID != f.ID || e.Size != f.Final.Identity.Size || e.SHA256 != f.Final.SHA256 {
			return nil, errNSInvalid
		}
	}
	job, err := reviewDigest(j)
	if err != nil {
		return nil, err
	}
	owner, err := gcOwnerSHA(b)
	if err != nil {
		return nil, err
	}
	return &completionGCScope{1, job, owner}, nil
}

func gcPathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func (q *completionQueue) validateGCScopeLocked(tx *completionGCTx) error {
	if !tx.valid() || tx.Scoped == nil || tx.Plan.Queue != q.dir {
		return errNSInvalid
	}
	id, err := q.identityLocked(false)
	if err != nil || id != tx.Plan.QueueID {
		return errNSCompletionRequired
	}
	var b completionBinding
	if err = completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil {
		return err
	}
	s, err := q.captureGCScopeLocked(tx.Plan, b)
	if err != nil || *s != *tx.Scoped {
		return errNSInvalid
	}
	jobs, _, err := q.reviewJobsLocked()
	if err != nil {
		return err
	}
	for _, j := range jobs {
		if j.InfoHash == tx.Plan.InfoHash || j.State == "complete" {
			continue
		}
		m, err := parseCompletionTorrent(j.Metainfo)
		if err != nil {
			return err
		}
		for _, f := range m.Files {
			for _, protected := range tx.Plan.Files {
				if gcPathsOverlap(f.File, protected.File) {
					return chunkfs.ErrBusy
				}
			}
		}
	}
	return nil
}

// Caller has namespace admission (or exclusive unmounted ownership). Seals
// must exist both in memory and on disk; a caller cannot remove a seal to
// make an acknowledged GC source writable after releasing global admission.
func validateScopedGCSeals(ctx context.Context, n *namespace, q *completionQueue, tx *completionGCTx) error {
	if len(n.volumes) > cleanupPlanMaxVolumes {
		return chunkfs.ErrBudget
	}
	if err := n.completionGuard(); err != nil {
		return err
	}
	if err := q.locked(ctx, func() error { return q.validateGCScopeLocked(tx) }); err != nil {
		return err
	}
	var d nsDisk
	if err := completionRead(n.statePath(), &d); err != nil {
		return err
	}
	if !validCompletionDisk(d) || d.PublicationPrefix != n.publicationPrefix || !namespaceMatchesPublicationPlan(n, tx.Plan) || d.Backend != n.backend || d.Scope != n.scope || d.CompletionQueue != q.dir || d.CompletionQueueID != tx.Plan.QueueID {
		return errNSInvalid
	}
	persisted := map[string]namespaceCompletionSeal{}
	for _, s := range d.CompletionSeals {
		persisted[s.ID] = s
	}
	diskNodes := make(map[string]entryMeta, len(d.Items))
	for _, item := range d.Items {
		if _, duplicate := diskNodes[item.ID]; duplicate {
			return errNSInvalid
		}
		diskNodes[item.ID] = item
	}
	if err := checkTree(diskNodes, d.Tombstones); err != nil {
		return err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, f := range tx.Plan.Files {
		want := namespaceCompletionSeal{f.ID, f.Final.SHA256, f.Final.Identity.Size}
		if !n.sealed[f.ID] || n.completionSeals[f.ID] != want || persisted[f.ID] != want {
			return errNSCompletionRequired
		}
		// Unrelated metadata may change, but the selected route and all its
		// protected ancestors must still be durably identical to this owner.
		for id := f.ID; id != ""; {
			item, ok := n.nodes[id]
			if !ok || diskNodes[id] != item {
				return errNSInvalid
			}
			id = item.Parent
		}
	}
	return nil
}

// Producers may mutate only disjoint jobs while exactly one valid scoped tx
// owns the active fence. Manual cleanup/purge and v1 transactions keep the
// global fence. Missing/foreign/corrupt markers or bindings fail closed.
func (q *completionQueue) checkGCProducerFenceLocked(m completionTorrent) error {
	if err := q.checkPublicationProducerLocked(m); err != nil {
		return err
	}
	if e := q.checkPolicyRotationFenceLocked(); e != nil {
		return e
	}
	if err := q.checkOwnedLedgerLocked(); err != nil {
		return err
	}
	if err := q.checkOwnerPurgeProducerFenceLocked(m); err != nil {
		return err
	}
	txs, err := q.gcReceiptsLocked()
	if err != nil {
		return err
	}
	var active *completionGCTx
	for _, tx := range txs {
		if tx.Phase == "complete" {
			continue
		}
		if active != nil || tx.Scoped == nil {
			return chunkfs.ErrBusy
		}
		copy := tx
		active = &copy
	}
	if active == nil {
		return q.checkSourceGCFenceLocked()
	}
	var fence completionGCFence
	if err = completionRead(filepath.Join(q.dir, "gc-active.json"), &fence); err != nil {
		return err
	}
	if fence.Version != 1 || fence.PlanSHA256 != active.PlanSHA256 {
		return errNSInvalid
	}
	if err = q.validateGCScopeLocked(active); err != nil {
		return err
	}
	for _, candidate := range m.Files {
		for _, protected := range active.Plan.Files {
			if gcPathsOverlap(candidate.File, protected.File) {
				return chunkfs.ErrBusy
			}
		}
	}
	return nil
}
