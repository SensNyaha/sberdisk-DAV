//go:build linux

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// A decorator can supply a malformed observation even when its SDK
// adapter normally validates the HTTP response. Do not persist it as proof.
type purgeQuotaOverride struct {
	*chunkfs.NetworkStore
	fixture  *purgeFixture
	always   bool
	snapshot chunkfs.QuotaSnapshot
	err      error
}

func (s *purgeQuotaOverride) ReadQuota(ctx context.Context) (chunkfs.QuotaSnapshot, error) {
	if s.always || s.fixture.posts.Load() > 0 {
		return s.snapshot, s.err
	}
	return s.NetworkStore.ReadQuota(ctx)
}

func TestCompletionPurgeQuotaGuardRejectsMalformedPreflight(t *testing.T) {
	f := newPurgeFixture(t)
	proof := &purgeQuotaOverride{NetworkStore: f.proof, fixture: f, always: true, snapshot: chunkfs.QuotaSnapshot{TotalBytes: 100, UsedBytes: 10, AvailableBytes: 99}}
	if _, err := planCompletionPurge(t.Context(), f.n, f.q, proof, f.journal); !errors.Is(err, errNSInvalid) {
		t.Fatal("invalid quota admitted", err)
	}
	if f.posts.Load() != 0 {
		t.Fatal("invalid review dispatched a mutation")
	}
}

func TestCompletionPurgeQuotaGuardKeepsEffectsWithoutObservation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		snapshot chunkfs.QuotaSnapshot
		err      error
	}{
		{"bad_arithmetic", chunkfs.QuotaSnapshot{TotalBytes: 100, UsedBytes: 10, AvailableBytes: 99}, nil},
		{"zero_without_error", chunkfs.QuotaSnapshot{}, nil},
		{"valid_value_with_error", chunkfs.QuotaSnapshot{TotalBytes: 100, UsedBytes: 10, AvailableBytes: 90}, errors.New("read failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPurgeFixture(t)
			p, sha := f.plan(t)
			proof := &purgeQuotaOverride{NetworkStore: f.proof, fixture: f, snapshot: tc.snapshot, err: tc.err}
			if err := executeCompletionPurge(t.Context(), f.n, f.q, p, sha, f.journal, proof, false, false); err != nil {
				t.Fatal(err)
			}
			tx, err := f.q.readPurgeTx(sha)
			if err != nil || tx.Phase != "complete" || tx.QuotaObserved || tx.QuotaAfter != (chunkfs.QuotaSnapshot{}) || len(tx.Attempts) != p.SourceObjects || f.posts.Load() != int64(p.SourceObjects) {
				t.Fatal("effect or quota evidence differs", err)
			}
			f.verifyFinals(t)
			f.reopen(t, false, true)
			if err := executeCompletionPurge(t.Context(), f.n, f.q, p, sha, f.journal, f.proof, false, true); err != nil {
				t.Fatal("terminal GET-only recheck", err)
			}
			after, err := f.q.readPurgeTx(sha)
			if err != nil || after.QuotaObserved || after.QuotaAfter != (chunkfs.QuotaSnapshot{}) || f.posts.Load() != int64(p.SourceObjects) {
				t.Fatal("terminal replay or invented quota", err)
			}
		})
	}
}

func TestCompletionPurgeQuotaGuardReceiptValidation(t *testing.T) {
	f := newPurgeFixture(t)
	p, sha := f.plan(t)
	before := p.Quota
	base := completionPurgeTx{Version: 1, Plan: p, PlanSHA256: sha, ExecutionQueueSHA256: p.Contexts[0].QueueSHA256, Phase: "complete", QuotaBefore: before, QuotaAfter: before, QuotaObserved: true, Attempts: map[string]string{}}
	for _, s := range p.Sources {
		base.Attempts[s.Key] = "confirmed"
	}
	for _, tc := range []struct {
		name   string
		mutate func(*completionPurgeTx)
		valid  bool
	}{
		{"valid", func(*completionPurgeTx) {}, true},
		{"capacity_change", func(tx *completionPurgeTx) {
			tx.QuotaAfter = chunkfs.QuotaSnapshot{TotalBytes: 200, UsedBytes: 50, AvailableBytes: 150}
		}, true},
		{"unobserved", func(tx *completionPurgeTx) { tx.QuotaObserved = false; tx.QuotaAfter = chunkfs.QuotaSnapshot{} }, true},
		{"invalid_plan", func(tx *completionPurgeTx) {
			tx.Plan.Quota = chunkfs.QuotaSnapshot{}
			tx.PlanSHA256, _ = purgePlanSHA(tx.Plan)
		}, false},
		{"missing_before", func(tx *completionPurgeTx) { tx.QuotaBefore = chunkfs.QuotaSnapshot{} }, false},
		{"bad_before", func(tx *completionPurgeTx) { tx.QuotaBefore.AvailableBytes++ }, false},
		{"missing_after", func(tx *completionPurgeTx) { tx.QuotaAfter = chunkfs.QuotaSnapshot{} }, false},
		{"bad_after", func(tx *completionPurgeTx) { tx.QuotaAfter.AvailableBytes++ }, false},
		{"negative_after", func(tx *completionPurgeTx) { tx.QuotaAfter.UsedBytes = -1 }, false},
		{"unobserved_nonzero", func(tx *completionPurgeTx) { tx.QuotaObserved = false }, false},
		{"unfinished_observed", func(tx *completionPurgeTx) { tx.Phase = "blocked" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := base
			tc.mutate(&tx)
			if tx.valid() != tc.valid {
				t.Fatal("receipt validity differs")
			}
		})
	}
}
