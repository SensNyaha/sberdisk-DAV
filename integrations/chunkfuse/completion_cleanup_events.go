//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// An immutable local outbox, not deletion authority or proof of cloud state.
// A future consumer must load the exact completed job, recheck finals/refs
// and explicit cleanup scope, then retain its own durable operation receipts.
type completionCleanupEvent struct {
	Version                                  int
	QueueID, Backend, Scope, State, InfoHash string
	JobSHA256, EntriesSHA256                 string
	Files                                    int
	FinalBytes                               int64
}

const (
	completionCleanupMaxEvents       = completionHistoryMaxJobs + completionQueueMax
	completionCleanupMaxBytes  int64 = 4 << 20
	completionCleanupMaxRecord int64 = 16 << 10
)

var errCompletionCleanupFull = errors.New("cleanup event capacity reached; retain completed evidence")

type completionCleanupUsage struct {
	Events int
	Bytes  int64
}

func cleanupEventName(hash string) string { return "cleanup-event-" + hash + ".json" }

func (q *completionQueue) cleanupBindingLocked() (completionBinding, string, error) {
	var b completionBinding
	if err := completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil {
		return b, "", err
	}
	if b.Version != completionBindingVersion || !validPublicationBindingFields(b) || !filepath.IsAbs(b.State) || !filepath.IsAbs(b.Scope) || b.Backend != "offline" && b.Backend != "sberdisk" {
		return b, "", errNSInvalid
	}
	id, err := q.identityLocked(false)
	return b, id, err
}

func cleanupEventValid(e completionCleanupEvent, b completionBinding, id string) bool {
	return e.Version == 1 && e.QueueID == id && e.Backend == b.Backend && e.Scope == b.Scope && e.State == b.State && validCompletionHash(e.InfoHash) && validGCSHA(e.JobSHA256) && validGCSHA(e.EntriesSHA256) && e.Files > 0 && e.Files <= 128 && e.FinalBytes >= 0
}

func (q *completionQueue) cleanupEventLocked(j completionJob) (completionCleanupEvent, error) {
	var out completionCleanupEvent
	if j.State != "complete" || len(j.Entries) == 0 || len(j.Entries) > 128 || !validCompletionHash(j.InfoHash) {
		return out, errNSInvalid
	}
	b, id, err := q.cleanupBindingLocked()
	if err != nil {
		return out, err
	}
	jobSHA, err := reviewDigest(j)
	if err != nil {
		return out, err
	}
	entriesSHA, err := reviewDigest(j.Entries)
	if err != nil {
		return out, err
	}
	var size int64
	for _, e := range j.Entries {
		if e.Size < 0 || e.Size > math.MaxInt64-size {
			return out, errNSInvalid
		}
		size += e.Size
	}
	return completionCleanupEvent{1, id, b.Backend, b.Scope, b.State, j.InfoHash, jobSHA, entriesSHA, len(j.Entries), size}, nil
}

func readCleanupEvent(file string) (completionCleanupEvent, error) {
	var e completionCleanupEvent
	st, err := os.Lstat(file)
	if err != nil {
		return e, err
	}
	if st.Size() > completionCleanupMaxRecord {
		return e, errNSInvalid
	}
	err = completionRead(file, &e)
	return e, err
}

// Queue flock is held. Fixed-size metadata only, no job/metainfo rescans per
// event. Contexts are checked while scanning; excessive directory input fails.
func (q *completionQueue) cleanupUsageLocked(ctx context.Context) (completionCleanupUsage, error) {
	var used completionCleanupUsage
	dir, err := os.Open(q.dir)
	if err != nil {
		return used, err
	}
	entries, err := dir.ReadDir(4097)
	closed := dir.Close()
	if err != nil && !errors.Is(err, io.EOF) || closed != nil || len(entries) > 4096 {
		return used, errNSInvalid
	}
	var b completionBinding
	var id string
	for _, f := range entries {
		if err := ctx.Err(); err != nil {
			return used, err
		}
		if !strings.HasPrefix(f.Name(), "cleanup-event-") {
			continue
		}
		// Older queues without an identity remain diagnosable when empty of
		// new events. Never create their identity from a status/read operation.
		if id == "" {
			b, id, err = q.cleanupBindingLocked()
			if err != nil {
				return used, err
			}
		}
		e, err := readCleanupEvent(filepath.Join(q.dir, f.Name()))
		if err != nil || !cleanupEventValid(e, b, id) || f.Name() != cleanupEventName(e.InfoHash) {
			return used, errNSInvalid
		}
		st, err := f.Info()
		if err != nil {
			return used, err
		}
		used.Events++
		used.Bytes += st.Size()
		if used.Events > completionCleanupMaxEvents || used.Bytes > completionCleanupMaxBytes {
			return used, errCompletionCleanupFull
		}
	}
	return used, nil
}

func (q *completionQueue) publishCleanupEventLocked(ctx context.Context, j completionJob) error {
	return q.publishCleanupEventUsageLocked(ctx, j, nil)
}

func (q *completionQueue) publishCleanupEventUsageLocked(ctx context.Context, j completionJob, bulkUsage *completionCleanupUsage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	expected, err := q.cleanupEventLocked(j)
	if err != nil {
		return err
	}
	file := filepath.Join(q.dir, cleanupEventName(j.InfoHash))
	old, err := readCleanupEvent(file)
	if err == nil {
		if old != expected {
			return errNSInvalid
		}
		// Recover a failed directory-fsync observation without overwriting the
		// immutable event or inferring that cleanup itself has completed.
		f, err := os.OpenFile(file, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		err = errors.Join(f.Sync(), f.Close())
		if err != nil {
			return err
		}
		return syncCompletionDir(q.dir)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var used completionCleanupUsage
	if bulkUsage == nil {
		used, err = q.cleanupUsageLocked(ctx)
		if err != nil {
			return err
		}
	} else {
		used = *bulkUsage
	}
	data, err := json.Marshal(expected)
	if err != nil || int64(len(data)+1) > completionCleanupMaxRecord {
		return errNSInvalid
	}
	if used.Events >= completionCleanupMaxEvents || int64(len(data)+1) > completionCleanupMaxBytes-used.Bytes {
		return errCompletionCleanupFull
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := q.save(cleanupEventName(j.InfoHash), expected, true); err != nil {
		return err
	}
	if bulkUsage != nil {
		bulkUsage.Events++
		bulkUsage.Bytes += int64(len(data) + 1)
	}
	return nil
}

func (q *completionQueue) publishCleanupEvent(ctx context.Context, hash string) error {
	return q.locked(ctx, func() error {
		j, err := q.readJob(hash)
		if err != nil {
			return err
		}
		return q.publishCleanupEventLocked(ctx, j)
	})
}

// One bounded startup scan repairs complete-save -> outbox and legacy history
// gaps. RO mounts do not call it. It never registers, enqueues or deletes work.
func (q *completionQueue) reconcileCleanupEvents(ctx context.Context) error {
	return q.locked(ctx, func() error {
		hashes, err := q.allHashes()
		if err != nil {
			return err
		}
		used, err := q.cleanupUsageLocked(ctx)
		if err != nil {
			return err
		}
		for _, hash := range hashes {
			if err := ctx.Err(); err != nil {
				return err
			}
			j, err := q.readJob(hash)
			if err != nil {
				return err
			}
			if j.State == "complete" {
				if err := q.publishCleanupEventUsageLocked(ctx, j, &used); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
