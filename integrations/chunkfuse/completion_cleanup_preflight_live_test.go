//go:build linux

package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Reuse only the three retained finals of the completed owner fixture.
// No writer, no source GET/delete, no queue/namespace edits or ledger reset.
// Kernel writes/producers during this phase have separate offline coverage.
func TestCompletionCleanupOptimisticRealWriterFreeReview(t *testing.T) {
	if os.Getenv("SBERDISK_OWNER_CLEANUP_OPTIMISTIC_GET_REVIEW") != "1" {
		t.Skip("explicit writer-free optimistic review of retained finals")
	}
	policy, err := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if err != nil || len(policy.Plans) != 2 {
		t.Fatal("original exact policy required", err)
	}
	first := policy.Plans[0]
	const base = "/data/completion-gc-prepare"
	if first.State != base+"/state" || first.Queue != base+"/queue" {
		t.Fatal("original fixture required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, nil, first.Scope, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := chunkfs.NewTransferBudget(adapter, first.State, first.Scope, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	ledgerBefore := budget.Stats().ReservedBytes
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	n, err := openNamespaceForReview(first.State, budget, 65536, 131072, 262144, 1<<20, true, completionCrashPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	q, err := openCompletionQueue(first.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.prepare(ctx, n, base+"/mnt"); err != nil {
		t.Fatal(err)
	}
	if err = q.gcFence(ctx); err != nil {
		t.Fatal("completed unfenced fixture required", err)
	}
	network, err := chunkfs.NewNetworkStore(budget, n.networkBudget, 65536)
	if err != nil {
		t.Fatal(err)
	}
	proof := &cleanupPausedProof{NetworkStore: network, entered: make(chan struct{}), release: make(chan struct{})}
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, first.Scope, base+"/journal") }
	files := 0
	var payload int64
	for index, original := range policy.Plans {
		var plan completionGCPlan
		done := make(chan error, 1)
		go func() {
			var e error
			plan, e = planCompletionGCOptimistic(ctx, n, q, original.InfoHash, proof, check)
			done <- e
		}()
		if index == 0 {
			// Real metadata traversal precedes OpenFinal and can exceed the
			// local mock's 5s barrier. Wait on the same helper, never launch
			// another request/process after an unobserved deadline.
			select {
			case <-proof.entered:
			case e := <-done:
				t.Fatal("live review ended before final payload barrier", e)
			case <-time.After(time.Minute):
				cancel()
				select {
				case <-done:
				case <-time.After(15 * time.Second):
					t.Fatal("cancelled GET helper terminal unconfirmed")
				}
				t.Fatal("live metadata traversal did not reach payload barrier")
			}
			if !n.ioMu.TryLock() {
				cancel()
				<-done
				t.Fatal("live GET preflight retained global admission")
			}
			n.ioMu.Unlock()
			if _, _, err = q.reviewJobs(ctx); err != nil {
				cancel()
				<-done
				t.Fatal("live GET preflight retained queue flock", err)
			}
			close(proof.release)
		}
		if err = <-done; err != nil {
			t.Fatal("independent real optimistic review", err)
		}
		if plan.SourceObjects != 0 || len(plan.Files) != len(original.Files) {
			t.Fatal("unexpected completed source inventory")
		}
		for i, file := range plan.Files {
			if file.Final != original.Files[i].Final || file.ID != original.Files[i].ID || file.VolumeID != original.Files[i].VolumeID {
				t.Fatal("original final identity/SHA changed")
			}
			files++
			payload += file.Final.Identity.Size
		}
	}
	after, err := gcEvidenceDigest(base)
	if err != nil || before != after || files != 3 || payload != 184021 || budget.Stats().ReservedBytes-ledgerBefore != payload {
		t.Fatal("GET-only review altered evidence or payload bound", err)
	}
	if err = completionCrashWrite(base+"/owner-optimistic-review.json", map[string]any{"files": files, "payload_bytes": payload, "writer": false, "cloud_mutations": 0, "admission_free_during_preflight": true, "evidence_unchanged": true, "ledger_before": ledgerBefore, "ledger_after": budget.Stats().ReservedBytes}); err != nil {
		t.Fatal(err)
	}
	t.Log("OWNER_OPTIMISTIC_REAL_GET_REVIEW_PASS files=3 payload_bytes=184021 writer=false evidence_unchanged=true")
}
