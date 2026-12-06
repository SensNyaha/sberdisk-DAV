package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

type headroomStore struct {
	OfflineStore
	puts int
}

func (s *headroomStore) PutOnce(ctx context.Context, key string, data []byte) error {
	s.puts++
	return s.OfflineStore.PutOnce(ctx, key, data)
}

// Prepare already durable acknowledged records without repeatedly rewriting
// thousands of identical prefixes of the fixture manifest.
func fragmentedHeadroomVolume(t *testing.T, count, length int) (*Volume, *headroomStore, Options) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("fragmented staging exercises require the Linux volume lock implementation")
	}
	s := &headroomStore{OfflineStore: OfflineStore{Root: t.TempDir()}}
	o := Options{Dir: filepath.Join(t.TempDir(), "volume"), Store: s, BlockBytes: 4 << 20, MaxStageBytes: 192 << 20, MaxSizeBytes: 1 << 30}
	v, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	m := v.m
	m.Size = 1 << 30
	for i := 0; i < count; i++ {
		m.Seq++
		data := bytes.Repeat([]byte{byte(i % 251)}, length)
		r := Record{Seq: m.Seq, Block: int64(i % 128), Offset: int64(i / 128 * length), Length: int64(length), SHA256: digest(data)}
		f, err := os.OpenFile(v.recPath(r.Seq), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			v.Close()
			t.Fatal(err)
		}
		_, err = f.Write(data)
		syncErr := f.Sync()
		closeErr := f.Close()
		if err != nil || syncErr != nil || closeErr != nil {
			v.Close()
			t.Fatal(err, syncErr, closeErr)
		}
		m.Records = append(m.Records, r)
	}
	if err := syncDir(v.stage); err != nil {
		v.Close()
		t.Fatal(err)
	}
	if err := v.save(m); err != nil {
		v.Close()
		t.Fatal(err)
	}
	return v, s, o
}

func TestFragmentedStageKeepsAdmittedPayloadHeadroom(t *testing.T) {
	v, store, o := fragmentedHeadroomVolume(t, 3072, 16<<10)
	want := bytes.Repeat([]byte{253}, 16<<10)
	if n, err := v.WriteAt(t.Context(), want, 24*(16<<10)); err != nil || n != len(want) {
		v.Close()
		t.Fatal(n, err)
	}
	if store.puts != 0 {
		v.Close()
		t.Fatalf("uploaded an incomplete 4MiB block with 144MiB staging headroom: puts=%d", store.puts)
	}
	if v.StageBytes() != 3073*(16<<10) {
		v.Close()
		t.Fatal("staged ACK bytes lost", v.StageBytes())
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err := OpenExisting(o)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	for _, at := range []int64{4 << 20, 12*(4<<20) + 4*(16<<10)} {
		out := make([]byte, 16<<10)
		index := int(at/(4<<20)) + int(at%(4<<20)/(16<<10))*128
		if n, err := v.ReadAt(t.Context(), out, at); n != len(out) || err != nil || !bytes.Equal(out, bytes.Repeat([]byte{byte(index % 251)}, len(out))) {
			t.Fatal("original ACK lost after reopen", at, n, err)
		}
	}
	out := make([]byte, len(want))
	if n, err := v.ReadAt(t.Context(), out, 24*(16<<10)); n != len(out) || err != nil || !bytes.Equal(out, want) {
		t.Fatal("new ACK lost after reopen", n, err)
	}
}

func TestStageRecordPressureCompactsAcknowledgedBytesBeforeUpload(t *testing.T) {
	const recordLimit, fragment = 6144, 16 << 10
	v, store, opts := fragmentedHeadroomVolume(t, recordLimit, fragment)
	defer v.Close()
	// Give the last write an overlap with the preceding one. The final
	// half-fragment and the rest of the block remain holes.
	m := v.m
	m.Records = slices.Clone(m.Records)
	m.Records[47*128].Offset -= fragment / 2
	if err := v.save(m); err != nil {
		t.Fatal(err)
	}
	want := make([]byte, opts.BlockBytes)
	if n, err := v.ReadAt(t.Context(), want, 0); n != len(want) || err != nil {
		t.Fatal("original staged read failed", n, err)
	}
	newAt := int64(128) * opts.BlockBytes
	newBytes := []byte{173, 91}
	if n, err := v.WriteAt(t.Context(), newBytes, newAt); n != len(newBytes) || err != nil {
		t.Fatal("write at record ceiling failed", n, err)
	}
	if store.puts != 0 || v.HasPending() || len(v.m.Records) != recordLimit-48+2 ||
		v.StageBytes() != recordLimit*fragment-fragment/2+int64(len(newBytes)) {
		t.Fatalf("record admission uploaded or lost bytes: PUTs=%d records=%d bytes=%d", store.puts, len(v.m.Records), v.StageBytes())
	}
	for i := 0; i < 48; i++ {
		if _, err := os.Lstat(v.recPath(m.Records[i*128].Seq)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("committed compaction left an original record", err)
		}
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenExisting(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got := make([]byte, len(want))
	if n, err := reopened.ReadAt(t.Context(), got, 0); n != len(got) || err != nil || !bytes.Equal(got, want) {
		t.Fatal("compaction changed overlapping or sparse bytes after reopen", n, err)
	}
	got = got[:len(newBytes)]
	if n, err := reopened.ReadAt(t.Context(), got, newAt); n != len(got) || err != nil || !bytes.Equal(got, newBytes) {
		t.Fatal("newly acknowledged bytes differ after reopen", n, err)
	}
}

func TestStageCompactionPreservesOriginalManifestOnFailure(t *testing.T) {
	for _, reason := range []string{"corrupt input", "occupied output"} {
		t.Run(reason, func(t *testing.T) {
			const fragment = 16 << 10
			v, store, _ := fragmentedHeadroomVolume(t, 8, fragment)
			defer v.Close()
			m := v.m
			m.Records = slices.Clone(m.Records)
			for i := range m.Records {
				m.Records[i].Block = 0
				m.Records[i].Offset = int64(i * fragment)
			}
			if err := v.save(m); err != nil {
				t.Fatal(err)
			}
			manifest := filepath.Join(v.dir, "manifest.json")
			before, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			file, wantErr := v.recPath(m.Seq+1), os.ErrExist
			if reason == "corrupt input" {
				file, wantErr = v.recPath(m.Records[0].Seq), ErrCorrupt
			}
			if err = os.WriteFile(file, []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			v.mu.Lock()
			compacted, err := v.compactStagedRecords(t.Context())
			v.mu.Unlock()
			if compacted || !errors.Is(err, wantErr) || v.poisoned || store.puts != 0 || v.StageBytes() != 8*fragment {
				t.Fatal("failed compaction advanced the volume", compacted, err)
			}
			after, err := os.ReadFile(manifest)
			if err != nil || !bytes.Equal(after, before) {
				t.Fatal("failed compaction changed the durable manifest", err)
			}
			for _, record := range m.Records {
				if _, err := os.Lstat(v.recPath(record.Seq)); err != nil {
					t.Fatal("failure removed an original record", err)
				}
			}
		})
	}
}

func TestFragmentedStageKeepsAbsoluteTinyRecordCeiling(t *testing.T) {
	const recordLimit = 6144
	v, store, _ := fragmentedHeadroomVolume(t, recordLimit, 1)
	defer v.Close()

	// Model a full record journal with sparse, scattered writes and a
	// block outside the eight oldest candidates holding twice as many
	// records. The stored payloads do not encode logical offsets.
	m := v.m
	m.Records = slices.Clone(m.Records)
	const dense = 127
	want := make([]byte, 96)
	for i, record := range m.Records {
		if record.Block == dense-1 {
			m.Records[i].Block = dense
			m.Records[i].Offset += 48
			record = m.Records[i]
		}
		if record.Block == dense {
			want[record.Offset] = byte(i % 251)
		}
	}
	if err := v.save(m); err != nil {
		t.Fatal(err)
	}
	for i := int64(0); i < 49; i++ {
		if n, err := v.WriteAt(t.Context(), []byte{17}, 48+i); n != 1 || err != nil {
			t.Fatal(n, err)
		}
	}
	if store.puts != 1 || len(v.m.Records) != recordLimit-96+49 || v.StageBytes() != recordLimit-96+49 {
		t.Fatal("record pressure did not free 96 slots with one upload", store.puts, len(v.m.Records), v.StageBytes())
	}
	if len(v.m.Blocks) != 1 || v.m.Blocks["127"].Key == "" {
		t.Fatal("record pressure chose a less fragmented block")
	}
	got := make([]byte, len(want))
	if n, err := v.ReadAt(t.Context(), got, dense*(4<<20)); n != len(want) || err != nil || !bytes.Equal(got, want) {
		t.Fatal("record pressure lost acknowledged bytes", n, err)
	}
}

func TestStageAppendWithSpareCapacityPreservesOldManifestOnFailure(t *testing.T) {
	v, store, _ := fragmentedHeadroomVolume(t, 3, 4096)
	defer v.Close()
	v.m.Records = slices.Grow(v.m.Records, 1)
	before, err := os.ReadFile(filepath.Join(v.dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	next := v.recPath(v.m.Seq + 1)
	if err = os.WriteFile(next, []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	write := bytes.Repeat([]byte{0xBB}, 512)
	offset := int64(4 << 20)
	n, err := v.WriteAt(ctx, write, offset)
	if n != 0 || !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected no acknowledgement after stage creation failure: %d %v", n, err)
	}
	after, err := os.ReadFile(filepath.Join(v.dir, "manifest.json"))
	if err != nil || !bytes.Equal(after, before) || len(v.m.Records) != 3 || v.StageBytes() != 3*4096 {
		t.Fatal("failed append changed staged accounting or manifest", err)
	}
	got := make([]byte, len(write))
	if _, err = v.ReadAt(ctx, got, offset); err != nil || !bytes.Equal(got, bytes.Repeat([]byte{1}, len(got))) {
		t.Fatal("failed append replaced acknowledged bytes", err)
	}
	if err = os.Remove(next); err != nil {
		t.Fatal(err)
	}
	if n, err = v.WriteAt(ctx, write, offset); n != len(write) || err != nil || v.StageBytes() != 3*4096+512 || store.puts != 0 {
		t.Fatalf("local retry differed: %d %v", n, err)
	}
	if _, err = v.ReadAt(ctx, got, offset); err != nil || !bytes.Equal(got, write) {
		t.Fatal("acknowledged retry did not become visible", err)
	}
}

func TestStageManifestPhysicalReservePreservesAcknowledgedBytes(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("filesystem free-space admission requires Linux")
	}
	v, store, _ := fragmentedHeadroomVolume(t, 3, 4096)
	defer v.Close()
	ctx := t.Context()
	const offset = 4 << 20
	payload := bytes.Repeat([]byte{0xbb}, 512)
	manifestPath := filepath.Join(v.dir, "manifest.json")
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	originalBudget := v.spoolBudget
	v.spoolBudget, err = NewSpoolBudget(64<<20, 1<<62)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := v.WriteAt(ctx, payload, offset); n != 0 || !errors.Is(err, ErrBudget) {
		t.Fatalf("manifest reserve should reject without acknowledging bytes: %d %v", n, err)
	}
	after, err := os.ReadFile(manifestPath)
	if err != nil || !bytes.Equal(after, before) || v.poisoned || store.puts != 0 {
		t.Fatal("denied reservation changed the manifest or issued a PUT", err)
	}
	if _, err := os.Lstat(v.recPath(v.m.Seq + 1)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("denied reservation retained its unacknowledged record", err)
	}
	got := make([]byte, len(payload))
	if n, err := v.ReadAt(ctx, got, offset); n != len(got) || err != nil || !bytes.Equal(got, bytes.Repeat([]byte{1}, len(got))) {
		t.Fatalf("denied reservation changed acknowledged bytes: %d %v", n, err)
	}
	v.spoolBudget = originalBudget
	if n, err := v.WriteAt(ctx, payload, offset); n != len(payload) || err != nil {
		t.Fatalf("retry after the reservation cleared: %d %v", n, err)
	}
	if n, err := v.ReadAt(ctx, got, offset); n != len(got) || err != nil || !bytes.Equal(got, payload) || store.puts != 0 {
		t.Fatalf("acknowledged retry changed bytes or issued a PUT: %d %v", n, err)
	}
}

func TestFragmentedStageOldReaderReopensLargerRecordSet(t *testing.T) {
	v, store, o := fragmentedHeadroomVolume(t, 3073, 16<<10)
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err := OpenExisting(o)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	out := make([]byte, 16<<10)
	if n, err := v.ReadAt(t.Context(), out, 4<<20); n != len(out) || err != nil || !bytes.Equal(out, bytes.Repeat([]byte{1}, len(out))) {
		t.Fatal("old reader refused acknowledged records", n, err)
	}
	if store.puts != 0 {
		t.Fatal("read-only reopen uploaded a block")
	}
}
