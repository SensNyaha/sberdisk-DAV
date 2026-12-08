//go:build linux

package main

import (
	"context"
	"errors"
	"math"
	"os"
	"sort"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// namespaceIOLock serializes mutations that share staging admission. A file
// operation can leave the queue when its request ends while the current
// owner remains responsible for completing its transaction.
type namespaceIOLock chan struct{}

func (l namespaceIOLock) Lock()   { l <- struct{}{} }
func (l namespaceIOLock) Unlock() { <-l }

func (l namespaceIOLock) TryLock() bool {
	select {
	case l <- struct{}{}:
		return true
	default:
		return false
	}
}

func (l namespaceIOLock) LockContext(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case l <- struct{}{}:
	}
	if err := ctx.Err(); err != nil {
		l.Unlock()
		return err
	}
	return nil
}

type volumePressure struct {
	id    string
	bytes int64
	v     *chunkfs.Volume
}

func (n *namespace) sealedStageRoom() int64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	room := n.totalBudget - n.blocks
	for id, v := range n.volumes {
		if n.sealed[id] {
			room -= v.StageBytes()
		}
	}
	// One block of pressure headroom allows other files to stage and flush
	// writes while the sealed finalizer holds the original records in place.
	return max(0, room)
}

func (n *namespace) stagePressure() ([]volumePressure, int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	all := make([]volumePressure, 0, len(n.volumes))
	var used int64
	for id, v := range n.volumes {
		b := v.StageBytes()
		used += b
		// A sealed file can retain acknowledged staging until publication.
		// Count it without taking its finalizer's mutex or flushing it.
		if b > 0 && !n.sealed[id] {
			all = append(all, volumePressure{id: id, bytes: b, v: v})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].bytes > all[j].bytes })
	return all, used
}

func (n *namespace) reserveStage(ctx context.Context, incoming int64) (func(), error) {
	if incoming < 0 || incoming > n.totalBudget {
		return nil, chunkfs.ErrBudget
	}
	// Allow for temporary block data and filesystem metadata. The Volume
	// accounts for each serialized manifest separately before writing it.
	release, err := n.spoolBudget.ReserveStageWrite(n.dir, incoming+2*n.blocks+(1<<20))
	if err != nil {
		return nil, err
	}
	if err := n.makeStageRoom(ctx, incoming); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func (n *namespace) makeStageRoom(ctx context.Context, incoming int64) error {
	for {
		list, used := n.stagePressure()
		if used+incoming <= n.totalBudget {
			return nil
		}
		needed := used + incoming - n.totalBudget
		var first volumePressure
		var available int64
		var pending error
		for _, file := range list {
			if err := ctx.Err(); err != nil {
				return err
			}
			// Pending bytes still count against used. Only stage that can
			// be flushed can make room for this request.
			if err := file.v.CheckWritable(); err != nil {
				if !errors.Is(err, chunkfs.ErrPending) {
					return err
				}
				if pending == nil {
					pending = err
				}
				continue
			}
			if first.v == nil {
				first = file
			}
			available += file.bytes
			if available >= needed {
				break
			}
		}
		if available < needed {
			if pending != nil {
				return pending
			}
			return chunkfs.ErrBudget
		}
		// The largest writable volume flushes first. An error from this
		// flush stops the request, including a new uncertain upload.
		if err := first.v.FlushStaged(ctx, max(0, first.bytes-needed)); err != nil {
			return err
		}
	}
}
func (n *namespace) WriteAt(ctx context.Context, id string, p []byte, at int64) (int, error) {
	chunkfs.MarkWritePhase(ctx, chunkfs.WriteNamespaceLock)
	if err := n.ioMu.LockContext(ctx); err != nil {
		return 0, err
	}
	defer n.ioMu.Unlock()
	chunkfs.MarkWritePhase(ctx, chunkfs.WriteNamespaceGuard)
	n.mu.Lock()
	if err := n.completionGuardLocked(); err != nil {
		n.mu.Unlock()
		return 0, err
	}
	sealed := n.sealed[id]
	n.mu.Unlock()
	if sealed {
		return 0, errNSSealed
	}
	v := n.volume(id)
	if v == nil {
		return 0, os.ErrNotExist
	}
	length := int64(len(p))
	// FUSE rejects the entire write on an invalid range. Check it before
	// staging any prefix or flushing another file to make room.
	if at < 0 || at > math.MaxInt64-length ||
		(length > 0 && n.maxLogical > 0 && at+length > n.maxLogical) {
		return 0, chunkfs.ErrInvalid
	}
	if length == 0 {
		return 0, nil
	}
	if err := v.CheckWritable(); err != nil {
		return 0, err
	}
	count := 0
	for count < len(p) {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		next := int(n.blocks - at%n.blocks)
		if next > len(p)-count {
			next = len(p) - count
		}
		chunkfs.MarkWritePhase(ctx, chunkfs.WriteStageAdmission)
		release, err := n.reserveStage(ctx, int64(next))
		if err != nil {
			return count, err
		}
		done, err := v.WriteAt(ctx, p[count:count+next], at)
		release()
		count += done
		at += int64(done)
		if err != nil {
			return count, err
		}
		if done != next {
			return count, errors.New("short WriteAt without error")
		}
	}
	return count, nil
}
func (n *namespace) Truncate(ctx context.Context, id string, size int64) error {
	if err := n.ioMu.LockContext(ctx); err != nil {
		return err
	}
	defer n.ioMu.Unlock()
	n.mu.Lock()
	if err := n.completionGuardLocked(); err != nil {
		n.mu.Unlock()
		return err
	}
	sealed := n.sealed[id]
	n.mu.Unlock()
	if sealed {
		return errNSSealed
	}
	v := n.volume(id)
	if v == nil {
		return os.ErrNotExist
	}
	if size < 0 || (n.maxLogical > 0 && size > n.maxLogical) {
		return chunkfs.ErrInvalid
	}
	if size < v.Size() {
		if err := v.CheckWritable(); err != nil {
			return err
		}
		// Shrink may temporarily stage a rebuilt tail of one full block.
		release, err := n.reserveStage(ctx, n.blocks)
		if err != nil {
			return err
		}
		defer release()
	}
	return v.Truncate(ctx, size)
}
func (n *namespace) Sync(ctx context.Context, id string) error {
	if err := n.ioMu.LockContext(ctx); err != nil {
		return err
	}
	n.mu.Lock()
	err := n.completionGuardLocked()
	v, sealed := n.volumes[id], n.sealed[id]
	n.mu.Unlock()
	if err != nil {
		n.ioMu.Unlock()
		return err
	}
	if v == nil {
		n.ioMu.Unlock()
		return os.ErrNotExist
	}
	if sealed {
		// The seal freezes already-durable records. Waiting for this file's
		// finalizer must not retain global admission for unrelated writers.
		n.ioMu.Unlock()
		return v.SyncSealed(ctx)
	}
	defer n.ioMu.Unlock()
	return v.Sync(ctx)
}
