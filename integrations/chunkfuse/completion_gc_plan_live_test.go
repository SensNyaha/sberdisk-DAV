//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type gcReviewLedger struct {
	Version                     int
	Scope                       string
	MaximumBytes, ReservedBytes int64
	AttemptedOps                uint64
}

func gcEvidenceDigest(base string) (string, error) {
	h := sha256.New()
	for _, dir := range []string{"state", "queue", "journal"} {
		err := filepath.WalkDir(filepath.Join(base, dir), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if d.Name() == "transfer-budget.json" || strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			rel, err := filepath.Rel(base, p)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			fmt.Fprintf(h, "%s\x00%x\n", rel, sum)
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func TestCompletionGCPlanRealProviderReadOnlyCopy(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_GC_PLAN_REVIEW") != "1" {
		t.Skip("explicit independent-copy GET-only review")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v129fairness_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact retained completion scope required")
	}
	var proof struct {
		Version              int
		Root                 string
		IndependentLocalCopy bool
	}
	if completionRead("/data/gc-review-copy-proof.json", &proof) != nil || proof.Version != 1 || proof.Root != root || !proof.IndependentLocalCopy {
		t.Fatal("independent local copy proof missing")
	}
	cli := os.Getenv("SBERDISK_COMPLETION_CLI")
	if cli == "" {
		t.Fatal("exact immutable CLI required")
	}
	const base = "/data/completion-fairness"
	state, queue, journal := filepath.Join(base, "state"), filepath.Join(base, "queue"), filepath.Join(base, "journal")
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	var initial gcReviewLedger
	if completionRead(filepath.Join(state, "transfer-budget.json"), &initial) != nil || initial.MaximumBytes != 5_000_000 {
		t.Fatal("preserved ledger required")
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := q.allHashes()
	if err != nil || len(hashes) != 2 {
		t.Fatal("two original completed jobs required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil || c.ProfileReachable(ctx) != nil {
		t.Fatal("verified TLS authorization unavailable")
	}
	plans := filepath.Join("/data", "gc-review-plans")
	if os.Mkdir(plans, 0700) != nil {
		t.Fatal("one-use review output exists; no reset")
	}
	var sources int
	var sourceBytes, finalBytes int64
	for i, hash := range hashes {
		output := filepath.Join(plans, fmt.Sprintf("job-%d.json", i))
		cmd := exec.CommandContext(ctx, cli, "-backend", "sberdisk", "-action", "plan-completion-gc", "-multi", "-state", state, "-completion-queue", queue, "-completion-infohash", hash, "-mountpoint", filepath.Join(base, "mnt"), "-sandbox-root", root, "-sdk-journal-dir", journal, "-token-file", "/run/sberdisk/token.json", "-gc-plan-output", output, "-block-bytes", "65536", "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", "1048576", "-max-live-transfer-bytes", "5000000", "-network-max-requests", "4", "-network-rate-mibps", "4")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "CHUNKFS_GC_PLAN_READONLY_PASS") {
			t.Fatal("same immutable CLI review failed; preserve copy; no mutation replay")
		}
		var plan completionGCPlan
		if completionRead(output, &plan) != nil || plan.Version != 1 || !plan.DryRun || plan.MutationAuthorized || !plan.RequiresFreshReview || len(plan.Files) != 1 || plan.SourceObjects != 1 || plan.SourceBytes != 65536 {
			t.Fatal("private plan evidence differs")
		}
		f := plan.Files[0]
		original, err := os.ReadFile(filepath.Join(base, "seed", f.File))
		if err != nil {
			t.Fatal("independent original unavailable")
		}
		sum := sha256.Sum256(original)
		if f.Final.SHA256 != hex.EncodeToString(sum[:]) || f.Final.Identity.Size != int64(len(original)) {
			t.Fatal("ordinary final SHA/size differs")
		}
		objects := append([]completionGCObject{f.Final}, f.Sources...)
		for _, o := range objects {
			e, err := c.Find(ctx, root+"/"+o.Key)
			if err != nil || e.IsFolder || e.ID != o.Identity.ID || e.ID <= 0 || e.Bytes != o.Identity.Size {
				t.Fatal("independent GET-only cloud identity differs")
			}
		}
		sources += plan.SourceObjects
		sourceBytes += plan.SourceBytes
		finalBytes += plan.FinalBytes
	}
	after, err := gcEvidenceDigest(base)
	if err != nil || after != before {
		t.Fatal("GC review changed namespace/manifests/queue/quarantine")
	}
	var ledger gcReviewLedger
	if completionRead(filepath.Join(state, "transfer-budget.json"), &ledger) != nil || ledger.ReservedBytes != initial.ReservedBytes+sourceBytes+finalBytes || ledger.MaximumBytes != initial.MaximumBytes {
		t.Fatal("read ledger reset or wrong payload delta")
	}
	if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatal("SDK quarantine changed")
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	if err = completionCrashWrite("/data/gc-review-result.json", map[string]any{"plans": len(hashes), "source_objects": sources, "source_bytes": sourceBytes, "final_bytes": finalBytes, "read_only_action": true, "mutation_authorized": false, "evidence_unchanged": true, "copy_ledger_before": initial.ReservedBytes, "copy_ledger_after": ledger.ReservedBytes, "payload_cap_bytes": ledger.MaximumBytes, "memory_peak_bytes": strings.TrimSpace(string(peak))}); err != nil {
		t.Fatal(err)
	}
	// No mount, Upload, Remove, GC or purge API is available on this path.
	t.Logf("GC_PLAN_REAL_GET_ONLY_CLI_PASS plans=%d source_objects=%d source_bytes=%d final_bytes=%d copy_ledger_delta=%d", len(hashes), sources, sourceBytes, finalBytes, ledger.ReservedBytes-initial.ReservedBytes)
}
