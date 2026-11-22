//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// largeStockManifestBytes observes an immutable snapshot of exactly one
// source manifest without requiring the active owner to stop writing.
// Only a temporarily absent path is retried; malformed or ambiguous
// manifests still fail closed in the calling test.
func largeStockManifestBytes(ctx context.Context, state string) ([]byte, error) {
	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	pattern := filepath.Join(state, "volumes", "*", "manifest.json")
	for {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, fmt.Errorf("manifest glob: %w", err)
		}
		if len(matches) > 1 {
			return nil, fmt.Errorf("expected one source manifest, observed %d", len(matches))
		}
		if len(matches) == 1 {
			raw, err := os.ReadFile(matches[0])
			if err == nil {
				return raw, nil
			}
			if !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("read source manifest: %w", err)
			}
		}
		select {
		case <-waitCtx.Done():
			return nil, fmt.Errorf("source manifest not available in bounded observation: %w", waitCtx.Err())
		case <-ticker.C:
		}
	}
}

func TestLargeStockManifestBytesWaitsForManifest(t *testing.T) {
	state := t.TempDir()
	path := filepath.Join(state, "volumes", "source", "manifest.json")
	done := make(chan error, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			done <- err
			return
		}
		done <- os.WriteFile(path, []byte("{\"version\":4}"), 0600)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	raw, err := largeStockManifestBytes(ctx, state)
	if err != nil || string(raw) != "{\"version\":4}" {
		t.Fatalf("delayed manifest observation: bytes=%q err=%v", raw, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestLargeStockManifestBytesRefusesAmbiguousSources(t *testing.T) {
	state := t.TempDir()
	for _, id := range []string{"source-a", "source-b"} {
		dir := filepath.Join(state, "volumes", id)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := largeStockManifestBytes(context.Background(), state); err == nil {
		t.Fatal("ambiguous source manifests accepted")
	}
}

func TestLargeStockManifestBytesMissingFailsBounded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 130*time.Millisecond)
	defer cancel()
	if _, err := largeStockManifestBytes(ctx, t.TempDir()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("missing source manifest did not fail on deadline: %v", err)
	}
}
