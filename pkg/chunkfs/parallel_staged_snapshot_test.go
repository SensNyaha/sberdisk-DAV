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

// Exercises the staged overlay on the same >32MiB four-worker path used by
// a large completion verification, including out-of-order immutable GETs.
func TestParallelStagedSnapshotOrderedOverlapsAndCorruption(t *testing.T) {
	const block int64 = 1 << 20
	store, refs, original := v108SourceFixture(t, 1<<20, 33, 17)
	stage := t.TempDir()
	var records []Record
	expected := append([]byte(nil), original...)
	write := func(seq uint64, index, offset int64, payload []byte) {
		t.Helper()
		if err := os.WriteFile(stageRecordPath(stage, seq), payload, 0600); err != nil {
			t.Fatal(err)
		}
		records = append(records, Record{Seq: seq, Block: index, Offset: offset, Length: int64(len(payload)), SHA256: digest(payload)})
		copy(expected[index*block+offset:], payload)
	}
	write(1, 1, 13, []byte("staged-first"))
	write(2, 1, 17, []byte("later-wins"))
	write(3, 32, block-15, []byte("tail-at-boundary"[:15]))
	snapshot := snapshotBlocks(refs, records, stage)
	if err := os.MkdirAll(filepath.Join(stage, "unused"), 0700); err != nil {
		t.Fatal(err)
	}
	// Mutating caller-owned maps/slices cannot change an already opened stream.
	refs["1"] = BlockRef{}
	records[0].SHA256 = digest([]byte("wrong"))
	reader, err := newParallelBlockStream(context.Background(), store, snapshot, int64(len(expected)), block)
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := io.ReadAll(reader)
	closeErr := reader.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(got, expected) {
		t.Fatalf("ordered staged output: read=%v close=%v len=%d", readErr, closeErr, len(got))
	}
	if peak := store.peak.Load(); peak < 2 || peak > parallelFinalReadMaxWorkers {
		t.Fatalf("read ahead exceeded bounds or lost concurrency: %d", peak)
	}
	if err := os.WriteFile(stageRecordPath(stage, 2), []byte("tampered!!"), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := newParallelBlockStream(context.Background(), store, snapshot, int64(len(expected)), block)
	if err != nil {
		t.Fatal(err)
	}
	got, readErr = io.ReadAll(second)
	if !errors.Is(readErr, ErrCorrupt) {
		t.Fatalf("tampered acknowledged staging exposed: %v", readErr)
	}
	if len(got) > int(block) || !bytes.Equal(got, expected[:len(got)]) {
		t.Fatalf("unverified staged block exposed %d bytes", len(got))
	}
	if _, err = second.Read(make([]byte, 1)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corruption skipped after first failure: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBlockSnapshotRejectsOutOfBoundsStageWithoutPanic(t *testing.T) {
	stage := t.TempDir()
	payload := []byte("outside")
	if err := os.WriteFile(stageRecordPath(stage, 1), payload, 0600); err != nil {
		t.Fatal(err)
	}
	ref := Record{Seq: 1, Block: 0, Offset: 4095, Length: int64(len(payload)), SHA256: digest(payload)}
	var staged stagedRecordBuffer
	for _, r := range []Record{ref, {Seq: 1, Block: 0, Offset: -1, Length: 1, SHA256: digest(payload)}, {Seq: 1, Block: 0, Offset: 0, Length: -1, SHA256: digest(payload)}} {
		block := make([]byte, 4096)
		if err := staged.overlay(stage, block, int64(len(block)), 0, r); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("out-of-range journal %+v: %v", r, err)
		}
		if !bytes.Equal(block, make([]byte, 4096)) {
			t.Fatalf("corrupt record changed block")
		}
	}
}

func TestOverlayRejectsOversizedSparseStageWithoutAllocatingFileSize(t *testing.T) {
	stage := t.TempDir()
	path := stageRecordPath(stage, 1)
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	record := Record{Seq: 1, Block: 0, Offset: 19, Length: 3, SHA256: digest([]byte("abc"))}
	block := make([]byte, 4096)
	staged := make(stagedRecordBuffer, 4097)
	if err := staged.overlay(stage, block, int64(len(block)), 0, record); err != nil {
		t.Fatal(err)
	}
	if string(block[19:22]) != "abc" {
		t.Fatal("valid record not applied")
	}
	if err := os.Truncate(path, 128<<20); err != nil {
		t.Fatal(err)
	}
	block = make([]byte, 4096)
	if err := staged.overlay(stage, block, int64(len(block)), 0, record); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("oversized staging accepted: %v", err)
	}
	if !bytes.Equal(block, make([]byte, len(block))) {
		t.Fatal("oversized staging exposed unchecked bytes")
	}
	if err := os.Truncate(path, 2); err != nil {
		t.Fatal(err)
	}
	if err := staged.overlay(stage, block, int64(len(block)), 0, record); !errors.Is(err, ErrCorrupt) || !bytes.Equal(block, make([]byte, len(block))) {
		t.Fatal("short staging record exposed unchecked bytes", err)
	}
}

func BenchmarkStaged16KiBRange(b *testing.B) {
	const recordBytes = 16 << 10
	const blockBytes = 4 << 20
	stage := b.TempDir()
	payload := bytes.Repeat([]byte{0x76}, recordBytes)
	sha := digest(payload)
	records := make([]Record, 64)
	for i := range records {
		records[i] = Record{Seq: uint64(i + 1), Offset: int64(i * recordBytes), Length: recordBytes, SHA256: sha}
		if err := os.WriteFile(stageRecordPath(stage, records[i].Seq), payload, 0600); err != nil {
			b.Fatal(err)
		}
	}
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		data, err := assembleBlockRange(ctx, nil, BlockRef{}, blockBytes, 0, recordBytes, stage, records, false)
		if err != nil || !bytes.Equal(data, payload) {
			b.Fatal("staged range differs", err)
		}
	}
}
