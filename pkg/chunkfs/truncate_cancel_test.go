package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type cancelAfterBlockRead struct {
	OfflineStore
	afterRead func()
	puts      int
}

func (s *cancelAfterBlockRead) PutOnce(ctx context.Context, key string, data []byte) error {
	s.puts++
	return s.OfflineStore.PutOnce(ctx, key, data)
}

func (s *cancelAfterBlockRead) Get(ctx context.Context, key string) ([]byte, error) {
	data, err := s.OfflineStore.Get(ctx, key)
	if err == nil && s.afterRead != nil {
		cancel := s.afterRead
		s.afterRead = nil
		cancel()
	}
	return data, err
}

func savedManifest(t *testing.T, v *Volume) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(v.dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTruncateCancellationPreservesOriginalManifest(t *testing.T) {
	const block = 4096
	for _, tc := range []struct {
		name      string
		size      int64
		afterRead bool
	}{
		{name: "clean-grow", size: 3 * block},
		{name: "clean-shrink", size: 0},
		{name: "after-tail-read", size: 1025, afterRead: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			store := &cancelAfterBlockRead{OfflineStore: OfflineStore{Root: filepath.Join(root, "cloud")}}
			v := createVolume(t, filepath.Join(root, "state"), store, block, 2*block)
			defer v.Close()
			want := bytes.Repeat([]byte{9}, 2*block)
			if _, err := v.WriteAt(t.Context(), want, 0); err != nil {
				t.Fatal(err)
			}
			if err := v.Sync(t.Context()); err != nil {
				t.Fatal(err)
			}
			before, beforePuts := savedManifest(t, v), store.puts
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.afterRead {
				store.afterRead = cancel
			} else {
				cancel()
			}
			if err := v.Truncate(ctx, tc.size); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled truncate modified the file: %v", err)
			}
			if !bytes.Equal(savedManifest(t, v), before) || store.puts != beforePuts || v.HasPending() {
				t.Fatal("canceled truncate changed durable or remote state")
			}
			got := make([]byte, len(want))
			if n, err := v.ReadAt(t.Context(), got, 0); n != len(want) || err != nil || !bytes.Equal(got, want) {
				t.Fatalf("original bytes unavailable: n=%d err=%v", n, err)
			}
		})
	}
}

func TestSyncCancellationAfterSourceReadPreservesStaging(t *testing.T) {
	const block = 4096
	root := t.TempDir()
	store := &cancelAfterBlockRead{OfflineStore: OfflineStore{Root: filepath.Join(root, "cloud")}}
	v := createVolume(t, filepath.Join(root, "state"), store, block, block)
	defer v.Close()
	want := bytes.Repeat([]byte{4}, block)
	if _, err := v.WriteAt(t.Context(), want, 0); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	update := []byte{7, 8, 9}
	if _, err := v.WriteAt(t.Context(), update, 13); err != nil {
		t.Fatal(err)
	}
	copy(want[13:], update)
	before, beforePuts := savedManifest(t, v), store.puts
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	store.afterRead = cancel
	if err := v.Sync(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled staging flush was admitted: %v", err)
	}
	if !bytes.Equal(savedManifest(t, v), before) || store.puts != beforePuts || v.HasPending() {
		t.Fatal("canceled staging flush changed the manifest, issued PUT or left an intent")
	}
	if err := v.Sync(t.Context()); err != nil || store.puts != beforePuts+1 {
		t.Fatalf("first admitted flush of the staged update failed: %v", err)
	}
	got := make([]byte, len(want))
	if n, err := v.ReadAt(t.Context(), got, 0); n != len(want) || err != nil || !bytes.Equal(got, want) {
		t.Fatalf("acknowledged bytes changed: n=%d err=%v", n, err)
	}
}
