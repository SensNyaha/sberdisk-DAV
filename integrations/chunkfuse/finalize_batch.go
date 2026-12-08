//go:build linux

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// Batch completion is per file, not atomic across files. Existing durable
// final intents remain authoritative after partial failure; no POST is replayed.
type finalBatchEntry struct {
	File   string `json:"file"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

var errFinalBatchSourceTimeout = errors.New("final batch stopped on a signed source GET before any final intent")

func finalSourceTimedOut(err error) bool {
	return (errors.Is(err, chunkfs.ErrFinalSourceVerification) || errors.Is(err, chunkfs.ErrFinalBodyPreparation)) &&
		errors.Is(err, chunkfs.ErrSignedBlockReadTimeout) && !errors.Is(err, chunkfs.ErrPending) &&
		!errors.Is(err, chunkfs.ErrBudget) && !errors.Is(err, chunkfs.ErrCorrupt) && !errors.Is(err, context.Canceled)
}

func readFinalBatch(file string) ([]finalBatchEntry, error) {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() <= 0 || info.Size() > 128<<10 {
		return nil, errors.New("batch manifest must be a private regular file of at most 128 KiB")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var entries []finalBatchEntry
	d := json.NewDecoder(io.LimitReader(f, (128<<10)+1))
	d.DisallowUnknownFields()
	if d.Decode(&entries) != nil {
		return nil, errors.New("invalid batch manifest JSON")
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("trailing batch manifest data")
	}
	if err := validateFinalBatch(entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func validateFinalBatch(entries []finalBatchEntry) error {
	if len(entries) < 1 || len(entries) > 128 {
		return errors.New("batch requires 1..128 files")
	}
	seen := make(map[string]bool)
	for _, e := range entries {
		if e.File == "" || strings.HasPrefix(e.File, "/") || strings.Contains(e.File, "\\") || seen[e.File] || e.Size < 0 {
			return errors.New("invalid or repeated batch file")
		}
		for _, part := range strings.Split(e.File, "/") {
			if !validName(part) {
				return errors.New("invalid batch path component")
			}
		}
		sha, err := hex.DecodeString(e.SHA256)
		if err != nil || len(sha) != 32 || e.SHA256 != strings.ToLower(e.SHA256) {
			return errors.New("batch requires independent lowercase SHA256 values")
		}
		seen[e.File] = true
	}
	return nil
}

func finalizeBatch(ctx context.Context, ns *namespace, entries []finalBatchEntry) error {
	if ctx == nil || ns == nil {
		return chunkfs.ErrInvalid
	}
	if err := ns.completionGuard(); err != nil {
		return err
	}
	if err := validateFinalBatch(entries); err != nil {
		return err
	}
	publication := ns.publicationPrefix != ""
	admitted := false
	if publication {
		ns.ioMu.Lock()
		admitted = true
		defer func() {
			if admitted {
				ns.ioMu.Unlock()
			}
		}()
		if err := ns.publicationBatchGuard(ctx); err != nil {
			return err
		}
	}
	type job struct {
		volume *chunkfs.Volume
		key    string
		entry  finalBatchEntry
	}
	jobs := make([]job, 0, len(entries))
	noFinalState := publication
	// Resolve and check the entire batch before any source GET or final intent.
	// Sealed ordinary large sources can use their acknowledged local records.
	// This action never flushes records into separate cloud objects.
	for i, e := range entries {
		parent := nsRoot
		for _, name := range strings.Split(e.File, "/") {
			item, ok := ns.child(parent, name)
			if !ok {
				return fmt.Errorf("batch item %d missing", i)
			}
			parent = item.ID
		}
		v := ns.volume(parent)
		if v == nil || v.Size() != e.Size || !ns.completionSourceReady(v) {
			return fmt.Errorf("batch item %d must be a clean, complete file", i)
		}
		key := ns.publicationKey(e.File, v)
		if publication {
			ns.mu.Lock()
			seal, sealed := ns.completionSeals[parent], ns.sealed[parent]
			ns.mu.Unlock()
			if !sealed || seal != (namespaceCompletionSeal{ID: parent, Size: e.Size, SHA256: e.SHA256}) {
				return errNSCompletionRequired
			}
			if bound := v.PublicationKey(); bound != "" && bound != key {
				return errNSInvalid
			}
		}
		if len(key) >= 256 || ns.backend == "sberdisk" && len(key) > 220 {
			return fmt.Errorf("batch item %d final object name exceeds backend limit", i)
		}
		if f, ok := v.FinalState(); ok {
			noFinalState = false
			if !f.Verified || f.Key != key || f.Size != e.Size || f.SHA256 != e.SHA256 {
				return fmt.Errorf("batch item %d has an unresolved or different final intent", i)
			}
		}
		jobs = append(jobs, job{v, key, e})
	}
	// Fit each group to the existing reservation policy, with at most two
	// files. Larger-block strategies run singly when a pair cannot fit.
	used, limit, _, _ := ns.finalRAMBudget.Stats()
	if used != 0 {
		return chunkfs.ErrBusy
	}
	for _, j := range jobs {
		if j.volume.FinalRAMBytes() > limit {
			return chunkfs.ErrBudget
		}
	}
	if publication {
		// All local paths/seals/resource limits precede any route binding.
		// Bind before releasing admission, then perform only GET preflight
		// outside ioMu so disjoint clients retain progress after sealing.
		for _, j := range jobs {
			bind := j.volume.BindPublication
			if j.volume.StageBytes() != 0 {
				bind = j.volume.BindStagedPublication
			}
			if err := bind(ctx, j.key); err != nil {
				return err
			}
		}
		if err := ns.validatePublicationRoutes(); err != nil {
			return err
		}
		ns.ioMu.Unlock()
		admitted = false
		store, ok := ns.store.(chunkfs.PublicationStore)
		if !ok {
			return chunkfs.ErrInvalid
		}
		for _, j := range jobs {
			_, existing := j.volume.FinalState()
			proof := chunkfs.Publication{VolumeID: j.volume.VolumeID(), Key: j.key, Size: j.entry.Size, SHA256: j.entry.SHA256}
			if err := store.PreflightPublication(ctx, proof, existing); err != nil {
				return err
			}
		}
	}
	for at := 0; at < len(jobs); {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := at + 1
		if end < len(jobs) && jobs[at].volume.FinalRAMBytes() <= limit-jobs[end].volume.FinalRAMBytes() {
			end++
		}
		done := make(chan error, end-at)
		for i := at; i < end; i++ {
			j, index := jobs[i], i
			go func() {
				err := j.volume.Finalize(ctx, j.key, j.entry.Size, j.entry.SHA256)
				if err != nil {
					logFinalSourceFailure(err)
					err = fmt.Errorf("batch item %d: %w", index, err)
				}
				done <- err
			}()
		}
		var failure error
		// Only the first group can prove that no earlier finalizer ran.
		// Every member of that group must fail before its own final intent.
		allTimedOutBeforeIntent := at == 0 && noFinalState
		for i := at; i < end; i++ {
			err := <-done
			allTimedOutBeforeIntent = allTimedOutBeforeIntent && finalSourceTimedOut(err)
			failure = errors.Join(failure, err)
		}
		if failure != nil {
			if allTimedOutBeforeIntent {
				return errors.Join(errFinalBatchSourceTimeout, failure)
			}
			return failure
		}
		at = end
	}
	return nil
}

func runBatchAction(ctx context.Context, state string, store chunkfs.Store, entries []finalBatchEntry, block, budget, totalBudget, maxLogical int64, network networkPolicy) error {
	ns, err := openNamespaceWithConfig(state, store, block, budget, totalBudget, maxLogical, network)
	if err != nil {
		return err
	}
	defer ns.close()
	defer func() {
		used, limit, active, peak := ns.finalRAMBudget.Stats()
		fmt.Printf("CHUNKFS_BATCH_RESOURCE_STATS reserved_peak_bytes=%d reserved_now_bytes=%d reservation_limit_bytes=%d active_gets=%d peak_gets=%d\n", ns.finalRAMBudget.PeakBytes(), used, limit, active, peak)
	}()
	if err := finalizeBatch(ctx, ns, entries); err != nil {
		return err
	}
	fmt.Printf("CHUNKFS_BATCH_FINALS_INDEPENDENTLY_VERIFIED files=%d\n", len(entries))
	return nil
}
