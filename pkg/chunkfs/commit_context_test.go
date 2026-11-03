package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

// On the first remote upload request, cancel the original transient FUSE
// context. The already fsynced PUT must finish under a separate bounded
// context; its immutable key must never be re-POSTed.
type cancelOnUploadStore struct {
	OfflineStore
	cancel   context.CancelFunc
	mu       sync.Mutex
	puts     int
	verified bool
}

func (s *cancelOnUploadStore) PutOnce(ctx context.Context, key string, p []byte) error {
	s.mu.Lock()
	s.puts++
	s.mu.Unlock()
	s.cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.OfflineStore.PutOnce(ctx, key, p)
}
func (s *cancelOnUploadStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	s.verified = true
	s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.OfflineStore.Get(ctx, key)
}
func TestV103DurablePUTSurvivesTransientRequesterCancellation(t *testing.T) {
	base := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	remote := &cancelOnUploadStore{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}, cancel: cancel}
	v := createVolume(t, filepath.Join(base, "volume"), remote, 4096, 8192)
	want := bytes.Repeat([]byte{0x9c}, 4096)
	if n, err := v.WriteAt(ctx, want, 0); err != nil || n != len(want) {
		t.Fatalf("stage write %d: %v", n, err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatalf("request cancellation stranded durable PUT: %v", err)
	}
	if ctx.Err() != context.Canceled {
		t.Fatal("injection did not cancel caller context")
	}
	if v.HasPending() {
		t.Fatal("committed object was left as an unknown PUT")
	}
	remote.mu.Lock()
	puts, verified := remote.puts, remote.verified
	remote.mu.Unlock()
	if puts != 1 || !verified {
		t.Fatalf("unexpected remote operations puts=%d verified=%t", puts, verified)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, filepath.Join(base, "volume"), remote.OfflineStore, 4096, 8192)
	defer v.Close()
	if got := readAll(t, v, len(want)); !bytes.Equal(got, want) {
		t.Fatal("restart lost verified cancelled-request PUT")
	}
	t.Log("V103_REQUEST_CANCEL_AFTER_DURABLE_INTENT_FINISHES_ONCE_PASS")
}
func TestV103CancellationBeforeIntentCreatesNoUnknownPUT(t *testing.T) {
	base := t.TempDir()
	store := OfflineStore{Root: filepath.Join(base, "cloud")}
	v := createVolume(t, filepath.Join(base, "volume"), store, 4096, 8192)
	defer v.Close()
	ctx, cancel := context.WithCancel(context.Background())
	want := bytes.Repeat([]byte{0xab}, 4096)
	if n, err := v.WriteAt(ctx, want, 0); err != nil || n != len(want) {
		t.Fatalf("stage write %d: %v", n, err)
	}
	cancel()
	if err := v.Sync(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request unexpectedly uploaded: %v", err)
	}
	if v.HasPending() {
		t.Fatal("canceled request created an uncertain PUT intent")
	}
	if len(v.RemoteBlocks()) != 0 {
		t.Fatal("canceled-before-intent request uploaded remote data")
	}
	if v.StageBytes() != 4096 {
		t.Fatalf("cancel lost acknowledged local journal: %d", v.StageBytes())
	}
	if err := v.Sync(context.Background()); err != nil {
		t.Fatalf("later authorized flush cannot continue: %v", err)
	}
	if got := readAll(t, v, len(want)); !bytes.Equal(got, want) {
		t.Fatal("cancelled request damaged durable bytes")
	}
	t.Log("V103_REQUEST_CANCEL_BEFORE_INTENT_NO_UNKNOWN_PUT_PASS")
}
