//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type cleanupWorkerCrashConfig struct {
	State, Queue, Mount, Scope, Journal, Policy, SHA, MockAddress, MockCA string
	PurgePolicy, PurgeSHA                                                 string `json:",omitempty"`
	Progress                                                              string `json:",omitempty"` // test-only handshake outside namespace/queue/journal
}

func TestCompletionCleanupWorkerCrashHelper(t *testing.T) {
	file := os.Getenv("SBERDISK_OFFLINE_OWNER_CRASH_CONFIG")
	if file == "" {
		t.Skip("owned verified-loopback worker child only")
	}
	var c cleanupWorkerCrashConfig
	if completionRead(file, &c) != nil || c.Scope != "/_go_sberdisk_rwtest_v96mockonly" {
		t.Fatal("offline-only private child config required")
	}
	p, err := readCleanupPolicy(c.Policy, c.SHA)
	if err != nil {
		t.Fatal(err)
	}
	if p.owned() {
		b := p.binding()
		if b.State != c.State || b.Queue != c.Queue || b.Scope != c.Scope {
			t.Fatal("original owned binding mismatch")
		}
	}
	for _, plan := range p.Plans {
		if plan.Scope != c.Scope || plan.State != c.State || plan.Queue != c.Queue {
			t.Fatal("original owner policy mismatch")
		}
	}
	restore, err := completionCrashTLS(completionCrashConfig{MockAddress: c.MockAddress, MockCA: c.MockCA})
	if err != nil {
		t.Fatal("verified loopback-only TLS required", err)
	}
	defer restore()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	w, err := sdk.NewSandboxWriterWithJournal(client, c.Scope, c.Journal)
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskAdapter(client, w, c.Scope, 4096, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, c.State, c.Scope, 5_000_000, 4096, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	n, err := openNamespaceWithConfig(c.State, b, 4096, 8192, 16384, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	q, err := openCompletionQueue(c.Queue)
	if err != nil || q.prepare(context.Background(), n, c.Mount) != nil {
		t.Fatal("original queue unavailable", err)
	}
	proof, err := chunkfs.NewNetworkStore(b, n.networkBudget, 4096)
	if err != nil {
		t.Fatal(err)
	}
	q.cleanup = &completionCleanupWorker{cfg: completionCleanupConfig{Policy: p, SHA256: c.SHA, Journal: c.Journal}, proof: proof, done: map[string]bool{}}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if c.PurgePolicy != "" {
		policy, e := readOwnerPurgePolicy(c.PurgePolicy, c.PurgeSHA)
		if e != nil {
			t.Fatal(e)
		}
		q.cleanup = nil
		q.ownerPurge = &completionOwnerPurgeWorker{cfg: completionOwnerPurgeConfig{Policy: policy, SHA256: c.PurgeSHA, Journal: c.Journal}, proof: proof, done: map[string]bool{}}
		if e = q.ownerPurge.prepare(ctx, n, q); e != nil {
			t.Fatal(e)
		}
	}
	if c.Progress != "" {
		if !p.scoped() {
			t.Fatal("progress handshake requires scoped policy")
		}
		go func() {
			for {
				if _, e := os.Stat(c.Progress + ".request"); e == nil {
					break
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(10 * time.Millisecond):
				}
			}
			item, e := n.create(nsRoot, "after-gc-admission.bin", "file")
			data := bytes.Repeat([]byte{41}, 4096)
			if e == nil {
				_, e = n.WriteAt(ctx, item.ID, data, 0)
			}
			if e == nil {
				e = n.Sync(ctx, item.ID)
			}
			meta := completionMetainfo([]string{"after-gc-admission.bin"}, [][]byte{data}, false)
			m, _ := parseCompletionTorrent(meta)
			if e == nil {
				e = q.register(ctx, meta)
			}
			if e == nil {
				e = q.enqueue(ctx, m.InfoHash, c.Mount, false)
			}
			_ = completionCrashWrite(c.Progress+".done", struct{ Success bool }{e == nil})
		}()
	}
	q.run(ctx, n)
	t.Fatal("worker ended before parent-owned SIGKILL")
}

func TestCompletionCleanupWorkerOwnedSIGKILLAndSeparateRecovery(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "unapplied", true: "applied"}[applied], func(t *testing.T) { cleanupWorkerOwnedCrash(t, applied) })
	}
}

func cleanupWorkerOwnedCrash(t *testing.T, applied bool) {
	cleanupWorkerOwnedCrashMode(t, applied, false)
}

func TestCompletionGCScopedOwnedSIGKILLAfterUnrelatedDurableProgress(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "unapplied", true: "applied"}[applied], func(t *testing.T) { cleanupWorkerOwnedCrashMode(t, applied, true) })
	}
}

func cleanupWorkerOwnedCrashMode(t *testing.T, applied, scoped bool) {
	cleanupWorkerOwnedCrashPolicy(t, applied, scoped, false)
}

func TestCompletionCleanupOwnedSIGKILLAndSeparateRecovery(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "unapplied", true: "applied"}[applied], func(t *testing.T) { cleanupWorkerOwnedCrashPolicy(t, applied, true, true) })
	}
}

func cleanupWorkerOwnedCrashPolicy(t *testing.T, applied, scoped, owned bool) {
	cleanupWorkerCrashLifecycle(t, applied, scoped, owned, false)
}

func TestOwnerPurgeOwnedSIGKILLAfterUnrelatedProgress(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "unapplied", true: "applied"}[applied], func(t *testing.T) { cleanupWorkerCrashLifecycle(t, applied, true, true, true) })
	}
}

func cleanupWorkerCrashLifecycle(t *testing.T, applied, scoped, owned, purgeMode bool) {
	t.Helper()
	held, exited, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var attempts atomic.Int64
	intercept := func(w http.ResponseWriter, r *http.Request, cloud *v96Cloud) bool {
		if attempts.Add(1) != 1 {
			return false
		}
		defer close(exited)
		if applied {
			cloud.ServeHTTP(httptest.NewRecorder(), r)
		} else {
			if n, err := io.Copy(io.Discard, io.LimitReader(r.Body, 8193)); err != nil || n > 8192 {
				w.WriteHeader(400)
				return true
			}
		}
		close(held)
		select {
		case <-r.Context().Done():
		case <-release:
		}
		return true
	}
	opts := purgeFixtureOptions{retainSources: true}
	if purgeMode {
		opts.interceptPurge = intercept
	} else {
		opts.interceptDelete = intercept
	}
	f := newPurgeFixtureOptions(t, opts)
	t.Cleanup(func() { close(release) })
	cfg := consumerConfig(t, f, false)
	if owned {
		cfg = ownedConsumerConfig(t, f)
	} else if scoped {
		cfg = scopedConsumerConfig(t, f)
	}
	var purgeCfg completionOwnerPurgeConfig
	if purgeMode {
		wg := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
		if e := wg.ready(context.Background(), f.n, f.q); e != nil {
			t.Fatal(e)
		}
		purgeCfg = ownerPurgeConfig(t, f, cfg)
	}
	policy := privateGCOutput(t)
	raw, _ := cleanupPolicyBytes(cfg.Policy)
	if os.WriteFile(policy, raw, 0600) != nil {
		t.Fatal("private policy fixture")
	}
	base := t.TempDir()
	c := cleanupWorkerCrashConfig{State: f.state, Queue: f.q.dir, Mount: f.mnt, Scope: f.root, Journal: f.journal, Policy: policy, SHA: cfg.SHA256, MockAddress: f.server.Listener.Addr().String(), MockCA: filepath.Join(base, "ca.pem")}
	if purgeMode {
		c.PurgePolicy = filepath.Join(base, "purge-policy.json")
		c.PurgeSHA = purgeCfg.SHA256
		raw, _ := ownerPurgePolicyBytes(purgeCfg.Policy)
		if e := os.WriteFile(c.PurgePolicy, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if scoped {
		c.Progress = filepath.Join(base, "unrelated-progress")
	}
	if err := os.WriteFile(c.MockCA, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(base, "child.json")
	if err := completionCrashWrite(config, c); err != nil {
		t.Fatal(err)
	}
	f.n.close()
	if err := f.budget.Close(); err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestCompletionCleanupWorkerCrashHelper$", "-test.timeout=90s")
	cmd.Env = append(os.Environ(), "SBERDISK_OFFLINE_OWNER_CRASH_CONFIG="+config)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	terminal := false
	defer func() {
		if !terminal {
			_ = cmd.Process.Kill()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("same child terminal unconfirmed; no replacement")
			}
		}
	}()
	select {
	case <-held:
	case err = <-done:
		terminal = true
		t.Fatalf("same worker ended before selected HTTP cut: %v %s", err, out.String())
	case <-time.After(20 * time.Second):
		t.Fatal("same worker did not reach HTTP cut; no replacement")
	}
	// Verify that the real worker, not the test fixture, durably admitted the
	// exact event/policy/GC plan and one per-source intent before the request.
	var tx completionGCTx
	var ptx completionPurgeTx
	if err = f.q.locked(context.Background(), func() error {
		if purgeMode {
			all, e := f.q.purgeReceiptsLocked()
			if e != nil || len(all) != 1 {
				return errNSInvalid
			}
			ptx = all[0]
			if ptx.Scoped == nil || ptx.Scoped.PolicySHA256 != purgeCfg.SHA256 || len(ptx.Attempts) != 1 {
				return errNSInvalid
			}
			if e = f.q.validateOwnerPurgeScopeLocked(&ptx); e != nil {
				return e
			}
			tx, e = f.q.readGCTx(ptx.Scoped.GCPlanSHA256)
			return e
		}
		txs, e := f.q.gcReceiptsLocked()
		if e != nil || len(txs) != 1 {
			return errNSInvalid
		}
		tx = txs[0]
		var admission completionCleanupResult
		if completionRead(filepath.Join(f.q.dir, cleanupIntentName(tx.Plan.InfoHash)), &admission) != nil || admission.PolicySHA256 != cfg.SHA256 || admission.GCPlanSHA256 != tx.PlanSHA256 || admission.Phase != "admitted" || len(tx.Attempts) != 1 {
			return errNSInvalid
		}
		return nil
	}); err != nil {
		t.Fatal("selected HTTP cut lacks durable actual-worker evidence", err)
	}
	if owned && !purgeMode && (tx.OwnedPolicySHA256 != cfg.SHA256 || len(ownedLedger(t, f.q).Admissions) != 1) {
		t.Fatal("SIGKILL lost dynamic admission")
	}
	if scoped {
		if tx.Version != 2 || tx.Scoped == nil {
			t.Fatal("scoped SIGKILL fixture was not admitted")
		}
		if err = completionCrashWrite(c.Progress+".request", struct{ Version int }{1}); err != nil {
			t.Fatal(err)
		}
		deadline := time.After(10 * time.Second)
		for {
			var progress struct{ Success bool }
			if completionRead(c.Progress+".done", &progress) == nil {
				if !progress.Success {
					t.Fatal("child unrelated durable progress failed")
				}
				break
			}
			select {
			case err = <-done:
				terminal = true
				t.Fatal("same child ended during progress", err)
			case <-deadline:
				t.Fatal("held POST blocked child progress")
			case <-time.After(10 * time.Millisecond):
			}
		}
		var current nsDisk
		if completionRead(filepath.Join(f.state, "tree.json"), &current) != nil {
			t.Fatal("current child namespace unavailable")
		}
		digest, _ := reviewDigest(current)
		if digest == tx.Plan.NamespaceSHA256 {
			t.Fatal("unrelated namespace changes were not durable before SIGKILL")
		}
	}
	if err = cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		terminal = true
	case <-time.After(5 * time.Second):
		t.Fatal("same SIGKILL child terminal unknown")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatal("owned worker SIGKILL not confirmed", err)
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("old handler still running; no recovery")
	}
	// Only now reopen the original state/ledger with a writer-free adapter.
	f.reopen(t, false, true)
	if scoped {
		v, _, e := f.n.completionVolume("after-gc-admission.bin")
		if e != nil {
			t.Fatal(e)
		}
		data := make([]byte, 4096)
		if _, e = v.ReadAt(context.Background(), data, 0); e != nil || !bytes.Equal(data, bytes.Repeat([]byte{41}, 4096)) {
			t.Fatal("acknowledged unrelated bytes lost at SIGKILL", e)
		}
	}
	if !errors.Is(f.q.gcFence(context.Background()), chunkfs.ErrBusy) {
		t.Fatal("owner crash lost durable mutation fence")
	}
	if purgeMode {
		w := &completionOwnerPurgeWorker{cfg: purgeCfg, proof: f.proof, done: map[string]bool{}}
		err = w.ready(context.Background(), f.n, f.q)
	} else {
		worker := completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
		err = worker.ready(context.Background(), f.n, f.q)
	}
	if err == nil || attempts.Load() != 1 {
		t.Fatal("new owner automatically replayed uncertain delete", err)
	}
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
	if purgeMode {
		err = executeCompletionPurge(context.Background(), f.n, f.q, ptx.Plan, ptx.PlanSHA256, f.journal, f.proof, false, true)
	} else {
		err = executeCompletionGC(context.Background(), f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, check, false, true)
	}
	if purgeMode && (applied && err != nil || !applied && err == nil) || !purgeMode && err != nil {
		t.Fatal("wrong separate GET recovery result", err)
	}
	if attempts.Load() != 1 {
		t.Fatal("writer-free recovery sent POST")
	}
	if !purgeMode && !applied {
		latest, readErr := f.q.readGCTx(tx.PlanSHA256)
		unknownKey := ""
		for key, state := range tx.Attempts {
			if state == "intent" {
				unknownKey = key
			}
		}
		if readErr != nil || unknownKey == "" || latest.Phase != "partial" || latest.Attempts[unknownKey] != "retained" {
			t.Fatal("GET-only recovery did not retain the exact present source", readErr, latest.Phase)
		}
	}
	f.verifyFinals(t)
	if !applied {
		if !errors.Is(f.q.gcFence(context.Background()), chunkfs.ErrBusy) {
			t.Fatal("unapplied uncertainty lost fence")
		}
		return
	}
	f.reopen(t, true, true)
	if purgeMode {
		err = executeCompletionPurge(context.Background(), f.n, f.q, ptx.Plan, ptx.PlanSHA256, f.journal, f.proof, true, false)
	} else {
		err = executeCompletionGC(context.Background(), f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, check, true, false)
	}
	if err != nil {
		t.Fatal("separate untouched-only resume failed", err)
	}
	if attempts.Load() != int64(tx.Plan.SourceObjects) {
		t.Fatal("uncertain source repeated during resume")
	}
	// The same policy adopts the now-complete recovered job, then handles the
	// other untouched job. Total attempts remains one per original source.
	if purgeMode {
		w := &completionOwnerPurgeWorker{cfg: purgeCfg, proof: f.proof, done: map[string]bool{}}
		if e := w.ready(context.Background(), f.n, f.q); e != nil {
			t.Fatal(e)
		}
	} else if owned {
		w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
		if e := w.ready(context.Background(), f.n, f.q); e != nil {
			t.Fatal(e)
		}
	} else {
		runConsumerOnce(t, f, cfg)
	}
	if attempts.Load() != 5 {
		t.Fatal("consumer re-adoption repeated a source")
	}
	f.verifyFinals(t)
	t.Log("OWNED_WORKER_SIGKILL_SEPARATE_GET_RECOVERY_UNTOUCHED_RESUME_ADOPTION_PASS")
}
