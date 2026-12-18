package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type v106ProviderSource struct {
	OfflineStore
	started   *atomic.Bool
	gets      atomic.Int64
	failAfter int64
}

func (s *v106ProviderSource) Get(ctx context.Context, key string) ([]byte, error) {
	n := s.gets.Add(1)
	if s.started.Load() {
		return nil, errors.New("remote GET occurred AFTER multipart POST started")
	}
	if s.failAfter != 0 && n >= s.failAfter {
		return nil, errors.New("remote source unavailable")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(18 * time.Millisecond):
	}
	return s.OfflineStore.Get(ctx, key)
}

type v106NoStallsUploader struct {
	FinalStore
	started   *atomic.Bool
	uploads   atomic.Int64
	firstRead time.Duration
}

func (u *v106NoStallsUploader) PutStreamOnce(ctx context.Context, key string, n int64, source io.Reader) error {
	u.uploads.Add(1)
	u.started.Store(true)
	initial := make([]byte, 1)
	start := time.Now()
	count, err := source.Read(initial)
	u.firstRead = time.Since(start)
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("missing first byte")
	}
	if u.firstRead >= 40*time.Millisecond {
		return errors.New("multipart body stalled")
	}
	return u.FinalStore.PutStreamOnce(ctx, key, n, io.MultiReader(bytes.NewReader(initial), source))
}
func v106SpoolVolume(t *testing.T) (*Volume, OfflineStore, []byte) {
	t.Helper()
	base := t.TempDir()
	store := OfflineStore{Root: filepath.Join(base, "cloud")}
	v, err := Open(Options{Dir: filepath.Join(base, "vol"), Store: store,
		BlockBytes: 1 << 20, MaxStageBytes: 2 << 20})
	if err != nil {
		t.Fatal(err)
	}
	bytesCount := 9<<20 + 23
	original := make([]byte, bytesCount)
	for i := range original {
		original[i] = byte((i*131 + 71) % 251)
	}
	for off := 0; off < len(original); off += 1 << 20 {
		end := off + (1 << 20)
		if end > len(original) {
			end = len(original)
		}
		n, err := v.WriteAt(context.Background(), original[off:end], int64(off))
		if err != nil || n != end-off {
			t.Fatalf("stage block %d: %d %v", off, n, err)
		}
	}
	if err := v.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	return v, store, original
}
func TestV106SpoolNineMiBAvoidsAnyCloudGETAfterMultipartStarts(t *testing.T) {
	v, store, original := v106SpoolVolume(t)
	defer v.Close()
	started := &atomic.Bool{}
	delayed := &v106ProviderSource{OfflineStore: store, started: started}
	uploader := &v106NoStallsUploader{FinalStore: store, started: started}
	v.store = delayed
	v.finalStore = uploader
	key := fmt.Sprintf("final/%s/spooled-v106.bin", v.m.VolumeID)
	if err := v.Finalize(context.Background(), key, int64(len(original)), digest(original)); err != nil {
		t.Fatalf("bounded disk spool did not decouple cloud GET and multipart: %v", err)
	}
	if uploader.uploads.Load() != 1 || uploader.firstRead >= 40*time.Millisecond {
		t.Fatalf("POST read stalled: count=%d latency=%s", uploader.uploads.Load(), uploader.firstRead)
	}
	// 10 source chunks × 2 (trusted independent digest + private spool).
	if delayed.gets.Load() != 20 {
		t.Fatalf("unexpected cloud GET count %d", delayed.gets.Load())
	}
	f, err := store.OpenFinal(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil || !bytes.Equal(actual, original) {
		t.Fatal("spool published corrupt ordinary final")
	}
	entries, err := os.ReadDir(v.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".final-spool-") {
			t.Fatal("local spool file leaked after successful upload")
		}
	}
	if err := v.GarbageCollect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(v.RemoteBlocks()) != 0 || len(v.RetiredBlocks()) != 0 {
		t.Fatal("source cloud chunks remain after separately gated GC")
	}
	t.Logf("V106_SPOOL_NO_PROVIDER_GET_DURING_MULTIPART_PASS bytes=%d latency=%s reads=%d",
		len(original), uploader.firstRead, delayed.gets.Load())
}
func TestV106SpoolRemoteGETFailureBeforePOSTFailsClosed(t *testing.T) {
	v, store, original := v106SpoolVolume(t)
	defer v.Close()
	started := &atomic.Bool{}
	delayed := &v106ProviderSource{OfflineStore: store, started: started, failAfter: 11}
	uploader := &v106NoStallsUploader{FinalStore: store, started: started}
	v.store = delayed
	v.finalStore = uploader
	key := fmt.Sprintf("final/%s/spool-source-error.bin", v.m.VolumeID)
	err := v.Finalize(context.Background(), key, int64(len(original)), digest(original))
	if err == nil {
		t.Fatal("corrupt spool source incorrectly accepted")
	}
	if _, ok := v.FinalState(); ok {
		t.Fatal("spool failure created final upload intent")
	}
	if uploader.uploads.Load() != 0 || started.Load() {
		t.Fatal("cloud multipart POST started before spool verification")
	}
	entries, err := os.ReadDir(v.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".final-spool-") {
			t.Fatal("failed spool leaked local file")
		}
	}
	t.Log("V106_SPOOL_GET_FAILURE_BEFORE_FINAL_INTENT_PASS")
}
func TestV106DiskSpoolHardByteLimit(t *testing.T) {
	src := io.NopCloser(bytes.NewReader([]byte("no upload")))
	_, _, err := SpoolFinalBody(context.Background(), src, t.TempDir(), FinalDiskSpoolMaxBytes+1, digest([]byte("x")))
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("spool >32 MiB admitted: %v", err)
	}
}

type oversizedSpoolSource struct {
	read   int
	closed bool
}

func (s *oversizedSpoolSource) Read(p []byte) (int, error) {
	clear(p)
	s.read += len(p)
	return len(p), nil // An unbounded faulty provider stream must terminate.
}
func (s *oversizedSpoolSource) Close() error { s.closed = true; return nil }

func TestV111SpoolOversizedSourceHasHardReadAndDiskBound(t *testing.T) {
	src := &oversizedSpoolSource{}
	dir := t.TempDir()
	_, _, err := SpoolFinalBody(context.Background(), src, dir, 4096, digest(make([]byte, 4096)))
	if !errors.Is(err, ErrCorrupt) || src.read != 4097 || !src.closed {
		t.Fatalf("unbounded source: reads=%d closed=%v err=%v", src.read, src.closed, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed spool leaked scratch: %v %v", entries, err)
	}
}

func TestOptInLargeFinalSpoolAvoidsSourceReadsDuringPOST(t *testing.T) {
	base := t.TempDir()
	store := OfflineStore{Root: filepath.Join(base, "cloud")}
	budget, err := NewLargeFinalSpoolBudget(64<<20, 2<<30)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	v, err := Open(Options{Dir: filepath.Join(base, "vol"), Store: store, BlockBytes: 2 << 20, MaxStageBytes: 4 << 20, SpoolBudget: budget})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	var original = []byte{17, 58, 87, 0, 9}
	original = bytes.Repeat(original, (33<<20)/len(original)+1)
	for off := 0; off < len(original); off += 2 << 20 {
		end := min(len(original), off+(2<<20))
		if n, err := v.WriteAt(ctx, original[off:end], int64(off)); err != nil || n != end-off {
			t.Fatal("stage", n, err)
		}
	}
	if err = v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	started := &atomic.Bool{}
	delayed := &v106ProviderSource{OfflineStore: store, started: started}
	uploader := &v106NoStallsUploader{FinalStore: store, started: started}
	v.store, v.finalStore = delayed, uploader
	key := fmt.Sprintf("final/%s/large-spooled.bin", v.m.VolumeID)
	if err = v.Finalize(ctx, key, int64(len(original)), digest(original)); err != nil {
		t.Fatal(err)
	}
	if uploader.uploads.Load() != 1 || delayed.gets.Load() == 0 {
		t.Fatal("expected one verified spool and one publication")
	}
	if used, _ := budget.Stats(); used != 0 {
		t.Fatal("leaked spool reservation", used)
	}
	got, err := store.OpenFinal(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(got)
	closeErr := got.Close()
	if err != nil || closeErr != nil || !bytes.Equal(body, original) {
		t.Fatal("independent local-cloud readback differs", err, closeErr)
	}
}
