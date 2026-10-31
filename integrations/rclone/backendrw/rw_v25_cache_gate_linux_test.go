//go:build linux

package backendrw

import (
	"context"
	"github.com/rclone/rclone/fs/config/configmap"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV25RWBackendRequiresPersistentSeparateCacheBeforeCloud(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := configmap.Simple{
		"sandbox_root": testRoot,
		"token_file":   "/nonexistent/v25/offline-token.json",
		"journal_dir":  dir,
	}
	_, err := NewFs(ctx, "v25", "", cfg)
	if err == nil || !strings.Contains(err.Error(), "vfs_cache_dir is required") {
		t.Fatalf("missing cache gate bypassed: %v", err)
	}
	// Passing the same journal as cache must fail before attempting to
	// access the nonexistent credential file or remote server.
	cfg["vfs_cache_dir"] = dir
	_, err = NewFs(ctx, "v25", "", cfg)
	if err == nil || !strings.Contains(err.Error(), "must not overlap") {
		t.Fatalf("overlapping cache gate bypassed: %v", err)
	}
	child := filepath.Join(dir, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	cfg["vfs_cache_dir"] = child
	_, err = NewFs(ctx, "v25", "", cfg)
	if err == nil || !strings.Contains(err.Error(), "must not overlap") {
		t.Fatalf("nested cache gate bypassed: %v", err)
	}
	cfg["vfs_cache_dir"] = filepath.Join(dir, "does-not-exist")
	_, err = NewFs(ctx, "v25", "", cfg)
	if err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("nonexistent cache gate bypassed: %v", err)
	}
}

func TestV25RWCacheDirMatchesActualRcloneConfiguration(t *testing.T) {
	for _, tc := range []struct {
		declared, actual string
		wantError        bool
	}{
		{"/durable/cache", "/durable/cache", false},
		{"/durable/cache/", "/durable/cache", false},
		{"/durable/cache", "/tmp/overlay-cache", true},
		{"/durable/cache", "", true},
		{"relative/cache", "/durable/cache", true},
		{"/durable/cache", "relative/cache", true},
	} {
		err := requireMatchingCacheDir(tc.declared, tc.actual)
		if (err != nil) != tc.wantError {
			t.Fatalf("declared=%q actual=%q err=%v", tc.declared, tc.actual, err)
		}
	}
}
