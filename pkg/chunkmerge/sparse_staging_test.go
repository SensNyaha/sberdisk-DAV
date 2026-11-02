package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func sparseFixture(t *testing.T, raw []byte, block int64) (string, SparseStageSpec) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private-sparse")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	spec := SparseStageSpec{Version: 1, Offset: 4096, Size: int64(len(raw)), SHA256: hex.EncodeToString(digest[:]), BlockBytes: block}
	if err := InitializeSparseStage(dir, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	return dir, spec
}
func sparseBlock(raw []byte, index int, block int64) []byte {
	start := int(int64(index) * block)
	end := start + int(block)
	if end > len(raw) {
		end = len(raw)
	}
	return raw[start:end]
}
func TestV56OutOfOrderSpoolReadyAndV54ReadOnlyRegistration(t *testing.T) {
	raw := bytes.Repeat([]byte("v56-piece-source"), 1100)
	dir, spec := sparseFixture(t, raw, 4096)
	// Final short block can be received first; only full coverage makes it ready.
	order := []int{4, 1, 0, 3, 2}
	spyDir := t.TempDir()
	if err := os.Chmod(spyDir, 0700); err != nil {
		t.Fatal(err)
	}
	store := &localStore{dir: spyDir}
	if err := os.WriteFile(store.file("ready-remote"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(spyDir, "job.json")
	if err := InitializeManifest(manifest, "movie.mkv", spec.Offset+spec.Size); err != nil {
		t.Fatal(err)
	}
	spy := &readOnlySpy{store: store}
	for j, i := range order {
		progress, err := PutSparseBlock(context.Background(), dir, i, sparseBlock(raw, i, spec.BlockBytes))
		if err != nil {
			t.Fatalf("piece %d: %v", i, err)
		}
		if progress.Ready != (j == len(order)-1) {
			t.Fatalf("premature ready after %d: %+v", i, progress)
		}
		if j == 0 {
			if progress.ReceivedBytes != sparseBlockLength(spec, i) || progress.Present != 1 ||
				len(progress.Missing) != len(order)-1 {
				t.Fatalf("wrong progress %+v", progress)
			}
		}
		if j < len(order)-1 {
			if _, err := RegisterSparseStage(context.Background(), manifest, dir, "ready-remote", spy, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
				t.Fatalf("incomplete stage reached cloud: %v", err)
			}
		}
	}
	complete, err := InspectSparseStage(context.Background(), dir)
	if err != nil || !complete.Ready || complete.ReceivedBytes != spec.Size || len(complete.Missing) != 0 {
		t.Fatalf("complete stage invalid %+v %v", complete, err)
	}
	got, err := RegisterSparseStage(context.Background(), manifest, dir, "ready-remote", spy, DefaultStageLimit)
	if err != nil || got.Offset != spec.Offset || got.Size != spec.Size ||
		got.SHA256 != spec.SHA256 || spy.verifies != 1 {
		t.Fatalf("registration failed: %+v %v", got, err)
	}
	_, err = RegisterSparseStage(context.Background(), manifest, dir, "ready-remote", spy, DefaultStageLimit)
	if err != nil || spy.verifies != 1 {
		t.Fatalf("duplicate changed cloud reads: %v readbacks=%d", err, spy.verifies)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 1 || m.Parts[0] != got {
		t.Fatalf("manifest invalid %+v %v", m, err)
	}
}
func TestV56WrongLastBlockRejectedBeforeCommitAndRetryWorks(t *testing.T) {
	raw := bytes.Repeat([]byte("n"), 4096*2+59)
	dir, spec := sparseFixture(t, raw, 4096)
	for _, i := range []int{0, 2} {
		if _, err := PutSparseBlock(context.Background(), dir, i, sparseBlock(raw, i, spec.BlockBytes)); err != nil {
			t.Fatal(err)
		}
	}
	bad := bytes.Repeat([]byte("x"), 4096)
	if _, err := PutSparseBlock(context.Background(), dir, 1, bad); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("incorrect overall hash accepted: %v", err)
	}
	if _, err := os.Stat(sparseBlockPath(dir, 1)); !os.IsNotExist(err) {
		t.Fatalf("wrong last block published: %v", err)
	}
	p, err := InspectSparseStage(context.Background(), dir)
	if err != nil || p.Ready || len(p.Missing) != 1 || p.Missing[0] != 1 {
		t.Fatalf("bad stage %+v %v", p, err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 1, sparseBlock(raw, 1, spec.BlockBytes)); err != nil {
		t.Fatal(err)
	}
}
func TestV56DuplicateIdenticalAllowedDifferentRejected(t *testing.T) {
	raw := bytes.Repeat([]byte("a"), 8192)
	dir, spec := sparseFixture(t, raw, 4096)
	data := sparseBlock(raw, 1, spec.BlockBytes)
	if _, err := PutSparseBlock(context.Background(), dir, 1, data); err != nil {
		t.Fatal(err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 1, data); err != nil {
		t.Fatalf("identical retry rejected: %v", err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 1, bytes.Repeat([]byte("b"), 4096)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("conflicting retransmission accepted: %v", err)
	}
	p, err := InspectSparseStage(context.Background(), dir)
	if err != nil || p.Present != 1 || p.ReceivedBytes != 4096 {
		t.Fatalf("double count: %+v %v", p, err)
	}
}
func TestV56CrashTempIsDiscardedAndNoProgressInvented(t *testing.T) {
	raw := bytes.Repeat([]byte("t"), 8192)
	dir, _ := sparseFixture(t, raw, 4096)
	if err := os.WriteFile(sparseTempPath(dir), []byte("uncommitted"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := InspectSparseStage(context.Background(), dir)
	if err != nil || before.Present != 0 || before.Ready {
		t.Fatalf("orphan counted %+v %v", before, err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 1, raw[4096:]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sparseTempPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("orphan still present: %v", err)
	}
	after, err := InspectSparseStage(context.Background(), dir)
	if err != nil || after.Present != 1 || after.ReceivedBytes != 4096 {
		t.Fatalf("bad after recovery %+v %v", after, err)
	}
}
func TestV56CorruptCommittedBlockIsNotRegistrable(t *testing.T) {
	raw := bytes.Repeat([]byte("c"), 8192)
	dir, _ := sparseFixture(t, raw, 4096)
	for _, i := range []int{1, 0} {
		if _, err := PutSparseBlock(context.Background(), dir, i, sparseBlock(raw, i, 4096)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(sparseBlockPath(dir, 0), bytes.Repeat([]byte("x"), 4096), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSparseStage(context.Background(), dir); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("tampered complete stage accepted: %v", err)
	}
}
func TestV56RejectBoundsAndMaliciousMetadata(t *testing.T) {
	raw := bytes.Repeat([]byte("B"), 8192)
	dir, _ := sparseFixture(t, raw, 4096)
	for _, tt := range []struct {
		index int
		data  []byte
	}{
		{-1, raw[:4096]}, {2, raw[:4096]}, {0, nil},
		{0, raw[:2]}, {0, make([]byte, MaxFragmentBytes+1)},
	} {
		if _, err := PutSparseBlock(context.Background(), dir, tt.index, tt.data); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid fragment accepted: index=%d length=%d err=%v", tt.index, len(tt.data), err)
		}
	}
	if err := os.WriteFile(sparseSpecPath(dir), []byte(`{"version":1,"size":1234,"offset":0,"sha256":"bad","block_bytes":4096}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSparseStage(context.Background(), dir); !errors.Is(err, ErrInvalid) {
		t.Fatalf("corrupted spec accepted: %v", err)
	}
}
func TestV56RejectUnsafeStageSymlinkAndUncommittedTemp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix symlink policies tested on Linux")
	}
	raw := bytes.Repeat([]byte("s"), 8192)
	dir, _ := sparseFixture(t, raw, 4096)
	external := filepath.Join(dir, "external")
	if err := os.WriteFile(external, []byte("danger"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, sparseTempPath(dir)); err != nil {
		t.Fatal(err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 0, raw[:4096]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("symlink temp accepted: %v", err)
	}
	unchanged, err := os.ReadFile(external)
	if err != nil || string(unchanged) != "danger" {
		t.Fatalf("symlink target touched: %v", err)
	}
}
func TestV56HardProcessExitRetainsPublishedBlock(t *testing.T) {
	const marker = "V56_RANDOM_BLOCK_EXIT"
	if dir := os.Getenv(marker); dir != "" {
		raw := bytes.Repeat([]byte("p"), 4096)
		if _, err := PutSparseBlock(context.Background(), dir, 1, raw); err != nil {
			os.Exit(77)
		}
		os.Exit(0)
	}
	raw := bytes.Repeat([]byte("p"), 8192)
	dir, _ := sparseFixture(t, raw, 4096)
	cmd := exec.Command(os.Args[0], "-test.run=^TestV56HardProcessExitRetainsPublishedBlock$")
	cmd.Env = append(os.Environ(), marker+"="+dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child failed: %v %s", err, output)
	}
	p, err := InspectSparseStage(context.Background(), dir)
	if err != nil || p.Present != 1 || len(p.Missing) != 1 || p.Missing[0] != 0 {
		t.Fatalf("block did not survive process exit: %+v %v", p, err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 0, raw[:4096]); err != nil {
		t.Fatal(err)
	}
}
func TestV56ConcurrentWritersSerializeAndIdempotence(t *testing.T) {
	raw := bytes.Repeat([]byte("q"), 8192)
	dir, _ := sparseFixture(t, raw, 4096)
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := PutSparseBlock(context.Background(), dir, 0, raw[:4096])
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	won, busy := 0, 0
	for err := range results {
		if err == nil {
			won++
		} else if errors.Is(err, ErrManifestBusy) {
			busy++
		} else {
			t.Fatalf("unexpected concurrency error: %v", err)
		}
	}
	if won < 1 || won > 2 || won+busy != 2 {
		t.Fatalf("unserialized failure: accepted=%d busy=%d", won, busy)
	}
	p, err := InspectSparseStage(context.Background(), dir)
	if err != nil || p.Present != 1 {
		t.Fatalf("lost block: %+v %v", p, err)
	}
}
func TestV56SparseGuardExcludesCompetingOperations(t *testing.T) {
	raw := bytes.Repeat([]byte("g"), 8192)
	dir, _ := sparseFixture(t, raw, 4096)
	lock, err := AcquireManifestLock(sparseGuard(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 0, raw[:4096]); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("lock ignored: %v", err)
	}
	if _, err := InspectSparseStage(context.Background(), dir); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("inspect ignored lock: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestV56SixteenMiBOfflineReverseOrderNoFullFileDuplication(t *testing.T) {
	const total = 16 << 20
	raw := bytes.Repeat([]byte("chunk-"), total/6+1)
	raw = raw[:total]
	dir, spec := sparseFixture(t, raw, 256<<10)
	for i := sparseBlockCount(spec) - 1; i >= 0; i-- {
		if _, err := PutSparseBlock(context.Background(), dir, i, sparseBlock(raw, i, spec.BlockBytes)); err != nil {
			t.Fatalf("block %d failed: %v", i, err)
		}
	}
	progress, err := InspectSparseStage(context.Background(), dir)
	if err != nil || !progress.Ready || progress.ReceivedBytes != int64(len(raw)) {
		t.Fatalf("reverse-order stress did not complete: %+v %v", progress, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var used int64
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().IsRegular() {
			used += info.Size()
		}
	}
	if used > int64(len(raw))+(16<<10) {
		t.Fatalf("unexpected additional local file spool: used=%d expected<=%d", used, len(raw)+(16<<10))
	}
}
