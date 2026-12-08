//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type gcCrashConfig struct{ State, Queue, Scope, Mount, PlanFile, SHA, Cut string }
type gcCrashAfterApply struct {
	chunkfs.OfflineStore
	cut string
}

func (s gcCrashAfterApply) DeleteChunkExpected(ctx context.Context, key string, id chunkfs.ObjectIdentity) error {
	if err := s.OfflineStore.DeleteChunkExpected(ctx, key, id); err != nil {
		return err
	}
	if err := completionCrashWrite(s.cut, map[string]int{"PID": os.Getpid()}); err != nil {
		return err
	}
	select {} // parent kills this exact owned process after observing the cut
}
func TestGCExecutionCrashHelper(t *testing.T) {
	file := os.Getenv("SBERDISK_GC_CRASH_CONFIG")
	if file == "" {
		t.Skip("owned offline child only")
	}
	var c gcCrashConfig
	if completionRead(file, &c) != nil {
		t.Fatal("private child config")
	}
	p, err := readApprovedGCPlan(c.PlanFile, c.SHA)
	if err != nil || p.Backend != "offline" || p.Scope != c.Scope {
		t.Fatal("offline-only child guard")
	}
	s := gcCrashAfterApply{chunkfs.OfflineStore{Root: c.Scope}, c.Cut}
	n, err := openNamespaceForReview(c.State, s.OfflineStore, 4096, 8192, 16384, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	q, err := openCompletionQueue(c.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.prepare(context.Background(), n, c.Mount); err != nil {
		t.Fatal(err)
	}
	if err = executeCompletionGC(context.Background(), n, q, p, c.SHA, "", s, noGCQuarantine, false, false); err != nil {
		t.Fatal(err)
	}
	t.Fatal("expected parent SIGKILL cut was not reached")
}

func TestGCExecutionOwnedSIGKILLAfterRemovalBeforeReceipt(t *testing.T) {
	n, q, p, sha, store := makeGCExecutionPlan(t, false)
	c := gcCrashConfig{State: n.dir, Queue: q.dir, Scope: n.scope, Mount: filepath.Join(filepath.Dir(n.dir), "mnt"), PlanFile: privateGCOutput(t), SHA: sha, Cut: filepath.Join(t.TempDir(), "cut.json")}
	if _, err := writeGCPlan(c.PlanFile, p); err != nil {
		t.Fatal(err)
	}
	n.close()
	config := filepath.Join(t.TempDir(), "child.json")
	if err := completionCrashWrite(config, c); err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestGCExecutionCrashHelper$", "-test.timeout=2m")
	cmd.Env = append(os.Environ(), "SBERDISK_GC_CRASH_CONFIG="+config)
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	terminal := false
	defer func() {
		if !terminal {
			_ = cmd.Process.Kill()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("owned child terminal state unconfirmed")
			}
		}
	}()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		var cut struct{ PID int }
		if completionRead(c.Cut, &cut) == nil {
			if cut.PID != cmd.Process.Pid {
				t.Fatal("cut belongs to a different PID")
			}
			break
		}
		select {
		case err = <-done:
			terminal = true
			t.Fatal("owned child ended before cut", err)
		case <-deadline.C:
			t.Fatal("same child did not reach cut; no replacement")
		case <-time.After(20 * time.Millisecond):
		}
	}
	if err = cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		terminal = true
	case <-time.After(5 * time.Second):
		t.Fatal("SIGKILL terminal wait failed; no replacement")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatal("owned SIGKILL not confirmed", err)
	}
	n, err = openNamespaceForReview(c.State, store.OfflineStore, 4096, 8192, 16384, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if err = q.prepare(context.Background(), n, c.Mount); err != nil {
		t.Fatal(err)
	}
	if err = executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, false, true); err != nil {
		t.Fatal("fresh-owner GET-only recovery", err)
	}
	if len(store.deletes) != 0 {
		t.Fatal("read-only recovery called Delete")
	}
	if err = executeCompletionGC(context.Background(), n, q, p, sha, "", store, noGCQuarantine, true, false); err != nil {
		t.Fatal(err)
	}
	if len(store.deletes) != p.SourceObjects-1 {
		t.Fatal("lost applied removal was repeated")
	}
	tx, err := q.readGCTx(sha)
	if err != nil || tx.Phase != "complete" {
		t.Fatal("recovery receipt", err)
	}
	t.Log("OWNED_SIGKILL_APPLIED_REMOVAL_DURABLE_INTENT_GET_RECOVERY_UNTOUCHED_RESUME_PASS")
}
