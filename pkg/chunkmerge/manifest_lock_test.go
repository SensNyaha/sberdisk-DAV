package chunkmerge

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func TestManifestLockExcludesCooperatingProcesses(t *testing.T) {
	const flag = "CHUNKMERGE_V53_LOCK_CHECK_CHILD"
	if name := os.Getenv(flag); name != "" {
		_, err := AcquireManifestLock(name)
		if errors.Is(err, ErrManifestBusy) {
			os.Exit(0)
		}
		os.Exit(72)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "state.json")
	lock, err := AcquireManifestLock(name)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err := AcquireManifestLock(name); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("concurrent holder was not blocked: %v", err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestManifestLockExcludesCooperatingProcesses$")
	cmd.Env = append(os.Environ(), flag+"="+name)
	// The child must get ErrManifestBusy, and exit successfully only then.
	if err := cmd.Run(); err != nil {
		t.Fatalf("child lock check failed: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := AcquireManifestLock(name)
	if err != nil {
		t.Fatalf("lock still held after close: %v", err)
	}
	if err := again.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestManifestLockReleasedAfterProcessCrash(t *testing.T) {
	const flag = "CHUNKMERGE_V53_LOCK_CRASH_CHILD"
	if os.Getenv(flag) != "" {
		lock, err := AcquireManifestLock(os.Getenv(flag))
		if err != nil {
			os.Exit(71)
		}
		_ = lock
		os.Exit(0) // hard process exit, no Close()
	}
	name := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.Chmod(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestManifestLockReleasedAfterProcessCrash$")
	cmd.Env = append(os.Environ(), flag+"="+name)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	lock, err := AcquireManifestLock(name)
	if err != nil {
		t.Fatalf("crashed worker left stale OS lock: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name + ".guard"); err != nil {
		t.Fatalf("stable guard disappeared: %v", err)
	}
}

func TestManifestLockRejectsSymlinkAndWeakPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows FileMode does not represent NTFS ACL; security must be enforced separately")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(name+".guard", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name+".guard", 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireManifestLock(name); !errors.Is(err, ErrInvalid) {
		t.Fatalf("world-readable guard accepted: %v", err)
	}
	if err := os.Remove(name + ".guard"); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte(""), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name+".guard"); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := AcquireManifestLock(name); !errors.Is(err, ErrInvalid) {
		t.Fatalf("symlink guard accepted: %v", err)
	}
}
func TestManifestLockOnlyOneGoroutineAcquires(t *testing.T) {
	name := filepath.Join(t.TempDir(), "state.json")
	if err := os.Chmod(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	locks := make(chan *ManifestLock, 20)
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			lock, err := AcquireManifestLock(name)
			if err == nil {
				locks <- lock
			} else {
				errs <- err
			}
		}()
	}
	close(start)
	wg.Wait()
	close(locks)
	close(errs)
	count := 0
	for l := range locks {
		count++
		defer l.Close()
	}
	for err := range errs {
		if !errors.Is(err, ErrManifestBusy) {
			t.Fatalf("unexpected lock failure: %v", err)
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one holder, got %d", count)
	}
}
func TestReconcilePendingBoundedRejectsOversizeBeforeCloudRead(t *testing.T) {
	name, original, _, s, _ := makePendingReconcile(t, "compact")
	spy := &readOnlySpy{store: s}
	_, err := ReconcilePendingBounded(context.Background(), name, spy, 128<<10, 1024)
	if !errors.Is(err, ErrInvalid) || spy.opens != 0 || spy.verifies != 0 {
		t.Fatalf("exceeded budget or unexpected cloud IO: %v %d %d", err, spy.opens, spy.verifies)
	}
	assertPendingAndManifestUnchanged(t, name, original)
}
func TestReconcilePendingBusyDoesNotReadCloud(t *testing.T) {
	name, original, _, s, _ := makePendingReconcile(t, "final")
	lock, err := AcquireManifestLock(name)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	spy := &readOnlySpy{store: s}
	_, err = ReconcilePending(context.Background(), name, spy, 128<<10)
	if !errors.Is(err, ErrManifestBusy) || spy.opens != 0 || spy.verifies != 0 {
		t.Fatalf("active cloud writer was not isolated: %v %d %d", err, spy.opens, spy.verifies)
	}
	assertPendingAndManifestUnchanged(t, name, original)
}
func TestBeginIntentRejectsStaleManifestWithoutPending(t *testing.T) {
	name, m, g, _ := testIntentFixture(t)
	altered := m
	altered.Name = "changed.mkv"
	if err := SaveAtomic(name, altered); err != nil {
		t.Fatal(err)
	}
	if _, err := BeginIntent(name, m, "final", "new-target", g); !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("stale snapshot authorized: %v", err)
	}
	if _, err := os.Lstat(name + ".pending"); !os.IsNotExist(err) {
		t.Fatalf("stale attempt left marker: %v", err)
	}
}

type networkCutReader struct {
	io.ReadCloser
	remaining int
}

func (r *networkCutReader) Read(b []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	if len(b) > r.remaining {
		b = b[:r.remaining]
	}
	n, err := r.ReadCloser.Read(b)
	r.remaining -= n
	return n, err
}

type networkCutStore struct {
	store     *localStore
	cutSource string
	opens     int
	verifies  int
}

func (s *networkCutStore) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	s.opens++
	r, err := s.store.Open(ctx, id)
	if err != nil {
		return nil, err
	}
	if id == s.cutSource {
		return &networkCutReader{ReadCloser: r, remaining: 4096}, nil
	}
	return r, nil
}
func (s *networkCutStore) Verify(ctx context.Context, id string, size int64, digest string) error {
	s.verifies++
	return s.store.Verify(ctx, id, size, digest)
}
func TestReconcileMidStreamDisconnectRetainsSourcesAndIntent(t *testing.T) {
	name, m, _, s, _ := makePendingReconcile(t, "compact")
	spy := &networkCutStore{store: s, cutSource: m.Parts[0].ID}
	_, err := ReconcilePending(context.Background(), name, spy, 128<<10)
	if !errors.Is(err, io.ErrUnexpectedEOF) || spy.verifies != 0 {
		t.Fatalf("mid-stream failure not caught: %v, verifies=%d", err, spy.verifies)
	}
	assertPendingAndManifestUnchanged(t, name, m)
	for _, src := range m.Parts {
		if _, err := os.Stat(s.file(src.ID)); err != nil {
			t.Fatal("source removed", err)
		}
	}
}
func TestRecoverCommittedIntentBusyPreservesJournal(t *testing.T) {
	name, m, g, result := testIntentFixture(t)
	_, err := BeginIntent(name, m, "compact", result.ID, g)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.ReplaceGroup(g, result); err != nil {
		t.Fatal(err)
	}
	if err = SaveAtomic(name, m); err != nil {
		t.Fatal(err)
	}
	lock, err := AcquireManifestLock(name)
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := RecoverCommittedIntent(name)
	if recovered || !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("recovery ignored running owner: %v %v", recovered, err)
	}
	if _, err = InspectIntent(name); err != nil {
		t.Fatal("guarded journal disappeared", err)
	}
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	recovered, err = RecoverCommittedIntent(name)
	if err != nil || !recovered {
		t.Fatalf("recovery did not finish: %v %v", recovered, err)
	}
}
