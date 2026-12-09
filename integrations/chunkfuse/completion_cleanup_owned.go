//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Cumulative limits apply to the lifetime of this persisted policy, including
// reserved reviews whose GC tx has not been created. Restart never resets them.
type completionCleanupOwnedPolicy struct {
	State, Queue, Scope, QueueID string
	MaxJobs, MaxSourceObjects    int
	MaxSourceBytes               int64
}

const (
	legacyOwnedCleanupSourceBytes int64 = 1_000_000_000
	largeOwnedCleanupSourceBytes  int64 = 16 << 30
	largeOwnedCleanupPassTimeout        = 12 * time.Hour
	// Leave time for one dispatched effect, independent confirmation and
	// the durable commits before admitting another source.
	cleanupEffectHeadroom = 5 * time.Minute
)

type cleanupPhaseWindow struct {
	parent  context.Context
	timeout time.Duration
}

func (p completionCleanupPolicy) largeOwned() bool {
	return p.Version == 4 && p.Mode == "owned-soft-delete-scoped-large" && p.Owned != nil
}

func (p completionCleanupPolicy) owned() bool {
	return p.Version == 3 && p.Mode == "owned-soft-delete-scoped" && p.Owned != nil || p.largeOwned()
}

func (p completionCleanupPolicy) attemptTimeout() time.Duration {
	if p.largeOwned() {
		return largeOwnedCleanupPassTimeout
	}
	return 10 * time.Minute
}

func (p completionCleanupOwnedPolicy) valid() bool {
	return p.validWithSourceCeiling(legacyOwnedCleanupSourceBytes)
}

func (p completionCleanupOwnedPolicy) validWithSourceCeiling(ceiling int64) bool {
	if !filepath.IsAbs(p.State) || filepath.Clean(p.State) != p.State || !filepath.IsAbs(p.Queue) || filepath.Clean(p.Queue) != p.Queue || len(p.QueueID) != 32 || !isHexID(p.QueueID) {
		return false
	}
	base := strings.TrimPrefix(p.Scope, "/_go_sberdisk_rwtest_")
	if len(base) < 8 || len(base) > 80 {
		return false
	}
	for _, c := range base {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	if path.Clean(p.Scope) != p.Scope || path.Dir(p.Scope) != "/" || !strings.HasPrefix(path.Base(p.Scope), "_go_sberdisk_rwtest_") {
		return false
	}
	return p.MaxJobs > 0 && p.MaxJobs <= 64 && p.MaxSourceObjects > 0 && p.MaxSourceObjects <= chunkfs.MaxCleanupReviewReferences && p.MaxSourceBytes > 0 && p.MaxSourceBytes <= ceiling
}

// Revalidate the original upload receipts even after the active source has
// moved to Trash. This is local proof shared by review and scoped purge.
func verifyOwnedGCOrigins(tx completionGCTx, journal string) error {
	for _, file := range tx.Plan.Files {
		for _, source := range file.Sources {
			receipt, err := sdk.ReadSandboxOwnedUpload(tx.Plan.Scope, journal, tx.Plan.Scope+"/"+source.Key, source.Identity.ID)
			if err != nil {
				return err
			}
			if receipt.FileBytes != source.Identity.Size || receipt.SourceSHA256 != source.SHA256 {
				return chunkfs.ErrCorrupt
			}
		}
	}
	return nil
}

func (p completionCleanupPolicy) binding() completionGCPlan {
	if p.owned() {
		o := p.Owned
		return completionGCPlan{Backend: "sberdisk", State: o.State, Queue: o.Queue, Scope: o.Scope, QueueID: o.QueueID}
	}
	if len(p.Plans) == 0 {
		return completionGCPlan{}
	}
	return p.Plans[0]
}

const ownedCleanupLedgerName = "cleanup-owned-policy.json"

var errCleanupNotOwned = errors.New("completed sources lack owned upload provenance")
var errCleanupOwnedLimit = errors.New("owned cleanup cumulative limit reached")

// Only aggregate counts escape this error. Paths, identities and policy
// contents stay private; errors.Is retains the existing deferral contract.
type cleanupOwnedCapacityError struct {
	jobs, objects, maxJobs, maxObjects int
	bytes, maxBytes                    int64
}

func (e *cleanupOwnedCapacityError) Error() string { return errCleanupOwnedLimit.Error() }
func (e *cleanupOwnedCapacityError) Unwrap() error { return errCleanupOwnedLimit }

type ownedCleanupAdmission struct {
	EventSHA256, ReviewSHA256 string
	Plan                      completionGCPlan
}
type ownedCleanupLedger struct {
	Version      int
	PolicySHA256 string
	Policy       completionCleanupPolicy
	Admissions   []ownedCleanupAdmission
	History      []cleanupPolicyRevision `json:",omitempty"`
}

func (l ownedCleanupLedger) valid() bool {
	if !l.historyValid() || !l.Policy.owned() || !l.Policy.valid() {
		return false
	}
	b, e := cleanupPolicyBytes(l.Policy)
	h := sha256.Sum256(b)
	if e != nil || hex.EncodeToString(h[:]) != l.PolicySHA256 {
		return false
	}
	o := l.Policy.Owned
	if len(l.Admissions) > o.MaxJobs {
		return false
	}
	jobs, keys, ids, volumes := map[string]bool{}, map[string]bool{}, map[int64]bool{}, map[string]bool{}
	objects, sourceBytes := 0, int64(0)
	for _, a := range l.Admissions {
		p := a.Plan
		if !validGCSHA(a.EventSHA256) || !validGCSHA(a.ReviewSHA256) || jobs[p.InfoHash] {
			return false
		}
		sha, e := gcPlanSHA(p)
		if e != nil || sha != a.ReviewSHA256 || p.State != o.State || p.Queue != o.Queue || p.Scope != o.Scope || p.QueueID != o.QueueID || !validGCSHA(p.NamespaceSHA256) || !validGCSHA(p.QueueSHA256) {
			return false
		}
		if !(completionCleanupPolicy{Version: 2, Mode: "exact-owned-soft-delete-scoped", Plans: []completionGCPlan{p}}).valid() {
			return false
		}
		jobs[p.InfoHash] = true
		for _, f := range p.Files {
			if volumes[f.VolumeID] || ids[f.Final.Identity.ID] {
				return false
			}
			volumes[f.VolumeID], ids[f.Final.Identity.ID] = true, true
			for _, s := range f.Sources {
				if keys[s.Key] || ids[s.Identity.ID] {
					return false
				}
				keys[s.Key], ids[s.Identity.ID] = true, true
			}
		}
		objects += p.SourceObjects
		sourceBytes += p.SourceBytes
		if objects > o.MaxSourceObjects || sourceBytes > o.MaxSourceBytes {
			return false
		}
	}
	return true
}

func (q *completionQueue) readOwnedLedgerLocked() (ownedCleanupLedger, error) {
	var l ownedCleanupLedger
	if e := completionRead(filepath.Join(q.dir, ownedCleanupLedgerName), &l); e != nil {
		return l, e
	}
	if !l.valid() || l.Policy.Owned.Queue != q.dir {
		return ownedCleanupLedger{}, errNSInvalid
	}
	return l, nil
}

// Called under queue flock. A ledger saved just before a capability-upgrade
// crash is valid evidence to finish that upgrade; an enabled binding without
// its ledger is never recreated. The new capability field also fences old
// strict producers which never checked numeric GCProtocol on registration.
func (q *completionQueue) validateOwnedBindingLocked(b completionBinding) (bool, error) {
	if b.GCProtocol < 0 || b.GCProtocol > 3 || b.OwnedCleanupProtocol < 0 || b.OwnedCleanupProtocol > 2 || b.GCProtocol == 3 && b.OwnedCleanupProtocol < 1 {
		return false, errNSInvalid
	}
	l, e := q.readOwnedLedgerLocked()
	if errors.Is(e, os.ErrNotExist) && b.GCProtocol < 3 && b.OwnedCleanupProtocol == 0 {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if b.GCProtocol == 3 && b.OwnedCleanupProtocol != l.Version {
		return false, errNSInvalid
	}
	o := l.Policy.Owned
	id, e := q.identityLocked(false)
	if e != nil || b.Backend != "sberdisk" || b.State != o.State || b.Scope != o.Scope || id != o.QueueID {
		return false, errNSCompletionRequired
	}
	txs, e := q.gcReceiptsLocked()
	if e != nil {
		return false, e
	}
	for _, tx := range txs {
		if tx.OwnedPolicySHA256 == "" {
			continue
		}
		if !l.hasPolicy(tx.OwnedPolicySHA256) {
			return false, errNSInvalid
		}
		found := false
		for i, a := range l.Admissions {
			if cleanupSameTargets(a.Plan, tx.Plan) && l.policyForAdmission(i) == tx.OwnedPolicySHA256 {
				found = true
				break
			}
		}
		if !found {
			return false, errNSInvalid
		}
	}
	return b.GCProtocol < 3, nil
}

func (q *completionQueue) checkOwnedLedgerLocked() error {
	var b completionBinding
	e := completionRead(filepath.Join(q.dir, "binding.json"), &b)
	if errors.Is(e, os.ErrNotExist) {
		_, le := os.Lstat(filepath.Join(q.dir, ownedCleanupLedgerName))
		if errors.Is(le, os.ErrNotExist) {
			return nil
		}
		return errNSCompletionRequired
	}
	if e != nil {
		return e
	}
	_, e = q.validateOwnedBindingLocked(b)
	return e
}

func (w *completionCleanupWorker) prepareOwned(ctx context.Context, n *namespace, q *completionQueue) error {
	if !w.cfg.Policy.owned() || !w.cfg.Policy.valid() {
		return errNSInvalid
	}
	o := w.cfg.Policy.Owned
	if n.backend != "sberdisk" || n.dir != o.State || n.scope != o.Scope || n.completionQueueID != o.QueueID || q.dir != o.Queue {
		return errNSCompletionRequired
	}
	canonical, e := cleanupPolicyBytes(w.cfg.Policy)
	h := sha256.Sum256(canonical)
	if e != nil || hex.EncodeToString(h[:]) != w.cfg.SHA256 {
		return errNSInvalid
	}
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
	if e = n.completionGuard(); e != nil {
		return e
	}
	return q.locked(ctx, func() error {
		var b completionBinding
		if e := completionRead(filepath.Join(q.dir, "binding.json"), &b); e != nil {
			return e
		}
		l, e := q.readOwnedLedgerLocked()
		if errors.Is(e, os.ErrNotExist) && b.GCProtocol < 3 && b.OwnedCleanupProtocol == 0 {
			l = ownedCleanupLedger{Version: 1, PolicySHA256: w.cfg.SHA256, Policy: w.cfg.Policy}
			if e = q.save(ownedCleanupLedgerName, l, true); e != nil {
				return e
			}
		} else if e != nil {
			return e
		}
		if l.PolicySHA256 != w.cfg.SHA256 || !reflect.DeepEqual(l.Policy, w.cfg.Policy) {
			return errNSInvalid
		}
		if _, e = q.validateOwnedBindingLocked(b); e != nil {
			return e
		}
		if b.GCProtocol < 3 {
			b.GCProtocol = 3
			b.OwnedCleanupProtocol = 1
			return q.save("binding.json", b, false)
		}
		return nil
	})
}

func (l ownedCleanupLedger) capacity(p completionGCPlan) error {
	jobs, objects, sourceBytes := len(l.Admissions)+1, p.SourceObjects, p.SourceBytes
	for _, a := range l.Admissions {
		if a.Plan.InfoHash == p.InfoHash {
			return nil
		}
		objects += a.Plan.SourceObjects
		sourceBytes += a.Plan.SourceBytes
	}
	o := l.Policy.Owned
	if jobs > o.MaxJobs || objects > o.MaxSourceObjects || sourceBytes > o.MaxSourceBytes {
		return &cleanupOwnedCapacityError{jobs, objects, o.MaxJobs, o.MaxSourceObjects, sourceBytes, o.MaxSourceBytes}
	}
	return nil
}

// Before expensive payload GETs, metadata identifies the exact receipt to
// read. After fresh cloud proof, the same receipts are rechecked locally under
// namespace admission. Missing legacy origins are skipped, never adopted.
func (w *completionCleanupWorker) ownedSources(ctx context.Context, p *completionGCPlan, lookup bool, workers int) error {
	if p.SourceObjects == 0 {
		return errCleanupNotOwned
	}
	if lookup {
		q := &completionQueue{dir: p.Queue}
		if e := q.locked(ctx, func() error {
			l, e := q.readOwnedLedgerLocked()
			if e != nil {
				return e
			}
			if l.PolicySHA256 != w.cfg.SHA256 {
				return errNSInvalid
			}
			return l.capacity(*p)
		}); e != nil {
			return e
		}
	}
	inspect, ok := w.proof.(chunkfs.ObjectInspector)
	if !ok {
		return chunkfs.ErrInvalid
	}
	batch, supportsBatch := w.proof.(chunkfs.ChunkMetadataBatchInspector)
	for _, f := range p.Files {
		var identities []chunkfs.ObjectIdentity
		if lookup && w.cfg.Policy.largeOwned() && len(f.Sources) > cleanupSourceBatchThreshold && supportsBatch && batch.SupportsChunkMetadataBatch() {
			keys := make([]string, len(f.Sources))
			for i, source := range f.Sources {
				keys[i] = source.Key
			}
			var err error
			identities, err = batch.InspectChunkMetadataBatch(ctx, keys)
			if err != nil {
				return err
			}
			if len(identities) != len(keys) {
				return chunkfs.ErrCorrupt
			}
		}
		err := runCleanupChecks(ctx, len(f.Sources), workers, func(ctx context.Context, i int) error {
			s := f.Sources[i]
			id := s.Identity
			if identities != nil {
				id = identities[i]
			} else if lookup {
				var e error
				id, e = inspect.InspectObject(ctx, s.Key)
				if e != nil {
					return e
				}
			}
			if id.ID <= 0 || id.Size != s.Identity.Size {
				return chunkfs.ErrCorrupt
			}
			r, e := sdk.ReadSandboxOwnedUpload(p.Scope, w.cfg.Journal, p.Scope+"/"+s.Key, id.ID)
			if errors.Is(e, os.ErrNotExist) && lookup {
				return errCleanupNotOwned
			}
			if e != nil {
				return e
			}
			if r.FileID != id.ID || r.FileBytes != id.Size || r.SourceSHA256 != s.SHA256 {
				return chunkfs.ErrCorrupt
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// This is a single durable cumulative reservation, written BEFORE creating
// any GC tx/intent. A stale subsequent queue snapshot may defer execution but
// cannot refund or lose the reservation. All selected sources were proven.
func (w *completionCleanupWorker) admitOwned(ctx context.Context, n *namespace, q *completionQueue, p completionGCPlan, event string) error {
	return q.locked(ctx, func() error {
		l, e := q.readOwnedLedgerLocked()
		if e != nil {
			return e
		}
		if l.PolicySHA256 != w.cfg.SHA256 {
			return errNSInvalid
		}
		for _, a := range l.Admissions {
			if a.Plan.InfoHash == p.InfoHash {
				if a.EventSHA256 != event || !cleanupSameTargets(a.Plan, p) {
					return errNSInvalid
				}
				return nil
			}
		}
		if e = l.capacity(p); e != nil {
			return e
		}
		sha, e := gcPlanSHA(p)
		if e != nil {
			return e
		}
		l.Admissions = append(l.Admissions, ownedCleanupAdmission{EventSHA256: event, ReviewSHA256: sha, Plan: p})
		if !l.valid() {
			return errNSInvalid
		}
		b, e := json.Marshal(l)
		if e != nil || len(b)+1 > 4<<20 {
			return chunkfs.ErrBudget
		}
		return q.save(ownedCleanupLedgerName, l, false)
	})
}

func (w *completionCleanupWorker) ownedCandidates(ctx context.Context, n *namespace, q *completionQueue) ([]completionGCPlan, error) {
	if e := w.prepareOwned(ctx, n, q); e != nil {
		return nil, e
	}
	var plans []completionGCPlan
	e := q.locked(ctx, func() error {
		l, e := q.readOwnedLedgerLocked()
		if e != nil {
			return e
		}
		seen := map[string]bool{}
		for _, a := range l.Admissions {
			plans = append(plans, a.Plan)
			seen[a.Plan.InfoHash] = true
		}
		txs, e := q.gcReceiptsLocked()
		if e != nil {
			return e
		}
		for _, tx := range txs {
			seen[tx.Plan.InfoHash] = true
		} // manual/historical GC is not dynamic consent
		jobs, _, e := q.reviewJobsLocked()
		if e != nil {
			return e
		}
		for _, j := range jobs {
			if j.State == "complete" && !seen[j.InfoHash] {
				p := w.cfg.Policy.binding()
				p.InfoHash = j.InfoHash
				plans = append(plans, p)
			}
		}
		return nil
	})
	return plans, e
}
