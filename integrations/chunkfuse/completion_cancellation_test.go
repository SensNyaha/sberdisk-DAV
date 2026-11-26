//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"example.com/go-sberdisk/pkg/chunkfs"
)

// Unlike a failed SHA-1 piece, an interrupted provider GET does not establish
// corruption. The retrying completion worker must retain that distinction.
type completionCanceledGET struct {
	chunkfs.OfflineStore
	entered chan struct{}
}

func (s *completionCanceledGET) Get(ctx context.Context, key string) ([]byte, error) {
	select {
	case s.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestCompletionCanceledSourceGETIsNotCorrupt(t *testing.T) {
	root := t.TempDir()
	offline := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	dir := filepath.Join(root, "volume")
	v, err := chunkfs.Open(chunkfs.Options{Dir: dir, Store: offline, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x5c}, 4096)
	if n, err := v.WriteAt(context.Background(), payload, 0); n != len(payload) || err != nil {
		t.Fatalf("stage: %d %v", n, err)
	}
	if err := v.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}

	blocked := &completionCanceledGET{OfflineStore: offline, entered: make(chan struct{}, 1)}
	v, err = chunkfs.Open(chunkfs.Options{Dir: dir, Store: blocked, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	meta, err := parseCompletionTorrent(completionMetainfo([]string{"source.bin"}, [][]byte{payload}, false))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		deadline bool
		want     error
	}{
		{"cancel", false, context.Canceled},
		{"deadline", true, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ctx context.Context
			var cancel context.CancelFunc
			if tc.deadline {
				ctx, cancel = context.WithTimeout(context.Background(), time.Second)
			} else {
				ctx, cancel = context.WithCancel(context.Background())
			}
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- readCompletionPieces(ctx, meta, []*chunkfs.Volume{v}, make([]completionEntry, 1), false)
			}()
			select {
			case <-blocked.entered:
			case <-time.After(5 * time.Second):
				cancel()
				t.Fatal("remote GET did not begin")
			}
			if !tc.deadline {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, tc.want) || errors.Is(err, chunkfs.ErrCorrupt) {
					t.Fatalf("interrupted GET misclassified as corruption: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("interrupted verification never released its source")
			}
		})
	}
}

func TestCompletionVerificationDeadlineCommitsAttemptAfterQueueContention(t *testing.T) {
	for _, tc := range []struct {
		name     string
		attempts int
		want     string
	}{
		{"backoff", 0, "pending"},
		{"retry-limit", 2, "blocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, q, meta, _ := completionFixture(t, false)
			v, id, err := n.completionVolume(meta.Files[0].File)
			if err != nil {
				t.Fatal(err)
			}
			if err := v.Sync(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := v.Close(); err != nil {
				t.Fatal(err)
			}
			store := &completionCanceledGET{
				OfflineStore: chunkfs.OfflineStore{Root: n.scope},
				entered:      make(chan struct{}, 1),
			}
			v, err = chunkfs.Open(chunkfs.Options{
				Dir: n.volumePath(id), Store: store, BlockBytes: 4096, MaxStageBytes: 8192,
			})
			if err != nil {
				t.Fatal(err)
			}
			n.volumes[id] = v
			job, err := q.readJob(meta.InfoHash)
			if err != nil {
				t.Fatal(err)
			}
			job.Attempts = tc.attempts
			if err := q.save(job.InfoHash+".job", job, false); err != nil {
				t.Fatal(err)
			}

			pass, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- q.processTracked(pass, n, job.InfoHash, nil, true)
			}()
			select {
			case <-store.entered:
			case err := <-done:
				t.Fatalf("pass exited before the source GET: %v", err)
			case <-time.After(5 * time.Second):
				t.Fatal("source GET did not begin")
			}
			if err := q.locked(t.Context(), func() error {
				<-pass.Done()
				time.Sleep(100 * time.Millisecond)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, chunkfs.ErrCorrupt) {
					t.Fatalf("verification lost its deadline classification: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("verification did not finish after the queue lock was released")
			}
			got, err := q.readJob(job.InfoHash)
			if err != nil || got.State != tc.want || got.Attempts != tc.attempts+1 {
				t.Fatalf("expired pass lost its attempt: state=%q attempts=%d: %v", got.State, got.Attempts, err)
			}
			if tc.want == "pending" && !got.NotBefore.After(time.Now()) {
				t.Fatal("failed verification has no retry backoff")
			}
			if len(got.Entries) != 0 || v.HasPending() {
				t.Fatal("verification timeout created a seal or pending upload")
			}
			if _, exists := v.FinalState(); exists {
				t.Fatal("verification timeout created a final intent")
			}
		})
	}
}

func TestCompletionBlockPreservesFailureAfterCanceledPassAndQueueContention(t *testing.T) {
	q := historyQueue(t)
	job := historyJob(t, q, "canceled-publication", 1)
	job.State = "verified"
	if err := q.save(job.InfoHash+".job", job, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	lockDone := make(chan error, 1)
	go func() {
		lockDone <- q.locked(t.Context(), func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	select {
	case <-entered:
	case err := <-lockDone:
		t.Fatalf("could not hold queue lock: %v", err)
	}
	// Give the expired publication pass a contended lock. Its local evidence
	// must still be committed when the competing metadata operation finishes.
	timer := time.AfterFunc(150*time.Millisecond, func() { close(release) })
	defer timer.Stop()
	cause := errors.Join(chunkfs.ErrPending, context.Canceled)
	err := q.block(ctx, job, cause)
	if lockErr := <-lockDone; lockErr != nil {
		t.Fatal(lockErr)
	}
	if !errors.Is(err, chunkfs.ErrPending) || !errors.Is(err, context.Canceled) {
		t.Fatalf("durable block lost the publication failure: %v", err)
	}
	job.State = "blocked"
	saved, err := q.readJob(job.InfoHash)
	if err != nil || !reflect.DeepEqual(saved, job) {
		t.Fatalf("canceled publication did not retain its sealed blocked job: %v", err)
	}
}

func TestCompletionBlockRefusesStaleJobAfterStateAdvances(t *testing.T) {
	q := historyQueue(t)
	completed := historyJob(t, q, "newer-publication", 1)
	stale := completed
	stale.State = "verified"
	err := q.block(t.Context(), stale, chunkfs.ErrPending)
	if !errors.Is(err, errNSBusy) || !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("stale block lost its original failure or reached a newer job: %v", err)
	}
	saved, err := q.readJob(completed.InfoHash)
	if err != nil || !reflect.DeepEqual(saved, completed) {
		t.Fatalf("stale publication changed completed evidence: %v", err)
	}
}
