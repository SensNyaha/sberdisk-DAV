//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

// Local-only producer: no credentials, SDK client or namespace writer.
func runCompletionCLI(action, queueDir, torrentFile, hash string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if action == "completion-cleanup-status" {
		if torrentFile != "" || hash != "" {
			return errNSInvalid
		}
		q, err := openCompletionQueueForReview(queueDir)
		if err != nil {
			return errors.New("private completion queue unavailable")
		}
		status, err := q.cleanupStatus(ctx)
		if err != nil {
			return errors.New("cleanup journal unavailable; retain for review")
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	}
	q, err := openCompletionQueue(queueDir)
	if err != nil {
		return errors.New("private completion queue unavailable")
	}
	switch action {
	case "register-completion":
		st, err := os.Lstat(torrentFile)
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() <= 0 || st.Size() > chunkmerge.MaxTorrentMetadataBytes {
			return errors.New("private bounded original torrent required")
		}
		f, err := os.Open(torrentFile)
		if err != nil {
			return errNSInvalid
		}
		defer f.Close()
		opened, err := f.Stat()
		if err != nil || !os.SameFile(st, opened) {
			return errNSInvalid
		}
		raw, err := io.ReadAll(io.LimitReader(f, chunkmerge.MaxTorrentMetadataBytes+1))
		if err != nil || int64(len(raw)) != st.Size() {
			return errNSInvalid
		}
		return q.register(ctx, raw)
	case "enqueue-completion", "retry-completion":
		if hash == "" {
			hash = os.Getenv("TR_TORRENT_HASH")
		}
		hash = strings.ToLower(hash)
		return q.enqueue(ctx, hash, os.Getenv("TR_TORRENT_DIR"), action == "retry-completion")
	case "reconcile-cleanup-events":
		if torrentFile != "" || hash != "" {
			return errNSInvalid
		}
		return q.reconcileCleanupEvents(ctx)
	case "completion-status":
		if hash != "" {
			status, err := q.jobStatus(ctx, strings.ToLower(hash))
			if err != nil {
				return errors.New("selected completion job unavailable; retain for review")
			}
			return json.NewEncoder(os.Stdout).Encode(status)
		}
		counts := map[string]int{}
		err = q.locked(ctx, func() error {
			hashes, err := q.allHashes()
			if err != nil {
				return err
			}
			for _, hash := range hashes {
				j, err := q.readJob(hash)
				if err != nil {
					return err
				}
				counts[j.State]++
			}
			active, err := q.hashes()
			if err != nil {
				return err
			}
			_, history, err := q.history()
			if err != nil {
				return err
			}
			counts["active_jobs"], counts["active_limit"] = len(active), completionQueueMax
			counts["history_jobs"], counts["history_files"], counts["history_bytes"] = history.Jobs, history.Files, int(history.Bytes)
			counts["history_job_limit"], counts["history_file_limit"], counts["history_byte_limit"] = completionHistoryMaxJobs, completionHistoryMaxFiles, int(completionHistoryMaxBytes)
			used, err := q.cleanupUsageLocked(ctx)
			if err != nil {
				return err
			}
			counts["cleanup_review_events"], counts["cleanup_event_bytes"] = used.Events, int(used.Bytes)
			counts["cleanup_event_limit"], counts["cleanup_event_byte_limit"] = completionCleanupMaxEvents, int(completionCleanupMaxBytes)
			return nil
		})
		if err != nil {
			return errors.New("completion queue invalid; retain for review")
		}
		return json.NewEncoder(os.Stdout).Encode(counts)
	}
	return errNSInvalid
}

// This is only durable LOCAL state. A verified queue state means the source
// was verified/sealed, not that every remote final exists or a worker is live.
// Do not serialize metainfo, paths, hashes, IDs or transient provider URLs.
type completionJobStatus struct {
	State       string `json:"state"`
	Files       int    `json:"files"`
	SealedFiles int    `json:"sealed_files"`
	Attempts    int    `json:"attempts"`
	NeedsReview bool   `json:"needs_review"`
	LocalOnly   bool   `json:"local_state_only"`
	Archived    bool   `json:"archived"`
}

func (q *completionQueue) jobStatus(ctx context.Context, hash string) (out completionJobStatus, err error) {
	err = q.locked(ctx, func() error {
		j, err := q.readJob(hash)
		if err != nil {
			return err
		}
		meta, err := parseCompletionTorrent(j.Metainfo)
		if err != nil {
			return err
		}
		out = completionJobStatus{State: j.State, Files: len(meta.Files), SealedFiles: len(j.Entries), Attempts: j.Attempts, NeedsReview: j.State == "blocked", LocalOnly: true}
		_, err = os.Lstat(filepath.Join(q.dir, "history", hash+".job"))
		out.Archived = err == nil
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	})
	return out, err
}
