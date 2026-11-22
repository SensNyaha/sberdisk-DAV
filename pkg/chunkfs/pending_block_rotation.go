package chunkfs

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

const manifestWithSupersededBlocks = 3

// SupersededBlockIntent retains the generation of an unresolved upload and
// the exact SDK marker reviewed at rotation. Cleanup may not claim it.
type SupersededBlockIntent struct {
	Intent
	MarkerSHA256 string
}

// PendingBlockRotation is a local observation of one immutable intent.
// Applying it reserves a different generation without contacting the Store.
type PendingBlockRotation struct {
	VolumeID, ManifestSHA256 string
	Intent                   Intent
	NextKey                  string
	BlockBytes               int64
}

func immutableBlockKey(volumeID string, block int64, generation uint64) string {
	return fmt.Sprintf("chunkfs/%s/block-%012d-gen-%020d", volumeID, block, generation)
}

func (v *Volume) validateSupersededBlocks() error {
	if len(v.m.Superseded) == 0 {
		return nil
	}
	if len(v.m.Superseded) > MaxCleanupReviewReferences || v.m.Final != nil && (v.m.Final.Pruning || v.m.Final.GCDone || v.m.Final.GCKey != "") {
		return ErrInvalid
	}
	keys := make(map[string]bool, len(v.m.Superseded))
	var previous uint64
	for _, entry := range v.m.Superseded {
		prefix := fmt.Sprintf("chunkfs/%s/block-%012d-gen-", v.m.VolumeID, entry.Block)
		suffix, ok := strings.CutPrefix(entry.Key, prefix)
		generation, err := strconv.ParseUint(suffix, 10, 64)
		if entry.Block < 0 || !ok || len(suffix) != 20 || err != nil || generation <= previous || generation > v.m.Seq ||
			entry.Key != immutableBlockKey(v.m.VolumeID, entry.Block, generation) || !validDigest(entry.SHA256) || !validDigest(entry.MarkerSHA256) {
			return ErrInvalid
		}
		keys[entry.Key] = true
		previous = generation
	}
	if v.m.Pending != nil && keys[v.m.Pending.Key] {
		return ErrInvalid
	}
	for _, ref := range v.m.Blocks {
		if keys[ref.Key] {
			return ErrInvalid
		}
	}
	for _, ref := range v.m.Retired {
		if keys[ref.Key] {
			return ErrInvalid
		}
	}
	return nil
}

// ReviewPendingBlockRotation checks that acknowledged staging alone
// reconstructs the full pending block. A committed predecessor is outside
// the local-only operation's proof and requires a separate recovery path.
func (v *Volume) ReviewPendingBlockRotation() (PendingBlockRotation, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.reviewPendingBlockRotation()
}

func (v *Volume) reviewPendingBlockRotation() (PendingBlockRotation, error) {
	var plan PendingBlockRotation
	if v.closed {
		return plan, io.ErrClosedPipe
	}
	p := v.m.Pending
	// Write pressure can select a denser block behind the first record.
	// Prove the pending block from its own durable records.
	if v.poisoned || p == nil || v.m.Final != nil || !slices.ContainsFunc(v.m.Records, func(rec Record) bool { return rec.Block == p.Block }) {
		return plan, ErrPending
	}
	if v.streamReaders != 0 {
		return plan, ErrBusy
	}
	if len(v.m.Superseded) >= MaxCleanupReviewReferences || v.m.Seq >= ^uint64(0)-2 {
		return plan, ErrBudget
	}
	if _, exists := v.m.Blocks[strconv.FormatInt(p.Block, 10)]; exists || p.Key != immutableBlockKey(v.m.VolumeID, p.Block, v.m.Seq+1) {
		return plan, ErrInvalid
	}
	data, err := v.blockBytes(context.Background(), p.Block)
	if err != nil || digest(data) != p.SHA256 {
		return plan, ErrCorrupt
	}
	manifestSHA, err := v.manifestStateSHA()
	if err != nil {
		return plan, err
	}
	storedSHA, err := v.persistedManifestSHA256()
	if err != nil || storedSHA != manifestSHA {
		return plan, ErrPending
	}
	next := immutableBlockKey(v.m.VolumeID, p.Block, v.m.Seq+2)
	for _, ref := range v.m.Retired {
		if ref.Key == p.Key || ref.Key == next {
			return plan, ErrInvalid
		}
	}
	for _, ref := range v.m.Blocks {
		if ref.Key == p.Key || ref.Key == next {
			return plan, ErrInvalid
		}
	}
	return PendingBlockRotation{VolumeID: v.m.VolumeID, ManifestSHA256: manifestSHA, Intent: *p, NextKey: next, BlockBytes: v.m.BlockBytes}, nil
}

// ApplyPendingBlockRotation durably retains the old intent and advances the
// generation without changing the staged bytes or issuing any Store call.
func (v *Volume) ApplyPendingBlockRotation(ctx context.Context, plan PendingBlockRotation, markerSHA256 string) error {
	if ctx == nil || !validDigest(markerSHA256) {
		return ErrInvalid
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	current, err := v.reviewPendingBlockRotation()
	if err != nil {
		return err
	}
	if current != plan {
		return ErrPending
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m := v.m
	m.Version = manifestWithSupersededBlocks
	m.Seq++
	m.Superseded = append(append([]SupersededBlockIntent(nil), m.Superseded...), SupersededBlockIntent{Intent: plan.Intent, MarkerSHA256: markerSHA256})
	m.Pending = nil
	return v.save(m)
}
