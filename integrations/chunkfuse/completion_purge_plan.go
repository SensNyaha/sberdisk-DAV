//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const purgeObservationBatchSize = 64

type completionPurgePlan struct {
	Version                                         int
	DryRun, MutationAuthorized, RequiresFreshReview bool
	CreatedAt                                       time.Time
	Backend, Scope, State, Queue, QueueID           string
	GCReceiptsSHA256, PurgeHistorySHA256            string
	Contexts                                        []completionGCPlan   // fresh final-only reviews; no live source references
	Sources                                         []completionGCObject // exact historical owned IDs, never basename guesses
	SourceObjects                                   int
	SourceBytes, FinalBytes                         int64
	Quota                                           chunkfs.QuotaSnapshot // observation only; not a target authorization/fingerprint
}

func (p completionPurgePlan) sourceMap() map[string]completionGCObject {
	m := map[string]completionGCObject{}
	for _, s := range p.Sources {
		m[s.Key] = s
	}
	return m
}
func (p completionPurgePlan) valid() bool {
	if !p.Quota.Valid() {
		return false
	}
	if p.Version != 1 || !p.DryRun || p.MutationAuthorized || !p.RequiresFreshReview || p.Backend != "sberdisk" || !filepath.IsAbs(p.State) || !filepath.IsAbs(p.Queue) || !validGCSHA(p.GCReceiptsSHA256) || !validGCSHA(p.PurgeHistorySHA256) || len(p.Contexts) == 0 || len(p.Contexts) > 64 || len(p.Sources) == 0 || len(p.Sources) > chunkfs.MaxCleanupReviewReferences || p.SourceObjects != len(p.Sources) {
		return false
	}
	files, finalBytes, sourceBytes := 0, int64(0), int64(0)
	volumes := map[string]bool{}
	ids := map[int64]bool{}
	keys := map[string]bool{}
	hashes := map[string]bool{}
	for _, c := range p.Contexts {
		if c.Version != 1 || !validPublicationPlan(c) || !c.DryRun || c.MutationAuthorized || !c.RequiresFreshReview || c.Backend != p.Backend || c.Scope != p.Scope || c.State != p.State || c.Queue != p.Queue || c.QueueID != p.QueueID || !validCompletionHash(c.InfoHash) || hashes[c.InfoHash] || c.SourceObjects != 0 || c.SourceBytes != 0 || len(c.Files) == 0 {
			return false
		}
		hashes[c.InfoHash] = true
		for _, f := range c.Files {
			if len(f.Sources) != 0 || volumes[f.VolumeID] || !isHexID(f.ID) || !isHexID(f.VolumeID) || f.Final.Identity.ID <= 0 || ids[f.Final.Identity.ID] || f.Final.Identity.Size < 0 || f.Final.Identity.Size > reviewedFinalCeiling(c) || !validGCSHA(f.Final.SHA256) {
				return false
			}
			volumes[f.VolumeID] = true
			ids[f.Final.Identity.ID] = true
			files++
			finalBytes += f.Final.Identity.Size
		}
	}
	if files > 128 {
		return false
	}
	for _, s := range p.Sources {
		parts := strings.Split(s.Key, "/")
		if len(parts) != 3 || !volumes[parts[1]] || !reviewSourceKey(s.Key, parts[1]) || keys[s.Key] || s.Identity.ID <= 0 || ids[s.Identity.ID] || s.Identity.Size <= 0 || s.Identity.Size > 16<<20 || !validGCSHA(s.SHA256) {
			return false
		}
		d := sha256.Sum256([]byte(p.Scope + "\x00" + s.Key))
		if hex.EncodeToString(d[:]) != s.PathDigest {
			return false
		}
		keys[s.Key] = true
		ids[s.Identity.ID] = true
		sourceBytes += s.Identity.Size
	}
	return finalBytes == p.FinalBytes && sourceBytes == p.SourceBytes
}
func purgePlanBytes(p completionPurgePlan) ([]byte, error) {
	b, e := json.MarshalIndent(p, "", "  ")
	return append(b, '\n'), e
}
func purgePlanSHA(p completionPurgePlan) (string, error) {
	b, e := purgePlanBytes(p)
	if e != nil {
		return "", e
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:]), nil
}
func normalizePurgePlan(p completionPurgePlan, queueSHA string) completionPurgePlan {
	p.CreatedAt = time.Time{}
	p.Quota = chunkfs.QuotaSnapshot{}
	p.Contexts = append([]completionGCPlan(nil), p.Contexts...)
	for i := range p.Contexts {
		p.Contexts[i].CreatedAt = time.Time{}
		if queueSHA != "" {
			p.Contexts[i].QueueSHA256 = queueSHA
		}
	}
	return p
}
func readApprovedPurgePlan(file, sha string) (completionPurgePlan, error) {
	var p completionPurgePlan
	if !validGCSHA(sha) {
		return p, errNSInvalid
	}
	if err := completionRead(file, &p); err != nil {
		return p, err
	}
	f, err := os.Open(file)
	if err != nil {
		return p, err
	}
	b, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	closed := f.Close()
	h := sha256.Sum256(b)
	canonical, e := purgePlanSHA(p)
	if err != nil || closed != nil || len(b) > 4<<20 || e != nil || canonical != sha || hex.EncodeToString(h[:]) != sha || !p.valid() {
		return completionPurgePlan{}, errNSInvalid
	}
	return p, nil
}
func writePurgePlan(file string, p completionPurgePlan) (string, error) {
	if !p.valid() || !filepath.IsAbs(file) || privateDir(filepath.Dir(file)) != nil {
		return "", errNSInvalid
	}
	b, err := purgePlanBytes(p)
	if err != nil || len(b) > 4<<20 {
		return "", chunkfs.ErrBudget
	}
	f, err := os.CreateTemp(filepath.Dir(file), ".purge-review-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return "", err
	}
	if err = os.Link(f.Name(), file); err != nil {
		return "", err
	}
	d, err := os.Open(filepath.Dir(file))
	if err != nil {
		return "", err
	}
	if err = errors.Join(d.Sync(), d.Close()); err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// Settled GC receipts supply confirmed candidates. Retained sources remain
// referenced and ineligible. Completed purge history excludes prior IDs;
// never scan all Trash.
func (q *completionQueue) purgeInputs(ctx context.Context, exclude string) ([]completionGCTx, string, string, map[string]completionGCObject, error) {
	var gcs []completionGCTx
	var gcSHA, historySHA string
	purged := map[string]completionGCObject{}
	err := q.locked(ctx, func() error {
		if err := q.checkSourceGCFenceLocked(); err != nil {
			return err
		}
		var err error
		gcs, err = q.gcReceiptsLocked()
		if err != nil {
			return err
		}
		all := map[string]completionGCObject{}
		for _, tx := range gcs {
			if !tx.settled() {
				return chunkfs.ErrPending
			}
			for k, s := range tx.sources() {
				// A terminal retained source remains referenced by its Volume and
				// is deliberately ineligible for permanent purge.
				if tx.Attempts[k] == "retained" {
					continue
				}
				if tx.Attempts[k] != "confirmed" {
					return chunkfs.ErrPending
				}
				if old, ok := all[k]; ok && old != s {
					return errNSInvalid
				}
				all[k] = s
			}
		}
		gcSHA, err = reviewDigest(gcs)
		if err != nil {
			return err
		}
		txs, err := q.purgeReceiptsLocked()
		if err != nil {
			return err
		}
		var history []completionPurgeTx
		for _, tx := range txs {
			if tx.PlanSHA256 == exclude {
				continue
			}
			if tx.Phase != "complete" {
				return chunkfs.ErrBusy
			}
			for _, s := range tx.Plan.Sources {
				if all[s.Key] != s {
					return errNSInvalid
				}
				if _, dup := purged[s.Key]; dup {
					return errNSInvalid
				}
				purged[s.Key] = s
			}
			history = append(history, tx)
		}
		historySHA, err = reviewDigest(history)
		return err
	})
	return gcs, gcSHA, historySHA, purged, err
}
func checkPurgeJournal(ctx context.Context, root, dir string, allowed map[string]bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	pending, err := sdk.ListSandboxPendingUploads(root, dir)
	if err != nil {
		return err
	}
	if len(pending) > chunkfs.MaxCleanupReviewReferences {
		return chunkfs.ErrBudget
	}
	for _, p := range pending {
		if !allowed[p.PathDigest] {
			return chunkfs.ErrPending
		}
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
func collectPurgeStates(ctx context.Context, p completionPurgePlan, s chunkfs.OwnedPurgeStore, journal string, workers int, attempts map[string]string) (map[string]sdk.PurgeObservation, error) {
	batch, capable := s.(chunkfs.UntouchedPurgeBatchInspector)
	useBatch := capable && batch.SupportsUntouchedPurgeBatch()
	confirmedBatch, confirmedCapable := s.(chunkfs.ConfirmedPurgeBatchInspector)
	useConfirmedBatch := confirmedCapable && confirmedBatch.SupportsConfirmedPurgeBatch()
	var individual []completionGCObject
	var untouched, confirmed []chunkfs.GCRemovalTarget
	for _, source := range p.Sources {
		state := attempts[source.Key]
		target := chunkfs.GCRemovalTarget{Key: source.Key, Identity: source.Identity}
		switch {
		case useBatch && state == "":
			untouched = append(untouched, target)
		case useConfirmedBatch && state == "confirmed":
			confirmed = append(confirmed, target)
		default:
			individual = append(individual, source)
		}
	}
	observations := make([]sdk.PurgeObservation, len(individual))
	err := runCleanupChecks(ctx, len(individual), workers, func(ctx context.Context, i int) error {
		target := individual[i]
		obs, err := s.InspectOwnedPurge(ctx, target.Key, target.Identity, journal)
		if err != nil {
			return err
		}
		observations[i] = obs
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]sdk.PurgeObservation, len(p.Sources))
	for i, target := range individual {
		out[target.Key] = observations[i]
	}
	collect := func(group []chunkfs.GCRemovalTarget, inspect func(context.Context, []chunkfs.GCRemovalTarget, string) ([]sdk.PurgeObservation, error)) error {
		for start := 0; start < len(group); start += purgeObservationBatchSize {
			if err := ctx.Err(); err != nil {
				return err
			}
			targets := group[start:min(start+purgeObservationBatchSize, len(group))]
			page, err := inspect(ctx, targets, journal)
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if len(page) != len(targets) {
				return chunkfs.ErrCorrupt
			}
			for i, target := range targets {
				out[target.Key] = page[i]
			}
		}
		return nil
	}
	if len(untouched) > 0 {
		if err := collect(untouched, batch.InspectUntouchedPurgeBatch); err != nil {
			return nil, err
		}
	}
	if len(confirmed) > 0 {
		if err := collect(confirmed, confirmedBatch.InspectConfirmedPurgeBatch); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
func purgeJournalCheck(p completionPurgePlan, journal string, attempts map[string]string, states map[string]sdk.PurgeObservation) func(context.Context) error {
	allowed := map[string]bool{}
	for key, obs := range states {
		if attempts[key] != "" && obs.PendingRecorded && validGCSHA(obs.PendingPathDigest) {
			allowed[obs.PendingPathDigest] = true
		}
	}
	return func(ctx context.Context) error { return checkPurgeJournal(ctx, p.Scope, journal, allowed) }
}

func validatePurgeFrames(ctx context.Context, n *namespace, q *completionQueue, p completionPurgePlan, queueSHA string) error {
	if len(p.Contexts) == 0 {
		return errNSInvalid
	}
	first := p.Contexts[0]
	if queueSHA == "" {
		queueSHA = first.QueueSHA256
	}
	_, current, err := q.reviewJobs(ctx)
	if err != nil {
		return err
	}
	if current != queueSHA {
		return chunkfs.ErrBusy
	}
	var disk nsDisk
	if err = completionRead(n.statePath(), &disk); err != nil {
		return err
	}
	digest, err := reviewDigest(disk)
	if err != nil {
		return err
	}
	if digest != first.NamespaceSHA256 {
		return chunkfs.ErrBusy
	}
	dir, err := os.Open(filepath.Join(n.dir, "volumes"))
	if err != nil {
		return err
	}
	entries, err := dir.ReadDir(cleanupPlanMaxVolumes + 1)
	closed := dir.Close()
	if err != nil && !errors.Is(err, io.EOF) || closed != nil || len(entries) != len(n.volumes) || len(entries) != len(first.Manifests) {
		return errNSInvalid
	}
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || n.volumes[e.Name()] == nil {
			return errNSInvalid
		}
	}
	for id, v := range n.volumes {
		memory, e := v.InspectReferences()
		if e != nil {
			return e
		}
		persisted, e := v.PersistedManifestSHA256()
		if e != nil {
			return e
		}
		if memory.ManifestSHA256 != first.Manifests[id] || persisted != first.Manifests[id] {
			return chunkfs.ErrBusy
		}
	}
	return nil
}

func reviewCompletionPurge(ctx context.Context, n *namespace, q *completionQueue, proof chunkfs.Store, check func(context.Context) error, exclude string) (completionPurgePlan, error) {
	var out completionPurgePlan
	if ctx == nil || n == nil || q == nil || proof == nil || check == nil || n.backend != "sberdisk" {
		return out, errNSInvalid
	}
	if err := check(ctx); err != nil {
		return out, err
	}
	gcs, gcSHA, historySHA, purged, err := q.purgeInputs(ctx, exclude)
	if err != nil {
		return out, err
	}
	selected := map[string]completionGCTx{}
	sources := map[string]completionGCObject{}
	for _, tx := range gcs {
		// A terminal retained transaction is settled enough to allow unrelated
		// cleanup, but its source set is deliberately outside purge authority.
		// In particular, its final remains GCDone=false while one source is
		// retained, so attempting to build a purge context for that transaction
		// would block every independent completed job in the same queue.
		if tx.Phase == "retained" {
			continue
		}
		needed := false
		for key, s := range tx.sources() {
			if _, done := purged[key]; !done {
				if _, dup := sources[key]; dup {
					return out, errNSInvalid
				}
				sources[key] = s
				needed = true
			}
		}
		if needed {
			if _, dup := selected[tx.Plan.InfoHash]; dup {
				return out, errNSInvalid
			}
			selected[tx.Plan.InfoHash] = tx
		}
	}
	if len(sources) == 0 || len(sources) > chunkfs.MaxCleanupReviewReferences {
		return out, errNSInvalid
	}
	var hashes []string
	for hash := range selected {
		hashes = append(hashes, hash)
	}
	sort.Strings(hashes)
	out = completionPurgePlan{Version: 1, DryRun: true, RequiresFreshReview: true, CreatedAt: time.Now().UTC(), Backend: n.backend, Scope: n.scope, State: n.dir, Queue: q.dir, QueueID: n.completionQueueID, GCReceiptsSHA256: gcSHA, PurgeHistorySHA256: historySHA}
	for _, hash := range hashes {
		old := selected[hash]
		for _, f := range old.Plan.Files {
			v, id, e := n.completionVolume(f.File)
			if e != nil || id != f.ID {
				return completionPurgePlan{}, errNSInvalid
			}
			r, e := v.InspectReferences()
			if e != nil || r.Final == nil || !r.Final.GCDone || !r.Final.Pruning || len(r.References) != 0 {
				return completionPurgePlan{}, chunkfs.ErrPending
			}
		}
		fresh, e := planCompletionGCWithFence(ctx, n, q, hash, proof, check, q.sourceGCFence)
		if e != nil {
			return completionPurgePlan{}, e
		}
		if fresh.SourceObjects != 0 || len(fresh.Files) != len(old.Plan.Files) {
			return completionPurgePlan{}, chunkfs.ErrPending
		}
		for i, file := range fresh.Files {
			previous := old.Plan.Files[i]
			previous.Sources = nil
			if !reflect.DeepEqual(file, previous) {
				return completionPurgePlan{}, chunkfs.ErrBusy
			}
		}
		if len(out.Contexts) > 0 {
			first := out.Contexts[0]
			if fresh.NamespaceSHA256 != first.NamespaceSHA256 || fresh.QueueSHA256 != first.QueueSHA256 || !reflect.DeepEqual(fresh.Manifests, first.Manifests) {
				return completionPurgePlan{}, chunkfs.ErrBusy
			}
		}
		out.Contexts = append(out.Contexts, fresh)
		out.FinalBytes += fresh.FinalBytes
	}
	for _, v := range n.volumes {
		r, e := v.InspectReferences()
		if e != nil {
			return completionPurgePlan{}, e
		}
		for _, ref := range r.References {
			if _, dep := sources[ref.Key]; dep {
				return completionPurgePlan{}, chunkfs.ErrBusy
			}
		}
	}
	for _, s := range sources {
		out.Sources = append(out.Sources, s)
		out.SourceBytes += s.Identity.Size
	}
	sort.Slice(out.Sources, func(i, j int) bool { return out.Sources[i].Key < out.Sources[j].Key })
	out.SourceObjects = len(out.Sources)
	store, ok := proof.(chunkfs.OwnedPurgeStore)
	if !ok {
		return completionPurgePlan{}, chunkfs.ErrInvalid
	}
	quotaCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	out.Quota, err = store.ReadQuota(quotaCtx)
	cancel()
	if err != nil {
		return completionPurgePlan{}, err
	}
	_, gcAfter, historyAfter, _, err := q.purgeInputs(ctx, exclude)
	if err != nil {
		return completionPurgePlan{}, err
	}
	if gcAfter != gcSHA || historyAfter != historySHA {
		return completionPurgePlan{}, chunkfs.ErrBusy
	}
	if err = check(ctx); err != nil {
		return completionPurgePlan{}, err
	}
	if !out.valid() {
		return completionPurgePlan{}, errNSInvalid
	}
	if err = validatePurgeFrames(ctx, n, q, out, ""); err != nil {
		return completionPurgePlan{}, err
	}
	return out, nil
}

func planCompletionPurge(ctx context.Context, n *namespace, q *completionQueue, proof chunkfs.Store, journal string) (completionPurgePlan, error) {
	if err := q.gcFence(ctx); err != nil {
		return completionPurgePlan{}, err
	}
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, n.scope, journal) }
	p, err := reviewCompletionPurge(ctx, n, q, proof, check, "")
	if err != nil {
		return p, err
	}
	store, ok := proof.(chunkfs.OwnedPurgeStore)
	if !ok {
		return completionPurgePlan{}, chunkfs.ErrInvalid
	}
	states, err := collectPurgeStates(ctx, p, store, journal, n.gcReviewWorkers(), nil)
	if err != nil {
		return completionPurgePlan{}, err
	}
	for _, obs := range states {
		if !chunkfs.UntouchedOwnedPurge(obs) {
			return completionPurgePlan{}, chunkfs.ErrPending
		}
	}
	if err = check(ctx); err != nil {
		return completionPurgePlan{}, err
	}
	if err = validatePurgeFrames(ctx, n, q, p, ""); err != nil {
		return completionPurgePlan{}, err
	}
	return p, nil
}
