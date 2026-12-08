//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// A retained attempt is a terminal non-mutation: exact-ID GET proved the
// object remains in Trash with no SDK attempt/pending receipt, so this purge
// transaction will never dispatch it.
type completionPurgeTx struct {
	Version                                 int
	PlanSHA256, ExecutionQueueSHA256, Phase string
	Plan                                    completionPurgePlan
	Attempts                                map[string]string
	QuotaBefore, QuotaAfter                 chunkfs.QuotaSnapshot
	QuotaObserved                           bool
	Scoped                                  *ownerPurgeScope `json:",omitempty"`
	MaxSourcesPerPass                       int              `json:",omitempty"`
}

func purgeTxName(sha string) string { return "purge-tx-" + sha + ".json" }
func (tx *completionPurgeTx) valid() bool {
	if !tx.QuotaBefore.Valid() {
		return false
	}
	if tx.QuotaObserved {
		if tx.Phase != "complete" || !tx.QuotaAfter.Valid() {
			return false
		}
	} else if tx.QuotaAfter != (chunkfs.QuotaSnapshot{}) {
		return false
	}
	sha, err := purgePlanSHA(tx.Plan)
	versionOK := tx.Version == 1 && tx.Scoped == nil || tx.Version == 2 && tx.Scoped != nil && tx.Scoped.valid()
	if err != nil || !tx.Plan.valid() || sha != tx.PlanSHA256 || !versionOK || !validGCSHA(tx.ExecutionQueueSHA256) || tx.Attempts == nil {
		return false
	}
	if tx.MaxSourcesPerPass < 0 || tx.MaxSourcesPerPass > maxCleanupPassSources || tx.MaxSourcesPerPass > 0 && tx.Scoped != nil {
		return false
	}
	switch tx.Phase {
	case "prepared", "executing", "blocked", "recovered", "complete":
	case "paused":
		if tx.MaxSourcesPerPass == 0 || len(tx.Attempts) == 0 || len(tx.Attempts) >= tx.Plan.SourceObjects {
			return false
		}
	default:
		return false
	}
	sources := tx.Plan.sourceMap()
	for key, state := range tx.Attempts {
		if _, ok := sources[key]; !ok || state != "intent" && state != "confirmed" && state != "retained" {
			return false
		}
		if (tx.Phase == "complete" || tx.Phase == "paused") && state != "confirmed" && state != "retained" {
			return false
		}
	}
	if tx.Phase == "complete" {
		if len(tx.Attempts) != len(sources) {
			return false
		}
		for _, state := range tx.Attempts {
			if state != "confirmed" && state != "retained" {
				return false
			}
		}
	}
	return true
}
func (q *completionQueue) readPurgeTx(sha string) (completionPurgeTx, error) {
	var tx completionPurgeTx
	if !validGCSHA(sha) {
		return tx, errNSInvalid
	}
	if err := completionRead(filepath.Join(q.dir, purgeTxName(sha)), &tx); err != nil {
		return tx, err
	}
	if !tx.valid() || tx.PlanSHA256 != sha {
		return tx, errNSInvalid
	}
	return tx, nil
}
func (q *completionQueue) purgeReceiptsLocked() ([]completionPurgeTx, error) {
	entries, err := os.ReadDir(q.dir)
	if err != nil {
		return nil, err
	}
	var out []completionPurgeTx
	var bytes int64
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "purge-tx-") {
			continue
		}
		if !strings.HasSuffix(e.Name(), ".json") {
			return nil, errNSInvalid
		}
		sha := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "purge-tx-"), ".json")
		tx, err := q.readPurgeTx(sha)
		if err != nil {
			return nil, err
		}
		st, err := e.Info()
		if err != nil {
			return nil, err
		}
		bytes += st.Size()
		out = append(out, tx)
		if len(out) > 64 || bytes > 64<<20 {
			return nil, chunkfs.ErrBudget
		}
	}
	return out, nil
}
func (q *completionQueue) checkPurgeFenceLocked() error {
	var fence completionGCFence
	err := completionRead(filepath.Join(q.dir, "purge-active.json"), &fence)
	if err == nil {
		if fence.Version != 1 || !validGCSHA(fence.PlanSHA256) {
			return errNSInvalid
		}
		return chunkfs.ErrBusy
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	txs, err := q.purgeReceiptsLocked()
	if err != nil {
		return err
	}
	for _, tx := range txs {
		if tx.Phase != "complete" {
			return chunkfs.ErrBusy
		}
	}
	return nil
}
func (q *completionQueue) savePurgeTx(ctx context.Context, tx *completionPurgeTx) error {
	if !tx.valid() {
		return errNSInvalid
	}
	b, err := json.Marshal(tx)
	if err != nil || len(b) > 4<<20 {
		return chunkfs.ErrBudget
	}
	return q.locked(ctx, func() error { return q.save(purgeTxName(tx.PlanSHA256), tx, false) })
}
func (q *completionQueue) sourceGCFence(ctx context.Context) error {
	return q.locked(ctx, q.checkSourceGCFenceLocked)
}
func (q *completionQueue) beginPurgeTx(ctx context.Context, p completionPurgePlan, sha string, before chunkfs.QuotaSnapshot) (completionPurgeTx, error) {
	return q.beginPurgeTxMode(ctx, p, sha, before, nil, 0)
}

func (q *completionQueue) beginPurgeTxMode(ctx context.Context, p completionPurgePlan, sha string, before chunkfs.QuotaSnapshot, scope *ownerPurgeScope, maxSources int) (completionPurgeTx, error) {
	tx := completionPurgeTx{Version: 1, Plan: p, PlanSHA256: sha, Phase: "prepared", Attempts: map[string]string{}, QuotaBefore: before, MaxSourcesPerPass: maxSources}
	if scope != nil {
		tx.Version = 2
		copy := *scope
		tx.Scoped = &copy
	}
	err := q.locked(ctx, func() error {
		if err := q.checkGCFenceLocked(); err != nil {
			return err
		}
		old, err := q.purgeReceiptsLocked()
		if err != nil {
			return err
		}
		if len(old) >= 64 {
			return chunkfs.ErrBudget
		}
		_, current, err := q.reviewJobsLocked()
		if err != nil {
			return err
		}
		if len(p.Contexts) == 0 || current != p.Contexts[0].QueueSHA256 {
			return chunkfs.ErrBusy
		}
		var b completionBinding
		if err = completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil {
			return err
		}
		if scope != nil {
			if b.PurgeProtocol != 2 || b.OwnedPurgeProtocol < 1 || b.OwnedPurgeProtocol > 2 {
				return errNSInvalid
			}
			if e := q.validateOwnerPurgeScopeLocked(&tx); e != nil {
				return e
			}
		} else if b.PurgeProtocol < 1 {
			b.PurgeProtocol = 1
		}
		if err = q.save("binding.json", b, false); err != nil {
			return err
		}
		_, tx.ExecutionQueueSHA256, err = q.reviewJobsLocked()
		if err != nil {
			return err
		}
		data, err := json.Marshal(tx)
		if err != nil || len(data) > 4<<20 {
			return chunkfs.ErrBudget
		}
		var bytes int64
		for _, prior := range old {
			st, e := os.Lstat(filepath.Join(q.dir, purgeTxName(prior.PlanSHA256)))
			if e != nil {
				return e
			}
			bytes += st.Size()
		}
		if bytes+int64(len(data)) > 64<<20 {
			return chunkfs.ErrBudget
		}
		if err = q.save(purgeTxName(sha), tx, true); err != nil {
			return err
		}
		return q.save("purge-active.json", completionGCFence{1, sha}, true)
	})
	return tx, err
}
func (q *completionQueue) ownPurgeFence(ctx context.Context, sha string) error {
	return q.locked(ctx, func() error {
		if err := q.checkSourceGCFenceLocked(); err != nil {
			return err
		}
		txs, err := q.purgeReceiptsLocked()
		if err != nil {
			return err
		}
		for _, tx := range txs {
			if tx.Phase != "complete" && tx.PlanSHA256 != sha {
				return chunkfs.ErrBusy
			}
		}
		var fence completionGCFence
		err = completionRead(filepath.Join(q.dir, "purge-active.json"), &fence)
		if errors.Is(err, os.ErrNotExist) {
			return q.save("purge-active.json", completionGCFence{1, sha}, true)
		}
		if err != nil || fence.Version != 1 || fence.PlanSHA256 != sha {
			return errNSInvalid
		}
		return nil
	})
}
func (q *completionQueue) clearPurgeFence(ctx context.Context, sha string) error {
	return q.locked(ctx, func() error {
		var fence completionGCFence
		err := completionRead(filepath.Join(q.dir, "purge-active.json"), &fence)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || fence.Version != 1 || fence.PlanSHA256 != sha {
			return errNSInvalid
		}
		if err = os.Remove(filepath.Join(q.dir, "purge-active.json")); err != nil {
			return err
		}
		d, err := os.Open(q.dir)
		if err != nil {
			return err
		}
		return errors.Join(d.Sync(), d.Close())
	})
}
