package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type unavailableBaseStore struct {
	OfflineStore
	forgottenKey string
	baseReads    int
}

func (s *unavailableBaseStore) Get(ctx context.Context, key string) ([]byte, error) {
	if key == s.forgottenKey {
		s.baseReads++
		return nil, os.ErrNotExist
	}
	return s.OfflineStore.Get(ctx, key)
}

func TestStagedWholeBlockUsesJournalWithoutReadingOldGeneration(t *testing.T) {
	const block = 4096
	ctx := t.Context()
	root := t.TempDir()
	store := &unavailableBaseStore{OfflineStore: OfflineStore{Root: filepath.Join(root, "cloud")}}
	dir := filepath.Join(root, "state")
	v := createVolume(t, dir, store, block, 3*block)
	defer v.Close()
	write := func(start, end int, value byte) {
		t.Helper()
		data := bytes.Repeat([]byte{value}, end-start)
		if n, err := v.WriteAt(ctx, data, int64(start)); err != nil || n != len(data) {
			t.Fatalf("stage %d bytes at %d: %d %v", len(data), start, n, err)
		}
	}
	write(0, block, 0xa5)
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	old := v.m.Blocks["0"]
	store.forgottenKey = old.Key

	write(2304, block, 0x31)
	write(0, 2048, 0x42)
	write(512, 1024, 0x53)
	got := make([]byte, block)
	if n, err := v.ReadAt(ctx, got, 0); n != 0 || !errors.Is(err, os.ErrNotExist) || store.baseReads != 1 {
		t.Fatalf("overlap hid a gap that requires the old generation: %d %v", n, err)
	}
	write(2048, 2560, 0x64)
	want := bytes.Repeat([]byte{0x31}, block)
	copy(want, bytes.Repeat([]byte{0x42}, 2048))
	copy(want[512:], bytes.Repeat([]byte{0x53}, 512))
	copy(want[2048:], bytes.Repeat([]byte{0x64}, 512))
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, dir, store, block, 3*block)
	defer v.Close()
	if n, err := v.ReadAt(ctx, got, 0); n != len(got) || err != nil || !bytes.Equal(got, want) {
		t.Fatalf("reopened read of fully staged block: %d %v", n, err)
	}
	r, err := v.OpenStagedVerificationStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(r)
	if err := errors.Join(readErr, r.Close()); err != nil || !bytes.Equal(data, want) {
		t.Fatalf("staged verification stream: %v", err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if store.baseReads != 1 || v.m.Blocks["0"].SHA256 != digest(want) || len(v.m.Retired) != 1 || v.m.Retired[0] != old {
		t.Fatal("covered full block must preserve old provenance and avoid old GETs")
	}
}

func TestReadAtUsesStagingForCoveredSubrange(t *testing.T) {
	const block = 4096
	root := t.TempDir()
	store := &unavailableBaseStore{OfflineStore: OfflineStore{Root: filepath.Join(root, "cloud")}}
	v := createVolume(t, filepath.Join(root, "state"), store, block, 3*block)
	defer v.Close()
	ctx := t.Context()
	write := func(value byte, size int, offset int64) {
		t.Helper()
		if n, err := v.WriteAt(ctx, bytes.Repeat([]byte{value}, size), offset); n != size || err != nil {
			t.Fatalf("stage %d bytes at %d: %d %v", size, offset, n, err)
		}
	}
	write(0x10, block, 0)
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	store.forgottenKey = v.m.Blocks["0"].Key
	write(0x20, 512, 896)
	write(0x30, 512, 1280)
	write(0x40, 256, 3072)

	data := make([]byte, 768)
	want := append(bytes.Repeat([]byte{0x20}, 256), bytes.Repeat([]byte{0x30}, 512)...)
	if n, err := v.ReadAt(ctx, data, 1024); n != len(data) || err != nil || !bytes.Equal(data, want) || store.baseReads != 0 {
		t.Fatalf("covered subrange depends on old generation: read=%d gets=%d err=%v", n, store.baseReads, err)
	}
	if n, err := v.ReadAt(ctx, data, 1025); n != 0 || !errors.Is(err, os.ErrNotExist) || store.baseReads != 1 {
		t.Fatalf("one-byte gap did not require old generation: read=%d gets=%d err=%v", n, store.baseReads, err)
	}
	store.forgottenKey = ""
	mixed := append(append([]byte(nil), want[1:]...), 0x10)
	if n, err := v.ReadAt(ctx, data, 1025); n != len(data) || err != nil || !bytes.Equal(data, mixed) {
		t.Fatalf("partially staged range read=%d err=%v", n, err)
	}
	last := v.m.Records[len(v.m.Records)-1]
	if err := os.WriteFile(v.recPath(last.Seq), bytes.Repeat([]byte{0x99}, int(last.Length)), 0600); err != nil {
		t.Fatal(err)
	}
	if n, err := v.ReadAt(ctx, data, 1024); n != 0 || !errors.Is(err, ErrCorrupt) || !bytes.Equal(data, mixed) {
		t.Fatalf("staging corruption escaped verification: read=%d gets=%d err=%v", n, store.baseReads, err)
	}
}

func TestStagedVerificationStreamRealDiskOverlayAndRevision(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	dir := filepath.Join(root, "volume")
	v := createVolume(t, dir, store, 4096, 8192)
	defer v.Close()
	base := bytes.Repeat([]byte{0x21}, 4096)
	if _, err := v.WriteAt(ctx, base, 0); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	first := []byte("first-stage")
	second := []byte("replacement")
	if _, err := v.WriteAt(ctx, first, 15); err != nil {
		t.Fatal(err)
	}
	if _, err := v.WriteAt(ctx, second, 17); err != nil {
		t.Fatal(err)
	}
	if _, err := v.WriteAt(ctx, []byte("tail"), 2*4096+3); err != nil {
		t.Fatal(err)
	}
	before, err := v.StagedVerificationRevision()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.VerificationRevision(); !errors.Is(err, ErrPending) {
		t.Fatalf("clean verification accepted dirty journal: %v", err)
	}
	if s, err := v.OpenVerificationStream(ctx); err == nil {
		s.Close()
		t.Fatal("clean verification accepted dirty journal")
	}
	s, err := v.OpenStagedVerificationStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 2*4096+7)
	copy(want, base)
	copy(want[15:], first)
	copy(want[17:], second)
	copy(want[2*4096+3:], "tail")
	got, readErr := io.ReadAll(s)
	closeErr := s.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(got, want) {
		t.Fatalf("staged stream mismatch: read=%v close=%v", readErr, closeErr)
	}
	after, err := v.StagedVerificationRevision()
	if err != nil || after != before {
		t.Fatalf("unchanged revision: %d %d %v", before, after, err)
	}
	if _, err := v.WriteAt(ctx, []byte("new"), 50); err != nil {
		t.Fatal(err)
	}
	changed, err := v.StagedVerificationRevision()
	if err != nil || changed == before {
		t.Fatalf("write must invalidate verification: %d %d %v", before, changed, err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, dir, store, 4096, 8192)
	reopened, err := v.OpenStagedVerificationStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, readErr = io.ReadAll(reopened)
	closeErr = reopened.Close()
	copy(want[50:], "new")
	if readErr != nil || closeErr != nil || !bytes.Equal(got, want) {
		t.Fatalf("reopened staged stream mismatch: %v %v", readErr, closeErr)
	}
}

func TestStagedVerificationStreamDetectsCorruptRecord(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	v := createVolume(t, filepath.Join(root, "volume"), OfflineStore{Root: filepath.Join(root, "cloud")}, 4096, 4096)
	defer v.Close()
	if _, err := v.WriteAt(ctx, []byte("durable"), 4); err != nil {
		t.Fatal(err)
	}
	s, err := v.OpenStagedVerificationStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.recPath(v.m.Records[0].Seq), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = io.ReadAll(s)
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt staged record was exposed: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if used, _, _, _ := v.finalRAMBudget.Stats(); used != 0 {
		t.Fatalf("reservation leaked: %d", used)
	}
}

func TestStagedSnapshotFailsClosedAfterJournalFlush(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	v := createVolume(t, filepath.Join(root, "volume"), store, 4096, 8192)
	defer v.Close()
	original := bytes.Repeat([]byte{0x35}, 4096)
	if n, err := v.WriteAt(ctx, original, 0); err != nil || n != len(original) {
		t.Fatalf("write: %d %v", n, err)
	}
	reader, err := v.OpenStagedVerificationStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	before, err := v.StagedVerificationRevision()
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	after, err := v.StagedVerificationRevision()
	if err != nil || after == before {
		t.Fatalf("flushed staging did not change revision: %d %d %v", before, after, err)
	}
	got, err := io.ReadAll(reader)
	if !errors.Is(err, ErrCorrupt) || len(got) != 0 {
		t.Fatalf("stale staged snapshot yielded %d unchecked bytes: %v", len(got), err)
	}
	fresh, err := v.OpenVerificationStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := io.ReadAll(fresh)
	closeErr := fresh.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(got, original) {
		t.Fatalf("flushed clean source failed: %v %v", readErr, closeErr)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestReopenRejectsOversizedStageWithoutReadingWholeFile(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	dir := filepath.Join(root, "volume")
	v := createVolume(t, dir, store, 4096, 4096)
	if _, err := v.WriteAt(ctx, []byte("good"), 25); err != nil {
		t.Fatal(err)
	}
	path := v.recPath(v.m.Records[0].Seq)
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 128<<20); err != nil {
		t.Fatal(err)
	}
	next, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if next != nil {
		next.Close()
		t.Fatal("reopen accepted oversized acknowledged stage")
	}
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("reopen returned %v instead of ErrCorrupt", err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != 128<<20 {
		t.Fatal("failed reopen destroyed original evidence", err)
	}
}
