//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func consumerConfig(t *testing.T, f *purgeFixture, completed bool) completionCleanupConfig {
	t.Helper()
	p := completionCleanupPolicy{Version: 1, Mode: "exact-owned-soft-delete"}
	ctx := context.Background()
	if completed {
		if err := f.q.locked(ctx, func() error {
			txs, e := f.q.gcReceiptsLocked()
			if e != nil {
				return e
			}
			for _, tx := range txs {
				p.Plans = append(p.Plans, tx.Plan)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	} else {
		hashes, e := f.q.allHashes()
		if e != nil {
			t.Fatal(e)
		}
		for _, hash := range hashes {
			plan, e := planCompletionGC(ctx, f.n, f.q, hash, f.proof, func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) })
			if e != nil {
				t.Fatal(e)
			}
			p.Plans = append(p.Plans, plan)
		}
	}
	if !p.valid() {
		t.Fatal("valid exact-ID policy fixture required")
	}
	raw, e := cleanupPolicyBytes(p)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(raw)
	return completionCleanupConfig{Policy: p, SHA256: hex.EncodeToString(h[:]), Journal: f.journal}
}

func runConsumerOnce(t *testing.T, f *purgeFixture, cfg completionCleanupConfig) {
	t.Helper()
	f.q.cleanup = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); f.q.run(ctx, f.n) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("same owner worker terminal unconfirmed")
		}
	}()
	deadline := time.After(15 * time.Second)
	for {
		complete := f.q.cleanup.completed.Load() == int32(len(cfg.Policy.Plans))
		for _, p := range cfg.Policy.Plans {
			var r completionCleanupResult
			if completionRead(filepath.Join(f.q.dir, cleanupResultName(p.InfoHash)), &r) != nil || r.Phase != "soft-delete-complete" {
				complete = false
			}
		}
		if complete {
			return
		}
		select {
		case <-done:
			t.Fatal("worker ended before automatic cleanup")
		case <-deadline:
			t.Fatal("automatic cleanup did not complete on the same owner")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestCompletionCleanupWorkerAutomaticSDKGCAndColdReopen(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := consumerConfig(t, f, false)
	runConsumerOnce(t, f, cfg)
	if f.cloud.deletes != 5 || f.cloud.purges != 0 || f.posts.Load() != 0 {
		t.Fatal("wrong automatic soft-delete/purge count")
	}
	f.verifyFinals(t)
	f.reopen(t, false, true)
	for _, p := range cfg.Policy.Plans {
		var intent, result completionCleanupResult
		if completionRead(filepath.Join(f.q.dir, cleanupIntentName(p.InfoHash)), &intent) != nil || intent.Phase != "admitted" || intent.PolicySHA256 != cfg.SHA256 {
			t.Fatal("durable policy admission missing")
		}
		if completionRead(filepath.Join(f.q.dir, cleanupResultName(p.InfoHash)), &result) != nil || result.GCPlanSHA256 != intent.GCPlanSHA256 {
			t.Fatal("completion receipt lost")
		}
		for _, file := range p.Files {
			v, _, e := f.n.completionVolume(file.File)
			if e != nil {
				t.Fatal(e)
			}
			r, e := v.InspectReferences()
			if e != nil || r.Final == nil || !r.Final.GCDone || len(r.References) != 0 {
				t.Fatal("cold source refs not retired", e)
			}
		}
	}
	// No writer on this restarted owner: only completed receipt/final checks.
	runConsumerOnce(t, f, cfg)
	if f.cloud.deletes != 5 || f.cloud.purges != 0 {
		t.Fatal("completed consumer replayed deletion")
	}
	f.verifyFinals(t)
}

func TestCompletionCleanupWorkerAdoptsAlreadyPurgedManualGC(t *testing.T) {
	f := newPurgeFixture(t)
	cfg := consumerConfig(t, f, true)
	for _, p := range cfg.Policy.Plans {
		for _, file := range p.Files {
			for _, s := range file.Sources {
				if err := f.proof.PurgeOwned(context.Background(), s.Key, s.Identity); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	beforeDelete, beforePurge := f.cloud.deletes, f.posts.Load()
	f.reopen(t, false, true)
	runConsumerOnce(t, f, cfg)
	if f.cloud.deletes != beforeDelete || f.posts.Load() != beforePurge {
		t.Fatal("manual GC/purge receipt was replayed")
	}
	f.verifyFinals(t)
}

func TestCompletionCleanupWorkerUnknownDeleteFreezesSnapshotNoReplay(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "unapplied", true: "applied"}[applied], func(t *testing.T) {
			var attempts atomic.Int64
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true, interceptDelete: func(w http.ResponseWriter, r *http.Request, cloud *v96Cloud) bool {
				if attempts.Add(1) == 1 {
					if applied {
						cloud.ServeHTTP(httptest.NewRecorder(), r)
					}
					w.WriteHeader(503)
					return true
				}
				return false
			}})
			cfg := consumerConfig(t, f, false)
			w := completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if err := w.ready(context.Background(), f.n, f.q); err == nil {
				t.Fatal("unknown outcome not retained")
			}
			if !f.n.poison || attempts.Load() != 1 || !errors.Is(f.q.gcFence(context.Background()), chunkfs.ErrBusy) {
				t.Fatal("live namespace snapshot not fenced")
			}
			if _, err := f.n.create(nsRoot, "later.bin", "file"); !errors.Is(err, errNSBusy) {
				t.Fatal("later mutation invalidated pending GC snapshot", err)
			}
			if err := w.ready(context.Background(), f.n, f.q); err != nil || attempts.Load() != 1 {
				t.Fatal("stopped worker retried POST", err)
			}
			f.verifyFinals(t)
			f.reopen(t, false, true)
			w = completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if err := w.ready(context.Background(), f.n, f.q); err == nil || attempts.Load() != 1 {
				t.Fatal("new worker replayed uncertain source")
			}
		})
	}
}

func TestCompletionCleanupWorkerStaleTargetCannotDelete(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := consumerConfig(t, f, false)
	cfg.Policy.Plans[0].Files[0].Sources[0].Identity.ID += 1000000
	raw, _ := cleanupPolicyBytes(cfg.Policy)
	h := sha256.Sum256(raw)
	cfg.SHA256 = hex.EncodeToString(h[:])
	w := completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if err := w.ready(context.Background(), f.n, f.q); err == nil || f.cloud.deletes != 0 || f.n.poison {
		t.Fatal("stale policy reached POST or froze unrelated state")
	}
	if _, err := f.n.create(nsRoot, "later.bin", "file"); err != nil {
		t.Fatal("preflight-only refusal blocked normal progress", err)
	}
}

func TestCompletionCleanupPolicyCLIRequiresScopedConsent(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := consumerConfig(t, f, false)
	file := privateGCOutput(t)
	raw, _ := cleanupPolicyBytes(cfg.Policy)
	if os.WriteFile(file, raw, 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := readCleanupPolicy(file, cfg.SHA256); err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(file, append(raw, ' '), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := readCleanupPolicy(file, cfg.SHA256); err == nil {
		t.Fatal("modified policy bytes accepted")
	}
	cli := currentCompletionCLI(t, false)
	out, err := exec.Command(cli, "-backend", "sberdisk", "-multi", "-completion-queue", f.q.dir, "-completion-cleanup-policy", file, "-completion-cleanup-policy-sha256", cfg.SHA256).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "separate chunk/live-cleanup approvals") {
		t.Fatal("actual CLI reached SDK without scoped consent", err)
	}
}

func TestCompletionCleanupWorkerKernelMountAndColdFinals(t *testing.T) {
	cleanupWorkerKernelScenario(t, false)
}

func TestCompletionCleanupRecoveredStartupKernelMount(t *testing.T) {
	cleanupWorkerKernelScenario(t, true)
}

func cleanupWorkerKernelScenario(t *testing.T, resume bool) {
	cleanupWorkerKernelScenarioPolicy(t, resume, false)
}

func TestCompletionCleanupOwnedKernelMountAndColdFinals(t *testing.T) {
	cleanupWorkerKernelScenarioPolicy(t, false, true)
}

func cleanupWorkerKernelScenarioPolicy(t *testing.T, resume, owned bool) {
	cleanupWorkerKernelLifecycle(t, resume, owned, false)
}

func TestOwnerPurgeKernelMountAndColdFinals(t *testing.T) {
	cleanupWorkerKernelLifecycle(t, false, true, true)
}

func cleanupWorkerKernelLifecycle(t *testing.T, resume, owned, purgeMode bool) {
	t.Helper()
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	var f *purgeFixture
	var cfg completionCleanupConfig
	var pcfg *completionOwnerPurgeConfig
	if purgeMode {
		var p completionOwnerPurgeConfig
		f, p = ownerPurgeFixture(t)
		pcfg = &p
	} else if resume {
		f, cfg, _ = recoveredCleanupFixture(t, true)
	} else {
		f = newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
		if owned {
			cfg = ownedConsumerConfig(t, f)
		} else {
			cfg = consumerConfig(t, f, false)
		}
	}
	expectedPlans := cfg.Policy.Plans
	if owned {
		hashes, e := f.q.allHashes()
		if e != nil {
			t.Fatal(e)
		}
		for _, h := range hashes {
			expectedPlans = append(expectedPlans, completionGCPlan{InfoHash: h})
		}
	}
	f.n.close()
	fdBefore := map[string]*os.File{}
	done := make(chan error, 1)
	go func() {
		if purgeMode {
			done <- runMultiMountWithLifecycle(f.mnt, f.state, f.budget, 4096, 8192, 16384, 1<<20, false, f.q.dir, nil, pcfg, completionCrashPolicy())
		} else {
			done <- runMultiMountWithCleanup(f.mnt, f.state, f.budget, 4096, 8192, 16384, 1<<20, false, f.q.dir, &cfg, completionCrashPolicy())
		}
	}()
	ready := false
	for i := 0; i < 200; i++ {
		if exec.Command("mountpoint", "-q", f.mnt).Run() == nil {
			ready = true
			break
		}
		select {
		case err := <-done:
			t.Fatal("same mount ended before readiness", err)
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		t.Fatal("same owner kernel mount unavailable")
	}
	defer func() {
		for _, fd := range fdBefore {
			_ = fd.Close()
		}
		if ready {
			if exec.Command("fusermount3", "-u", f.mnt).Run() != nil {
				t.Error("kernel consumer unmount failed")
				return
			}
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(10 * time.Second):
				t.Error("same kernel owner terminal unknown")
			}
		}
	}()
	for name := range f.data {
		fd, err := os.Open(filepath.Join(f.mnt, name))
		if err != nil {
			t.Fatal(err)
		}
		fdBefore[name] = fd
	}
	deadline := time.After(15 * time.Second)
	for {
		complete := true
		if purgeMode {
			e := f.q.locked(context.Background(), func() error {
				all, e := f.q.purgeReceiptsLocked()
				if e != nil {
					return e
				}
				if len(all) != len(expectedPlans) {
					return errNSBusy
				}
				for _, tx := range all {
					if tx.Phase != "complete" {
						return errNSBusy
					}
				}
				return nil
			})
			complete = e == nil
		} else {
			for _, p := range expectedPlans {
				var r completionCleanupResult
				if completionRead(filepath.Join(f.q.dir, cleanupResultName(p.InfoHash)), &r) != nil || r.Phase != "soft-delete-complete" {
					complete = false
				}
			}
		}
		if complete {
			break
		}
		select {
		case err := <-done:
			ready = false
			t.Fatal("same owner ended before cleanup", err)
		case <-deadline:
			t.Fatal("same mounted worker did not finish")
		case <-time.After(20 * time.Millisecond):
		}
	}
	for name, fd := range fdBefore {
		want := f.data[name]
		got := make([]byte, len(want))
		if nr, err := fd.ReadAt(got, 0); err != nil || nr != len(got) || !bytes.Equal(got, want) {
			t.Fatal("open FD lost final bytes after cleanup", err)
		}
		rw, err := os.OpenFile(filepath.Join(f.mnt, name), os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = rw.WriteAt([]byte{0}, 0)
		_ = rw.Close()
		if !errors.Is(err, syscall.EROFS) {
			t.Fatal("completed seal lost on cleanup", err)
		}
		_ = fd.Close()
		delete(fdBefore, name)
	}
	if exec.Command("fusermount3", "-u", f.mnt).Run() != nil {
		t.Fatal("unmount")
	}
	select {
	case err := <-done:
		ready = false
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("same owner terminal unknown")
	}
	f.cloud.mu.Lock()
	deletes, purges := f.cloud.deletes, f.cloud.purges
	f.cloud.mu.Unlock()
	if deletes != 5 || !purgeMode && purges != 0 || purgeMode && purges != 5 {
		t.Fatal("wrong kernel worker target count")
	}
	completionBindingKernelRead(t, f.state, f.mnt, f.budget, f.q, "one.bin", f.data["one.bin"], true)
}

func TestCompletionCleanupWorkerFailureLabelsPreservePrivacyAndCause(t *testing.T) {
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	err := &cleanupStageError{"targets", fmt.Errorf("secret-policy-path-and-token: %w", chunkfs.ErrBusy)}
	logCleanupFailure(err)
	if !errors.Is(err, chunkfs.ErrBusy) || !strings.Contains(output.String(), "stage=targets cause=busy") || strings.Contains(output.String(), "secret") {
		t.Fatal("unsafe/missing failure classification")
	}
	output.Reset()
	logCleanupFailure(&cleanupStageError{"secret-policy-stage", fmt.Errorf("secret-error")})
	if !strings.Contains(output.String(), "stage=other cause=transport") || strings.Contains(output.String(), "secret") {
		t.Fatal("unknown transport was not safely classified")
	}
	output.Reset()
	err = &cleanupStageError{"review", &gcObjectReviewError{"source", "payload", fmt.Errorf("secret-signed-url: %w", io.ErrUnexpectedEOF)}}
	logCleanupFailure(err)
	if !errors.Is(err, io.ErrUnexpectedEOF) || !strings.Contains(output.String(), "cause=unexpected_eof object=source step=payload") || strings.Contains(output.String(), "secret") {
		t.Fatal("review cause hidden or leaked")
	}
	output.Reset()
	err = &cleanupStageError{"review", &gcObjectReviewError{"source", "metadata_before", fmt.Errorf("private payload: %w", &sdk.APIError{Operation: "/private?token=secret", StatusCode: http.StatusBadGateway})}}
	logCleanupFailure(err)
	if !strings.Contains(output.String(), "cause=provider_http") || !strings.Contains(output.String(), "http=502") || strings.Contains(output.String(), "private") || strings.Contains(output.String(), "secret") {
		t.Fatal("provider HTTP status missing or private API details leaked")
	}
	for _, c := range []struct {
		cause       error
		step, label string
	}{
		{sdk.ErrInvalidPagination, "metadata_before", "pagination"},
		{errors.Join(chunkfs.ErrSignedBlockReadTimeout, context.DeadlineExceeded), "payload", "timeout"},
		{fmt.Errorf("private transport detail: %w", syscall.ECONNRESET), "metadata_before", "connection_reset"},
	} {
		output.Reset()
		err = &cleanupStageError{"review", &gcObjectReviewError{"source", c.step, fmt.Errorf("secret-url: %w", c.cause)}}
		logCleanupFailure(err)
		want := "stage=review cause=" + c.label + " object=source step=" + c.step
		if !errors.Is(err, c.cause) || !strings.Contains(output.String(), want) || strings.Contains(output.String(), "secret") {
			t.Fatal("review classification absent or unsafe")
		}
	}
	for _, step := range []string{"payload_open", "payload_read", "payload_close"} {
		output.Reset()
		err = &cleanupStageError{"review", &gcObjectReviewError{"final", step, fmt.Errorf("secret-signed-url: %w", io.ErrUnexpectedEOF)}}
		logCleanupFailure(err)
		want := "stage=review cause=unexpected_eof object=final step=" + step
		if !strings.Contains(output.String(), want) || strings.Contains(output.String(), "secret") {
			t.Fatalf("missing safe final diagnostics for %s", step)
		}
	}
	output.Reset()
	count := chunkfs.MaxCleanupReviewReferences + 7
	err = &cleanupStageError{"review", fmt.Errorf("secret-volume-key: %w", &chunkfs.ReferenceReviewLimitError{Observed: count, Limit: chunkfs.MaxCleanupReviewReferences})}
	logCleanupFailure(err)
	want := fmt.Sprintf("stage=review cause=budget object=other step=other observed_source_references=%d max_source_references=%d", count, chunkfs.MaxCleanupReviewReferences)
	if !errors.Is(err, chunkfs.ErrBudget) || !strings.Contains(output.String(), want) || strings.Contains(output.String(), "secret") {
		t.Fatal("reference limit counts hidden or review details leaked")
	}
}
