//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"sort"
	"syscall"

	"example.com/go-sberdisk/pkg/chunkfs"
)

type volumePressure struct {
	id    string
	bytes int64
	v     *chunkfs.Volume
}

func (n *namespace) stagePressure() ([]volumePressure, int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	all := make([]volumePressure, 0, len(n.volumes))
	var used int64
	for id, v := range n.volumes {
		// A durable seal is admitted only after fsync and zero dirty/pending
		// source state. Namespace mutation paths cannot dirty it afterward.
		// Finalize holds that Volume's mutex over HTTP, so do not take it
		// merely to rediscover a known zero while another file is writing.
		if n.sealed[id] {
			continue
		}
		b := v.StageBytes()
		used += b
		if b > 0 {
			all = append(all, volumePressure{id: id, bytes: b, v: v})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].bytes > all[j].bytes })
	return all, used
}

// Minimum live cloud staging disk headroom: at least 2 GiB must remain
// after accounting for a conservative record/manifest temporary allowance.
// This is in addition to the logical aggregate staged-payload quota.
func (n *namespace) ensurePhysicalReserve(incoming int64) error {
	if n.minFreeBytes == 0 {
		return nil
	}
	if incoming < 0 {
		return chunkfs.ErrBudget
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(n.dir, &fs); err != nil {
		return err
	}
	if fs.Bsize <= 0 {
		return chunkfs.ErrBudget
	}
	available := uint64(fs.Bavail) * uint64(fs.Bsize)
	// 2 block-size extra for a temporary read-modify-publish payload and
	// atomic manifest snapshot, plus 1 MiB of filesystem metadata headroom.
	required := uint64(n.minFreeBytes) + uint64(incoming) + 2*uint64(n.blocks) + (1 << 20)
	if available < required {
		return chunkfs.ErrBudget
	}
	return nil
}
func (n *namespace) ensureStageBudget(ctx context.Context, incoming int64) error {
	if incoming > n.totalBudget {
		return chunkfs.ErrBudget
	}
	if err := n.ensurePhysicalReserve(incoming); err != nil {
		return err
	}
	for {
		list, used := n.stagePressure()
		if used+incoming <= n.totalBudget {
			return nil
		}
		if len(list) == 0 {
			return chunkfs.ErrBudget
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		// Make room in the most heavily staged file. Each committed block
		// follows the ordinary upload intent and verification path.
		file := list[0]
		needed := used + incoming - n.totalBudget
		if err := file.v.FlushStaged(ctx, max(0, file.bytes-needed)); err != nil {
			return err
		}
	}
}
func (n *namespace) WriteAt(ctx context.Context, id string, p []byte, at int64) (int, error) {
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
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
	if at < 0 {
		return 0, chunkfs.ErrInvalid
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
		if err := n.ensureStageBudget(ctx, int64(next)); err != nil {
			return count, err
		}
		done, err := v.WriteAt(ctx, p[count:count+next], at)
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
	n.ioMu.Lock()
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
	if size < v.Size() {
		// Shrink may temporarily stage a rebuilt tail of one full block.
		if err := n.ensureStageBudget(ctx, n.blocks); err != nil {
			return err
		}
	}
	return v.Truncate(ctx, size)
}
func (n *namespace) Sync(ctx context.Context, id string) error {
	n.ioMu.Lock()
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
		// The durable clean seal excludes namespace writes/removal, so this
		// Volume cannot acquire dirty source state. Its own Sync still checks
		// final/poison/closed state under the Volume mutex; waiting for a final
		// must not retain global admission needed by unrelated writers.
		n.ioMu.Unlock()
		return v.Sync(ctx)
	}
	defer n.ioMu.Unlock()
	return v.Sync(ctx)
}
