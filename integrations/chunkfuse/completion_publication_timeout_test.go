//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type completionPublicationTimeoutStore struct {
	chunkfs.OfflineStore
	readFailure error
	uploadFails bool
	uploadError error
	uploads     int
}

func TestCompletionNetworkAdmissionBusyRetriesWithoutBlockingJob(t *testing.T) {
	ctx := t.Context()
	base := t.TempDir()
	queueDir := filepath.Join(base, "queue")
	if err := os.Mkdir(queueDir, 0700); err != nil {
		t.Fatal(err)
	}
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	policy := networkPolicy{MaxRequests: 1, BytesPerSecond: 64 << 20}
	state := filepath.Join(base, "state")
	n, err := openNamespaceWithLayout(state, store, 4096, 8192, 32768, 0, namespaceMount, queueDir, policy)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutOnce(ctx, "final/hold.bin", []byte("hold-open-request-permit")); err != nil {
		t.Fatal("create local permit fixture", err)
	}
	defer func() { n.close() }()
	q, err := openCompletionQueue(queueDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.prepare(ctx, n, filepath.Join(base, "mnt")); err != nil {
		t.Fatal(err)
	}
	file, err := n.create(nsRoot, "one.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x5a}, 19003)
	if count, err := n.WriteAt(ctx, file.ID, payload, 0); err != nil || count != len(payload) {
		t.Fatal("stage source", count, err)
	}
	if err := n.Sync(ctx, file.ID); err != nil {
		t.Fatal("sync source", err)
	}
	raw := completionMetainfo([]string{file.Name}, [][]byte{payload}, false)
	meta, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.register(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if err := q.enqueue(ctx, meta.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if err := q.processTracked(ctx, n, meta.InfoHash, nil, true); err != nil && !errors.Is(err, errCompletionStagingProgress) {
			t.Fatal("prepare completion", err)
		}
		job, err := q.readJob(meta.InfoHash)
		if err != nil {
			t.Fatal(err)
		}
		if job.State == "verified" {
			break
		}
		if i == 4 {
			t.Fatalf("completion did not reach verified state: %s", job.State)
		}
	}

	finals, ok := n.store.(chunkfs.FinalStore)
	if !ok {
		t.Fatal("namespace cache does not expose final reads")
	}
	heldReader, err := finals.OpenFinal(ctx, "final/hold.bin")
	if err != nil {
		t.Fatal("hold one network permit with an open immutable final", err)
	}
	defer heldReader.Close()
	waiters := make(chan error, 4)
	for i := 0; i < 4; i++ {
		key := fmt.Sprintf("test/queued-%d", i)
		go func() {
			_, err := n.store.Get(ctx, key)
			waiters <- err
		}()
	}
	deadline := time.Now().Add(3 * time.Second)
	for n.networkBudget.Stats().Waiters != 4 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if stats := n.networkBudget.Stats(); stats.Waiters != 4 || stats.Active != 1 {
		t.Fatal("could not fill bounded network wait queue", stats)
	}
	var complete bool
	if err := q.processTracked(ctx, n, meta.InfoHash, &complete, true); err != nil || complete {
		t.Fatal("transient admission pressure blocked the completion job", complete, err)
	}
	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "verified" || job.Attempts != 1 || !job.NotBefore.After(time.Now()) {
		t.Fatal("network admission pressure did not persist bounded backoff", job.State, job.Attempts, err)
	}
	if _, exists := n.volume(file.ID).FinalState(); exists {
		t.Fatal("pre-dispatch network refusal created a final intent")
	}
	if err := heldReader.Close(); err != nil {
		t.Fatal("release held network permit", err)
	}
	for i := 0; i < 4; i++ {
		if err := <-waiters; !errors.Is(err, os.ErrNotExist) {
			t.Fatal("queued offline read returned unexpected result", err)
		}
	}
	if stats := n.networkBudget.Stats(); stats.Active != 0 || stats.Waiters != 0 {
		t.Fatal("network queue did not drain", stats)
	}
	n.close()
	n, err = openNamespaceWithLayout(state, store, 4096, 8192, 32768, 0, namespaceMount, queueDir, policy)
	if err != nil {
		t.Fatal("reopen namespace after pre-dispatch refusal", err)
	}
	q, err = openCompletionQueue(queueDir)
	if err != nil {
		t.Fatal("reopen completion queue after pre-dispatch refusal", err)
	}
	if err := q.prepare(ctx, n, filepath.Join(base, "mnt")); err != nil {
		t.Fatal("reprepare completion queue after restart", err)
	}
	reopened, err := q.readJob(meta.InfoHash)
	if err != nil || reopened.State != "verified" || reopened.Attempts != 1 ||
		!reopened.NotBefore.Equal(job.NotBefore) || !reopened.NotBefore.After(time.Now()) {
		t.Fatal("pre-dispatch backoff or attempt history did not survive restart", reopened, err)
	}
	job = reopened
	elapsed := job
	elapsed.NotBefore = time.Time{}
	if err := q.saveJobIfCurrent(ctx, job, elapsed); err != nil {
		t.Fatal("release persisted backoff in test fixture", err)
	}
	if err := q.processTracked(ctx, n, meta.InfoHash, &complete, true); err != nil || !complete {
		t.Fatal("completion did not recover after admission pressure", complete, err)
	}
	finished, err := q.readJob(meta.InfoHash)
	if err != nil || finished.State != "complete" || finished.Attempts != 1 {
		t.Fatal("successful retry lost durable attempt history", finished.State, finished.Attempts, err)
	}
	if final, exists := n.volume(file.ID).FinalState(); !exists || !final.Verified {
		t.Fatal("completion retry did not publish and verify the final", exists, final.Verified)
	}
}

func (s *completionPublicationTimeoutStore) Get(ctx context.Context, key string) ([]byte, error) {
	if s.readFailure != nil {
		return nil, s.readFailure
	}
	return s.OfflineStore.Get(ctx, key)
}

func (s *completionPublicationTimeoutStore) PutPublishedOnce(ctx context.Context, p chunkfs.Publication, r io.Reader) error {
	s.uploads++
	if s.uploadError != nil {
		return s.uploadError
	}
	if s.uploadFails {
		return chunkfs.ErrSignedBlockReadTimeout
	}
	return s.OfflineStore.PutPublishedOnce(ctx, p, r)
}

func TestCompletionPublicationSignedSourceTimeout(t *testing.T) {
	const block = 4096
	for _, mode := range []string{"recover", "exhaust", "uncertain_upload", "busy_unknown_upload", "spent_budget"} {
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
			case "busy_unknown_upload":
				store.readFailure, store.uploadError = nil, chunkfs.ErrNetworkBusy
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
				if mode == "uncertain_upload" || mode == "busy_unknown_upload" {
					if !errors.Is(err, chunkfs.ErrPending) || complete || job.State != "blocked" || job.Attempts != 0 || !hasFinal || final.Verified || store.uploads != 1 {
						t.Fatal("unsafe upload retry admission", err, job.State, store.uploads)
					}
					// Polling the mounted worker must leave this exact intent alone.
					if err := q.processTracked(ctx, n, hash, &complete, true); err != nil || store.uploads != 1 {
						t.Fatal("uncertain upload replayed", err, store.uploads)
					}
					reopenWithoutCache()
					beforePoll := ledger.Stats()
					persisted, readErr := q.readJob(hash)
					if readErr != nil || persisted.State != "blocked" || persisted.Attempts != 0 ||
						!reflect.DeepEqual(persisted.Entries, sealed.Entries) {
						t.Fatal("uncertain publication quarantine changed after reopen", persisted, readErr)
					}
					if err := q.processTracked(ctx, n, hash, &complete, true); err != nil || store.uploads != 1 || ledger.Stats() != beforePoll {
						t.Fatal("reopened worker replayed or dispatched a quarantined upload", err, store.uploads)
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
