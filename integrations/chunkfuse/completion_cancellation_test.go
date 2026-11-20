//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"example.com/go-sberdisk/pkg/chunkfs"
)

// Unlike a failed SHA-1 piece, an interrupted provider GET does not establish
// corruption. The retrying completion worker must retain that distinction.
type completionCanceledGET struct {
	chunkfs.OfflineStore
	entered chan struct{}
}

func (s *completionCanceledGET) Get(ctx context.Context, key string) ([]byte, error) {
	select {
	case s.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestCompletionCanceledSourceGETIsNotCorrupt(t *testing.T) {
	root := t.TempDir()
	offline := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	dir := filepath.Join(root, "volume")
	v, err := chunkfs.Open(chunkfs.Options{Dir: dir, Store: offline, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x5c}, 4096)
	if n, err := v.WriteAt(context.Background(), payload, 0); n != len(payload) || err != nil {
		t.Fatalf("stage: %d %v", n, err)
	}
	if err := v.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}

	blocked := &completionCanceledGET{OfflineStore: offline, entered: make(chan struct{}, 1)}
	v, err = chunkfs.Open(chunkfs.Options{Dir: dir, Store: blocked, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	meta, err := parseCompletionTorrent(completionMetainfo([]string{"source.bin"}, [][]byte{payload}, false))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		deadline bool
		want     error
	}{
		{"cancel", false, context.Canceled},
		{"deadline", true, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ctx context.Context
			var cancel context.CancelFunc
			if tc.deadline {
				ctx, cancel = context.WithTimeout(context.Background(), time.Second)
			} else {
				ctx, cancel = context.WithCancel(context.Background())
			}
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- readCompletionPieces(ctx, meta, []*chunkfs.Volume{v}, make([]completionEntry, 1), false)
			}()
			select {
			case <-blocked.entered:
			case <-time.After(5 * time.Second):
				cancel()
				t.Fatal("remote GET did not begin")
			}
			if !tc.deadline {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, tc.want) || errors.Is(err, chunkfs.ErrCorrupt) {
					t.Fatalf("interrupted GET misclassified as corruption: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("interrupted verification never released its source")
			}
		})
	}
}
