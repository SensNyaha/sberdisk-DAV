package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVolumeOversizedManifestFailsClosedWithoutLosingStage(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dir := filepath.Join(root, "volume")
	cloud := OfflineStore{Root: filepath.Join(root, "cloud")}
	v := createVolume(t, dir, cloud, 4096, 4096)
	payload := []byte("durable acknowledged bytes")
	if n, err := v.WriteAt(ctx, payload, 17); err != nil || n != len(payload) {
		t.Fatalf("write: %d %v", n, err)
	}
	original, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	stagedPath := v.recPath(v.m.Records[0].Seq)
	if err = v.Close(); err != nil {
		t.Fatal(err)
	}

	manifestPath := filepath.Join(dir, "manifest.json")
	if err = os.Truncate(manifestPath, maxManifestBytes+1); err != nil {
		t.Fatal(err)
	}
	failed, err := OpenExisting(Options{Dir: dir, Store: cloud, BlockBytes: 4096, MaxStageBytes: 4096})
	if failed != nil {
		failed.Close()
		t.Fatal("oversized manifest was accepted")
	}
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("oversized manifest classification: %v", err)
	}
	if info, err := os.Stat(manifestPath); err != nil || info.Size() != maxManifestBytes+1 {
		t.Fatalf("original oversized evidence was changed: %v", err)
	}
	if got, err := os.ReadFile(stagedPath); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("stage destroyed by failed reopen: %v", err)
	}

	// Recovery is a manual restoration of an exact retained manifest, not a
	// provider upload. Failed OpenExisting must have released the owner lock.
	if err := os.WriteFile(manifestPath, original, 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenExisting(Options{Dir: dir, Store: cloud, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatalf("reopen after restoring valid metadata: %v", err)
	}
	defer reopened.Close()
	got := make([]byte, 17+len(payload))
	if n, err := reopened.ReadAt(ctx, got, 0); err != nil || n != len(got) || !bytes.Equal(got[17:], payload) {
		t.Fatalf("restored staged contents: n=%d err=%v", n, err)
	}
}

func TestManifestWriterRespectsReopenBound(t *testing.T) {
	dir := t.TempDir()
	v := createVolume(t, filepath.Join(dir, "volume"), OfflineStore{Root: filepath.Join(dir, "cloud")}, 4096, 4096)
	defer v.Close()
	raw, err := marshalManifestBounded(v.m, maxManifestBytes)
	if err != nil || len(raw) == 0 {
		t.Fatalf("valid manifest serialization: %v", err)
	}
	if _, err := marshalManifestBounded(v.m, int64(len(raw)-1)); !errors.Is(err, ErrBudget) {
		t.Fatalf("writer accepted a manifest larger than its configured reopen bound: %v", err)
	}
	again, err := marshalManifestBounded(v.m, int64(len(raw)))
	if err != nil || !bytes.Equal(again, raw) {
		t.Fatalf("exact-limit manifest was refused: %v", err)
	}
}
