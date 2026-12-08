//go:build linux

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// No worker on a kernel read-only queue-bound mount. Both callers use an
// existing immutable fixture; a provider caller supplies an SDK without writer.
func completionBindingKernelRead(t *testing.T, state, mnt string, store chunkfs.Store, q *completionQueue, fileName string, want []byte, ro bool) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		done <- runMultiMountWithCompletion(mnt, state, store, 4096, 8192, 16384, 1<<20, ro, q.dir, completionCrashPolicy())
	}()
	mounted := false
	for i := 0; i < 200; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			mounted = true
			break
		}
		select {
		case <-done:
			t.Fatal("queue-bound mount ended before readiness")
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !mounted {
		t.Fatal("queue-bound mount readiness unavailable")
	}
	defer func() {
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("queue-bound unmount failed")
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal("queue-bound owner exit failed")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("queue-bound owner exit unconfirmed")
		}
	}()
	file, err := os.Open(filepath.Join(mnt, fileName))
	if err != nil {
		t.Fatal("guarded file open unavailable")
	}
	defer file.Close()
	for attempt := 1; ; attempt++ {
		got := make([]byte, len(want))
		nr, e := file.ReadAt(got, 0)
		if e == nil {
			if nr != len(got) || !bytes.Equal(got, want) {
				t.Fatal("guarded cold bytes differ")
			}
			break
		}
		if attempt >= 3 || !errors.Is(e, syscall.EIO) {
			t.Fatal("guarded source GET unavailable")
		}
		t.Logf("GUARD_GET_ONLY_READ_RETRY attempt=%d", attempt)
	}
	if rw, err := os.OpenFile(filepath.Join(mnt, fileName), os.O_RDWR, 0); ro {
		if rw != nil {
			rw.Close()
		}
		if !errors.Is(err, syscall.EROFS) {
			t.Fatal("kernel RO mount accepted writable open")
		}
	} else {
		if err != nil {
			t.Fatal("sealed fixture open unavailable")
		}
		defer rw.Close()
		if _, err = rw.WriteAt([]byte{0}, 0); !errors.Is(err, syscall.EROFS) {
			t.Fatal("restored namespace seal permits write")
		}
	}
}

func TestCompletionBindingKernelReadOnlyRestoresWithoutWorker(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	n, q, m, data := completionFixture(t, false)
	if err := q.process(t.Context(), n, m.InfoHash); err != nil {
		t.Fatal(err)
	}
	state, cloud := n.dir, n.scope
	var treeBefore nsDisk
	if err := completionRead(n.statePath(), &treeBefore); err != nil {
		t.Fatal("read namespace before read-only mount", err)
	}
	treeDigest, err := reviewDigest(treeBefore)
	if err != nil {
		t.Fatal("digest namespace before read-only mount", err)
	}
	_, queueDigest, err := q.reviewJobs(t.Context())
	if err != nil {
		t.Fatal("digest completion queue before read-only mount", err)
	}
	n.close()
	before, err := os.ReadFile(filepath.Join(q.dir, m.InfoHash+".job"))
	if err != nil {
		t.Fatal(err)
	}
	completionBindingKernelRead(t, state, filepath.Join(filepath.Dir(state), "mnt"), chunkfs.OfflineStore{Root: cloud}, q, m.Files[0].File, data[0], true)
	after, err := os.ReadFile(filepath.Join(q.dir, m.InfoHash+".job"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("read-only mount ran completion/archive worker")
	}
	var treeAfter nsDisk
	if err := completionRead(filepath.Join(state, "tree.json"), &treeAfter); err != nil {
		t.Fatal("read namespace after read-only mount", err)
	}
	if got, err := reviewDigest(treeAfter); err != nil || got != treeDigest {
		t.Fatal("read-only mount changed namespace state", err)
	}
	_, queueAfter, err := q.reviewJobs(t.Context())
	if err != nil || queueAfter != queueDigest {
		t.Fatal("read-only mount changed completion queue", err)
	}
}
