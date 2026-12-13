//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func ownedConsumerConfig(t *testing.T, f *purgeFixture) completionCleanupConfig {
	t.Helper()
	p := completionCleanupPolicy{Version: 3, Mode: "owned-soft-delete-scoped", Owned: &completionCleanupOwnedPolicy{State: f.state, Queue: f.q.dir, Scope: f.root, QueueID: f.n.completionQueueID, MaxJobs: 2, MaxSourceObjects: 5, MaxSourceBytes: 20480}}
	return rehashOwnedConfig(t, completionCleanupConfig{Policy: p, Journal: f.journal})
}
func rehashOwnedConfig(t *testing.T, c completionCleanupConfig) completionCleanupConfig {
	t.Helper()
	b, e := cleanupPolicyBytes(c.Policy)
	if e != nil || !c.Policy.valid() {
		t.Fatal("invalid test policy", e)
	}
	h := sha256.Sum256(b)
	c.SHA256 = hex.EncodeToString(h[:])
	return c
}
func ownedLedger(t *testing.T, q *completionQueue) ownedCleanupLedger {
	t.Helper()
	var l ownedCleanupLedger
	if e := q.locked(context.Background(), func() error { var e error; l, e = q.readOwnedLedgerLocked(); return e }); e != nil {
		t.Fatal(e)
	}
	return l
}

func TestCompletionCleanupOwnedUnlistedJobsAndRestartLimits(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := ownedConsumerConfig(t, f)
	w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	if f.cloud.deletes != 5 || f.cloud.purges != 0 || w.completed.Load() != 2 {
		t.Fatal("unlisted jobs not cleaned exactly once")
	}
	l := ownedLedger(t, f.q)
	if len(l.Admissions) != 2 {
		t.Fatal("lifetime reservations missing")
	}
	before, _ := os.ReadFile(filepath.Join(f.q.dir, ownedCleanupLedgerName))
	f.reopen(t, true, true)
	w = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.ready(context.Background(), f.n, f.q); e != nil || f.cloud.deletes != 5 {
		t.Fatal("completed restart replayed", e)
	}
	after, _ := os.ReadFile(filepath.Join(f.q.dir, ownedCleanupLedgerName))
	if !bytes.Equal(before, after) {
		t.Fatal("completed repeat rewrote budget")
	}
	f.addJobWithGC(t, "later.bin", []byte("later future torrent"), false)
	for i := 0; i < 2; i++ {
		w = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
		if e := w.ready(context.Background(), f.n, f.q); e != nil || w.stopped.Load() {
			t.Fatal("capacity should defer new cleanup", e)
		}
		if f.cloud.deletes != 5 || len(ownedLedger(t, f.q).Admissions) != 2 {
			t.Fatal("restart reset cumulative limit")
		}
	}
	v, _, e := f.n.completionVolume("later.bin")
	if e != nil {
		t.Fatal(e)
	}
	r, e := v.InspectReferences()
	if e != nil || len(r.References) != 1 {
		t.Fatal("over-budget source removed", e)
	}
	f.verifyFinals(t)
}

func TestCompletionCleanupOwnedMissingLegacyOriginsNotAdopted(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	files, e := filepath.Glob(filepath.Join(f.journal, "*.upload-owned"))
	if e != nil || len(files) != 5 {
		t.Fatal("origin fixture", e)
	}
	for _, file := range files {
		if e = os.Remove(file); e != nil {
			t.Fatal(e)
		}
	}
	w := &completionCleanupWorker{cfg: ownedConsumerConfig(t, f), proof: f.proof, done: map[string]bool{}}
	before := f.budget.Stats().ReservedBytes
	if e = w.ready(context.Background(), f.n, f.q); e != nil || f.cloud.deletes != 0 || w.completed.Load() != 0 || len(ownedLedger(t, f.q).Admissions) != 0 {
		t.Fatal("legacy objects adopted", e)
	}
	if before != f.budget.Stats().ReservedBytes {
		t.Fatal("missing origin consumed payload proof")
	}
	f.verifyFinals(t)
}

func TestCompletionCleanupOwnedRefusesLostOrChangedAuthority(t *testing.T) {
	for _, mode := range []string{"missing-ledger", "corrupt-ledger", "different-policy", "lost-origin", "corrupt-origin", "missing-reservation"} {
		t.Run(mode, func(t *testing.T) {
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
			cfg := ownedConsumerConfig(t, f)
			w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if mode == "missing-reservation" {
				if e := w.ready(context.Background(), f.n, f.q); e != nil {
					t.Fatal(e)
				}
			} else {
				if e := w.prepareOwned(context.Background(), f.n, f.q); e != nil {
					t.Fatal(e)
				}
			}
			switch mode {
			case "missing-ledger":
				if e := os.Remove(filepath.Join(f.q.dir, ownedCleanupLedgerName)); e != nil {
					t.Fatal(e)
				}
			case "corrupt-ledger":
				if e := os.WriteFile(filepath.Join(f.q.dir, ownedCleanupLedgerName), []byte(`{`), 0600); e != nil {
					t.Fatal(e)
				}
			case "different-policy":
				cfg.Policy.Owned.MaxSourceBytes++
				cfg = rehashOwnedConfig(t, cfg)
			case "lost-origin", "corrupt-origin":
				// Reserve a proved plan, so a missing origin is lost evidence,
				// not a historical unowned source eligible to be skipped.
				plans, e := w.ownedCandidates(context.Background(), f.n, f.q)
				if e != nil {
					t.Fatal(e)
				}
				p, e := planCompletionGCOptimistic(context.Background(), f.n, f.q, plans[0].InfoHash, f.proof, func(c context.Context) error { return checkGCReviewJournal(c, f.root, f.journal) })
				if e != nil {
					t.Fatal(e)
				}
				var event string
				if e = f.q.locked(context.Background(), func() error {
					j, e := f.q.readJob(p.InfoHash)
					if e != nil {
						return e
					}
					ev, e := f.q.cleanupEventLocked(j)
					if e != nil {
						return e
					}
					event, e = reviewDigest(ev)
					return e
				}); e != nil {
					t.Fatal(e)
				}
				if e = w.admitOwned(context.Background(), f.n, f.q, p, event); e != nil {
					t.Fatal(e)
				}
				files, e := filepath.Glob(filepath.Join(f.journal, "*.upload-owned"))
				if e != nil {
					t.Fatal(e)
				}
				for _, file := range files {
					if mode == "lost-origin" {
						e = os.Remove(file)
					} else {
						e = os.WriteFile(file, []byte(`{`), 0600)
					}
					if e != nil {
						t.Fatal(e)
					}
				}
			case "missing-reservation":
				l := ownedLedger(t, f.q)
				l.Admissions = l.Admissions[:1]
				if e := f.q.save(ownedCleanupLedgerName, l, false); e != nil {
					t.Fatal(e)
				}
			}
			before := f.cloud.deletes
			w = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if e := w.ready(context.Background(), f.n, f.q); e == nil || !w.stopped.Load() || f.cloud.deletes != before {
				t.Fatal("lost/changed authority accepted", e)
			}
		})
	}
}

func TestCompletionCleanupOwnedUnknownDeleteRecoveryNoReplay(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "unapplied", true: "applied"}[applied], func(t *testing.T) {
			var calls atomic.Int64
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true, interceptDelete: func(w http.ResponseWriter, r *http.Request, c *v96Cloud) bool {
				if calls.Add(1) != 1 {
					return false
				}
				if applied {
					c.ServeHTTP(httptest.NewRecorder(), r)
				}
				w.WriteHeader(503)
				return true
			}})
			cfg := ownedConsumerConfig(t, f)
			w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if e := w.ready(context.Background(), f.n, f.q); e == nil || calls.Load() != 1 || f.n.poison {
				t.Fatal("unknown outcome was retried/froze disjoint producer", e)
			}
			tx := singleScopedTx(t, f.q)
			if tx.OwnedPolicySHA256 != cfg.SHA256 || len(ownedLedger(t, f.q).Admissions) != 1 {
				t.Fatal("authority not durable before POST")
			}
			if _, e := f.n.create(nsRoot, "disjoint-after-unknown.bin", "file"); e != nil {
				t.Fatal(e)
			}
			w = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if e := w.ready(context.Background(), f.n, f.q); e == nil || calls.Load() != 1 {
				t.Fatal("new worker replayed unknown POST", e)
			}
			f.reopen(t, false, true)
			e := executeCompletionGC(context.Background(), f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, func(c context.Context) error { return checkGCReviewJournal(c, f.root, f.journal) }, false, true)
			if e != nil || calls.Load() != 1 {
				t.Fatal("GET-only recovery outcome/replay", e)
			}
			if !applied && !errors.Is(f.q.gcFence(context.Background()), chunkfs.ErrBusy) {
				t.Fatal("unattempted sources lost their durable cleanup fence")
			}
			if !applied {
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
			if applied {
				f.reopen(t, true, true)
				cfg.ResumeRecovered = true
				w = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
				if e = w.resumeStartup(context.Background(), f.n, f.q); e != nil {
					t.Fatal(e)
				}
				if e = w.ready(context.Background(), f.n, f.q); e != nil || calls.Load() != 5 {
					t.Fatal("untouched resume count", e)
				}
			}
			f.verifyFinals(t)
		})
	}
}

func TestCompletionCleanupOwnedPolicyStrictAndMonotonicBinding(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := ownedConsumerConfig(t, f)
	for _, kind := range []string{"jobs", "objects", "bytes", "queue", "scope", "id", "mixed", "version", "mode"} {
		t.Run(kind, func(t *testing.T) {
			p := cfg.Policy
			o := *p.Owned
			p.Owned = &o
			switch kind {
			case "jobs":
				o.MaxJobs = 65
			case "objects":
				o.MaxSourceObjects = 4097
			case "bytes":
				o.MaxSourceBytes = 1_000_000_001
			case "queue":
				o.Queue = "relative"
			case "scope":
				o.Scope = "/unrelated"
			case "id":
				o.QueueID = "bad"
			case "mixed":
				p.Plans = []completionGCPlan{{}}
			case "version":
				p.Version = 2
			case "mode":
				p.Mode = "purge"
			}
			if p.valid() {
				t.Fatal("unsafe policy accepted")
			}
		})
	}
	w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.prepareOwned(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	var b completionBinding
	if e := completionRead(filepath.Join(f.q.dir, "binding.json"), &b); e != nil || b.GCProtocol != 3 {
		t.Fatal("capability absent", e)
	}
	old := b
	b.GCProtocol = 0
	if e := f.q.bind(context.Background(), b); e != nil {
		t.Fatal(e)
	}
	if e := completionRead(filepath.Join(f.q.dir, "binding.json"), &b); e != nil || b != old {
		t.Fatal("binding downgraded", e)
	}
	legacy := strings.ReplaceAll(string(mustReadOwned(t, filepath.Join(f.q.dir, "binding.json"))), `"GCProtocol":3`, `"GCProtocol":2`)
	legacy = strings.ReplaceAll(legacy, `,"OwnedCleanupProtocol":1`, ``)
	if e := os.WriteFile(filepath.Join(f.q.dir, "binding.json"), []byte(legacy), 0600); e != nil {
		t.Fatal(e)
	}
	if e := f.q.bind(context.Background(), b); e != nil {
		t.Fatal("upgrade-crash continuation", e)
	}
	if e := completionRead(filepath.Join(f.q.dir, "binding.json"), &b); e != nil || b.GCProtocol != 3 {
		t.Fatal("durable ledger failed to restore capability", e)
	}
}

func mustReadOwned(t *testing.T, file string) []byte {
	t.Helper()
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestCompletionCleanupOwnedDispatchRechecksAuthority(t *testing.T) {
	for _, mode := range []string{"ledger", "origin"} {
		t.Run(mode, func(t *testing.T) {
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
			p := &scopedAdmissionProof{NetworkStore: f.proof, q: f.q, held: make(chan completionGCTx, 1), release: make(chan struct{})}
			w := &completionCleanupWorker{cfg: ownedConsumerConfig(t, f), proof: p, done: map[string]bool{}}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- w.ready(ctx, f.n, f.q) }()
			select {
			case <-p.held:
			case e := <-done:
				t.Fatal("ended before admitted barrier", e)
			case <-ctx.Done():
				t.Fatal("same worker deadline")
			}
			if mode == "ledger" {
				if e := os.Remove(filepath.Join(f.q.dir, ownedCleanupLedgerName)); e != nil {
					t.Fatal(e)
				}
			} else {
				files, e := filepath.Glob(filepath.Join(f.journal, "*.upload-owned"))
				if e != nil {
					t.Fatal(e)
				}
				for _, file := range files {
					if e = os.Remove(file); e != nil {
						t.Fatal(e)
					}
				}
			}
			close(p.release)
			select {
			case e := <-done:
				if e == nil {
					t.Fatal("dispatch accepted lost authority")
				}
			case <-ctx.Done():
				t.Fatal("same worker terminal unconfirmed")
			}
			if f.cloud.deletes != 0 || len(singleScopedTx(t, f.q).Attempts) != 0 {
				t.Fatal("authority failed after first delete intent")
			}
		})
	}
}

func TestCompletionCleanupOwnedActualOldProducerRefusesCapability(t *testing.T) {
	old := os.Getenv("SBERDISK_PRE_OWNED_CLI")
	if old == "" {
		t.Skip("exact pre-owned immutable CLI required")
	}
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	w := &completionCleanupWorker{cfg: ownedConsumerConfig(t, f), proof: f.proof, done: map[string]bool{}}
	if e := w.prepareOwned(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "original.torrent")
	if e := os.WriteFile(file, completionMetainfo([]string{"old-producer.bin"}, [][]byte{{5}}, false), 0600); e != nil {
		t.Fatal(e)
	}
	run := func() error {
		return exec.Command(old, "-action", "register-completion", "-completion-queue", f.q.dir, "-completion-torrent", file).Run()
	}
	if e := run(); e == nil {
		t.Fatal("old producer ignored protocol3")
	}
	var b completionBinding
	if e := completionRead(filepath.Join(f.q.dir, "binding.json"), &b); e != nil {
		t.Fatal(e)
	}
	b.GCProtocol = 2
	b.OwnedCleanupProtocol = 0
	if e := f.q.save("binding.json", b, false); e != nil {
		t.Fatal(e)
	}
	if e := run(); e != nil {
		t.Fatal("old producer control on supported protocol2 failed", e)
	}
	if e := f.q.bind(context.Background(), b); e != nil {
		t.Fatal("same ledger capability repair", e)
	}
	if e := run(); e == nil {
		t.Fatal("old producer admitted after restored protocol3")
	}
}
