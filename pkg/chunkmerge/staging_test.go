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
	"testing"
)

func stageFixture(t *testing.T, raw []byte) (string, StageSpec) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	spec := StageSpec{Offset: 4096, Size: int64(len(raw)), SHA256: hex.EncodeToString(digest[:])}
	if err := InitializeStage(dir, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	return dir, spec
}
func TestV55StageCrashResumeAndRegisterViaV54(t *testing.T) {
	raw := bytes.Repeat([]byte("block-A-block-B-"), 32000)
	dir, spec := stageFixture(t, raw)
	midpoint := len(raw) / 2
	p, err := AppendStageFragment(context.Background(), dir, 0, raw[:midpoint])
	if err != nil || p.Ready || p.Written != int64(midpoint) {
		t.Fatalf("first fragment: %+v %v", p, err)
	}
	// Reopen from scratch, as a new process would.
	p, err = InspectStage(dir)
	if err != nil || p.Written != int64(midpoint) || p.Ready {
		t.Fatalf("resume state: %+v %v", p, err)
	}
	p, err = AppendStageFragment(context.Background(), dir, int64(midpoint), raw[midpoint:])
	if err != nil || !p.Ready || p.SHA256 != spec.SHA256 {
		t.Fatalf("final fragment: %+v %v", p, err)
	}
	// Repeated append MUST NOT silently replace confirmed bytes.
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ready stage mutated: %v", err)
	}
	localDir := t.TempDir()
	if err := os.Chmod(localDir, 0700); err != nil {
		t.Fatal(err)
	}
	store := &localStore{dir: localDir}
	if err := os.WriteFile(store.file("cloud-ready"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(localDir, "job.json")
	if err := InitializeManifest(manifest, "movie.mkv", spec.Offset+spec.Size); err != nil {
		t.Fatal(err)
	}
	spy := &readOnlySpy{store: store}
	result, err := RegisterStagedChunk(context.Background(), manifest, dir, "cloud-ready", spy, DefaultStageLimit)
	if err != nil || result.ID != "cloud-ready" || result.Offset != spec.Offset ||
		result.Size != spec.Size || result.SHA256 != spec.SHA256 {
		t.Fatalf("read-only register: %+v %v", result, err)
	}
	if spy.verifies != 1 || spy.opens != 0 {
		t.Fatalf("unexpected cloud operations: %+v", spy)
	}
	// Register-after-crash is idempotent; provider GET is NOT repeated.
	if _, err := RegisterStagedChunk(context.Background(), manifest, dir, "cloud-ready", spy, DefaultStageLimit); err != nil || spy.verifies != 1 {
		t.Fatalf("duplicate readback: %v verifies=%d", err, spy.verifies)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 1 || m.Parts[0] != result {
		t.Fatalf("incorrect durable manifest: %+v %v", m, err)
	}
}
func TestV55BadFinalHashRetainsCommittedPrefix(t *testing.T) {
	raw := bytes.Repeat([]byte("abc123"), 500)
	dir, _ := stageFixture(t, raw)
	first := raw[:500]
	if _, err := AppendStageFragment(context.Background(), dir, 0, first); err != nil {
		t.Fatal(err)
	}
	wrong := bytes.Repeat([]byte("x"), len(raw)-len(first))
	if _, err := AppendStageFragment(context.Background(), dir, int64(len(first)), wrong); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("wrong finished checksum accepted: %v", err)
	}
	p, err := InspectStage(dir)
	if err != nil || p.Written != int64(len(first)) || p.UncommittedBytes != 0 {
		t.Fatalf("staging changed on failure: %+v %v", p, err)
	}
	p, err = AppendStageFragment(context.Background(), dir, int64(len(first)), raw[len(first):])
	if err != nil || !p.Ready {
		t.Fatalf("could not recover with correct fragment: %+v %v", p, err)
	}
}
func TestV55ExtraCrashTailIsNotTrustedAndIsTruncatedOnAppend(t *testing.T) {
	raw := bytes.Repeat([]byte("crash!"), 400)
	dir, _ := stageFixture(t, raw)
	half := len(raw) / 2
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw[:half]); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(stageData(dir), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(bytes.Repeat([]byte{'?'}, 100)); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	p, err := InspectStage(dir)
	if err != nil || p.UncommittedBytes != 100 || p.Ready {
		t.Fatalf("uncommitted bytes incorrectly trusted: %+v %v", p, err)
	}
	p, err = AppendStageFragment(context.Background(), dir, int64(half), raw[half:])
	if err != nil || !p.Ready || p.UncommittedBytes != 0 {
		t.Fatalf("failed to truncate and resume: %+v %v", p, err)
	}
	actual, err := os.ReadFile(stageData(dir))
	if err != nil || !bytes.Equal(actual, raw) {
		t.Fatalf("crash recovery corrupted chunk: %v", err)
	}
}
func TestV55CorruptPrefixMustNeverAppendOrRegister(t *testing.T) {
	raw := bytes.Repeat([]byte("a"), 900)
	dir, _ := stageFixture(t, raw)
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw[:200]); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(stageData(dir), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte("BAD"), 0); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 200, raw[200:]); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corruption not caught: %v", err)
	}
	if _, err := InspectStage(dir); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupted prefix accepted: %v", err)
	}
}
func TestV55RejectsWeakSpecOffsetsAndResourceOverruns(t *testing.T) {
	raw := bytes.Repeat([]byte("a"), 4096)
	dir, _ := stageFixture(t, raw)
	digest := sha256.Sum256(raw)
	for i, spec := range []StageSpec{
		{Offset: 0, Size: 0, SHA256: hex.EncodeToString(digest[:])},
		{Offset: -1, Size: 100, SHA256: hex.EncodeToString(digest[:])},
		{Offset: 0, Size: DefaultStageLimit + 1, SHA256: hex.EncodeToString(digest[:])},
		{Offset: 0, Size: 100, SHA256: "not-a-sha"},
	} {
		other := filepath.Join(t.TempDir(), "empty")
		if err := os.Mkdir(other, 0700); err != nil {
			t.Fatal(err)
		}
		if err := InitializeStage(other, spec, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid stage %d accepted: %v", i, err)
		}
	}
	if err := InitializeStage(dir, StageSpec{Size: 100, SHA256: hex.EncodeToString(digest[:])}, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
		t.Fatalf("recreated existing stage: %v", err)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 0, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty fragment accepted: %v", err)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 0, make([]byte, MaxFragmentBytes+1)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("too big fragment accepted: %v", err)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 1, raw[:10]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("out of order accepted: %v", err)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw[:100]); err != nil {
		t.Fatal(err)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw[:100]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("replayed fragment accepted: %v", err)
	}
}
func TestV55StageGuardAndCancellation(t *testing.T) {
	raw := bytes.Repeat([]byte("a"), 100)
	dir, _ := stageFixture(t, raw)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AppendStageFragment(ctx, dir, 0, raw); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	lock, err := AcquireManifestLock(stageGuard(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("held stage lock ignored: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw); err != nil {
		t.Fatal(err)
	}
}
func TestV55SymlinkStagingDataRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink and Unix permission validation require Linux")
	}
	raw := bytes.Repeat([]byte("b"), 100)
	dir, _ := stageFixture(t, raw)
	backup := stageData(dir) + ".original"
	if err := os.Rename(stageData(dir), backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(backup, stageData(dir)); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectStage(dir); !errors.Is(err, ErrInvalid) {
		t.Fatalf("symlink data accepted: %v", err)
	}
}
func TestV55StageHardExitRetainsDurableProgress(t *testing.T) {
	const marker = "V55_STAGE_PROCESS_EXIT"
	if dir := os.Getenv(marker); dir != "" {
		payload := bytes.Repeat([]byte("Z"), 200)
		if _, err := AppendStageFragment(context.Background(), dir, 0, payload); err != nil {
			os.Exit(63)
		}
		os.Exit(0)
	}
	raw := bytes.Repeat([]byte("Z"), 400)
	dir, _ := stageFixture(t, raw)
	cmd := exec.Command(os.Args[0], "-test.run=^TestV55StageHardExitRetainsDurableProgress$")
	cmd.Env = append(os.Environ(), marker+"="+dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stage child failed: %v %s", err, output)
	}
	p, err := InspectStage(dir)
	if err != nil || p.Written != 200 || p.Ready {
		t.Fatalf("progress lost: %+v %v", p, err)
	}
	p, err = AppendStageFragment(context.Background(), dir, 200, raw[200:])
	if err != nil || !p.Ready {
		t.Fatalf("resume failed: %+v %v", p, err)
	}
}

func TestV55IncompleteStageNeverReachesCloud(t *testing.T) {
	raw := bytes.Repeat([]byte("I"), 1000)
	dir, spec := stageFixture(t, raw)
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw[:500]); err != nil {
		t.Fatal(err)
	}
	manifestDir := t.TempDir()
	if err := os.Chmod(manifestDir, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(manifestDir, "job.json")
	if err := InitializeManifest(manifest, "chunk.bin", spec.Offset+spec.Size); err != nil {
		t.Fatal(err)
	}
	s := &localStore{dir: manifestDir}
	spy := &readOnlySpy{store: s}
	_, err := RegisterStagedChunk(context.Background(), manifest, dir, "cloud-file", spy, DefaultStageLimit)
	if !errors.Is(err, ErrInvalid) || spy.verifies != 0 {
		t.Fatalf("incomplete stage reached cloud: %v %d", err, spy.verifies)
	}
	if _, err := AppendStageFragment(context.Background(), dir, 500, raw[500:]); err != nil {
		t.Fatal(err)
	}
	// A compaction pending marker must stop registration without any GET.
	if err := os.WriteFile(manifest+".pending", []byte("uncertain"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = RegisterStagedChunk(context.Background(), manifest, dir, "cloud-file", spy, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) || spy.verifies != 0 {
		t.Fatalf("pending barrier bypassed: %v %d", err, spy.verifies)
	}
}

func TestV55CloudDigestMismatchRetainsStageAndManifest(t *testing.T) {
	raw := bytes.Repeat([]byte("EXPECTED"), 200)
	dir, spec := stageFixture(t, raw)
	if _, err := AppendStageFragment(context.Background(), dir, 0, raw); err != nil {
		t.Fatal(err)
	}
	cloudDir := t.TempDir()
	if err := os.Chmod(cloudDir, 0700); err != nil {
		t.Fatal(err)
	}
	store := &localStore{dir: cloudDir}
	if err := os.WriteFile(store.file("cloud-file"), bytes.Repeat([]byte("BADBYTES"), 200), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(cloudDir, "manifest.json")
	if err := InitializeManifest(manifest, "movie.mkv", spec.Offset+spec.Size); err != nil {
		t.Fatal(err)
	}
	spy := &readOnlySpy{store: store}
	_, err := RegisterStagedChunk(context.Background(), manifest, dir, "cloud-file", spy, DefaultStageLimit)
	if !errors.Is(err, ErrUnverified) || spy.verifies != 1 {
		t.Fatalf("cloud checksum mismatch accepted: %v reads=%d", err, spy.verifies)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 0 {
		t.Fatalf("invalid manifest commit: %+v %v", m, err)
	}
	p, err := InspectStage(dir)
	if err != nil || !p.Ready || p.Written != spec.Size {
		t.Fatalf("staged data lost after remote failure: %+v %v", p, err)
	}
}
