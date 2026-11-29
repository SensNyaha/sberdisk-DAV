package chunkfs

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
)

type writeProgressStore struct {
	OfflineStore
	progress   *WriteProgress
	t          *testing.T
	puts, gets int
}

func (s *writeProgressStore) PutOnce(ctx context.Context, key string, data []byte) error {
	s.puts++
	if s.progress.Phase() != WritePressureUpload {
		s.t.Errorf("upload phase = %s", s.progress.Phase())
	}
	return s.OfflineStore.PutOnce(ctx, key, data)
}

func (s *writeProgressStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.gets++
	if s.progress.Phase() != WritePressureVerify {
		s.t.Errorf("verification phase = %s", s.progress.Phase())
	}
	return s.OfflineStore.Get(ctx, key)
}

func TestWriteProgressPressureCommit(t *testing.T) {
	root := t.TempDir()
	ctx, progress := WithWriteProgress(t.Context())
	store := &writeProgressStore{OfflineStore: OfflineStore{Root: filepath.Join(root, "cloud")}, progress: progress, t: t}
	v := createVolume(t, filepath.Join(root, "volume"), store, 4096, 4096)
	defer v.Close()
	first := bytes.Repeat([]byte{17}, 4096)
	if n, err := v.WriteAt(ctx, first, 0); n != len(first) || err != nil || progress.Phase() != WriteRecordCommit {
		t.Fatalf("stage %d %v phase=%s", n, err, progress.Phase())
	}
	if n, err := v.WriteAt(ctx, []byte("next"), 4096); n != 4 || err != nil {
		t.Fatalf("pressure write %d %v", n, err)
	}
	if store.puts != 1 || store.gets != 1 || v.HasPending() || progress.Phase() != WriteRecordCommit {
		t.Fatalf("unexpected pressure result puts=%d gets=%d phase=%s", store.puts, store.gets, progress.Phase())
	}
}

func TestWriteProgressContextIsolation(t *testing.T) {
	ctx, p := WithWriteProgress(t.Context())
	_, other := WithWriteProgress(t.Context())
	MarkWritePhase(context.WithoutCancel(ctx), WritePressureUpload)
	MarkWritePhase(t.Context(), WritePressureCommit)
	if p.Phase() != WritePressureUpload || other.Phase() != WriteLookup {
		t.Fatal("progress lost or leaked between contexts")
	}
	if WritePhase(999).String() != "unknown" {
		t.Fatal("unrecognized label")
	}
}
