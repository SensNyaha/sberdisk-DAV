package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func newIngestFixture(t *testing.T) (string, *localStore, Part, Part, Part) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s := &localStore{dir: dir}
	a := s.seed(t, "chunk0", 16<<10, 'a')
	b := s.seed(t, "chunk1", 16<<10, 'b')
	c := s.seed(t, "chunk2", 16<<10, 'c')
	b.Offset = a.Size
	c.Offset = a.Size + b.Size
	file := filepath.Join(dir, "job.json")
	if err := InitializeManifest(file, "movie.mkv", a.Size+b.Size+c.Size); err != nil {
		t.Fatal(err)
	}
	return file, s, a, b, c
}
func candidate(p Part) ChunkCandidate {
	return ChunkCandidate{ID: p.ID, Offset: p.Offset, Size: p.Size, ExpectedSHA256: p.SHA256}
}
func TestV54IngestOutOfOrderPersistsGapsAndCompletes(t *testing.T) {
	file, s, a, b, c := newIngestFixture(t)
	m, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	progress, err := m.Progress()
	if err != nil || progress.Parts != 0 || progress.RemainingBytes != m.Size || progress.Complete {
		t.Fatalf("bad empty manifest progress: %+v %v", progress, err)
	}
	spy := &readOnlySpy{store: s}
	got, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(c), 100<<20)
	if err != nil || got != c || spy.verifies != 1 {
		t.Fatalf("first chunk failed: %+v %v", got, err)
	}
	m, err = Load(file)
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Progress()
	if err != nil || p.Complete || p.VerifiedBytes != c.Size {
		t.Fatalf("gapped progress: %+v %v", p, err)
	}
	if _, err = PlanFinal(m.Parts, m.Size); !errors.Is(err, ErrInvalid) {
		t.Fatal("missing pieces accepted", err)
	}
	for _, part := range []Part{a, b} {
		if _, err = IngestVerifiedChunk(context.Background(), file, spy, candidate(part), 100<<20); err != nil {
			t.Fatal(err)
		}
	}
	m, err = Load(file)
	if err != nil {
		t.Fatal(err)
	}
	p, err = m.Progress()
	if err != nil || !p.Complete || p.RemainingBytes != 0 || p.Parts != 3 {
		t.Fatalf("incomplete: %+v %v", p, err)
	}
	if _, err = PlanFinal(m.Parts, m.Size); err != nil {
		t.Fatal("could not plan complete file", err)
	}
	if m.Parts[0] != a || m.Parts[1] != b || m.Parts[2] != c {
		t.Fatalf("unordered chunks: %+v", m.Parts)
	}
	if spy.verifies != 3 || spy.opens != 0 {
		t.Fatalf("unexpected cloud reads: %+v", spy)
	}
}
func TestV54IngestIsIdempotentWithoutSecondCloudRead(t *testing.T) {
	file, s, a, _, _ := newIngestFixture(t)
	spy := &readOnlySpy{store: s}
	for i := 0; i < 2; i++ {
		got, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(a), 100<<20)
		if err != nil || got != a {
			t.Fatalf("idempotent ingestion failed: %+v %v", got, err)
		}
	}
	if spy.verifies != 1 {
		t.Fatalf("duplicate chunk was re-downloaded %d times", spy.verifies)
	}
	m, err := Load(file)
	if err != nil || len(m.Parts) != 1 {
		t.Fatalf("duplicate manifest records: %+v %v", m, err)
	}
}
func TestV54IngestRejectsCorruptCloudObjectAndKeepsManifest(t *testing.T) {
	file, s, a, _, _ := newIngestFixture(t)
	if err := os.WriteFile(s.file(a.ID), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := IngestVerifiedChunk(context.Background(), file, &readOnlySpy{store: s}, candidate(a), 100<<20)
	if !errors.Is(err, ErrUnverified) {
		t.Fatalf("corrupted object accepted %v", err)
	}
	m, err := Load(file)
	if err != nil || len(m.Parts) != 0 {
		t.Fatalf("bad local commit %+v %v", m, err)
	}
}
func TestV54IngestRejectsOverlapDuplicateIDInvalidAndOversize(t *testing.T) {
	file, s, a, b, _ := newIngestFixture(t)
	spy := &readOnlySpy{store: s}
	if _, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(a), 100<<20); err != nil {
		t.Fatal(err)
	}
	cases := []ChunkCandidate{
		{ID: a.ID, Offset: b.Offset, Size: a.Size, ExpectedSHA256: a.SHA256},
		{ID: b.ID, Offset: 1, Size: b.Size, ExpectedSHA256: b.SHA256},
		{ID: b.ID, Offset: a.Offset, Size: b.Size, ExpectedSHA256: b.SHA256},
		{ID: b.ID, Offset: b.Offset, Size: b.Size, ExpectedSHA256: "BAD"},
		{ID: b.ID, Offset: b.Offset, Size: 0, ExpectedSHA256: b.SHA256},
		{ID: b.ID, Offset: b.Offset, Size: b.Size + 100000, ExpectedSHA256: b.SHA256},
	}
	for i, c := range cases {
		if _, err := IngestVerifiedChunk(context.Background(), file, spy, c, 100<<20); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid proposal #%d accepted: %v", i, err)
		}
	}
	if _, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(b), 1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("over-budget read allowed: %v", err)
	}
	if spy.verifies != 1 {
		t.Fatalf("invalid input reached cloud: %d", spy.verifies)
	}
	m, err := Load(file)
	if err != nil || len(m.Parts) != 1 {
		t.Fatalf("manifest changed %+v %v", m, err)
	}
}
func TestV54IngestPendingIntentAndLockBlockNewData(t *testing.T) {
	file, s, a, b, _ := newIngestFixture(t)
	if _, err := IngestVerifiedChunk(context.Background(), file, &readOnlySpy{store: s}, candidate(a), 100<<20); err != nil {
		t.Fatal(err)
	}
	m, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	g, err := PlanFinalAt(m.Parts, 0, a.Size)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BeginIntent(file, m, "compact", "new-aggregate", g); err != nil {
		t.Fatal(err)
	}
	spy := &readOnlySpy{store: s}
	if _, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(b), 100<<20); !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("pending marker ignored: %v", err)
	}
	if spy.verifies != 0 {
		t.Fatal("pending allowed network read")
	}
	if err := os.Remove(file + ".pending"); err != nil {
		t.Fatal(err)
	} // test-only cleanup; no upload began
	lock, err := AcquireManifestLock(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(b), 100<<20); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("active writer ignored: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(b), 100<<20); err != nil {
		t.Fatal(err)
	}
}
func TestV54IngestCanceledAndMissingSource(t *testing.T) {
	file, s, a, _, _ := newIngestFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	spy := &readOnlySpy{store: s}
	if _, err := IngestVerifiedChunk(ctx, file, spy, candidate(a), 100<<20); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored %v", err)
	}
	if spy.verifies != 0 {
		t.Fatal("network after cancellation")
	}
	if err := os.Remove(s.file(a.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(a), 100<<20); !errors.Is(err, ErrUnverified) {
		t.Fatalf("missing source accepted %v", err)
	}
	m, err := Load(file)
	if err != nil || len(m.Parts) != 0 {
		t.Fatalf("manifest mutated %+v %v", m, err)
	}
}
func TestV54InitRefusesOverwrite(t *testing.T) {
	file, _, _, _, _ := newIngestFixture(t)
	if err := InitializeManifest(file, "other.mkv", 10); !errors.Is(err, ErrInvalid) {
		t.Fatalf("overwrote existing job: %v", err)
	}
	if err := InitializeManifest(filepath.Join(filepath.Dir(file), "bad.json"), "../unsafe", 10); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid name accepted: %v", err)
	}
	m, err := Load(file)
	if err != nil || m.Name != "movie.mkv" {
		t.Fatalf("existing metadata changed %+v %v", m, err)
	}
}
func TestV54IngestionSurvivesOSProcessExit(t *testing.T) {
	const flag = "V54_CHILD_INGEST"
	if f := os.Getenv(flag); f != "" {
		m, err := Load(f)
		if err != nil {
			os.Exit(81)
		}
		if len(m.Parts) != 0 {
			os.Exit(82)
		}
		s := &localStore{dir: filepath.Dir(f)}
		data, err := os.Open(s.file("chunk0"))
		if err != nil {
			os.Exit(83)
		}
		bytes, err := io.ReadAll(data)
		_ = data.Close()
		if err != nil {
			os.Exit(84)
		}
		_ = bytes
		// Child receives a trusted hash through its own local test fixture.
		// Parent can validate that a complete verified record survived exit.
		sum := sha256.Sum256(bytes)
		_, err = IngestVerifiedChunk(context.Background(), f, s, ChunkCandidate{
			ID: "chunk0", Offset: 0, Size: int64(len(bytes)), ExpectedSHA256: hex.EncodeToString(sum[:]),
		}, 100<<20)
		if err != nil {
			os.Exit(85)
		}
		os.Exit(0)
	}
	file, s, a, _, _ := newIngestFixture(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestV54IngestionSurvivesOSProcessExit$")
	cmd.Env = append(os.Environ(), flag+"="+file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("crashed child ingestion %v: %s", err, out)
	}
	m, err := Load(file)
	if err != nil || len(m.Parts) != 1 || m.Parts[0] != a {
		t.Fatalf("durability failed %+v %v", m, err)
	}
	spy := &readOnlySpy{store: s}
	if _, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(a), 100<<20); err != nil || spy.verifies != 0 {
		t.Fatalf("restart not idempotent %v", err)
	}
}

type crashAfterVerifiedStore struct{ store *localStore }

func (s *crashAfterVerifiedStore) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	return s.store.Open(ctx, id)
}
func (s *crashAfterVerifiedStore) Verify(ctx context.Context, id string, size int64, digest string) error {
	err := s.store.Verify(ctx, id, size, digest)
	if err != nil {
		return err
	}
	os.Exit(0) // crash in precise gap: remote SHA256 verified, before SaveAtomic
	return nil
}
func TestV54ProcessCrashAfterReadbackBeforeManifestCommit(t *testing.T) {
	const flag = "V54_CHILD_CRASH_PRECOMMIT"
	if f := os.Getenv(flag); f != "" {
		source := filepath.Join(filepath.Dir(f), "chunk0")
		raw, err := os.ReadFile(source)
		if err != nil {
			os.Exit(88)
		}
		hash := sha256.Sum256(raw)
		store := &crashAfterVerifiedStore{store: &localStore{dir: filepath.Dir(f)}}
		_, _ = IngestVerifiedChunk(context.Background(), f, store, ChunkCandidate{
			ID: "chunk0", Offset: 0, Size: int64(len(raw)), ExpectedSHA256: hex.EncodeToString(hash[:]),
		}, 100<<20)
		os.Exit(89) // unexpected return
	}
	file, s, a, _, _ := newIngestFixture(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestV54ProcessCrashAfterReadbackBeforeManifestCommit$")
	cmd.Env = append(os.Environ(), flag+"="+file)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child did not hit simulated crash: %v %s", err, output)
	}
	manifest, err := Load(file)
	if err != nil || len(manifest.Parts) != 0 {
		t.Fatalf("unexpected pre-crash commit %+v %v", manifest, err)
	}
	spy := &readOnlySpy{store: s}
	if _, err := IngestVerifiedChunk(context.Background(), file, spy, candidate(a), 100<<20); err != nil {
		t.Fatalf("restart failed after precommit crash: %v", err)
	}
	if spy.verifies != 1 {
		t.Fatal("restart did not independently verify remote content")
	}
	manifest, err = Load(file)
	if err != nil || len(manifest.Parts) != 1 || manifest.Parts[0] != a {
		t.Fatalf("recovery manifest invalid %+v %v", manifest, err)
	}
}
