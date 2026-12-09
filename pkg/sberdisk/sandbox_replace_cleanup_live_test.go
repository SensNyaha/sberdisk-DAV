//go:build linux

package sberdisk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestReplacementCrashGateOnlyAdmitsExactCleanupIDs(t *testing.T) {
	log, err := os.OpenFile(filepath.Join(t.TempDir(), "attempts.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	gate := &replacementCrashGate{log: log, counts: make(map[string]int), allowedDeletes: []int64{701}, allowedPurges: []int64{701}}
	for _, body := range []string{
		`{"fileIds":["702"]}`, `{"fileIds":["701","702"]}`,
		`{"fileIds":["701"],"extra":true}`, `{"fileIds":["702"],"fileIds":["701"]}`,
	} {
		req, err := http.NewRequest(http.MethodPost, "https://apigw.sberdisk.ru/files/delete", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = gate.reserve(req); !errors.Is(err, ErrWriteContractUnverified) {
			t.Fatalf("unreviewed delete body was admitted: %q %v", body, err)
		}
	}
	for _, tc := range []struct {
		route string
		id    string
		kind  string
	}{{"/files/delete", "701", "delete"}, {"/trash/files/delete", "701", "purge"}} {
		req, err := http.NewRequest(http.MethodPost, "https://apigw.sberdisk.ru"+tc.route,
			bytes.NewBufferString(`{"fileIds":["`+tc.id+`"]}`))
		if err != nil {
			t.Fatal(err)
		}
		kind, err := gate.reserve(req)
		if err != nil || kind != tc.kind {
			t.Fatalf("exact reviewed %s was refused: %q %v", tc.kind, kind, err)
		}
	}
	if gate.counts["delete"] != 1 || gate.counts["purge"] != 1 || gate.last.AttemptedOps != 2 {
		t.Fatal("unexpected cleanup mutation accounting", gate.counts, gate.last)
	}
}

type replacementCleanupTarget struct {
	Path   string `json:"path"`
	ID     int64  `json:"id"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type replacementCleanupPlan struct {
	Version               int                        `json:"version"`
	Root                  string                     `json:"root"`
	TestParent            string                     `json:"test_parent"`
	JournalDir            string                     `json:"journal_dir"`
	Transaction           string                     `json:"transaction"`
	CrashPlanSHA256       string                     `json:"crash_plan_sha256"`
	CrashResultSHA256     string                     `json:"crash_result_sha256"`
	AdmittedSHA256        string                     `json:"admitted_sha256"`
	BaselineReservedBytes int64                      `json:"baseline_reserved_bytes"`
	BaselineAttemptedOps  int                        `json:"baseline_attempted_ops"`
	MaxReservedBytes      int64                      `json:"max_reserved_bytes"`
	MaxAttemptedOps       int                        `json:"max_attempted_ops"`
	Targets               []replacementCleanupTarget `json:"targets"`
}

type replacementCleanupResult struct {
	PlanSHA256        string                     `json:"plan_sha256"`
	Transaction       string                     `json:"transaction"`
	Targets           []replacementCleanupTarget `json:"targets"`
	SoftDeletes       int                        `json:"confirmed_soft_deletes"`
	Purges            int                        `json:"confirmed_purges"`
	RootEmpty         bool                       `json:"root_empty"`
	NoPOSTReplay      bool                       `json:"no_post_replay"`
	ProviderMutations int                        `json:"provider_mutations"`
	ReservedBytes     int64                      `json:"cumulative_reserved_bytes"`
	AttemptedOps      int                        `json:"cumulative_attempted_ops"`
}

// TestRealReplacementCrashScopeCleanup is opt-in and accepts one sealed plan
// for the exact completed candidate-receipt SIGKILL fixture. The transport
// gate reserves every GET and POST durably, and admits only the two exact
// soft-deletes followed by the same two exact trash purges.
func TestRealReplacementCrashScopeCleanup(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_REPLACEMENT_CLEANUP") != "1" {
		t.Skip("explicit exact-plan replacement fixture cleanup")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	base := os.Getenv("SBERDISK_LIVE_REPLACEMENT_CRASH_DIR")
	planPath := os.Getenv("SBERDISK_REPLACEMENT_CLEANUP_PLAN")
	wantPlanSHA := strings.ToLower(os.Getenv("SBERDISK_REPLACEMENT_CLEANUP_PLAN_SHA256"))
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" || os.Getenv("SBERDISK_APPROVE_OWNED_PURGE") != "1" ||
		!regexp.MustCompile(`^/_go_sberdisk_rwtest_v1replacecrash_[a-f0-9]{16}$`).MatchString(root) ||
		!filepath.IsAbs(base) || filepath.Base(base) != strings.TrimPrefix(root, "/_go_sberdisk_rwtest_") ||
		!filepath.IsAbs(planPath) || !validPendingDigest(wantPlanSHA) {
		t.Fatal("exact fresh scope, private plan, and separate owned-purge approval required")
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(replacementCrashToken, &fs) != nil || fs.Type != 0x01021994 {
		t.Fatal("replacement fixture cleanup requires the native tmpfs credential")
	}
	planBytes, err := os.ReadFile(planPath)
	planInfo, statErr := os.Stat(planPath)
	if statErr != nil || !planInfo.Mode().IsRegular() || planInfo.Mode().Perm() != 0600 || planInfo.Size() > 16<<10 {
		t.Fatal("sealed cleanup plan must be a small regular 0600 file")
	}
	planDigest := sha256.Sum256(planBytes)
	planSHA := hex.EncodeToString(planDigest[:])
	var plan replacementCleanupPlan
	if err != nil || planSHA != wantPlanSHA || json.Unmarshal(planBytes, &plan) != nil ||
		plan.Version != 1 || plan.Root != root || plan.TestParent != base || plan.JournalDir != filepath.Join(base, "journal") ||
		!validPendingDigest(plan.Transaction) || !validPendingDigest(plan.CrashPlanSHA256) ||
		!validPendingDigest(plan.CrashResultSHA256) || !validPendingDigest(plan.AdmittedSHA256) ||
		plan.BaselineReservedBytes != 2_967_266 || plan.BaselineAttemptedOps != 61 ||
		plan.MaxReservedBytes != replacementCrashBytes || plan.MaxAttemptedOps != replacementCrashOps || len(plan.Targets) != 2 {
		t.Fatal("sealed replacement cleanup plan does not match the reviewed scope")
	}
	resultBytes, err := os.ReadFile(filepath.Join(base, "result.json"))
	resultDigest := sha256.Sum256(resultBytes)
	if err != nil || hex.EncodeToString(resultDigest[:]) != plan.CrashResultSHA256 {
		t.Fatal("original crash result changed")
	}
	var prior struct {
		CurrentID        int64  `json:"current_id"`
		CurrentSHA256    string `json:"current_sha256"`
		PreviousID       int64  `json:"previous_id"`
		PreviousSHA256   string `json:"previous_sha256"`
		ReservedBytes    int64  `json:"total_reserved_bytes"`
		AttemptedOps     int    `json:"total_attempts"`
		WriterSIGKILL    bool   `json:"writer_sigkill"`
		CandidateReceipt bool   `json:"verified_candidate_receipt"`
		Resumed          bool   `json:"resumed_before_first_rename"`
		Recovery         bool   `json:"read_only_recovery"`
		RenamePosts      int    `json:"observer_rename_posts"`
	}
	if json.Unmarshal(resultBytes, &prior) != nil || !prior.WriterSIGKILL || !prior.CandidateReceipt ||
		!prior.Resumed || !prior.Recovery || prior.RenamePosts != 2 ||
		prior.ReservedBytes != plan.BaselineReservedBytes || prior.AttemptedOps != plan.BaselineAttemptedOps {
		t.Fatal("replacement crash acceptance evidence differs from the cleanup plan")
	}
	boundaryBytes, err := os.ReadFile(filepath.Join(base, "boundary.json"))
	if err != nil {
		t.Fatal("durable crash boundary is unavailable")
	}
	var boundary replacementCrashBoundary
	if json.Unmarshal(boundaryBytes, &boundary) != nil || boundary.Record.Transaction != plan.Transaction ||
		boundary.Record.Target != root+"/payload.bin" || boundary.Record.PreviousID != prior.PreviousID ||
		boundary.CandidateReceipt == nil || boundary.CandidateReceipt.FileID != prior.CurrentID {
		t.Fatal("replacement transaction identity differs from the cleanup plan")
	}
	admittedBytes, err := os.ReadFile(filepath.Join(base, "admitted.json"))
	admittedDigest := sha256.Sum256(admittedBytes)
	if err != nil || hex.EncodeToString(admittedDigest[:]) != plan.AdmittedSHA256 {
		t.Fatal("original admission plan changed")
	}
	oldPath := boundary.Record.Backup
	if len(plan.Targets) != 2 || plan.Targets[0] != (replacementCleanupTarget{Path: boundary.Record.Target, ID: prior.CurrentID, Size: boundary.Record.Size, SHA256: prior.CurrentSHA256}) ||
		plan.Targets[1] != (replacementCleanupTarget{Path: oldPath, ID: prior.PreviousID, Size: boundary.Record.PreviousSize, SHA256: prior.PreviousSHA256}) {
		t.Fatal("cleanup target IDs, paths, sizes, or hashes differ from the accepted result")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	c, gate := replacementCrashClient(t, base, "cleanup", replacementCrashAttempt{
		AttemptedOps: plan.BaselineAttemptedOps, ReservedBytes: plan.BaselineReservedBytes,
	})
	for _, target := range plan.Targets {
		gate.allowedDeletes = append(gate.allowedDeletes, target.ID)
		gate.allowedPurges = append(gate.allowedPurges, target.ID)
	}
	w, err := NewSandboxWriterWithJournal(c, root, plan.JournalDir)
	if err != nil {
		t.Fatal("replacement cleanup owner unavailable")
	}
	inspection, err := w.InspectReplacement(ctx, plan.Targets[0].Path)
	if err != nil || inspection.Transaction != plan.Transaction || inspection.Phase != "complete" ||
		!inspection.TargetMatchesNew || !inspection.BackupMatchesOld || inspection.OriginalStillPresent || inspection.CandidateMatchesNew {
		t.Fatal("current final and retained backup did not pass fresh full-object verification", err)
	}
	entries, err := c.ListAll(ctx, root)
	if err != nil || len(entries) != len(plan.Targets) {
		t.Fatal("disposable root contains unreviewed objects or listing is incomplete", err)
	}
	for _, target := range plan.Targets {
		found := false
		for _, entry := range entries {
			if entry.ID == target.ID && entry.Bytes == target.Size && !entry.IsFolder && entry.Name == filepath.Base(target.Path) {
				found = true
			}
		}
		if !found {
			t.Fatal("provider listing does not match an exact reviewed cleanup target")
		}
	}
	if err := w.CheckCleanupReady(ctx); err != nil {
		t.Fatal("uncertain upload state blocks fixture cleanup")
	}
	for _, target := range plan.Targets {
		if err := w.RemoveExpectedConfirmed(ctx, target.Path, target.ID, target.Size, plan.JournalDir); err != nil {
			t.Fatal("exact reviewed soft-delete stopped; no later mutation will be sent")
		}
	}
	gate.mu.Lock()
	gate.readOnly = true
	gate.mu.Unlock()
	owned := make([]OwnedSoftDeleteTarget, 0, len(plan.Targets))
	for _, target := range plan.Targets {
		owned = append(owned, OwnedSoftDeleteTarget{FullPath: target.Path, ID: target.ID, Size: target.Size})
	}
	removed, err := c.InspectOwnedSoftDeletes(ctx, root, plan.JournalDir, owned)
	if err != nil || len(removed) != len(owned) {
		t.Fatal("GET-only exact-ID Trash review failed; purge stopped")
	}
	for _, item := range removed {
		if !item.ExpectedInTrash || item.ExpectedStillActive || item.PathReused {
			t.Fatal("soft-delete result is not independently confirmed in Trash; purge stopped")
		}
	}
	gate.mu.Lock()
	gate.readOnly = false
	gate.mu.Unlock()
	for _, target := range plan.Targets {
		if err := w.PurgeTrashedOwned(ctx, target.Path, target.ID, target.Size, true); err != nil {
			t.Fatal("exact owned purge stopped; no later mutation will be sent")
		}
	}
	gate.mu.Lock()
	gate.readOnly = true
	gate.mu.Unlock()
	purged, err := c.InspectConfirmedTrashPurgeBatch(ctx, root, plan.JournalDir, owned)
	if err != nil || len(purged) != len(owned) {
		t.Fatal("GET-only post-purge ID review failed")
	}
	for _, item := range purged {
		if !item.ExpectedAbsent || item.ExpectedInTrash || item.ExpectedStillActive || item.PathReused || item.PendingRecorded {
			t.Fatal("purge receipt and exact provider absence did not agree")
		}
	}
	remaining, err := c.ListAll(ctx, root)
	if err != nil || len(remaining) != 0 {
		t.Fatal("test root is not empty after exact cleanup", err)
	}
	gate.mu.Lock()
	result := replacementCleanupResult{
		PlanSHA256: planSHA, Transaction: plan.Transaction, Targets: plan.Targets,
		SoftDeletes: gate.counts["delete"], Purges: gate.counts["purge"], RootEmpty: len(remaining) == 0,
		NoPOSTReplay:      gate.counts["delete"] == len(plan.Targets) && gate.counts["purge"] == len(plan.Targets),
		ProviderMutations: gate.counts["delete"] + gate.counts["purge"],
		ReservedBytes:     gate.last.ReservedBytes, AttemptedOps: gate.last.AttemptedOps,
	}
	gate.mu.Unlock()
	if result.SoftDeletes != 2 || result.Purges != 2 || !result.NoPOSTReplay || result.ReservedBytes > replacementCrashBytes || result.AttemptedOps > replacementCrashOps {
		t.Fatal("cleanup transport gate did not remain inside the sealed cumulative budget")
	}
	if err = replacementCrashWrite(base, "cleanup-result.json", result); err != nil {
		t.Fatal("durable cleanup evidence could not be saved")
	}
	t.Logf("REPLACEMENT_EXACT_SCOPE_SOFT_DELETE_PURGE_PASS plan_sha256=%s mutations=%d bytes=%d attempts=%d", planSHA, result.ProviderMutations, result.ReservedBytes, result.AttemptedOps)
}
