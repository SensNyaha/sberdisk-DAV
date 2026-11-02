package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const testStageRoot = "/_go_sberdisk_rwtest_v58offline1234"
const testStageTarget = testStageRoot + "/prepared-chunk-000.bin"

var errMockAcceptedThenLostReply = errors.New("mock transport response lost")

type stageMockStore struct {
	objects         map[string][]byte
	uploads         int
	verifies        int
	acceptAndFail   bool
	corruptReadback bool
}

func (s *stageMockStore) Upload(_ context.Context, id string, size int64, r io.Reader) (string, error) {
	s.uploads++
	if _, present := s.objects[id]; present {
		return "", ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil {
		return "", err
	}
	if int64(len(data)) != size {
		return "", ErrInvalid
	}
	s.objects[id] = data
	if s.acceptAndFail {
		return "", errMockAcceptedThenLostReply
	}
	return id, nil
}
func (s *stageMockStore) Open(_ context.Context, id string) (io.ReadCloser, error) {
	b, exists := s.objects[id]
	if !exists {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}
func (s *stageMockStore) Verify(_ context.Context, id string, size int64, digest string) error {
	s.verifies++
	b, exists := s.objects[id]
	if !exists {
		return os.ErrNotExist
	}
	if s.corruptReadback {
		return ErrUnverified
	}
	h := sha256.Sum256(b)
	if int64(len(b)) != size || hex.EncodeToString(h[:]) != digest {
		return ErrUnverified
	}
	return nil
}

func stageUploadFixture(t *testing.T) (string, string, []byte, SparseStageSpec, *stageMockStore) {
	t.Helper()
	raw := bytes.Repeat([]byte("secure-v58-data"), 1234)
	stage, spec := sparseFixture(t, raw, 4096)
	for i := sparseBlockCount(spec) - 1; i >= 0; i-- {
		if _, err := PutSparseBlock(context.Background(), stage, i, sparseBlock(raw, i, spec.BlockBytes)); err != nil {
			t.Fatal(err)
		}
	}
	private := t.TempDir()
	if err := os.Chmod(private, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(private, "manifest.json")
	if err := InitializeManifest(manifest, "movie.mkv", spec.Offset+spec.Size+3000); err != nil {
		t.Fatal(err)
	}
	return manifest, stage, raw, spec, &stageMockStore{objects: make(map[string][]byte)}
}
func TestV58HappyPathIntentUploadIndependentVerifyAndCommit(t *testing.T) {
	manifest, stage, raw, spec, store := stageUploadFixture(t)
	got, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit)
	if err != nil {
		t.Fatal(err)
	}
	if got.Offset != spec.Offset || got.Size != spec.Size || got.SHA256 != spec.SHA256 ||
		got.ID != testStageTarget || got.Level != 0 || !got.Verified {
		t.Fatalf("wrong committed result %+v", got)
	}
	if store.uploads != 1 || store.verifies != 1 || !bytes.Equal(store.objects[testStageTarget], raw) {
		t.Fatalf("unexpected mutation or readback uploads=%d verifies=%d", store.uploads, store.verifies)
	}
	if _, err := os.Lstat(intentPath(manifest)); !os.IsNotExist(err) {
		t.Fatalf("intent not cleared after verification: %v", err)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 1 || m.Parts[0] != got {
		t.Fatalf("invalid manifest %+v %v", m, err)
	}
	if _, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate cloud upload attempted: %v", err)
	}
	if store.uploads != 1 {
		t.Fatal("duplicate hit provider")
	}
}
func TestV58AmbiguousResponseQuarantinesAcrossRestartAndRecoversReadOnly(t *testing.T) {
	manifest, stage, _, spec, store := stageUploadFixture(t)
	store.acceptAndFail = true
	_, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("ambiguous upload did not quarantine: %v", err)
	}
	pending, err := InspectIntent(manifest)
	if err != nil || pending.Mode != "stage-upload" || pending.SHA256 != spec.SHA256 {
		t.Fatalf("bad durable pending: %+v %v", pending, err)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 0 {
		t.Fatalf("premature commit %+v %v", m, err)
	}
	// A new invocation must NOT issue another POST while .pending exists.
	store.acceptAndFail = false
	_, err = UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) || store.uploads != 1 {
		t.Fatalf("duplicate provider POST: %v count=%d", err, store.uploads)
	}
	got, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, store, DefaultStageLimit)
	if err != nil || got.ID != testStageTarget || store.uploads != 1 || store.verifies != 1 {
		t.Fatalf("read-only recovery failed %+v %v uploads=%d verifies=%d", got, err, store.uploads, store.verifies)
	}
	if _, err := os.Stat(intentPath(manifest)); !os.IsNotExist(err) {
		t.Fatalf("pending not released: %v", err)
	}
}
func TestV58MissingOrBadCloudDuringReconcileKeepsPending(t *testing.T) {
	manifest, stage, raw, spec, store := stageUploadFixture(t)
	store.acceptAndFail = true
	_, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) {
		t.Fatal(err)
	}
	delete(store.objects, testStageTarget)
	if _, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, store, DefaultStageLimit); !errors.Is(err, ErrUnverified) {
		t.Fatalf("missing cloud accepted: %v", err)
	}
	store.objects[testStageTarget] = []byte("bad")
	if _, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, store, DefaultStageLimit); !errors.Is(err, ErrUnverified) {
		t.Fatalf("corrupt cloud accepted: %v", err)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 0 {
		t.Fatalf("unverified result persisted %+v %v", m, err)
	}
	if _, err := InspectIntent(manifest); err != nil {
		t.Fatalf("pending incorrectly deleted: %v", err)
	}
	store.objects[testStageTarget] = raw
	got, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, store, DefaultStageLimit)
	if err != nil || got.SHA256 != spec.SHA256 {
		t.Fatalf("reconciliation failed: %+v %v", got, err)
	}
}
func TestV58IndependentReadbackFailureKeepsPending(t *testing.T) {
	manifest, stage, _, _, store := stageUploadFixture(t)
	store.corruptReadback = true
	_, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) || !errors.Is(err, ErrUnverified) {
		t.Fatalf("unverified upload incorrectly released intent: %v", err)
	}
	store.corruptReadback = false
	part, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, store, DefaultStageLimit)
	if err != nil || !part.Verified || store.uploads != 1 || store.verifies != 2 {
		t.Fatalf("failed safe recovery %+v %v", part, err)
	}
}
func TestV58RejectStageNotReadyAndBadCloudTargetsBeforePOST(t *testing.T) {
	manifest, stage, raw, _, store := stageUploadFixture(t)
	for _, target := range []string{"", "unsafe.bin", "/personal/file.bin", testStageRoot + "/../evil",
		"/_go_sberdisk_rwtest_short/file", testStageRoot + "/nested/file", testStageRoot} {
		_, err := UploadSparseStage(context.Background(), manifest, stage, target, testStageRoot, store, DefaultStageLimit)
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad target %q accepted: %v", target, err)
		}
	}
	if store.uploads != 0 {
		t.Fatal("bad target hit cloud")
	}
	if _, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, 1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("over-budget upload accepted: %v", err)
	}
	os.Remove(sparseBlockPath(stage, 0)) // test-only missing local chunk
	if _, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
		t.Fatalf("incomplete source reached cloud: %v", err)
	}
	_ = raw
	if store.uploads != 0 {
		t.Fatal("cloud POST after invalid source")
	}
	if _, err := os.Stat(intentPath(manifest)); !os.IsNotExist(err) {
		t.Fatalf("invalid source created intent: %v", err)
	}
}
func TestV58ReconcileBlocksWhenSourceChangesOrBudgetExceeded(t *testing.T) {
	manifest, stage, _, spec, store := stageUploadFixture(t)
	store.acceptAndFail = true
	_, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) {
		t.Fatal(err)
	}
	if _, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, store, spec.Size-1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("over-budget reconcile accessed cloud: %v", err)
	}
	previousChecks := store.verifies
	if err := os.WriteFile(sparseBlockPath(stage, 0), bytes.Repeat([]byte{'x'}, 4096), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, store, DefaultStageLimit); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("modified stage accepted: %v", err)
	}
	if store.verifies != previousChecks {
		t.Fatal("corrupt local source triggered cloud GET")
	}
}
func TestV58CommittedManifestRecoveredWithoutCloudRetry(t *testing.T) {
	manifest, _, _, spec, store := stageUploadFixture(t)
	lock, err := AcquireManifestLock(manifest)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load(manifest)
	if err != nil {
		t.Fatal(err)
	}
	p := Part{ID: testStageTarget, Offset: spec.Offset, Size: spec.Size, SHA256: spec.SHA256, Verified: true}
	_, err = createStageUploadIntent(manifest, m, p)
	if err != nil {
		t.Fatal(err)
	}
	m.Parts = []Part{p}
	if err := SaveAtomic(manifest, m); err != nil {
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	// Crash in the gap between SaveAtomic and removing .pending.
	recovered, err := RecoverCommittedIntent(manifest)
	if err != nil || !recovered {
		t.Fatalf("local-only recovery failed: %t %v", recovered, err)
	}
	if store.uploads != 0 || store.verifies != 0 {
		t.Fatal("recovery unexpectedly accessed cloud")
	}
}
func TestV58SecondUploadBlocksAndReconcileCannotOperateOnCompaction(t *testing.T) {
	manifest, stage, _, _, store := stageUploadFixture(t)
	store.acceptAndFail = true
	if _, err := UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit); !errors.Is(err, ErrPendingOperation) {
		t.Fatal(err)
	}
	if _, err := ReconcilePendingBounded(context.Background(), manifest, store, 4096, DefaultStageLimit); !errors.Is(err, ErrInvalid) {
		t.Fatalf("general compaction reconcile accepted stage-upload: %v", err)
	}
	if _, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, store, 1); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if store.uploads != 1 {
		t.Fatal(fmt.Sprintf("extra upload called %d times", store.uploads))
	}
}

type stageExitStore struct {
	remoteFile string
	hardExit   bool
}

func (s *stageExitStore) Upload(_ context.Context, _ string, size int64, r io.Reader) (string, error) {
	f, err := os.OpenFile(s.remoteFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	n, err := io.CopyN(f, r, size)
	if err != nil {
		_ = f.Close()
		return "", err
	}
	if n != size {
		_ = f.Close()
		return "", ErrInvalid
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if s.hardExit {
		os.Exit(0)
	} // emulate power loss after full remote acceptance
	return testStageTarget, nil
}
func (s *stageExitStore) Verify(_ context.Context, _ string, size int64, expected string) error {
	b, err := os.ReadFile(s.remoteFile)
	if err != nil {
		return err
	}
	h := sha256.Sum256(b)
	if int64(len(b)) != size || hex.EncodeToString(h[:]) != expected {
		return ErrUnverified
	}
	return nil
}
func (s *stageExitStore) Open(_ context.Context, _ string) (io.ReadCloser, error) {
	return os.Open(s.remoteFile)
}
func TestV58HardProcessExitAfterRemoteAcceptanceBeforeManifestCommit(t *testing.T) {
	const manifestEnv = "V58_HARD_EXIT_MANIFEST"
	if manifest := os.Getenv(manifestEnv); manifest != "" {
		stage := os.Getenv("V58_HARD_EXIT_STAGE")
		remote := os.Getenv("V58_HARD_EXIT_REMOTE")
		store := &stageExitStore{remoteFile: remote, hardExit: true}
		_, _ = UploadSparseStage(context.Background(), manifest, stage, testStageTarget, testStageRoot, store, DefaultStageLimit)
		os.Exit(93) // should never happen if remote was accepted
	}
	manifest, stage, raw, _, _ := stageUploadFixture(t)
	remote := filepath.Join(filepath.Dir(manifest), "remote-accepted.bin")
	child := exec.Command(os.Args[0], "-test.run=^TestV58HardProcessExitAfterRemoteAcceptanceBeforeManifestCommit$")
	child.Env = append(os.Environ(), manifestEnv+"="+manifest,
		"V58_HARD_EXIT_STAGE="+stage, "V58_HARD_EXIT_REMOTE="+remote)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child did not reach simulated hard exit: %v %s", err, output)
	}
	gotBytes, err := os.ReadFile(remote)
	if err != nil || !bytes.Equal(gotBytes, raw) {
		t.Fatalf("remote object not accepted before crash: %v", err)
	}
	intent, err := InspectIntent(manifest)
	if err != nil || intent.Mode != "stage-upload" {
		t.Fatalf("crash lost pending: %+v %v", intent, err)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 0 {
		t.Fatalf("premature manifest commit: %+v %v", m, err)
	}
	verified, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, testStageRoot, &stageExitStore{remoteFile: remote}, DefaultStageLimit)
	if err != nil || !verified.Verified || verified.ID != testStageTarget {
		t.Fatalf("crash recovery failed %+v %v", verified, err)
	}
}
