//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Separate limits for active work and retained full proof. No TTL or automatic
// evidence deletion. Once full, completed active jobs remain and new work
// eventually receives backpressure. These are local policy, not cloud limits.
const (
	completionBindingVersion        = 2 // older queue-enabled owners must refuse history
	completionHistoryMaxJobs        = 1024
	completionHistoryMaxFiles       = 8192
	completionHistoryMaxBytes int64 = 64 << 20
)

var errCompletionHistoryFull = errors.New("completion history capacity reached; retain evidence")

type completionHistoryUsage struct {
	Jobs, Files int
	Bytes       int64
}

func (q *completionQueue) history() ([]string, completionHistoryUsage, error) {
	return q.historyContext(context.Background())
}
func (q *completionQueue) historyContext(ctx context.Context) ([]string, completionHistoryUsage, error) {
	var usage completionHistoryUsage
	dir := filepath.Join(q.dir, "history")
	st, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, usage, nil
	}
	if err != nil {
		return nil, usage, err
	}
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return nil, usage, errNSInvalid
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, usage, err
	}
	var hashes []string
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, usage, err
		}
		// This directory contains only full, immutable completed jobs.
		if !strings.HasSuffix(e.Name(), ".job") || !e.Type().IsRegular() {
			return nil, usage, errNSInvalid
		}
		hash := strings.TrimSuffix(e.Name(), ".job")
		info, err := e.Info()
		if err != nil || info.Size() <= 0 || info.Size() > 4<<20 {
			return nil, usage, errNSInvalid
		}
		usage.Jobs++
		usage.Bytes += info.Size()
		if usage.Jobs > completionHistoryMaxJobs || usage.Bytes > completionHistoryMaxBytes {
			return nil, usage, errNSInvalid
		}
		j, err := readCompletionJob(filepath.Join(dir, e.Name()), hash)
		if err != nil || j.State != "complete" {
			return nil, usage, errNSInvalid
		}
		usage.Files += len(j.Entries)
		if usage.Files > completionHistoryMaxFiles {
			return nil, usage, errNSInvalid
		}
		hashes = append(hashes, hash)
	}
	return hashes, usage, nil
}

// Caller holds the queue flock. Duplicates can survive the link/fsync/unlink
// cut; they must be identical and are restored once, never counted as new work.
func (q *completionQueue) allHashes() ([]string, error) {
	active, err := q.hashes()
	if err != nil {
		return nil, err
	}
	archived, _, err := q.history()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(active)+len(archived))
	for _, hash := range active {
		seen[hash] = true
	}
	for _, hash := range archived {
		seen[hash] = true
	}
	all := make([]string, 0, len(seen))
	for hash := range seen {
		all = append(all, hash)
	}
	sort.Strings(all)
	return all, nil
}

func syncCompletionDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// Local-only retention. Full metainfo/seals/receipts survive byte-for-byte,
// including a complete job whose SDK session remains quarantined elsewhere.
func (q *completionQueue) archive(ctx context.Context, hash string) error {
	return q.locked(ctx, func() error { return q.archiveLocked(ctx, hash) })
}
func (q *completionQueue) archiveLocked(ctx context.Context, hash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validCompletionHash(hash) {
		return errNSInvalid
	}
	active := filepath.Join(q.dir, hash+".job")
	if _, err := os.Lstat(active); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	j, err := q.readJob(hash)
	if err != nil {
		return err
	}
	if j.State != "complete" {
		return nil
	}
	hashes, usage, err := q.historyContext(ctx)
	if err != nil {
		return err
	}
	dest := filepath.Join(q.dir, "history", hash+".job")
	exists := false
	for _, old := range hashes {
		if old == hash {
			exists = true
			break
		}
	}
	if !exists {
		st, err := os.Lstat(active)
		if err != nil {
			return err
		}
		if usage.Jobs >= completionHistoryMaxJobs || len(j.Entries) > completionHistoryMaxFiles-usage.Files || st.Size() > completionHistoryMaxBytes-usage.Bytes {
			return errCompletionHistoryFull
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Persist a version that old binaries refuse BEFORE any active record
	// can disappear. Never reset binding or downgrade it to regain capacity.
	var b completionBinding
	if err := completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil {
		return err
	}
	if b.Version == 1 {
		b.Version = completionBindingVersion
		if err := q.save("binding.json", b, false); err != nil {
			return err
		}
	}
	if b.Version != completionBindingVersion {
		return errNSInvalid
	}
	// The event must be durable before the active link can disappear. Startup
	// reconciliation also covers older already-archived completed records.
	if err := q.publishCleanupEventLocked(ctx, j); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(q.dir, "history"), 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := privateDir(filepath.Join(q.dir, "history")); err != nil {
		return err
	}
	if err := syncCompletionDir(q.dir); err != nil {
		return err
	}
	if !exists {
		if err := os.Link(active, dest); err != nil {
			return err
		}
	}
	// A crash before this fsync leaves the active original. After this
	// fsync the history link is durable before the active link is removed.
	if err := syncCompletionDir(filepath.Dir(dest)); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	} // durable duplicate is recoverable
	if err := os.Remove(active); err != nil {
		return err
	}
	return syncCompletionDir(q.dir)
}
