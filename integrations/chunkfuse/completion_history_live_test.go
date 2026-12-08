//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Runs only on an independent local evidence COPY. The original volume is
// mounted read-only during copying; no cloud mutation capability is created.
func TestCompletionHistoryRealProviderReadOnlyCopy(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_HISTORY_RO_COPY") != "1" {
		t.Skip("explicit existing-provider/local-copy read-only acceptance")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v128_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact retained source scope required")
	}
	base := "/data/completion-shutdown"
	var proof struct {
		Version              int
		Root                 string
		IndependentLocalCopy bool
	}
	if err := completionRead("/data/history-copy-proof.json", &proof); err != nil || proof.Version != 1 || proof.Root != root || !proof.IndependentLocalCopy {
		t.Fatal("independent local copy proof required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	q, err := openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := q.hashes()
	if err != nil || len(hashes) != 1 {
		t.Fatal("one original active completed receipt required")
	}
	hash := hashes[0]
	j, err := q.readJob(hash)
	if err != nil || j.State != "complete" || len(j.Entries) != 1 {
		t.Fatal("original completed seal required")
	}
	before, err := os.ReadFile(filepath.Join(q.dir, hash+".job"))
	if err != nil {
		t.Fatal(err)
	}
	markers, err := filepath.Glob(filepath.Join(base, "journal", "*.pending"))
	if err != nil || len(markers) != 1 {
		t.Fatal("original SDK quarantine required")
	}
	markerBefore, err := os.ReadFile(markers[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = q.archive(ctx, hash); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(q.dir, "history", hash+".job"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("archival changed full original proof")
	}
	if err = q.register(ctx, j.Metainfo); err != nil {
		t.Fatal("duplicate historical registration failed")
	}
	for i := 0; i < completionQueueMax; i++ {
		raw := completionMetainfo([]string{fmt.Sprintf("future-%d.bin", i)}, [][]byte{{1}}, false)
		if err = q.register(ctx, raw); err != nil {
			t.Fatal("history still consumed active capacity", err)
		}
	}
	if err = q.register(ctx, completionMetainfo([]string{"overflow.bin"}, [][]byte{{1}}, false)); !errors.Is(err, errNSBusy) {
		t.Fatal("active queue not bounded")
	}
	original, err := os.ReadFile(filepath.Join(base, "original.bin"))
	if err != nil || len(original) != completionCrashBytes {
		t.Fatal("independent original unavailable")
	}
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.ProfileReachable(ctx); err != nil {
		t.Fatal("verified TLS authorization unavailable")
	}
	a, err := chunkfs.NewSberDiskAdapter(c, nil, root, completionCrashBlock, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	store, err := chunkfs.NewTransferBudget(a, filepath.Join(base, "state"), root, completionCrashCap, completionCrashBlock, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mnt := filepath.Join(base, "mnt")
	done := make(chan error, 1)
	go func() {
		done <- runMultiMountWithCompletion(mnt, filepath.Join(base, "state"), store, completionCrashBlock, 8192, 16384, 1<<20, false, q.dir, completionCrashPolicy())
	}()
	mounted := false
	for i := 0; i < 200; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			mounted = true
			break
		}
		select {
		case <-done:
			t.Fatal("history mount ended before readiness")
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !mounted {
		t.Fatal("history mount readiness unavailable")
	}
	unmount := func() {
		if !mounted {
			return
		}
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("normal history unmount failed")
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal("history owner exit failed")
			}
			mounted = false
		case <-time.After(5 * time.Second):
			t.Fatal("history owner exit unconfirmed")
		}
	}
	defer unmount()
	fd, err := os.OpenFile(filepath.Join(mnt, "payload.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal("archived source open unavailable")
	}
	defer fd.Close()
	for attempt := 1; ; attempt++ {
		got := make([]byte, len(original))
		nr, e := fd.ReadAt(got, 0)
		if e == nil {
			if nr != len(got) || !bytes.Equal(got, original) {
				t.Fatal("archived seal source bytes differ")
			}
			break
		}
		if attempt >= 3 || !errors.Is(e, syscall.EIO) {
			t.Fatal("archived source read unavailable")
		}
		t.Logf("HISTORY_GET_ONLY_READ_RETRY attempt=%d", attempt)
	}
	if _, err = fd.WriteAt([]byte{0}, 0); !errors.Is(err, syscall.EROFS) {
		t.Fatal("archived completion lost its kernel write seal")
	}
	fd.Close()
	unmount()
	markerAfter, err := os.ReadFile(markers[0])
	if err != nil || !bytes.Equal(markerBefore, markerAfter) {
		t.Fatal("history changed SDK quarantine")
	}
	status, err := q.jobStatus(ctx, hash)
	if err != nil || !status.Archived || status.State != "complete" || !status.LocalOnly {
		t.Fatal("history local status differs")
	}
	active, err := q.hashes()
	if err != nil || len(active) != completionQueueMax {
		t.Fatal("active capacity differs after remount")
	}
	_, usage, err := q.history()
	if err != nil || usage.Jobs != 1 || usage.Files != 1 {
		t.Fatal("retained proof usage differs")
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	if err = completionCrashWrite("/data/history-readonly-result.json", map[string]any{"independent_local_copy": true, "cloud_mutations": 0, "sdk_writer_present": false, "history_jobs": usage.Jobs, "history_files": usage.Files, "history_bytes": usage.Bytes, "active_registered": len(active), "active_overflow_rejected": true, "archived_full_proof_unchanged": true, "sdk_quarantine_unchanged": true, "cold_fuse_bytes": len(original), "seal_erofs": true, "binding_version": completionBindingVersion, "ledger_reserved_bytes": store.Stats().ReservedBytes, "memory_peak_bytes": strings.TrimSpace(string(peak))}); err != nil {
		t.Fatal(err)
	}
	t.Log("HISTORY_REAL_GET_ONLY_COPY_ARCHIVED_SEAL_ACTIVE_CAPACITY_PASS")
}
