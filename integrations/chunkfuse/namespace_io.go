//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"sort"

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
		b := v.StageBytes()
		used += b
		if b > 0 {
			all = append(all, volumePressure{id: id, bytes: b, v: v})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].bytes > all[j].bytes })
	return all, used
}
func (n *namespace) ensureStageBudget(ctx context.Context, incoming int64) error {
	if incoming > n.totalBudget {
		return chunkfs.ErrBudget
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
		// Flush the most heavily staged file. Unlike background retries,
		// this synchronous operation retains an uncertain-upload quarantine.
		if err := list[0].v.Sync(ctx); err != nil {
			return err
		}
	}
}
func (n *namespace) WriteAt(ctx context.Context, id string, p []byte, at int64) (int, error) {
	n.ioMu.Lock()
	defer n.ioMu.Unlock()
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
	defer n.ioMu.Unlock()
	v := n.volume(id)
	if v == nil {
		return os.ErrNotExist
	}
	return v.Sync(ctx)
}
