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

type lostStagedFinalResponse struct {
	OfflineStore
	blocks, finals int
}

func (s *lostStagedFinalResponse) PutOnce(ctx context.Context, key string, data []byte) error {
	s.blocks++
	return s.OfflineStore.PutOnce(ctx, key, data)
}

func (s *lostStagedFinalResponse) PutPublishedOnce(ctx context.Context, final Publication, r io.Reader) error {
	s.finals++
	if err := s.OfflineStore.PutPublishedOnce(ctx, final, r); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

func TestStagedPublicationRetainsRecordsUntilVerifiedRecovery(t *testing.T) {
	t.Run("4KiB", func(t *testing.T) { testStagedPublicationRetainsRecordsUntilVerifiedRecovery(t, 4096) })
	t.Run("4MiB", func(t *testing.T) { testStagedPublicationRetainsRecordsUntilVerifiedRecovery(t, 4<<20) })
}

func testStagedPublicationRetainsRecordsUntilVerifiedRecovery(t *testing.T, block int64) {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	store := &lostStagedFinalResponse{OfflineStore: OfflineStore{Root: filepath.Join(dir, "cloud")}}
	opts := Options{Dir: filepath.Join(dir, "volume"), Store: store, BlockBytes: block, MaxStageBytes: 2 * block}
	v, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	base := bytes.Repeat([]byte{42}, int(block))
	if n, err := v.WriteAt(ctx, base, 0); err != nil || n != len(base) {
		t.Fatalf("write base: %d %v", n, err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	size := FinalDiskSpoolMaxBytes + 3
	overlay, tail := []byte("NEW"), []byte("EOF")
	for _, write := range []struct {
		offset int64
		data   []byte
	}{{8, overlay}, {size - 3, tail}} {
		if n, err := v.WriteAt(ctx, write.data, write.offset); n != len(write.data) || err != nil {
			t.Fatalf("stage overlay: %d %v", n, err)
		}
	}
	expected := make([]byte, size)
	copy(expected, base)
	copy(expected[8:], overlay)
	copy(expected[size-3:], tail)
	sum := digest(expected)
	const key = "files/staged.bin"
	if err := v.SyncSealed(ctx); err != nil || v.StageBytes() != 6 || store.blocks != 1 {
		t.Fatalf("sealed fsync changed the staged source: %v", err)
	}
	if err := v.BindStagedPublication(ctx, key); err != nil {
		t.Fatal(err)
	}
	if reserved := v.FinalRAMBytes(); reserved != 40<<20 {
		t.Fatalf("staged publication reservation: %d", reserved)
	}
	if _, err := v.WriteAt(ctx, []byte("x"), 0); !errors.Is(err, ErrPending) {
		t.Fatalf("staged source was not frozen: %v", err)
	}
	if err := v.Finalize(ctx, key, size, sum); !errors.Is(err, ErrPending) || store.blocks != 1 || store.finals != 1 {
		t.Fatalf("lost final response was not quarantined: %v", err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	wantRange := func(offset int64, expected []byte) {
		t.Helper()
		got := make([]byte, len(expected))
		if n, err := v.ReadAt(ctx, got, offset); n != len(got) || err != nil || !bytes.Equal(got, expected) {
			t.Fatalf("read offset %d: %d %v", offset, n, err)
		}
	}
	if v.StageBytes() != 6 || !errors.Is(v.SyncSealed(ctx), ErrPending) {
		t.Fatal("reopen did not retain unresolved staging")
	}
	wantRange(8, overlay)
	wantRange(size-3, tail)
	if err := v.RecoverFinal(ctx); err != nil {
		t.Fatal(err)
	}
	if f, ok := v.FinalState(); !ok || !f.Verified || f.SHA256 != sum || v.StageBytes() != 0 || store.blocks != 1 || store.finals != 1 {
		t.Fatal("final recovery failed to commit without replay")
	}
	if files, err := os.ReadDir(filepath.Join(opts.Dir, "stage")); err != nil || len(files) != 0 {
		t.Fatalf("verified publication did not free local staging: %v", err)
	}
	wantRange(8, overlay)
	wantRange(size-3, tail)
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	wantRange(8, overlay)
	wantRange(size-3, tail)
}
