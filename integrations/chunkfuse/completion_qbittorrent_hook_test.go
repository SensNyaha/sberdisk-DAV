//go:build linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestQBittorrentCompletionHookPassesOnlyValidatedInfohash(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("POSIX shell unavailable")
	}
	dir := filepath.Join(t.TempDir(), "hook test bin")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Clean("../../deploy/qbittorrent/sberdisk-complete.sh")
	capture := filepath.Join(dir, "captured argv")
	fakeCLI := filepath.Join(dir, "fake chunkfuse")
	fake := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$HOOK_CAPTURE\"\n"
	if err := os.WriteFile(fakeCLI, []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	const infohash = "0123456789abcdef0123456789abcdef01234567"
	cmd := exec.CommandContext(testHookContext(t), "sh", hook, infohash)
	cmd.Env = append(os.Environ(),
		"SBERDISK_COMPLETION_QUEUE=/private/queue path",
		"SBERDISK_CHUNKFUSE_BIN="+fakeCLI,
		"HOOK_CAPTURE="+capture,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("hook failed: %v: %s", err, output)
	}
	got, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-action", "enqueue-completion", "-completion-queue", "/private/queue path", "-completion-infohash", infohash}
	if lines := strings.Split(strings.TrimSuffix(string(got), "\n"), "\n"); !reflect.DeepEqual(lines, want) {
		t.Fatalf("hook argv mismatch: got %q want %q", lines, want)
	}
}

func TestQBittorrentCompletionHookRejectsInvalidInfohashWithoutExec(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("POSIX shell unavailable")
	}
	dir := filepath.Join(t.TempDir(), "hook test bin")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Clean("../../deploy/qbittorrent/sberdisk-complete.sh")
	capture := filepath.Join(dir, "captured argv")
	fakeCLI := filepath.Join(dir, "fake chunkfuse")
	if err := os.WriteFile(fakeCLI, []byte("#!/bin/sh\ntouch \"$HOOK_CAPTURE\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{}, {"0123456789abcdef0123456789abcdef0123456"}, {"0123456789abcdef0123456789abcdef01234567;touch /tmp/injected"}, {"-", "0123456789abcdef0123456789abcdef01234567"}} {
		cmd := exec.CommandContext(testHookContext(t), "sh", append([]string{hook}, args...)...)
		cmd.Env = append(os.Environ(),
			"SBERDISK_COMPLETION_QUEUE=/private/queue",
			"SBERDISK_CHUNKFUSE_BIN="+fakeCLI,
			"HOOK_CAPTURE="+capture,
		)
		if err := cmd.Run(); err == nil {
			t.Fatalf("invalid hook arguments accepted: %q", args)
		}
		if _, err := os.Lstat(capture); !os.IsNotExist(err) {
			t.Fatalf("invalid infohash executed CLI: args=%q err=%v", args, err)
		}
	}
}

func testHookContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}
