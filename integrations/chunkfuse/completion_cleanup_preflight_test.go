//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
)

type cleanupPausedProof struct {
	*chunkfs.NetworkStore
	entered, release chan struct{}
	once             sync.Once
	opens            atomic.Int32
}

func (p *cleanupPausedProof) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	p.opens.Add(1)
	paused := false
	p.once.Do(func() { paused = true; close(p.entered) })
	if paused {
		select {
		case <-p.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return p.NetworkStore.OpenFinal(ctx, key)
}

func waitCleanupPreflight(t *testing.T, p *cleanupPausedProof, done <-chan error) {
	t.Helper()
	select {
	case <-p.entered:
	case err := <-done:
		t.Fatal("review ended before independent GET", err)
	case <-time.After(5 * time.Second):
		t.Fatal("review did not reach independent GET")
	}
}

// Writes and producer callbacks must complete while the very same owner's
// independent final GET is paused. The stale observation must not authorize
// a tx, freeze the mount, or permanently stop subsequent cleanup.
func TestCompletionCleanupPreflightUnrelatedProgressAndDeferredRetry(t *testing.T) {
	for _, change := range []string{"write-sync", "new-file", "producer", "kernel-write-sync"} {
		t.Run(change, func(t *testing.T) {
			if change == "kernel-write-sync" {
				if _, err := os.Stat("/dev/fuse"); err != nil {
					t.Skip("kernel FUSE unavailable")
				}
			}
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
			cfg := consumerConfig(t, f, false)
			other, err := f.n.create(nsRoot, "active.bin", "file")
			if err != nil {
				t.Fatal(err)
			}
			if change == "kernel-write-sync" {
				if err = os.MkdirAll(f.mnt, 0700); err != nil {
					t.Fatal(err)
				}
				server, e := fs.Mount(f.mnt, &treeDir{ns: f.n, id: nsRoot}, &fs.Options{})
				if e != nil {
					t.Fatal(e)
				}
				t.Cleanup(func() {
					if e := server.Unmount(); e != nil {
						t.Error(e)
					}
					server.Wait()
				})
			}
			p := &cleanupPausedProof{NetworkStore: f.proof, entered: make(chan struct{}), release: make(chan struct{})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			w := &completionCleanupWorker{cfg: cfg, proof: p, done: map[string]bool{}}
			done := make(chan error, 1)
			go func() { done <- w.ready(ctx, f.n, f.q) }()
			waitCleanupPreflight(t, p, done)
			progress := make(chan error, 1)
			go func() {
				switch change {
				case "kernel-write-sync":
					fd, e := os.OpenFile(filepath.Join(f.mnt, "active.bin"), os.O_RDWR, 0)
					if e == nil {
						data := bytes.Repeat([]byte{7}, 4096)
						_, e = fd.WriteAt(data, 0)
						if e == nil {
							e = fd.Sync()
						}
						if e == nil {
							got := make([]byte, len(data))
							_, e = fd.ReadAt(got, 0)
							if e == nil && !bytes.Equal(got, data) {
								e = chunkfs.ErrCorrupt
							}
						}
						e = errors.Join(e, fd.Close())
					}
					progress <- e
				case "write-sync":
					_, e := f.n.WriteAt(ctx, other.ID, bytes.Repeat([]byte{7}, 4096), 0)
					if e == nil {
						e = f.n.Sync(ctx, other.ID)
					}
					progress <- e
				case "new-file":
					_, e := f.n.create(nsRoot, "later.bin", "file")
					progress <- e
				case "producer":
					meta := completionMetainfo([]string{"active.bin"}, [][]byte{{7}}, false)
					m, e := parseCompletionTorrent(meta)
					if e == nil {
						e = f.q.register(ctx, meta)
					}
					if e == nil {
						e = f.q.enqueue(ctx, m.InfoHash, f.mnt, false)
					}
					progress <- e
				}
			}()
			select {
			case e := <-progress:
				if e != nil {
					t.Fatal("unrelated operation refused", e)
				}
			case <-time.After(5 * time.Second):
				cancel()
				<-done
				t.Fatal("unrelated operation waited behind proof GET")
			}
			// Completed targets stay sealed while the namespace lock is free.
			if _, e := f.n.WriteAt(ctx, cfg.Policy.Plans[0].Files[0].ID, []byte{0}, 0); !errors.Is(e, errNSSealed) {
				t.Fatal("review lost target seal", e)
			}
			close(p.release)
			if e := <-done; e != nil {
				t.Fatal("changed snapshot was not deferred", e)
			}
			if w.stopped.Load() || w.completed.Load() != 0 || len(w.done) != 0 || f.n.poison || f.cloud.deletes != 0 {
				t.Fatal("preflight change admitted mutation or stopped worker")
			}
			txs, e := filepath.Glob(filepath.Join(f.q.dir, "gc-tx-*.json"))
			intents, _ := filepath.Glob(filepath.Join(f.q.dir, "cleanup-gc-intent-*.json"))
			if e != nil || len(txs) != 0 || len(intents) != 0 || f.q.gcFence(ctx) != nil {
				t.Fatal("stale review left durable intent")
			}
			// Backoff is per job and bounded; postpone all other fixture jobs
			// here to prove the same stale job is not reread every queue tick.
			if r := w.reviews[cfg.Policy.Plans[0].InfoHash]; r.delay != time.Second || !r.after.After(time.Now()) {
				t.Fatal("missing proof backoff")
			}
			for _, plan := range cfg.Policy.Plans[1:] {
				w.reviews[plan.InfoHash] = cleanupReviewRetry{after: time.Now().Add(time.Minute)}
			}
			reads := p.opens.Load()
			if e = w.ready(ctx, f.n, f.q); e != nil || p.opens.Load() != reads {
				t.Fatal("backoff repeated GET proof", e)
			}
			for hash, r := range w.reviews {
				r.after = time.Time{}
				w.reviews[hash] = r
			}
			if e = w.ready(ctx, f.n, f.q); e != nil || w.completed.Load() != 2 || f.cloud.deletes != 5 {
				t.Fatal("next bounded attempt did not use a fresh snapshot", e)
			}
			f.verifyFinals(t)
		})
	}
}

func TestCompletionCleanupPreflightCancelledWithoutIntent(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := consumerConfig(t, f, false)
	p := &cleanupPausedProof{NetworkStore: f.proof, entered: make(chan struct{}), release: make(chan struct{})}
	w := &completionCleanupWorker{cfg: cfg, proof: p, done: map[string]bool{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- w.ready(ctx, f.n, f.q) }()
	waitCleanupPreflight(t, p, done)
	cancel()
	if e := <-done; !errors.Is(e, context.Canceled) {
		t.Fatal("cancel cause lost", e)
	}
	if f.n.poison || f.cloud.deletes != 0 {
		t.Fatal("cancelled proof altered cloud or namespace guard")
	}
	files, _ := filepath.Glob(filepath.Join(f.q.dir, "gc-tx-*.json"))
	if len(files) != 0 {
		t.Fatal("cancelled proof admitted a tx")
	}
	if _, e := f.n.create(nsRoot, "after-cancel.bin", "file"); e != nil {
		t.Fatal(e)
	}
}

func TestCompletionCleanupPreflightReacquireRejectsChangedSnapshot(t *testing.T) {
	n, q, m, proof := completedGCFixture(t, false)
	check := func(context.Context) error { return nil }
	p, err := planCompletionGCOptimistic(context.Background(), n, q, m.InfoHash, proof, check)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = n.create(nsRoot, "after-proof.bin", "file"); err != nil {
		t.Fatal(err)
	}
	n.ioMu.Lock()
	err = validateCompletionGCObservationAdmitted(context.Background(), n, q, p, check, q.gcFence)
	n.ioMu.Unlock()
	if !errors.Is(err, errCleanupReviewChanged) || !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("reacquired snapshot silently rebased", err)
	}
	files, _ := os.ReadDir(q.dir)
	for _, f := range files {
		if f.Name() == "gc-active.json" {
			t.Fatal("validation created a fence")
		}
	}
}

func TestCompletionCleanupPreflightProducerRacesAdmission(t *testing.T) {
	n, q, m, proof := completedGCFixture(t, false)
	ctx := context.Background()
	p, err := planCompletionGCOptimistic(ctx, n, q, m.InfoHash, proof, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	sha, err := gcPlanSHA(p)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(q.dir, "binding.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Producers have a separate flock and may race even after ioMu is taken.
	if err = q.register(ctx, completionMetainfo([]string{"future.bin"}, [][]byte{{7}}, false)); err != nil {
		t.Fatal(err)
	}
	if _, err = q.beginGCTx(ctx, p, sha); !errors.Is(err, errCleanupReviewChanged) {
		t.Fatal("producer race was not deferred", err)
	}
	after, err := os.ReadFile(filepath.Join(q.dir, "binding.json"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("stale admission upgraded the queue binding", err)
	}
	if files, err := filepath.Glob(filepath.Join(q.dir, "gc-tx-*.json")); err != nil || len(files) != 0 || q.gcFence(ctx) != nil {
		t.Fatal("stale admission persisted a tx/fence", err)
	}
}
