//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type rotatedStockPreserveReview struct {
	Version int
	Finals  []completionGCFile
	Trash   []completionGCObject
}

func TestRotatedStockRealProductionCLIUninterruptedLifecycle(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ROTATED_STOCK") != "1" {
		t.Skip("explicit resource-approved new real future lifecycle")
	}
	rotatedStockLive(t, rotatedStockLiveScope{beforeMaximum: 5_000_000, beforeReserved: 4_911_612, beforeAttempts: 239, maximum: 6_000_000, previousJobs: 1, jobs: 2, sources: 2, sourceBytes: 131072, oldFinals: 5, work: "rotated-stock"})
}

func TestRotatedStockRealMultiChunkProductionLifecycle(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_MULTICHUNK_STOCK") != "1" {
		t.Skip("explicit exact new multi-chunk real stock lifecycle")
	}
	rotatedStockLive(t, rotatedStockLiveScope{beforeMaximum: 10_000_000, beforeReserved: 8_180_061, beforeAttempts: 654, maximum: 25_000_000, previousJobs: 6, jobs: 7, sources: 15, sourceBytes: 983040, oldFinals: 10, work: "multichunk-stock", name: "multichunk-future.bin", data: deterministicStockPayload(8*65536 + 17), timeout: 16 * time.Minute})
}

func TestRotatedStockRealRetiredAwareUninterruptedLifecycle(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_RETIRED_AWARE_STOCK") != "1" {
		t.Skip("new exact retired-aware real stock lifecycle")
	}
	rotatedStockLive(t, rotatedStockLiveScope{beforeMaximum: 25000000, beforeReserved: 20226705, beforeAttempts: 1054, maximum: 75000000, previousJobs: 7, jobs: 8, sources: 80, sourceBytes: 5242880, oldFinals: 11, work: "retired-aware-stock", name: "retired-aware-future.bin", data: deterministicStockPayload((1 << 20) - 17), timeout: 24 * time.Minute, maximumNewSources: 64})
}

type rotatedStockLiveScope struct {
	beforeMaximum, beforeReserved, maximum, sourceBytes int64
	beforeAttempts                                      uint64
	previousJobs, jobs, sources, oldFinals              int
	work, name                                          string
	data                                                []byte
	timeout                                             time.Duration
	maximumNewSources                                   int64
}

func rotatedStockLive(t *testing.T, scope rotatedStockLiveScope) {
	t.Helper()
	for _, key := range []string{"SBERDISK_APPROVE_LIVE_WRITES", "SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_TRASH_PURGE", "SBERDISK_APPROVE_TRANSFER_LIMIT_INCREASE"} {
		if os.Getenv(key) != "1" {
			t.Fatal("explicit reviewed resource/write/cleanup/purge authority required")
		}
	}
	plan, e := readLifecycleRotationPlan(os.Getenv("SBERDISK_ROTATION_PLAN"), os.Getenv("SBERDISK_ROTATION_PLAN_SHA256"))
	if e != nil {
		t.Fatal("exact approved local rotation plan required", e)
	}
	const base = "/data/completion-gc-prepare"
	if plan.State != base+"/state" || plan.Queue != base+"/queue" || plan.Journal != base+"/journal" || plan.NextTransferMaximum != scope.maximum || plan.BudgetBefore.MaximumBytes != scope.beforeMaximum || plan.BudgetBefore.ReservedBytes != scope.beforeReserved || plan.BudgetBefore.AttemptedOps != scope.beforeAttempts || plan.NextGC.Owned.MaxJobs != scope.jobs || plan.NextGC.Owned.MaxSourceObjects != scope.sources || plan.NextGC.Owned.MaxSourceBytes != scope.sourceBytes || plan.NextPurge.Owned.MaxJobs != scope.jobs || plan.NextPurge.Owned.MaxSourceObjects != scope.sources || plan.NextPurge.Owned.MaxSourceBytes != scope.sourceBytes || len(plan.GCBefore.Admissions) != scope.previousJobs || len(plan.PurgeBefore.Admissions) != scope.previousJobs {
		t.Fatal("exact original scope and resource ceilings required")
	}
	gcFile, gcSHA := os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256")
	pgFile, pgSHA := os.Getenv("SBERDISK_OWNER_PURGE_POLICY"), os.Getenv("SBERDISK_OWNER_PURGE_POLICY_SHA256")
	g, e := readCleanupPolicy(gcFile, gcSHA)
	if e != nil || policySHA(g) != policySHA(plan.NextGC) {
		t.Fatal("approved next source policy differs", e)
	}
	pg, e := readOwnerPurgePolicy(pgFile, pgSHA)
	if e != nil || ownerPolicySHA(pg) != ownerPolicySHA(plan.NextPurge) {
		t.Fatal("approved next purge policy differs", e)
	}
	after, e := plan.afterBytes()
	if e != nil {
		t.Fatal(e)
	}
	for key, file := range plan.targetFiles() {
		current, e := rotationReadBytes(file)
		if e != nil || string(current) != string(after[key]) {
			t.Fatal("original local rotation is not exactly applied; no replay", e)
		}
	}
	current, e := rotationEvidence(plan.State, plan.Queue, plan.Journal)
	if e != nil || current != plan.EvidenceSHA256 {
		t.Fatal("original evidence changed since reviewed rotation", e)
	}
	var review rotatedStockPreserveReview
	reviewFile, reviewSHA := os.Getenv("SBERDISK_ROTATED_PRESERVE_REVIEW"), os.Getenv("SBERDISK_ROTATED_PRESERVE_SHA256")
	if e = completionRead(reviewFile, &review); e != nil {
		t.Fatal("exact original preservation review required", e)
	}
	h, e := rotationFileSHA(reviewFile)
	if e != nil || !validGCSHA(reviewSHA) || h != reviewSHA || review.Version != 1 || len(review.Finals) != scope.oldFinals || len(review.Trash) != 4 {
		t.Fatal("preservation review hash/count differs", e)
	}
	ids := map[int64]bool{}
	for _, f := range review.Finals {
		if f.File == "" || filepath.IsAbs(f.File) || filepath.Clean(f.File) != f.File || f.File == ".." || strings.HasPrefix(f.File, "../") || f.Final.Identity.ID <= 0 || f.Final.Identity.Size <= 0 || f.Final.Identity.Size > 1<<20 || !validGCSHA(f.Final.SHA256) || ids[f.Final.Identity.ID] {
			t.Fatal("invalid original final review")
		}
		ids[f.Final.Identity.ID] = true
	}
	for _, s := range review.Trash {
		if s.Identity.ID <= 0 || s.Identity.Size != 65536 || !validGCSHA(s.SHA256) || ids[s.Identity.ID] {
			t.Fatal("invalid original owned Trash review")
		}
		ids[s.Identity.ID] = true
	}
	if e = checkGCReviewJournal(context.Background(), plan.Scope, plan.Journal); e != nil {
		t.Fatal("pending SDK evidence; recover separately without replay", e)
	}
	cli := currentCompletionCLI(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c, e := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	if e = c.ProfileReachable(ctx); e != nil {
		t.Fatal("verified-TLS auth GET before writer", e)
	}
	s := rotatedStockSpec{client: c, gc: completionCleanupConfig{Policy: g, SHA256: gcSHA, Journal: plan.Journal}, purge: completionOwnerPurgeConfig{Policy: pg, SHA256: pgSHA, Journal: plan.Journal}, base: base + "/" + scope.work, mount: base + "/mnt", block: 65536, maximum: scope.maximum, priorJobs: scope.previousJobs, finals: review.Finals, trash: review.Trash, sourceNames: []string{"during-gc.bin", "owned-source-canary.bin"}, live: true, lifecycleName: scope.name, lifecycleData: scope.data, lifecycleTimeout: scope.timeout, lifecycleMaxSources: scope.maximumNewSources}
	s.launch = func(ctx context.Context, log *os.File) <-chan error {
		done := make(chan error, 1)
		args := []string{"-backend", "sberdisk", "-action", "mount", "-multi", "-state", plan.State, "-completion-queue", plan.Queue, "-mountpoint", s.mount, "-sandbox-root", plan.Scope, "-sdk-journal-dir", plan.Journal, "-token-file", "/run/sberdisk/token.json", "-block-bytes", "65536", "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", "1048576", "-max-live-transfer-bytes", fmt.Sprint(scope.maximum), "-completion-cleanup-policy", gcFile, "-completion-cleanup-policy-sha256", gcSHA, "-completion-purge-policy", pgFile, "-completion-purge-policy-sha256", pgSHA, "-approve-live-writes", "-approve-live-cleanup", "-approve-chunk-delete", "-approve-trash-purge"}
		cmd := exec.CommandContext(ctx, cli, args...)
		cmd.Stdout, cmd.Stderr = log, log
		if e := cmd.Start(); e != nil {
			done <- e
			return done
		}
		go func() { done <- cmd.Wait() }()
		return done
	}
	rotatedStockLifecycle(t, s)
}
