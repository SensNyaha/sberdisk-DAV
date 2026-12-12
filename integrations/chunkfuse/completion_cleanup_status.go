//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

type completionCleanupStatus struct {
	LocalOnly  bool                 `json:"local_state_only"`
	SoftDelete cleanupJournalStatus `json:"soft_delete"`
	Purge      cleanupJournalStatus `json:"purge"`
}

type cleanupJournalStatus struct {
	Completed       int    `json:"completed_transactions"`
	FencePresent    bool   `json:"fence_present"`
	NeedsReview     bool   `json:"needs_review"`
	Phase           string `json:"phase,omitempty"`
	Confirmed       int    `json:"confirmed_objects"`
	Retained        int    `json:"retained_objects"`
	RecordedIntents int    `json:"recorded_intents"`
	Untouched       int    `json:"untouched_objects"`
}

// The active marker and transaction records are observed under one queue
// lock. A transaction phase only describes the last durable state.
func (q *completionQueue) cleanupStatus(ctx context.Context) (completionCleanupStatus, error) {
	out := completionCleanupStatus{LocalOnly: true}
	err := q.locked(ctx, func() error {
		gcFence, err := q.cleanupStatusFence("gc-active.json")
		if err != nil {
			return err
		}
		gcs, err := q.gcReceiptsLocked()
		if err != nil {
			return err
		}
		for _, tx := range gcs {
			if err := out.SoftDelete.observe(gcFence, tx.PlanSHA256, tx.Phase, tx.Plan.SourceObjects, tx.Attempts); err != nil {
				return err
			}
		}
		if out.SoftDelete.FencePresent != (gcFence != "") {
			return errNSInvalid
		}

		purgeFence, err := q.cleanupStatusFence("purge-active.json")
		if err != nil {
			return err
		}
		purges, err := q.purgeReceiptsLocked()
		if err != nil {
			return err
		}
		for _, tx := range purges {
			if err := out.Purge.observe(purgeFence, tx.PlanSHA256, tx.Phase, tx.Plan.SourceObjects, tx.Attempts); err != nil {
				return err
			}
		}
		if out.Purge.FencePresent != (purgeFence != "") {
			return errNSInvalid
		}
		return nil
	})
	return out, err
}

func (q *completionQueue) cleanupStatusFence(name string) (string, error) {
	var fence completionGCFence
	err := completionRead(filepath.Join(q.dir, name), &fence)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if fence.Version != 1 || !validGCSHA(fence.PlanSHA256) {
		return "", errNSInvalid
	}
	return fence.PlanSHA256, nil
}

func (s *cleanupJournalStatus) observe(fence, digest, phase string, objects int, attempts map[string]string) error {
	fenced := fence == digest
	if phase == "complete" {
		s.Completed++
		if !fenced {
			return nil
		}
	}
	if s.Phase != "" || fence != "" && !fenced {
		return errNSInvalid
	}
	s.FencePresent = fenced
	s.Phase = phase
	s.Untouched = objects - len(attempts)
	for _, state := range attempts {
		switch state {
		case "confirmed":
			s.Confirmed++
		case "retained":
			s.Retained++
		default:
			s.RecordedIntents++
		}
	}
	s.NeedsReview = !fenced || phase == "blocked" || phase == "partial" || phase == "complete"
	return nil
}
