//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestCompletionCleanupEventsSurviveArchiveAndReplay(t *testing.T) {
	n, q, m, _ := completionFixture(t, true)
	ctx := context.Background()
	if err := q.process(ctx, n, m.InfoHash); err != nil {
		t.Fatal(err)
	}
	eventFile := filepath.Join(q.dir, cleanupEventName(m.InfoHash))
	before, err := os.ReadFile(eventFile)
	if err != nil {
		t.Fatal("completed final did not publish cleanup event", err)
	}
	j, err := q.readJob(m.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	e, err := readCleanupEvent(eventFile)
	jobSHA, _ := reviewDigest(j)
	entriesSHA, _ := reviewDigest(j.Entries)
	if err != nil || e.JobSHA256 != jobSHA || e.EntriesSHA256 != entriesSHA || e.Files != 3 || e.FinalBytes != 44020 {
		t.Fatal("event did not bind completed proof", err)
	}
	if err = q.archive(ctx, m.InfoHash); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := q.reconcileCleanupEvents(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	after, err := os.ReadFile(eventFile)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("archive/concurrent replay rewrote event")
	}
	var used completionCleanupUsage
	if err = q.locked(ctx, func() error { var err error; used, err = q.cleanupUsageLocked(ctx); return err }); err != nil || used.Events != 1 {
		t.Fatal("duplicate outbox records", err)
	}
}

func TestCompletionCleanupEventsRepairCompletedAndArchivedGaps(t *testing.T) {
	for _, archived := range []bool{false, true} {
		t.Run(fmt.Sprint(archived), func(t *testing.T) {
			n, q, m, _ := completionFixture(t, false)
			ctx := context.Background()
			if err := q.process(ctx, n, m.InfoHash); err != nil {
				t.Fatal(err)
			}
			if archived {
				if err := q.archive(ctx, m.InfoHash); err != nil {
					t.Fatal(err)
				}
			}
			file := filepath.Join(q.dir, cleanupEventName(m.InfoHash))
			before, err := os.ReadFile(file)
			if err != nil || os.Remove(file) != nil {
				t.Fatal("gap fixture", err)
			}
			// Simulate an older completed record or loss before outbox commit.
			// The actual worker startup must repair history without any callback.
			workerCtx, cancel := context.WithCancel(ctx)
			done := make(chan struct{})
			go func() { defer close(done); q.run(workerCtx, n) }()
			defer func() { cancel(); <-done }()
			deadline := time.After(2 * time.Second)
			for {
				after, err := os.ReadFile(file)
				if err == nil {
					if !bytes.Equal(before, after) {
						t.Fatal("startup reconstructed different event")
					}
					break
				}
				select {
				case <-deadline:
					t.Fatal("worker lost completed/archive cleanup event")
				case <-time.After(10 * time.Millisecond):
				}
			}
		})
	}
}

func TestCompletionCleanupEventCorruptionRetainsActiveJob(t *testing.T) {
	for _, kind := range []string{"corrupt", "foreign", "symlink", "oversize"} {
		t.Run(kind, func(t *testing.T) {
			n, q, m, _ := completionFixture(t, false)
			ctx := context.Background()
			if err := q.process(ctx, n, m.InfoHash); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(q.dir, cleanupEventName(m.InfoHash))
			job := filepath.Join(q.dir, m.InfoHash+".job")
			before, _ := os.ReadFile(job)
			switch kind {
			case "corrupt":
				if os.WriteFile(file, []byte(`{"Version":1,"Future":true}`), 0600) != nil {
					t.Fatal("fixture")
				}
			case "foreign":
				e, err := readCleanupEvent(file)
				if err != nil {
					t.Fatal(err)
				}
				e.QueueID = strings.Repeat("f", 32)
				b, _ := json.Marshal(e)
				if os.WriteFile(file, b, 0600) != nil {
					t.Fatal("fixture")
				}
			case "symlink":
				if os.Remove(file) != nil || os.Symlink(job, file) != nil {
					t.Fatal("fixture")
				}
			case "oversize":
				if os.WriteFile(file, bytes.Repeat([]byte(" "), int(completionCleanupMaxRecord)+1), 0600) != nil {
					t.Fatal("fixture")
				}
			}
			if err := q.archive(ctx, m.InfoHash); err == nil {
				t.Fatal("archive discarded active proof without exact durable event")
			}
			after, err := os.ReadFile(job)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("bad outbox changed completed job")
			}
		})
	}
}

func TestCompletionCleanupEventsCapacityBackpressure(t *testing.T) {
	q := historyQueue(t)
	j := historyJob(t, q, "retained", 1)
	ctx := context.Background()
	e, err := q.cleanupEventLocked(j)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < completionCleanupMaxEvents; i++ {
		copy := e
		copy.InfoHash = fmt.Sprintf("%040x", i+1)
		b, _ := json.Marshal(copy)
		if os.WriteFile(filepath.Join(q.dir, cleanupEventName(copy.InfoHash)), b, 0600) != nil {
			t.Fatal("fixture")
		}
	}
	if err = q.archive(ctx, j.InfoHash); !errors.Is(err, errCompletionCleanupFull) {
		t.Fatal("outbox grew past independent capacity", err)
	}
	if _, err = os.Stat(filepath.Join(q.dir, j.InfoHash+".job")); err != nil {
		t.Fatal("backpressure lost completed active proof")
	}
}

func TestCompletionCleanupEventsByteBackpressure(t *testing.T) {
	q := historyQueue(t)
	var b completionBinding
	if completionRead(filepath.Join(q.dir, "binding.json"), &b) != nil {
		t.Fatal("binding")
	}
	// Metadata-only fixture: long scope is never used as an OS/cloud path.
	b.Scope = "/" + strings.Repeat("s", 8000)
	if q.save("binding.json", b, false) != nil {
		t.Fatal("fixture")
	}
	j := historyJob(t, q, "byte-retained", 1)
	e, err := q.cleanupEventLocked(j)
	if err != nil {
		t.Fatal(err)
	}
	var used int64
	for i := 0; ; i++ {
		copy := e
		copy.InfoHash = fmt.Sprintf("%040x", i+1)
		raw, _ := json.Marshal(copy)
		if int64(len(raw)) > completionCleanupMaxBytes-used {
			break
		}
		if os.WriteFile(filepath.Join(q.dir, cleanupEventName(copy.InfoHash)), raw, 0600) != nil {
			t.Fatal("fixture")
		}
		used += int64(len(raw))
	}
	if err = q.archive(context.Background(), j.InfoHash); !errors.Is(err, errCompletionCleanupFull) {
		t.Fatal("byte allowance exceeded or wrong bound", err)
	}
	if _, err = os.Stat(filepath.Join(q.dir, j.InfoHash+".job")); err != nil {
		t.Fatal("completed proof lost", err)
	}
}

type cleanupKillBeforePublish struct {
	context.Context
	q    *completionQueue
	hash string
}

func (c cleanupKillBeforePublish) Err() error {
	j, err := c.q.readJob(c.hash)
	_, eventErr := os.Lstat(filepath.Join(c.q.dir, cleanupEventName(c.hash)))
	if err != nil || j.State != "complete" || !errors.Is(eventErr, os.ErrNotExist) {
		panic("invalid outbox crash cut")
	}
	if err = completionCrashWrite(filepath.Join(c.q.dir, "outbox-crash-cut.json"), struct{ PID int }{os.Getpid()}); err != nil {
		panic(err)
	}
	if err = syscall.Kill(os.Getpid(), syscall.SIGKILL); err != nil {
		panic(err)
	}
	panic("owned child survived SIGKILL")
}

func TestCompletionCleanupEventOwnedSIGKILL(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_OUTBOX_CHILD") == "1" {
		q, err := openCompletionQueue(os.Getenv("SBERDISK_OFFLINE_OUTBOX_QUEUE"))
		if err != nil {
			t.Fatal(err)
		}
		err = q.publishCleanupEvent(cleanupKillBeforePublish{context.Background(), q, os.Getenv("SBERDISK_OFFLINE_OUTBOX_HASH")}, os.Getenv("SBERDISK_OFFLINE_OUTBOX_HASH"))
		t.Fatal("child did not die at the selected cut", err)
	}
	q := historyQueue(t)
	j := historyJob(t, q, "crash-retained", 1)
	file := filepath.Join(q.dir, j.InfoHash+".job")
	before, _ := os.ReadFile(file)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestCompletionCleanupEventOwnedSIGKILL$", "-test.timeout=30s")
	cmd.Env = append(os.Environ(), "SBERDISK_OFFLINE_OUTBOX_CHILD=1", "SBERDISK_OFFLINE_OUTBOX_QUEUE="+q.dir, "SBERDISK_OFFLINE_OUTBOX_HASH="+j.InfoHash)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("owned SIGKILL not confirmed: %v %s", err, out)
	}
	var cut struct{ PID int }
	if completionRead(filepath.Join(q.dir, "outbox-crash-cut.json"), &cut) != nil || cut.PID != cmd.Process.Pid {
		t.Fatal("cut belongs to another process")
	}
	fresh, err := openCompletionQueue(q.dir)
	if err != nil || fresh.reconcileCleanupEvents(context.Background()) != nil {
		t.Fatal("new-owner local replay failed", err)
	}
	e, err := readCleanupEvent(filepath.Join(q.dir, cleanupEventName(j.InfoHash)))
	sha, _ := reviewDigest(j)
	if err != nil || e.JobSHA256 != sha {
		t.Fatal("completed proof did not produce the exact event", err)
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("recovery rewrote completed proof")
	}
}

func TestCompletionCleanupEventsLegacyStatusDoesNotCreateIdentity(t *testing.T) {
	q := historyQueue(t)
	if os.Remove(filepath.Join(q.dir, "identity.json")) != nil {
		t.Fatal("fixture")
	}
	var b completionBinding
	if completionRead(filepath.Join(q.dir, "binding.json"), &b) != nil {
		t.Fatal("binding")
	}
	b.Version = 1
	if q.save("binding.json", b, false) != nil {
		t.Fatal("fixture")
	}
	cli := currentCompletionCLI(t, false)
	out, err := exec.Command(cli, "-action", "completion-status", "-completion-queue", q.dir).CombinedOutput()
	var counts map[string]int
	if err != nil || json.Unmarshal(out, &counts) != nil || counts["cleanup_review_events"] != 0 {
		t.Fatalf("legacy status unavailable: %v %s", err, out)
	}
	if _, err = os.Lstat(filepath.Join(q.dir, "identity.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("status created legacy identity")
	}
}
