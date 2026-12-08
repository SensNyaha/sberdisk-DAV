//go:build linux

package main

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Production consumer with a nil SDK writer: the exact under-capacity policy
// must only adopt complete old receipts and defer the retained ten-source job.
func TestCompletionCleanupRealRetiredCapacityReadonlyDiagnostic(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_CLEANUP_CAPACITY_DIAGNOSTIC") != "1" {
		t.Skip("exact retained scope; nil-writer real capacity diagnostic")
	}
	const base = "/data/completion-gc-prepare"
	g, e := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if e != nil || !g.owned() || g.Owned.State != base+"/state" || g.Owned.Queue != base+"/queue" || g.Owned.MaxJobs != 7 || g.Owned.MaxSourceObjects != 15 || g.Owned.MaxSourceBytes != 983040 {
		t.Fatal("exact retained under-capacity policy required", e)
	}
	p, e := readApprovedGCPlan(os.Getenv("SBERDISK_CAPACITY_GET_PLAN"), os.Getenv("SBERDISK_CAPACITY_GET_PLAN_SHA256"))
	if e != nil || p.State != g.Owned.State || p.Queue != g.Owned.Queue || p.Scope != g.Owned.Scope || p.QueueID != g.Owned.QueueID || p.SourceObjects != 10 || p.SourceBytes != 655360 || p.FinalBytes != 524305 || len(p.Files) != 1 || p.Files[0].File != "multichunk-future.bin" {
		t.Fatal("exact independent ten-source/final review required", e)
	}
	c, e := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	s := rotatedStockSpec{client: c, gc: completionCleanupConfig{Policy: g, SHA256: os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"), Journal: base + "/journal"}, mount: base + "/mnt", block: 65536, maximum: 25000000}
	n, b, q, proof := rotatedStockReader(t, s)
	defer b.Close()
	defer n.close()
	stats := b.Stats()
	if stats.ReservedBytes != 11813633 || stats.AttemptedOps != 746 {
		t.Fatal("exact original ledger required; no replay")
	}
	v, id, e := n.completionVolume(p.Files[0].File)
	if e != nil || id != p.Files[0].ID {
		t.Fatal("selected route changed", e)
	}
	r, e := v.InspectReferences()
	if e != nil || len(r.References) != 10 || r.ManifestSHA256 != p.Manifests[id] || r.Final == nil || !r.Final.Verified || r.Final.SHA256 != p.Files[0].Final.SHA256 {
		t.Fatal("retained sources/final changed", e)
	}
	before, e := gcEvidenceDigest(filepath.Dir(g.Owned.State))
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	w := &completionCleanupWorker{cfg: s.gc, proof: proof, done: map[string]bool{}}
	for i := 0; i < 3; i++ {
		if e = w.ready(ctx, n, q); e != nil || w.stopped.Load() {
			t.Fatal("real capacity must defer without writer", e)
		}
	}
	text := output.String()
	if strings.Count(text, "CHUNKFS_COMPLETION_CLEANUP_LIMIT_REACHED") != 1 || !strings.Contains(text, "required_jobs=7 max_jobs=7 required_source_objects=16 max_source_objects=15 required_source_bytes=1048576 max_source_bytes=983040") {
		t.Fatal("real retired capacity diagnostic missing")
	}
	for _, secret := range []string{p.Scope, p.InfoHash, p.Files[0].File, s.gc.SHA256} {
		if strings.Contains(text, secret) {
			t.Fatal("private capacity data logged")
		}
	}
	after, e := gcEvidenceDigest(filepath.Dir(g.Owned.State))
	if e != nil || before != after || len(ownedLedger(t, q).Admissions) != 6 {
		t.Fatal("read-only capacity consumer changed evidence", e)
	}
	if e = checkGCReviewJournal(ctx, p.Scope, s.gc.Journal); e != nil {
		t.Fatal("pending SDK evidence", e)
	}
	t.Logf("REAL_RETIRED_CAPACITY_DIAGNOSTIC_READONLY_PASS sources=10 required_lifetime_sources=16 maximum=15 warnings=1 admissions=6 sdk_writer=false evidence_unchanged=true ledger=%d attempts=%d", b.Stats().ReservedBytes, b.Stats().AttemptedOps)
}
