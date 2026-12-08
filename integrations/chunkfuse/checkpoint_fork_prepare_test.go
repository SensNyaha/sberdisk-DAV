//go:build linux

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// This one-use local fixture preparation never creates an SDK client/writer.
// The caller binds an independently inventoried copy at the original paths
// inside a network-disabled private mount namespace. Original actors remain
// available as immutable accounting and generation evidence.
func TestPrepareRetainedRepairForkLocalOnly(t *testing.T) {
	if os.Getenv("SBERDISK_PREPARE_RETAINED_REPAIR_FORK") != "1" {
		t.Skip("explicit local copied checkpoint preparation")
	}
	const (
		base             = "/var/lib/sberdav-v1-large-a18a432/sberdav-v1-stock512-b1f19e6e099041e0-live/large-ordinary"
		prior            = "/var/lib/sberdav-v1-stock512-retained-b1f19e6e099041e0"
		scope            = "/_go_sberdisk_rwtest_v145large_b1f19e6e099041e0"
		manifest         = "state/volumes/610c5cb550897ddaa13d5da524a9121f/manifest.json"
		manifestSHA      = "46b10976a11930df8419cd0f612b667ff9171fbb249b9ffedf1953c568e9668f"
		priorManifestSHA = "6e359075b787d7e71afdd765997007683e9e3ad476c406b400b33a854c44670d"
	)
	copyPath := os.Getenv("SBERDISK_REPAIR_COPY")
	if !regexp.MustCompile(`^/var/lib/sberdav-v1-stock512-repair-[a-f0-9]{16}$`).MatchString(copyPath) || privateDir(copyPath) != nil {
		t.Fatal("fresh private repair-copy path required")
	}
	a, err := os.Stat(base)
	b, other := os.Stat(copyPath)
	if err != nil || other != nil || !os.SameFile(a, b) {
		t.Fatal("must prepare only the bind-mounted working copy")
	}
	if stockSHA256(t, filepath.Join(base, manifest), 8<<20) != manifestSHA || stockSHA256(t, filepath.Join(prior, manifest), 8<<20) != priorManifestSHA {
		t.Fatal("exact original/prior manifest evidence required")
	}
	var originalBudget, priorBudget rotationBudgetDisk
	budgetFile := filepath.Join(base, "state/transfer-budget.json")
	if completionRead(budgetFile, &originalBudget) != nil || completionRead(filepath.Join(prior, "state/transfer-budget.json"), &priorBudget) != nil ||
		originalBudget.Version != 1 || priorBudget.Version != 1 || originalBudget.Scope != scope || priorBudget.Scope != scope ||
		originalBudget.MaximumBytes != 12_000_000_000 || priorBudget.MaximumBytes != originalBudget.MaximumBytes ||
		originalBudget.ReservedBytes != 2_503_999_488 || originalBudget.AttemptedOps != 1194 || priorBudget.ReservedBytes != 3_642_753_024 || priorBudget.AttemptedOps != 1737 {
		t.Fatal("exact fork accounting evidence required")
	}
	var old struct {
		Seq            uint64
		Pending, Final json.RawMessage
	}
	raw, err := os.ReadFile(filepath.Join(prior, manifest))
	if err != nil || json.Unmarshal(raw, &old) != nil || old.Seq != 5315 || string(old.Pending) != "null" || string(old.Final) != "null" {
		t.Fatal("prior actor high-water differs")
	}
	for _, journal := range []string{base + "/journal", prior + "/journal"} {
		markers, err := sdk.ListSandboxPendingUploads(scope, journal)
		if err != nil || len(markers) != 0 {
			t.Fatal("unknown SDK uploads fence fork preparation", err)
		}
	}
	started := filepath.Join(base, "repair-preparation-started")
	ordinaryExclusiveBytes(t, started, []byte("one-use local preparation; no writer admission\n"))
	var result retainedStockPlan
	result.Base, result.WorkingCopy, result.Scope = base, copyPath, scope
	result.JobSHA256 = stockSHA256(t, filepath.Join(base, "queue/1b81c81a87d2b4c806749ecf98309280c0e30d2a.job"), 1<<20)
	result.BindingSHA256 = stockSHA256(t, filepath.Join(base, "queue/binding.json"), 4096)
	result.TorrentSHA256 = stockSHA256(t, filepath.Join(base, "stock/source.torrent"), 1<<20)
	result.ResumeSHA256 = stockSHA256(t, filepath.Join(base, "stock/client/resume/1b81c81a87d2b4c806749ecf98309280c0e30d2a.resume"), 1<<20)
	if result.JobSHA256 != "aecf40ca22b07905bbcedc405850edd6e38b3821c5b4589b18ea89dde42c346d" || result.BindingSHA256 != "322cd3e924f510154c9f3a2d28d1e957f31ad5dc895506fa58f62771a42ed2da" ||
		result.TorrentSHA256 != "342f27dd799870fc840617e42c4624217c65fdf812b9e429a1b9933b0222dff7" || result.ResumeSHA256 != "8704deead47a2bc9be31ec6a1c2fe3ed40b59bf5b18920a9c757f3282fb3fa95" {
		t.Fatal("original queue/metainfo/resume changed")
	}
	ctx := context.Background()
	err = withRotationLocks(ctx, base+"/state", base+"/queue", scope, func(q *completionQueue, budget *chunkfs.TransferLedger) error {
		if err := q.checkGCFenceLocked(); err != nil {
			return err
		}
		if _, _, err := q.reviewJobsLocked(); err != nil {
			return err
		}
		volume, err := chunkfs.OpenExisting(chunkfs.Options{Dir: filepath.Dir(filepath.Join(base, manifest)), Store: noCloudRotationStore{}, BlockBytes: 2 << 20, MaxStageBytes: 64 << 20, MaxSizeBytes: 512 << 20})
		if err != nil {
			return err
		}
		defer volume.Close()
		canonical, err := volume.PersistedManifestSHA256()
		if err != nil {
			return err
		}
		// One generation beyond the prior sequence also excludes a possible
		// Seq+1 upload name. This fixture has no pending marker or final.
		if err := volume.AdvanceGenerationFloor(ctx, canonical, old.Seq+1); err != nil {
			return err
		}
		result.ReservedBytes = originalBudget.ReservedBytes + priorBudget.ReservedBytes - 2_290_089_984
		result.AttemptedOps = originalBudget.AttemptedOps + priorBudget.AttemptedOps - 1092
		return budget.CarryForwardSpend(ctx, stockSHA256(t, budgetFile, 4096), result.ReservedBytes, result.AttemptedOps)
	})
	if err != nil {
		t.Fatal("partial preparation retained; no writer permitted", err)
	}
	result.ManifestSHA256 = stockSHA256(t, filepath.Join(base, manifest), 8<<20)
	result.LedgerSHA256 = stockSHA256(t, budgetFile, 4096)
	plan, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	ordinaryExclusiveBytes(t, filepath.Join(base, "repair-stock-plan.json"), append(plan, '\n'))
	t.Logf("RETAINED_REPAIR_FORK_LOCAL_PREPARED floor=5316 next_generation=5317 ledger_bytes=%d ops=%d scope_unchanged=true cloud_requests=0 writer=false", result.ReservedBytes, result.AttemptedOps)
}
