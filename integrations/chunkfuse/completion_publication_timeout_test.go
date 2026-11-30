//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"example.com/go-sberdisk/pkg/chunkfs"
)

type completionPublicationTimeoutStore struct {
	chunkfs.OfflineStore
	readFailure error
	uploadFails bool
	uploads     int
}

func (s *completionPublicationTimeoutStore) Get(ctx context.Context, key string) ([]byte, error) {
	if s.readFailure != nil {
		return nil, s.readFailure
	}
	return s.OfflineStore.Get(ctx, key)
}

func (s *completionPublicationTimeoutStore) PutPublishedOnce(ctx context.Context, p chunkfs.Publication, r io.Reader) error {
	s.uploads++
	if s.uploadFails {
		return chunkfs.ErrSignedBlockReadTimeout
	}
	return s.OfflineStore.PutPublishedOnce(ctx, p, r)
}

func TestCompletionPublicationSignedSourceTimeout(t *testing.T) {
	const block = 4096
	for _, mode := range []string{"recover", "exhaust", "uncertain_upload", "spent_budget"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			root := t.TempDir()
			state, queue, mountpoint := filepath.Join(root, "state"), filepath.Join(root, "queue"), filepath.Join(root, "mount")
			if err := os.Mkdir(queue, 0700); err != nil {
				t.Fatal(err)
			}
			store := &completionPublicationTimeoutStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}}
			ledger, err := chunkfs.NewTransferBudget(store, filepath.Join(root, "ledger"), "publication-timeout", 64*block, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			open := func() (*namespace, *completionQueue) {
				t.Helper()
				n, err := openNamespaceWithLayout(state, store.OfflineStore, block, 2*block, 2*block, block, namespaceMount, queue)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(n.close)
				q, err := openCompletionQueue(queue)
				if err != nil {
					t.Fatal(err)
				}
				if err = q.prepare(ctx, n, mountpoint); err != nil {
					t.Fatal(err)
				}
				return n, q
			}
			n, q := open()
			file, err := n.create(nsRoot, "ordinary.bin", "file")
			if err != nil {
				t.Fatal(err)
			}
			payload := bytes.Repeat([]byte{67}, block)
			if count, err := n.WriteAt(ctx, file.ID, payload, 0); err != nil || count != len(payload) {
				t.Fatal("stage", count, err)
			}
			if err := n.Sync(ctx, file.ID); err != nil {
				t.Fatal(err)
			}
			meta := completionMetainfo([]string{file.Name}, [][]byte{payload}, false)
			torrent, err := parseCompletionTorrent(meta)
			if err != nil {
				t.Fatal(err)
			}
			hash := torrent.InfoHash
			if err := q.register(ctx, meta); err != nil {
				t.Fatal(err)
			}
			if err := q.enqueue(ctx, hash, "", false); err != nil {
				t.Fatal(err)
			}
			var complete bool
			if err := q.processTracked(ctx, n, hash, &complete, true); err != nil || complete {
				t.Fatal("verify seal", err)
			}
			sealed, err := q.readJob(hash)
			if err != nil || sealed.State != "verified" || sealed.Attempts != 0 {
				t.Fatal("initial sealed job", sealed.State, sealed.Attempts, err)
			}
			reopenWithoutCache := func() {
				t.Helper()
				n.close()
				n, q = open()
				if err := n.volume(file.ID).Close(); err != nil {
					t.Fatal(err)
				}
				v, err := chunkfs.Open(chunkfs.Options{
					Dir: n.volumePath(file.ID), Store: ledger, BlockBytes: block, MaxStageBytes: 2 * block, MaxSizeBytes: block,
				})
				if err != nil {
					t.Fatal(err)
				}
				n.volumes[file.ID] = v
			}
			reopenWithoutCache()
			store.readFailure = chunkfs.ErrSignedBlockReadTimeout
			switch mode {
			case "uncertain_upload":
				store.readFailure, store.uploadFails = nil, true
			case "spent_budget":
				store.readFailure = errors.Join(chunkfs.ErrSignedBlockReadTimeout, chunkfs.ErrBudget)
			}
			for pass := 1; ; pass++ {
				before := ledger.Stats()
				err := q.processTracked(ctx, n, hash, &complete, true)
				job, readErr := q.readJob(hash)
				if readErr != nil || !reflect.DeepEqual(job.Entries, sealed.Entries) {
					t.Fatal("durable seal changed", readErr)
				}
				final, hasFinal := n.volume(file.ID).FinalState()
				if mode == "uncertain_upload" {
					if !errors.Is(err, chunkfs.ErrPending) || complete || job.State != "blocked" || job.Attempts != 0 || !hasFinal || final.Verified || store.uploads != 1 {
						t.Fatal("unsafe upload retry admission", err, job.State, store.uploads)
					}
					// Polling the mounted worker must leave this exact intent alone.
					if err := q.processTracked(ctx, n, hash, &complete, true); err != nil || store.uploads != 1 {
						t.Fatal("uncertain upload replayed", err, store.uploads)
					}
					break
				}
				if mode == "spent_budget" {
					if !errors.Is(err, chunkfs.ErrBudget) || complete || job.State != "blocked" || job.Attempts != 0 || hasFinal || store.uploads != 0 {
						t.Fatal("budget refusal became retryable", err, job.State)
					}
					break
				}
				if complete || hasFinal || store.uploads != 0 || job.Attempts != pass {
					t.Fatal("source failure changed final state", err, job.State, job.Attempts, store.uploads)
				}
				after := ledger.Stats()
				// Each pass records one target metadata check and two full GET reservations.
				if after.AttemptedOps-before.AttemptedOps != 3 || after.ReservedBytes-before.ReservedBytes != 2*block {
					t.Fatal("signed source retry accounting differs", before, after)
				}
				if pass == completionMaxFailedAttempts {
					if !errors.Is(err, chunkfs.ErrSignedBlockReadTimeout) || job.State != "blocked" {
						t.Fatal("persistent source timeout did not block", err, job.State)
					}
					if err := q.processTracked(ctx, n, hash, &complete, true); err != nil || complete || ledger.Stats() != after {
						t.Fatal("worker repeated an exhausted source retry", err)
					}
					break
				}
				if err != nil || job.State != "verified" || !time.Now().Before(job.NotBefore) {
					t.Fatal("missing durable backoff", err, job.State, job.NotBefore)
				}
				if mode == "recover" {
					reopenWithoutCache()
					reopened, err := q.readJob(hash)
					if err != nil || !reopened.NotBefore.Equal(job.NotBefore) {
						t.Fatal("restart lost the durable backoff", reopened.NotBefore, err)
					}
				}
				backoff := ledger.Stats()
				if err := q.processTracked(ctx, n, hash, &complete, true); err != nil || complete || ledger.Stats() != backoff {
					t.Fatal("worker read during backoff", err)
				}
				// Move the persisted wall-clock deadline past the worker's
				// current time after verifying that it blocks an early poll.
				elapsed := job
				elapsed.NotBefore = job.NotBefore.Add(-24 * time.Hour)
				if err := q.saveJobIfCurrent(ctx, job, elapsed); err != nil {
					t.Fatal("advance fixture past backoff", err)
				}
				if mode == "recover" {
					store.readFailure = nil
					if err := q.processTracked(ctx, n, hash, &complete, true); err != nil || !complete || store.uploads != 1 {
						t.Fatal("publication after restart", err, complete, store.uploads)
					}
					finished, err := q.readJob(hash)
					if err != nil || finished.State != "complete" || finished.Attempts != 1 || !reflect.DeepEqual(finished.Entries, sealed.Entries) {
						t.Fatal("completed job lost its retry history or seal", err)
					}
					published, err := os.ReadFile(filepath.Join(store.Root, "files", file.Name))
					if err != nil || !bytes.Equal(published, payload) {
						t.Fatal("published bytes differ", err)
					}
					break
				}
			}
		})
	}
}

func TestCompletionPublicationTimeoutWithAnotherVerifiedFinal(t *testing.T) {
	ctx := t.Context()
	n, q, meta, payloads, offline := ordinaryCompletionFixture(t)
	for _, file := range meta.Files {
		v, _, err := n.completionVolume(file.File)
		if err != nil {
			t.Fatal(err)
		}
		if err := v.Sync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var complete bool
	if err := q.processTracked(ctx, n, meta.InfoHash, &complete, true); err != nil || complete {
		t.Fatal("verify ordinary batch", err)
	}
	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "verified" || len(job.Entries) < 2 {
		t.Fatal("missing multi-file seal", job.State, err)
	}
	failed, published := job.Entries[0], job.Entries[1]
	if err := n.volume(failed.ID).Close(); err != nil {
		t.Fatal(err)
	}
	store := &completionPublicationTimeoutStore{OfflineStore: offline, readFailure: chunkfs.ErrSignedBlockReadTimeout}
	v, err := chunkfs.Open(chunkfs.Options{Dir: n.volumePath(failed.ID), Store: store, BlockBytes: 4096, MaxStageBytes: 8192})
	if err != nil {
		t.Fatal(err)
	}
	n.volumes[failed.ID] = v
	err = q.processTracked(ctx, n, meta.InfoHash, &complete, true)
	if !errors.Is(err, chunkfs.ErrSignedBlockReadTimeout) || errors.Is(err, errFinalBatchSourceTimeout) || complete {
		t.Fatal("partial batch became retryable", err)
	}
	blocked, err := q.readJob(meta.InfoHash)
	if err != nil || blocked.State != "blocked" || blocked.Attempts != 0 || store.uploads != 0 {
		t.Fatal("partial batch did not retain the seal", blocked.State, blocked.Attempts, err)
	}
	ready, found := n.volume(published.ID).FinalState()
	if !found || !ready.Verified || ready.SHA256 != published.SHA256 {
		t.Fatal("successful sibling final was lost")
	}
	if err := q.processTracked(ctx, n, meta.InfoHash, &complete, true); err != nil || complete || store.uploads != 0 {
		t.Fatal("blocked batch resumed without review", err)
	}
	got, err := os.ReadFile(filepath.Join(offline.Root, ready.Key))
	if err != nil || !bytes.Equal(got, payloads[1]) {
		t.Fatal("successful sibling bytes changed", err)
	}
}
