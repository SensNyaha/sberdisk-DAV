//go:build linux

package backendrw

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rclone/rclone/fs/config/configmap"
)

const testRoot = "/_go_sberdisk_rwtest_offlinetest2026"

func TestRWStoragePreflightRejectsUnsafePaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(dir, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		journal, cache string
	}{
		{"same", dir, dir},
		{"cache_under_journal", dir, child},
		{"journal_under_cache", child, dir},
		{"relative_journal", "not-an-absolute-path", dir},
		{"missing_cache", dir, filepath.Join(dir, "missing")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := InspectRWStorage(testRoot, tc.journal, tc.cache); err == nil {
				t.Fatal("unsafe RW layout accepted")
			}
		})
	}
	// Even an indirect parent symlink must not evade path-overlap checks.
	alias := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectRWStorage(testRoot, child, alias); err == nil ||
		!strings.Contains(err.Error(), "real directories") {
		t.Fatalf("aliased cache should be rejected: %v", err)
	}
	if err := os.Chmod(child, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectRWStorage(testRoot, dir, child); err == nil {
		t.Fatal("insecure cache accepted")
	}
}

func TestRWBackendRefusesOverlayBeforeNetwork(t *testing.T) {
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(journal, &st); err != nil {
		t.Fatal(err)
	}
	if !ephemeralJournalFSType(int64(st.Type)) {
		t.Skip("temporary journal on durable filesystem; no cloud client should be started in test")
	}
	cache := t.TempDir()
	if err := os.Chmod(cache, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Token file does NOT exist. NewFs must stop at the ephemeral-storage
	// check before it can attempt any cloud request or credentials read.
	_, err := NewFs(ctx, "rwtest", "", configmap.Simple{
		"token_file":    "/nonexistent/offline/fixture-token.json",
		"sandbox_root":  testRoot,
		"journal_dir":   journal,
		"vfs_cache_dir": cache,
	})
	if !errors.Is(err, ErrEphemeralJournalStorage) {
		t.Fatalf("RW allowed container-layer journal: %v", err)
	}
}

func TestPreflightJSONDoesNotClaimDurability(t *testing.T) {
	body, err := json.Marshal(RWStoragePreflight{
		JournalFilesystemAllowed:  true,
		VFSCacheFilesystemAllowed: true,
		PendingUploads:            1,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"journalFilesystemAllowed", "vfsCacheFilesystemAllowed", "pendingUploads"} {
		if !strings.Contains(string(body), expected) {
			t.Fatalf("field missing: %s", expected)
		}
	}
	if strings.Contains(string(body), "persistent") || strings.Contains(string(body), "durable") {
		t.Fatal("filesystem type check must not claim proven persistence")
	}
}
