//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Match the native two-job inventory shape with small blocks. The actual SDK
// must traverse every Trash page and recover a lost successful purge response.
func TestCompletionTwoJob1236SourceSDKRecovery(t *testing.T) {
	if os.Getenv("SBERDISK_TWO_JOB_CLEANUP_SCALE") != "1" {
		t.Skip("explicit two-job 1236-source local TLS profile")
	}
	const block = 4096
	const total = 1236
	const limit = 100_000_000
	f := newEmptyPurgeFixture(t, purgeFixtureOptions{publication: true, maxFile: 3 << 20}, limit)
	jobs := []struct {
		name    string
		sources int
		pattern byte
		info    string
	}{
		{name: "alpha.bin", sources: 626, pattern: 37},
		{name: "beta.bin", sources: 610, pattern: 73},
	}
	for i := range jobs {
		job := &jobs[i]
		data := bytes.Repeat([]byte{job.pattern}, job.sources*block-37-i)
		f.addJobWithGC(t, job.name, data, false)
		meta, err := parseCompletionTorrent(completionMetainfo([]string{job.name}, [][]byte{data}, false))
		if err != nil {
			t.Fatal(err)
		}
		job.info = meta.InfoHash
	}
	ctx := t.Context()
	before := f.budget.Stats()
	f.cloud.mu.Lock()
	uploads := f.cloud.uploads
	f.cloud.mu.Unlock()
	checkJournal := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
	finals := map[string]completionGCObject{}
	sources := map[string]completionGCObject{}
	for _, job := range jobs {
		plan, err := planCompletionGC(ctx, f.n, f.q, job.info, f.proof, checkJournal)
		if err != nil || len(plan.Files) != 1 || plan.SourceObjects != job.sources || plan.SourceBytes != int64(job.sources)*block {
			t.Fatalf("GC plan %s sources=%d: %v", job.name, plan.SourceObjects, err)
		}
		file := plan.Files[0]
		finals[job.info] = file.Final
		for _, source := range file.Sources {
			if _, ok := sources[source.Key]; ok {
				t.Fatal("jobs share a source")
			}
			sources[source.Key] = source
		}
		sha, err := gcPlanSHA(plan)
		if err != nil {
			t.Fatal(err)
		}
		if err := executeCompletionGC(ctx, f.n, f.q, plan, sha, f.journal, f.proof, checkJournal, false, false); err != nil {
			t.Fatal("exact job GC", job.name, err)
		}
		tx, err := f.q.readGCTx(sha)
		if err != nil || tx.Phase != "complete" || len(tx.Attempts) != job.sources {
			t.Fatal("incomplete job GC", job.name, err)
		}
		t.Logf("GC complete for %s sources=%d", job.name, job.sources)
	}
	plan, sha := f.plan(t)
	f.cloud.mu.Lock()
	deletes := f.cloud.deletes
	f.cloud.mu.Unlock()
	if len(plan.Contexts) != 2 || plan.SourceObjects != total || plan.SourceBytes != total*block || len(sources) != total || deletes != total {
		t.Fatal("combined purge differs from the two GC transactions")
	}
	for _, source := range plan.Sources {
		if expected, ok := sources[source.Key]; !ok || source != expected {
			t.Fatal("purge changed a GC source identity")
		}
	}
	for _, frame := range plan.Contexts {
		if len(frame.Files) != 1 || frame.SourceObjects != 0 || frame.Files[0].Final != finals[frame.InfoHash] {
			t.Fatal("purge changed a protected final or still references source blocks")
		}
	}

	// Lose the response after the emulator applied exactly one purge. Closing
	// and reopening with no writer must recover only that existing intent.
	f.failAt, f.apply = 627, true
	if err := executeCompletionPurge(ctx, f.n, f.q, plan, sha, f.journal, f.proof, false, false); !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("lost response did not stop the combined purge", err)
	}
	tx, err := f.q.readPurgeTx(sha)
	if err != nil || tx.Phase != "blocked" || f.posts.Load() != 627 || len(tx.Attempts) != 627 || tx.Attempts[plan.Sources[626].Key] != "intent" {
		t.Fatal("lost response was not retained at the exact source", err)
	}
	if err := f.q.gcFence(ctx); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("unresolved purge no longer fences conflicting work", err)
	}
	f.reopenLimit(t, false, true, limit)
	if err := executeCompletionPurge(ctx, f.n, f.q, plan, sha, f.journal, f.proof, false, true); err != nil || f.posts.Load() != 627 {
		t.Fatal("read-only reconciliation did not preserve the POST count", err)
	}
	tx, err = f.q.readPurgeTx(sha)
	if err != nil || tx.Phase != "recovered" || tx.Attempts[plan.Sources[626].Key] != "confirmed" {
		t.Fatal("the lost response was not reconciled against Trash", err)
	}
	f.reopenLimit(t, true, true, limit)
	if err := executeCompletionPurge(ctx, f.n, f.q, plan, sha, f.journal, f.proof, true, false); err != nil {
		t.Fatal("resume after proven reconciliation", err)
	}
	tx, err = f.q.readPurgeTx(sha)
	if err != nil || tx.Phase != "complete" || f.posts.Load() != total || len(tx.Attempts) != total || !tx.QuotaObserved ||
		tx.QuotaAfter.AvailableBytes-tx.QuotaBefore.AvailableBytes != total*block || tx.QuotaBefore.UsedBytes-tx.QuotaAfter.UsedBytes != total*block {
		t.Fatal("combined purge receipts or quota differ", err)
	}
	for _, source := range plan.Sources {
		if tx.Attempts[source.Key] != "confirmed" {
			t.Fatal("missing confirmed purge for an exact source")
		}
	}
	f.reopenLimit(t, false, true, limit)
	f.verifyFinals(t)
	after := f.budget.Stats()
	f.cloud.mu.Lock()
	uploadsAfter, purges := f.cloud.uploads, f.cloud.purges
	f.cloud.mu.Unlock()
	if uploadsAfter != uploads || purges != total || f.q.gcFence(ctx) != nil ||
		after.ReservedBytes <= before.ReservedBytes || after.AttemptedOps <= before.AttemptedOps {
		t.Fatal("terminal cleanup changed upload count, retained a fence or reset the ledger")
	}
	t.Logf("TWO_JOB_1236_SOURCE_RECOVERY_PASS payload=%d attempts=%d", after.ReservedBytes, after.AttemptedOps)
}
