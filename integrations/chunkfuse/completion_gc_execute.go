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
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const maxCleanupPassSources = 64

func logGCRecoveryStepFailure(phase string, err error) {
	if phase != "plan_final_identity" && phase != "volume_recovery" &&
		phase != "post_recovery_references" && phase != "finish_recovered_final" {
		return
	}
	cause := safeProviderLabel(sdk.TransportFailureKind(err))
	family := safeProviderLabel(sdk.TransportFailureFamily(err))
	if errors.Is(err, chunkfs.ErrGCSourceRemovalUnconfirmed) {
		phase, cause = "source_reconcile", "source_removal_unconfirmed"
	} else if errors.Is(err, chunkfs.ErrGCFinalVerification) {
		phase = "final_verify"
	} else if errors.Is(err, chunkfs.ErrGCSourceReconciliation) {
		phase = "source_reconcile"
	}
	if cause == "transport" && family != "other" {
		log.Printf("CHUNKFS_GC_RECOVERY_STEP_FAILURE phase=%s cause=%s transport_family=%s", phase, cause, family)
		return
	}
	log.Printf("CHUNKFS_GC_RECOVERY_STEP_FAILURE phase=%s cause=%s", phase, cause)
}

func effectiveCleanupPassLimit(stored, requested int) (int, error) {
	if stored > 0 {
		if requested > stored {
			return 0, errNSInvalid
		}
		if requested == 0 {
			return stored, nil
		}
	}
	return requested, nil
}

type completionGCTx struct {
	Version                                 int
	PlanSHA256, ExecutionQueueSHA256, Phase string
	Plan                                    completionGCPlan
	Attempts                                map[string]string  // intent before backend call; confirmed before Volume commit
	Scoped                                  *completionGCScope `json:",omitempty"`
	OwnedPolicySHA256                       string             `json:",omitempty"`
	MaxSourcesPerPass                       int                `json:",omitempty"`
}
type completionGCFence struct {
	Version    int
	PlanSHA256 string
}

func validGCSHA(s string) bool {
	p, err := hex.DecodeString(s)
	return err == nil && len(p) == 32 && s == strings.ToLower(s)
}
func gcTxName(sha string) string { return "gc-tx-" + sha + ".json" }
func gcPlanBytes(p completionGCPlan) ([]byte, error) {
	b, err := json.MarshalIndent(p, "", "  ")
	return append(b, '\n'), err
}
func gcPlanSHA(p completionGCPlan) (string, error) {
	b, err := gcPlanBytes(p)
	if err != nil {
		return "", err
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:]), nil
}
func readApprovedGCPlan(file, sha string) (completionGCPlan, error) {
	var p completionGCPlan
	if !validGCSHA(sha) {
		return p, errNSInvalid
	}
	if err := completionRead(file, &p); err != nil {
		return p, err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return p, err
	}
	sum := sha256.Sum256(b)
	canonical, err := gcPlanSHA(p)
	if err != nil || canonical != sha || hex.EncodeToString(sum[:]) != sha || p.Version != 1 || !validPublicationPlan(p) || !p.DryRun || p.MutationAuthorized || !p.RequiresFreshReview {
		return completionGCPlan{}, errNSInvalid
	}
	return p, nil
}
func (tx *completionGCTx) sources() map[string]completionGCObject {
	out := map[string]completionGCObject{}
	for _, f := range tx.Plan.Files {
		for _, s := range f.Sources {
			out[s.Key] = s
		}
	}
	return out
}
func (tx *completionGCTx) valid() bool {
	sha, err := gcPlanSHA(tx.Plan)
	if tx.OwnedPolicySHA256 != "" && (tx.Scoped == nil || !validGCSHA(tx.OwnedPolicySHA256)) {
		return false
	}
	versionOK := tx.Version == 1 && tx.Scoped == nil || tx.Version == 2 && tx.Scoped != nil && tx.Scoped.valid()
	if err != nil || sha != tx.PlanSHA256 || !versionOK || !validGCSHA(tx.ExecutionQueueSHA256) || tx.Attempts == nil || tx.Plan.Version != 1 || !validPublicationPlan(tx.Plan) || !tx.Plan.DryRun || tx.Plan.MutationAuthorized || !tx.Plan.RequiresFreshReview {
		return false
	}
	if tx.MaxSourcesPerPass < 0 || tx.MaxSourcesPerPass > maxCleanupPassSources || tx.MaxSourcesPerPass > 0 && tx.Scoped != nil {
		return false
	}
	switch tx.Phase {
	case "prepared", "executing", "blocked", "recovered", "complete":
	case "retained":
		foundRetained := false
		for _, state := range tx.Attempts {
			if state == "retained" {
				foundRetained = true
			} else if state != "confirmed" {
				return false
			}
		}
		if !foundRetained {
			return false
		}
	case "paused":
		if tx.MaxSourcesPerPass == 0 || len(tx.Attempts) == 0 {
			return false
		}
	case "partial":
		foundRetained := false
		for _, state := range tx.Attempts {
			if state == "retained" {
				foundRetained = true
			} else if state != "confirmed" {
				return false
			}
		}
		if !foundRetained {
			return false
		}
	default:
		return false
	}
	sources := tx.sources()
	if len(sources) != tx.Plan.SourceObjects || len(sources) > chunkfs.MaxCleanupReviewReferences {
		return false
	}
	for key, state := range tx.Attempts {
		if _, ok := sources[key]; !ok || state != "intent" && state != "confirmed" && state != "retained" {
			return false
		}
		if (tx.Phase == "complete" || tx.Phase == "paused") && state != "confirmed" {
			return false
		}
		if tx.Phase == "retained" && state != "confirmed" && state != "retained" {
			return false
		}
	}
	if (tx.Phase == "complete" || tx.Phase == "retained") && len(tx.Attempts) != len(sources) {
		return false
	}
	return true
}

func (tx completionGCTx) settled() bool {
	return tx.Phase == "complete" || tx.Phase == "retained"
}
func (q *completionQueue) readGCTx(sha string) (completionGCTx, error) {
	var tx completionGCTx
	if !validGCSHA(sha) {
		return tx, errNSInvalid
	}
	if err := completionRead(filepath.Join(q.dir, gcTxName(sha)), &tx); err != nil {
		return tx, err
	}
	if !tx.valid() || tx.PlanSHA256 != sha {
		return tx, errNSInvalid
	}
	return tx, nil
}
func (q *completionQueue) gcReceiptsLocked() ([]completionGCTx, error) {
	entries, err := os.ReadDir(q.dir)
	if err != nil {
		return nil, err
	}
	var out []completionGCTx
	var bytes int64
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "gc-tx-") {
			continue
		}
		if !strings.HasSuffix(e.Name(), ".json") {
			return nil, errNSInvalid
		}
		sha := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "gc-tx-"), ".json")
		tx, err := q.readGCTx(sha)
		if err != nil {
			return nil, err
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		bytes += info.Size()
		out = append(out, tx)
		if len(out) > 64 || bytes > 64<<20 {
			return nil, chunkfs.ErrBudget
		}
	}
	return out, nil
}
func (q *completionQueue) checkGCFenceLocked() error {
	if e := q.checkPolicyRotationFenceLocked(); e != nil {
		return e
	}
	if err := q.checkOwnerPurgeLedgerLocked(); err != nil {
		return err
	}
	if err := q.checkOwnedLedgerLocked(); err != nil {
		return err
	}
	if err := q.checkSourceGCFenceLocked(); err != nil {
		return err
	}
	return q.checkPurgeFenceLocked()
}

func (q *completionQueue) checkSourceGCFenceLocked() error {
	var fence completionGCFence
	err := completionRead(filepath.Join(q.dir, "gc-active.json"), &fence)
	if err == nil {
		if fence.Version != 1 || !validGCSHA(fence.PlanSHA256) {
			return errNSInvalid
		}
		// A crash can occur after a fully settled retained transaction is
		// durably recorded and before its fence is removed. Releasing that
		// stale marker is local-only; the retained manifest reference remains.
		tx, txErr := q.readGCTx(fence.PlanSHA256)
		if txErr == nil && tx.Phase == "retained" {
			return q.clearGCFenceLocked(fence.PlanSHA256)
		}
		return chunkfs.ErrBusy
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	txs, err := q.gcReceiptsLocked()
	if err != nil {
		return err
	}
	for _, tx := range txs {
		if !tx.settled() {
			return chunkfs.ErrBusy
		}
	}
	return nil
}
func (q *completionQueue) gcFence(ctx context.Context) error {
	return q.locked(ctx, q.checkGCFenceLocked)
}
func (q *completionQueue) saveGCTx(ctx context.Context, tx *completionGCTx) error {
	if !tx.valid() {
		return errNSInvalid
	}
	b, err := json.Marshal(tx)
	if err != nil || len(b) > 4<<20 {
		return chunkfs.ErrBudget
	}
	return q.locked(ctx, func() error { return q.save(gcTxName(tx.PlanSHA256), tx, false) })
}
func (q *completionQueue) ownGCFence(ctx context.Context, sha string) error {
	return q.locked(ctx, func() error {
		txs, err := q.gcReceiptsLocked()
		if err != nil {
			return err
		}
		for _, tx := range txs {
			if !tx.settled() && tx.PlanSHA256 != sha {
				return chunkfs.ErrBusy
			}
		}
		var fence completionGCFence
		err = completionRead(filepath.Join(q.dir, "gc-active.json"), &fence)
		if errors.Is(err, os.ErrNotExist) {
			return q.save("gc-active.json", completionGCFence{1, sha}, true)
		}
		if err != nil || fence.Version != 1 || fence.PlanSHA256 != sha {
			return errNSInvalid
		}
		return nil
	})
}
func (q *completionQueue) beginGCTx(ctx context.Context, p completionGCPlan, sha string) (completionGCTx, error) {
	return q.beginGCTxMode(ctx, p, sha, false, 0)
}

func (q *completionQueue) beginGCTxMode(ctx context.Context, p completionGCPlan, sha string, scoped bool, maxSources int) (completionGCTx, error) {
	tx := completionGCTx{Version: 1, Plan: p, PlanSHA256: sha, Phase: "prepared", Attempts: map[string]string{}, MaxSourcesPerPass: maxSources}
	err := q.locked(ctx, func() error {
		if err := q.checkGCFenceLocked(); err != nil {
			return err
		}
		old, err := q.gcReceiptsLocked()
		if err != nil {
			return err
		}
		if len(old) >= 64 {
			return chunkfs.ErrBudget
		}
		_, digest, err := q.reviewJobsLocked()
		if err != nil {
			return err
		}
		if digest != p.QueueSHA256 {
			return errCleanupReviewChanged // producer raced the final pre-admission check
		}
		var b completionBinding
		if err = completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil {
			return err
		}
		if b.GCProtocol < 1 {
			b.GCProtocol = 1
		}
		if scoped {
			if b.GCProtocol < 2 {
				b.GCProtocol = 2
			} // never downgrade dynamic ownership protocol
			tx.Scoped, err = q.captureGCScopeLocked(p, b)
			if err != nil {
				return err
			}
			tx.Version = 2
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
		var retained int64
		for _, prior := range old {
			st, e := os.Lstat(filepath.Join(q.dir, gcTxName(prior.PlanSHA256)))
			if e != nil {
				return e
			}
			retained += st.Size()
		}
		if retained+int64(len(data)) > 64<<20 {
			return chunkfs.ErrBudget
		}
		if err = q.save(gcTxName(sha), tx, true); err != nil {
			return err
		}
		return q.save("gc-active.json", completionGCFence{1, sha}, true)
	})
	return tx, err
}
func (q *completionQueue) finishGCTx(ctx context.Context, tx *completionGCTx) error {
	tx.Phase = "complete"
	if err := q.saveGCTx(ctx, tx); err != nil {
		return err
	}
	return q.clearGCFence(ctx, tx.PlanSHA256)
}

// finishRetainedGCTx releases the queue fence after every source has a
// terminal owner outcome, while keeping confirmed-present source references
// in their manifests. It never issues a provider mutation.
func (q *completionQueue) finishRetainedGCTx(ctx context.Context, tx *completionGCTx) error {
	if tx.Phase != "retained" || !tx.valid() {
		return errNSInvalid
	}
	if err := q.saveGCTx(ctx, tx); err != nil {
		return err
	}
	return q.clearGCFence(ctx, tx.PlanSHA256)
}

func (q *completionQueue) clearGCFence(ctx context.Context, sha string) error {
	return q.locked(ctx, func() error { return q.clearGCFenceLocked(sha) })
}

func (q *completionQueue) clearGCFenceLocked(sha string) error {
	var fence completionGCFence
	err := completionRead(filepath.Join(q.dir, "gc-active.json"), &fence)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || fence.PlanSHA256 != sha {
		return errNSInvalid
	}
	if err = os.Remove(filepath.Join(q.dir, "gc-active.json")); err != nil {
		return err
	}
	d, err := os.Open(q.dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// No DELETE capability is used by recovery. A source remains referenced until
// the exact original provider ID is proven in trash via its durable receipt.
type completionGCStore struct {
	store            chunkfs.ExactGCStore
	q                *completionQueue
	tx               *completionGCTx
	journal          string
	allowDelete      bool
	confirmed        string // used only by the immediately following ChunkExists
	stopBefore       time.Time
	reportProgress   bool
	initialConfirmed int
	confirmedCount   int
}

var errGCDeleteWindow = errors.New("source GC delete window has insufficient time for another source")

func (s *completionGCStore) CheckGCDeleteReady(ctx context.Context) error {
	if !s.stopBefore.IsZero() && !time.Now().Before(s.stopBefore) {
		return errGCDeleteWindow
	}
	return ctx.Err()
}

func (s *completionGCStore) DeleteChunk(ctx context.Context, key string) error {
	object, ok := s.tx.sources()[key]
	if !ok || !s.allowDelete || s.tx.Attempts[key] != "" {
		return chunkfs.ErrPending
	}
	if s.tx.OwnedPolicySHA256 != "" {
		if err := s.q.locked(ctx, func() error {
			if e := s.q.checkOwnedLedgerLocked(); e != nil {
				return e
			}
			l, e := s.q.readOwnedLedgerLocked()
			if e != nil {
				return e
			}
			if l.PolicySHA256 != s.tx.OwnedPolicySHA256 {
				return errNSInvalid
			}
			for _, a := range l.Admissions {
				if cleanupSameTargets(a.Plan, s.tx.Plan) {
					return nil
				}
			}
			return errNSInvalid
		}); err != nil {
			return err
		}
		r, err := sdk.ReadSandboxOwnedUpload(s.tx.Plan.Scope, s.journal, s.tx.Plan.Scope+"/"+key, object.Identity.ID)
		if err != nil {
			return err
		}
		if r.FileBytes != object.Identity.Size || r.SourceSHA256 != object.SHA256 {
			return chunkfs.ErrCorrupt
		}
	}
	s.tx.Attempts[key] = "intent"
	if err := s.q.saveGCTx(ctx, s.tx); err != nil {
		return err
	}
	if err := chunkfs.DeleteAndConfirmChunk(ctx, s.store, key, object.Identity, s.journal); err != nil {
		return err
	}
	s.confirmed = key
	return nil
}
func (s *completionGCStore) ChunkExists(ctx context.Context, key string) (bool, error) {
	object, ok := s.tx.sources()[key]
	if !ok || s.tx.Attempts[key] == "" {
		return true, chunkfs.ErrPending
	}
	if s.confirmed == key {
		s.confirmed = ""
	} else {
		removed, err := s.store.InspectChunkRemoval(ctx, key, object.Identity, s.journal)
		if err != nil {
			return true, err
		}
		if !removed {
			switch s.tx.Attempts[key] {
			case "intent":
				s.tx.Attempts[key] = "retained"
				if err := s.q.saveGCTx(ctx, s.tx); err != nil {
					return true, err
				}
			case "retained":
			case "confirmed":
				return true, chunkfs.ErrCorrupt
			default:
				return true, chunkfs.ErrPending
			}
			return true, nil
		}
	}
	if s.tx.Attempts[key] != "confirmed" {
		s.tx.Attempts[key] = "confirmed"
		if s.tx.Phase == "partial" || s.tx.Phase == "retained" {
			retained := false
			for _, state := range s.tx.Attempts {
				if state == "retained" {
					retained = true
					break
				}
			}
			if !retained {
				s.tx.Phase = "recovered"
			}
		}
		if err := s.q.saveGCTx(ctx, s.tx); err != nil {
			return true, err
		}
		if s.reportProgress {
			s.confirmedCount++
			count := s.confirmedCount
			if count == s.initialConfirmed+1 || count%32 == 0 || count == s.tx.Plan.SourceObjects {
				log.Printf("CHUNKFS_GC_PROGRESS phase=confirmed confirmed_objects=%d source_objects=%d", count, s.tx.Plan.SourceObjects)
			}
		}
	}
	return false, nil
}

func (s *completionGCStore) RetainPresentGCSource(_ context.Context, key string) error {
	if _, ok := s.tx.sources()[key]; !ok || s.tx.Attempts[key] != "retained" {
		return chunkfs.ErrPending
	}
	return nil
}

func (s *completionGCStore) IsRetainedGCSource(key string) bool {
	return s.tx.Attempts[key] == "retained"
}

func validateGCProgress(ctx context.Context, n *namespace, q *completionQueue, tx *completionGCTx) (map[string]chunkfs.ReferenceReview, error) {
	if !namespaceMatchesPublicationPlan(n, tx.Plan) {
		return nil, errNSInvalid
	}
	if err := n.validatePublicationRoutes(); err != nil {
		return nil, err
	}
	if !tx.valid() || tx.Plan.State != n.dir || tx.Plan.Backend != n.backend || tx.Plan.Scope != n.scope || tx.Plan.Queue != q.dir || tx.Plan.QueueID != n.completionQueueID {
		return nil, errNSInvalid
	}
	if tx.Scoped != nil {
		if err := validateScopedGCSeals(ctx, n, q, tx); err != nil {
			return nil, err
		}
	}
	var disk nsDisk
	if err := completionRead(n.statePath(), &disk); err != nil {
		return nil, err
	}
	digest, err := reviewDigest(disk)
	if err != nil || tx.Scoped == nil && digest != tx.Plan.NamespaceSHA256 {
		return nil, chunkfs.ErrBusy
	}
	_, queueDigest, err := q.reviewJobs(ctx)
	if err != nil || tx.Scoped == nil && queueDigest != tx.ExecutionQueueSHA256 {
		return nil, chunkfs.ErrBusy
	}
	d, err := os.Open(filepath.Join(n.dir, "volumes"))
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(cleanupPlanMaxVolumes + 1)
	closed := d.Close()
	if err != nil && !errors.Is(err, io.EOF) || closed != nil || len(entries) != len(n.volumes) {
		return nil, errNSInvalid
	}
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || n.volumes[e.Name()] == nil {
			return nil, errNSInvalid
		}
	}
	selected := map[string]completionGCFile{}
	for _, f := range tx.Plan.Files {
		selected[f.ID] = f
	}
	views := map[string]chunkfs.ReferenceReview{}
	owners := map[string]string{}
	total := 0
	for id, v := range n.volumes {
		r, err := v.InspectReferences()
		if err != nil {
			return nil, err
		}
		if tx.Scoped != nil {
			persisted, err := v.PersistedManifestSHA256()
			if err != nil {
				return nil, err
			}
			if persisted != r.ManifestSHA256 {
				return nil, chunkfs.ErrBusy
			}
			if prior := owners[r.VolumeID]; prior != "" && prior != id {
				return nil, errNSInvalid
			}
			owners[r.VolumeID] = id
			total += len(r.References)
			if r.Pending != nil {
				total++
				if !reviewSourceKey(r.Pending.Key, r.VolumeID) {
					return nil, errNSInvalid
				}
			}
			if total > chunkfs.MaxCleanupReviewReferences {
				return nil, &chunkfs.ReferenceReviewLimitError{Observed: total, Limit: chunkfs.MaxCleanupReviewReferences}
			}
			for _, ref := range r.References {
				if !reviewSourceKey(ref.Key, r.VolumeID) {
					return nil, errNSInvalid
				}
			}
		}
		f, ok := selected[id]
		if !ok {
			if tx.Scoped == nil && r.ManifestSHA256 != tx.Plan.Manifests[id] {
				return nil, chunkfs.ErrBusy
			}
			continue
		}
		_, actual, err := n.completionVolume(f.File)
		if err != nil || actual != id || r.VolumeID != f.VolumeID || r.Pending != nil || r.DirtyBytes != 0 || r.Final == nil {
			return nil, errNSInvalid
		}
		final := r.Final
		if !final.Verified || final.Key != f.Final.Key || final.Size != f.Final.Identity.Size || final.SHA256 != f.Final.SHA256 {
			return nil, errNSInvalid
		}
		remaining := map[string]string{}
		for _, ref := range r.References {
			if old := remaining[ref.Key]; old != "" && old != ref.SHA256 {
				return nil, errNSInvalid
			}
			remaining[ref.Key] = ref.SHA256
		}
		for _, source := range f.Sources {
			sha, present := remaining[source.Key]
			state := tx.Attempts[source.Key]
			if present && sha != source.SHA256 || !present && state != "confirmed" {
				return nil, errNSInvalid
			}
			if present {
				switch state {
				case "":
				case "intent":
					if final.GCKey != source.Key {
						return nil, errNSInvalid
					}
				case "retained":
					// A retained active source can coexist with a different
					// confirmed GCKey after a crash between the durable owner
					// receipt and the Volume reference commit. Recovery verifies
					// that pending key by GET before it commits the reference.
				case "confirmed":
					if final.GCKey != "" && final.GCKey != source.Key {
						return nil, errNSInvalid
					}
				default:
					return nil, errNSInvalid
				}
			}
			delete(remaining, source.Key)
		}
		if len(remaining) != 0 {
			return nil, errNSInvalid
		}
		if final.GCKey != "" {
			found := false
			for _, ref := range r.References {
				if ref.Key == final.GCKey {
					found = true
				}
			}
			if !found {
				return nil, errNSInvalid
			}
		}
		if !final.Pruning {
			for _, source := range f.Sources {
				if tx.Attempts[source.Key] != "" {
					return nil, errNSInvalid
				}
			}
		}
		views[id] = r
	}
	if len(views) != len(selected) {
		return nil, errNSInvalid
	}
	return views, nil
}

func verifyGCExecutionObjects(ctx context.Context, n *namespace, tx *completionGCTx, proof chunkfs.Store, remaining bool) error {
	inspect, ok := proof.(chunkfs.ObjectInspector)
	if !ok {
		return chunkfs.ErrInvalid
	}
	if tx.Plan.Scope != n.scope || tx.Plan.Backend != n.backend || !namespaceMatchesPublicationPlan(n, tx.Plan) {
		return errNSInvalid
	}
	for _, file := range tx.Plan.Files {
		actual, err := proveCompletionGCFinal(ctx, tx.Plan, file, inspect, proof)
		if err != nil {
			return err
		}
		if actual != file.Final {
			return chunkfs.ErrCorrupt
		}
		if !remaining {
			continue
		}
		if err := proveUntouchedGCSources(ctx, tx, file, inspect, proof, n.gcReviewWorkers()); err != nil {
			return err
		}
	}
	return nil
}

func verifyGCExecutionFinalIdentities(ctx context.Context, n *namespace, tx *completionGCTx, proof chunkfs.Store) error {
	inspect, ok := proof.(chunkfs.ObjectInspector)
	if !ok {
		return chunkfs.ErrInvalid
	}
	if tx.Plan.Scope != n.scope || tx.Plan.Backend != n.backend || !namespaceMatchesPublicationPlan(n, tx.Plan) {
		return errNSInvalid
	}
	for _, file := range tx.Plan.Files {
		actual, err := inspect.InspectObject(ctx, file.Final.Key)
		if err != nil {
			return err
		}
		if actual != file.Final.Identity {
			return chunkfs.ErrCorrupt
		}
	}
	return nil
}

func proveUntouchedGCSources(ctx context.Context, tx *completionGCTx, file completionGCFile, inspect chunkfs.ObjectInspector, proof chunkfs.Store, workers int) error {
	unattempted := make([]completionGCObject, 0, len(file.Sources))
	for _, obj := range file.Sources {
		if tx.Attempts[obj.Key] == "" {
			unattempted = append(unattempted, obj)
		}
	}
	return proveCompletionGCSources(ctx, tx.Plan, unattempted, inspect, proof, workers, true)
}

// The caller owns an unmounted namespace. Existing attempts can only be
// reconciled by recovery; resume sends first POSTs for untouched keys only.
func executeCompletionGC(ctx context.Context, n *namespace, q *completionQueue, approved completionGCPlan, sha, journal string, proof chunkfs.Store, check func(context.Context) error, resume, recoverOnly bool) error {
	return executeCompletionGCBounded(ctx, n, q, approved, sha, journal, proof, check, resume, recoverOnly, 0)
}

func executeCompletionGCBounded(ctx context.Context, n *namespace, q *completionQueue, approved completionGCPlan, sha, journal string, proof chunkfs.Store, check func(context.Context) error, resume, recoverOnly bool, maxSources int) error {
	return executeCompletionGCMode(ctx, n, q, approved, sha, journal, proof, check, resume, recoverOnly, func(ctx context.Context) (completionGCPlan, error) {
		return planCompletionGCReview(ctx, n, q, approved.InfoHash, proof, check, q.gcFence, n.gcReviewWorkers(), false, nil)
	}, nil, false, nil, maxSources, nil)
}

func executeCompletionGCWithReview(ctx context.Context, n *namespace, q *completionQueue, approved completionGCPlan, sha, journal string, proof chunkfs.Store, check func(context.Context) error, resume, recoverOnly bool, review func(context.Context) (completionGCPlan, error), beforeEffects func(*completionGCTx) error) error {
	return executeCompletionGCMode(ctx, n, q, approved, sha, journal, proof, check, resume, recoverOnly, review, beforeEffects, false, nil, 0, nil)
}

// Scoped admission is selected only by the owner policy for a new tx. A
// persisted tx chooses its own recovery validation; CLI recovery never converts
// a v1 snapshot or upgrades an unknown attempt. admitted runs after local proof
// while ioMu is still held, before any independent network proof/source POST.
func executeCompletionGCMode(ctx context.Context, n *namespace, q *completionQueue, approved completionGCPlan, sha, journal string, proof chunkfs.Store, check func(context.Context) error, resume, recoverOnly bool, review func(context.Context) (completionGCPlan, error), beforeEffects func(*completionGCTx) error, scoped bool, admitted func(*completionGCTx) error, maxSources int, deleteWindow *cleanupPhaseWindow) error {
	if check == nil || ctx == nil || n == nil || q == nil || approved.Version != 1 || !namespaceMatchesPublicationPlan(n, approved) {
		return errNSInvalid
	}
	if maxSources < 0 || maxSources > maxCleanupPassSources || maxSources > 0 && (recoverOnly || scoped) {
		return errNSInvalid
	}
	if err := check(ctx); err != nil {
		return err
	}
	if sum, err := gcPlanSHA(approved); err != nil || sum != sha {
		return errNSInvalid
	}
	manualProgress := !scoped && !recoverOnly && approved.SourceObjects > cleanupSourceBatchThreshold
	tx, err := q.readGCTx(sha)
	if errors.Is(err, os.ErrNotExist) {
		if resume || recoverOnly {
			return errNSInvalid
		}
		if review == nil {
			return errNSInvalid
		}
		if manualProgress {
			log.Printf("CHUNKFS_GC_PROGRESS phase=planning source_objects=%d source_bytes=%d final_bytes=%d",
				approved.SourceObjects, approved.SourceBytes, approved.FinalBytes)
		}
		fresh, err := review(ctx)
		if err != nil {
			return err
		}
		a, b := fresh, approved
		a.CreatedAt = time.Time{}
		b.CreatedAt = time.Time{}
		if !reflect.DeepEqual(a, b) {
			return chunkfs.ErrBusy
		}
		tx, err = q.beginGCTxMode(ctx, approved, sha, scoped, maxSources)
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if tx.Phase == "complete" {
		if tx.Scoped != nil {
			if _, err = validateGCProgress(ctx, n, q, &tx); err != nil {
				return err
			}
		}
		for _, f := range tx.Plan.Files {
			v, id, err := n.completionVolume(f.File)
			if err != nil || id != f.ID {
				return errNSInvalid
			}
			r, err := v.InspectReferences()
			if err != nil || r.Final == nil || !r.Final.GCDone || len(r.References) != 0 {
				return chunkfs.ErrPending
			}
		}
		if err = verifyGCExecutionObjects(ctx, n, &tx, proof, false); err != nil {
			return err
		}
		return q.finishGCTx(ctx, &tx)
	} else if !resume && !recoverOnly {
		return chunkfs.ErrPending
	}
	if tx.Scoped != nil && maxSources > 0 || admitted != nil && tx.MaxSourcesPerPass > 0 {
		return errNSInvalid
	}
	maxSources, err = effectiveCleanupPassLimit(tx.MaxSourcesPerPass, maxSources)
	if err != nil {
		return err
	}
	if tx.MaxSourcesPerPass == 0 {
		tx.MaxSourcesPerPass = maxSources
	}
	if err = q.ownGCFence(ctx, sha); err != nil {
		return err
	}
	if beforeEffects != nil {
		if err = beforeEffects(&tx); err != nil {
			return err
		}
	}
	views, err := validateGCProgress(ctx, n, q, &tx)
	if err != nil {
		return err
	}
	if admitted != nil {
		if err = admitted(&tx); err != nil {
			return err
		}
	}
	if deleteWindow != nil || manualProgress {
		log.Printf("CHUNKFS_GC_PROGRESS phase=verification source_objects=%d source_bytes=%d final_bytes=%d",
			tx.Plan.SourceObjects, tx.Plan.SourceBytes, tx.Plan.FinalBytes)
	}
	// The exclusive single-file resume can prove the final as part of the
	// Volume's full read. A multi-file pass still proves every final before
	// touching any source, including sources belonging to another file.
	singleFinal := resume && !recoverOnly && tx.Phase == "paused" && tx.Scoped == nil &&
		tx.MaxSourcesPerPass > 0 && len(tx.Plan.Files) == 1 && tx.Plan.PublicationProtocol == 1 &&
		len(tx.Attempts) < tx.Plan.SourceObjects && !views[tx.Plan.Files[0].ID].Final.GCDone &&
		beforeEffects == nil && admitted == nil
	var inspect chunkfs.ObjectInspector
	if singleFinal {
		var ok bool
		inspect, ok = proof.(chunkfs.ObjectInspector)
		if !ok {
			return chunkfs.ErrInvalid
		}
		file := tx.Plan.Files[0]
		final := file.Final
		binding := sha256.Sum256([]byte(tx.Plan.Scope + "\x00" + final.Key))
		if final.PathDigest != hex.EncodeToString(binding[:]) || final.Identity.ID < 0 ||
			tx.Plan.Backend == "sberdisk" && final.Identity.ID == 0 {
			return chunkfs.ErrCorrupt
		}
		if err = proveUntouchedGCSources(ctx, &tx, file, inspect, proof, n.gcReviewWorkers()); err != nil {
			return err
		}
	} else if recoverOnly {
		// GET-only Volume recovery verifies the complete final SHA and receipt
		// before it commits an uncertain source removal. Check the plan-bound
		// provider IDs here, without streaming each final a second time first.
		if err = verifyGCExecutionFinalIdentities(ctx, n, &tx, proof); err != nil {
			logGCRecoveryStepFailure("plan_final_identity", err)
			return err
		}
	} else if err = verifyGCExecutionObjects(ctx, n, &tx, proof, true); err != nil {
		return err
	}
	store, ok := proof.(chunkfs.ExactGCStore)
	if !ok {
		return chunkfs.ErrInvalid
	}
	gc := &completionGCStore{store: store, q: q, tx: &tx, journal: journal, allowDelete: !recoverOnly, reportProgress: manualProgress}
	if manualProgress {
		for _, status := range tx.Attempts {
			if status == "confirmed" {
				gc.confirmedCount++
			}
		}
		gc.initialConfirmed = gc.confirmedCount
	}
	if deleteWindow != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
		// The large mounted worker's proof can involve several complete
		// reads. Give the serial effects phase its own monotonic deadline
		// while keeping the owner context's cancellation and earlier limits.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(deleteWindow.parent, deleteWindow.timeout)
		defer cancel()
		deadline, _ := ctx.Deadline()
		gc.stopBefore = deadline.Add(-cleanupEffectHeadroom)
	}
	if !recoverOnly {
		for _, r := range views {
			if r.Final.GCKey != "" {
				return chunkfs.ErrPending
			}
		}
	}
	started := false
	begin := func() error {
		tx.Phase = "executing"
		if err := q.saveGCTx(ctx, &tx); err != nil {
			return err
		}
		started = true
		if deleteWindow != nil || manualProgress {
			log.Printf("CHUNKFS_GC_PROGRESS phase=executing source_objects=%d source_bytes=%d final_bytes=%d",
				tx.Plan.SourceObjects, tx.Plan.SourceBytes, tx.Plan.FinalBytes)
		}
		return nil
	}
	if !singleFinal {
		if err = begin(); err != nil {
			return err
		}
	}
	initialAttempts := len(tx.Attempts)
	for _, f := range tx.Plan.Files {
		v := n.volume(f.ID)
		r := views[f.ID]
		if recoverOnly {
			pendingKey := r.Final.GCKey
			if r.Final.GCKey != "" {
				if err = v.RecoverGCWithStore(ctx, gc); err != nil {
					logGCRecoveryStepFailure("volume_recovery", err)
					break
				}
			}
			for _, source := range f.Sources {
				if source.Key == pendingKey {
					continue
				}
				state := tx.Attempts[source.Key]
				if state != "retained" && state != "confirmed" {
					continue
				}
				present := false
				for _, ref := range r.References {
					if ref.Key == source.Key {
						present = true
						break
					}
				}
				if !present {
					continue
				}
				if _, err = v.ReconcileRetainedGCSource(ctx, source.Key, f.Final.SHA256, gc); err != nil {
					logGCRecoveryStepFailure("volume_recovery", err)
					break
				}
			}
			if err != nil {
				break
			}
			r, err = v.InspectReferences()
			if err != nil {
				logGCRecoveryStepFailure("post_recovery_references", err)
				break
			}
			if len(r.References) == 0 && r.Final.Pruning && !r.Final.GCDone {
				err = v.FinishRecoveredGC(ctx)
				if err != nil {
					logGCRecoveryStepFailure("finish_recovered_final", err)
				}
			}
		} else if maxSources == 0 {
			err = v.GarbageCollectReviewed(ctx, r.ManifestSHA256, gc)
		} else {
			remaining := maxSources - (len(tx.Attempts) - initialAttempts)
			if remaining == 0 {
				break
			}
			if singleFinal {
				err = v.GarbageCollectReviewedExactStep(ctx, r.ManifestSHA256, gc, remaining, f.Final.Identity, inspect, begin)
			} else {
				err = v.GarbageCollectReviewedStep(ctx, r.ManifestSHA256, gc, remaining)
			}
		}
		if err != nil {
			break
		}
	}
	if err != nil {
		if !started {
			return err
		}
		tx.Phase = "blocked"
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = q.saveGCTx(saveCtx, &tx)
		return err
	}
	complete := true
	for _, f := range tx.Plan.Files {
		r, e := n.volume(f.ID).InspectReferences()
		if e != nil {
			return e
		}
		if r.Final == nil || !r.Final.GCDone || len(r.References) != 0 {
			complete = false
		}
	}
	if complete {
		return q.finishGCTx(ctx, &tx)
	}
	allAttemptsSettled := len(tx.Attempts) == tx.Plan.SourceObjects
	hasRetained := false
	for _, state := range tx.Attempts {
		if state == "retained" {
			hasRetained = true
		} else if state != "confirmed" {
			allAttemptsSettled = false
		}
	}
	if allAttemptsSettled && hasRetained {
		tx.Phase = "retained"
		if _, err := validateGCProgress(ctx, n, q, &tx); err != nil {
			return err
		}
		return q.finishRetainedGCTx(ctx, &tx)
	}
	tx.Phase = "paused"
	if recoverOnly {
		tx.Phase = "recovered"
	}
	for _, state := range tx.Attempts {
		if state == "retained" {
			tx.Phase = "partial"
			break
		}
	}
	return q.saveGCTx(ctx, &tx)
}

// A first execution proves the complete plan before and after admission.
// An already reviewed plan still needs the independent proof after admission.
// The ledger charges each request and any retry at dispatch time.
func initialGCExecutionFits(plan completionGCPlan, proof chunkfs.Store, ledger *chunkfs.TransferBudget, maxSources int, proofPasses int64) bool {
	stats := ledger.Stats()
	if proofPasses < 1 || plan.FinalBytes < 0 || plan.SourceBytes < 0 || plan.FinalBytes > stats.RemainingBytes/proofPasses ||
		plan.SourceBytes > stats.RemainingBytes/proofPasses-plan.FinalBytes {
		return false
	}
	bytes := proofPasses * (plan.FinalBytes + plan.SourceBytes)
	ops := uint64(proofPasses) * minimumGCProofOps(plan, proof, ledger)
	remaining := plan.SourceObjects
	if maxSources > 0 {
		remaining = min(remaining, maxSources)
	}
	for _, file := range plan.Files {
		if remaining <= 0 {
			break
		}
		count := min(len(file.Sources), remaining)
		if count == 0 {
			continue
		}
		size := file.Final.Identity.Size
		if size < 0 || size > stats.RemainingBytes-bytes {
			return false
		}
		bytes += size
		ops += 2 * uint64(count) // delete and independent removal confirmation
		if plan.PublicationProtocol == 1 {
			ops += ledger.MinimumPublishedReadOps(size)
		} else {
			ops++
		}
		remaining -= count
	}
	return ops <= chunkfs.MaxLiveTransferOps-stats.AttemptedOps
}

func runGCExecutionAction(ctx context.Context, action, state, queue, mount, journal, planFile, sha string, store chunkfs.Store, block, budget, total, max int64, network networkPolicy, maxSources int) error {
	plan, err := readApprovedGCPlan(planFile, sha)
	if err != nil {
		return err
	}
	if plan.State != state || plan.Queue != queue {
		return errNSInvalid
	}
	check := func(ctx context.Context) error {
		if plan.Backend == "sberdisk" {
			return checkGCReviewJournal(ctx, plan.Scope, journal)
		}
		return ctx.Err()
	}
	if err = check(ctx); err != nil {
		return err
	}
	n, err := openNamespaceForReview(state, store, block, budget, total, max, true, network)
	if err != nil {
		return err
	}
	defer n.close()
	q, err := openCompletionQueue(queue)
	if err != nil {
		return err
	}
	if err = q.prepare(ctx, n, mount); err != nil {
		return err
	}
	proof, err := chunkfs.NewNetworkStore(store, n.networkBudget, block)
	if err != nil {
		return err
	}
	if ledger, ok := store.(*chunkfs.TransferBudget); ok && action == "execute-completion-gc" {
		if _, err := q.readGCTx(sha); errors.Is(err, os.ErrNotExist) && !initialGCExecutionFits(plan, proof, ledger, maxSources, 2) {
			return chunkfs.ErrBudget
		}
	}
	if err = executeCompletionGCBounded(ctx, n, q, plan, sha, journal, proof, check, action == "resume-completion-gc", action == "recover-completion-gc", maxSources); err != nil {
		return err
	}
	tx, err := q.readGCTx(sha)
	if err != nil {
		return err
	}
	confirmed := 0
	for _, status := range tx.Attempts {
		if status == "confirmed" {
			confirmed++
		}
	}
	fmt.Printf("CHUNKFS_GC_EXECUTION_LOCAL_COMMIT action=%s phase=%s source_objects=%d confirmed_objects=%d complete=%t approval_sha256=%s\n", action, tx.Phase, plan.SourceObjects, confirmed, tx.Phase == "complete", sha)
	return nil
}
