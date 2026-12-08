//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type purgeProgressColdJob struct {
	InfoHash string
	Value    byte
}
type purgeProgressColdReview struct {
	Version           int
	Jobs              []purgeProgressColdJob
	Preserve          rotatedStockPreserveReview
	OriginalState     map[string]string
	ExpectedReserved  int64
	ExpectedAttempts  uint64
	BaselineAvailable int64
}

func TestOwnerPurgeProgressRealRecoveredColdAudit(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_PURGE_PROGRESS_COLD") != "1" {
		t.Skip("explicit fresh nil-writer recovered cold audit")
	}
	for _, key := range []string{"SBERDISK_APPROVE_LIVE_WRITES", "SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_TRASH_PURGE"} {
		if os.Getenv(key) != "" {
			t.Fatal("cold audit forbids mutation approvals")
		}
	}
	file, sha := os.Getenv("SBERDISK_PURGE_PROGRESS_COLD_REVIEW"), os.Getenv("SBERDISK_PURGE_PROGRESS_COLD_SHA256")
	var review purgeProgressColdReview
	if e := completionRead(file, &review); e != nil {
		t.Fatal(e)
	}
	got, e := rotationFileSHA(file)
	if e != nil || !validGCSHA(sha) || got != sha || review.Version != 1 || len(review.Jobs) != 2 || len(review.Preserve.Finals) != 6 || len(review.Preserve.Trash) != 4 || review.ExpectedReserved != 6_501_299 || review.ExpectedAttempts != 431 || review.BaselineAvailable <= 8192 {
		t.Fatal("exact recovered audit review required", e)
	}
	values := map[string]byte{}
	for _, j := range review.Jobs {
		if !validCompletionHash(j.InfoHash) || values[j.InfoHash] != 0 || (j.Value != 149 && j.Value != 211) {
			t.Fatal("invalid reviewed new job")
		}
		values[j.InfoHash] = j.Value
	}
	gcFile, gcSHA := os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256")
	pgFile, pgSHA := os.Getenv("SBERDISK_OWNER_PURGE_POLICY"), os.Getenv("SBERDISK_OWNER_PURGE_POLICY_SHA256")
	g, e := readCleanupPolicy(gcFile, gcSHA)
	if e != nil || !g.owned() || g.Owned.MaxJobs != 4 || g.Owned.MaxSourceObjects != 4 || g.Owned.MaxSourceBytes != 262144 {
		t.Fatal("exact current source policy required", e)
	}
	pg, e := readOwnerPurgePolicy(pgFile, pgSHA)
	if e != nil || pg.GCPolicySHA256 != gcSHA || !samePolicyBinding(pg.Owned, *g.Owned) {
		t.Fatal("exact current purge policy required", e)
	}
	const base = "/data/completion-gc-prepare"
	if g.Owned.State != base+"/state" || g.Owned.Queue != base+"/queue" {
		t.Fatal("original retained namespace required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c, e := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	if e = c.ProfileReachable(ctx); e != nil {
		t.Fatal("normal verified-TLS auth GET", e)
	}
	s := rotatedStockSpec{client: c, gc: completionCleanupConfig{Policy: g, SHA256: gcSHA, Journal: base + "/journal"}, purge: completionOwnerPurgeConfig{Policy: pg, SHA256: pgSHA, Journal: base + "/journal"}, mount: base + "/mnt", block: 65536, maximum: 10_000_000}
	n, b, q, proof := rotatedStockReader(t, s)
	defer func() { n.close(); b.Close() }()
	if b.Stats().ReservedBytes != review.ExpectedReserved || b.Stats().AttemptedOps != review.ExpectedAttempts {
		t.Fatal("one-use audit ledger changed; do not reset")
	}
	if e = q.gcFence(ctx); e != nil {
		t.Fatal("GET recovery must complete before this audit", e)
	}
	if e = checkGCReviewJournal(ctx, n.scope, s.gc.Journal); e != nil {
		t.Fatal(e)
	}
	l := ownedLedger(t, q)
	pl, e := q.readOwnerPurgeLedgerLocked()
	if e != nil || len(l.Admissions) != 4 || len(pl.Admissions) != 4 || len(l.History) != 2 || len(pl.History) != 2 {
		t.Fatal("cumulative authority/history lost", e)
	}
	if len(review.OriginalState) == 0 {
		t.Fatal("original state evidence required")
	}
	for file, want := range review.OriginalState {
		if !strings.HasPrefix(file, base+"/state/") || !validGCSHA(want) {
			t.Fatal("invalid original state review")
		}
		got, e := rotationFileSHA(file)
		if e != nil || got != want {
			t.Fatal("old manifest/payload evidence changed", e)
		}
	}
	var gcs []completionGCTx
	var pts []completionPurgeTx
	if e = q.locked(ctx, func() error {
		all, e := q.gcReceiptsLocked()
		if e != nil {
			return e
		}
		allp, e := q.purgeReceiptsLocked()
		if e != nil {
			return e
		}
		for _, x := range all {
			if values[x.Plan.InfoHash] != 0 {
				if x.Phase != "complete" || x.OwnedPolicySHA256 != gcSHA || x.Plan.SourceObjects != 1 || x.Plan.SourceBytes != 65536 {
					return errNSInvalid
				}
				gcs = append(gcs, x)
				for _, p := range allp {
					if p.Scoped != nil && p.Scoped.GCPlanSHA256 == x.PlanSHA256 {
						if p.Phase != "complete" || p.Scoped.PolicySHA256 != pgSHA {
							return errNSInvalid
						}
						pts = append(pts, p)
					}
				}
			}
		}
		return nil
	}); e != nil || len(gcs) != 2 || len(pts) != 2 {
		t.Fatal("exact two completed recovered jobs required", e)
	}
	expected := map[string]string{}
	for _, gc := range gcs {
		if e = verifyGCExecutionObjects(ctx, n, &gc, proof, false); e != nil {
			t.Fatal("new ordinary final ID/whole SHA", e)
		}
		if e = verifyOwnedGCOrigins(gc, s.gc.Journal); e != nil {
			t.Fatal("original owned source provenance", e)
		}
		for _, f := range gc.Plan.Files {
			h := sha256.Sum256(bytes.Repeat([]byte{values[gc.Plan.InfoHash]}, 4096))
			if f.Final.SHA256 != hex.EncodeToString(h[:]) || f.Final.Identity.Size != 4096 {
				t.Fatal("new final differs from original torrent bytes")
			}
			expected[f.File] = f.Final.SHA256
			for _, src := range f.Sources {
				o, e := proof.InspectOwnedPurge(ctx, src.Key, src.Identity, s.gc.Journal)
				if e != nil || !o.ExpectedAbsent || !o.CompletionRecorded || o.PendingRecorded || o.ExpectedInTrash || o.ExpectedStillActive {
					t.Fatal("exact new source permanently absent", e)
				}
			}
		}
	}
	for _, f := range review.Preserve.Finals {
		id, e := proof.InspectObject(ctx, f.Final.Key)
		if e != nil || id != f.Final.Identity {
			t.Fatal("old final identity", e)
		}
		v, _, e := n.completionVolume(f.File)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || r.Final == nil || r.Final.Key != f.Final.Key || r.Final.SHA256 != f.Final.SHA256 {
			t.Fatal("old final route changed", e)
		}
		expected[f.File] = f.Final.SHA256
	}
	for _, src := range review.Preserve.Trash {
		o, e := proof.InspectOwnedPurge(ctx, src.Key, src.Identity, s.gc.Journal)
		if e != nil || !o.ExpectedInTrash || o.ExpectedStillActive || o.AttemptRecorded || o.CompletionRecorded || o.PendingRecorded {
			t.Fatal("old owned Trash changed", e)
		}
	}
	for _, name := range []string{"during-gc.bin", "owned-source-canary.bin"} {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 {
			t.Fatal("old active source refs", e)
		}
		src := r.References[0]
		id, e := proof.InspectObject(ctx, src.Key)
		if e != nil || id.ID <= 0 || id.Size != 65536 {
			t.Fatal(e)
		}
		p, e := proof.Get(ctx, src.Key)
		h := sha256.Sum256(p)
		if e != nil || hex.EncodeToString(h[:]) != src.SHA256 {
			t.Fatal("old source whole SHA", e)
		}
		value := byte(91)
		if name == "during-gc.bin" {
			value = 73
		}
		h = sha256.Sum256(bytes.Repeat([]byte{value}, 4096))
		expected[name] = hex.EncodeToString(h[:])
	}
	quota, e := proof.ReadQuota(ctx)
	if e != nil || quota.AvailableBytes-review.BaselineAvailable != -8192 {
		t.Fatal("quota delta from retained last complete pre-run snapshot", e)
	}
	before, e := gcEvidenceDigest(base)
	if e != nil {
		t.Fatal(e)
	}
	wg := &completionCleanupWorker{cfg: s.gc, proof: proof, done: map[string]bool{}}
	wp := &completionOwnerPurgeWorker{cfg: s.purge, proof: proof, done: map[string]bool{}}
	if e = wg.ready(ctx, n, q); e != nil {
		t.Fatal("completed source consumer without writer", e)
	}
	if e = wp.ready(ctx, n, q); e != nil {
		t.Fatal("completed purge consumer without writer", e)
	}
	after, e := gcEvidenceDigest(base)
	if e != nil || after != before {
		t.Fatal("completed consumers changed evidence", e)
	}
	ro, e := fs.Mount(s.mount, &treeDir{ns: n, id: nsRoot}, &fs.Options{MountOptions: fuse.MountOptions{Options: []string{"ro"}}})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := ro.Unmount(); e != nil {
			t.Error(e)
		}
		ro.Wait()
	}()
	for name, want := range expected {
		data, e := os.ReadFile(filepath.Join(s.mount, name))
		h := sha256.Sum256(data)
		if e != nil || hex.EncodeToString(h[:]) != want {
			t.Fatal("cold kernel original/new bytes", e)
		}
		fd, e := os.OpenFile(filepath.Join(s.mount, name), os.O_WRONLY, 0)
		if fd != nil {
			fd.Close()
		}
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("cold kernel not RO", e)
		}
	}
	if e = completionCrashWrite(base+"/owner-purge-progress/recovered-cold-result.json", map[string]any{"new_gc": gcs, "new_purge": pts, "cold_files": len(expected), "old_finals": 6, "old_trash": 4, "old_source_refs": 2, "original_state_files": len(review.OriginalState), "cold_writer": false, "completed_evidence_unchanged": true, "quota_baseline": "retained last complete pre-run purge snapshot", "net_quota_delta": quota.AvailableBytes - review.BaselineAvailable, "ledger": b.Stats()}); e != nil {
		t.Fatal(e)
	}
	t.Logf("OWNER_PURGE_PROGRESS_GET_RECOVERED_COLD_AUDIT_PASS new_jobs=2 cold_files=%d old_finals=6 old_trash=4 old_refs=2 ledger=%d", len(expected), b.Stats().ReservedBytes)
}
