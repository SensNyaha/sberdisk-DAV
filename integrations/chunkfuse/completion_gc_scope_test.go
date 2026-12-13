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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
)

func scopedConsumerConfig(t *testing.T, f *purgeFixture) completionCleanupConfig {
	t.Helper()
	c := consumerConfig(t, f, false)
	c.Policy.Version, c.Policy.Mode = 2, "exact-owned-soft-delete-scoped"
	if !c.Policy.valid() {
		t.Fatal("scoped exact-ID policy invalid")
	}
	raw, err := cleanupPolicyBytes(c.Policy)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(raw)
	c.SHA256 = hex.EncodeToString(h[:])
	return c
}

func singleScopedTx(t *testing.T, q *completionQueue) completionGCTx {
	t.Helper()
	var tx completionGCTx
	if err := q.locked(context.Background(), func() error {
		txs, err := q.gcReceiptsLocked()
		if err != nil || len(txs) != 1 {
			return errNSInvalid
		}
		tx = txs[0]
		if tx.Version != 2 || tx.Scoped == nil {
			return errNSInvalid
		}
		return nil
	}); err != nil {
		t.Fatal("scoped actual-owner transaction missing", err)
	}
	return tx
}

func TestCompletionGCScopedHeldDeleteAllowsKernelAndProducerProgress(t *testing.T) {
	for _, kernel := range []bool{false, true} {
		t.Run(map[bool]string{false: "namespace", true: "kernel"}[kernel], func(t *testing.T) {
			if kernel {
				if _, e := os.Stat("/dev/fuse"); e != nil {
					t.Skip("kernel FUSE unavailable")
				}
			}
			held, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			defer once.Do(func() { close(release) })
			var calls atomic.Int64
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true, interceptDelete: func(w http.ResponseWriter, r *http.Request, cloud *v96Cloud) bool {
				if calls.Add(1) != 1 {
					return false
				}
				receipt := httptest.NewRecorder()
				cloud.ServeHTTP(receipt, r)
				close(held)
				select {
				case <-release:
				case <-r.Context().Done():
					return true
				}
				for key, values := range receipt.Header() {
					w.Header()[key] = values
				}
				w.WriteHeader(receipt.Code)
				_, _ = w.Write(receipt.Body.Bytes())
				return true
			}})
			cfg := scopedConsumerConfig(t, f)
			if kernel {
				if e := os.MkdirAll(f.mnt, 0700); e != nil {
					t.Fatal(e)
				}
				server, e := fs.Mount(f.mnt, &treeDir{ns: f.n, id: nsRoot}, &fs.Options{})
				if e != nil {
					t.Fatal(e)
				}
				defer func() {
					if e := server.Unmount(); e != nil {
						t.Error(e)
					}
					server.Wait()
				}()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			done := make(chan error, 1)
			go func() { done <- w.ready(ctx, f.n, f.q) }()
			select {
			case <-held:
			case e := <-done:
				t.Fatal("worker ended before held POST", e)
			case <-ctx.Done():
				t.Fatal("held POST not reached")
			}
			tx := singleScopedTx(t, f.q)
			if len(tx.Attempts) != 1 || tx.Phase != "executing" {
				t.Fatal("POST lacks durable intent")
			}
			data := bytes.Repeat([]byte{17}, 4096)
			progress := make(chan error, 1)
			go func() {
				var e error
				if kernel {
					fd, err := os.OpenFile(filepath.Join(f.mnt, "active.bin"), os.O_CREATE|os.O_RDWR, 0600)
					e = err
					if e == nil {
						_, e = fd.Write(data)
						if e == nil {
							e = fd.Sync()
						}
						e = errors.Join(e, fd.Close())
					}
					if e == nil {
						e = os.Rename(filepath.Join(f.mnt, "active.bin"), filepath.Join(f.mnt, "renamed.bin"))
					}
				} else {
					var item entryMeta
					item, e = f.n.create(nsRoot, "active.bin", "file")
					if e == nil {
						_, e = f.n.WriteAt(ctx, item.ID, data, 0)
					}
					if e == nil {
						e = f.n.Sync(ctx, item.ID)
					}
					if e == nil {
						e = f.n.rename(nsRoot, "active.bin", nsRoot, "renamed.bin", false)
					}
				}
				if e == nil {
					e = f.q.register(ctx, completionMetainfo([]string{"renamed.bin"}, [][]byte{data}, false))
				}
				m, _ := parseCompletionTorrent(completionMetainfo([]string{"renamed.bin"}, [][]byte{data}, false))
				if e == nil {
					e = f.q.enqueue(ctx, m.InfoHash, f.mnt, false)
				}
				progress <- e
			}()
			select {
			case e := <-progress:
				if e != nil {
					t.Fatal("unrelated IO/callback refused", e)
				}
			case <-time.After(5 * time.Second):
				cancel()
				<-done
				t.Fatal("unrelated progress retained global admission")
			}
			selected := tx.Plan.Files[0]
			if _, e := f.n.WriteAt(ctx, selected.ID, []byte{0}, 0); !errors.Is(e, errNSSealed) {
				t.Fatal("target write seal lost", e)
			}
			if e := f.n.rename(nsRoot, selected.File, nsRoot, "replacement.bin", false); !errors.Is(e, errNSSealed) {
				t.Fatal("target rename seal lost", e)
			}
			if e := f.n.unlink(nsRoot, selected.File, false); !errors.Is(e, errNSSealed) {
				t.Fatal("target unlink seal lost", e)
			}
			if e := f.q.register(ctx, completionMetainfo([]string{selected.File}, [][]byte{{99}}, false)); !errors.Is(e, chunkfs.ErrBusy) {
				t.Fatal("overlapping producer admitted", e)
			}
			if e := f.q.enqueue(ctx, tx.Plan.InfoHash, f.mnt, false); !errors.Is(e, chunkfs.ErrBusy) {
				t.Fatal("protected duplicate callback changed job", e)
			}
			if e := f.q.gcFence(ctx); !errors.Is(e, chunkfs.ErrBusy) {
				t.Fatal("manual GC/purge global exclusion lost", e)
			}
			once.Do(func() { close(release) })
			if e := <-done; e != nil {
				logCleanupFailure(e)
				logProviderFailure(e)
				t.Fatal("scoped cleanup failed after unrelated progress", e)
			}
			if f.cloud.deletes != 5 || f.n.poison || w.completed.Load() != 2 {
				t.Fatal("wrong source count/freeze")
			}
			m, _ := parseCompletionTorrent(completionMetainfo([]string{"renamed.bin"}, [][]byte{data}, false))
			if e := f.q.process(ctx, f.n, m.InfoHash); e != nil {
				t.Fatal("new callback could not publish afterward", e)
			}
			f.data["renamed.bin"] = data
			f.verifyFinals(t)
			f.reopen(t, false, true)
			f.verifyFinals(t)
			v, _, e := f.n.completionVolume("renamed.bin")
			if e != nil || len(v.RemoteBlocks()) != 1 {
				t.Fatal("unapproved new source was removed", e)
			}
			// Repeat completed scoped history without a writer after newer seals,
			// jobs, manifests, namespace metadata and queue history changed.
			runConsumerOnce(t, f, cfg)
			if f.cloud.deletes != 5 {
				t.Fatal("completed scoped history replayed POST")
			}
		})
	}
}

func TestCompletionGCScopedUnknownOutcomeKeepsUnrelatedProgressAndRecovery(t *testing.T) {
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
			cfg := scopedConsumerConfig(t, f)
			w := completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if e := w.ready(context.Background(), f.n, f.q); e == nil {
				t.Fatal("uncertain delete disappeared")
			}
			tx := singleScopedTx(t, f.q)
			if f.n.poison || calls.Load() != 1 {
				t.Fatal("scoped uncertainty froze namespace or repeated POST")
			}
			item, e := f.n.create(nsRoot, "after-unknown.bin", "file")
			if e != nil {
				t.Fatal(e)
			}
			data := bytes.Repeat([]byte{23}, 4096)
			if _, e = f.n.WriteAt(context.Background(), item.ID, data, 0); e != nil {
				t.Fatal(e)
			}
			if e = f.n.Sync(context.Background(), item.ID); e != nil {
				t.Fatal(e)
			}
			if e = f.q.register(context.Background(), completionMetainfo([]string{"after-unknown.bin"}, [][]byte{data}, false)); e != nil {
				t.Fatal(e)
			}
			f.reopen(t, false, true)
			check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
			e = executeCompletionGC(context.Background(), f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, check, false, true)
			if e != nil {
				t.Fatal("wrong writer-free recovery outcome", e)
			}
			if calls.Load() != 1 {
				t.Fatal("GET-only recovery repeated POST")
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
				w = completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
				if e = w.resumeStartup(context.Background(), f.n, f.q); e != nil {
					t.Fatal("exact-policy recovered startup", e)
				}
				if e = w.ready(context.Background(), f.n, f.q); e != nil || calls.Load() != 5 {
					t.Fatal("untouched source resume/adoption", e)
				}
			}
			f.verifyFinals(t)
			v, _, e := f.n.completionVolume("after-unknown.bin")
			if e != nil {
				t.Fatal(e)
			}
			got := make([]byte, len(data))
			if _, e = v.ReadAt(context.Background(), got, 0); e != nil || !bytes.Equal(got, data) {
				t.Fatal("unrelated durable bytes lost", e)
			}
		})
	}
}

func TestCompletionGCScopedOldProducerAndMissingFenceRefuse(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := scopedConsumerConfig(t, f)
	w := completionCleanupWorker{cfg: cfg, proof: cleanupBeforeProofFailure{f.proof, f.q.dir}, done: map[string]bool{}}
	if e := w.ready(context.Background(), f.n, f.q); e == nil {
		t.Fatal("expected retained pre-dispatch proof failure")
	}
	tx := singleScopedTx(t, f.q)
	raw := completionMetainfo([]string{"different.bin"}, [][]byte{{7}}, false)
	old := os.Getenv("SBERDISK_PRE_SCOPED_CLI")
	if old != "" {
		probe, e := exec.Command(old, "-h").CombinedOutput()
		if e != nil || !bytes.Contains(probe, []byte("completion-cleanup-policy")) {
			t.Fatal("pre-scoped CLI unavailable or wrong build", e)
		}
		file := filepath.Join(t.TempDir(), "original.torrent")
		if e := os.WriteFile(file, raw, 0600); e != nil {
			t.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if e := exec.CommandContext(ctx, old, "-action", "register-completion", "-completion-queue", f.q.dir, "-completion-torrent", file).Run(); e == nil {
			t.Fatal("old strict producer admitted scoped transaction")
		}
	}
	if e := f.q.register(context.Background(), completionMetainfo([]string{tx.Plan.Files[0].File + ".suffix"}, [][]byte{{8}}, false)); e != nil {
		t.Fatal("adjacent filename was treated as a protected ancestor", e)
	}
	if e := f.q.locked(context.Background(), func() error {
		return f.q.checkGCProducerFenceLocked(completionTorrent{Files: []completionFile{{File: tx.Plan.Files[0].File + "/nested.bin", Size: 1}}})
	}); !errors.Is(e, chunkfs.ErrBusy) {
		t.Fatal("protected descendant admitted", e)
	}
	if e := os.Remove(filepath.Join(f.q.dir, "gc-active.json")); e != nil {
		t.Fatal(e)
	}
	if e := f.q.register(context.Background(), raw); e == nil {
		t.Fatal("missing scoped fence admitted producer")
	}
	if len(tx.Attempts) != 0 || f.cloud.deletes != 0 {
		t.Fatal("proof failure sent deletion")
	}
	// Unsupported policy mode/version combinations cannot upgrade old scopes.
	for _, p := range []completionCleanupPolicy{{Version: 1, Mode: cfg.Policy.Mode, Plans: cfg.Policy.Plans}, {Version: 2, Mode: "exact-owned-soft-delete", Plans: cfg.Policy.Plans}} {
		if p.valid() {
			t.Fatal("ambiguous scoped policy accepted")
		}
	}
	var b completionBinding
	if completionRead(filepath.Join(f.q.dir, "binding.json"), &b) != nil || b.GCProtocol != 2 {
		t.Fatal("scoped compatibility gate not persisted")
	}
}

func TestCompletionGCScopedCapabilityHistoryNeverDowngrades(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := scopedConsumerConfig(t, f)
	runConsumerOnce(t, f, cfg)
	// A later ordinary, separately requested legacy GC remains globally
	// fenced; it must preserve the namespace's already upgraded protocol.
	f.addJob(t, "legacy-after-scope.bin", bytes.Repeat([]byte{31}, 2001))
	var binding completionBinding
	if e := f.q.locked(context.Background(), func() error {
		if e := completionRead(filepath.Join(f.q.dir, "binding.json"), &binding); e != nil {
			return e
		}
		if binding.GCProtocol != 2 {
			return errNSInvalid
		}
		binding.PurgeProtocol = 1
		return f.q.save("binding.json", binding, false)
	}); e != nil {
		t.Fatal("legacy GC downgraded scoped ownership", e)
	}
	f.reopen(t, false, true)
	runConsumerOnce(t, f, cfg)
	if f.cloud.deletes != 6 {
		t.Fatal("completed scoped review replayed after capability upgrade")
	}
	f.verifyFinals(t)
}
