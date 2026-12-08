//go:build linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestGCNormalPreparationSDKKernelFUSE(t *testing.T) {
	runCompletionClientScenario(t, false, true)
}

func TestGCNormalPreparationRealProvider(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_GC_NORMAL_PREPARE") != "1" {
		t.Skip("explicit independent normal-path GC preparation")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("scoped new-file writes required")
	}
	runCompletionClientScenario(t, true, true)
}

// Uses the unchanged stock single/multifile acceptance, with its normal SDK
// transport and a lower 5-MB cap. No fault injection, cleanup or purge. Live
// plans run through the actual CLI after the original ledger owner closes;
// loopback tests use the same production action with a writer-free adapter.
func prepareNormalCompletionGCPlans(t *testing.T, ctx context.Context, base, root, cli string, live bool, client *sdk.Client, block, maxFile, capBytes int64, policy networkPolicy) {
	t.Helper()
	state, queue, mnt, journal := filepath.Join(base, "state"), filepath.Join(base, "queue"), filepath.Join(base, "mnt"), filepath.Join(base, "journal")
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := q.allHashes()
	if err != nil || len(hashes) != 2 {
		t.Fatal("original single and multifile jobs required")
	}
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	plans := filepath.Join(base, "gc-plans")
	if err = os.Mkdir(plans, 0700); err != nil {
		t.Fatal("one-use private plan directory already exists")
	}
	var proposal []map[string]any
	objects, bytes, finals := 0, int64(0), 0
	for _, hash := range hashes {
		output := filepath.Join(plans, hash+".json")
		if live {
			args := []string{"-backend", "sberdisk", "-action", "plan-completion-gc", "-multi", "-state", state, "-completion-queue", queue, "-completion-infohash", hash, "-mountpoint", mnt, "-sandbox-root", root, "-sdk-journal-dir", journal, "-token-file", "/run/sberdisk/token.json", "-gc-plan-output", output, "-block-bytes", strconv.FormatInt(block, 10), "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", strconv.FormatInt(maxFile, 10), "-max-live-transfer-bytes", strconv.FormatInt(capBytes, 10), "-network-max-requests", "4", "-network-rate-mibps", "4"}
			out, err := exec.CommandContext(ctx, cli, args...).CombinedOutput()
			if err != nil || !strings.Contains(string(out), "CHUNKFS_GC_PLAN_READONLY_PASS") {
				t.Fatal("actual CLI plan stopped; preserve scope, no deletion/replay")
			}
		} else {
			a, err := chunkfs.NewSberDiskAdapter(client, nil, root, block, maxFile)
			if err != nil {
				t.Fatal(err)
			}
			budget, err := chunkfs.NewTransferBudget(a, state, root, capBytes, block, maxFile)
			if err != nil {
				t.Fatal(err)
			}
			err = runGCPlanAction(ctx, state, queue, mnt, hash, journal, output, budget, block, 131072, 262144, maxFile, policy, false)
			closed := budget.Close()
			if err != nil || closed != nil {
				t.Fatal("production GET-only plan action failed", err, closed)
			}
		}
		var p completionGCPlan
		if completionRead(output, &p) != nil || p.SourceObjects <= 0 || p.SourceObjects > 32 || p.SourceBytes != int64(p.SourceObjects)*block || p.MutationAuthorized || p.InfoHash != hash {
			t.Fatal("unexpected bounded preparation scope")
		}
		sha, err := gcPlanSHA(p)
		if err != nil {
			t.Fatal(err)
		}
		proposal = append(proposal, map[string]any{"plan_file": output, "plan_sha256": sha, "source_objects": p.SourceObjects, "source_bytes": p.SourceBytes, "final_bytes_retained": p.FinalBytes, "files": len(p.Files)})
		objects, bytes, finals = objects+p.SourceObjects, bytes+p.SourceBytes, finals+len(p.Files)
	}
	after, err := gcEvidenceDigest(base)
	if err != nil || after != before || finals != 3 {
		t.Fatal("review changed evidence or file scope")
	}
	if err = completionCrashWrite(filepath.Join(base, "gc-proposal.json"), map[string]any{"version": 1, "root": root, "destructive_approval_required": true, "executed": false, "soft_delete_only": true, "purge": false, "plans": proposal}); err != nil {
		t.Fatal(err)
	}
	t.Logf("NORMAL_STOCK_SINGLE_MULTI_GC_PLANS_READY_NO_DELETIONS plans=%d files=%d source_objects=%d source_bytes=%d", len(proposal), finals, objects, bytes)
}
