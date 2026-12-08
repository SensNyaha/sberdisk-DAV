//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

const rotationActiveName = "policy-rotation-active.json"

func rotationTxName(sha string) string   { return "policy-rotation-tx-" + sha + ".json" }
func rotationPlanName(sha string) string { return "policy-rotation-plan-" + sha + ".json" }

type rotationBudgetDisk struct {
	Version                     int
	Scope                       string
	MaximumBytes, ReservedBytes int64
	AttemptedOps                uint64
}
type lifecycleRotationPlan struct {
	Version                               int
	State, Queue, Journal, Scope, QueueID string
	EvidenceSHA256                        string
	BeforeSHA256                          map[string]string
	GCBefore                              ownedCleanupLedger
	PurgeBefore                           ownerPurgeLedger
	BindingBefore                         completionBinding
	BudgetBefore                          rotationBudgetDisk
	NextGC                                completionCleanupPolicy
	NextPurge                             completionOwnerPurgePolicy
	NextTransferMaximum                   int64
}
type lifecycleRotationTx struct {
	Version                                      int
	PlanSHA256, Phase                            string
	LimitsAuthorized, TransferIncreaseAuthorized bool
	TransferMaximumBefore, TransferMaximumAfter  int64
}
type noCloudRotationStore struct{}

func (noCloudRotationStore) PutOnce(context.Context, string, []byte) error { return chunkfs.ErrInvalid }
func (noCloudRotationStore) Get(context.Context, string) ([]byte, error) {
	return nil, chunkfs.ErrInvalid
}

func rotationPlanBytes(p lifecycleRotationPlan) ([]byte, error) {
	b, e := json.MarshalIndent(p, "", "  ")
	return append(b, '\n'), e
}
func rotationPlanSHA(p lifecycleRotationPlan) (string, error) {
	b, e := rotationPlanBytes(p)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), e
}
func policySHA(p completionCleanupPolicy) string {
	b, e := cleanupPolicyBytes(p)
	if e != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func ownerPolicySHA(p completionOwnerPurgePolicy) string {
	b, e := ownerPurgePolicyBytes(p)
	if e != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (p lifecycleRotationPlan) valid() bool {
	if p.Version != 1 || !p.GCBefore.valid() || !p.PurgeBefore.valid() || !p.NextGC.owned() || !p.NextGC.valid() || !p.NextPurge.valid() || !validGCSHA(p.EvidenceSHA256) || len(p.BeforeSHA256) != 4 {
		return false
	}
	o := p.GCBefore.Policy.Owned
	if p.State != o.State || p.Queue != o.Queue || p.Scope != o.Scope || p.QueueID != o.QueueID || !filepath.IsAbs(p.Journal) || filepath.Clean(p.Journal) != p.Journal || containedPath(p.Journal, p.State) || containedPath(p.State, p.Journal) || containedPath(p.Journal, p.Queue) || containedPath(p.Queue, p.Journal) || !nondecreasingPolicyLimits(*o, *p.NextGC.Owned) || !nondecreasingPolicyLimits(p.PurgeBefore.Policy.Owned, p.NextPurge.Owned) || !samePolicyBinding(*o, p.NextPurge.Owned) {
		return false
	}
	if p.PurgeBefore.Policy.GCPolicySHA256 != p.GCBefore.PolicySHA256 || p.NextPurge.GCPolicySHA256 != policySHA(p.NextGC) || p.BindingBefore.State != p.State || p.BindingBefore.Scope != p.Scope || p.BindingBefore.Backend != "sberdisk" || p.BindingBefore.Version != completionBindingVersion || p.BindingBefore.GCProtocol != 3 || p.BindingBefore.PurgeProtocol != 2 || p.BindingBefore.OwnedCleanupProtocol != p.GCBefore.Version || p.BindingBefore.OwnedPurgeProtocol != p.PurgeBefore.Version {
		return false
	}
	if policySHA(p.NextGC) == p.GCBefore.PolicySHA256 && ownerPolicySHA(p.NextPurge) == p.PurgeBefore.PolicySHA256 {
		return false
	}
	if policySHA(p.NextGC) != p.GCBefore.PolicySHA256 && !largerPolicyLimits(*o, *p.NextGC.Owned) {
		return false
	}
	b := p.BudgetBefore
	if b.Version != 1 || b.Scope != p.Scope || b.MaximumBytes < 4096 || b.MaximumBytes > chunkfs.MaxLargeLiveTransferBudget || b.ReservedBytes < 0 || b.ReservedBytes > b.MaximumBytes || b.AttemptedOps > chunkfs.MaxLiveTransferOps || p.NextTransferMaximum < b.MaximumBytes || p.NextTransferMaximum > max(chunkfs.MaxLiveTransferBudget, b.MaximumBytes) {
		return false
	}
	for _, name := range []string{"gc", "purge", "binding", "budget"} {
		if !validGCSHA(p.BeforeSHA256[name]) {
			return false
		}
	}
	if len(p.GCBefore.History) >= 64 || len(p.PurgeBefore.History) >= 64 {
		return false
	}
	return true
}
func (p lifecycleRotationPlan) after() (ownedCleanupLedger, ownerPurgeLedger, completionBinding, rotationBudgetDisk, error) {
	if !p.valid() {
		return ownedCleanupLedger{}, ownerPurgeLedger{}, completionBinding{}, rotationBudgetDisk{}, errNSInvalid
	}
	g, pg := p.GCBefore, p.PurgeBefore
	if policySHA(p.NextGC) != g.PolicySHA256 {
		prefix, e := admissionPrefixes("gc", g.Admissions)
		if e != nil {
			return g, pg, p.BindingBefore, p.BudgetBefore, e
		}
		g.History = append(append([]cleanupPolicyRevision(nil), g.History...), cleanupPolicyRevision{g.PolicySHA256, prefix[len(g.Admissions)], g.Policy, len(g.Admissions)})
		g.Version = 2
		g.Policy = p.NextGC
		g.PolicySHA256 = policySHA(p.NextGC)
	}
	if ownerPolicySHA(p.NextPurge) != pg.PolicySHA256 {
		prefix, e := admissionPrefixes("purge", pg.Admissions)
		if e != nil {
			return g, pg, p.BindingBefore, p.BudgetBefore, e
		}
		pg.History = append(append([]purgePolicyRevision(nil), pg.History...), purgePolicyRevision{pg.PolicySHA256, prefix[len(pg.Admissions)], pg.Policy, len(pg.Admissions)})
		pg.Version = 2
		pg.Policy = p.NextPurge
		pg.PolicySHA256 = ownerPolicySHA(p.NextPurge)
	}
	b := p.BindingBefore
	b.OwnedCleanupProtocol = g.Version
	b.OwnedPurgeProtocol = pg.Version
	budget := p.BudgetBefore
	budget.MaximumBytes = p.NextTransferMaximum
	if !g.valid() || !pg.valid() {
		return g, pg, b, budget, errNSInvalid
	}
	return g, pg, b, budget, nil
}

func rotationReadBytes(file string) ([]byte, error) {
	st, e := os.Lstat(file)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() <= 0 || st.Size() > 4<<20 {
		return nil, errNSInvalid
	}
	f, e := os.Open(file)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return nil, errNSInvalid
	}
	b, e := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if e != nil || len(b) > 4<<20 {
		return nil, errNSInvalid
	}
	return b, nil
}
func rotationFileSHA(file string) (string, error) {
	b, e := rotationReadBytes(file)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
func rotationEncoded(value any, newline bool) ([]byte, error) {
	b, e := json.Marshal(value)
	if newline {
		b = append(b, '\n')
	}
	return b, e
}
func (p lifecycleRotationPlan) targetFiles() map[string]string {
	return map[string]string{"gc": filepath.Join(p.Queue, ownedCleanupLedgerName), "purge": filepath.Join(p.Queue, ownerPurgeLedgerName), "binding": filepath.Join(p.Queue, "binding.json"), "budget": filepath.Join(p.State, "transfer-budget.json")}
}

// Hash metadata only, streaming each bounded record. Target files have their
// own before/after CAS. Completed rotation receipts are not mutable namespace
// proof; all original job/SDK/volume metadata remains included.
func rotationEvidence(state, queue, journal string) (string, error) {
	h := sha256.New()
	count := 0
	total := int64(0)
	for _, item := range []struct{ tag, dir string }{{"state", state}, {"queue", queue}, {"journal", journal}} {
		e := filepath.WalkDir(item.dir, func(file string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			rel, e := filepath.Rel(item.dir, file)
			if e != nil {
				return e
			}
			if d.Type()&os.ModeSymlink != 0 {
				return errNSInvalid
			}
			if d.IsDir() {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") {
				return nil
			}
			if item.tag == "state" && name != "tree.json" && name != "manifest.json" {
				return nil
			}
			if item.tag == "queue" && (name == ownedCleanupLedgerName || name == ownerPurgeLedgerName || name == "binding.json" || name == rotationActiveName || strings.HasPrefix(name, "policy-rotation-")) {
				return nil
			}
			st, e := d.Info()
			if e != nil {
				return e
			}
			if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() <= 0 || st.Size() > 4<<20 {
				return errNSInvalid
			}
			count++
			total += st.Size()
			if count > 20000 || total > 256<<20 {
				return chunkfs.ErrBudget
			}
			s, e := rotationFileSHA(file)
			if e != nil {
				return e
			}
			fmt.Fprintf(h, "%s\x00%s\x00%s\n", item.tag, filepath.ToSlash(rel), s)
			return nil
		})
		if e != nil {
			return "", e
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (q *completionQueue) checkPolicyRotationFenceLocked() error {
	var active completionGCFence
	e := completionRead(filepath.Join(q.dir, rotationActiveName), &active)
	if e == nil {
		if active.Version != 1 || !validGCSHA(active.PlanSHA256) {
			return errNSInvalid
		}
		return chunkfs.ErrPending
	}
	if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	entries, e := os.ReadDir(q.dir)
	if e != nil {
		return e
	}
	n := 0
	for _, f := range entries {
		if !strings.HasPrefix(f.Name(), "policy-rotation-tx-") {
			continue
		}
		sha := strings.TrimSuffix(strings.TrimPrefix(f.Name(), "policy-rotation-tx-"), ".json")
		if f.Name() != rotationTxName(sha) || !validGCSHA(sha) {
			return errNSInvalid
		}
		n++
		if n > 64 {
			return chunkfs.ErrBudget
		}
		var tx lifecycleRotationTx
		if e = completionRead(filepath.Join(q.dir, f.Name()), &tx); e != nil {
			return e
		}
		if tx.Version != 1 || tx.PlanSHA256 != sha || !tx.LimitsAuthorized || tx.Phase != "prepared" && tx.Phase != "complete" || tx.TransferMaximumBefore < 4096 || tx.TransferMaximumAfter < tx.TransferMaximumBefore || tx.TransferMaximumAfter > tx.TransferMaximumBefore && !tx.TransferIncreaseAuthorized {
			return errNSInvalid
		}
		if tx.Phase != "complete" {
			return chunkfs.ErrPending
		}
	}
	return nil
}

func withRotationLocks(ctx context.Context, state, queue, scope string, fn func(*completionQueue, *chunkfs.TransferLedger) error) error {
	return withNamespaceLedgerLocks(ctx, state, queue, scope, 0, fn)
}

// Acquires namespace, payload-ledger and queue ownership without a provider
// client. A zero file ceiling preserves the existing policy rotation mode.
func withNamespaceLedgerLocks(ctx context.Context, state, queue, scope string, maxFinal int64, fn func(*completionQueue, *chunkfs.TransferLedger) error) error {
	if privateDir(state) != nil || privateDir(queue) != nil || !filepath.IsAbs(state) || !filepath.IsAbs(queue) || containedPath(state, queue) || containedPath(queue, state) {
		return errNSInvalid
	}
	file := filepath.Join(state, ".tree-lock")
	st, e := os.Lstat(file)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return errNSInvalid
	}
	f, e := os.OpenFile(file, os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return errNSInvalid
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return chunkfs.ErrBusy
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	var disk rotationBudgetDisk
	if e = completionRead(filepath.Join(state, "transfer-budget.json"), &disk); e != nil {
		return e
	}
	if disk.Scope != scope {
		return errNSInvalid
	}
	if maxFinal == 0 {
		// Rotation preserves a previously reviewed large ceiling. It
		// cannot raise this ceiling without a separate ledger review.
		maxFinal = chunkfs.DefaultLiveObjectMax
		if disk.MaximumBytes > chunkfs.MaxLiveTransferBudget {
			maxFinal = chunkfs.MaxLivePublicationBytes
		}
	}
	b, e := chunkfs.OpenExistingTransferLedger(state, scope, disk.MaximumBytes, maxFinal)
	if e != nil {
		return e
	}
	defer b.Close()
	q, e := openCompletionQueue(queue)
	if e != nil {
		return e
	}
	return q.locked(ctx, func() error { return fn(q, b) })
}

func planLifecycleRotation(ctx context.Context, state, queue, journal string, nextGC completionCleanupPolicy, nextPurge completionOwnerPurgePolicy, nextMaximum int64) (lifecycleRotationPlan, error) {
	var p lifecycleRotationPlan
	if !nextGC.owned() || !nextGC.valid() || !nextPurge.valid() || privateDir(journal) != nil {
		return p, errNSInvalid
	}
	e := withRotationLocks(ctx, state, queue, nextGC.Owned.Scope, func(q *completionQueue, _ *chunkfs.TransferLedger) error {
		if e := q.checkPolicyRotationFenceLocked(); e != nil {
			return e
		}
		if e := q.checkGCFenceLocked(); e != nil {
			return e
		}
		if e := checkGCReviewJournal(ctx, nextGC.Owned.Scope, journal); e != nil {
			return e
		}
		var tree nsDisk
		if e := completionRead(filepath.Join(state, "tree.json"), &tree); e != nil {
			return e
		}
		if !validCompletionDisk(tree) || tree.Scope != nextGC.Owned.Scope || tree.Backend != "sberdisk" || tree.CompletionQueue != queue || tree.CompletionQueueID != nextGC.Owned.QueueID {
			return errNSCompletionRequired
		}
		g, e := q.readOwnedLedgerLocked()
		if e != nil {
			return e
		}
		pg, e := q.readOwnerPurgeLedgerLocked()
		if e != nil {
			return e
		}
		var binding completionBinding
		if e = completionRead(filepath.Join(queue, "binding.json"), &binding); e != nil {
			return e
		}
		var budget rotationBudgetDisk
		if e = completionRead(filepath.Join(state, "transfer-budget.json"), &budget); e != nil {
			return e
		}
		gcs, e := q.gcReceiptsLocked()
		if e != nil {
			return e
		}
		pts, e := q.purgeReceiptsLocked()
		if e != nil {
			return e
		}
		covered := map[string]completionGCObject{}
		for _, pt := range pts {
			if pt.Phase != "complete" {
				return chunkfs.ErrPending
			}
			for _, s := range pt.Plan.Sources {
				covered[s.Key] = s
			}
		}
		for i, a := range g.Admissions {
			found := false
			for _, gc := range gcs {
				if cleanupSameTargets(a.Plan, gc.Plan) && gc.OwnedPolicySHA256 == g.policyForAdmission(i) {
					if _, e = q.ownerPurgeGCInputLocked(gc.PlanSHA256, gc.OwnedPolicySHA256); e != nil {
						return e
					}
					found = true
					if policySHA(nextGC) != g.PolicySHA256 {
						for _, s := range gc.sources() {
							if covered[s.Key] != s {
								return chunkfs.ErrPending
							}
						}
					}
				}
			}
			if !found {
				return chunkfs.ErrPending
			}
		}
		for i, a := range pg.Admissions {
			found := false
			for _, pt := range pts {
				if pt.Scoped != nil && pt.Scoped.PolicySHA256 == pg.policyForAdmission(i) && pt.Scoped.GCPlanSHA256 == a.GCPlanSHA256 && sameOwnerPurgeTargets(pt.Plan, a.Plan) {
					found = true
				}
			}
			if !found {
				return chunkfs.ErrPending
			}
		}
		p = lifecycleRotationPlan{Version: 1, State: state, Queue: queue, Journal: journal, Scope: tree.Scope, QueueID: tree.CompletionQueueID, GCBefore: g, PurgeBefore: pg, BindingBefore: binding, BudgetBefore: budget, NextGC: nextGC, NextPurge: nextPurge, NextTransferMaximum: nextMaximum, BeforeSHA256: map[string]string{}}
		for kind, file := range p.targetFiles() {
			s, e := rotationFileSHA(file)
			if e != nil {
				return e
			}
			p.BeforeSHA256[kind] = s
		}
		p.EvidenceSHA256, e = rotationEvidence(state, queue, journal)
		if e != nil {
			return e
		}
		if !p.valid() {
			return errNSInvalid
		}
		_, _, _, _, e = p.after()
		return e
	})
	return p, e
}

func (p lifecycleRotationPlan) afterBytes() (map[string][]byte, error) {
	g, pg, b, budget, e := p.after()
	if e != nil {
		return nil, e
	}
	out := map[string][]byte{}
	for _, v := range []struct {
		k       string
		value   any
		newline bool
	}{{"gc", g, true}, {"purge", pg, true}, {"binding", b, true}, {"budget", budget, false}} {
		out[v.k], e = rotationEncoded(v.value, v.newline)
		if e != nil || len(out[v.k]) > 4<<20 {
			return nil, chunkfs.ErrBudget
		}
	}
	return out, nil
}
func readLifecycleRotationPlan(file, sha string) (lifecycleRotationPlan, error) {
	var p lifecycleRotationPlan
	if !validGCSHA(sha) {
		return p, errNSInvalid
	}
	if e := completionRead(file, &p); e != nil {
		return p, e
	}
	raw, e := rotationReadBytes(file)
	h := sha256.Sum256(raw)
	s, se := rotationPlanSHA(p)
	if e != nil || se != nil || s != sha || hex.EncodeToString(h[:]) != sha || !p.valid() {
		return lifecycleRotationPlan{}, errNSInvalid
	}
	return p, nil
}

// Local roll-forward only. hook is test-only and never accepts cloud methods.
// Every target must be exactly its reviewed old or deterministic new bytes;
// unexpected state stays fenced, never overwritten or rolled back.
func applyLifecycleRotation(ctx context.Context, p lifecycleRotationPlan, sha string, approveLimits, approveTransfer, recoverOnly bool, hook func(string) error) error {
	raw, re := rotationPlanBytes(p)
	if re != nil || len(raw) > 4<<20 {
		return chunkfs.ErrBudget
	}
	s, e := rotationPlanSHA(p)
	if e != nil || s != sha || !p.valid() {
		return errNSInvalid
	}
	after, e := p.afterBytes()
	if e != nil {
		return e
	}
	return withRotationLocks(ctx, p.State, p.Queue, p.Scope, func(q *completionQueue, b *chunkfs.TransferLedger) error {
		var tx lifecycleRotationTx
		e := completionRead(filepath.Join(q.dir, rotationTxName(sha)), &tx)
		if errors.Is(e, os.ErrNotExist) {
			if recoverOnly || !approveLimits || p.NextTransferMaximum > p.BudgetBefore.MaximumBytes && !approveTransfer {
				return errNSInvalid
			}
			if e = q.checkPolicyRotationFenceLocked(); e != nil {
				return e
			}
			if e = q.checkGCFenceLocked(); e != nil {
				return e
			}
			if e = checkGCReviewJournal(ctx, p.Scope, p.Journal); e != nil {
				return e
			}
			for kind, file := range p.targetFiles() {
				current, e := rotationFileSHA(file)
				if e != nil {
					return e
				}
				if current != p.BeforeSHA256[kind] {
					return chunkfs.ErrBusy
				}
			}
			current, e := rotationEvidence(p.State, p.Queue, p.Journal)
			if e != nil {
				return e
			}
			if current != p.EvidenceSHA256 {
				return chunkfs.ErrBusy
			}
			// Keep the reviewed plan durably before making its small tx active.
			var saved lifecycleRotationPlan
			e = completionRead(filepath.Join(q.dir, rotationPlanName(sha)), &saved)
			if errors.Is(e, os.ErrNotExist) {
				if e = q.save(rotationPlanName(sha), p, true); e != nil {
					return e
				}
			} else if e != nil || !reflect.DeepEqual(saved, p) {
				return errNSInvalid
			}
			tx = lifecycleRotationTx{Version: 1, PlanSHA256: sha, Phase: "prepared", LimitsAuthorized: true, TransferIncreaseAuthorized: approveTransfer, TransferMaximumBefore: p.BudgetBefore.MaximumBytes, TransferMaximumAfter: p.NextTransferMaximum}
			if e = q.save(rotationTxName(sha), tx, true); e != nil {
				return e
			}
		} else if e != nil {
			return e
		}
		if tx.Version != 1 || tx.PlanSHA256 != sha || !tx.LimitsAuthorized || tx.TransferMaximumBefore != p.BudgetBefore.MaximumBytes || tx.TransferMaximumAfter != p.NextTransferMaximum || p.NextTransferMaximum > p.BudgetBefore.MaximumBytes && !tx.TransferIncreaseAuthorized || tx.Phase != "prepared" && tx.Phase != "complete" {
			return errNSInvalid
		}
		var saved lifecycleRotationPlan
		if e = completionRead(filepath.Join(q.dir, rotationPlanName(sha)), &saved); e != nil || !reflect.DeepEqual(saved, p) {
			return errNSInvalid
		}
		var active completionGCFence
		ae := completionRead(filepath.Join(q.dir, rotationActiveName), &active)
		if ae == nil && (active.Version != 1 || active.PlanSHA256 != sha) {
			return chunkfs.ErrPending
		}
		if ae != nil && !errors.Is(ae, os.ErrNotExist) {
			return ae
		}
		if tx.Phase == "complete" && errors.Is(ae, os.ErrNotExist) {
			g, e := q.readOwnedLedgerLocked()
			if e != nil {
				return e
			}
			pg, e := q.readOwnerPurgeLedgerLocked()
			if e != nil {
				return e
			}
			_, known := pg.policy(ownerPolicySHA(p.NextPurge))
			stats := b.Stats()
			if !g.hasPolicy(policySHA(p.NextGC)) || !known || stats.MaximumBytes < p.NextTransferMaximum || stats.ReservedBytes < p.BudgetBefore.ReservedBytes || stats.AttemptedOps < p.BudgetBefore.AttemptedOps {
				return errNSInvalid
			}
			return nil
		}
		current, e := rotationEvidence(p.State, p.Queue, p.Journal)
		if e != nil {
			return e
		}
		if current != p.EvidenceSHA256 {
			return chunkfs.ErrBusy
		}
		for kind, file := range p.targetFiles() {
			s, e := rotationFileSHA(file)
			if e != nil {
				return e
			}
			h := sha256.Sum256(after[kind])
			if s != p.BeforeSHA256[kind] && s != hex.EncodeToString(h[:]) {
				return chunkfs.ErrPending
			}
		}
		if errors.Is(ae, os.ErrNotExist) {
			if e = q.save(rotationActiveName, completionGCFence{1, sha}, true); e != nil {
				return e
			}
		}
		if hook != nil {
			if e = hook("intent"); e != nil {
				return e
			}
		}
		// Fence old strict owners first, then change only approved metadata.
		for _, kind := range []string{"binding", "gc", "purge", "budget"} {
			if e = ctx.Err(); e != nil {
				return e
			}
			file := p.targetFiles()[kind]
			s, e := rotationFileSHA(file)
			if e != nil {
				return e
			}
			h := sha256.Sum256(after[kind])
			if s == hex.EncodeToString(h[:]) {
				continue
			}
			if s != p.BeforeSHA256[kind] {
				return chunkfs.ErrPending
			}
			if kind == "budget" {
				e = b.IncreaseLimit(ctx, s, p.NextTransferMaximum)
			} else {
				var value any
				switch kind {
				case "binding":
					_, _, value, _, e = p.after()
				case "gc":
					value, _, _, _, e = p.after()
				case "purge":
					_, value, _, _, e = p.after()
				}
				if e == nil {
					e = q.save(filepath.Base(file), value, false)
				}
			}
			if e != nil {
				return e
			}
			if hook != nil {
				if e = hook(kind); e != nil {
					return e
				}
			}
		}
		if e = q.checkOwnedLedgerLocked(); e != nil {
			return e
		}
		if e = q.checkOwnerPurgeLedgerLocked(); e != nil {
			return e
		}
		if e = q.checkSourceGCFenceLocked(); e != nil {
			return e
		}
		if e = q.checkPurgeFenceLocked(); e != nil {
			return e
		}
		current, e = rotationEvidence(p.State, p.Queue, p.Journal)
		if e != nil {
			return e
		}
		if current != p.EvidenceSHA256 {
			return chunkfs.ErrBusy
		}
		if tx.Phase != "complete" {
			tx.Phase = "complete"
			if e = q.save(rotationTxName(sha), tx, false); e != nil {
				return e
			}
		}
		if hook != nil {
			if e = hook("complete"); e != nil {
				return e
			}
		}
		if e = os.Remove(filepath.Join(q.dir, rotationActiveName)); e != nil {
			return e
		}
		return syncCompletionDir(q.dir)
	})
}

func writeLifecycleRotationPlan(file string, p lifecycleRotationPlan) (string, error) {
	if !p.valid() || !filepath.IsAbs(file) || privateDir(filepath.Dir(file)) != nil || containedPath(file, p.State) || containedPath(file, p.Queue) || containedPath(file, p.Journal) {
		return "", errNSInvalid
	}
	raw, e := rotationPlanBytes(p)
	if e != nil || len(raw) > 4<<20 {
		return "", chunkfs.ErrBudget
	}
	return writePrivateRotationPlan(file, raw)
}

func writePrivateRotationPlan(file string, raw []byte) (string, error) {
	f, e := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return "", e
	}
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	closed := f.Close()
	if e != nil || closed != nil {
		return "", errors.Join(e, closed)
	}
	if e = syncCompletionDir(filepath.Dir(file)); e != nil {
		return "", e
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:]), nil
}

func runLifecycleRotationCLI(ctx context.Context, action, state, queue, journal, gcFile, gcSHA, pgFile, pgSHA string, maximum int64, output, file, sha string, approveLimits, approveTransfer bool) error {
	if action == "plan-lifecycle-rotation" {
		if file != "" || sha != "" || approveLimits || approveTransfer || !filepath.IsAbs(output) {
			return errNSInvalid
		}
		g, e := readCleanupPolicy(gcFile, gcSHA)
		if e != nil {
			return e
		}
		pg, e := readOwnerPurgePolicy(pgFile, pgSHA)
		if e != nil {
			return e
		}
		p, e := planLifecycleRotation(ctx, state, queue, journal, g, pg, maximum)
		if e != nil {
			return e
		}
		h, e := writeLifecycleRotationPlan(output, p)
		if e != nil {
			return e
		}
		fmt.Printf("CHUNKFS_LIFECYCLE_ROTATION_READONLY_PLAN_PASS plan_sha256=%s gc_total_jobs=%d purge_total_jobs=%d transfer_from=%d transfer_to=%d reserved=%d attempts=%d no_cloud=true\n", h, g.Owned.MaxJobs, pg.Owned.MaxJobs, p.BudgetBefore.MaximumBytes, maximum, p.BudgetBefore.ReservedBytes, p.BudgetBefore.AttemptedOps)
		return nil
	}
	if output != "" || gcFile != "" || gcSHA != "" || pgFile != "" || pgSHA != "" || !filepath.IsAbs(file) || !validGCSHA(sha) || action != "apply-lifecycle-rotation" && action != "recover-lifecycle-rotation" {
		return errNSInvalid
	}
	if action == "recover-lifecycle-rotation" && (approveLimits || approveTransfer) {
		return errNSInvalid
	}
	p, e := readLifecycleRotationPlan(file, sha)
	if e != nil {
		return e
	}
	if p.State != state || p.Queue != queue || p.Journal != journal {
		return errNSInvalid
	}
	if e = applyLifecycleRotation(ctx, p, sha, approveLimits, approveTransfer, action == "recover-lifecycle-rotation", nil); e != nil {
		return e
	}
	fmt.Printf("CHUNKFS_LIFECYCLE_ROTATION_LOCAL_COMMIT no_spend_reset=true transfer_maximum=%d no_cloud=true\n", p.NextTransferMaximum)
	return nil
}
