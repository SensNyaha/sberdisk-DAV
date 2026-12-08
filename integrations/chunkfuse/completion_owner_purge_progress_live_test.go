//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestOwnerPurgeRealStockDisjointProgressDuringAdmission(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_PURGE_PROGRESS") != "1" {
		t.Skip("explicit bounded real admitted-purge/client progress")
	}
	ownerPurgeProgressLive(t, purgeProgressLiveScope{6_000_000, 5_829_555, 334, 2, 4, 6, "owner-purge-progress", [2]string{}, 0})
}

func TestOwnerPurgeRealFreshStockDisjointProgress(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_PURGE_PROGRESS_FRESH") != "1" {
		t.Skip("new exact reviewed scope after retained failure/recovery")
	}
	ownerPurgeProgressLive(t, purgeProgressLiveScope{10_000_000, 6_996_616, 483, 4, 6, 8, "owner-purge-progress-fresh", [2]string{"purge-progress-fresh-a.bin", "purge-progress-fresh-b.bin"}, 0})
}

func TestOwnerPurgeRealEOFFixedStockDisjointProgress(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_PURGE_PROGRESS_EOF_FIXED") != "1" {
		t.Skip("new one-use scope after pre-mutation EOF; exact refreshed counter")
	}
	ownerPurgeProgressLive(t, purgeProgressLiveScope{10_000_000, 6_996_616, 483, 4, 6, 8, "owner-purge-progress-eof-fixed", [2]string{"purge-progress-eof-fixed-a.bin", "purge-progress-eof-fixed-b.bin"}, 494})
}

type purgeProgressLiveScope struct {
	beforeMaximum, beforeReserved        int64
	beforeAttempts                       uint64
	previousJobs, maximumJobs, oldFinals int
	work                                 string
	names                                [2]string
	runAttempts                          uint64
}

func ownerPurgeProgressLive(t *testing.T, scope purgeProgressLiveScope) {
	t.Helper()
	for _, key := range []string{"SBERDISK_APPROVE_LIVE_WRITES", "SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_TRASH_PURGE"} {
		if os.Getenv(key) != "1" {
			t.Fatal("reviewed write/cleanup/purge authority required")
		}
	}
	p, e := readLifecycleRotationPlan(os.Getenv("SBERDISK_PURGE_PROGRESS_ROTATION"), os.Getenv("SBERDISK_PURGE_PROGRESS_ROTATION_SHA256"))
	if e != nil {
		t.Fatal("exact reviewed rotation plan required", e)
	}
	const base = "/data/completion-gc-prepare"
	if p.State != base+"/state" || p.Queue != base+"/queue" || p.Journal != base+"/journal" || p.NextTransferMaximum != 10_000_000 || p.BudgetBefore.MaximumBytes != scope.beforeMaximum || p.BudgetBefore.ReservedBytes != scope.beforeReserved || p.BudgetBefore.AttemptedOps != scope.beforeAttempts || p.NextGC.Owned.MaxJobs != scope.maximumJobs || p.NextGC.Owned.MaxSourceObjects != scope.maximumJobs || p.NextGC.Owned.MaxSourceBytes != int64(scope.maximumJobs)*65536 || p.NextPurge.Owned.MaxJobs != scope.maximumJobs || p.NextPurge.Owned.MaxSourceObjects != scope.maximumJobs || p.NextPurge.Owned.MaxSourceBytes != int64(scope.maximumJobs)*65536 || len(p.GCBefore.Admissions) != scope.previousJobs || len(p.PurgeBefore.Admissions) != scope.previousJobs {
		t.Fatal("exact original spend/history and next bounded ceilings required")
	}
	after, e := p.afterBytes()
	if e != nil {
		t.Fatal(e)
	}
	if scope.runAttempts != 0 {
		// A separate reviewed run may bind an exact later metadata-only
		// counter. All original spend, policies, namespace evidence and
		// admissions stay bound to the applied rotation; no drift/reset.
		if scope.runAttempts <= p.BudgetBefore.AttemptedOps {
			t.Fatal("refreshed counter must preserve prior attempts")
		}
		budget := p.BudgetBefore
		budget.MaximumBytes = p.NextTransferMaximum
		budget.AttemptedOps = scope.runAttempts
		after["budget"], e = rotationEncoded(budget, false)
		if e != nil {
			t.Fatal(e)
		}
	}
	for key, file := range p.targetFiles() {
		raw, e := rotationReadBytes(file)
		if e != nil || string(raw) != string(after[key]) {
			t.Fatal("local rotation not exactly applied; no replay", e)
		}
	}
	evidence, e := rotationEvidence(p.State, p.Queue, p.Journal)
	if e != nil || evidence != p.EvidenceSHA256 {
		t.Fatal("evidence changed since approved local rotation", e)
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
	var review rotatedStockPreserveReview
	file, sha := os.Getenv("SBERDISK_PURGE_PROGRESS_PRESERVE"), os.Getenv("SBERDISK_PURGE_PROGRESS_PRESERVE_SHA256")
	if e = completionRead(file, &review); e != nil {
		t.Fatal(e)
	}
	got, e := rotationFileSHA(file)
	if e != nil || !validGCSHA(sha) || got != sha || review.Version != 1 || len(review.Finals) != scope.oldFinals || len(review.Trash) != 4 {
		t.Fatal("exact preservation review mismatch", e)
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
			t.Fatal("invalid original Trash review")
		}
		ids[s.Identity.ID] = true
	}
	if e = checkGCReviewJournal(context.Background(), p.Scope, p.Journal); e != nil {
		t.Fatal("pending SDK evidence; recover separately", e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c, e := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	if e = c.ProfileReachable(ctx); e != nil {
		t.Fatal("normal verified-TLS auth GET before writer", e)
	}
	s := rotatedStockSpec{client: c, gc: completionCleanupConfig{Policy: g, SHA256: gsha, Journal: p.Journal}, purge: completionOwnerPurgeConfig{Policy: pg, SHA256: pgsha, Journal: p.Journal}, base: base + "/" + scope.work, mount: base + "/mnt", block: 65536, maximum: 10_000_000, priorJobs: scope.previousJobs, finals: review.Finals, trash: review.Trash, sourceNames: []string{"during-gc.bin", "owned-source-canary.bin"}, live: true, progressNames: scope.names}
	ownerPurgeStockProgress(t, s)
}
