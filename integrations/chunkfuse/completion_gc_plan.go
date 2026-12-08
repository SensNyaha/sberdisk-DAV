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
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const cleanupPlanMaxVolumes = 1024
const cleanupReviewMaxMetadataBytes int64 = 16 << 20
const extendedGCReviewVersion = 2       // observation only; GC execution accepts version 1
const cleanupSourceBatchThreshold = 100 // the provider's default listing page size

// Private observation only. Execution also requires explicit deletion consent,
// this exact plan's SHA and a fresh review under exclusive namespace ownership.
type completionGCPlan struct {
	Version                                         int
	DryRun, MutationAuthorized, RequiresFreshReview bool
	CreatedAt                                       time.Time
	Backend, Scope, State, Queue, QueueID, InfoHash string
	NamespaceSHA256, QueueSHA256                    string
	Manifests                                       map[string]string
	Files                                           []completionGCFile
	SourceObjects                                   int
	SourceBytes, FinalBytes                         int64
	PublicationProtocol                             int    `json:",omitempty"`
	PublicationPrefix                               string `json:",omitempty"`
}
type completionGCObject struct {
	Key, PathDigest, SHA256 string
	Identity                chunkfs.ObjectIdentity
}
type completionGCFile struct {
	File, ID, VolumeID     string
	Final                  completionGCObject
	Sources                []completionGCObject
	PublicationOwnerSHA256 string `json:",omitempty"`
}

func (p completionGCPlan) referenceLimit() int {
	if p.Version == extendedGCReviewVersion {
		return chunkfs.MaxReadOnlyReviewReferences
	}
	return chunkfs.MaxCleanupReviewReferences
}

func reviewDigest(v any) (string, error) {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(v); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func (q *completionQueue) reviewJobs(ctx context.Context) ([]completionJob, string, error) {
	var jobs []completionJob
	var digest string
	err := q.locked(ctx, func() error { var err error; jobs, digest, err = q.reviewJobsLocked(); return err })
	return jobs, digest, err
}
func (q *completionQueue) reviewJobsLocked() ([]completionJob, string, error) {
	var jobs []completionJob
	var digest string
	err := func() error {
		id, err := q.identityLocked(false)
		if err != nil {
			return err
		}
		var binding completionBinding
		if err = completionRead(filepath.Join(q.dir, "binding.json"), &binding); err != nil {
			return err
		}
		if err = q.validatePublicationBindingLocked(binding, completionTorrent{}); err != nil {
			return err
		}
		hashes, err := q.allHashes()
		if err != nil {
			return err
		}
		for _, hash := range hashes {
			j, e := q.readJob(hash)
			if e != nil {
				return e
			}
			jobs = append(jobs, j)
		}
		digest, err = reviewDigest(struct {
			Identity string
			Binding  completionBinding
			Jobs     []completionJob
		}{id, binding, jobs})
		return err
	}()
	return jobs, digest, err
}

var cleanupSourceName = regexp.MustCompile(`^block-[0-9]{12,19}-gen-[0-9]{20}$`)

func reviewSourceKey(key, volumeID string) bool {
	parts := strings.Split(key, "/")
	return len(parts) == 3 && parts[0] == "chunkfs" && parts[1] == volumeID && cleanupSourceName.MatchString(parts[2])
}

// Holds namespace admission, but never queue flock over a network request.
// proofStore must bypass the read cache and retain network/transfer budgets.
func planCompletionGC(ctx context.Context, n *namespace, q *completionQueue, hash string, proofStore chunkfs.Store, checkJournal func(context.Context) error) (completionGCPlan, error) {
	return planCompletionGCWithFence(ctx, n, q, hash, proofStore, checkJournal, q.gcFence)
}

func planCompletionGCWithFence(ctx context.Context, n *namespace, q *completionQueue, hash string, proofStore chunkfs.Store, checkJournal, checkFence func(context.Context) error) (completionGCPlan, error) {
	return planCompletionGCReview(ctx, n, q, hash, proofStore, checkJournal, checkFence, 1, false, nil)
}

// Exclusive CLI reviews share the network gate and an 8 MiB block window.
// A larger source block is reviewed alone.
func (n *namespace) gcReviewWorkers() int {
	return min(4, max(1, int((8<<20)/n.blocks)), n.networkBudget.Stats().Limit)
}

func planCompletionGCReview(ctx context.Context, n *namespace, q *completionQueue, hash string, proofStore chunkfs.Store, checkJournal, checkFence func(context.Context) error, sourceWorkers int, extendedReview bool, ledger *chunkfs.TransferBudget) (completionGCPlan, error) {
	var out completionGCPlan
	if ctx == nil || n == nil || q == nil || !validCompletionHash(hash) || proofStore == nil || checkJournal == nil {
		return out, errNSInvalid
	}
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
	out, err := captureCompletionGCAdmitted(ctx, n, q, hash, checkJournal, checkFence, extendedReview)
	if err != nil {
		return completionGCPlan{}, err
	}
	if ledger != nil {
		stats := ledger.Stats()
		if out.FinalBytes > stats.RemainingBytes || out.SourceBytes > stats.RemainingBytes-out.FinalBytes ||
			minimumGCProofOps(out, proofStore, ledger) > chunkfs.MaxLiveTransferOps-stats.AttemptedOps {
			return completionGCPlan{}, chunkfs.ErrBudget
		}
	}
	if err = proveCompletionGCObjects(ctx, &out, proofStore, sourceWorkers); err != nil {
		return completionGCPlan{}, err
	}
	if err = validateCompletionGCObservationAdmitted(ctx, n, q, out, checkJournal, checkFence); err != nil {
		return completionGCPlan{}, err
	}
	return out, nil
}

// Mounted-owner preflight: local capture/revalidation hold admission, while
// detached independent GET proofs permit unrelated namespace and producer IO.
// A changed whole-list snapshot is discarded; nothing is rebased implicitly.
func planCompletionGCOptimistic(ctx context.Context, n *namespace, q *completionQueue, hash string, proof chunkfs.Store, checkJournal func(context.Context) error) (completionGCPlan, error) {
	return planCompletionGCOptimisticChecked(ctx, n, q, hash, proof, checkJournal, 1, nil)
}

func planCompletionGCOptimisticChecked(ctx context.Context, n *namespace, q *completionQueue, hash string, proof chunkfs.Store, checkJournal func(context.Context) error, sourceWorkers int, checkSources func(context.Context, *completionGCPlan) error) (completionGCPlan, error) {
	if ctx == nil || n == nil || q == nil || proof == nil || checkJournal == nil {
		return completionGCPlan{}, errNSInvalid
	}
	n.ioMu.Lock()
	p, err := captureCompletionGCAdmitted(ctx, n, q, hash, checkJournal, q.gcFence, false)
	n.ioMu.Unlock()
	if err != nil {
		return completionGCPlan{}, err
	}
	if checkSources != nil {
		if err = checkSources(ctx, &p); err != nil {
			return completionGCPlan{}, err
		}
	}
	if err = proveCompletionGCObjects(ctx, &p, proof, sourceWorkers); err != nil {
		return completionGCPlan{}, err
	}
	n.ioMu.Lock()
	err = validateCompletionGCObservationAdmitted(ctx, n, q, p, checkJournal, q.gcFence)
	n.ioMu.Unlock()
	if err != nil {
		return completionGCPlan{}, err
	}
	return p, nil
}

// Local capture only. The caller holds ioMu; no provider request is made here.
func captureCompletionGCAdmitted(ctx context.Context, n *namespace, q *completionQueue, hash string, checkJournal, checkFence func(context.Context) error, extendedReview bool) (completionGCPlan, error) {
	var out completionGCPlan
	if ctx == nil || n == nil || q == nil || !validCompletionHash(hash) || checkJournal == nil || checkFence == nil {
		return out, errNSInvalid
	}
	if err := checkFence(ctx); err != nil {
		return out, err
	}
	if err := n.completionGuard(); err != nil {
		return out, err
	}
	n.mu.Lock()
	bound := n.completionQueue == filepath.Clean(q.dir) && n.completionReady
	queueID := n.completionQueueID
	n.mu.Unlock()
	if !bound {
		return out, errNSCompletionRequired
	}
	if err := checkJournal(ctx); err != nil {
		return out, err
	}
	jobs, queueDigest, err := q.reviewJobs(ctx)
	if err != nil {
		return out, fmt.Errorf("GC queue review: %w", err)
	}
	var selected completionJob
	for _, j := range jobs {
		if j.InfoHash == hash {
			selected = j
		}
	}
	if selected.State != "complete" {
		return out, chunkfs.ErrPending
	}
	out = completionGCPlan{Version: 1, DryRun: true, RequiresFreshReview: true, CreatedAt: time.Now().UTC(), Backend: n.backend, Scope: n.scope, State: n.dir, Queue: q.dir, QueueID: queueID, InfoHash: hash, QueueSHA256: queueDigest, Manifests: map[string]string{}}
	if extendedReview {
		out.Version = extendedGCReviewVersion
	}
	if n.publicationPrefix != "" {
		out.PublicationProtocol, out.PublicationPrefix = 1, n.publicationPrefix
	}
	if err := n.validatePublicationRoutes(); err != nil {
		return completionGCPlan{}, err
	}
	var disk nsDisk
	if err = completionRead(n.statePath(), &disk); err != nil {
		return completionGCPlan{}, fmt.Errorf("GC namespace review: %w", err)
	}
	if out.NamespaceSHA256, err = reviewDigest(disk); err != nil {
		return completionGCPlan{}, err
	}
	// Include EVERY live and tombstoned volume; refuse ambiguous namespace
	// ownership rather than assuming references outside the selected job gone.
	if len(n.volumes) > cleanupPlanMaxVolumes {
		return completionGCPlan{}, chunkfs.ErrBudget
	}
	dir, err := os.Open(filepath.Join(n.dir, "volumes"))
	if err != nil {
		return completionGCPlan{}, err
	}
	dirs, err := dir.ReadDir(cleanupPlanMaxVolumes + 1)
	closeErr := dir.Close()
	if err != nil && !errors.Is(err, io.EOF) || closeErr != nil {
		return completionGCPlan{}, errNSInvalid
	}
	if len(dirs) > cleanupPlanMaxVolumes {
		return completionGCPlan{}, chunkfs.ErrBudget
	}
	for _, entry := range dirs {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || n.volumes[entry.Name()] == nil {
			return completionGCPlan{}, fmt.Errorf("GC untracked volume directory: %w", errNSInvalid)
		}
	}
	reviews := map[string]chunkfs.ReferenceReview{}
	owners := map[string]string{}
	refs := map[string]map[string]bool{}
	var total int
	referenceLimit := out.referenceLimit()
	for id, v := range n.volumes {
		r, e := v.InspectReferencesWithLimit(referenceLimit)
		if e != nil {
			return completionGCPlan{}, e
		}
		if r.Pending != nil {
			return completionGCPlan{}, chunkfs.ErrPending
		}
		if old := owners[r.VolumeID]; old != "" && old != id {
			return completionGCPlan{}, fmt.Errorf("GC duplicate volume ownership: %w", errNSInvalid)
		}
		owners[r.VolumeID] = id
		reviews[id] = r
		out.Manifests[id] = r.ManifestSHA256
		total += len(r.References)
		if total > referenceLimit {
			return completionGCPlan{}, &chunkfs.ReferenceReviewLimitError{Observed: total, Limit: referenceLimit}
		}
		for _, ref := range r.References {
			if !reviewSourceKey(ref.Key, r.VolumeID) {
				return completionGCPlan{}, fmt.Errorf("GC noncanonical source key: %w", errNSInvalid)
			}
			if refs[ref.Key] == nil {
				refs[ref.Key] = map[string]bool{}
			}
			refs[ref.Key][id] = true
		}
	}
	selectedPaths := map[string]bool{}
	for _, e := range selected.Entries {
		selectedPaths[e.File] = true
	}
	for _, j := range jobs {
		if j.InfoHash == hash || j.State == "complete" {
			continue
		}
		meta, e := parseCompletionTorrent(j.Metainfo)
		if e != nil {
			return completionGCPlan{}, e
		}
		for _, f := range meta.Files {
			if selectedPaths[f.File] {
				return completionGCPlan{}, chunkfs.ErrBusy
			}
		}
	}
	for _, e := range selected.Entries {
		r, ok := reviews[e.ID]
		if !ok {
			return completionGCPlan{}, errNSInvalid
		}
		for _, ref := range r.References {
			if len(refs[ref.Key]) != 1 || !refs[ref.Key][e.ID] {
				return completionGCPlan{}, chunkfs.ErrBusy
			}
		}
	}
	for _, e := range selected.Entries {
		_, id, er := n.completionVolume(e.File)
		if er != nil || id != e.ID {
			return completionGCPlan{}, errNSInvalid
		}
		r, ok := reviews[id]
		if !ok || r.DirtyBytes != 0 || r.Size != e.Size || r.Final == nil {
			return completionGCPlan{}, chunkfs.ErrPending
		}
		f := *r.Final
		key := "final/" + r.VolumeID + "/" + path.Base(e.File)
		if out.PublicationProtocol == 1 {
			key = out.PublicationPrefix + "/" + e.File
			if r.PublicationKey != key {
				return completionGCPlan{}, errNSInvalid
			}
		} else if r.PublicationKey != "" {
			return completionGCPlan{}, errNSInvalid
		}
		if !f.Verified || f.GCKey != "" || f.Pruning && !f.GCDone || f.Size != e.Size || f.SHA256 != e.SHA256 || f.Key != key {
			return completionGCPlan{}, chunkfs.ErrPending
		}
		if f.Size == int64(^uint64(0)>>1) || f.Size > int64(^uint64(0)>>1)-out.FinalBytes {
			return completionGCPlan{}, chunkfs.ErrBudget
		}
		n.mu.Lock()
		seal, exists := n.completionSeals[id]
		n.mu.Unlock()
		if !exists || seal.SHA256 != e.SHA256 || seal.Size != e.Size {
			return completionGCPlan{}, errNSCompletionRequired
		}
		file := completionGCFile{File: e.File, ID: id, VolumeID: r.VolumeID}
		file.Final = completionGCObject{Key: f.Key, SHA256: f.SHA256, Identity: chunkfs.ObjectIdentity{Size: f.Size}}
		if out.PublicationProtocol == 1 {
			owner, err := publicationForGCFile(file).OwnerSHA256()
			if err != nil {
				return completionGCPlan{}, err
			}
			file.PublicationOwnerSHA256 = owner
		}
		out.FinalBytes += f.Size
		seen := map[string]string{}
		for _, ref := range r.References {
			if old, ok := seen[ref.Key]; ok {
				if old != ref.SHA256 {
					return completionGCPlan{}, chunkfs.ErrCorrupt
				}
				continue
			}
			seen[ref.Key] = ref.SHA256
			if len(refs[ref.Key]) != 1 || !refs[ref.Key][id] {
				return completionGCPlan{}, chunkfs.ErrBusy
			}
			object := completionGCObject{Key: ref.Key, SHA256: ref.SHA256, Identity: chunkfs.ObjectIdentity{Size: r.BlockBytes}}
			file.Sources = append(file.Sources, object)
			out.SourceObjects++
			out.SourceBytes += object.Identity.Size
		}
		out.Files = append(out.Files, file)
	}
	return out, nil
}

// Mutates only the detached observation. No namespace/queue pointers cross
// this network phase, so an owner may release ioMu while GETs are in flight.
func proveCompletionGCObjects(ctx context.Context, out *completionGCPlan, proofStore chunkfs.Store, sourceWorkers int) error {
	inspect, ok := proofStore.(chunkfs.ObjectInspector)
	if !ok {
		return chunkfs.ErrInvalid
	}
	if !validPublicationPlan(*out) {
		return errNSInvalid
	}
	for i := range out.Files {
		file := &out.Files[i]
		actual, err := proveCompletionGCFinal(ctx, *out, *file, inspect, proofStore)
		if err != nil {
			return err
		}
		file.Final = actual
		if err = proveCompletionGCSources(ctx, *out, file.Sources, inspect, proofStore, sourceWorkers, false); err != nil {
			return err
		}
	}
	identities := map[int64]bool{}
	for _, file := range out.Files {
		for _, object := range append([]completionGCObject{file.Final}, file.Sources...) {
			if object.Identity.ID == 0 {
				continue
			} // explicit offline emulator
			if identities[object.Identity.ID] {
				return chunkfs.ErrCorrupt
			}
			identities[object.Identity.ID] = true
		}
	}
	return nil
}

func proveCompletionGCFinal(ctx context.Context, plan completionGCPlan, file completionGCFile, inspect chunkfs.ObjectInspector, proofStore chunkfs.Store) (completionGCObject, error) {
	obj := file.Final
	return reviewGCObject(ctx, inspect, plan.Scope, plan.Backend, obj.Key, obj.Identity.Size, obj.SHA256, func(_ chunkfs.ObjectIdentity) (int64, string, error) {
		buffer := make([]byte, 256<<10)
		for attempt := 0; ; attempt++ {
			r, err := openGCFinal(ctx, proofStore, plan, file)
			if err != nil {
				return 0, "", &gcObjectReviewError{"final", "payload_open", err}
			}
			h := sha256.New()
			count, readErr := io.CopyBuffer(h, io.LimitReader(&gcContextReader{ctx, r}, obj.Identity.Size+1), buffer)
			closeErr := r.Close()
			// The hash is private until the whole proof succeeds. Reopen the
			// owned final through the same budget and identity checks once.
			// A published final is immutable. If its body fails while reading,
			// restart the whole proof once from a fresh GET. The second pass still
			// has to verify the complete byte count, SHA-256, and post-read identity.
			// Do not retry close failures or caller cancellation: those do not
			// establish that a fresh body can safely complete the proof.
			if attempt == 0 && plan.Backend == "sberdisk" && plan.PublicationProtocol == 1 &&
				readErr != nil && closeErr == nil && ctx.Err() == nil {
				continue
			}
			if closeErr != nil {
				return 0, "", &gcObjectReviewError{"final", "payload_close", errors.Join(readErr, closeErr)}
			}
			if readErr != nil {
				return 0, "", &gcObjectReviewError{"final", "payload_read", readErr}
			}
			return count, hex.EncodeToString(h.Sum(nil)), nil
		}
	})
}

func gcSourceBatch(backend string, sources int, proofStore chunkfs.Store) (chunkfs.ChunkReviewStore, bool) {
	if backend != "sberdisk" || sources <= cleanupSourceBatchThreshold {
		return nil, false
	}
	return chunkfs.SupportedChunkReview(proofStore)
}

// A batched source proof charges for the two complete listings once. Final
// proofs may use multiple ranges. The ledger meters any actual retry as well.
func minimumGCProofOps(plan completionGCPlan, proofStore chunkfs.Store, ledger *chunkfs.TransferBudget) uint64 {
	var ops uint64
	for _, file := range plan.Files {
		ops += 2 // final identity before and after the content proof
		if plan.PublicationProtocol == 1 {
			ops += ledger.MinimumPublishedReadOps(file.Final.Identity.Size)
		} else {
			ops++
		}
		sources := len(file.Sources)
		if _, batch := gcSourceBatch(plan.Backend, sources, proofStore); batch {
			ops += uint64(sources) + 2
		} else {
			ops += uint64(sources) * 3
		}
	}
	return ops
}

func proveCompletionGCSources(ctx context.Context, plan completionGCPlan, sources []completionGCObject, inspect chunkfs.ObjectInspector, proofStore chunkfs.Store, workers int, verifyApproved bool) error {
	if review, ok := gcSourceBatch(plan.Backend, len(sources), proofStore); ok {
		return proveCompletionGCBatchedSources(ctx, plan.Scope, sources, review, workers, verifyApproved)
	}
	review, supportsIdentity := chunkfs.SupportedChunkReview(proofStore)
	return runCleanupChecks(ctx, len(sources), workers, func(ctx context.Context, i int) error {
		obj := sources[i]
		actual, err := reviewGCObject(ctx, inspect, plan.Scope, plan.Backend, obj.Key, obj.Identity.Size, obj.SHA256, func(before chunkfs.ObjectIdentity) (int64, string, error) {
			var data []byte
			var err error
			if plan.Backend == "sberdisk" && supportsIdentity {
				if verifyApproved && before != obj.Identity {
					return 0, "", chunkfs.ErrCorrupt
				}
				data, err = chunkfs.ReadReviewedChunk(ctx, review, obj.Key, before)
			} else {
				data, err = chunkfs.ReadImmutableBlock(ctx, proofStore, obj.Key)
			}
			if err != nil {
				return 0, "", err
			}
			h := sha256.Sum256(data)
			return int64(len(data)), hex.EncodeToString(h[:]), nil
		})
		if err != nil {
			return err
		}
		if verifyApproved {
			if actual != obj {
				return chunkfs.ErrCorrupt
			}
		} else {
			sources[i] = actual
		}
		return nil
	})
}

func proveCompletionGCBatchedSources(ctx context.Context, scope string, sources []completionGCObject, review chunkfs.ChunkReviewStore, workers int, verifyApproved bool) error {
	keys := make([]string, len(sources))
	for i, source := range sources {
		keys[i] = source.Key
	}
	before, err := review.InspectChunkMetadataBatch(ctx, keys)
	if err != nil {
		return &gcObjectReviewError{"source", "metadata_before", err}
	}
	if len(before) != len(sources) {
		return &gcObjectReviewError{"source", "metadata_before", chunkfs.ErrCorrupt}
	}
	actual := make([]completionGCObject, len(sources))
	for i, source := range sources {
		identity := before[i]
		actual[i] = reviewedGCObject(scope, source.Key, source.SHA256, identity)
		if identity.ID <= 0 || identity.Size != source.Identity.Size || verifyApproved && actual[i] != source {
			return &gcObjectReviewError{"source", "identity", chunkfs.ErrCorrupt}
		}
	}
	if err := runCleanupChecks(ctx, len(sources), workers, func(ctx context.Context, i int) error {
		source := actual[i]
		data, err := chunkfs.ReadReviewedChunk(ctx, review, source.Key, source.Identity)
		if err != nil {
			return &gcObjectReviewError{"source", "payload", err}
		}
		hash := sha256.Sum256(data)
		if int64(len(data)) != source.Identity.Size || hex.EncodeToString(hash[:]) != source.SHA256 {
			return &gcObjectReviewError{"source", "integrity", chunkfs.ErrCorrupt}
		}
		return nil
	}); err != nil {
		return err
	}
	after, err := review.InspectChunkMetadataBatch(ctx, keys)
	if err != nil {
		return &gcObjectReviewError{"source", "metadata_after", err}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(after) != len(before) {
		return &gcObjectReviewError{"source", "metadata_after", chunkfs.ErrCorrupt}
	}
	for i, identity := range after {
		if identity != before[i] {
			return &gcObjectReviewError{"source", "identity", chunkfs.ErrBusy}
		}
	}
	if !verifyApproved {
		copy(sources, actual)
	}
	return nil
}

// Run independent read checks within the caller's network permit limit.
// Join all workers before the caller can use the proof or start mutations.
func runCleanupChecks(ctx context.Context, count, workers int, check func(context.Context, int) error) error {
	run := func(ctx context.Context, start, step int) error {
		for i := start; i < count; i += step {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := check(ctx, i); err != nil {
				return err
			}
		}
		return nil
	}
	workers = min(workers, count)
	if workers <= 1 {
		if err := run(ctx, 0, 1); err != nil {
			return err
		}
		// Cancellation after the last successful check (or an empty
		// source set) must not turn a stale review into admission.
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var group sync.WaitGroup
	var fail sync.Once
	var firstError error
	for i := range workers {
		group.Go(func() {
			if err := run(ctx, i, workers); err != nil {
				fail.Do(func() {
					firstError = err
					cancel()
				})
			}
		})
	}
	group.Wait()
	if firstError != nil {
		return firstError
	}
	// All parallel readers may return nil just as the caller cancels.
	// A canceled observation cannot authorize mutation or publication.
	return ctx.Err()
}

var errCleanupReviewChanged = fmt.Errorf("cleanup review changed before admission: %w", chunkfs.ErrBusy)

// Whole-namespace snapshot checks remain mandatory. This is an optimistic
// preflight, not a scoped transaction or permission to mutate during GC.
// Caller holds ioMu. A changed observation has no persisted GC intent.
func validateCompletionGCObservationAdmitted(ctx context.Context, n *namespace, q *completionQueue, out completionGCPlan, checkJournal, checkFence func(context.Context) error) error {
	if err := checkFence(ctx); err != nil {
		return err
	}
	if err := n.completionGuard(); err != nil {
		return err
	}
	// Concurrent producers/metadata edits invalidate the observation, not
	// silently weaken its dependency list. No saved plan exists on failure.
	_, after, err := q.reviewJobs(ctx)
	if err != nil {
		return err
	}
	if after != out.QueueSHA256 || len(n.volumes) != len(out.Manifests) {
		return errCleanupReviewChanged
	}
	for id, v := range n.volumes {
		r, e := v.InspectReferencesWithLimit(out.referenceLimit())
		if e != nil {
			return e
		}
		if r.ManifestSHA256 != out.Manifests[id] {
			return errCleanupReviewChanged
		}
	}
	var current nsDisk
	if err = completionRead(n.statePath(), &current); err != nil {
		return err
	}
	digest, err := reviewDigest(current)
	if err != nil {
		return err
	}
	if digest != out.NamespaceSHA256 {
		return errCleanupReviewChanged
	}
	return checkJournal(ctx)
}

type gcContextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *gcContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

type gcObjectReviewError struct {
	kind, step string
	cause      error
}

func (e *gcObjectReviewError) Error() string { return "cleanup object review failed" }
func (e *gcObjectReviewError) Unwrap() error { return e.cause }

func reviewGCObject(ctx context.Context, inspect chunkfs.ObjectInspector, scope, backend, key string, size int64, expected string, read func(chunkfs.ObjectIdentity) (int64, string, error)) (out completionGCObject, err error) {
	kind, step := "other", "metadata_before"
	if strings.HasPrefix(key, "chunkfs/") {
		kind = "source"
	} else if strings.HasPrefix(key, "final/") || strings.HasPrefix(key, "files/") {
		kind = "final"
	}
	defer func() {
		var review *gcObjectReviewError
		if err != nil && !errors.As(err, &review) {
			err = &gcObjectReviewError{kind, step, err}
		}
	}()
	before, err := inspect.InspectObject(ctx, key)
	if err != nil {
		return out, err
	}
	if before.Size != size || before.ID < 0 || backend == "sberdisk" && before.ID <= 0 {
		return out, chunkfs.ErrCorrupt
	}
	step = "payload"
	n, hash, err := read(before)
	if err != nil {
		return out, err
	}
	if n != size || hash != expected {
		step = "integrity"
		return out, chunkfs.ErrCorrupt
	}
	step = "metadata_after"
	after, err := inspect.InspectObject(ctx, key)
	if err != nil {
		return out, err
	}
	if before != after {
		step = "identity"
		return out, chunkfs.ErrBusy
	}
	return reviewedGCObject(scope, key, expected, before), nil
}

func reviewedGCObject(scope, key, sha string, identity chunkfs.ObjectIdentity) completionGCObject {
	d := sha256.Sum256([]byte(scope + "\x00" + key))
	return completionGCObject{Key: key, PathDigest: hex.EncodeToString(d[:]), SHA256: sha, Identity: identity}
}

func checkGCReviewJournal(ctx context.Context, root, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	pending, err := sdk.ListSandboxPendingUploads(root, dir)
	if err != nil {
		return err
	}
	if len(pending) != 0 {
		return chunkfs.ErrPending
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".replacement") {
			return chunkfs.ErrPending
		}
	}
	return nil
}

func writeGCPlan(output string, plan completionGCPlan) (string, error) {
	validVersion := plan.Version == 1 || plan.Version == extendedGCReviewVersion
	if !validVersion || !validPublicationPlan(plan) || !plan.DryRun || plan.MutationAuthorized || !plan.RequiresFreshReview || !validCompletionHash(plan.InfoHash) || len(plan.Files) == 0 || len(plan.Files) > 128 || plan.SourceObjects > plan.referenceLimit() {
		return "", errNSInvalid
	}
	if !filepath.IsAbs(output) || privateDir(filepath.Dir(output)) != nil {
		return "", errNSInvalid
	}
	data, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if len(data) > 4<<20 {
		return "", chunkfs.ErrBudget
	}
	f, err := os.CreateTemp(filepath.Dir(output), ".gc-review-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return "", err
	}
	if err = os.Link(f.Name(), output); err != nil {
		return "", err
	}
	d, err := os.Open(filepath.Dir(output))
	if err != nil {
		return "", err
	}
	err = errors.Join(d.Sync(), d.Close())
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:]), nil
}

func runGCPlanAction(ctx context.Context, state, queue, mountpoint, hash, journal, output string, store chunkfs.Store, block, budget, total, maxLogical int64, policy networkPolicy, extendedReview bool) error {
	if !validCompletionHash(hash) || queue == "" || mountpoint == "" || output == "" {
		return errNSInvalid
	}
	for _, p := range []string{state, queue, journal, mountpoint} {
		if p != "" && (containedPath(output, p) || containedPath(p, output)) {
			return errNSInvalid
		}
	}
	if privateDir(filepath.Dir(output)) != nil {
		return errNSInvalid
	}
	if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
		return errNSInvalid
	}
	var disk nsDisk
	if err := completionRead(filepath.Join(state, "tree.json"), &disk); err != nil {
		return err
	}
	if !validCompletionDisk(disk) || disk.Version != 2 && disk.Version != 3 || disk.CompletionQueue != filepath.Clean(queue) {
		return errNSCompletionRequired
	}
	check := func(ctx context.Context) error {
		if disk.Backend == "sberdisk" {
			return checkGCReviewJournal(ctx, disk.Scope, journal)
		}
		return ctx.Err()
	}
	if err := check(ctx); err != nil {
		return err
	}
	n, err := openNamespaceForReview(state, store, block, budget, total, maxLogical, true, policy)
	if err != nil {
		return err
	}
	defer n.close()
	q, err := openCompletionQueueForReview(queue)
	if err != nil {
		return err
	}
	var binding completionBinding
	if err = completionRead(filepath.Join(queue, "binding.json"), &binding); err != nil || binding.Version != completionBindingVersion {
		return errNSCompletionRequired
	}
	if err = q.prepare(ctx, n, mountpoint); err != nil {
		return err
	}
	proofStore, err := chunkfs.NewNetworkStore(store, n.networkBudget, block)
	if err != nil {
		return err
	}
	ledger, _ := store.(*chunkfs.TransferBudget)
	plan, err := planCompletionGCReview(ctx, n, q, hash, proofStore, check, q.gcFence, n.gcReviewWorkers(), extendedReview, ledger)
	if err != nil {
		return err
	}
	digest, err := writeGCPlan(output, plan)
	if err != nil {
		return err
	}
	fmt.Printf("CHUNKFS_GC_PLAN_READONLY_PASS files=%d source_objects=%d source_bytes=%d final_bytes=%d plan_sha256=%s mutation_authorized=false\n", len(plan.Files), plan.SourceObjects, plan.SourceBytes, plan.FinalBytes, digest)
	return nil
}
