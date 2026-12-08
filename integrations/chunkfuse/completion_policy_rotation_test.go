//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func rotationFixture(t *testing.T) (*purgeFixture, lifecycleRotationPlan) {
	t.Helper()
	f, cfg := ownerPurgeFixture(t)
	w := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	g := ownedLedger(t, f.q)
	next := g.Policy
	o := *next.Owned
	next.Owned = &o
	o.MaxJobs++
	o.MaxSourceObjects++
	o.MaxSourceBytes += 4096
	pg := cfg.Policy
	pg.GCPolicySHA256 = policySHA(next)
	pg.Owned.MaxJobs++
	pg.Owned.MaxSourceObjects++
	pg.Owned.MaxSourceBytes += 4096
	f.n.close()
	f.budget.Close()
	p, e := planLifecycleRotation(context.Background(), f.state, f.q.dir, f.journal, next, pg, 6_000_000)
	if e != nil {
		t.Fatal(e)
	}
	return f, p
}

type rotationCrashConfig struct {
	Plan              lifecycleRotationPlan
	SHA, Stage, Ready string
	Recover           bool
}

func TestLifecycleRotationOwnedChild(t *testing.T) {
	file := os.Getenv("SBERDISK_OFFLINE_ROTATION_CHILD")
	if file == "" {
		t.Skip("owned local-only subprocess")
	}
	var c rotationCrashConfig
	if completionRead(file, &c) != nil || c.Plan.Scope != "/_go_sberdisk_rwtest_v96mockonly" {
		t.Fatal("offline scope required")
	}
	err := applyLifecycleRotation(context.Background(), c.Plan, c.SHA, !c.Recover, !c.Recover, c.Recover, func(stage string) error {
		if stage == c.Stage {
			if err := completionCrashWrite(c.Ready, map[string]any{"PID": os.Getpid(), "Stage": stage}); err != nil {
				return err
			}
			for {
				time.Sleep(time.Hour)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLifecycleRotationActualOwnedSIGKILLAndSeparateRecovery(t *testing.T) {
	for _, stage := range []string{"intent", "binding", "gc", "purge", "budget", "complete"} {
		t.Run(stage, func(t *testing.T) {
			f, p := rotationFixture(t)
			sha, _ := rotationPlanSHA(p)
			dir := t.TempDir()
			config := filepath.Join(dir, "child.json")
			c := rotationCrashConfig{Plan: p, SHA: sha, Stage: stage, Ready: filepath.Join(dir, "ready.json")}
			if err := completionCrashWrite(config, c); err != nil {
				t.Fatal(err)
			}
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestLifecycleRotationOwnedChild$", "-test.timeout=40s")
			cmd.Env = append(os.Environ(), "SBERDISK_OFFLINE_ROTATION_CHILD="+config)
			log, err := os.Create(filepath.Join(dir, "child.log"))
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			cmd.Stdout, cmd.Stderr = log, log
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			waited := false
			t.Cleanup(func() {
				if !waited {
					_ = cmd.Process.Kill()
					<-done
				}
			})
			for {
				var ready struct {
					PID   int
					Stage string
				}
				if completionRead(c.Ready, &ready) == nil {
					if ready.PID != cmd.Process.Pid || ready.Stage != stage {
						t.Fatal("foreign child boundary")
					}
					break
				}
				select {
				case err = <-done:
					waited = true
					t.Fatal("child ended before cut", err)
				case <-ctx.Done():
					t.Fatal("child cut timeout")
				case <-time.After(20 * time.Millisecond):
				}
			}
			if err = cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			err = <-done
			waited = true
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
				t.Fatal("owned SIGKILL unconfirmed", err)
			}
			if err = f.q.gcFence(context.Background()); !errors.Is(err, chunkfs.ErrPending) {
				t.Fatal("crash lost fence", err)
			}
			c.Recover = true
			c.Stage = ""
			if err = os.Remove(config); err != nil {
				t.Fatal(err)
			}
			if err = completionCrashWrite(config, c); err != nil {
				t.Fatal(err)
			}
			recoverCmd := exec.CommandContext(ctx, binary, "-test.run=^TestLifecycleRotationOwnedChild$", "-test.timeout=30s")
			recoverCmd.Env = cmd.Env
			if raw, err := recoverCmd.CombinedOutput(); err != nil {
				t.Fatalf("separate local recovery: %v %s", err, raw)
			}
			if err = f.q.gcFence(context.Background()); err != nil {
				t.Fatal(err)
			}
			var budget rotationBudgetDisk
			if err = completionRead(filepath.Join(f.state, "transfer-budget.json"), &budget); err != nil || budget.ReservedBytes != p.BudgetBefore.ReservedBytes || budget.AttemptedOps != p.BudgetBefore.AttemptedOps || budget.MaximumBytes != 6_000_000 {
				t.Fatal("recovery changed spend", err)
			}
		})
	}
}
func TestLifecycleRotationCumulativeHistoryAndNewFutureJob(t *testing.T) {
	f, p := rotationFixture(t)
	sha, _ := rotationPlanSHA(p)
	beforePosts := f.posts.Load()
	oldReserve, oldOps := p.BudgetBefore.ReservedBytes, p.BudgetBefore.AttemptedOps
	if e := applyLifecycleRotation(context.Background(), p, sha, true, true, false, nil); e != nil {
		t.Fatal(e)
	}
	if f.posts.Load() != beforePosts {
		t.Fatal("local rotation made a provider request")
	}
	g := ownedLedger(t, f.q)
	pg, e := f.q.readOwnerPurgeLedgerLocked()
	if e != nil {
		t.Fatal(e)
	}
	if g.Version != 2 || pg.Version != 2 || len(g.Admissions) != 2 || len(pg.Admissions) != 2 || len(g.History) != 1 || len(pg.History) != 1 || g.History[0].PolicySHA256 != p.GCBefore.PolicySHA256 || pg.History[0].PolicySHA256 != p.PurgeBefore.PolicySHA256 || !reflect.DeepEqual(g.Admissions, p.GCBefore.Admissions) || !reflect.DeepEqual(pg.Admissions, p.PurgeBefore.Admissions) {
		t.Fatal("rotation reset or reassigned history")
	}
	f.reopenLimit(t, true, true, 6_000_000)
	s := f.budget.Stats()
	if s.ReservedBytes != oldReserve || s.AttemptedOps != oldOps || s.MaximumBytes != 6_000_000 {
		t.Fatal("payload counters reset")
	}
	gcCfg := completionCleanupConfig{Policy: p.NextGC, SHA256: policySHA(p.NextGC), Journal: f.journal}
	pwCfg := completionOwnerPurgeConfig{Policy: p.NextPurge, SHA256: ownerPolicySHA(p.NextPurge), Journal: f.journal}
	f.addJobWithGC(t, "after-rotation.bin", []byte("new completed torrent after lifetime expansion"), false)
	wg := &completionCleanupWorker{cfg: gcCfg, proof: f.proof, done: map[string]bool{}}
	if e = wg.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal("new GC", e)
	}
	wp := &completionOwnerPurgeWorker{cfg: pwCfg, proof: f.proof, done: map[string]bool{}}
	if e = wp.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal("new purge", e)
	}
	if f.cloud.deletes != 6 || f.posts.Load() != 6 || wp.completed.Load() != 1 || len(ownedLedger(t, f.q).Admissions) != 3 {
		t.Fatal("new job bypassed cumulative caps or old POST replayed")
	}
	f.verifyFinals(t)
	f.n.close()
	f.budget.Close()
	before, e := gcEvidenceDigest(filepath.Dir(f.state))
	if e != nil {
		t.Fatal(e)
	}
	if e = applyLifecycleRotation(context.Background(), p, sha, false, false, true, nil); e != nil {
		t.Fatal("completed repeat after unrelated progress", e)
	}
	after, e := gcEvidenceDigest(filepath.Dir(f.state))
	if e != nil || before != after {
		t.Fatal("completed rotation rewrote live evidence", e)
	}
}

func TestLifecycleRotationPreservesReviewedLargeTransferCeiling(t *testing.T) {
	const next = 80_000_000_000
	f, p := rotationFixture(t)
	ctx := t.Context()
	path := filepath.Join(f.state, "transfer-budget.json")
	ledger, err := chunkfs.OpenExistingTransferLedger(f.state, p.Scope, p.BudgetBefore.MaximumBytes, chunkfs.MaxLivePublicationBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	if err := ledger.IncreaseLimit(ctx, stockSHA256(t, path, 4096), next); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Close(); err != nil {
		t.Fatal(err)
	}
	beforeSHA := stockSHA256(t, path, 4096)
	beforePosts := f.posts.Load()
	if _, err := planLifecycleRotation(ctx, f.state, f.q.dir, f.journal, p.NextGC, p.NextPurge, next+1); err == nil {
		t.Fatal("policy rotation enlarged the reviewed large ceiling")
	}
	p, err = planLifecycleRotation(ctx, f.state, f.q.dir, f.journal, p.NextGC, p.NextPurge, next)
	if err != nil {
		t.Fatal(err)
	}
	sha, err := rotationPlanSHA(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyLifecycleRotation(ctx, p, sha, true, false, false, nil); err != nil {
		t.Fatal(err)
	}
	if after := stockSHA256(t, path, 4096); after != beforeSHA || f.posts.Load() != beforePosts {
		t.Fatal("policy rotation rewrote the reviewed large ledger or called the provider")
	}
}

func TestLifecycleRotationLocalCrashCutsAndExactRollForward(t *testing.T) {
	for _, cut := range []string{"intent", "binding", "gc", "purge", "budget", "complete"} {
		t.Run(cut, func(t *testing.T) {
			f, p := rotationFixture(t)
			sha, _ := rotationPlanSHA(p)
			sentinel := errors.New("local metadata cut")
			e := applyLifecycleRotation(context.Background(), p, sha, true, true, false, func(stage string) error {
				if stage == cut {
					return sentinel
				}
				return nil
			})
			if !errors.Is(e, sentinel) {
				t.Fatal("cut not reached", e)
			}
			if e = f.q.gcFence(context.Background()); !errors.Is(e, chunkfs.ErrPending) {
				t.Fatal("partial change lost fence", e)
			}
			if e = f.q.register(context.Background(), completionMetainfo([]string{"during-rotation.bin"}, [][]byte{{1}}, false)); e == nil {
				t.Fatal("partial rotation admitted producer")
			}
			if e = applyLifecycleRotation(context.Background(), p, sha, false, false, true, nil); e != nil {
				t.Fatal("exact roll-forward", e)
			}
			if e = f.q.gcFence(context.Background()); e != nil {
				t.Fatal(e)
			}
			var budget rotationBudgetDisk
			if e = completionRead(filepath.Join(f.state, "transfer-budget.json"), &budget); e != nil || budget.ReservedBytes != p.BudgetBefore.ReservedBytes || budget.AttemptedOps != p.BudgetBefore.AttemptedOps || budget.MaximumBytes != 6_000_000 {
				t.Fatal("recovery reset spend", e)
			}
		})
	}
}

func TestLifecycleRotationRejectsUnapprovedStaleAndUnexpectedState(t *testing.T) {
	for _, mode := range []string{"no-consent", "no-transfer-consent", "stale-budget", "unexpected-target", "changed-evidence", "lost-active"} {
		t.Run(mode, func(t *testing.T) {
			f, p := rotationFixture(t)
			sha, _ := rotationPlanSHA(p)
			if mode == "no-consent" || mode == "no-transfer-consent" {
				e := applyLifecycleRotation(context.Background(), p, sha, mode != "no-consent", false, false, nil)
				if e == nil {
					t.Fatal("missing authority accepted")
				}
				if _, e = os.Stat(filepath.Join(f.q.dir, rotationTxName(sha))); !errors.Is(e, os.ErrNotExist) {
					t.Fatal("unapproved tx persisted")
				}
				return
			}
			if mode == "stale-budget" {
				var b rotationBudgetDisk
				if e := completionRead(filepath.Join(f.state, "transfer-budget.json"), &b); e != nil {
					t.Fatal(e)
				}
				b.AttemptedOps++
				raw, _ := rotationEncoded(b, false)
				if e := os.WriteFile(filepath.Join(f.state, "transfer-budget.json"), raw, 0600); e != nil {
					t.Fatal(e)
				}
				if e := applyLifecycleRotation(context.Background(), p, sha, true, true, false, nil); !errors.Is(e, chunkfs.ErrBusy) {
					t.Fatal("stale spend overwritten", e)
				}
				return
			}
			sentinel := errors.New("cut")
			if e := applyLifecycleRotation(context.Background(), p, sha, true, true, false, func(s string) error {
				if s == "binding" {
					return sentinel
				}
				return nil
			}); !errors.Is(e, sentinel) {
				t.Fatal(e)
			}
			switch mode {
			case "unexpected-target":
				if e := os.WriteFile(filepath.Join(f.q.dir, ownedCleanupLedgerName), []byte(`{}`), 0600); e != nil {
					t.Fatal(e)
				}
			case "changed-evidence":
				if e := os.WriteFile(filepath.Join(f.journal, "unexpected-proof"), []byte("evidence"), 0600); e != nil {
					t.Fatal(e)
				}
			case "lost-active":
				if e := os.Remove(filepath.Join(f.q.dir, rotationActiveName)); e != nil {
					t.Fatal(e)
				}
			}
			if mode == "lost-active" {
				if e := f.q.gcFence(context.Background()); !errors.Is(e, chunkfs.ErrPending) {
					t.Fatal("missing marker lost prepared quarantine", e)
				}
			}
			e := applyLifecycleRotation(context.Background(), p, sha, false, false, true, nil)
			if mode == "lost-active" && e != nil || mode != "lost-active" && e == nil {
				t.Fatal("wrong recovery classification", e)
			}
		})
	}
}

func TestLifecycleRotationHistoryTamperingAndLocalOwnerLocks(t *testing.T) {
	f, p := rotationFixture(t)
	g, pg, _, _, err := p.after()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"prefix", "reassign", "policy", "downgrade"} {
		t.Run(mode, func(t *testing.T) {
			x := g
			x.History = append([]cleanupPolicyRevision(nil), g.History...)
			y := pg
			y.History = append([]purgePolicyRevision(nil), pg.History...)
			switch mode {
			case "prefix":
				x.History[0].PrefixSHA256 = strings.Repeat("0", 64)
				y.History[0].PrefixSHA256 = strings.Repeat("0", 64)
			case "reassign":
				x.History[0].Admissions--
				y.History[0].Admissions--
			case "policy":
				x.History[0].PolicySHA256 = x.PolicySHA256
				y.History[0].PolicySHA256 = y.PolicySHA256
			case "downgrade":
				x.Policy = x.History[0].Policy
				x.PolicySHA256 = policySHA(x.Policy)
				y.Policy = y.History[0].Policy
				y.PolicySHA256 = ownerPolicySHA(y.Policy)
			}
			if x.valid() || y.valid() {
				t.Fatal("history rewrite accepted")
			}
		})
	}
	lock, err := os.OpenFile(filepath.Join(f.state, ".tree-lock"), os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	sha, _ := rotationPlanSHA(p)
	if err = applyLifecycleRotation(context.Background(), p, sha, true, true, false, nil); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("mounted namespace owner bypassed", err)
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(noCloudRotationStore{}, f.state, p.Scope, p.BudgetBefore.MaximumBytes, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = applyLifecycleRotation(context.Background(), p, sha, true, true, false, nil); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("payload owner bypassed", err)
	}
}

func TestLifecycleRotationRepeatedAndPurgeOnlyKeepOriginalAuthority(t *testing.T) {
	f, p := rotationFixture(t)
	sha, _ := rotationPlanSHA(p)
	if err := applyLifecycleRotation(context.Background(), p, sha, true, true, false, nil); err != nil {
		t.Fatal(err)
	}
	pg := p.NextPurge
	pg.Owned.MaxJobs++
	pg.Owned.MaxSourceObjects++
	pg.Owned.MaxSourceBytes += 4096
	p2, err := planLifecycleRotation(context.Background(), f.state, f.q.dir, f.journal, p.NextGC, pg, p.NextTransferMaximum)
	if err != nil {
		t.Fatal(err)
	}
	sha2, _ := rotationPlanSHA(p2)
	if err = applyLifecycleRotation(context.Background(), p2, sha2, true, false, false, nil); err != nil {
		t.Fatal("purge-only without traffic increase", err)
	}
	g := ownedLedger(t, f.q)
	pl, err := f.q.readOwnerPurgeLedgerLocked()
	if err != nil || len(g.History) != 1 || len(pl.History) != 2 || g.policyForAdmission(0) != p.GCBefore.PolicySHA256 || pl.policyForAdmission(0) != p.PurgeBefore.PolicySHA256 || !reflect.DeepEqual(g.Admissions, p.GCBefore.Admissions) || !reflect.DeepEqual(pl.Admissions, p.PurgeBefore.Admissions) {
		t.Fatal("second rotation reassigned original authority", err)
	}
	if err = applyLifecycleRotation(context.Background(), p, sha, false, false, true, nil); err != nil {
		t.Fatal("older completed receipt after newer rotation", err)
	}
}

func TestLifecycleRotationActualLocalCLIAndOldProducer(t *testing.T) {
	f, p := rotationFixture(t)
	old := "/project/dist/sberdisk-chunkfuse-owner-purge-ready"
	if _, err := os.Stat(old); err == nil {
		file := filepath.Join(t.TempDir(), "control.torrent")
		if err = os.WriteFile(file, completionMetainfo([]string{"old-rotation-control.bin"}, [][]byte{{3}}, false), 0600); err != nil {
			t.Fatal(err)
		}
		if raw, err := exec.Command(old, "-action", "register-completion", "-completion-queue", f.q.dir, "-completion-torrent", file).CombinedOutput(); err != nil {
			t.Fatalf("supported original-format control: %v %s", err, raw)
		}
		var err error
		p, err = planLifecycleRotation(context.Background(), f.state, f.q.dir, f.journal, p.NextGC, p.NextPurge, p.NextTransferMaximum)
		if err != nil {
			t.Fatal(err)
		}
	}
	cli := currentCompletionCLI(t, false)
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	gfile := filepath.Join(dir, "gc.json")
	pgfile := filepath.Join(dir, "purge.json")
	planfile := filepath.Join(dir, "plan.json")
	raw, _ := cleanupPolicyBytes(p.NextGC)
	if err := os.WriteFile(gfile, raw, 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ = ownerPurgePolicyBytes(p.NextPurge)
	if err := os.WriteFile(pgfile, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readCleanupPolicy(gfile, policySHA(p.NextGC)); err != nil {
		t.Fatal("CLI source policy fixture", err)
	}
	if _, err := readOwnerPurgePolicy(pgfile, ownerPolicySHA(p.NextPurge)); err != nil {
		t.Fatal("CLI purge policy fixture", err)
	}
	if err := privateDir(dir); err != nil {
		t.Fatal("CLI plan directory", err)
	}
	base := []string{"-backend", "sberdisk", "-multi", "-state", f.state, "-completion-queue", f.q.dir, "-sdk-journal-dir", f.journal}
	before, err := gcEvidenceDigest(filepath.Dir(f.state))
	if err != nil {
		t.Fatal(err)
	}
	args := append(append([]string{}, base...), "-action", "plan-lifecycle-rotation", "-completion-cleanup-policy", gfile, "-completion-cleanup-policy-sha256", policySHA(p.NextGC), "-completion-purge-policy", pgfile, "-completion-purge-policy-sha256", ownerPolicySHA(p.NextPurge), "-max-live-transfer-bytes", "6000000", "-lifecycle-rotation-output", planfile)
	if raw, err := exec.Command(cli, args...).CombinedOutput(); err != nil {
		t.Fatalf("actual local plan: %v %s", err, raw)
	}
	after, err := gcEvidenceDigest(filepath.Dir(f.state))
	if err != nil || before != after {
		t.Fatal("local planner changed volume", err)
	}
	sha, _ := rotationPlanSHA(p)
	if _, err = readLifecycleRotationPlan(planfile, sha); err != nil {
		t.Fatal(err)
	}
	applyArgs := append(append([]string{}, base...), "-action", "apply-lifecycle-rotation", "-lifecycle-rotation-plan", planfile, "-lifecycle-rotation-sha256", sha)
	for _, extra := range [][]string{nil, {"-approve-lifecycle-expansion"}, {"-approve-lifecycle-expansion", "-approve-transfer-limit-increase", "-token-file", "/missing-private-credential"}} {
		if raw, err := exec.Command(cli, append(append([]string{}, applyArgs...), extra...)...).CombinedOutput(); err == nil || strings.Contains(string(raw), "missing-private-credential") {
			t.Fatalf("CLI authority/credential boundary failed: %v %s", err, raw)
		}
	}
	if raw, err := exec.Command(cli, append(applyArgs, "-approve-lifecycle-expansion", "-approve-transfer-limit-increase")...).CombinedOutput(); err != nil {
		t.Fatalf("actual local apply: %v %s", err, raw)
	}
	if _, err := os.Stat(old); err == nil {
		file := filepath.Join(t.TempDir(), "refused.torrent")
		if err = os.WriteFile(file, completionMetainfo([]string{"post-rotation-old.bin"}, [][]byte{{4}}, false), 0600); err != nil {
			t.Fatal(err)
		}
		if err = exec.Command(old, "-action", "register-completion", "-completion-queue", f.q.dir, "-completion-torrent", file).Run(); err == nil {
			t.Fatal("old producer ignored persisted history capability")
		}
	}
	before, err = gcEvidenceDigest(filepath.Dir(f.state))
	if err != nil {
		t.Fatal(err)
	}
	args = append(append([]string{}, base...), "-action", "recover-lifecycle-rotation", "-lifecycle-rotation-plan", planfile, "-lifecycle-rotation-sha256", sha)
	if raw, err := exec.Command(cli, args...).CombinedOutput(); err != nil {
		t.Fatalf("actual completed local recovery: %v %s", err, raw)
	}
	after, err = gcEvidenceDigest(filepath.Dir(f.state))
	if err != nil || before != after {
		t.Fatal("completed CLI rewrote evidence", err)
	}
}
