//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// largeStockBase preserves an opt-in offline test workspace on failure.
// Live-provider tests use their separate, explicitly scoped /data directory.
func largeStockBase(t *testing.T, label string) string {
	t.Helper()
	parent := os.Getenv("SBERDISK_LARGE_STOCK_ARTIFACT_PARENT")
	if parent == "" {
		return filepath.Join(t.TempDir(), label)
	}
	root, err := createLargeStockArtifactRoot(parent, label)
	if err != nil {
		t.Fatal("create durable large-stock test workspace:", err)
	}
	t.Cleanup(func() {
		failed := t.Failed()
		if failed {
			t.Logf("failed large-stock test artifacts retained at %q; inspect before cleanup", root)
		}
		if err := cleanupLargeStockArtifacts(root, failed); err != nil {
			t.Errorf("remove successful large-stock test workspace %q: %v", root, err)
		}
	})
	return filepath.Join(root, label)
}

func createLargeStockArtifactRoot(parent, label string) (string, error) {
	if !filepath.IsAbs(parent) {
		return "", fmt.Errorf("artifact parent must be absolute: %q", parent)
	}
	fi, err := os.Stat(parent)
	if err != nil {
		return "", fmt.Errorf("stat artifact parent: %w", err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("artifact parent is not a directory: %q", parent)
	}
	return os.MkdirTemp(parent, "sberdav-"+label+"-*")
}

func cleanupLargeStockArtifacts(root string, failed bool) error {
	if failed {
		return nil
	}
	return os.RemoveAll(root)
}

func TestLargeStockArtifactsRetainOnFailure(t *testing.T) {
	parent := t.TempDir()
	root, err := createLargeStockArtifactRoot(parent, "large-ordinary")
	if err != nil {
		t.Fatal(err)
	}
	content := filepath.Join(root, "large-ordinary", "owner.log")
	if err := os.Mkdir(filepath.Dir(content), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(content, []byte("failure evidence"), 0600); err != nil {
		t.Fatal(err)
	}
	// Failure leaves the one-use directory and logs intact for investigation.
	if err := cleanupLargeStockArtifacts(root, true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(content)
	if err != nil || string(got) != "failure evidence" {
		t.Fatalf("failed run discarded its evidence: data=%q err=%v", got, err)
	}
	if err := cleanupLargeStockArtifacts(root, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful cleanup left workspace behind: %v", err)
	}
}

// A real failing test triggers the testing framework's cleanup callback.
// Run it in a subprocess so its intended FAIL cannot fail the parent suite.
func TestLargeStockBaseRetainsActualFailure(t *testing.T) {
	parent := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestLargeStockBaseDeliberateFailure$", "-test.v")
	cmd.Env = append(os.Environ(),
		"SBERDISK_LARGE_STOCK_FAIL_CHILD=1",
		"SBERDISK_LARGE_STOCK_ARTIFACT_PARENT="+parent)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("deliberately failing stock test unexpectedly passed: %s", out)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 1 {
		t.Fatalf("failed run did not retain exactly one private workspace: entries=%v err=%v; child output: %s", entries, err, out)
	}
	logPath := filepath.Join(parent, entries[0].Name(), "large-ordinary", "owner.log")
	got, err := os.ReadFile(logPath)
	if err != nil || string(got) != "crash evidence" {
		t.Fatalf("failed run discarded its journal fixture: bytes=%q err=%v; child output: %s", got, err, out)
	}
}

func TestLargeStockBaseDeliberateFailure(t *testing.T) {
	if os.Getenv("SBERDISK_LARGE_STOCK_FAIL_CHILD") != "1" {
		t.Skip("only exercised by the subprocess failure acceptance")
	}
	base := largeStockBase(t, "large-ordinary")
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "owner.log"), []byte("crash evidence"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Fatal("deliberate test failure; leave the generated directory for inspection")
}

func TestLargeStockBaseSuccessfulRunCleansOnlyOwnDirectory(t *testing.T) {
	parent := t.TempDir()
	t.Setenv("SBERDISK_LARGE_STOCK_ARTIFACT_PARENT", parent)
	keep := filepath.Join(parent, "existing-evidence")
	if err := os.WriteFile(keep, []byte("retain"), 0600); err != nil {
		t.Fatal(err)
	}
	var root string
	if !t.Run("successful-stock-profile", func(t *testing.T) {
		base := largeStockBase(t, "large-ordinary")
		root = filepath.Dir(base)
		if err := os.Mkdir(base, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "owner.log"), []byte("ok"), 0600); err != nil {
			t.Fatal(err)
		}
	}) {
		t.Fatal("child test unexpectedly failed")
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful test left generated workspace: %v", err)
	}
	if contents, err := os.ReadFile(keep); err != nil || string(contents) != "retain" {
		t.Fatalf("successful test touched unrelated evidence: %q, %v", contents, err)
	}
}

func TestLargeStockArtifactsUniqueAndBounded(t *testing.T) {
	parent := t.TempDir()
	first, err := createLargeStockArtifactRoot(parent, "large-multifile")
	if err != nil {
		t.Fatal(err)
	}
	second, err := createLargeStockArtifactRoot(parent, "large-multifile")
	if err != nil {
		t.Fatal(err)
	}
	if first == second || filepath.Dir(first) != parent || filepath.Dir(second) != parent {
		t.Fatalf("artifact directories are not distinct children of parent")
	}
	for _, root := range []string{first, second} {
		fi, err := os.Stat(root)
		if err != nil || !fi.IsDir() || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0700) {
			t.Fatalf("artifact root %q is not private: info=%v err=%v", root, fi, err)
		}
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := createLargeStockArtifactRoot("relative", "large-ordinary"); err == nil {
		t.Fatal("relative artifact parent accepted")
	}
	if _, err := createLargeStockArtifactRoot(filepath.Join(parent, "missing"), "large-ordinary"); err == nil {
		t.Fatal("missing artifact parent accepted")
	}
	file := filepath.Join(parent, "not-directory")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := createLargeStockArtifactRoot(file, "large-ordinary"); err == nil {
		t.Fatal("non-directory artifact parent accepted")
	}
}
