//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Independent writer-free byte observation. It never runs the cleanup worker
// and uses the original transfer ledger after the old owner is terminal.
func TestCompletionCleanupWorkerSourcesReadOnlyAudit(t *testing.T) {
	if os.Getenv("SBERDISK_OWNER_CLEANUP_SOURCES_AUDIT") != "1" {
		t.Skip("explicit original-source GET-only diagnosis")
	}
	p, err := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if err != nil || len(p.Plans) != 2 {
		t.Fatal("exact original policy unavailable", err)
	}
	first := p.Plans[0]
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskAdapter(client, nil, first.Scope, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, first.State, first.Scope, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	before := b.Stats().ReservedBytes
	var observations []map[string]any
	index := 0
	for _, plan := range p.Plans {
		for _, file := range plan.Files {
			for _, s := range file.Sources {
				id, e := b.InspectObject(ctx, s.Key)
				if e != nil || id != s.Identity {
					t.Fatal("original source identity changed", e)
				}
				data, e := b.Get(ctx, s.Key)
				h := sha256.Sum256(data)
				match := e == nil && int64(len(data)) == s.Identity.Size && hex.EncodeToString(h[:]) == s.SHA256
				observations = append(observations, map[string]any{"index": index, "identity_matches": true, "size_matches": int64(len(data)) == s.Identity.Size, "sha_matches": match, "read_error": e != nil})
				t.Logf("SOURCE_GET_ONLY index=%d size_matches=%t sha_matches=%t read_error=%t", index, int64(len(data)) == s.Identity.Size, match, e != nil)
				index++
			}
		}
	}
	if err = completionCrashWrite("/data/completion-gc-prepare/owner-source-audit.json", map[string]any{"writer": false, "cloud_mutations": 0, "observations": observations, "ledger_before": before, "ledger_after": b.Stats().ReservedBytes}); err != nil {
		t.Fatal(err)
	}
	if index != 4 {
		t.Fatal("exact four-source inventory required")
	}
	for _, o := range observations {
		if o["sha_matches"] != true {
			t.Fatal(fmt.Sprintf("source observation failed at index %d; preserve without mutation", o["index"]))
		}
	}
}

// Inspect/recover only the retained zero-attempt transaction after its owner
// has terminated. No SDK writer exists and no source removal is dispatched.
func TestCompletionCleanupWorkerPendingReadOnlyRecovery(t *testing.T) {
	if os.Getenv("SBERDISK_OWNER_CLEANUP_PENDING_GET_RECOVERY") != "1" {
		t.Skip("explicit retained zero-attempt GET-only recovery")
	}
	p, err := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if err != nil {
		t.Fatal("original policy unavailable")
	}
	first := p.Plans[0]
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	q, err := openCompletionQueue(first.Queue)
	if err != nil {
		t.Fatal(err)
	}
	var tx completionGCTx
	if err = q.locked(ctx, func() error {
		txs, e := q.gcReceiptsLocked()
		if e != nil || len(txs) != 1 {
			return errNSInvalid
		}
		tx = txs[0]
		if len(tx.Attempts) != 0 || tx.Phase != "prepared" {
			return errNSInvalid
		}
		found := false
		for _, a := range p.Plans {
			if cleanupSameTargets(a, tx.Plan) {
				found = true
			}
		}
		if !found {
			return errNSInvalid
		}
		return nil
	}); err != nil {
		t.Fatal("exact retained zero-attempt transaction required", err)
	}
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskAdapter(client, nil, first.Scope, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, first.State, first.Scope, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	n, err := openNamespaceForReview(first.State, b, 65536, 131072, 262144, 1<<20, true, completionCrashPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if err = q.prepare(ctx, n, "/data/completion-gc-prepare/mnt"); err != nil {
		t.Fatal(err)
	}
	proof, err := chunkfs.NewNetworkStore(b, n.networkBudget, 65536)
	if err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context) error {
		return checkGCReviewJournal(ctx, first.Scope, "/data/completion-gc-prepare/journal")
	}
	err = executeCompletionGC(ctx, n, q, tx.Plan, tx.PlanSHA256, "/data/completion-gc-prepare/journal", proof, check, false, true)
	if err != nil {
		logCleanupFailure(&cleanupStageError{"execute", err})
		logProviderFailure(err)
		t.Fatal("retained GET-only recovery refused; keep evidence")
	}
	updated, err := q.readGCTx(tx.PlanSHA256)
	if err != nil || updated.Phase != "recovered" || len(updated.Attempts) != 0 || q.gcFence(ctx) == nil {
		t.Fatal("unexpected zero-attempt recovery state")
	}
	if err = completionCrashWrite("/data/completion-gc-prepare/owner-zero-attempt-get-recovery.json", map[string]any{"phase": updated.Phase, "attempts": 0, "source_removals": 0, "writer": false, "fence_retained": true, "ledger_reserved": b.Stats().ReservedBytes}); err != nil {
		t.Fatal(err)
	}
	t.Log("OWNER_ZERO_ATTEMPT_GET_ONLY_RECOVERY_PASS no_writer=true fence_retained=true")
}

func TestCompletionCleanupWorkerCompletedWriterFreeRepeat(t *testing.T) {
	if os.Getenv("SBERDISK_OWNER_CLEANUP_COMPLETED_GET_REPEAT") != "1" {
		t.Skip("explicit completed worker GET-only repeat")
	}
	p, err := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if err != nil {
		t.Fatal("exact original policy required")
	}
	first := p.binding()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskAdapter(client, nil, first.Scope, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, first.State, first.Scope, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ledgerBefore := b.Stats().ReservedBytes
	before, err := gcEvidenceDigest("/data/completion-gc-prepare")
	if err != nil {
		t.Fatal(err)
	}
	n, err := openNamespaceForReview(first.State, b, 65536, 131072, 262144, 1<<20, true, completionCrashPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	q, err := openCompletionQueue(first.Queue)
	if err != nil || q.prepare(ctx, n, "/data/completion-gc-prepare/mnt") != nil {
		t.Fatal("original queue unavailable", err)
	}
	if err = q.gcFence(ctx); err != nil {
		t.Fatal("completed unfenced namespace required", err)
	}
	proof, err := chunkfs.NewNetworkStore(b, n.networkBudget, 65536)
	if err != nil {
		t.Fatal(err)
	}
	expectedJobs := len(p.Plans)
	var payload int64
	for _, plan := range p.Plans {
		payload += plan.FinalBytes
	}
	output := "owner-completed-repeat.json"
	if p.owned() {
		l := ownedLedger(t, q)
		expectedJobs = len(l.Admissions)
		payload = 0
		for _, a := range l.Admissions {
			payload += a.Plan.FinalBytes
		}
		if expectedJobs != 1 || p.Owned.MaxJobs != 1 || payload != 4096 {
			t.Fatal("one completed dynamic admission required")
		}
		output = "owner-owned-completed-repeat.json"
	}
	w := completionCleanupWorker{cfg: completionCleanupConfig{Policy: p, SHA256: os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"), Journal: "/data/completion-gc-prepare/journal"}, proof: proof, done: map[string]bool{}}
	if err = w.ready(ctx, n, q); err != nil {
		logCleanupFailure(err)
		t.Fatal("writer-free completed repeat failed")
	}
	if w.completed.Load() != int32(expectedJobs) {
		t.Fatal("original completed jobs required")
	}
	after, err := gcEvidenceDigest("/data/completion-gc-prepare")
	if err != nil || after != before || b.Stats().ReservedBytes-ledgerBefore != payload {
		t.Fatal("completed repeat rewrote durable evidence", err)
	}
	if err = completionCrashWrite(filepath.Join("/data/completion-gc-prepare", output), map[string]any{"jobs": expectedJobs, "payload_bytes": payload, "writer": false, "cloud_mutations": 0, "evidence_unchanged": true, "ledger_reserved": b.Stats().ReservedBytes}); err != nil {
		t.Fatal(err)
	}
	t.Logf("OWNER_COMPLETED_GET_ONLY_REPEAT_PASS jobs=%d payload_bytes=%d evidence_unchanged=true", expectedJobs, payload)
}

func TestCompletionCleanupWorkerPolicyLocalReviewOnly(t *testing.T) {
	if os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_LOCAL_REVIEW") != "1" {
		t.Skip("explicit private policy review only")
	}
	p, err := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if err != nil {
		t.Fatal("production policy decoder refused bytes/hash", err)
	}
	objects, bytes := 0, int64(0)
	for _, plan := range p.Plans {
		objects += plan.SourceObjects
		bytes += plan.SourceBytes
	}
	if len(p.Plans) != 2 || objects != 4 || bytes != 262144 {
		t.Fatal("unexpected private review scope")
	}
	t.Log("OWNER_CLEANUP_EXACT_POLICY_LOCAL_REVIEW_PASS jobs=2 sources=4 source_bytes=262144 no_sdk=true")
}

// Preparation is separate. This helper only accepts the reviewed four-ID
// policy and explicit scoped soft-delete opt-in; it never has purge approval.
func TestCompletionCleanupWorkerRealApprovedMount(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_OWNER_CLEANUP_APPROVED") != "1" {
		t.Skip("separate exact-ID mounted soft-delete consent required")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_CLEANUP") != "1" {
		t.Fatal("scoped soft-delete consent missing")
	}
	const base = "/data/completion-gc-prepare"
	policyFile, policySHA := os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256")
	p, err := readCleanupPolicy(policyFile, policySHA)
	if err != nil || len(p.Plans) != 2 {
		t.Fatal("exact two-job private policy unavailable", err)
	}
	first := p.Plans[0]
	if first.State != base+"/state" || first.Queue != base+"/queue" || !regexp.MustCompile(`^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`).MatchString(first.Scope) {
		t.Fatal("bounded original preparation required")
	}
	objects, sourceBytes, finalBytes := 0, int64(0), int64(0)
	seeds := map[string][]byte{}
	for _, plan := range p.Plans {
		objects += plan.SourceObjects
		sourceBytes += plan.SourceBytes
		finalBytes += plan.FinalBytes
		for _, file := range plan.Files {
			b, e := os.ReadFile(filepath.Join(base, "seed", file.File))
			h := sha256.Sum256(b)
			if e != nil || int64(len(b)) != file.Final.Identity.Size || hex.EncodeToString(h[:]) != file.Final.SHA256 {
				t.Fatal("independent original changed", e)
			}
			seeds[file.File] = b
		}
	}
	if objects != 4 || sourceBytes != 262144 || finalBytes != 184021 || len(seeds) != 3 {
		t.Fatal("approved scope changed")
	}
	// A previous helper-readiness failure is never a reason to replay effects.
	// Require the approved exact sources still active before starting this
	// single owner; its own planner repeats stronger uncached integrity proof.
	preflight, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	preCtx, preCancel := context.WithTimeout(context.Background(), 60*time.Second)
	for _, plan := range p.Plans {
		for _, file := range plan.Files {
			for _, s := range file.Sources {
				e, er := preflight.Find(preCtx, plan.Scope+"/"+s.Key)
				if er != nil || e.ID != s.Identity.ID || e.Bytes != s.Identity.Size || e.IsFolder {
					preCancel()
					t.Fatal("original exact source no longer active; inspect without replay", er)
				}
			}
		}
	}
	preCancel()
	cli := os.Getenv("SBERDISK_COMPLETION_CLI")
	if !filepath.IsAbs(cli) {
		t.Fatal("immutable current CLI required")
	}
	mnt := base + "/mnt"
	if exec.Command("mountpoint", "-q", mnt).Run() == nil {
		t.Fatal("mount already active; no second owner")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	args := []string{"-backend", "sberdisk", "-action", "mount", "-multi", "-state", first.State, "-completion-queue", first.Queue, "-mountpoint", mnt, "-sandbox-root", first.Scope, "-sdk-journal-dir", base + "/journal", "-token-file", "/run/sberdisk/token.json", "-completion-cleanup-policy", policyFile, "-completion-cleanup-policy-sha256", policySHA, "-approve-chunk-delete", "-approve-live-cleanup", "-approve-live-writes", "-block-bytes", "65536", "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", "1048576", "-max-live-transfer-bytes", "5000000", "-network-max-requests", "4", "-network-rate-mibps", "4"}
	resumeRecovered := os.Getenv("SBERDISK_OWNER_CLEANUP_RESUME_RECOVERED") == "1"
	if resumeRecovered {
		args = append(args, "-completion-cleanup-resume-recovered")
	}
	cmd := exec.CommandContext(ctx, cli, args...)
	logID, err := newID()
	if err != nil {
		t.Fatal(err)
	}
	outputPath := base + "/owner-cleanup-mount-output-" + logID + ".txt"
	out, err := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("one-use output already exists; inspect without replay", err)
	}
	defer out.Close()
	cmd.Stdout, cmd.Stderr = out, out
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	terminal, mounted := false, false
	defer func() {
		if !terminal {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				_ = exec.Command("fusermount3", "-u", mnt).Run()
			}
			select {
			case <-done:
			case <-time.After(15 * time.Second):
				t.Error("same cleanup owner terminal unconfirmed; no restart")
			}
		}
	}()
	// Live SDK/DNS/auth startup can exceed five seconds. Observe this same
	// process until its bounded startup deadline; do not replace it on timeout.
	startupPolls := 1200
	if resumeRecovered {
		startupPolls = 12000
	} // startup resumes before exposing FUSE
	for i := 0; i < startupPolls; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			mounted = true
			break
		}
		select {
		case err = <-done:
			terminal = true
			t.Fatal("actual owner ended before readiness", err)
		case <-ctx.Done():
			t.Fatal("same startup owner deadline; preserve without replacement")
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !mounted {
		t.Fatal("same owner mount unavailable")
	}
	fds := map[string]*os.File{}
	defer func() {
		for _, fd := range fds {
			_ = fd.Close()
		}
	}()
	for file := range seeds {
		fd, e := os.Open(filepath.Join(mnt, file))
		if e != nil {
			t.Fatal(e)
		}
		fds[file] = fd
	}
	for {
		complete := true
		for _, plan := range p.Plans {
			var r completionCleanupResult
			if completionRead(filepath.Join(first.Queue, cleanupResultName(plan.InfoHash)), &r) != nil || r.Phase != "soft-delete-complete" || r.PolicySHA256 != policySHA {
				complete = false
			}
		}
		if complete {
			break
		}
		if st, e := os.Stat(outputPath); e == nil && st.Size() <= 256<<10 {
			if logBytes, e := os.ReadFile(outputPath); e == nil && bytes.Contains(logBytes, []byte("CHUNKFS_COMPLETION_CLEANUP_STOPPED_RETAIN_POLICY_EVENT_INTENT")) {
				t.Fatal("same worker explicitly stopped; preserve private diagnostic log, no replay")
			}
		}
		select {
		case err = <-done:
			terminal = true
			t.Fatal("same owner stopped before approved cleanup", err)
		case <-ctx.Done():
			t.Fatal("same owner deadline; preserve without replay")
		case <-time.After(100 * time.Millisecond):
		}
	}
	for file, want := range seeds {
		got := make([]byte, len(want))
		nr, e := fds[file].ReadAt(got, 0)
		if e != nil || nr != len(got) || !bytes.Equal(got, want) {
			t.Fatal("same open descriptor lost final bytes", e)
		}
		rw, e := os.OpenFile(filepath.Join(mnt, file), os.O_RDWR, 0)
		if e != nil {
			t.Fatal(e)
		}
		_, e = rw.WriteAt([]byte{0}, 0)
		_ = rw.Close()
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("completion seal lost", e)
		}
		_ = fds[file].Close()
		delete(fds, file)
	}
	if exec.Command("fusermount3", "-u", mnt).Run() != nil {
		t.Fatal("same owner unmount failed")
	}
	select {
	case err = <-done:
		terminal = true
		if err != nil {
			t.Fatal("actual owner failed", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("actual owner terminal unknown")
	}
	if err = out.Sync(); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(first.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if q.gcFence(ctx) != nil || checkGCReviewJournal(ctx, first.Scope, base+"/journal") != nil {
		t.Fatal("cleanup quarantine remains")
	}
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range p.Plans {
		for _, file := range plan.Files {
			for _, s := range file.Sources {
				obs, e := client.InspectOwnedSoftDelete(ctx, first.Scope, base+"/journal", first.Scope+"/"+s.Key, s.Identity.ID, s.Identity.Size)
				if e != nil || !obs.ExpectedInTrash || obs.ExpectedStillActive || obs.PathReused {
					t.Fatal("exact owned source not in Trash", e)
				}
			}
		}
	}
	if err = completionCrashWrite(base+"/owner-cleanup-result.json", map[string]any{"jobs": 2, "files": 3, "source_objects": 4, "source_bytes": sourceBytes, "final_bytes": finalBytes, "actual_cli_owner_worker": true, "recovered_resume_before_mount": resumeRecovered, "open_fd_final_bytes": true, "seal_erofs": true, "owned_sources_in_trash": true, "pending": 0, "purge": false, "uncertain_post_replay": false, "policy_sha256": policySHA}); err != nil {
		t.Fatal(err)
	}
	t.Log("ACTUAL_OWNER_CLEANUP_EXACT_FOUR_SOURCE_SOFT_DELETE_SAME_FD_FINALS_PASS")
}
