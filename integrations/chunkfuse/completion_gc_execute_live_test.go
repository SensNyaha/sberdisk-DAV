//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Preparation NEVER executes cleanup. It creates independent stock-client
// evidence and exact private plans so destructive approval can be concrete.
func TestGCExecutionRealProviderPrepareOnly(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_GC_EXECUTION_PREPARE") != "1" {
		t.Skip("explicit independent write-only preparation")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("scoped new-file writes required")
	}
	if !t.Run("stock_clients", func(st *testing.T) { completionFairness(st, true) }) {
		t.Fatal("preparation failed; preserve scope, no replay")
	}
	cli := os.Getenv("SBERDISK_COMPLETION_CLI")
	if cli == "" {
		t.Fatal("current immutable CLI required")
	}
	const base = "/data/completion-fairness"
	q, err := openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := q.allHashes()
	if err != nil || len(hashes) != 2 {
		t.Fatal("two original completed jobs required")
	}
	plans := "/data/gc-execution-plans"
	if os.Mkdir(plans, 0700) != nil {
		t.Fatal("one-use plans already exist")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	var proposal []map[string]any
	for _, hash := range hashes {
		file := filepath.Join(plans, hash+".json")
		cmd := exec.CommandContext(ctx, cli, "-backend", "sberdisk", "-action", "plan-completion-gc", "-multi", "-state", filepath.Join(base, "state"), "-completion-queue", q.dir, "-completion-infohash", hash, "-mountpoint", filepath.Join(base, "mnt"), "-sandbox-root", os.Getenv("SBERDISK_LIVE_TEST_ROOT"), "-sdk-journal-dir", filepath.Join(base, "journal"), "-token-file", "/run/sberdisk/token.json", "-gc-plan-output", file, "-block-bytes", "65536", "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", "1048576", "-max-live-transfer-bytes", "5000000", "-network-max-requests", "4", "-network-rate-mibps", "4")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "CHUNKFS_GC_PLAN_READONLY_PASS") {
			t.Fatal("plan preparation stopped; no deletion/replay")
		}
		var p completionGCPlan
		if completionRead(file, &p) != nil || p.SourceObjects != 1 || p.SourceBytes != 65536 || p.MutationAuthorized {
			t.Fatal("unexpected preparation scope")
		}
		sha, err := gcPlanSHA(p)
		if err != nil {
			t.Fatal(err)
		}
		proposal = append(proposal, map[string]any{"plan_file": file, "plan_sha256": sha, "source_objects": p.SourceObjects, "source_bytes": p.SourceBytes, "final_bytes_retained": p.FinalBytes})
	}
	if err = completionCrashWrite("/data/gc-execution-proposal.json", map[string]any{"version": 1, "root": os.Getenv("SBERDISK_LIVE_TEST_ROOT"), "destructive_approval_required": true, "executed": false, "soft_delete_only": true, "purge": false, "plans": proposal}); err != nil {
		t.Fatal(err)
	}
	t.Log("GC_EXECUTION_REAL_STOCK_FIXTURE_AND_PLANS_READY_NO_DELETIONS")
}

// Audit the uncertain final of a retained preparation, without a writer,
// reconciliation or changes to its original ledger/queue/journal. The input
// evidence volume must be mounted read-only; output is a separate volume.
func TestGCExecutionRetainedFinalReadOnlyAudit(t *testing.T) {
	if os.Getenv("SBERDISK_GC_RETAINED_FINAL_AUDIT") != "1" {
		t.Skip("explicit retained final GET-only audit")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !strings.HasPrefix(root, "/_go_sberdisk_rwtest_v129fairness_") {
		t.Fatal("exact retained preparation scope required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal("read-only client unavailable")
	}
	a, err := chunkfs.NewSberDiskAdapter(c, nil, root, 65536, 1<<20)
	if err != nil {
		t.Fatal("writer-free adapter unavailable")
	}
	files, err := filepath.Glob("/data/completion-fairness/state/volumes/*/manifest.json")
	if err != nil || len(files) != 1 {
		t.Fatal("one retained preparation volume required")
	}
	var m struct {
		Final *struct {
			Key, SHA256               string
			Size                      int64
			Verified, Pruning, GCDone bool
			GCKey                     string
		}
	}
	// Production manifests contain additional fields; decode only this
	// observation with a bounded reader, never rewrite the manifest.
	f, err := os.Open(files[0])
	if err != nil {
		t.Fatal("retained manifest unavailable")
	}
	err = json.NewDecoder(io.LimitReader(f, 4<<20)).Decode(&m)
	closed := f.Close()
	if err != nil || closed != nil || m.Final == nil || m.Final.Size != 32771 || m.Final.Verified || m.Final.Pruning || m.Final.GCDone || m.Final.GCKey != "" || !validGCSHA(m.Final.SHA256) || !strings.HasPrefix(m.Final.Key, "final/") {
		t.Fatal("unexpected retained final state")
	}
	markers, err := filepath.Glob("/data/completion-fairness/journal/*.pending")
	if err != nil || len(markers) != 1 {
		t.Fatal("one retained SDK marker required")
	}
	before, err := os.ReadFile(markers[0])
	if err != nil {
		t.Fatal("retained marker unavailable")
	}
	var pending sdk.PendingUploadInfo
	if json.Unmarshal(before, &pending) != nil || pending.ExpectedSize != m.Final.Size || pending.SourceSHA256 != m.Final.SHA256 {
		t.Fatal("manifest and source digest disagree")
	}
	observed, readErr := reviewGCObject(ctx, a, root, "sberdisk", m.Final.Key, m.Final.Size, m.Final.SHA256, func(_ chunkfs.ObjectIdentity) (int64, string, error) {
		r, err := a.OpenFinal(ctx, m.Final.Key)
		if err != nil {
			return 0, "", err
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(r, 65537))
		return n, hex.EncodeToString(h.Sum(nil)), errors.Join(err, r.Close())
	})
	var api *sdk.APIError
	status := 0
	if errors.As(readErr, &api) {
		status = api.StatusCode
	}
	after, err := os.ReadFile(markers[0])
	unchanged := err == nil && string(before) == string(after)
	result := map[string]any{"final_sha_verified": readErr == nil, "final_bytes": observed.Identity.Size, "http_status": status, "sdk_marker_unchanged": unchanged, "writer": false, "mutations": 0}
	if err = completionCrashWrite("/audit/final-result.json", result); err != nil {
		t.Fatal("separate audit output unavailable")
	}
	t.Logf("RETAINED_FINAL_GET_ONLY verified=%t bytes=%d http=%d marker_unchanged=%t", readErr == nil, observed.Identity.Size, status, unchanged)
	if readErr != nil || !unchanged {
		t.Fatal("read-only observation failed; preserve, no replay")
	}
}

// Same-fixture metadata-only postmortem: no writer, reset or mutation.
func TestGCExecutionPrepareReadOnlyAudit(t *testing.T) {
	if os.Getenv("SBERDISK_GC_PREPARE_READONLY_AUDIT") != "1" {
		t.Skip("explicit retained preparation audit")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal("read-only client unavailable")
	}
	status := func(err error) int {
		var e *sdk.APIError
		if errors.As(err, &e) {
			return e.StatusCode
		}
		return 0
	}
	profile := c.ProfileReachable(ctx)
	_, quota := c.QuoteRaw(ctx)
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !strings.HasPrefix(root, "/_go_sberdisk_rwtest_v129fairness_") {
		t.Fatal("retained exact test root required")
	}
	e, find := c.Find(ctx, root)
	files, err := os.ReadDir("/data/completion-fairness/journal")
	if err != nil {
		t.Fatal("private journal unavailable")
	}
	_, tree := os.Stat("/data/completion-fairness/state/tree.json")
	output := os.Getenv("SBERDISK_GC_PREPARE_AUDIT_OUTPUT")
	if output == "" {
		output = "/data/gc-prepare-readonly-audit.json"
	}
	t.Logf("GC_PREPARE_GET_ONLY_AUDIT profile_ok=%t profile_status=%d quota_ok=%t quota_status=%d quota_cause=%s root_present=%t root_folder=%t root_status=%d journal_files=%d tree_exists=%t", profile == nil, status(profile), quota == nil, status(quota), sdk.TransportFailureKind(quota), find == nil, e.IsFolder, status(find), len(files), tree == nil)
	if err = completionCrashWrite(output, map[string]any{"profile_ok": profile == nil, "profile_status": status(profile), "quota_ok": quota == nil, "quota_status": status(quota), "quota_cause": sdk.TransportFailureKind(quota), "root_present": find == nil, "root_status": status(find), "journal_files": len(files), "tree_exists": tree == nil}); err != nil {
		t.Fatal(err)
	}
}
