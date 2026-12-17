package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func createVolume(t *testing.T, dir string, store Store, block, budget int64) *Volume {
	t.Helper()
	v, err := Open(Options{Dir: dir, Store: store, BlockBytes: block, MaxStageBytes: budget})
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func readAll(t *testing.T, v *Volume, sz int) []byte {
	t.Helper()
	p := make([]byte, sz)
	n, err := v.ReadAt(context.Background(), p, 0)
	if n != sz || err != nil {
		t.Fatalf("read n=%d err=%v", n, err)
	}
	return p
}
func TestOutOfOrderAndRewritesStayBounded(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	dir := filepath.Join(root, "private")
	v := createVolume(t, dir, store, 4096, 8192)
	expected := make([]byte, 5*4096)
	// Interleave and overwrite short writes; some writes cover the same bytes.
	indexes := []int{4, 0, 3, 1, 2, 0, 4, 2, 1, 3, 4, 0}
	for j, index := range indexes {
		for k := 0; k < 4; k++ {
			span := 1024
			p := bytes.Repeat([]byte{byte(1 + j*9 + k)}, span)
			at := int64(index*4096 + k*1024)
			n, err := v.WriteAt(ctx, p, at)
			if n != span || err != nil {
				t.Fatalf("write %d/%d: %d %v", j, k, n, err)
			}
			copy(expected[at:int(at)+span], p)
			if v.StageBytes() > 8192 {
				t.Fatal("unbounded staging")
			}
		}
	}
	if !bytes.Equal(readAll(t, v, len(expected)), expected) {
		t.Fatal("read-after-write mismatch")
	}
	if len(v.RemoteBlocks()) == 0 {
		t.Fatal("staging pressure never uploaded cloud blocks")
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if v.StageBytes() != 0 {
		t.Fatal("staging not pruned")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, dir, store, 4096, 8192)
	defer v.Close()
	if !bytes.Equal(readAll(t, v, len(expected)), expected) {
		t.Fatal("restart content mismatch")
	}
	if len(v.RemoteBlocks()) != 5 {
		t.Fatalf("expected 5 remote blocks, got %d", len(v.RemoteBlocks()))
	}
}
func TestWriteAtDrainsSeveralDirtyBlocksForOneWrite(t *testing.T) {
	const block = 4096
	const fragment = block / 4
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	dir := filepath.Join(root, "volume")
	v := createVolume(t, dir, store, block, block)
	t.Cleanup(func() { v.Close() })
	want := make([]byte, 5*block)
	for i := range 4 {
		at := i * block
		part := bytes.Repeat([]byte{byte(i + 1)}, fragment)
		if n, err := v.WriteAt(ctx, part, int64(at)); n != len(part) || err != nil {
			t.Fatalf("stage fragment %d: %d %v", i, n, err)
		}
		copy(want[at:], part)
	}
	full := bytes.Repeat([]byte{0x5a}, block)
	if n, err := v.WriteAt(ctx, full, 4*block); n != len(full) || err != nil {
		t.Fatalf("full-block write after fragmented staging: %d %v", n, err)
	}
	copy(want[4*block:], full)
	if staged, committed := v.StageBytes(), len(v.RemoteBlocks()); staged != block || committed != 4 {
		t.Fatalf("staged %d bytes and committed %d blocks", staged, committed)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, dir, store, block, block)
	if !bytes.Equal(readAll(t, v, len(want)), want) {
		t.Fatal("accepted writes differ after reopen")
	}
}

func TestWritePressurePrefersDenserOldBlock(t *testing.T) {
	const block = 4096
	ctx := t.Context()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	dir := filepath.Join(root, "volume")
	v := createVolume(t, dir, store, block, 2*block)
	defer v.Close()
	want := make([]byte, 3*block)
	write := func(offset int64, data []byte) {
		t.Helper()
		if n, err := v.WriteAt(ctx, data, offset); err != nil || n != len(data) {
			t.Fatalf("stage write at %d: %d %v", offset, n, err)
		}
		copy(want[offset:], data)
	}
	write(3*block-1, []byte{0x11})
	write(0, bytes.Repeat([]byte{0x22}, block))
	write(block, bytes.Repeat([]byte{0x33}, block/2))
	write(block+block/2, bytes.Repeat([]byte{0x44}, block/2))
	if len(v.m.Blocks) != 1 || v.m.Blocks["0"].SHA256 != digest(want[:block]) || v.StageBytes() != block+1 {
		t.Fatal("write pressure did not commit the denser block")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := createVolume(t, dir, store, block, 2*block)
	defer reopened.Close()
	if !bytes.Equal(readAll(t, reopened, len(want)), want) {
		t.Fatal("pressure flush lost acknowledged data across reopen")
	}
	if err := reopened.FlushStaged(ctx, block); err != nil {
		t.Fatal(err)
	}
	if len(reopened.m.Blocks) != 2 || reopened.m.Blocks["2"].SHA256 != digest(want[2*block:]) ||
		reopened.StageBytes() != block {
		t.Fatal("explicit flush did not preserve journal order")
	}
}

func TestSparseHolesReadAsZero(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	v := createVolume(t, filepath.Join(root, "volume"), OfflineStore{Root: filepath.Join(root, "remote")}, 4096, 4096)
	defer v.Close()
	if _, err := v.WriteAt(ctx, []byte("XYZ"), 3*4096+11); err != nil {
		t.Fatal(err)
	}
	data := readAll(t, v, 3*4096+14)
	if !bytes.Equal(data[3*4096+11:], []byte("XYZ")) {
		t.Fatal("missing sparse tail")
	}
	if !bytes.Equal(data[:3*4096+11], make([]byte, 3*4096+11)) {
		t.Fatal("hole not zero")
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readAll(t, v, len(data)), data) {
		t.Fatal("post-flush content mismatch")
	}
	n, e := v.ReadAt(ctx, make([]byte, 3), int64(len(data)))
	if n != 0 || !errors.Is(e, io.EOF) {
		t.Fatalf("EOF: %d %v", n, e)
	}
}

func TestLargeVolumeRetainsStagedTailAtLegacyRecordLimit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("large staged-volume lock behavior requires Linux")
	}
	for _, tc := range []struct {
		name              string
		maxSize, maxStage int64
	}{
		{"explicit_3_GiB", 3 << 30, 2 << 20},
		{"explicit_4_GiB", 4 << 30, 2 << 20},
		{"offline_large_stage", 0, 768 << 20},
		{"live_1_GiB", 1 << 30, 192 << 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkStagedTailPastLegacyRecordLimit(t, tc.maxSize, tc.maxStage)
		})
	}
}

func checkStagedTailPastLegacyRecordLimit(t *testing.T, maxSize, maxStage int64) {
	t.Helper()
	const block = 2 << 20
	const records = 2048
	size := maxSize
	if size == 0 {
		size = 3 << 30
	}
	base := t.TempDir()
	opts := Options{
		Dir: filepath.Join(base, "volume"), Store: OfflineStore{Root: filepath.Join(base, "remote")},
		BlockBytes: block, MaxStageBytes: maxStage, MaxSizeBytes: maxSize,
	}
	v, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()

	// Build a durable fixture at the old record threshold without fsyncing
	// thousands of intermediate manifests. The actual write uses WriteAt.
	m := v.m
	m.Size, m.Seq = size-1, records
	data := []byte{0x7c}
	digest := digest(data)
	for i := int64(0); i < records; i++ {
		offset := m.Size - records + i
		seq := uint64(i + 1)
		if err := os.WriteFile(v.recPath(seq), data, 0600); err != nil {
			t.Fatal(err)
		}
		m.Records = append(m.Records, Record{Seq: seq, Block: offset / block, Offset: offset % block, Length: 1, SHA256: digest})
	}
	if err := v.save(m); err != nil {
		t.Fatal(err)
	}
	if n, err := v.WriteAt(t.Context(), []byte{0x42}, size-1); err != nil || n != 1 {
		t.Fatalf("high-offset write: n=%d err=%v", n, err)
	}
	if v.StageBytes() != records+1 || len(v.RemoteBlocks()) != 0 || v.Size() != size {
		t.Fatal("large profile forced an upload at the old record threshold")
	}
	if maxSize > 0 {
		if _, err := v.WriteAt(t.Context(), data, maxSize); !errors.Is(err, ErrInvalid) {
			t.Fatal("write past the explicit file size bound:", err)
		}
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var tail [2]byte
	if n, err := reopened.ReadAt(t.Context(), tail[:], size-2); err != nil || n != len(tail) || tail != [2]byte{0x7c, 0x42} {
		t.Fatalf("cold tail: n=%d data=%x err=%v", n, tail, err)
	}
}

type ambiguousOnce struct {
	Store
	mu    sync.Mutex
	posts int
}

func (s *ambiguousOnce) PutOnce(ctx context.Context, key string, p []byte) error {
	s.mu.Lock()
	s.posts++
	fail := s.posts == 1
	s.mu.Unlock()
	if err := s.Store.PutOnce(ctx, key, p); err != nil {
		return err
	}
	if fail {
		return errors.New("simulated lost HTTP response after successful provider write")
	}
	return nil
}
func TestUnknownResponseNeverRetriesAndRecoveryVerifies(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := &ambiguousOnce{Store: OfflineStore{Root: filepath.Join(root, "cloud")}}
	dir := filepath.Join(root, "volume")
	v := createVolume(t, dir, store, 4096, 4096)
	payload := bytes.Repeat([]byte{0x73}, 4096)
	if _, err := v.WriteAt(ctx, payload, 0); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); !errors.Is(err, ErrPending) {
		t.Fatalf("expected quarantine: %v", err)
	}
	if err := v.Sync(ctx); !errors.Is(err, ErrPending) {
		t.Fatal("ambiguous PUT was retried")
	}
	if store.posts != 1 {
		t.Fatalf("cloud POST count %d, expected one", store.posts)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, dir, store, 4096, 4096)
	defer v.Close()
	if !v.HasPending() {
		t.Fatal("pending intent lost across restart")
	}
	if _, err := v.CommittedBlock(0); !errors.Is(err, ErrPending) {
		t.Fatalf("unresolved generation was offered for receipt recovery: %v", err)
	}
	intent := *v.m.Pending
	if err := v.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if store.posts != 1 {
		t.Fatal("recovery attempted another PUT")
	}
	if v.HasPending() || v.StageBytes() != 0 {
		t.Fatal("recovered state not committed")
	}
	if ref, err := v.CommittedBlock(0); err != nil || ref.Key != intent.Key || ref.SHA256 != intent.SHA256 {
		t.Fatalf("committed generation proof differs: %+v %v", ref, err)
	}
	if !bytes.Equal(readAll(t, v, len(payload)), payload) {
		t.Fatal("recovered block differs")
	}
}

type missingWrite struct{ Store }

func (s missingWrite) PutOnce(context.Context, string, []byte) error {
	return errors.New("offline upload failed before publish")
}
func TestPendingMissingObjectFailsClosed(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s := missingWrite{Store: OfflineStore{Root: filepath.Join(root, "remote")}}
	dir := filepath.Join(root, "volume")
	v := createVolume(t, dir, s, 4096, 4096)
	if _, err := v.WriteAt(ctx, []byte("test"), 10); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); !errors.Is(err, ErrPending) {
		t.Fatal("no quarantine after failed upload")
	}
	v.Close()
	v = createVolume(t, dir, s, 4096, 4096)
	defer v.Close()
	if err := v.Recover(ctx); !errors.Is(err, ErrPending) {
		t.Fatalf("unexpected recovery: %v", err)
	}
	if _, err := v.WriteAt(ctx, []byte("new"), 0); !errors.Is(err, ErrPending) {
		t.Fatal("pending write not rejected")
	}
	if !bytes.Equal(readAll(t, v, 14), append(make([]byte, 10), []byte("test")...)) {
		t.Fatal("staged bytes lost")
	}
}
func TestOfflineRecoveryReleasesAbsentIntentWithoutReplaying(t *testing.T) {
	for _, situation := range []string{"absent", "missing-root", "dangling-link", "different-bytes"} {
		t.Run(situation, func(t *testing.T) {
			const block = 4096
			ctx := t.Context()
			root := t.TempDir()
			local := OfflineStore{Root: filepath.Join(root, "cloud")}
			dir := filepath.Join(root, "volume")
			want := bytes.Repeat([]byte{0x41}, block)
			v := createVolume(t, dir, missingWrite{Store: local}, block, block)
			defer func() { _ = v.Close() }()
			if _, err := v.WriteAt(ctx, want, 0); err != nil {
				t.Fatal(err)
			}
			if err := v.Sync(ctx); !errors.Is(err, ErrPending) {
				t.Fatal("expected retained intent", err)
			}
			intent := *v.m.Pending
			target, err := local.target(intent.Key)
			if err != nil {
				t.Fatal(err)
			}
			if situation != "missing-root" {
				if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
					t.Fatal(err)
				}
			}
			switch situation {
			case "dangling-link":
				if err = os.Symlink(filepath.Join(root, "absent"), target); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			case "different-bytes":
				if err = local.PutOnce(ctx, intent.Key, bytes.Repeat([]byte{0x42}, block)); err != nil {
					t.Fatal(err)
				}
			}
			if err = v.Close(); err != nil {
				t.Fatal(err)
			}
			budget, err := NewNetworkBudget(2, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			metered, err := NewNetworkStore(local, budget, block)
			if err != nil {
				t.Fatal(err)
			}
			cache, err := NewReadCache(metered, block)
			if err != nil {
				t.Fatal(err)
			}
			v = createVolume(t, dir, cache, block, block)
			err = v.Recover(ctx)
			if situation != "absent" {
				if !errors.Is(err, ErrPending) || !v.HasPending() {
					t.Fatal("ambiguous state was unblocked", err)
				}
				return
			}
			if err != nil || v.HasPending() || v.StageBytes() != block {
				t.Fatal("absence recovery did not retain staged bytes", err)
			}
			if _, err = os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("recovery published the old key", err)
			}
			if err = v.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			ref, err := v.CommittedBlock(0)
			if err != nil || ref.Key == intent.Key || ref.SHA256 != intent.SHA256 ||
				!bytes.Equal(readAll(t, v, block), want) {
				t.Fatal("fresh generation differs from recovered staging", err)
			}
			if _, err = os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("flush replayed the old key", err)
			}
		})
	}
}

func TestExclusiveWriterAndJournalTamper(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dir := filepath.Join(root, "volume")
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	v := createVolume(t, dir, store, 4096, 4096)
	if _, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096}); !errors.Is(err, ErrBusy) {
		t.Fatalf("second writer was allowed: %v", err)
	}
	if _, err := v.WriteAt(ctx, []byte("ABCD"), 1); err != nil {
		t.Fatal(err)
	}
	v.Close()
	files, err := filepath.Glob(filepath.Join(dir, "stage", "record-*.bin"))
	if err != nil || len(files) != 1 {
		t.Fatal(err, files)
	}
	if err := os.WriteFile(files[0], []byte("WXYZ"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("tamper accepted: %v", err)
	}
}
func TestOfflineStoreRejectsOverwriteAndTraversal(t *testing.T) {
	ctx := context.Background()
	s := OfflineStore{Root: t.TempDir()}
	if err := s.PutOnce(ctx, "../../evil", []byte("x")); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if err := s.PutOnce(ctx, "chunks/a", []byte("1")); err != nil {
		t.Fatal(err)
	}
	if err := s.PutOnce(ctx, "chunks/a", []byte("2")); err == nil {
		t.Fatal("overwrite allowed")
	}
	data, err := s.Get(ctx, "chunks/a")
	if err != nil || string(data) != "1" {
		t.Fatalf("object changed: %q %v", data, err)
	}
}

func TestStreamingSnapshotAndRetiredChunkRetention(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "remote")}
	dir := filepath.Join(root, "volume")
	v := createVolume(t, dir, store, 4096, 4096)
	defer v.Close()
	initial := bytes.Repeat([]byte{'A'}, 4096)
	if _, err := v.WriteAt(ctx, initial, 0); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	oldKeys := v.RemoteBlocks()
	if len(oldKeys) != 1 {
		t.Fatal("first chunk not committed")
	}
	// Updating a small range creates a new immutable object; the old one
	// must remain referenced durably for later garbage collection.
	if _, err := v.WriteAt(ctx, []byte("new"), 200); err != nil {
		t.Fatal(err)
	}
	if _, err := v.OpenStream(ctx); !errors.Is(err, ErrInvalid) {
		t.Fatal("dirty stream allowed")
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	retired := v.RetiredBlocks()
	if len(retired) != 1 || retired[0] != oldKeys[0] {
		t.Fatal("retired object ref lost")
	}
	orig, err := store.Get(ctx, retired[0])
	if err != nil || !bytes.Equal(orig, initial) {
		t.Fatal("historical object erased or overwritten")
	}
	stream, err := v.OpenStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var assembled bytes.Buffer
	scratch := make([]byte, 777)
	if _, err = io.CopyBuffer(&assembled, stream, scratch); err != nil {
		t.Fatal(err)
	}
	stream.Close()
	expected := bytes.Repeat([]byte{'A'}, 4096)
	copy(expected[200:203], []byte("new"))
	if !bytes.Equal(assembled.Bytes(), expected) {
		t.Fatal("streaming reconstructed incorrect bytes")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, dir, store, 4096, 4096)
	defer v.Close()
	if len(v.RetiredBlocks()) != 1 {
		t.Fatal("retired chunks not durable")
	}
}

func TestVolumeNamespaceIsolation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	a := createVolume(t, filepath.Join(root, "first"), store, 4096, 4096)
	b := createVolume(t, filepath.Join(root, "second"), store, 4096, 4096)
	defer a.Close()
	defer b.Close()
	if _, err := a.WriteAt(ctx, []byte("AAA"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := b.WriteAt(ctx, []byte("BBB"), 0); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if err := b.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if a.RemoteBlocks()[0] == b.RemoteBlocks()[0] {
		t.Fatal("two volumes share the same object key")
	}
	if !bytes.Equal(readAll(t, a, 3), []byte("AAA")) || !bytes.Equal(readAll(t, b, 3), []byte("BBB")) {
		t.Fatal("inter-volume object collision")
	}
}

func TestTruncateDiscardsStaleCloudData(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "remote")}
	state := filepath.Join(root, "state")
	v := createVolume(t, state, store, 4096, 4096)
	old := bytes.Repeat([]byte("Q"), 3*4096)
	if _, err := v.WriteAt(ctx, old, 0); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if err := v.Truncate(ctx, 4096+100); err != nil {
		t.Fatal(err)
	}
	if v.Size() != 4196 {
		t.Fatal("bad smaller size")
	}
	if len(v.RetiredBlocks()) != 2 {
		t.Fatalf("retirement count %d", len(v.RetiredBlocks()))
	}
	if err := v.Truncate(ctx, int64(len(old))); err != nil {
		t.Fatal(err)
	}
	got := readAll(t, v, len(old))
	exp := append(bytes.Repeat([]byte("Q"), 4096+100), make([]byte, len(old)-(4096+100))...)
	if !bytes.Equal(got, exp) {
		t.Fatal("shrunk and extended region revealed stale bytes")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, state, store, 4096, 4096)
	defer v.Close()
	if !bytes.Equal(readAll(t, v, len(old)), exp) {
		t.Fatal("restart exposed truncated data")
	}
	if err := v.Truncate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := v.Truncate(ctx, 3*4096); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readAll(t, v, 3*4096), make([]byte, 3*4096)) {
		t.Fatal("zero truncation retained bytes")
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
}
