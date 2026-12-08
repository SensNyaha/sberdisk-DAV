//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type purgeCrashConfig struct {
	State, Queue, Journal, Mount, Scope, Plan, SHA string
	MockAddress, MockCA, Cut, Stage                string
}

// Test-only adapter boundary. It adds no production fault hook and cannot
// contact a real provider: the helper requires verified loopback-only TLS.
type purgeCrashStore struct {
	*chunkfs.NetworkStore
	c purgeCrashConfig
}

func (s purgeCrashStore) pause() error {
	if err := completionCrashWrite(s.c.Cut, map[string]any{"PID": os.Getpid(), "Stage": s.c.Stage}); err != nil {
		return err
	}
	select {} // exact owned child is SIGKILLed by its parent after the cut
}
func (s purgeCrashStore) PurgeOwned(ctx context.Context, key string, id chunkfs.ObjectIdentity) error {
	if s.c.Stage == "queue-intent" {
		return s.pause()
	}
	if err := s.NetworkStore.PurgeOwned(ctx, key, id); err != nil {
		return err
	}
	if s.c.Stage == "sdk-complete" {
		return s.pause()
	}
	return nil
}

func TestCompletionPurgeCrashHelper(t *testing.T) {
	file := os.Getenv("SBERDISK_OFFLINE_PURGE_CRASH_CONFIG")
	if file == "" {
		t.Skip("owned loopback-only child")
	}
	var c purgeCrashConfig
	if completionRead(file, &c) != nil || c.Scope != "/_go_sberdisk_rwtest_v96mockonly" {
		t.Fatal("offline-only private config required")
	}
	switch c.Stage {
	case "queue-intent", "http-unapplied", "http-applied", "sdk-complete", "queue-complete":
	default:
		t.Fatal("unknown child cut")
	}
	restore, err := completionCrashTLS(completionCrashConfig{MockAddress: c.MockAddress, MockCA: c.MockCA})
	if err != nil {
		t.Fatal("verified loopback transport unavailable", err)
	}
	defer restore()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	w, err := sdk.NewSandboxWriterWithJournal(client, c.Scope, c.Journal)
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskAdapter(client, w, c.Scope, 4096, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, c.State, c.Scope, 5_000_000, 4096, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	n, err := openNamespaceForReview(c.State, b, 4096, 8192, 16384, 1<<20, true)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	q, err := openCompletionQueue(c.Queue)
	if err != nil || q.prepare(context.Background(), n, c.Mount) != nil {
		t.Fatal("original queue unavailable", err)
	}
	proof, err := chunkfs.NewNetworkStore(b, n.networkBudget, 4096)
	if err != nil {
		t.Fatal(err)
	}
	p, err := readApprovedPurgePlan(c.Plan, c.SHA)
	if err != nil || p.Scope != c.Scope {
		t.Fatal("original exact review unavailable", err)
	}
	s := purgeCrashStore{proof, c}
	if err = executeCompletionPurge(context.Background(), n, q, p, c.SHA, c.Journal, s, false, false); err != nil {
		t.Fatal("child did not reach selected boundary", err)
	}
	if c.Stage == "queue-complete" {
		_ = s.pause()
	}
	t.Fatal("child unexpectedly finished")
}

func TestCompletionPurgeOwnedSIGKILLRecovery(t *testing.T) {
	for _, stage := range []string{"queue-intent", "http-unapplied", "http-applied", "sdk-complete", "queue-complete"} {
		t.Run(stage, func(t *testing.T) { purgeOwnedSIGKILL(t, stage) })
	}
}

func purgeOwnedSIGKILL(t *testing.T, stage string) {
	t.Helper()
	held, exited, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var selected atomic.Bool
	intercept := func(w http.ResponseWriter, r *http.Request, cloud *v96Cloud) bool {
		if stage != "http-unapplied" && stage != "http-applied" || !selected.CompareAndSwap(false, true) {
			return false
		}
		defer close(exited)
		if stage == "http-applied" {
			cloud.ServeHTTP(httptest.NewRecorder(), r)
		} else {
			// Drain the small request so net/http can observe peer death while
			// withholding the response. No provider mutation is applied.
			if n, err := io.Copy(io.Discard, io.LimitReader(r.Body, 8193)); err != nil || n > 8192 {
				w.WriteHeader(400)
				return true
			}
		}
		close(held) // SDK receipt/pending is durable, response not delivered
		select {
		case <-r.Context().Done():
		case <-release:
		}
		return true
	}
	f := newPurgeFixtureWithHandler(t, intercept)
	t.Cleanup(func() { close(release) })
	p, sha := f.plan(t)
	base := t.TempDir()
	c := purgeCrashConfig{State: f.state, Queue: f.q.dir, Journal: f.journal, Mount: f.mnt, Scope: f.root, Plan: privateGCOutput(t), SHA: sha, MockAddress: f.server.Listener.Addr().String(), MockCA: filepath.Join(base, "ca.pem"), Cut: filepath.Join(base, "cut.json"), Stage: stage}
	if _, err := writePurgePlan(c.Plan, p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.MockCA, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(base, "config.json")
	if err := completionCrashWrite(config, c); err != nil {
		t.Fatal(err)
	}
	f.n.close()
	if err := f.budget.Close(); err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestCompletionPurgeCrashHelper$", "-test.timeout=90s")
	cmd.Env = append(os.Environ(), "SBERDISK_OFFLINE_PURGE_CRASH_CONFIG="+config)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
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
				t.Error("owned child terminal unconfirmed; no replacement")
			}
		}
	}()
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	for {
		ready := false
		if stage == "http-unapplied" || stage == "http-applied" {
			select {
			case <-held:
				ready = true
			default:
			}
		} else {
			var cut struct {
				PID   int
				Stage string
			}
			if completionRead(c.Cut, &cut) == nil {
				if cut.PID != cmd.Process.Pid || cut.Stage != stage {
					t.Fatal("cut belongs to another process/stage")
				}
				ready = true
			}
		}
		if ready {
			break
		}
		select {
		case err = <-done:
			terminal = true
			t.Fatalf("same child ended before cut: %v\n%s", err, out.String())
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
		t.Fatal("owned SIGKILL terminal wait failed; no replacement")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatal("SIGKILL not confirmed", err)
	}
	if stage == "http-unapplied" || stage == "http-applied" {
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			t.Fatal("old HTTP handler still active; no recovery")
		}
	}
	// This owner starts only after both child and old HTTP handler terminate.
	f.reopen(t, false, true)
	ctx := context.Background()
	before := f.posts.Load()
	err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true)
	switch stage {
	case "queue-intent":
		tx, readErr := f.q.readPurgeTx(sha)
		if err != nil || readErr != nil || tx.Phase != "recovered" || tx.Attempts[p.Sources[0].Key] != "retained" || before != 0 {
			t.Fatal("exact still-trashed ID was not retained without a POST", err, readErr)
		}
	case "http-unapplied":
		if !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) || before != 1 {
			t.Fatal("unapplied unknown POST was guessed complete", err)
		}
	default:
		if err != nil {
			t.Fatal("writer-free process recovery failed", err)
		}
	}
	if f.posts.Load() != before {
		t.Fatal("recovery repeated POST")
	}
	f.verifyFinals(t)
	if stage == "http-unapplied" {
		if !errors.Is(f.q.gcFence(ctx), chunkfs.ErrBusy) {
			t.Fatal("blocked process loss lost fence")
		}
		return
	}
	f.reopen(t, true, true)
	if err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false); err != nil {
		t.Fatal("untouched-only resume failed", err)
	}
	wantPosts := int64(p.SourceObjects)
	if stage == "queue-intent" {
		wantPosts-- // The exact ID from the queue-only intent remains in Trash.
	}
	if f.posts.Load() != wantPosts || f.q.gcFence(ctx) != nil {
		t.Fatal("replayed purge or incomplete fence")
	}
	f.verifyFinals(t)
	t.Log("OWNED_SIGKILL_VERIFIED_TLS_GET_RECOVERY_NO_REPLAY_UNTOUCHED_RESUME_PASS")
}
