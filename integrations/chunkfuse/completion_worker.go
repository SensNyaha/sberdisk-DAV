//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

const (
	completionPollInterval = 500 * time.Millisecond
	completionPassTimeout  = 30 * time.Minute
)

var errCompletionStagingProgress = errors.New("completion staging advanced")
var errCompletionSourceChanged = errors.New("completion source changed during verification")
var errCompletionStateUnavailable = errors.New("cannot persist completion job state")
var errCompletionRecordInvalid = errors.New("completion job record requires review")

func completionVerificationRequiresReview(err error) bool {
	return errors.Is(err, chunkfs.ErrPending) || errors.Is(err, chunkfs.ErrCorrupt) ||
		errors.Is(err, chunkfs.ErrInvalid) || errors.Is(err, errNSInvalid) || errors.Is(err, errNSMissing)
}

func (n *namespace) completionVolume(file string) (*chunkfs.Volume, string, error) {
	id := nsRoot
	for _, part := range strings.Split(file, "/") {
		entry, ok := n.child(id, part)
		if !ok {
			return nil, "", errNSMissing
		}
		id = entry.ID
	}
	v := n.volume(id)
	if v == nil {
		return nil, "", errNSInvalid
	}
	return v, id, nil
}

// Reads bounded streams directly from the owner namespace, NOT from the
// mounted path (which could deadlock on a waiting FUSE mutation). Piece
// verification crosses file boundaries, SHA256 is computed per file.
func (n *namespace) verifyCompletion(ctx context.Context, meta completionTorrent, separatePhases bool) ([]completionEntry, error) {
	vols := make([]*chunkfs.Volume, len(meta.Files))
	entries := make([]completionEntry, len(meta.Files))
	for i, f := range meta.Files {
		v, id, err := n.completionVolume(f.File)
		if err != nil {
			return nil, err
		}
		if v.Size() != f.Size || v.HasPending() {
			return nil, chunkfs.ErrPending
		}
		if _, exists := v.FinalState(); exists {
			return nil, chunkfs.ErrPending
		}
		if v.StageBytes() != 0 {
			n.mu.Lock()
			sealed := n.sealed[id]
			n.mu.Unlock()
			if sealed {
				return nil, chunkfs.ErrPending
			}
		}
		vols[i] = v
		entries[i] = completionEntry{File: f.File, Size: f.Size, ID: id}
	}
	// For bounded jobs, reject false completion before consuming cloud PUTs.
	// Large ordinary files use their sealed staged source after verification.
	const stagedPreflightMaxBytes int64 = 4 << 20
	var total int64
	var staged bool
	for _, v := range vols {
		if v.Size() > stagedPreflightMaxBytes-total {
			total = stagedPreflightMaxBytes + 1
			break
		}
		total += v.Size()
		staged = staged || v.StageBytes() != 0
	}
	if staged && total <= stagedPreflightMaxBytes {
		if err := readCompletionPieces(ctx, meta, vols, entries, true); err != nil {
			return nil, err
		}
	}
	// Only flush existing acknowledged bytes after the whole layout preflight.
	yieldAt := time.Now().Add(completionPollInterval)
	stagingAdvanced := false
	includeStaging := false
	stagedRoom := n.sealedStageRoom()
	for _, v := range vols {
		keep := int64(0)
		stagedPublication := n.canPublishStaging(v)
		if stagedPublication {
			keep = stagedRoom
		}
		for before := v.StageBytes(); before > keep; {
			turnLimit := keep
			if separatePhases {
				// One block can outlast a scheduling turn. Let its durable
				// write finish, then release namespace admission before more.
				turnLimit = before - 1
			}
			if err := v.FlushStaged(ctx, turnLimit); err != nil {
				if separatePhases && stagingAdvanced && err == context.DeadlineExceeded && ctx.Err() == context.DeadlineExceeded && !v.HasPending() {
					return nil, errCompletionStagingProgress
				}
				return nil, err
			}
			after := v.StageBytes()
			stagingAdvanced = stagingAdvanced || after < before
			if separatePhases && stagingAdvanced && (!time.Now().Before(yieldAt) || ctx.Err() == context.DeadlineExceeded) {
				return nil, errCompletionStagingProgress
			}
			before = after
		}
		if stagedPublication {
			remaining := v.StageBytes()
			includeStaging = includeStaging || remaining != 0
			stagedRoom -= remaining
		}
	}
	if separatePhases && stagingAdvanced {
		return nil, errCompletionStagingProgress
	}
	if !separatePhases {
		return entries, readCompletionPieces(ctx, meta, vols, entries, includeStaging)
	}
	// The mounted worker performs remote reads outside global write admission.
	// The caller still owns admission for staging and for committing a seal.
	revisions := make([]uint64, len(vols))
	revisionOf := (*chunkfs.Volume).VerificationRevision
	if includeStaging {
		revisionOf = (*chunkfs.Volume).StagedVerificationRevision
	}
	for i, v := range vols {
		revision, err := revisionOf(v)
		if err != nil {
			return nil, err
		}
		revisions[i] = revision
	}
	n.ioMu.Unlock()
	readErr := readCompletionPieces(ctx, meta, vols, entries, includeStaging)
	n.ioMu.Lock()
	if err := n.completionGuard(); err != nil {
		return nil, err
	}
	for i, entry := range entries {
		v, id, err := n.completionVolume(entry.File)
		if err != nil || id != entry.ID || v != vols[i] {
			return nil, errCompletionSourceChanged
		}
		revision, err := revisionOf(v)
		if err != nil || revision != revisions[i] {
			return nil, errCompletionSourceChanged
		}
	}
	return entries, readErr
}

func readCompletionPieces(ctx context.Context, meta completionTorrent, vols []*chunkfs.Volume, entries []completionEntry, includeStaging bool) error {
	piece, pieceBytes := 0, int64(0)
	torrentOffset := int64(0)
	ph := sha1.New()
	buf := make([]byte, 128<<10)
	for i, v := range vols {
		var r *chunkfs.Stream
		var err error
		if includeStaging {
			r, err = v.OpenStagedVerificationStream(ctx)
		} else {
			r, err = v.OpenVerificationStream(ctx)
		}
		if err != nil {
			return err
		}
		h := sha256.New()
		var count int64
		for {
			if err = ctx.Err(); err != nil {
				break
			}
			var nr int
			nr, err = r.Read(buf)
			if nr > 0 {
				count += int64(nr)
				h.Write(buf[:nr])
				for at := 0; at < nr; {
					take := min(int64(nr-at), meta.PieceLength-pieceBytes)
					ph.Write(buf[at : at+int(take)])
					pieceBytes += take
					at += int(take)
					if pieceBytes == meta.PieceLength {
						if piece >= len(meta.Hashes) || !bytes.Equal(ph.Sum(nil), meta.Hashes[piece][:]) {
							offset := torrentOffset + count - int64(nr) + int64(at) - meta.PieceLength
							err = &completionPieceMismatch{FileIndex: i, PieceIndex: piece, TorrentOffset: offset}
							break
						}
						piece++
						pieceBytes = 0
						ph.Reset()
					}
				}
			}
			if err != nil {
				break
			}
			if nr == 0 {
				err = io.ErrNoProgress
				break
			}
		}
		closeErr := r.Close()
		// A transport error or interrupted GET does not prove that source
		// bytes differ from the torrent. Preserve the original failure;
		// verified SHA/piece mismatches already carry ErrCorrupt themselves.
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrNoProgress) {
			return errors.Join(err, closeErr)
		}
		if !errors.Is(err, io.EOF) || closeErr != nil || count != meta.Files[i].Size {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return errors.Join(chunkfs.ErrCorrupt, err, closeErr)
		}
		entries[i].SHA256 = hex.EncodeToString(h.Sum(nil))
		torrentOffset += count
	}
	if pieceBytes > 0 {
		if piece >= len(meta.Hashes) || !bytes.Equal(ph.Sum(nil), meta.Hashes[piece][:]) {
			return &completionPieceMismatch{FileIndex: len(vols) - 1, PieceIndex: piece, TorrentOffset: torrentOffset - pieceBytes}
		}
		piece++
	}
	if piece != len(meta.Hashes) {
		return chunkfs.ErrCorrupt
	}
	return nil
}

type completionPieceMismatch struct {
	FileIndex, PieceIndex int
	TorrentOffset         int64
}

func (*completionPieceMismatch) Error() string { return "torrent piece hash mismatch" }
func (*completionPieceMismatch) Unwrap() error { return chunkfs.ErrCorrupt }

// Called under n.mu. Sealing a file also prevents moving/unlinking a parent
// directory or replacing a sealed destination while client FDs remain open.
func (n *namespace) hasCompletionSeal(id string) bool {
	for sealed := range n.sealed {
		for at := sealed; at != ""; {
			if at == id {
				return true
			}
			entry, ok := n.nodes[at]
			if !ok {
				break
			}
			at = entry.Parent
		}
	}
	return false
}

func (q *completionQueue) prepare(ctx context.Context, n *namespace, mountpoint string) error {
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
	n.mu.Lock()
	if n.completionQueue != "" {
		n.completionReady = false
	}
	if n.completionQueue != "" && n.completionQueue != filepath.Clean(q.dir) {
		n.mu.Unlock()
		return errNSCompletionRequired
	}
	boundID := n.completionQueueID
	n.mu.Unlock()
	if containedPath(q.dir, n.dir) || containedPath(n.dir, q.dir) || containedPath(q.dir, mountpoint) || containedPath(mountpoint, q.dir) {
		return errNSInvalid
	}
	b := completionBinding{Version: completionBindingVersion, State: filepath.Clean(n.dir), Backend: n.backend, Scope: n.scope, Mountpoint: filepath.Clean(mountpoint)}
	if n.publicationPrefix != "" {
		b.PublicationProtocol, b.PublicationPrefix = 1, n.publicationPrefix
	}
	if err := q.bind(ctx, b); err != nil {
		return err
	}
	return q.locked(ctx, func() error {
		identity, err := q.identityLocked(boundID == "")
		if err != nil || boundID != "" && boundID != identity {
			return errNSCompletionRequired
		}
		hashes, err := q.allHashes()
		if err != nil {
			return err
		}
		var allEntries []completionEntry
		for _, hash := range hashes {
			j, err := q.readJob(hash)
			if err != nil {
				return err
			}
			for _, e := range j.Entries {
				v, id, err := n.completionVolume(e.File)
				if err != nil || id != e.ID || v.Size() != e.Size {
					return errNSInvalid
				}
			}
			allEntries = append(allEntries, j.Entries...)
		}
		return n.attachCompletion(q.dir, identity, allEntries, q.reviewOnly)
	})
}

func (q *completionQueue) process(ctx context.Context, n *namespace, hash string) error {
	return q.processTracked(ctx, n, hash, nil, false)
}

func completionPassLimit(ordinary bool, files []completionFile) time.Duration {
	if !ordinary {
		return completionPassTimeout
	}
	// Each verification or publication pass gets time for the checked
	// metainfo size, capped across all files in the torrent.
	const intervalBytes int64 = 128 << 20
	const ceiling = chunkfs.MaxLivePublicationBytes
	var total int64
	for _, file := range files {
		total += min(file.Size, ceiling-total)
	}
	intervals := max(1, (total+intervalBytes-1)/intervalBytes)
	return time.Duration(intervals) * completionPassTimeout
}

// The worker reuses this result rather than rereading a potentially 2-MiB
// metainfo merely to discover whether idle/registered work needs archiving.
func (q *completionQueue) processTracked(ctx context.Context, n *namespace, hash string, complete *bool, separatePhases bool) error {
	if complete != nil {
		*complete = false
	}
	// Waiting for a producer's queue lock needs no write admission. The
	// namespace binding, source state and durable seal are checked below.
	var j completionJob
	queueCtx := ctx
	var cancelAdmission context.CancelFunc
	if separatePhases {
		queueCtx, cancelAdmission = context.WithTimeout(ctx, completionPassTimeout)
	}
	err := q.locked(queueCtx, func() error { var err error; j, err = q.readJob(hash); return err })
	if cancelAdmission != nil {
		cancelAdmission()
	}
	if err != nil {
		if errors.Is(err, errNSInvalid) || errors.Is(err, os.ErrNotExist) {
			return errors.Join(errCompletionRecordInvalid, err)
		}
		return err
	}

	n.ioMu.Lock()
	locked := true
	defer func() {
		if locked {
			n.ioMu.Unlock()
		}
	}()
	if err := n.completionGuard(); err != nil {
		return err
	}
	n.mu.Lock()
	sameQueue := n.completionQueue == filepath.Clean(q.dir)
	n.mu.Unlock()
	if !sameQueue {
		return errNSCompletionRequired
	}
	finished := j.State == "complete"
	if complete != nil {
		*complete = finished
	}
	var meta completionTorrent
	if !finished {
		if (j.State != "pending" && j.State != "verified" && j.State != "reconciling") || time.Now().Before(j.NotBefore) {
			return nil
		}
		meta, err = parseCompletionTorrent(j.Metainfo)
		if err != nil {
			return err
		}
	}
	if separatePhases {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, completionPassLimit(n.publicationPrefix != "", meta.Files))
		defer cancel()
	}
	if finished {
		n.ioMu.Unlock()
		locked = false
		return q.publishCleanupEvent(ctx, hash)
	}
	verifiedThisPass := j.State == "pending"
	if verifiedThisPass {
		before := j
		entries, err := n.verifyCompletion(ctx, meta, separatePhases)
		if errors.Is(err, errCompletionStagingProgress) {
			log.Print("CHUNKFS_COMPLETION_STAGING_PROGRESS")
			return nil
		}
		if err != nil {
			// A graceful worker shutdown during read-only verification is not a
			// failed completion attempt. Preserve the pending job so repeated
			// service restarts cannot exhaust its retry budget. Uncertain or
			// corrupt source state still follows the review/quarantine path.
			if errors.Is(err, context.Canceled) && errors.Is(ctx.Err(), context.Canceled) && !completionVerificationRequiresReview(err) {
				return err
			}
			logCompletionVerificationFailure(err)
			j.Attempts++
			if j.Attempts >= completionMaxFailedAttempts || completionVerificationRequiresReview(err) {
				j.State = "blocked"
			} else {
				j.NotBefore = time.Now().Add(time.Duration(1<<j.Attempts) * time.Second)
			}
			return q.saveFailedPass(ctx, before, j, err)
		}
		j.Entries, j.State = entries, "verified"
		// Durable seal before any final POST; restored before exposing a new mount.
		if err = q.saveJobIfCurrent(ctx, before, j); err != nil {
			return err
		}
	}
	// Persist/restore every target seal while mutations are still excluded.
	// The sealed volumes cannot change or be renamed/unlinked from here;
	// other files must not wait behind their remote final publication.
	if err = n.addCompletionSeals(j.Entries); err != nil {
		return err
	}
	// The mounted worker gives publication a fresh deadline on its next pass.
	// At this boundary the queue is durable and the verified files are sealed.
	if separatePhases && verifiedThisPass {
		return nil
	}
	n.ioMu.Unlock()
	locked = false
	if j.State == "reconciling" {
		return q.reconcilePublication(ctx, n, j)
	}
	batch := make([]finalBatchEntry, len(j.Entries))
	for i, e := range j.Entries {
		v, id, err := n.completionVolume(e.File)
		if err != nil || id != e.ID || v.Size() != e.Size {
			return errNSInvalid
		}
		if f, ok := v.FinalState(); ok && !f.Verified {
			// A crash can leave another durable intent before the worker
			// manages to save the reconciliation phase.
			if separatePhases && n.autoReconcilePublication && n.publicationPrefix != "" {
				return q.startPublicationReconciliation(ctx, j)
			}
			// Explicit retry/restart may observe a successful lost receipt.
			// RecoverFinal performs GET only. Missing/unknown results stay blocked.
			if err = v.RecoverFinal(ctx); err != nil {
				return q.block(ctx, j, err)
			}
		}
		batch[i] = finalBatchEntry{e.File, e.Size, e.SHA256}
	}
	if err = finalizeBatch(ctx, n, batch); err != nil {
		if separatePhases && n.autoReconcilePublication && n.publicationPrefix != "" {
			for _, e := range j.Entries {
				v, id, checkErr := n.completionVolume(e.File)
				if checkErr != nil || id != e.ID || v.Size() != e.Size {
					return q.block(ctx, j, errors.Join(err, errNSInvalid))
				}
				if f, ok := v.FinalState(); ok && !f.Verified {
					logProviderFailure(err)
					return q.startPublicationReconciliation(ctx, j)
				}
			}
		}
		retrySourceTimeout := n.publicationPrefix != "" && errors.Is(err, errFinalBatchSourceTimeout)
		// Network admission refusal happens before dispatch. Retry it with the
		// same durable backoff as a safe source timeout, but never let an
		// ErrPending/unknown upload result enter this branch.
		retryAdmissionBusy := errors.Is(err, chunkfs.ErrNetworkBusy) && !errors.Is(err, chunkfs.ErrPending)
		if separatePhases && ctx.Err() == nil && (retrySourceTimeout || retryAdmissionBusy) && j.Attempts < completionMaxFailedAttempts {
			before := j
			j.Attempts++
			if j.Attempts == completionMaxFailedAttempts {
				j.State = "blocked"
			} else {
				j.NotBefore = time.Now().Add(time.Duration(1<<j.Attempts) * time.Second)
			}
			if saveErr := q.saveJobAfterPass(ctx, before, j); saveErr != nil {
				return errors.Join(errCompletionStateUnavailable, err, saveErr)
			}
			if j.State == "blocked" {
				return err
			}
			if retryAdmissionBusy {
				log.Print("CHUNKFS_COMPLETION_NETWORK_ADMISSION_RETRY_SCHEDULED")
			} else {
				logProviderFailure(err)
				log.Print("CHUNKFS_COMPLETION_FINAL_SOURCE_RETRY_SCHEDULED")
			}
			return nil
		}
		return q.block(ctx, j, err)
	}
	j.State = "complete"
	if err = q.locked(ctx, func() error { return q.save(hash+".job", j, false) }); err != nil {
		return errors.Join(errCompletionStateUnavailable, err)
	}
	if complete != nil {
		*complete = true
	}
	if err = q.publishCleanupEvent(ctx, hash); err != nil {
		return err
	}
	log.Printf("CHUNKFS_COMPLETION_VERIFIED_FINALS files=%d", len(batch))
	return nil
}

func (q *completionQueue) saveJobIfCurrent(ctx context.Context, before, after completionJob) error {
	return q.locked(ctx, func() error {
		current, err := q.readJob(before.InfoHash)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, before) {
			return errNSBusy
		}
		if err := q.save(before.InfoHash+".job", after, false); err != nil {
			return errors.Join(errCompletionStateUnavailable, err)
		}
		return nil
	})
}

// Do not replay a possibly dispatched POST. Reconciliation may settle a
// provider-proven final, but absence (even hours later) is not expiry proof.
func (q *completionQueue) startPublicationReconciliation(ctx context.Context, j completionJob) error {
	before := j
	j.State, j.Attempts, j.NotBefore = "reconciling", 0, time.Now().Add(15*time.Second)
	if err := q.saveJobAfterPass(ctx, before, j); err != nil {
		return err
	}
	log.Print("CHUNKFS_COMPLETION_RECONCILIATION_SCHEDULED")
	return nil
}

func (q *completionQueue) reconcilePublication(ctx context.Context, n *namespace, j completionJob) error {
	before := j
	if n.publicationPrefix == "" {
		return q.block(ctx, j, errNSInvalid)
	}
	seenIntent := false
	for _, e := range j.Entries {
		v, id, err := n.completionVolume(e.File)
		if err != nil || id != e.ID || v.Size() != e.Size {
			return q.block(ctx, j, errNSInvalid)
		}
		if f, ok := v.FinalState(); ok {
			seenIntent = true
			if f.Size != e.Size || f.SHA256 != e.SHA256 || f.Key != n.publicationKey(e.File, v) {
				return q.block(ctx, j, errNSInvalid)
			}
			if f.Verified {
				continue
			}
			if err := v.RecoverFinal(ctx); err != nil {
				if errors.Is(ctx.Err(), context.Canceled) {
					return err // service shutdown cannot spend recovery attempts
				}
				j.Attempts++
				if j.Attempts >= completionMaxFailedAttempts || errors.Is(err, chunkfs.ErrCorrupt) {
					j.State = "blocked"
					return q.saveFailedPass(ctx, before, j, err)
				}
				j.NotBefore = time.Now().Add(time.Duration(j.Attempts*j.Attempts) * time.Minute)
				return q.saveJobAfterPass(ctx, before, j)
			}
		}
	}
	if !seenIntent {
		return q.block(ctx, j, errNSInvalid)
	}
	// A separate normal pass may publish other files without a prior intent.
	// This reconciliation pass itself performs no provider mutation.
	j.State, j.Attempts, j.NotBefore = "verified", 0, time.Time{}
	return q.saveJobAfterPass(ctx, before, j)
}

func (q *completionQueue) block(ctx context.Context, j completionJob, cause error) error {
	before := j
	j.State = "blocked"
	return q.saveFailedPass(ctx, before, j, cause)
}

func (q *completionQueue) saveFailedPass(ctx context.Context, before, after completionJob, cause error) error {
	if err := q.saveJobAfterPass(ctx, before, after); err != nil {
		return errors.Join(errCompletionStateUnavailable, cause, err)
	}
	return cause
}

func (q *completionQueue) saveJobAfterPass(ctx context.Context, before, after completionJob) error {
	// Keep the failure and retry limit durable after the pass expires.
	// The detached context is only for this bounded local queue commit.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return q.saveJobIfCurrent(saveCtx, before, after)
}
func (q *completionQueue) run(ctx context.Context, n *namespace) {
	if err := q.reconcileCleanupEvents(ctx); err != nil {
		log.Print("CHUNKFS_COMPLETION_CLEANUP_EVENTS_RETAINED_FOR_REVIEW")
		return
	}
	tick := time.NewTicker(completionPollInterval)
	defer tick.Stop()
	historyFull := false
	invalidRecords := make(map[string]bool)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		var hashes []string
		if err := q.locked(ctx, func() error { var err error; hashes, err = q.hashes(); return err }); err != nil {
			log.Print("CHUNKFS_COMPLETION_QUEUE_INVALID")
			return
		}
		activeHashes := make(map[string]struct{}, len(hashes))
		for _, hash := range hashes {
			activeHashes[hash] = struct{}{}
		}
		for hash := range invalidRecords {
			if _, active := activeHashes[hash]; !active {
				delete(invalidRecords, hash)
			}
		}
		for _, hash := range hashes {
			if ctx.Err() != nil {
				return
			}
			if invalidRecords[hash] {
				continue
			}
			complete := false
			err := q.processTracked(ctx, n, hash, &complete, true)
			if err != nil {
				if errors.Is(err, errCompletionRecordInvalid) {
					invalidRecords[hash] = true
					log.Print("CHUNKFS_COMPLETION_RECORD_INVALID_RETAINED_FOR_REVIEW")
					continue
				}
				if errors.Is(err, errCompletionCleanupFull) {
					log.Print("CHUNKFS_COMPLETION_CLEANUP_EVENTS_FULL")
					return // completed records remain; no half-second rescan storm
				}
				if complete {
					log.Print("CHUNKFS_COMPLETION_CLEANUP_EVENTS_RETAINED_FOR_REVIEW")
					return // do not repeatedly retry a corrupt/failed durable event
				}
				logProviderFailure(err)
				if errors.Is(err, errCompletionStateUnavailable) {
					log.Print("CHUNKFS_COMPLETION_STATE_UNAVAILABLE")
					return
				}
				if errors.Is(err, errCompletionSourceChanged) {
					log.Print("CHUNKFS_COMPLETION_SOURCE_CHANGED")
				}
				if errors.Is(err, chunkfs.ErrCorrupt) {
					log.Print("CHUNKFS_COMPLETION_SOURCE_INTEGRITY_FAILURE")
				}
				if errors.Is(err, context.DeadlineExceeded) {
					log.Print("CHUNKFS_COMPLETION_PASS_DEADLINE")
				}
				log.Print("CHUNKFS_COMPLETION_RETAINED_FOR_REVIEW")
			} else if complete && !historyFull {
				if err = q.archive(ctx, hash); err == nil {
					continue
				}
				if errors.Is(err, errCompletionHistoryFull) {
					historyFull = true // no half-second full-history rescan storm
					log.Print("CHUNKFS_COMPLETION_HISTORY_FULL")
				} else {
					log.Print("CHUNKFS_COMPLETION_HISTORY_RETAINED_FOR_REVIEW")
				}
			}
		}
		if q.cleanup != nil {
			if err := q.cleanup.ready(ctx, n, q); err != nil {
				logProviderFailure(err)
				logCleanupFailure(err)
				log.Print("CHUNKFS_COMPLETION_CLEANUP_STOPPED_RETAIN_POLICY_EVENT_INTENT")
				n.mu.Lock()
				frozen := n.poison
				n.mu.Unlock()
				if frozen {
					return
				}
			}
		}
		if q.ownerPurge != nil {
			if err := q.ownerPurge.ready(ctx, n, q); err != nil {
				logProviderFailure(err)
				logCleanupFailure(err)
				log.Print("CHUNKFS_OWNER_PURGE_STOPPED_RETAIN_POLICY_INTENT")
			}
		}

	}
}
