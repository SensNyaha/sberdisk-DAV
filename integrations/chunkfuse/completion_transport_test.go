//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type completionTransientGET struct {
	chunkfs.OfflineStore
	cause error
	gets  atomic.Int64
}

func (s *completionTransientGET) Get(_ context.Context, _ string) ([]byte, error) {
	s.gets.Add(1)
	return nil, s.cause
}

// Failed transport does not prove wrong torrent pieces or remote SHA-256.
// Both clean and staged verification must return the provider failure while
// retaining the acknowledged local records and not dispatching PUTs.
func TestCompletionTransientSourceGETIsNotCorrupt(t *testing.T) {
	root := t.TempDir()
	cloud := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	dir := filepath.Join(root, "volume")
	v, err := chunkfs.Open(chunkfs.Options{Dir: dir, Store: cloud, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x2b}, 4096)
	if n, err := v.WriteAt(context.Background(), payload, 0); n != len(payload) || err != nil {
		t.Fatalf("write: %d %v", n, err)
	}
	if err := v.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}

	temporary := errors.New("temporary source GET unavailable")
	failing := &completionTransientGET{OfflineStore: cloud, cause: temporary}
	v, err = chunkfs.Open(chunkfs.Options{Dir: dir, Store: failing, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	meta, err := parseCompletionTorrent(completionMetainfo([]string{"source.bin"}, [][]byte{payload}, false))
	if err != nil {
		t.Fatal(err)
	}
	for _, staged := range []bool{false, true} {
		t.Run(map[bool]string{false: "clean", true: "staged"}[staged], func(t *testing.T) {
			if staged {
				// Leave one byte dependent on the remote generation.
				partial := payload[:len(payload)-1]
				if n, e := v.WriteAt(context.Background(), partial, 0); n != len(partial) || e != nil {
					t.Fatalf("stage overlay: %d %v", n, e)
				}
			}
			err := readCompletionPieces(context.Background(), meta, []*chunkfs.Volume{v}, make([]completionEntry, 1), staged)
			if !errors.Is(err, temporary) || errors.Is(err, chunkfs.ErrCorrupt) {
				t.Fatalf("transport failure misclassified as integrity defect: %v", err)
			}
		})
	}
	if gets := failing.gets.Load(); gets != 2 {
		t.Fatalf("source GET count = %d, want 2", gets)
	}
	if stage := v.StageBytes(); stage != int64(len(payload)-1) {
		t.Fatalf("failed verification pruned %d stage bytes", stage)
	}
	if _, ok := v.FinalState(); ok {
		t.Fatal("transport failure published a final")
	}
}
