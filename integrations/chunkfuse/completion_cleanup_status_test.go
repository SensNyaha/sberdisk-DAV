//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestCompletionCleanupStatusReadsDurableReceiptsOnly(t *testing.T) {
	f := newPurgeFixture(t)
	plan, digest := f.plan(t)
	f.failAt = 2
	if err := executeCompletionPurge(t.Context(), f.n, f.q, plan, digest, f.journal, f.proof, false, false); !sdk.IsStatus(err, http.StatusServiceUnavailable) {
		t.Fatal("expected the second purge request to stop with an unconfirmed intent", err)
	}
	root := filepath.Dir(f.state)
	cli := currentCompletionCLI(t, false)
	status := func(flags ...string) ([]byte, error) {
		args := []string{"-action", "completion-cleanup-status", "-completion-queue", f.q.dir}
		return exec.CommandContext(t.Context(), cli, append(args, flags...)...).CombinedOutput()
	}
	check := func(t *testing.T, want completionCleanupStatus) {
		t.Helper()
		before, err := gcEvidenceDigest(root)
		if err != nil {
			t.Fatal(err)
		}
		transfer := f.budget.Stats()
		out, err := status()
		var got completionCleanupStatus
		if err != nil || json.Unmarshal(out, &got) != nil || got != want {
			t.Fatalf("cleanup status differs: %v %s", err, out)
		}
		for _, value := range []string{f.q.dir, f.root, digest, plan.Sources[0].Key} {
			if bytes.Contains(out, []byte(value)) {
				t.Fatal("cleanup status disclosed private evidence")
			}
		}
		after, err := gcEvidenceDigest(root)
		if err != nil || after != before || f.budget.Stats() != transfer || f.posts.Load() != 2 {
			t.Fatal("status changed evidence or used the provider", err)
		}
	}
	want := completionCleanupStatus{
		LocalOnly: true, SoftDelete: cleanupJournalStatus{Completed: 2},
		Purge: cleanupJournalStatus{FencePresent: true, NeedsReview: true, Phase: "blocked", Confirmed: 1, RecordedIntents: 1, Untouched: plan.SourceObjects - 2},
	}
	check(t, want)
	t.Run("read-only-filesystem", func(t *testing.T) {
		if err := syscall.Mount(f.q.dir, f.q.dir, "", syscall.MS_BIND, ""); err != nil {
			if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
				t.Skip("read-only bind mount requires CAP_SYS_ADMIN")
			}
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := syscall.Unmount(f.q.dir, 0); err != nil {
				t.Error(err)
			}
		})
		if err := syscall.Mount("", f.q.dir, "", syscall.MS_BIND|syscall.MS_REMOUNT|syscall.MS_RDONLY, ""); err != nil {
			t.Fatal(err)
		}
		check(t, want)
	})
	if _, err := status("-approve-live-cleanup"); err == nil {
		t.Fatal("status accepted a mutation approval")
	}
	fence := filepath.Join(f.q.dir, "purge-active.json")
	if err := os.Remove(fence); err != nil {
		t.Fatal(err)
	}
	want.Purge.FencePresent = false
	check(t, want)
	if err := f.q.save("purge-active.json", completionGCFence{Version: 1, PlanSHA256: strings.Repeat("a", 64)}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.q.cleanupStatus(t.Context()); !errors.Is(err, errNSInvalid) {
		t.Fatal("mismatched fence was accepted by the local reader", err)
	}
	out, err := status()
	if err == nil || !bytes.Contains(out, []byte("local completion action failed; queue retained")) || bytes.Contains(out, []byte(f.q.dir)) {
		t.Fatalf("status ignored an unmatched purge fence or disclosed the queue: %v %s", err, out)
	}
}

func TestCompletionCleanupStatusClassifiesRetainedGCSource(t *testing.T) {
	const sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	var status cleanupJournalStatus
	if err := status.observe(sha, sha, "partial", 4, map[string]string{
		"chunkfs/confirmed": "confirmed",
		"chunkfs/retained":  "retained",
	}); err != nil {
		t.Fatal(err)
	}
	want := cleanupJournalStatus{
		FencePresent: true, NeedsReview: true, Phase: "partial",
		Confirmed: 1, Retained: 1, Untouched: 2,
	}
	if status != want {
		t.Fatalf("partial cleanup status differs: got=%+v want=%+v", status, want)
	}
}
