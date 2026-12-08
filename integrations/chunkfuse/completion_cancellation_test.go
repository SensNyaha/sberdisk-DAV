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
	"sync"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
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

type completionQueueWaitContext struct {
	context.Context
	waiting chan struct{}
}

func (c *completionQueueWaitContext) Done() <-chan struct{} {
	select {
	case c.waiting <- struct{}{}:
	default:
	}
	return c.Context.Done()
}

func TestCompletionQueueReadWaitAllowsUnrelatedWrite(t *testing.T) {
	n, q, meta, _, _ := ordinaryCompletionFixture(t)
	other, err := n.create(nsRoot, "other.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	defer workers.Wait()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	waitCtx := &completionQueueWaitContext{Context: ctx, waiting: make(chan struct{}, 1)}
	completed := make(chan error, 1)
	written := make(chan error, 1)
	payload := []byte("other file can progress")

	err = q.locked(ctx, func() error {
		workers.Go(func() { completed <- q.process(waitCtx, n, meta.InfoHash) })
		select {
		case <-waitCtx.waiting:
		case <-ctx.Done():
			return ctx.Err()
		}
		workers.Go(func() {
			count, writeErr := n.WriteAt(ctx, other.ID, payload, 0)
			if writeErr == nil && count != len(payload) {
				writeErr = io.ErrShortWrite
			}
			written <- writeErr
		})
		select {
		case writeErr := <-written:
			return writeErr
		case <-time.After(2 * time.Second):
			return errors.New("unrelated write did not finish while the queue lock was held")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-completed:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("original completion did not finish after releasing the queue lock")
	}
	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "complete" {
		t.Fatalf("original completion did not preserve its job: %q, %v", job.State, err)
	}
	got := make([]byte, len(payload))
	if count, err := n.volume(other.ID).ReadAt(ctx, got, 0); err != nil || count != len(payload) || !bytes.Equal(got, payload) {
		t.Fatalf("concurrent write changed during completion: %d bytes, %v", count, err)
	}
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

func TestCompletionWorkerShutdownDuringSourceGETPreservesAttempt(t *testing.T) {
	n, q, meta, _, offline := ordinaryCompletionFixture(t)
	ctx := context.Background()
	blocked := &completionCanceledGET{OfflineStore: offline, entered: make(chan struct{}, 1)}
	for _, file := range meta.Files {
		v, id, err := n.completionVolume(file.File)
		if err != nil {
			t.Fatal("resolve completion volume", err)
		}
		if err = n.Sync(ctx, id); err != nil {
			t.Fatal("flush source before cold verification", err)
		}
		if err = v.Close(); err != nil {
			t.Fatal("close source volume", err)
		}
		v, err = chunkfs.Open(chunkfs.Options{
			Dir: n.volumePath(id), Store: blocked, BlockBytes: n.blocks,
			MaxStageBytes: n.budget, MaxSizeBytes: n.maxLogical,
			SpoolBudget: n.spoolBudget, FinalRAMBudget: n.finalRAMBudget,
		})
		if err != nil {
			t.Fatal("reopen source with cancellable remote reader", err)
		}
		n.mu.Lock()
		n.volumes[id] = v
		n.mu.Unlock()
	}
	n.mu.Lock()
	n.store = blocked
	n.mu.Unlock()

	workerCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		q.run(workerCtx, n)
	}()
	select {
	case <-blocked.entered:
	case <-time.After(5 * time.Second):
		cancel()
		<-done
		t.Fatal("completion worker did not begin its source GET")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("completion worker did not stop after source GET cancellation")
	}

	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "pending" || job.Attempts != 0 || !job.NotBefore.IsZero() || len(job.Entries) != 0 {
		t.Fatalf("graceful cancellation changed completion retry state: state=%q attempts=%d entries=%d err=%v", job.State, job.Attempts, len(job.Entries), err)
	}
	n.mu.Lock()
	sealed := len(n.completionSeals)
	n.mu.Unlock()
	if sealed != 0 {
		t.Fatalf("cancelled verification persisted %d completion seals", sealed)
	}
}

type completionDeadlineProbe struct {
	chunkfs.OfflineStore
	remaining chan time.Duration
	readError error
}

func (s *completionDeadlineProbe) Get(ctx context.Context, _ string) ([]byte, error) {
	if deadline, ok := ctx.Deadline(); ok {
		s.remaining <- time.Until(deadline)
	}
	return nil, s.readError
}

func TestMountedOrdinaryVerificationUsesMetainfoSize(t *testing.T) {
	const size = 3 << 30
	const piece = 64 << 20
	const block = 2 << 20
	base := t.TempDir()
	queue := filepath.Join(base, "queue")
	if err := os.Mkdir(queue, 0700); err != nil {
		t.Fatal(err)
	}
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	n, err := openNamespaceWithLayout(filepath.Join(base, "state"), store, block, block, block, size, namespaceMount, queue)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := q.prepare(ctx, n, filepath.Join(base, "mnt")); err != nil {
		t.Fatal(err)
	}
	file, err := n.create(nsRoot, "wide.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Truncate(ctx, file.ID, size); err != nil {
		t.Fatal(err)
	}
	if _, err := n.WriteAt(ctx, file.ID, []byte{1}, 0); err != nil {
		t.Fatal(err)
	}
	if err := n.Sync(ctx, file.ID); err != nil {
		t.Fatal(err)
	}
	if err := n.volume(file.ID).Close(); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("stop after observing GET deadline")
	probe := &completionDeadlineProbe{OfflineStore: store, remaining: make(chan time.Duration, 1), readError: stop}
	v, err := chunkfs.Open(chunkfs.Options{Dir: n.volumePath(file.ID), Store: probe, BlockBytes: block, MaxStageBytes: block, MaxSizeBytes: size})
	if err != nil {
		t.Fatal(err)
	}
	n.volumes[file.ID] = v

	// Register the 3 GiB layout without materializing the torrent payload.
	hashes := make([]byte, (size/piece)*20)
	raw := []byte(fmt.Sprintf("d4:infod6:lengthi%de4:name8:wide.bin12:piece lengthi%de6:pieces%d:%see", size, piece, len(hashes), hashes))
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
	if err := q.processTracked(ctx, n, meta.InfoHash, nil, true); !errors.Is(err, stop) {
		t.Fatalf("verification did not reach the immutable source: %v", err)
	}
	select {
	case got := <-probe.remaining:
		if got < 12*time.Hour-time.Minute || got > 12*time.Hour {
			t.Fatalf("source GET received %v, want approximately 12 hours", got)
		}
	default:
		t.Fatal("source GET had no deadline")
	}
	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "pending" || job.Attempts != 1 || len(job.Entries) != 0 {
		t.Fatalf("stopped verification must leave an unsealed retry: state=%q attempts=%d err=%v", job.State, job.Attempts, err)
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
