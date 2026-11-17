package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"
	"time"
)

func TestStreamPinsRetiredSourcesUntilCloseAndOwnerRelease(t *testing.T) {
	ctx := context.Background()
	v, store, original, dir := finalFixture(t)
	defer v.Close()
	snapshot, err := v.OpenStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	second, err := v.OpenStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	current := append([]byte(nil), original...)
	copy(current, bytes.Repeat([]byte{211}, 4096))
	if _, err = v.WriteAt(ctx, current[:4096], 0); err != nil {
		t.Fatal(err)
	}
	if err = v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("final/%s/pinned.bin", v.VolumeID())
	if err = v.Finalize(ctx, key, int64(len(current)), digest(current)); err != nil {
		t.Fatal("publication while snapshot open", err)
	}
	if err = v.GarbageCollect(ctx); !errors.Is(err, ErrBusy) {
		t.Fatalf("GC with a live snapshot must refuse before pruning: %v", err)
	}
	state, _ := v.FinalState()
	if state.Pruning || state.GCKey != "" || state.GCDone {
		t.Fatal("busy reader changed cleanup state")
	}
	for _, key := range v.RetiredBlocks() {
		if exists, err := store.ChunkExists(ctx, key); err != nil || !exists {
			t.Fatal("retired snapshot source was deleted", err)
		}
	}
	if err = v.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096}); !errors.Is(err, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatal("owner lock released before snapshot close", err)
	}
	got, err := io.ReadAll(snapshot)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("snapshot lost old generation after owner close", err)
	}
	if err = snapshot.Close(); err != nil {
		t.Fatal(err)
	}
	if err = snapshot.Close(); err != nil {
		t.Fatal("repeat close", err)
	}
	if other, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096}); !errors.Is(err, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatal("first close released another snapshot's owner lock", err)
	}
	if err = second.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal("last snapshot did not release owner lock", err)
	}
	defer v.Close()
	if err = v.GarbageCollect(ctx); err != nil {
		t.Fatal("GC after last snapshot close", err)
	}
	got = make([]byte, len(current))
	if n, err := v.ReadAt(ctx, got, 0); err != nil || n != len(got) || !bytes.Equal(got, current) {
		t.Fatal("cold final-only read", err)
	}
}

type streamHeldGet struct {
	Store
	entered, release chan struct{}
	once             sync.Once
}

func (s *streamHeldGet) Get(ctx context.Context, key string) ([]byte, error) {
	s.once.Do(func() { close(s.entered) })
	select {
	case <-s.release:
		return s.Store.Get(ctx, key)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestStreamPinsInFlightReadUntilConcurrentCloseCompletes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	v, store, original, dir := finalFixture(t)
	defer v.Close()
	key := fmt.Sprintf("final/%s/inflight.bin", v.VolumeID())
	if err := v.Finalize(ctx, key, int64(len(original)), digest(original)); err != nil {
		t.Fatal(err)
	}
	gate := &streamHeldGet{Store: store, entered: make(chan struct{}), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(gate.release) }) }
	defer release()
	v.store = gate
	s, err := v.OpenStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	read := make(chan error, 1)
	go func() {
		got := make([]byte, 4096)
		n, err := io.ReadFull(s, got)
		if err == nil && (n != len(got) || !bytes.Equal(got, original[:4096])) {
			err = ErrCorrupt
		}
		read <- err
	}()
	select {
	case <-gate.entered:
	case <-ctx.Done():
		t.Fatal("read did not enter the held source GET")
	}
	closed := make(chan error, 1)
	go func() { closed <- s.Close() }()
	select {
	case err := <-closed:
		t.Fatal("Close released a source still being read", err)
	case <-time.After(25 * time.Millisecond):
	}
	if err := v.GarbageCollect(ctx); !errors.Is(err, ErrBusy) {
		t.Fatal("in-flight reader did not block GC", err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096}); !errors.Is(err, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatal("in-flight read lost owner lock", err)
	}
	release()
	for _, done := range []<-chan error{read, closed} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("owned read/close did not finish")
		}
	}
	other, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err = other.GarbageCollect(ctx); err != nil {
		t.Fatal("cold owner cleanup after read completion", err)
	}
}
