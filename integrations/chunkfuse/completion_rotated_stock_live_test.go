//go:build linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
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
	if plan.State != base+"/state" || plan.Queue != base+"/queue" || plan.Journal != base+"/journal" || plan.NextTransferMaximum != 6_000_000 || plan.BudgetBefore.MaximumBytes != 5_000_000 || plan.BudgetBefore.ReservedBytes != 4_911_612 || plan.BudgetBefore.AttemptedOps != 239 || plan.NextGC.Owned.MaxJobs != 2 || plan.NextGC.Owned.MaxSourceObjects != 2 || plan.NextGC.Owned.MaxSourceBytes != 131072 || plan.NextPurge.Owned.MaxJobs != 2 || plan.NextPurge.Owned.MaxSourceObjects != 2 || plan.NextPurge.Owned.MaxSourceBytes != 131072 || len(plan.GCBefore.Admissions) != 1 || len(plan.PurgeBefore.Admissions) != 1 {
		t.Fatal("exact original one-job scope and resource ceilings required")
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
	if e != nil || !validGCSHA(reviewSHA) || h != reviewSHA || review.Version != 1 || len(review.Finals) != 5 || len(review.Trash) != 4 {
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
	s := rotatedStockSpec{client: c, gc: completionCleanupConfig{Policy: g, SHA256: gcSHA, Journal: plan.Journal}, purge: completionOwnerPurgeConfig{Policy: pg, SHA256: pgSHA, Journal: plan.Journal}, base: base + "/rotated-stock", mount: base + "/mnt", block: 65536, maximum: 6_000_000, priorJobs: 1, finals: review.Finals, trash: review.Trash, sourceNames: []string{"during-gc.bin", "owned-source-canary.bin"}, live: true}
	s.launch = func(ctx context.Context, log *os.File) <-chan error {
		done := make(chan error, 1)
		args := []string{"-backend", "sberdisk", "-action", "mount", "-multi", "-state", plan.State, "-completion-queue", plan.Queue, "-mountpoint", s.mount, "-sandbox-root", plan.Scope, "-sdk-journal-dir", plan.Journal, "-token-file", "/run/sberdisk/token.json", "-block-bytes", "65536", "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", "1048576", "-max-live-transfer-bytes", "6000000", "-completion-cleanup-policy", gcFile, "-completion-cleanup-policy-sha256", gcSHA, "-completion-purge-policy", pgFile, "-completion-purge-policy-sha256", pgSHA, "-approve-live-writes", "-approve-live-cleanup", "-approve-chunk-delete", "-approve-trash-purge"}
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
