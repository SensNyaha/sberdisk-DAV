//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"example.com/go-sberdisk/pkg/chunkfs"
)

func ownerPurgeConfig(t *testing.T, f *purgeFixture, gc completionCleanupConfig) completionOwnerPurgeConfig {
	t.Helper()
	p := completionOwnerPurgePolicy{Version: 1, Mode: "owned-scoped-purge", GCPolicySHA256: gc.SHA256, Owned: *gc.Policy.Owned}
	b, e := ownerPurgePolicyBytes(p)
	if e != nil || !p.valid() {
		t.Fatal(e)
	}
	h := sha256.Sum256(b)
	return completionOwnerPurgeConfig{Policy: p, SHA256: hex.EncodeToString(h[:]), Journal: f.journal}
}
func ownerPurgeFixture(t *testing.T) (*purgeFixture, completionOwnerPurgeConfig) {
	t.Helper()
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	gc := ownedConsumerConfig(t, f)
	w := &completionCleanupWorker{cfg: gc, proof: f.proof, done: map[string]bool{}}
	if e := w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	return f, ownerPurgeConfig(t, f, gc)
}
func singleOwnerPurgeTx(t *testing.T, q *completionQueue) completionPurgeTx {
	t.Helper()
	var tx completionPurgeTx
	if e := q.locked(context.Background(), func() error {
		all, e := q.purgeReceiptsLocked()
		if e != nil {
			return e
		}
		if len(all) != 1 {
			return errNSInvalid
		}
		tx = all[0]
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	return tx
}

func TestOwnerPurgeAutomaticOwnedOnlyAndDurableRepeat(t *testing.T) {
	f, cfg := ownerPurgeFixture(t)
	w := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	if f.posts.Load() != 5 || f.cloud.purges != 5 || w.completed.Load() != 2 || f.q.gcFence(context.Background()) != nil {
		t.Fatal("automatic purge counts/fences")
	}
	before, _ := os.ReadFile(filepath.Join(f.q.dir, ownerPurgeLedgerName))
	f.reopen(t, false, true)
	w = &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.ready(context.Background(), f.n, f.q); e != nil || f.posts.Load() != 5 || w.completed.Load() != 2 {
		t.Fatal("nil-writer repeat replayed purge", e)
	}
	after, _ := os.ReadFile(filepath.Join(f.q.dir, ownerPurgeLedgerName))
	if !bytes.Equal(before, after) {
		t.Fatal("restart reset reservations")
	}
	f.verifyFinals(t)
	if _, ok := f.cloud.trash[900001]; !ok {
		t.Fatal("foreign trash removed")
	}
}

func TestOwnerPurgeDoesNotSelectLegacyGCOrForeignTrash(t *testing.T) {
	f := newPurgeFixture(t)
	f.addJobWithGC(t, "future-owned.bin", []byte("owned future torrent"), false)
	gc := ownedConsumerConfig(t, f)
	wgc := &completionCleanupWorker{cfg: gc, proof: f.proof, done: map[string]bool{}}
	if e := wgc.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	w := &completionOwnerPurgeWorker{cfg: ownerPurgeConfig(t, f, gc), proof: f.proof, done: map[string]bool{}}
	if e := w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	if f.cloud.deletes != 6 || f.posts.Load() != 1 || f.cloud.purges != 1 || w.completed.Load() != 1 || len(f.cloud.trash) != 6 {
		t.Fatal("purge escaped dynamic GC authority")
	}
	f.verifyFinals(t)
}

func TestOwnerPurgeUnknownOutcomeDisjointProgressAndGetRecovery(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "unapplied", true: "applied"}[applied], func(t *testing.T) {
			f, cfg := ownerPurgeFixture(t)
			f.failAt = 1
			f.apply = applied
			w := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if e := w.ready(context.Background(), f.n, f.q); e == nil || !w.stopped.Load() || f.posts.Load() != 1 || f.n.poison {
				t.Fatal("unknown outcome lost/replayed", e)
			}
			tx := singleOwnerPurgeTx(t, f.q)
			if tx.Scoped == nil || tx.Scoped.PolicySHA256 != cfg.SHA256 || len(tx.Attempts) != 1 {
				t.Fatal("source POST lacks scoped authority")
			}
			item, e := f.n.create(nsRoot, "after-purge-admission.bin", "file")
			if e != nil {
				t.Fatal(e)
			}
			data := bytes.Repeat([]byte{31}, 4096)
			if _, e = f.n.WriteAt(context.Background(), item.ID, data, 0); e != nil {
				t.Fatal(e)
			}
			if e = f.n.Sync(context.Background(), item.ID); e != nil {
				t.Fatal(e)
			}
			if e = f.q.register(context.Background(), completionMetainfo([]string{"after-purge-admission.bin"}, [][]byte{data}, false)); e != nil {
				t.Fatal("disjoint producer frozen", e)
			}
			if e = f.q.locked(context.Background(), func() error {
				return f.q.checkGCProducerFenceLocked(completionTorrent{Files: []completionFile{{File: tx.Plan.Contexts[0].Files[0].File + "/nested", Size: 1}}})
			}); !errors.Is(e, chunkfs.ErrBusy) {
				t.Fatal("selected route admitted", e)
			}
			w = &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if e = w.ready(context.Background(), f.n, f.q); e == nil || f.posts.Load() != 1 {
				t.Fatal("new owner replayed unknown POST", e)
			}
			f.reopen(t, false, true)
			e = executeCompletionPurge(context.Background(), f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, false, true)
			if applied && e != nil || !applied && e == nil || f.posts.Load() != 1 {
				t.Fatal("wrong GET-only recovery/no replay", e)
			}
			if applied {
				f.reopen(t, true, true)
				cfg.ResumeRecovered = true
				w = &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
				if e = w.prepare(context.Background(), f.n, f.q); e != nil {
					t.Fatal(e)
				}
				if e = w.resumeStartup(context.Background(), f.n, f.q); e != nil {
					t.Fatal("untouched startup resume", e)
				}
				if e = w.ready(context.Background(), f.n, f.q); e != nil || f.posts.Load() != 5 {
					t.Fatal("wrong resumed attempt count", e)
				}
			}
			f.verifyFinals(t)
		})
	}
}

func TestOwnerPurgeRefusesLostChangedOrCorruptPolicy(t *testing.T) {
	for _, kind := range []string{"missing-ledger", "corrupt-ledger", "wrong-policy", "lost-origin", "lost-reservation"} {
		t.Run(kind, func(t *testing.T) {
			f, cfg := ownerPurgeFixture(t)
			w := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if kind == "lost-reservation" {
				if e := w.ready(context.Background(), f.n, f.q); e != nil {
					t.Fatal(e)
				}
			} else {
				if e := w.prepare(context.Background(), f.n, f.q); e != nil {
					t.Fatal(e)
				}
			}
			switch kind {
			case "missing-ledger":
				if e := os.Remove(filepath.Join(f.q.dir, ownerPurgeLedgerName)); e != nil {
					t.Fatal(e)
				}
			case "corrupt-ledger":
				if e := os.WriteFile(filepath.Join(f.q.dir, ownerPurgeLedgerName), []byte(`{`), 0600); e != nil {
					t.Fatal(e)
				}
			case "wrong-policy":
				cfg.Policy.Owned.MaxSourceBytes++
				b, _ := ownerPurgePolicyBytes(cfg.Policy)
				h := sha256.Sum256(b)
				cfg.SHA256 = hex.EncodeToString(h[:])
			case "lost-origin":
				files, e := filepath.Glob(filepath.Join(f.journal, "*.upload-owned"))
				if e != nil {
					t.Fatal(e)
				}
				for _, file := range files {
					if e = os.Remove(file); e != nil {
						t.Fatal(e)
					}
				}
			case "lost-reservation":
				l, e := f.q.readOwnerPurgeLedgerLocked()
				if e != nil {
					t.Fatal(e)
				}
				l.Admissions = l.Admissions[:1]
				if e = f.q.save(ownerPurgeLedgerName, l, false); e != nil {
					t.Fatal(e)
				}
			}
			before := f.posts.Load()
			w = &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if e := w.ready(context.Background(), f.n, f.q); e == nil || f.posts.Load() != before {
				t.Fatal("lost authority dispatched", e)
			}
		})
	}
}

func TestOwnerPurgeStockFutureEndToEnd(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	gc := ownedConsumerConfig(t, f)
	gc.Policy.Owned.MaxJobs = 1
	gc.Policy.Owned.MaxSourceObjects = 1
	gc.Policy.Owned.MaxSourceBytes = 4096
	gc = rehashOwnedConfig(t, gc)
	cfg := ownerPurgeConfig(t, f, gc)
	preserve := consumerConfig(t, f, false).Policy.Plans
	ownedStockFutureLifecycle(t, scopedProgressFixture{f.n, f.q, f.budget, f.proof, f.client, gc, filepath.Dir(f.state), f.mnt, 4096, false}, preserve, &cfg)
	if f.cloud.deletes != 1 || f.posts.Load() != 1 || f.cloud.purges != 1 {
		t.Fatal("future torrent lifecycle counts")
	}
}

func TestOwnerPurgeLifetimeLimitsNeverReset(t *testing.T) {
	for _, denyAll := range []bool{false, true} {
		t.Run(map[bool]string{false: "one-job", true: "source-cap"}[denyAll], func(t *testing.T) {
			f, cfg := ownerPurgeFixture(t)
			cfg.Policy.Owned.MaxJobs = 1
			if denyAll {
				cfg.Policy.Owned.MaxSourceObjects = 1
				cfg.Policy.Owned.MaxSourceBytes = 4096
			}
			b, _ := ownerPurgePolicyBytes(cfg.Policy)
			h := sha256.Sum256(b)
			cfg.SHA256 = hex.EncodeToString(h[:])
			w := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			before := f.budget.Stats().ReservedBytes
			if e := w.ready(context.Background(), f.n, f.q); e != nil {
				t.Fatal(e)
			}
			posts := f.posts.Load()
			if denyAll && (posts != 0 || f.budget.Stats().ReservedBytes != before) || !denyAll && (posts < 2 || posts > 3) {
				t.Fatal("incorrect admission cap")
			}
			f.reopen(t, true, true)
			w = &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if e := w.ready(context.Background(), f.n, f.q); e != nil || f.posts.Load() != posts {
				t.Fatal("restart reset purge allowance", e)
			}
		})
	}
}

func TestOwnerPurgeOldProducerCapabilityAndCrashUpgrade(t *testing.T) {
	old := os.Getenv("SBERDISK_PRE_OWNER_PURGE_CLI")
	if old == "" {
		t.Skip("exact pre-owner-purge immutable CLI required")
	}
	f, cfg := ownerPurgeFixture(t)
	w := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.prepare(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "control.torrent")
	if e := os.WriteFile(file, completionMetainfo([]string{"prepurge-producer.bin"}, [][]byte{{3}}, false), 0600); e != nil {
		t.Fatal(e)
	}
	run := func() error {
		return exec.Command(old, "-action", "register-completion", "-completion-queue", f.q.dir, "-completion-torrent", file).Run()
	}
	if e := run(); e == nil {
		t.Fatal("pre-purge producer ignored capability")
	}
	var b completionBinding
	if e := completionRead(filepath.Join(f.q.dir, "binding.json"), &b); e != nil {
		t.Fatal(e)
	}
	b.PurgeProtocol = 1
	b.OwnedPurgeProtocol = 0
	if e := f.q.save("binding.json", b, false); e != nil {
		t.Fatal(e)
	}
	if e := run(); e != nil {
		t.Fatal("supported-format positive control failed", e)
	}
	if e := f.q.bind(context.Background(), b); e != nil {
		t.Fatal("durable ledger capability recovery", e)
	}
	if e := run(); e == nil {
		t.Fatal("pre-purge producer admitted after capability recovery")
	}
}

func TestOwnerPurgeLiveRoleRequiresIndependentAuthority(t *testing.T) {
	c := testLiveConfig(t)
	c.OwnerPurge = true
	c.ApproveWrites = true
	c.ApproveDeletes = true
	c.ApprovePurge = true
	if e := validateLiveConfig(c); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"policy", "purge", "cleanup", "write", "readonly", "action"} {
		t.Run(kind, func(t *testing.T) {
			x := c
			switch kind {
			case "policy":
				x.OwnerPurge = false
			case "purge":
				x.ApprovePurge = false
			case "cleanup":
				x.ApproveDeletes = false
			case "write":
				x.ApproveWrites = false
			case "readonly":
				x.ReadOnly = true
			case "action":
				x.Action = "preflight"
			}
			if e := validateLiveConfig(x); e == nil {
				t.Fatal("owner purge role bypass")
			}
		})
	}
}
