//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestOrdinaryRetainedRealOwnerCleanup(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_RETAINED_CLEANUP") != "1" {
		t.Skip("separately approved retained ordinary source cleanup")
	}
	const base = "/data/ordinary-stock"
	const root = "/_go_sberdisk_rwtest_v135ordinary_0e10c668c1d64cbe"
	const approval = "205271c1b11925f63721f872f5297e48a6336b0a8987b15f6ab776790be81a89"
	const block int64 = 65536
	state, queue, journal, mnt := base+"/state", base+"/queue", base+"/journal", base+"/mnt"
	if os.Getenv("SBERDISK_ORDINARY_RETAINED_REVIEW_SHA256") != approval {
		t.Fatal("exact reviewed four-source approval required")
	}
	const review = "/run/sberdisk/review"
	gfile, pfile := review+"/gc.json", review+"/purge.json"
	gsha, psha := os.Getenv("SBERDISK_ORDINARY_RETAINED_GC_SHA256"), os.Getenv("SBERDISK_ORDINARY_RETAINED_PURGE_SHA256")
	gc, err := readCleanupPolicy(gfile, gsha)
	if err != nil || !gc.owned() {
		t.Fatal("reviewed GC policy", err)
	}
	purge, err := readOwnerPurgePolicy(pfile, psha)
	if err != nil || purge.GCPolicySHA256 != gsha || purge.Owned != *gc.Owned {
		t.Fatal("reviewed purge policy", err)
	}
	if want := (completionCleanupOwnedPolicy{State: state, Queue: queue, Scope: root, QueueID: gc.Owned.QueueID, MaxJobs: 2, MaxSourceObjects: 4, MaxSourceBytes: 4 * block}); *gc.Owned != want {
		t.Fatal("cleanup policy exceeds exact scope")
	}

	plans := make(map[string]completionGCPlan)
	var planOrder []completionGCPlan
	sources := make(map[string]completionGCObject)
	finals := make(map[string]completionGCFile)
	ids := make(map[int64]bool)
	for i := range 2 {
		plan, err := readApprovedGCPlan(fmt.Sprintf("%s/retained-plans/plan-%d.json", base, i), os.Getenv(fmt.Sprintf("SBERDISK_ORDINARY_RETAINED_PLAN_%d", i)))
		if err != nil || plan.PublicationProtocol != 1 || plan.Scope != root || plan.State != state || plan.Queue != queue || plan.QueueID != gc.Owned.QueueID || plans[plan.InfoHash].InfoHash != "" || plan.SourceObjects != 2 || plan.SourceBytes != 2*block {
			t.Fatal("original observation plan differs", err)
		}
		plans[plan.InfoHash] = plan
		planOrder = append(planOrder, plan)
		for _, file := range plan.Files {
			id := file.Final.Identity.ID
			if id <= 0 || ids[id] || finals[file.File].File != "" || file.Final.SHA256 != reviewSHA(seedRead(t, base+"/seed", file.File)) {
				t.Fatal("original final identity or bytes differ")
			}
			ids[id], finals[file.File] = true, file
			for _, source := range file.Sources {
				id := source.Identity.ID
				if id <= 0 || ids[id] || sources[source.Key].Key != "" || source.Identity.Size != block {
					t.Fatal("original source identity differs")
				}
				receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+source.Key, id)
				if err != nil || receipt.FileBytes != block || receipt.SourceSHA256 != source.SHA256 {
					t.Fatal("original source origin is missing", err)
				}
				ids[id], sources[source.Key] = true, source
			}
		}
	}
	if len(sources) != 4 || len(finals) != 3 {
		t.Fatal("four sources and three finals required")
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	if err = q.locked(ctx, func() error {
		jobs, _, err := q.reviewJobsLocked()
		if err != nil || len(jobs) != len(plans) {
			return errNSInvalid
		}
		for _, job := range jobs {
			if job.State != "complete" || plans[job.InfoHash].InfoHash == "" {
				return errNSInvalid
			}
		}
		g, err := q.gcReceiptsLocked()
		if err != nil || len(g) != 0 {
			return errNSInvalid
		}
		p, err := q.purgeReceiptsLocked()
		if err != nil || len(p) != 0 {
			return errNSInvalid
		}
		return nil
	}); err != nil {
		t.Fatal("pristine two-job queue required", err)
	}
	var originalLedger gcReviewLedger
	if err = completionRead(state+"/transfer-budget.json", &originalLedger); err != nil || originalLedger.Scope != root || originalLedger.MaximumBytes != 20_000_000 || originalLedger.ReservedBytes != 1_784_660 || originalLedger.AttemptedOps != 48 {
		t.Fatal("original cumulative ledger differs", err)
	}
	cli := currentCompletionCLI(t, true)
	args := []string{"-multi", "-backend=sberdisk", "-state=" + state, "-completion-queue=" + queue, "-mountpoint=" + mnt, "-sandbox-root=" + root, "-sdk-journal-dir=" + journal, "-token-file=/run/sberdisk/token.json", "-block-bytes=65536", "-stage-max-bytes=131072", "-total-stage-max-bytes=262144", "-max-live-file-bytes=1048576", "-max-live-transfer-bytes=20000000", "-network-max-requests=4", "-network-rate-mibps=4"}
	if err = os.Mkdir(base+"/approved-cleanup", 0700); err != nil {
		t.Fatal("cleanup evidence exists; inspect and never repeat", err)
	}
	// Fresh production GET reviews before authorizing the owner. Only the
	// approved exact same job, route, ID, size, digest and references pass.
	for i, plan := range planOrder {
		output := fmt.Sprintf("%s/approved-cleanup/preflight-%d.json", base, i)
		call := append(append([]string{}, args...), "-action=plan-completion-gc", "-completion-infohash="+plan.InfoHash, "-gc-plan-output="+output)
		log, err := exec.CommandContext(ctx, cli, call...).CombinedOutput()
		ordinaryExclusiveBytes(t, output+".log", log)
		var fresh completionGCPlan
		if err != nil || completionRead(output, &fresh) != nil || !cleanupSameTargets(plan, fresh) {
			t.Fatal("fresh GET proof differs from exact approved targets", err)
		}
	}
	t.Log("fresh GET proof confirms all approved sources and original finals")
	mount := func(phase string, flags ...string) func() {
		t.Helper()
		log, err := os.OpenFile(base+"/approved-cleanup/"+phase+".log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, cli, append(append([]string{}, args...), flags...)...)
		cmd.Stdout, cmd.Stderr = log, log
		if err = cmd.Start(); err != nil {
			log.Close()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- errors.Join(cmd.Wait(), log.Close()) }()
		for {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				break
			}
			select {
			case err := <-done:
				t.Fatal("same owner stopped before mount", err)
			case <-ctx.Done():
				t.Fatal("mount deadline")
			case <-time.After(100 * time.Millisecond):
			}
		}
		stopped := false
		return func() {
			t.Helper()
			if stopped {
				return
			}
			stopped = true
			if err := exec.Command("fusermount3", "-u", mnt).Run(); err != nil {
				t.Fatal("same owner unmount", err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal("same owner exit", err)
				}
			case <-time.After(30 * time.Second):
				t.Fatal("same owner terminal state unconfirmed")
			}
		}
	}
	stop := mount("owner", "-approve-live-writes", "-approve-live-cleanup", "-approve-chunk-delete", "-approve-trash-purge", "-completion-cleanup-policy="+gfile, "-completion-cleanup-policy-sha256="+gsha, "-completion-purge-policy="+pfile, "-completion-purge-policy-sha256="+psha)
	defer stop()
	var completed []completionGCTx
	for {
		err = q.locked(ctx, func() error {
			g, err := q.gcReceiptsLocked()
			if err != nil {
				return err
			}
			p, err := q.purgeReceiptsLocked()
			if err != nil || len(g) > 2 || len(p) > 2 {
				return errNSInvalid
			}
			for _, tx := range g {
				if tx.Phase == "blocked" || !cleanupSameTargets(tx.Plan, plans[tx.Plan.InfoHash]) {
					return errNSInvalid
				}
				if tx.Phase != "complete" {
					return nil
				}
			}
			seen := make(map[string]bool)
			for _, tx := range p {
				if tx.Phase == "blocked" {
					return errNSInvalid
				}
				for _, source := range tx.Plan.Sources {
					if sources[source.Key] != source || seen[source.Key] {
						return errNSInvalid
					}
					seen[source.Key] = true
				}
				if tx.Phase != "complete" {
					return nil
				}
			}
			if len(g) == 2 && len(p) == 2 && len(seen) == 4 {
				completed = g
			}
			return nil
		})
		if err != nil {
			t.Fatal("cleanup stopped; retain transaction and never replay", err)
		}
		if len(completed) == 2 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("cleanup deadline; retain receipts")
		case <-time.After(200 * time.Millisecond):
		}
	}
	stop()
	t.Log("two automatic GC and purge receipts complete for the four reviewed sources")
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	func() {
		client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
		if err != nil {
			t.Fatal(err)
		}
		a, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, block, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		b, err := chunkfs.NewTransferBudget(a, state, root, 20_000_000, block, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		n, err := openNamespaceForReview(state, b, block, 131072, 262144, 1<<20, true, completionCrashPolicy())
		if err != nil {
			t.Fatal(err)
		}
		defer n.close()
		if err = q.prepare(ctx, n, mnt); err != nil {
			t.Fatal(err)
		}
		proof, err := chunkfs.NewNetworkStore(b, n.networkBudget, block)
		if err != nil {
			t.Fatal(err)
		}
		for _, tx := range completed {
			if err = verifyGCExecutionObjects(ctx, n, &tx, proof, false); err != nil {
				t.Fatal("original owned final IDs and SHA after purge", err)
			}
			for _, f := range tx.Plan.Files {
				r, err := n.volume(f.ID).InspectReferences()
				if err != nil || len(r.References) != 0 || r.Final == nil || !r.Final.GCDone {
					t.Fatal("final-only reference proof", err)
				}
			}
		}
		for _, s := range sources {
			obs, err := proof.InspectOwnedPurge(ctx, s.Key, s.Identity, journal)
			if err != nil || !obs.ExpectedAbsent || !obs.CompletionRecorded || obs.PendingRecorded || obs.ExpectedInTrash || obs.ExpectedStillActive {
				t.Fatal("purged source identity still uncertain", err)
			}
		}
		if err = checkGCReviewJournal(ctx, root, journal); err != nil {
			t.Fatal("SDK quarantine remains", err)
		}
	}()
	stopRO := mount("cold-ro", "-read-only")
	defer stopRO()
	for name := range finals {
		got, err := os.ReadFile(mnt + "/" + name)
		if err != nil || !bytes.Equal(got, seedRead(t, base+"/seed", name)) {
			t.Fatal("cold final-only bytes", err)
		}
		fd, err := os.OpenFile(mnt+"/"+name, os.O_WRONLY, 0)
		if fd != nil {
			fd.Close()
		}
		if !errors.Is(err, syscall.EROFS) {
			t.Fatal("cold final-only RO guard", err)
		}
	}
	stopRO()
	after, err := gcEvidenceDigest(base)
	if err != nil || before != after {
		t.Fatal("GET-only verification changed non-budget evidence", err)
	}
	ledger, err := os.ReadFile(state + "/transfer-budget.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = completionCrashWrite(base+"/approved-cleanup/result.json", map[string]any{"source_objects": 4, "source_bytes": 4 * block, "finals_preserved": 3, "gc_confirmed": 4, "purge_confirmed": 4, "cold_final_only": true, "nil_writer_original_final_identity_and_sha": true, "non_budget_evidence_unchanged_after_cleanup": true, "ledger": json.RawMessage(ledger)}); err != nil {
		t.Fatal(err)
	}
}
