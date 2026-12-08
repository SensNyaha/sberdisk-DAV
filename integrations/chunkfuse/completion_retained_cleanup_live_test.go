//go:build linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestRetainedMultiChunkRealOwnerCleanupAfterCapacityRotation(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_RETAINED_CLEANUP") != "1" {
		t.Skip("exact retained ten-source owner continuation, not stock replay")
	}
	for _, key := range []string{"SBERDISK_APPROVE_LIVE_WRITES", "SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_TRASH_PURGE"} {
		if os.Getenv(key) != "1" {
			t.Fatal("reviewed retained cleanup authority required")
		}
	}
	const base = "/data/completion-gc-prepare"
	p, e := readLifecycleRotationPlan(os.Getenv("SBERDISK_RETAINED_ROTATION"), os.Getenv("SBERDISK_RETAINED_ROTATION_SHA256"))
	if e != nil || p.State != base+"/state" || p.Queue != base+"/queue" || p.Journal != base+"/journal" || p.BudgetBefore.MaximumBytes != 25000000 || p.NextTransferMaximum != 25000000 || p.BudgetBefore.ReservedBytes != 11838209 || p.BudgetBefore.AttemptedOps != 765 || len(p.GCBefore.Admissions) != 6 || len(p.PurgeBefore.Admissions) != 6 || p.NextGC.Owned.MaxJobs != 7 || p.NextGC.Owned.MaxSourceObjects != 16 || p.NextGC.Owned.MaxSourceBytes != 1048576 || p.NextPurge.Owned.MaxJobs != 7 || p.NextPurge.Owned.MaxSourceObjects != 16 || p.NextPurge.Owned.MaxSourceBytes != 1048576 {
		t.Fatal("exact original counter/admission/capacity rotation required", e)
	}
	after, e := p.afterBytes()
	if e != nil {
		t.Fatal(e)
	}
	for key, file := range p.targetFiles() {
		raw, e := rotationReadBytes(file)
		if e != nil || string(raw) != string(after[key]) {
			t.Fatal("exact local capacity rotation not applied; no replay", e)
		}
	}
	evidence, e := rotationEvidence(p.State, p.Queue, p.Journal)
	if e != nil || evidence != p.EvidenceSHA256 {
		t.Fatal("original metadata changed since local review", e)
	}
	gfile, gsha := os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256")
	pgfile, pgsha := os.Getenv("SBERDISK_OWNER_PURGE_POLICY"), os.Getenv("SBERDISK_OWNER_PURGE_POLICY_SHA256")
	g, e := readCleanupPolicy(gfile, gsha)
	if e != nil || policySHA(g) != policySHA(p.NextGC) {
		t.Fatal("source policy mismatch", e)
	}
	pg, e := readOwnerPurgePolicy(pgfile, pgsha)
	if e != nil || ownerPolicySHA(pg) != ownerPolicySHA(p.NextPurge) {
		t.Fatal("purge policy mismatch", e)
	}
	observed, e := readApprovedGCPlan(os.Getenv("SBERDISK_RETAINED_GET_PLAN"), os.Getenv("SBERDISK_RETAINED_GET_PLAN_SHA256"))
	if e != nil || observed.Scope != p.Scope || observed.State != p.State || observed.Queue != p.Queue || observed.QueueID != p.QueueID || observed.SourceObjects != 10 || observed.SourceBytes != 655360 || observed.FinalBytes != 524305 || len(observed.Files) != 1 || observed.Files[0].File != "multichunk-future.bin" {
		t.Fatal("exact ten-source independent GET review required", e)
	}
	var review rotatedStockPreserveReview
	file, sha := os.Getenv("SBERDISK_RETAINED_PRESERVE"), os.Getenv("SBERDISK_RETAINED_PRESERVE_SHA256")
	if e = completionRead(file, &review); e != nil {
		t.Fatal(e)
	}
	got, e := rotationFileSHA(file)
	if e != nil || !validGCSHA(sha) || got != sha || review.Version != 1 || len(review.Finals) != 11 || len(review.Trash) != 4 {
		t.Fatal("exact eleven-final preservation review required", e)
	}
	ids := map[int64]bool{}
	selected := false
	for _, f := range review.Finals {
		if f.File == "" || filepath.IsAbs(f.File) || filepath.Clean(f.File) != f.File || f.File == ".." || strings.HasPrefix(f.File, "../") || f.Final.Identity.ID <= 0 || f.Final.Identity.Size <= 0 || f.Final.Identity.Size > 1<<20 || !validGCSHA(f.Final.SHA256) || ids[f.Final.Identity.ID] {
			t.Fatal("invalid preserved final")
		}
		ids[f.Final.Identity.ID] = true
		if f.File == observed.Files[0].File {
			selected = f.Final == observed.Files[0].Final
		}
	}
	if !selected {
		t.Fatal("selected original final must remain in preservation scope")
	}
	for _, source := range review.Trash {
		if source.Identity.ID <= 0 || source.Identity.Size != 65536 || !validGCSHA(source.SHA256) || ids[source.Identity.ID] {
			t.Fatal("invalid preserved old Trash")
		}
		ids[source.Identity.ID] = true
	}
	if e = checkGCReviewJournal(context.Background(), p.Scope, p.Journal); e != nil {
		t.Fatal("pending SDK operation; recover separately", e)
	}
	c, e := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	cli := currentCompletionCLI(t, true)
	s := rotatedStockSpec{client: c, gc: completionCleanupConfig{Policy: g, SHA256: gsha, Journal: p.Journal}, purge: completionOwnerPurgeConfig{Policy: pg, SHA256: pgsha, Journal: p.Journal}, base: base + "/retained-cleanup", mount: base + "/mnt", block: 65536, maximum: 25000000, priorJobs: 6, finals: review.Finals, trash: review.Trash, sourceNames: []string{"during-gc.bin", "owned-source-canary.bin"}, live: true}
	s.launch = func(ctx context.Context, log *os.File) <-chan error {
		done := make(chan error, 1)
		args := []string{"-backend", "sberdisk", "-action", "mount", "-multi", "-state", p.State, "-completion-queue", p.Queue, "-mountpoint", s.mount, "-sandbox-root", p.Scope, "-sdk-journal-dir", p.Journal, "-token-file", "/run/sberdisk/token.json", "-block-bytes", "65536", "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", "1048576", "-max-live-transfer-bytes", "25000000", "-completion-cleanup-policy", gfile, "-completion-cleanup-policy-sha256", gsha, "-completion-purge-policy", pgfile, "-completion-purge-policy-sha256", pgsha, "-approve-live-writes", "-approve-live-cleanup", "-approve-chunk-delete", "-approve-trash-purge"}
		cmd := exec.CommandContext(ctx, cli, args...)
		cmd.Stdout, cmd.Stderr = log, log
		if e := cmd.Start(); e != nil {
			done <- e
			return done
		}
		go func() { done <- cmd.Wait() }()
		return done
	}
	retainedStockCleanup(t, s, observed)
}
