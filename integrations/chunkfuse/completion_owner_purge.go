//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync/atomic"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// Independent permanent-deletion authority; never inferred from soft-delete
// permission. The GC policy and both lifetime ledgers remain immutable.
type completionOwnerPurgePolicy struct {
	Version              int
	Mode, GCPolicySHA256 string
	Owned                completionCleanupOwnedPolicy
}

func (p completionOwnerPurgePolicy) valid() bool {
	if !validGCSHA(p.GCPolicySHA256) {
		return false
	}
	return p.Version == 1 && p.Mode == "owned-scoped-purge" && p.Owned.valid() ||
		p.largeOwned() && p.Owned.validWithSourceCeiling(largeOwnedCleanupSourceBytes)
}
func (p completionOwnerPurgePolicy) largeOwned() bool {
	return p.Version == 2 && p.Mode == "owned-scoped-purge-large"
}
func (p completionOwnerPurgePolicy) attemptTimeout() time.Duration {
	if p.largeOwned() {
		return largeOwnedCleanupPassTimeout
	}
	return 10 * time.Minute
}
func ownerPurgePolicyBytes(p completionOwnerPurgePolicy) ([]byte, error) {
	b, e := json.MarshalIndent(p, "", "  ")
	return append(b, '\n'), e
}
func readOwnerPurgePolicy(file, sha string) (completionOwnerPurgePolicy, error) {
	var p completionOwnerPurgePolicy
	if !validGCSHA(sha) {
		return p, errNSInvalid
	}
	if e := completionRead(file, &p); e != nil {
		return p, e
	}
	f, e := os.Open(file)
	if e != nil {
		return p, e
	}
	b, e := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	c := f.Close()
	canonical, ce := ownerPurgePolicyBytes(p)
	h, ch := sha256.Sum256(b), sha256.Sum256(canonical)
	if e != nil || c != nil || ce != nil || len(b) > 4<<20 || h != ch || hex.EncodeToString(h[:]) != sha || !p.valid() {
		return completionOwnerPurgePolicy{}, errNSInvalid
	}
	return p, nil
}

type completionOwnerPurgeConfig struct {
	Policy          completionOwnerPurgePolicy
	SHA256, Journal string
	ResumeRecovered bool
}
type ownerPurgeScope struct {
	Version                    int
	GCPlanSHA256, PolicySHA256 string
}

func (s ownerPurgeScope) valid() bool {
	return s.Version == 1 && validGCSHA(s.GCPlanSHA256) && validGCSHA(s.PolicySHA256)
}

type ownerPurgeAdmission struct {
	GCPlanSHA256, ReviewSHA256 string
	Plan                       completionPurgePlan
}
type ownerPurgeLedger struct {
	Version      int
	PolicySHA256 string
	Policy       completionOwnerPurgePolicy
	Admissions   []ownerPurgeAdmission
	History      []purgePolicyRevision `json:",omitempty"`
}

const ownerPurgeLedgerName = "owner-purge-policy.json"

var errOwnerPurgeLimit = errors.New("owner purge cumulative limit reached")
var errOwnerPurgeHistorical = errors.New("source already handled outside owner purge policy")

func sameOwnerPurgeTargets(a, b completionPurgePlan) bool {
	return a.Backend == b.Backend && a.Scope == b.Scope && a.State == b.State && a.Queue == b.Queue && a.QueueID == b.QueueID && a.SourceObjects == b.SourceObjects && a.SourceBytes == b.SourceBytes && a.FinalBytes == b.FinalBytes && reflect.DeepEqual(a.Sources, b.Sources) && len(a.Contexts) == 1 && len(b.Contexts) == 1 && a.Contexts[0].PublicationProtocol == b.Contexts[0].PublicationProtocol && a.Contexts[0].PublicationPrefix == b.Contexts[0].PublicationPrefix && a.Contexts[0].InfoHash == b.Contexts[0].InfoHash && reflect.DeepEqual(a.Contexts[0].Files, b.Contexts[0].Files)
}
func (l ownerPurgeLedger) valid() bool {
	if !l.historyValid() || !l.Policy.valid() {
		return false
	}
	b, e := ownerPurgePolicyBytes(l.Policy)
	h := sha256.Sum256(b)
	if e != nil || hex.EncodeToString(h[:]) != l.PolicySHA256 {
		return false
	}
	o := l.Policy.Owned
	if len(l.Admissions) > o.MaxJobs {
		return false
	}
	jobs, keys, ids := map[string]bool{}, map[string]bool{}, map[int64]bool{}
	count, total := 0, int64(0)
	for _, a := range l.Admissions {
		p := a.Plan
		sha, e := purgePlanSHA(p)
		if e != nil || sha != a.ReviewSHA256 || !validGCSHA(a.GCPlanSHA256) || !p.valid() || len(p.Contexts) != 1 || p.State != o.State || p.Queue != o.Queue || p.Scope != o.Scope || p.QueueID != o.QueueID || jobs[p.Contexts[0].InfoHash] {
			return false
		}
		jobs[p.Contexts[0].InfoHash] = true
		for _, s := range p.Sources {
			if keys[s.Key] || ids[s.Identity.ID] {
				return false
			}
			keys[s.Key], ids[s.Identity.ID] = true, true
		}
		count += p.SourceObjects
		total += p.SourceBytes
		if count > o.MaxSourceObjects || total > o.MaxSourceBytes {
			return false
		}
	}
	return true
}
func (q *completionQueue) readOwnerPurgeLedgerLocked() (ownerPurgeLedger, error) {
	var l ownerPurgeLedger
	if e := completionRead(filepath.Join(q.dir, ownerPurgeLedgerName), &l); e != nil {
		return l, e
	}
	if !l.valid() || l.Policy.Owned.Queue != q.dir {
		return ownerPurgeLedger{}, errNSInvalid
	}
	return l, nil
}
func (l ownerPurgeLedger) capacity(gc completionGCTx) error {
	jobs, objects, bytes := len(l.Admissions)+1, gc.Plan.SourceObjects, gc.Plan.SourceBytes
	for _, a := range l.Admissions {
		if a.GCPlanSHA256 == gc.PlanSHA256 {
			return nil
		}
		objects += a.Plan.SourceObjects
		bytes += a.Plan.SourceBytes
	}
	if jobs > l.Policy.Owned.MaxJobs || objects > l.Policy.Owned.MaxSourceObjects || bytes > l.Policy.Owned.MaxSourceBytes {
		return errOwnerPurgeLimit
	}
	return nil
}

func (q *completionQueue) validateOwnerPurgeBindingLocked(b completionBinding) (bool, error) {
	if b.OwnedPurgeProtocol < 0 || b.OwnedPurgeProtocol > 2 || b.PurgeProtocol < 0 || b.PurgeProtocol > 2 || b.PurgeProtocol == 2 && b.OwnedPurgeProtocol < 1 {
		return false, errNSInvalid
	}
	l, e := q.readOwnerPurgeLedgerLocked()
	if errors.Is(e, os.ErrNotExist) && b.OwnedPurgeProtocol == 0 && b.PurgeProtocol < 2 {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if b.PurgeProtocol == 2 && b.OwnedPurgeProtocol != l.Version {
		return false, errNSInvalid
	}
	g, e := q.readOwnedLedgerLocked()
	if e != nil {
		return false, e
	}
	o := l.Policy.Owned
	id, e := q.identityLocked(false)
	if e != nil || b.Backend != "sberdisk" || b.State != o.State || b.Scope != o.Scope || o.QueueID != id || g.PolicySHA256 != l.Policy.GCPolicySHA256 || g.Policy.Owned.State != o.State || g.Policy.Owned.Scope != o.Scope || g.Policy.Owned.QueueID != o.QueueID {
		return false, errNSCompletionRequired
	}
	txs, e := q.purgeReceiptsLocked()
	if e != nil {
		return false, e
	}
	for _, tx := range txs {
		if tx.Scoped == nil {
			continue
		}
		if _, ok := l.policy(tx.Scoped.PolicySHA256); !ok {
			return false, errNSInvalid
		}
		found := false
		for i, a := range l.Admissions {
			if a.GCPlanSHA256 == tx.Scoped.GCPlanSHA256 && sameOwnerPurgeTargets(a.Plan, tx.Plan) && l.policyForAdmission(i) == tx.Scoped.PolicySHA256 {
				found = true
				break
			}
		}
		if !found {
			return false, errNSInvalid
		}
	}
	return b.PurgeProtocol < 2 || b.OwnedPurgeProtocol == 0, nil
}
func (q *completionQueue) checkOwnerPurgeLedgerLocked() error {
	var b completionBinding
	e := completionRead(filepath.Join(q.dir, "binding.json"), &b)
	if errors.Is(e, os.ErrNotExist) {
		if _, e = os.Lstat(filepath.Join(q.dir, ownerPurgeLedgerName)); errors.Is(e, os.ErrNotExist) {
			return nil
		}
		return errNSCompletionRequired
	}
	if e != nil {
		return e
	}
	_, e = q.validateOwnerPurgeBindingLocked(b)
	return e
}

// Queue flock held. Only a completed, dynamically owned GC with its original
// durable completion result can authorize one whole-job purge candidate.
func (q *completionQueue) ownerPurgeGCInputLocked(sha, gcPolicy string) (completionGCTx, error) {
	gc, e := q.readGCTx(sha)
	if e != nil {
		return gc, e
	}
	if gc.Phase != "complete" || gc.Scoped == nil || gc.OwnedPolicySHA256 != gcPolicy {
		return gc, chunkfs.ErrPending
	}
	l, e := q.readOwnedLedgerLocked()
	if e != nil {
		return gc, e
	}
	if !l.hasPolicy(gcPolicy) {
		return gc, errNSInvalid
	}
	var admitted *ownedCleanupAdmission
	for i, a := range l.Admissions {
		if cleanupSameTargets(a.Plan, gc.Plan) && l.policyForAdmission(i) == gcPolicy {
			copy := a
			admitted = &copy
		}
	}
	if admitted == nil {
		return gc, errNSInvalid
	}
	var result completionCleanupResult
	if e = completionRead(filepath.Join(q.dir, cleanupResultName(gc.Plan.InfoHash)), &result); e != nil {
		return gc, e
	}
	if result.Version != 1 || result.Phase != "soft-delete-complete" || result.PolicySHA256 != gcPolicy || result.EventSHA256 != admitted.EventSHA256 || result.GCPlanSHA256 != gc.PlanSHA256 {
		return gc, errNSInvalid
	}
	return gc, nil
}
func (q *completionQueue) validateOwnerPurgeScopeLocked(tx *completionPurgeTx) error {
	if tx.Scoped == nil || !tx.Scoped.valid() || len(tx.Plan.Contexts) != 1 {
		return errNSInvalid
	}
	l, e := q.readOwnerPurgeLedgerLocked()
	if e != nil {
		return e
	}
	policy, ok := l.policy(tx.Scoped.PolicySHA256)
	if !ok {
		return errNSInvalid
	}
	gc, e := q.ownerPurgeGCInputLocked(tx.Scoped.GCPlanSHA256, policy.GCPolicySHA256)
	if e != nil {
		return e
	}
	found := false
	for i, a := range l.Admissions {
		if a.GCPlanSHA256 == gc.PlanSHA256 && sameOwnerPurgeTargets(a.Plan, tx.Plan) && l.policyForAdmission(i) == tx.Scoped.PolicySHA256 {
			found = true
			break
		}
	}
	if !found {
		return errNSInvalid
	}
	if gc.Plan.InfoHash != tx.Plan.Contexts[0].InfoHash || gc.Plan.SourceObjects != tx.Plan.SourceObjects || gc.Plan.SourceBytes != tx.Plan.SourceBytes {
		return errNSInvalid
	}
	sources := gc.sources()
	for _, s := range tx.Plan.Sources {
		if sources[s.Key] != s {
			return errNSInvalid
		}
	}
	files := append([]completionGCFile(nil), gc.Plan.Files...)
	for i := range files {
		files[i].Sources = nil
	}
	if !reflect.DeepEqual(files, tx.Plan.Contexts[0].Files) {
		return errNSInvalid
	}
	return q.validateGCScopeLocked(&gc)
}
func (q *completionQueue) checkOwnerPurgeProducerFenceLocked(m completionTorrent) error {
	if e := q.checkOwnerPurgeLedgerLocked(); e != nil {
		return e
	}
	all, e := q.purgeReceiptsLocked()
	if e != nil {
		return e
	}
	var active *completionPurgeTx
	for _, tx := range all {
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
		return q.checkPurgeFenceLocked()
	}
	var fence completionGCFence
	if e = completionRead(filepath.Join(q.dir, "purge-active.json"), &fence); e != nil || fence.Version != 1 || fence.PlanSHA256 != active.PlanSHA256 {
		return chunkfs.ErrBusy
	}
	if e = q.validateOwnerPurgeScopeLocked(active); e != nil {
		return e
	}
	for _, candidate := range m.Files {
		for _, f := range active.Plan.Contexts[0].Files {
			if gcPathsOverlap(candidate.File, f.File) {
				return chunkfs.ErrBusy
			}
		}
	}
	return nil
}
func validateOwnerPurgeProgressAdmitted(ctx context.Context, n *namespace, q *completionQueue, tx *completionPurgeTx, journal string) error {
	var gc completionGCTx
	e := q.locked(ctx, func() error {
		if e := q.checkOwnerPurgeLedgerLocked(); e != nil {
			return e
		}
		if e := q.validateOwnerPurgeScopeLocked(tx); e != nil {
			return e
		}
		var e error
		gc, e = q.readGCTx(tx.Scoped.GCPlanSHA256)
		return e
	})
	if e != nil {
		return e
	}
	if _, e = validateGCProgress(ctx, n, q, &gc); e != nil {
		return e
	}
	return verifyOwnedGCOrigins(gc, journal)
}

type completionOwnerPurgeWorker struct {
	cfg       completionOwnerPurgeConfig
	proof     chunkfs.Store
	done      map[string]bool
	stopped   atomic.Bool
	completed atomic.Int32
	reviews   map[string]cleanupReviewRetry
}

func (w *completionOwnerPurgeWorker) prepare(ctx context.Context, n *namespace, q *completionQueue) error {
	p := w.cfg.Policy
	if !p.valid() {
		return errNSInvalid
	}
	canonical, e := ownerPurgePolicyBytes(p)
	h := sha256.Sum256(canonical)
	if e != nil || hex.EncodeToString(h[:]) != w.cfg.SHA256 {
		return errNSInvalid
	}
	o := p.Owned
	if n.backend != "sberdisk" || n.dir != o.State || n.scope != o.Scope || n.completionQueueID != o.QueueID || q.dir != o.Queue {
		return errNSCompletionRequired
	}
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
	if e = n.completionGuard(); e != nil {
		return e
	}
	return q.locked(ctx, func() error {
		g, e := q.readOwnedLedgerLocked()
		if e != nil {
			return e
		}
		if g.PolicySHA256 != p.GCPolicySHA256 {
			return errNSInvalid
		}
		var b completionBinding
		if e = completionRead(filepath.Join(q.dir, "binding.json"), &b); e != nil {
			return e
		}
		l, e := q.readOwnerPurgeLedgerLocked()
		if errors.Is(e, os.ErrNotExist) && b.OwnedPurgeProtocol == 0 && b.PurgeProtocol < 2 {
			l = ownerPurgeLedger{Version: 1, PolicySHA256: w.cfg.SHA256, Policy: p}
			if e = q.save(ownerPurgeLedgerName, l, true); e != nil {
				return e
			}
		} else if e != nil {
			return e
		}
		if l.PolicySHA256 != w.cfg.SHA256 || !reflect.DeepEqual(l.Policy, p) {
			return errNSInvalid
		}
		if _, e = q.validateOwnerPurgeBindingLocked(b); e != nil {
			return e
		}
		if b.PurgeProtocol < 2 || b.OwnedPurgeProtocol == 0 {
			b.PurgeProtocol = 2
			b.OwnedPurgeProtocol = 1
			return q.save("binding.json", b, false)
		}
		return nil
	})
}

// Detached final proof permits unrelated writers during initial preflight.
// Admission still revalidates all local snapshots before reserving any effect.
func (w *completionOwnerPurgeWorker) plan(ctx context.Context, n *namespace, q *completionQueue, gc completionGCTx) (completionPurgePlan, error) {
	check := func(c context.Context) error { return checkGCReviewJournal(c, n.scope, w.cfg.Journal) }
	n.ioMu.Lock()
	c, e := captureCompletionGCAdmitted(ctx, n, q, gc.Plan.InfoHash, check, q.gcFence, false)
	n.ioMu.Unlock()
	if e != nil {
		return completionPurgePlan{}, e
	}
	if c.SourceObjects != 0 {
		return completionPurgePlan{}, chunkfs.ErrPending
	}
	if e = verifyOwnedGCOrigins(gc, w.cfg.Journal); e != nil {
		return completionPurgePlan{}, e
	}
	gcs, gsha, hsha, purged, e := q.purgeInputs(ctx, "")
	if e != nil {
		return completionPurgePlan{}, e
	}
	found := false
	for _, x := range gcs {
		if x.PlanSHA256 == gc.PlanSHA256 && reflect.DeepEqual(x, gc) {
			found = true
		}
	}
	if !found {
		return completionPurgePlan{}, errNSInvalid
	}
	p := completionPurgePlan{Version: 1, DryRun: true, RequiresFreshReview: true, CreatedAt: time.Now().UTC(), Backend: n.backend, State: n.dir, Queue: q.dir, Scope: n.scope, QueueID: n.completionQueueID, GCReceiptsSHA256: gsha, PurgeHistorySHA256: hsha}
	for _, f := range gc.Plan.Files {
		p.Sources = append(p.Sources, f.Sources...)
	}
	for _, s := range p.Sources {
		if _, ok := purged[s.Key]; ok {
			return completionPurgePlan{}, errOwnerPurgeHistorical
		}
		p.SourceBytes += s.Identity.Size
	}
	sortPurgeSources(p.Sources)
	p.SourceObjects = len(p.Sources)
	p.FinalBytes = c.FinalBytes
	if w.cfg.Policy.largeOwned() {
		logLargePurgePhase("planning", p)
	}
	if e = proveCompletionGCObjects(ctx, &c, w.proof, 1); e != nil {
		return completionPurgePlan{}, e
	}
	p.Contexts = []completionGCPlan{c}
	store, ok := w.proof.(chunkfs.OwnedPurgeStore)
	if !ok {
		return completionPurgePlan{}, chunkfs.ErrInvalid
	}
	p.Quota, e = store.ReadQuota(ctx)
	if e != nil {
		return completionPurgePlan{}, e
	}
	states, e := collectPurgeStates(ctx, p, store, w.cfg.Journal, 1, nil)
	if e != nil {
		return completionPurgePlan{}, e
	}
	for _, s := range states {
		if !chunkfs.UntouchedOwnedPurge(s) {
			return completionPurgePlan{}, chunkfs.ErrPending
		}
	}
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
	if e = validateCompletionGCObservationAdmitted(ctx, n, q, c, check, q.gcFence); e != nil {
		return completionPurgePlan{}, e
	}
	_, ga, ha, _, e := q.purgeInputs(ctx, "")
	if e != nil {
		return completionPurgePlan{}, e
	}
	if ga != gsha || ha != hsha {
		return completionPurgePlan{}, errCleanupReviewChanged
	}
	if !p.valid() {
		return completionPurgePlan{}, errNSInvalid
	}
	return p, nil
}

func (w *completionOwnerPurgeWorker) reserve(ctx context.Context, q *completionQueue, gc completionGCTx, p completionPurgePlan) error {
	return q.locked(ctx, func() error {
		l, e := q.readOwnerPurgeLedgerLocked()
		if e != nil {
			return e
		}
		if l.PolicySHA256 != w.cfg.SHA256 {
			return errNSInvalid
		}
		for _, a := range l.Admissions {
			if a.GCPlanSHA256 == gc.PlanSHA256 {
				if !sameOwnerPurgeTargets(a.Plan, p) {
					return errNSInvalid
				}
				return nil
			}
		}
		if e = l.capacity(gc); e != nil {
			return e
		}
		sha, e := purgePlanSHA(p)
		if e != nil {
			return e
		}
		l.Admissions = append(l.Admissions, ownerPurgeAdmission{GCPlanSHA256: gc.PlanSHA256, ReviewSHA256: sha, Plan: p})
		b, e := json.Marshal(l)
		if e != nil || len(b)+1 > 4<<20 {
			return chunkfs.ErrBudget
		}
		if !l.valid() {
			return errNSInvalid
		}
		return q.save(ownerPurgeLedgerName, l, false)
	})
}
func (w *completionOwnerPurgeWorker) process(parent context.Context, n *namespace, q *completionQueue, gc completionGCTx, resume bool) error {
	timeout := w.cfg.Policy.attemptTimeout()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var prior *completionPurgeTx
	if e := q.locked(ctx, func() error {
		all, e := q.purgeReceiptsLocked()
		if e != nil {
			return e
		}
		for _, tx := range all {
			if tx.Scoped != nil && tx.Scoped.GCPlanSHA256 == gc.PlanSHA256 {
				if prior != nil || tx.Scoped.PolicySHA256 != w.cfg.SHA256 && tx.Phase != "complete" {
					return errNSInvalid
				}
				copy := tx
				prior = &copy
			}
		}
		return nil
	}); e != nil {
		return e
	}
	var p completionPurgePlan
	var e error
	if prior != nil {
		if prior.Phase != "complete" && (!resume || !ownerPurgeRecovered(*prior)) {
			return chunkfs.ErrPending
		}
		p = prior.Plan
	} else {
		p, e = w.plan(ctx, n, q, gc)
		if e != nil {
			return e
		}
	}
	n.ioMu.Lock()
	locked := true
	defer func() {
		if locked {
			n.ioMu.Unlock()
		}
	}()
	check := func(c context.Context) error { return checkGCReviewJournal(c, n.scope, w.cfg.Journal) }
	if prior == nil {
		if e = validateCompletionGCObservationAdmitted(ctx, n, q, p.Contexts[0], check, q.gcFence); e != nil {
			return e
		}
		if e = w.reserve(ctx, q, gc, p); e != nil {
			return e
		}
	}
	sha, e := purgePlanSHA(p)
	if e != nil {
		return e
	}
	hooks := &ownerPurgeHooks{Scope: &ownerPurgeScope{1, gc.PlanSHA256, w.cfg.SHA256}, AdmissionHeld: func() bool { return locked }, Review: func(c context.Context) (completionPurgePlan, error) {
		return p, validateCompletionGCObservationAdmitted(c, n, q, p.Contexts[0], check, q.gcFence)
	}, Admitted: func() error { n.ioMu.Unlock(); locked = false; return nil }}
	if w.cfg.Policy.largeOwned() {
		hooks.Window = &cleanupPhaseWindow{parent: parent, timeout: timeout}
	}
	e = executeCompletionPurgeMode(ctx, n, q, p, sha, w.cfg.Journal, w.proof, resume, false, hooks, 0)
	if e != nil && errors.Is(e, chunkfs.ErrBusy) {
		if _, te := q.readPurgeTx(sha); errors.Is(te, os.ErrNotExist) {
			return errCleanupReviewChanged
		}
	}
	return e
}
func ownerPurgeRecovered(tx completionPurgeTx) bool {
	if tx.Phase != "recovered" || !tx.valid() {
		return false
	}
	for _, s := range tx.Attempts {
		if s != "confirmed" && s != "retained" {
			return false
		}
	}
	return true
}
func ownerPurgeResultCounts(ctx context.Context, q *completionQueue, gcPlanSHA string) (confirmed, retained int, err error) {
	found := false
	err = q.locked(ctx, func() error {
		txs, e := q.purgeReceiptsLocked()
		if e != nil {
			return e
		}
		for _, tx := range txs {
			if tx.Scoped == nil || tx.Scoped.GCPlanSHA256 != gcPlanSHA {
				continue
			}
			if found || tx.Phase != "complete" {
				return errNSInvalid
			}
			found = true
			for _, state := range tx.Attempts {
				switch state {
				case "confirmed":
					confirmed++
				case "retained":
					retained++
				default:
					return errNSInvalid
				}
			}
		}
		if !found {
			return errNSInvalid
		}
		return nil
	})
	return confirmed, retained, err
}
func (w *completionOwnerPurgeWorker) ready(ctx context.Context, n *namespace, q *completionQueue) error {
	if w == nil || w.stopped.Load() {
		return nil
	}
	if e := w.prepare(ctx, n, q); e != nil {
		w.stopped.Store(true)
		return e
	}
	var candidates []completionGCTx
	e := q.locked(ctx, func() error {
		l, e := q.readOwnerPurgeLedgerLocked()
		if e != nil {
			return e
		}
		gcs, e := q.gcReceiptsLocked()
		if e != nil {
			return e
		}
		for _, gc := range gcs {
			if gc.Phase != "complete" || gc.OwnedPolicySHA256 != w.cfg.Policy.GCPolicySHA256 || w.done[gc.PlanSHA256] {
				continue
			}
			if e = l.capacity(gc); errors.Is(e, errOwnerPurgeLimit) {
				continue
			} else if e != nil {
				return e
			}
			gc, e = q.ownerPurgeGCInputLocked(gc.PlanSHA256, w.cfg.Policy.GCPolicySHA256)
			if e != nil {
				return e
			}
			candidates = append(candidates, gc)
		}
		return nil
	})
	if e != nil {
		w.stopped.Store(true)
		return e
	}
	for _, gc := range candidates {
		if time.Now().Before(w.reviews[gc.PlanSHA256].after) {
			continue
		}
		e = w.process(ctx, n, q, gc, false)
		if errors.Is(e, errOwnerPurgeHistorical) {
			w.done[gc.PlanSHA256] = true
			continue
		}
		if errors.Is(e, errOwnerPurgeLimit) {
			continue
		}
		if errors.Is(e, errCleanupReviewChanged) {
			if w.reviews == nil {
				w.reviews = map[string]cleanupReviewRetry{}
			}
			d := w.reviews[gc.PlanSHA256].delay * 2
			if d < time.Second {
				d = time.Second
			}
			if d > time.Minute {
				d = time.Minute
			}
			w.reviews[gc.PlanSHA256] = cleanupReviewRetry{time.Now().Add(d), d}
			return nil
		}
		if e != nil {
			w.stopped.Store(true)
			return e
		}
		confirmed, retained, e := ownerPurgeResultCounts(ctx, q, gc.PlanSHA256)
		if e != nil {
			w.stopped.Store(true)
			return e
		}
		w.done[gc.PlanSHA256] = true
		delete(w.reviews, gc.PlanSHA256)
		w.completed.Add(1)
		log.Printf("CHUNKFS_OWNER_PURGE_COMPLETE source_objects=%d confirmed_objects=%d retained_objects=%d source_bytes=%d", gc.Plan.SourceObjects, confirmed, retained, gc.Plan.SourceBytes)
	}
	return nil
}
func (w *completionOwnerPurgeWorker) resumeStartup(ctx context.Context, n *namespace, q *completionQueue) error {
	if !w.cfg.ResumeRecovered {
		return q.gcFence(ctx)
	}
	var pending *completionPurgeTx
	var gc completionGCTx
	e := q.locked(ctx, func() error {
		if e := q.checkSourceGCFenceLocked(); e != nil {
			return e
		}
		all, e := q.purgeReceiptsLocked()
		if e != nil {
			return e
		}
		for _, tx := range all {
			if tx.Phase == "complete" {
				continue
			}
			if pending != nil || tx.Scoped == nil || tx.Scoped.PolicySHA256 != w.cfg.SHA256 || !ownerPurgeRecovered(tx) {
				return chunkfs.ErrPending
			}
			copy := tx
			pending = &copy
		}
		if pending == nil {
			return q.checkPurgeFenceLocked()
		}
		var e2 error
		gc, e2 = q.ownerPurgeGCInputLocked(pending.Scoped.GCPlanSHA256, w.cfg.Policy.GCPolicySHA256)
		return e2
	})
	if e != nil || pending == nil {
		return e
	}
	if e = w.process(ctx, n, q, gc, true); e != nil {
		return e
	}
	confirmed, retained, e := ownerPurgeResultCounts(ctx, q, gc.PlanSHA256)
	if e != nil {
		return e
	}
	w.done[gc.PlanSHA256] = true
	w.completed.Add(1)
	log.Printf("CHUNKFS_OWNER_PURGE_COMPLETE source_objects=%d confirmed_objects=%d retained_objects=%d source_bytes=%d", gc.Plan.SourceObjects, confirmed, retained, gc.Plan.SourceBytes)
	return q.gcFence(ctx)
}

func sortPurgeSources(s []completionGCObject) {
	sort.Slice(s, func(i, j int) bool { return s[i].Key < s[j].Key })
}
