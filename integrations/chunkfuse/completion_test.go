//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func completionMetainfo(names []string, data [][]byte, multi bool) []byte {
	str := func(p []byte) string { return fmt.Sprintf("%d:", len(p)) + string(p) }
	var layout string
	if multi {
		layout = "5:filesl"
		for i, name := range names {
			layout += fmt.Sprintf("d6:lengthi%de4:pathl%see", len(data[i]), str([]byte(name)))
		}
		layout += "e4:name7:Release"
	} else {
		layout = fmt.Sprintf("6:lengthi%de4:name%s", len(data[0]), str([]byte(names[0])))
	}
	all := bytes.Join(data, nil)
	var hashes []byte
	for at := 0; at < len(all); at += 16384 {
		h := sha1.Sum(all[at:min(at+16384, len(all))])
		hashes = append(hashes, h[:]...)
	}
	return []byte("d4:infod" + layout + "12:piece lengthi16384e6:pieces" + str(hashes) + "ee")
}

func completionFixture(t *testing.T, multi bool) (*namespace, *completionQueue, completionTorrent, [][]byte) {
	t.Helper()
	base := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	n, err := openNamespaceWithConfig(filepath.Join(base, "state"), store, 4096, 8192, 16384, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.close)
	dir := filepath.Join(base, "queue")
	if os.Mkdir(dir, 0700) != nil {
		t.Fatal("queue fixture")
	}
	q, err := openCompletionQueue(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.prepare(context.Background(), n, filepath.Join(base, "mnt")); err != nil {
		t.Fatal(err)
	}
	names := []string{"one.bin"}
	data := [][]byte{bytes.Repeat([]byte{17}, 19003)}
	parent := nsRoot
	if multi {
		names = []string{"one.bin", "empty.bin", "two.bin"}
		data = [][]byte{bytes.Repeat([]byte{17}, 19003), {}, bytes.Repeat([]byte{29}, 25017)}
		d, err := n.create(nsRoot, "Release", "dir")
		if err != nil {
			t.Fatal(err)
		}
		parent = d.ID
	}
	for i, name := range names {
		it, err := n.create(parent, name, "file")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = n.WriteAt(context.Background(), it.ID, data[i], 0); err != nil {
			t.Fatal(err)
		}
	}
	raw := completionMetainfo(names, data, multi)
	m, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal("metadata fixture", err)
	}
	if err = q.register(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	if err = q.enqueue(context.Background(), m.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	return n, q, m, data
}

func TestCompletionSingleAndCrossFilePiecesPublishAndSeal(t *testing.T) {
	for _, multi := range []bool{false, true} {
		t.Run(fmt.Sprint(multi), func(t *testing.T) {
			n, q, m, data := completionFixture(t, multi)
			ctx := context.Background()
			if err := q.process(ctx, n, m.InfoHash); err != nil {
				t.Fatal(err)
			}
			j, err := q.readJob(m.InfoHash)
			if err != nil || j.State != "complete" {
				t.Fatal("not completed", err)
			}
			for i, e := range j.Entries {
				h := sha256.Sum256(data[i])
				if e.SHA256 != hex.EncodeToString(h[:]) {
					t.Fatal("independent SHA differs")
				}
				v := n.volume(e.ID)
				f, ok := v.FinalState()
				if !ok || !f.Verified {
					t.Fatal("unverified final")
				}
				r, err := n.store.(chunkfs.FinalStore).OpenFinal(ctx, f.Key)
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(r)
				r.Close()
				if err != nil || !bytes.Equal(got, data[i]) {
					t.Fatal("ordinary final bytes differ")
				}
				if _, err = n.WriteAt(ctx, e.ID, []byte{1}, 0); !errors.Is(err, errNSSealed) {
					t.Fatal("seal permits write")
				}
				if err = n.Truncate(ctx, e.ID, 0); !errors.Is(err, errNSSealed) {
					t.Fatal("seal permits truncate")
				}
				if err = n.Sync(ctx, e.ID); err != nil {
					t.Fatal("completed fsync failed")
				}
			}
			if multi {
				if err = n.rename(nsRoot, "Release", nsRoot, "Moved", false); !errors.Is(err, errNSSealed) {
					t.Fatal("sealed parent renamed")
				}
				d, _ := n.child(nsRoot, "Release")
				if err = n.unlink(d.ID, "one.bin", false); !errors.Is(err, errNSSealed) {
					t.Fatal("sealed child unlinked")
				}
			}
			before, _ := os.ReadFile(filepath.Join(q.dir, m.InfoHash+".job"))
			if err = q.enqueue(ctx, m.InfoHash, "", false); err != nil {
				t.Fatal(err)
			}
			if err = q.process(ctx, n, m.InfoHash); err != nil {
				t.Fatal(err)
			}
			after, _ := os.ReadFile(filepath.Join(q.dir, m.InfoHash+".job"))
			if !bytes.Equal(before, after) {
				t.Fatal("duplicate completion rewrote receipt")
			}
			state, store, mnt := n.dir, chunkfs.OfflineStore{Root: n.scope}, filepath.Join(filepath.Dir(n.dir), "mnt")
			n.close()
			n2, err := openNamespaceWithConfig(state, store, 4096, 8192, 16384, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer n2.close()
			if err = q.prepare(ctx, n2, mnt); err != nil {
				t.Fatal(err)
			}
			if _, err = n2.WriteAt(ctx, j.Entries[0].ID, []byte{2}, 0); !errors.Is(err, errNSSealed) {
				t.Fatal("seal lost on restart")
			}
		})
	}
}

func TestCompletionWorkerContinuesAfterDurableStagingDeadline(t *testing.T) {
	const block = 64 << 10
	ctx := t.Context()
	base := t.TempDir()
	state := filepath.Join(base, "state")
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	queue := filepath.Join(base, "queue")
	if err := os.Mkdir(queue, 0700); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	open := func(policy networkPolicy) *namespace {
		t.Helper()
		n, err := openNamespaceWithConfig(state, store, block, 3*block, 3*block, 0, policy)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(n.close)
		if err = q.prepare(ctx, n, filepath.Join(base, "mnt")); err != nil {
			t.Fatal(err)
		}
		return n
	}
	n := open(networkPolicy{MaxRequests: 1, BytesPerSecond: block})
	file, err := n.create(nsRoot, "paced.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x29}, 3*block)
	if written, err := n.WriteAt(ctx, file.ID, payload, 0); err != nil || written != len(payload) {
		t.Fatalf("stage bytes: %d %v", written, err)
	}
	raw := completionMetainfo([]string{file.Name}, [][]byte{payload}, false)
	meta, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.register(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if err = q.enqueue(ctx, meta.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	jobPath := filepath.Join(q.dir, meta.InfoHash+".job")
	originalJob, err := os.ReadFile(jobPath)
	if err != nil {
		t.Fatal(err)
	}
	complete := false
	pass, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	err = q.processTracked(pass, n, meta.InfoHash, &complete, true)
	cancel()
	if err != nil || complete || !errors.Is(pass.Err(), context.DeadlineExceeded) {
		t.Fatalf("staging checkpoint: complete=%t %v", complete, err)
	}
	v := n.volume(file.ID)
	committed := v.RemoteBlocks()
	if v.HasPending() || len(committed) != 1 || v.StageBytes() != 2*block {
		t.Fatal("one durable block should survive the pass deadline")
	}
	checkPendingJob := func() {
		t.Helper()
		after, err := os.ReadFile(jobPath)
		if err != nil || !bytes.Equal(after, originalJob) {
			t.Fatal("staging checkpoint changed the queued job", err)
		}
	}
	checkPendingJob()
	if err = q.processTracked(ctx, n, meta.InfoHash, &complete, true); err != nil || complete || v.StageBytes() != block {
		t.Fatal("paced staging did not yield with another block remaining", err)
	}
	checkPendingJob()
	other, err := n.create(nsRoot, "other.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	if written, err := n.WriteAt(ctx, other.ID, payload[:block], 0); err != nil || written != block {
		t.Fatalf("disjoint write while completion is still staged: %d %v", written, err)
	}
	if err := n.Sync(ctx, other.ID); err != nil || len(n.volume(other.ID).RemoteBlocks()) != 1 || v.StageBytes() != block {
		t.Fatal("disjoint fsync did not commit between staging turns", err)
	}
	n.close()
	n = open(defaultNetworkPolicy())
	v = n.volume(file.ID)
	if err = q.processTracked(ctx, n, meta.InfoHash, &complete, true); err != nil || complete || v.StageBytes() != 0 {
		t.Fatal("restart failed to advance the remaining stage", err)
	}
	checkPendingJob()
	if v.RemoteBlocks()[0] != committed[0] {
		t.Fatal("recovery replaced the committed checkpoint")
	}
	if err = q.processTracked(ctx, n, meta.InfoHash, &complete, true); err != nil || complete {
		t.Fatal("fresh verification pass failed", err)
	}
	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "verified" || len(job.Entries) != 1 {
		t.Fatal("missing durable verification", err)
	}
	if _, ok := v.FinalState(); ok {
		t.Fatal("verification started publication")
	}
	if err = q.processTracked(ctx, n, meta.InfoHash, &complete, true); err != nil || !complete {
		t.Fatal("fresh publication pass failed", err)
	}
	if final, ok := v.FinalState(); !ok || !final.Verified || final.SHA256 != fmt.Sprintf("%x", sha256.Sum256(payload)) {
		t.Fatal("final SHA-256 differs after staged recovery")
	}
}

func TestCompletionFalseEventCannotPublishOrResetBlockedState(t *testing.T) {
	n, q, m, _ := completionFixture(t, true)
	ctx := context.Background()
	v, id, err := n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = n.WriteAt(ctx, id, []byte{99}, 17); err != nil {
		t.Fatal(err)
	}
	if err = q.process(ctx, n, m.InfoHash); err == nil {
		t.Fatal("corrupt torrent accepted")
	}
	j, err := q.readJob(m.InfoHash)
	if err != nil || j.State != "blocked" || j.Attempts != 1 || len(j.Entries) != 0 {
		t.Fatal("definitive piece mismatch was retried instead of blocked for review", j.State, j.Attempts, err)
	}
	if _, ok := v.FinalState(); ok {
		t.Fatal("false completion created final intent")
	}
	if err = q.enqueue(ctx, m.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	j, _ = q.readJob(m.InfoHash)
	if j.State != "blocked" {
		t.Fatal("duplicate unblocked corrupt data")
	}
	if err = q.enqueue(ctx, strings.Repeat("f", 40), "", false); err == nil {
		t.Fatal("unregistered event accepted")
	}
	if err = q.enqueue(ctx, m.InfoHash, "/foreign/mount", true); err == nil {
		t.Fatal("wrong client destination accepted")
	}
}

func TestCompletionFailureStateWriteFailureIsExplicitAndPreservesJob(t *testing.T) {
	n, q, m, _ := completionFixture(t, false)
	ctx := context.Background()
	_, id, err := n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.WriteAt(ctx, id, []byte{99}, 17); err != nil {
		t.Fatal(err)
	}
	// Model a queue that can still be read but cannot persist the failed pass.
	q.reviewOnly = true
	err = q.process(ctx, n, m.InfoHash)
	if !errors.Is(err, errCompletionStateUnavailable) || !errors.Is(err, chunkfs.ErrCorrupt) || !errors.Is(err, syscall.EROFS) {
		t.Fatal("failure-state persistence refusal was not explicit", err)
	}
	job, readErr := q.readJob(m.InfoHash)
	if readErr != nil || job.State != "pending" || job.Attempts != 0 {
		t.Fatal("failed state write changed the original queue record", job.State, job.Attempts, readErr)
	}
	if _, exists := n.volume(id).FinalState(); exists {
		t.Fatal("failed state write created a final intent")
	}
}

func TestCompletionSealWriteFailureDoesNotPublishOrLosePendingJob(t *testing.T) {
	n, q, m, _ := completionFixture(t, false)
	q.reviewOnly = true
	err := q.process(context.Background(), n, m.InfoHash)
	if !errors.Is(err, errCompletionStateUnavailable) || !errors.Is(err, syscall.EROFS) {
		t.Fatal("seal persistence refusal was not explicit", err)
	}
	job, readErr := q.readJob(m.InfoHash)
	if readErr != nil || job.State != "pending" || job.Attempts != 0 || len(job.Entries) != 0 {
		t.Fatal("failed seal write changed the pending job", job.State, job.Attempts, len(job.Entries), readErr)
	}
	for _, entry := range m.Files {
		_, id, err := n.completionVolume(entry.File)
		if err != nil {
			t.Fatal(err)
		}
		if _, exists := n.volume(id).FinalState(); exists {
			t.Fatal("failed seal write created a final intent")
		}
	}
}

type completionFaultStore struct {
	chunkfs.OfflineStore
	applied bool
	posts   atomic.Int32
}

func (s *completionFaultStore) PutStreamOnce(ctx context.Context, key string, size int64, r io.Reader) error {
	s.posts.Add(1)
	if s.applied {
		if err := s.OfflineStore.PutStreamOnce(ctx, key, size, r); err != nil {
			return err
		}
	}
	return io.ErrUnexpectedEOF
}
func TestCompletionUnknownFinalRecoveryNeverReposts(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(fmt.Sprint(applied), func(t *testing.T) {
			n, q, m, _ := completionFixture(t, false)
			ctx := context.Background()
			// Inject only the final-store operation of the real Volume implementation.
			v, id, _ := n.completionVolume(m.Files[0].File)
			if err := v.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			state, cloud := n.dir, n.scope
			n.close()
			fault := &completionFaultStore{OfflineStore: chunkfs.OfflineStore{Root: cloud}, applied: applied}
			n, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer n.close()
			// Reopen this exact volume with the fault store; namespace identity stays bound.
			v = n.volume(id)
			v.Close()
			v, err = chunkfs.Open(chunkfs.Options{Dir: n.volumePath(id), Store: fault, BlockBytes: 4096, MaxStageBytes: 8192})
			if err != nil {
				t.Fatal(err)
			}
			n.volumes[id] = v
			if err = q.prepare(ctx, n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
				t.Fatal(err)
			}
			if err = q.process(ctx, n, m.InfoHash); !errors.Is(err, chunkfs.ErrPending) {
				t.Fatal("unknown final not retained", err)
			}
			j, _ := q.readJob(m.InfoHash)
			if j.State != "blocked" || len(j.Entries) != 1 || fault.posts.Load() != 1 {
				t.Fatal("dispatch proof missing")
			}
			n.close()
			n, err = openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer n.close()
			if err = q.prepare(ctx, n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
				t.Fatal(err)
			}
			if err = q.enqueue(ctx, m.InfoHash, "", false); err != nil {
				t.Fatal(err)
			}
			if err = q.process(ctx, n, m.InfoHash); err != nil {
				t.Fatal(err)
			}
			j, _ = q.readJob(m.InfoHash)
			if j.State != "blocked" {
				t.Fatal("duplicate retried blocked final")
			}
			if err = q.enqueue(ctx, m.InfoHash, "", true); err != nil {
				t.Fatal(err)
			}
			err = q.process(ctx, n, m.InfoHash)
			if (err == nil) != applied {
				t.Fatal("recovery proof result", err)
			}
			j, _ = q.readJob(m.InfoHash)
			if applied && j.State != "complete" || !applied && j.State != "blocked" || fault.posts.Load() != 1 {
				t.Fatal("uncertain final replay or false recovery")
			}
		})
	}
}

func TestCompletionQueueRejectsCorruptionRebindingAndOverflow(t *testing.T) {
	for _, name := range []string{strings.Repeat("x", 182), "a..bin"} {
		if _, err := parseCompletionTorrent(completionMetainfo([]string{name}, [][]byte{{1}}, false)); err == nil {
			t.Fatal("unpublishable final name accepted before seal")
		}
	}
	n, q, m, _ := completionFixture(t, false)
	ctx := context.Background()
	if err := q.bind(ctx, completionBinding{1, "/other-state", n.backend, n.scope, "/mnt", 0, 0, 0, 0, 0, ""}); err == nil {
		t.Fatal("queue rebound")
	}
	for i := 1; i < completionQueueMax; i++ {
		raw := completionMetainfo([]string{fmt.Sprintf("f%d.bin", i)}, [][]byte{{byte(i)}}, false)
		if err := q.register(ctx, raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.register(ctx, completionMetainfo([]string{"overflow.bin"}, [][]byte{{1}}, false)); err == nil {
		t.Fatal("unbounded queue")
	}
	if err := os.WriteFile(filepath.Join(q.dir, m.InfoHash+".job"), []byte(`{"Version":1,"State":"complete"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := q.readJob(m.InfoHash); err == nil {
		t.Fatal("corrupt job accepted")
	}
}

type completionConcurrentLog struct {
	mu sync.Mutex
	bytes.Buffer
}

func (b *completionConcurrentLog) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Buffer.Write(p)
}

func (b *completionConcurrentLog) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Buffer.String()
}

func TestCompletionWorkerQuarantinesRuntimeCorruptRecordOnce(t *testing.T) {
	n, q, m, _ := completionFixture(t, false)
	v, id, err := n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	state, cloud := n.dir, n.scope
	n.close()
	n, err = openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.close)
	v, id, err = n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}

	var invalidHash string
	for i := 0; i < 128; i++ {
		name := fmt.Sprintf("registered-%03d.bin", i)
		raw := completionMetainfo([]string{name}, [][]byte{{byte(i)}}, false)
		other, parseErr := parseCompletionTorrent(raw)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		if other.InfoHash <= m.InfoHash {
			continue
		}
		if err = q.register(context.Background(), raw); err != nil {
			t.Fatal(err)
		}
		invalidHash = other.InfoHash
		break
	}
	if invalidHash == "" {
		t.Fatal("could not create a later queue record")
	}

	release := make(chan struct{})
	store := &completionPhaseStore{
		batchProbeStore: &batchProbeStore{OfflineStore: chunkfs.OfflineStore{Root: n.scope}},
		sourceEntered:   make(chan struct{}),
		sourceRelease:   release,
	}
	n.volume(id).Close()
	v, err = chunkfs.Open(chunkfs.Options{Dir: n.volumePath(id), Store: store, BlockBytes: 4096, MaxStageBytes: 8192})
	if err != nil {
		t.Fatal(err)
	}
	n.volumes[id] = v
	if err = q.prepare(context.Background(), n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
		t.Fatal(err)
	}
	logOutput := &completionConcurrentLog{}
	oldLogOutput := log.Writer()
	log.SetOutput(logOutput)
	defer log.SetOutput(oldLogOutput)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		q.run(ctx, n)
		close(done)
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("completion worker exit was not confirmed")
		}
	}()

	select {
	case <-store.sourceEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not begin verification of the first job")
	}
	if err = os.WriteFile(filepath.Join(q.dir, invalidHash+".job"), []byte("not a job record\n"), 0600); err != nil {
		t.Fatal(err)
	}
	close(release)

	deadline := time.After(10 * time.Second)
	for {
		job, readErr := q.readJob(m.InfoHash)
		if readErr == nil && job.State == "complete" {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("valid neighboring job did not complete: state=%q err=%v", job.State, readErr)
		case <-time.After(20 * time.Millisecond):
		}
	}
	if _, err = q.readJob(invalidHash); err == nil {
		t.Fatal("corrupt record was repaired or discarded")
	}
	time.Sleep(3 * completionPollInterval)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("completion worker exit was not confirmed")
	}
	if count := strings.Count(logOutput.String(), "CHUNKFS_COMPLETION_RECORD_INVALID_RETAINED_FOR_REVIEW"); count != 1 {
		t.Fatalf("runtime-corrupt record should be reported once, got %d diagnostics", count)
	}
}

type completionPhaseStore struct {
	*batchProbeStore
	sourceEntered chan struct{}
	sourceRelease <-chan struct{}
	firstSource   atomic.Bool
}

func (s *completionPhaseStore) Get(ctx context.Context, key string) ([]byte, error) {
	if s.firstSource.CompareAndSwap(false, true) {
		close(s.sourceEntered)
		select {
		case <-s.sourceRelease:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return s.OfflineStore.Get(ctx, key)
}

func TestCompletionVerificationSealAndUnrelatedWriterProgress(t *testing.T) {
	n, q, m, _ := completionFixture(t, false)
	v, id, err := n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	state, cloud := n.dir, n.scope
	n.close()
	n, err = openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0)
	if err != nil {
		t.Fatal(err)
	}
	release, sourceRelease := make(chan struct{}), make(chan struct{})
	var releaseOnce, sourceOnce sync.Once
	store := &completionPhaseStore{batchProbeStore: &batchProbeStore{OfflineStore: chunkfs.OfflineStore{Root: cloud}, entered: make(chan struct{}, 1), release: release}, sourceEntered: make(chan struct{}), sourceRelease: sourceRelease}
	n.volume(id).Close()
	v, err = chunkfs.Open(chunkfs.Options{Dir: n.volumePath(id), Store: store, BlockBytes: 4096, MaxStageBytes: 8192})
	if err != nil {
		t.Fatal(err)
	}
	n.volumes[id] = v
	if err = q.prepare(context.Background(), n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	completed, written, renamed, progress := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	syncDone, continued := make(chan struct{}), make(chan struct{})
	var completeErr, writeErr, renameErr, progressErr error
	var sealedSyncErr, continuedErr error
	started, syncStarted := false, false
	defer func() {
		sourceOnce.Do(func() { close(sourceRelease) })
		releaseOnce.Do(func() { close(release) })
		cancel()
		channels := []chan struct{}{completed}
		if started {
			channels = append(channels, written, renamed, progress)
		}
		if syncStarted {
			channels = append(channels, syncDone, continued)
		}
		for _, done := range channels {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("owned test operation exit unconfirmed")
				return
			}
		}
		n.close()
	}()
	go func() { completeErr = q.process(ctx, n, m.InfoHash); close(completed) }()
	select {
	case <-store.sourceEntered:
	case <-ctx.Done():
		t.Fatal("source verification not reached")
	}
	otherData := bytes.Repeat([]byte{53}, 25017)
	started = true
	go func() { _, writeErr = n.WriteAt(ctx, id, []byte{9}, 0); close(written) }()
	go func() { renameErr = n.rename(nsRoot, "one.bin", nsRoot, "moved.bin", false); close(renamed) }()
	go func() {
		defer close(progress)
		item, e := n.create(nsRoot, "other.bin", "file")
		if e != nil {
			progressErr = e
			return
		}
		if nr, e := n.WriteAt(ctx, item.ID, otherData, 0); e != nil || nr != len(otherData) {
			progressErr = errors.New("unrelated write failed")
			return
		}
		if e := n.Sync(ctx, item.ID); e != nil {
			progressErr = e
			return
		}
		got := make([]byte, len(otherData))
		nr, e := n.volume(item.ID).ReadAt(ctx, got, 0)
		if e != nil || nr != len(got) || !bytes.Equal(got, otherData) {
			progressErr = errors.New("unrelated fsync/readback differs")
		}
	}()
	select {
	case <-written:
		t.Fatal("writer bypassed source verification")
	case <-renamed:
		t.Fatal("rename bypassed source verification")
	case <-progress:
		t.Fatal("unrelated mutation bypassed source verification")
	case <-time.After(30 * time.Millisecond):
	}
	sourceOnce.Do(func() { close(sourceRelease) })
	select {
	case <-store.entered:
	case <-ctx.Done():
		t.Fatal("final dispatch not reached")
	}
	j, err := q.readJob(m.InfoHash)
	if err != nil || j.State != "verified" || len(j.Entries) != 1 {
		t.Fatal("seal not durable before final dispatch")
	}
	select {
	case <-progress:
		if progressErr != nil {
			t.Fatal(progressErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("unrelated writer/fsync/read starved behind sealed final publication")
	}
	for _, done := range []chan struct{}{written, renamed} {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("sealed mutation did not return promptly")
		}
	}
	if !errors.Is(writeErr, errNSSealed) || !errors.Is(renameErr, errNSSealed) {
		t.Fatal("sealed data mutation admitted", writeErr, renameErr)
	}
	_, otherID, err := n.completionVolume("other.bin")
	if err != nil {
		t.Fatal(err)
	}
	syncStarted = true
	go func() { sealedSyncErr = n.Sync(ctx, id); close(syncDone) }()
	select {
	case <-syncDone:
		t.Fatal("sealed fsync bypassed the in-flight Volume state check")
	case <-time.After(30 * time.Millisecond):
	}
	go func() {
		defer close(continued)
		if nr, e := n.WriteAt(ctx, otherID, []byte{99}, 0); e != nil || nr != 1 {
			continuedErr = errors.New("continued unrelated write failed")
			return
		}
		continuedErr = n.Sync(ctx, otherID)
	}()
	select {
	case <-continued:
		if continuedErr != nil {
			t.Fatal(continuedErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sealed fsync held global admission and starved another writer")
	}
	select {
	case <-completed:
		t.Fatal("final completed before guarded release")
	default:
	}
	releaseOnce.Do(func() { close(release) })
	select {
	case <-completed:
		if completeErr != nil {
			t.Fatal(completeErr)
		}
	case <-ctx.Done():
		t.Fatal("final did not finish after release")
	}
	select {
	case <-syncDone:
		if sealedSyncErr != nil {
			t.Fatal("sealed fsync did not observe the successful final", sealedSyncErr)
		}
	case <-ctx.Done():
		t.Fatal("sealed fsync did not drain after final release")
	}
}

func TestMountedCompletionVerificationAllowsWritesWithoutSealingStaleSource(t *testing.T) {
	for _, rewrite := range []bool{false, true} {
		t.Run(fmt.Sprintf("source-rewrite=%t", rewrite), func(t *testing.T) {
			n, q, m, data := completionFixture(t, false)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, id, err := n.completionVolume(m.Files[0].File)
			if err != nil {
				t.Fatal(err)
			}
			if err = n.Sync(ctx, id); err != nil {
				t.Fatal(err)
			}
			cloud := chunkfs.OfflineStore{Root: n.scope}
			sourceRelease := make(chan struct{})
			store := &completionPhaseStore{
				batchProbeStore: &batchProbeStore{OfflineStore: cloud},
				sourceEntered:   make(chan struct{}), sourceRelease: sourceRelease,
			}
			if err = n.volume(id).Close(); err != nil {
				t.Fatal(err)
			}
			v, err := chunkfs.Open(chunkfs.Options{Dir: n.volumePath(id), Store: store, FinalStore: cloud, BlockBytes: 4096, MaxStageBytes: 8192})
			if err != nil {
				t.Fatal(err)
			}
			n.volumes[id] = v
			var release sync.Once
			releaseSource := func() { release.Do(func() { close(sourceRelease) }) }
			processed := make(chan struct{})
			var processErr error
			go func() {
				defer close(processed)
				processErr = q.processTracked(ctx, n, m.InfoHash, nil, true)
			}()
			defer func() { releaseSource(); <-processed }()
			select {
			case <-store.sourceEntered:
			case <-ctx.Done():
				t.Fatal("source verification did not reach the held GET")
			}

			written := make(chan error, 1)
			go func() {
				if rewrite {
					_, err := n.WriteAt(ctx, id, []byte{99}, 0)
					if err == nil {
						err = n.Sync(ctx, id)
					}
					written <- err
					return
				}
				item, err := n.create(nsRoot, "sibling.bin", "file")
				if err == nil {
					_, err = n.WriteAt(ctx, item.ID, []byte{43}, 0)
				}
				if err == nil {
					err = n.Sync(ctx, item.ID)
				}
				if err == nil {
					var got [1]byte
					_, err = n.volume(item.ID).ReadAt(ctx, got[:], 0)
					if err == nil && got[0] != 43 {
						err = errors.New("sibling bytes differ after sync")
					}
				}
				written <- err
			}()
			select {
			case err = <-written:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				releaseSource()
				<-written
				t.Fatal("verification GET held global write admission")
			}
			releaseSource()
			<-processed
			job, err := q.readJob(m.InfoHash)
			if err != nil {
				t.Fatal(err)
			}
			if rewrite {
				if !errors.Is(processErr, errCompletionSourceChanged) || job.State != "pending" || job.Attempts != 1 || len(job.Entries) != 0 || n.sealed[id] {
					t.Fatal("concurrent source rewrite left a verified seal", processErr)
				}
				var got [1]byte
				if _, err = v.ReadAt(ctx, got[:], 0); err != nil || got[0] != 99 {
					t.Fatal("acknowledged rewrite was lost", err)
				}
				if _, ok := v.FinalState(); ok {
					t.Fatal("concurrent rewrite created a final intent")
				}
				return
			}
			wantSHA := sha256.Sum256(data[0])
			if processErr != nil || job.State != "verified" || len(job.Entries) != 1 || job.Entries[0].SHA256 != hex.EncodeToString(wantSHA[:]) || !n.sealed[id] {
				t.Fatal("unchanged source did not get the original durable seal", processErr)
			}
		})
	}
}

func TestCompletionSelectedStatusIsLocalRedactedAndDoesNotRetry(t *testing.T) {
	_, q, m, _ := completionFixture(t, false)
	j, err := q.readJob(m.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	j.State, j.Attempts = "blocked", 3
	if err = q.save(m.InfoHash+".job", j, false); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(q.dir, m.InfoHash+".job")
	before, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	status, err := q.jobStatus(context.Background(), m.InfoHash)
	if err != nil || status.State != "blocked" || !status.NeedsReview || !status.LocalOnly || status.Files != 1 || status.SealedFiles != 0 || status.Attempts != 3 {
		t.Fatal("blocked source status differs", status, err)
	}
	p, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{m.InfoHash, "one.bin", "Metainfo", "SHA256", "http://"} {
		if bytes.Contains(p, []byte(private)) {
			t.Fatal("selected status exposed private state")
		}
	}
	after, err := os.ReadFile(name)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("status changed or retried blocked job")
	}
	if _, err = q.jobStatus(context.Background(), "../untrusted"); err == nil {
		t.Fatal("unsafe status selector accepted")
	}
}
