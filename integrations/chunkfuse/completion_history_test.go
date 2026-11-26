//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"example.com/go-sberdisk/pkg/chunkfs"
)

func TestMountedCompletionPassLimit(t *testing.T) {
	for _, tc := range []struct {
		ordinary bool
		state    string
		sizes    []int64
		minutes  time.Duration
	}{
		{true, "pending", nil, 30},
		{false, "verified", []int64{512 << 20}, 30},
		{true, "verified", []int64{128 << 20}, 30},
		{true, "verified", []int64{128 << 20, 1}, 60},
		{true, "verified", []int64{256<<20 - 37}, 60},
		{true, "verified", []int64{512<<20 - 37}, 120},
		{true, "verified", []int64{512<<20 + 1}, 150},
		{true, "verified", []int64{1<<30 - 37}, 240},
		{true, "verified", []int64{3<<30 - 37}, 720},
		{true, "verified", []int64{1<<63 - 1, 1<<63 - 1}, 720},
	} {
		job := completionJob{State: tc.state}
		for _, size := range tc.sizes {
			job.Entries = append(job.Entries, completionEntry{Size: size})
		}
		if got := completionPassLimit(tc.ordinary, job); got != tc.minutes*time.Minute {
			t.Fatalf("ordinary=%v state=%s sizes=%v: got %v, want %v minutes", tc.ordinary, tc.state, tc.sizes, got, tc.minutes)
		}
	}
}

// Metadata-only retention fixture: it never asserts source/final acceptance.
func historyJob(t *testing.T, q *completionQueue, name string, files int) completionJob {
	t.Helper()
	names, data := make([]string, files), make([][]byte, files)
	for i := range names {
		names[i], data[i] = fmt.Sprintf("%s-%d.bin", name, i), []byte{1}
	}
	raw := completionMetainfo(names, data, files > 1)
	return historyMetaJob(t, q, raw)
}
func historyMetaJob(t *testing.T, q *completionQueue, raw []byte) completionJob {
	t.Helper()
	m, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	j := completionJob{Version: 1, InfoHash: m.InfoHash, Metainfo: raw, State: "complete"}
	for _, f := range m.Files {
		id, h := sha256.Sum256([]byte(f.File)), sha256.Sum256([]byte{1})
		j.Entries = append(j.Entries, completionEntry{File: f.File, Size: f.Size, ID: hex.EncodeToString(id[:16]), SHA256: hex.EncodeToString(h[:])})
	}
	if err = q.save(j.InfoHash+".job", j, true); err != nil {
		t.Fatal(err)
	}
	return j
}

func TestCompletionHistoryJobAndByteLimitsKeepActiveProof(t *testing.T) {
	ctx := context.Background()
	t.Run("jobs", func(t *testing.T) {
		q := historyQueue(t)
		dir := filepath.Join(q.dir, "history")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		hq := &completionQueue{dir: dir}
		for i := 0; i < completionHistoryMaxJobs; i++ {
			historyJob(t, hq, fmt.Sprintf("receipt%d", i), 1)
		}
		j := historyJob(t, q, "next", 1)
		if err := q.archive(ctx, j.InfoHash); !errors.Is(err, errCompletionHistoryFull) {
			t.Fatal("unbounded history receipts", err)
		}
		if _, err := os.Stat(filepath.Join(q.dir, j.InfoHash+".job")); err != nil {
			t.Fatal("full history lost active receipt")
		}
	})
	t.Run("bytes", func(t *testing.T) {
		q := historyQueue(t)
		dir := filepath.Join(q.dir, "history")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		hq := &completionQueue{dir: dir}
		var used int64
		for i := 0; ; i++ {
			name := fmt.Sprintf("large-metadata-%d.bin", i)
			// 100,000 declared pieces, under the original 2-MiB metadata cap.
			// No corresponding data file or cloud object is created.
			raw := []byte(fmt.Sprintf("d4:infod6:lengthi1638400000e4:name%d:%s12:piece lengthi16384e6:pieces2000000:%see", len(name), name, strings.Repeat("x", 2_000_000)))
			j := historyMetaJob(t, q, raw)
			encoded, err := json.Marshal(j)
			if err != nil {
				t.Fatal(err)
			}
			if int64(len(encoded)+1) > completionHistoryMaxBytes-used {
				if used < completionHistoryMaxBytes-(4<<20) {
					t.Fatal("byte boundary fixture too small")
				}
				if err = q.archive(ctx, j.InfoHash); !errors.Is(err, errCompletionHistoryFull) {
					t.Fatal("unbounded history bytes", err)
				}
				if _, err = os.Stat(filepath.Join(q.dir, j.InfoHash+".job")); err != nil {
					t.Fatal("byte backpressure lost active proof")
				}
				break
			}
			if err = os.Rename(filepath.Join(q.dir, j.InfoHash+".job"), filepath.Join(hq.dir, j.InfoHash+".job")); err != nil {
				t.Fatal(err)
			}
			used += int64(len(encoded) + 1)
		}
	})
}

func TestCompletionHistoryCancellationKeepsActiveRecord(t *testing.T) {
	q := historyQueue(t)
	j := historyJob(t, q, "cancel", 1)
	name := filepath.Join(q.dir, j.InfoHash+".job")
	before, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = q.archive(ctx, j.InfoHash); !errors.Is(err, context.Canceled) {
		t.Fatal("archive ignored cancellation", err)
	}
	after, err := os.ReadFile(name)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("cancellation lost active evidence")
	}
}

func TestCompletionWorkerArchiveSignalSkipsRegisteredMetainfo(t *testing.T) {
	n, q, m, _ := completionFixture(t, false)
	ctx := context.Background()
	j, err := q.readJob(m.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	j.State = "registered"
	if err = q.save(m.InfoHash+".job", j, false); err != nil {
		t.Fatal(err)
	}
	complete := true
	if err = q.processTracked(ctx, n, m.InfoHash, &complete, true); err != nil || complete {
		t.Fatal("registered work scheduled for retention", err)
	}
	if err = q.enqueue(ctx, m.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	if err = q.processTracked(ctx, n, m.InfoHash, &complete, true); err != nil || complete {
		t.Fatal("staging pass scheduled for retention", err)
	}
	verification, cancel := context.WithCancel(ctx)
	err = q.processTracked(verification, n, m.InfoHash, &complete, true)
	cancel()
	if err != nil || complete {
		t.Fatal("verification pass scheduled for retention", err)
	}
	j, err = q.readJob(m.InfoHash)
	if err != nil || j.State != "verified" || len(j.Entries) != 1 {
		t.Fatal("verified job was not committed", err)
	}
	entry := j.Entries[0]
	if _, ok := n.volume(entry.ID).FinalState(); ok {
		t.Fatal("verification pass created a final intent")
	}
	if _, err = n.WriteAt(ctx, entry.ID, []byte{1}, 0); !errors.Is(err, errNSSealed) {
		t.Fatal("durable verified file is writable between passes", err)
	}
	if err = q.processTracked(ctx, n, m.InfoHash, &complete, true); err != nil || !complete {
		t.Fatal("committed completion missed retention", err)
	}
	if final, ok := n.volume(entry.ID).FinalState(); !ok || !final.Verified || final.SHA256 != entry.SHA256 {
		t.Fatal("fresh publication pass missed the verified final")
	}
	complete = false
	if err = q.processTracked(ctx, n, m.InfoHash, &complete, true); err != nil || !complete {
		t.Fatal("retained completion missed retention", err)
	}
}

// The normal post-link cancellation check is the observer. There is no
// production fault option, cloud capability or arbitrary process selection.
type historyKillAfterLink struct {
	context.Context
	q    *completionQueue
	hash string
}

func (c historyKillAfterLink) Err() error {
	dest := filepath.Join(c.q.dir, "history", c.hash+".job")
	if _, err := os.Lstat(dest); err == nil {
		var b completionBinding
		a, ae := os.ReadFile(filepath.Join(c.q.dir, c.hash+".job"))
		h, he := os.ReadFile(dest)
		if completionRead(filepath.Join(c.q.dir, "binding.json"), &b) != nil || b.Version != completionBindingVersion || ae != nil || he != nil || !bytes.Equal(a, h) {
			panic("invalid guarded archive boundary")
		}
		if err := completionCrashWrite(filepath.Join(c.q.dir, "history-linked-boundary.json"), struct {
			PID        int
			LinkSynced bool
		}{os.Getpid(), true}); err != nil {
			panic("archive boundary receipt unavailable")
		}
		if err := syscall.Kill(os.Getpid(), syscall.SIGKILL); err != nil {
			panic("owned helper SIGKILL failed")
		}
		panic("owned helper continued after SIGKILL")
	}
	return c.Context.Err()
}

func TestCompletionHistoryArchiveOwnedProcessSIGKILL(t *testing.T) {
	if os.Getenv("SBERDISK_HISTORY_LINK_CRASH_CHILD") == "1" {
		q, err := openCompletionQueue(os.Getenv("SBERDISK_HISTORY_LINK_CRASH_DIR"))
		if err != nil {
			t.Fatal("private child queue unavailable")
		}
		hash := os.Getenv("SBERDISK_HISTORY_LINK_CRASH_HASH")
		if err = q.archive(historyKillAfterLink{context.Background(), q, hash}, hash); err != nil {
			t.Fatal("guarded archive failed before kill")
		}
		t.Fatal("archive child did not die at its guarded boundary")
	}
	q := historyQueue(t)
	j := historyJob(t, q, "owned-crash", 1)
	var b completionBinding
	if err := completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil {
		t.Fatal(err)
	}
	b.Version = 1
	if err := q.save("binding.json", b, false); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(q.dir, j.InfoHash+".job"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCompletionHistoryArchiveOwnedProcessSIGKILL$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), "SBERDISK_HISTORY_LINK_CRASH_CHILD=1", "SBERDISK_HISTORY_LINK_CRASH_DIR="+q.dir, "SBERDISK_HISTORY_LINK_CRASH_HASH="+j.InfoHash)
	err = cmd.Run()
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) {
		t.Fatal("owned crash exit unconfirmed")
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatal("helper did not exit via guarded SIGKILL")
	}
	var boundary struct {
		PID        int
		LinkSynced bool
	}
	if err = completionRead(filepath.Join(q.dir, "history-linked-boundary.json"), &boundary); err != nil || boundary.PID != cmd.Process.Pid || !boundary.LinkSynced {
		t.Fatal("owned link/fsync crash proof missing")
	}
	all, err := q.allHashes()
	if err != nil || len(all) != 1 {
		t.Fatal("crash duplicated logical proof")
	}
	if err = q.archive(context.Background(), j.InfoHash); err != nil {
		t.Fatal("same queue crash recovery failed", err)
	}
	after, err := os.ReadFile(filepath.Join(q.dir, "history", j.InfoHash+".job"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("crash recovery changed full proof")
	}
	if _, err = os.Lstat(filepath.Join(q.dir, j.InfoHash+".job")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("crash recovery did not retire active link")
	}
}
func historyQueue(t *testing.T) *completionQueue {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "queue")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.bind(context.Background(), completionBinding{completionBindingVersion, "/private-state", "offline", "/private-cloud", "/mnt", 0, 0, 0, 0, 0, ""}); err != nil {
		t.Fatal(err)
	}
	if err = q.locked(context.Background(), func() error { _, err := q.identityLocked(true); return err }); err != nil {
		t.Fatal(err)
	}
	return q
}

func TestCompletionHistoryFreesActiveCapacityWithoutLosingProof(t *testing.T) {
	q := historyQueue(t)
	var first completionJob
	for i := 0; i < completionQueueMax; i++ {
		j := historyJob(t, q, fmt.Sprintf("done%d", i), 1)
		if i == 0 {
			first = j
		}
	}
	before, err := os.ReadFile(filepath.Join(q.dir, first.InfoHash+".job"))
	if err != nil {
		t.Fatal(err)
	}
	raw := completionMetainfo([]string{"next.bin"}, [][]byte{{2}}, false)
	if err = q.register(context.Background(), raw); err != nil {
		t.Fatal("completed history blocked next torrent", err)
	}
	active, err := q.hashes()
	if err != nil || len(active) != 1 {
		t.Fatal("active capacity not released")
	}
	archived, usage, err := q.history()
	if err != nil || len(archived) != completionQueueMax || usage.Files != completionQueueMax || usage.Bytes <= 0 {
		t.Fatal("history usage differs", usage, err)
	}
	after, err := os.ReadFile(filepath.Join(q.dir, "history", first.InfoHash+".job"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("full completion proof changed")
	}
	if err = q.register(context.Background(), first.Metainfo); err != nil {
		t.Fatal(err)
	}
	if err = q.enqueue(context.Background(), first.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	if err = q.enqueue(context.Background(), first.InfoHash, "", true); !errors.Is(err, errNSBusy) {
		t.Fatal("archived completion retried", err)
	}
	status, err := q.jobStatus(context.Background(), first.InfoHash)
	if err != nil || !status.Archived || !status.LocalOnly || status.State != "complete" || status.NeedsReview {
		t.Fatal("archived selected status differs", status, err)
	}
	active, err = q.hashes()
	if err != nil || len(active) != 1 {
		t.Fatal("duplicate recreated active work")
	}
}

func TestCompletionHistoryRestoresSealsAndRefusesOldBinding(t *testing.T) {
	n, q, m, _ := completionFixture(t, false)
	ctx := context.Background()
	if err := q.process(ctx, n, m.InfoHash); err != nil {
		t.Fatal(err)
	}
	legacy := completionBinding{1, n.dir, n.backend, n.scope, filepath.Join(filepath.Dir(n.dir), "mnt"), 0, 0, 0, 0, 0, ""}
	if err := q.save("binding.json", legacy, false); err != nil {
		t.Fatal(err)
	}
	if err := q.archive(ctx, m.InfoHash); err != nil {
		t.Fatal(err)
	}
	var b completionBinding
	if err := completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil || b.Version != completionBindingVersion {
		t.Fatal("archive did not persist downgrade guard")
	}
	if err := q.bind(ctx, legacy); err == nil {
		t.Fatal("old binding accepted archived seals")
	}
	state, cloud := n.dir, n.scope
	n.close()
	n, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if err = q.prepare(ctx, n, b.Mountpoint); err != nil {
		t.Fatal(err)
	}
	_, id, err := n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = n.WriteAt(ctx, id, []byte{2}, 0); !errors.Is(err, errNSSealed) {
		t.Fatal("archive lost restored write seal", err)
	}
	if err = n.rename(nsRoot, m.Files[0].File, nsRoot, "changed.bin", false); !errors.Is(err, errNSSealed) {
		t.Fatal("archive lost rename seal", err)
	}
}

func TestCompletionHistoryRecoversLinkCutAndRejectsConflict(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(fmt.Sprint(conflict), func(t *testing.T) {
			q := historyQueue(t)
			j := historyJob(t, q, "cut", 1)
			if err := os.Mkdir(filepath.Join(q.dir, "history"), 0700); err != nil {
				t.Fatal(err)
			}
			active, dest := filepath.Join(q.dir, j.InfoHash+".job"), filepath.Join(q.dir, "history", j.InfoHash+".job")
			if conflict {
				j.Entries[0].SHA256 = hex.EncodeToString(make([]byte, 32))
				hq := &completionQueue{dir: filepath.Join(q.dir, "history")}
				if err := hq.save(j.InfoHash+".job", j, true); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Link(active, dest); err != nil {
				t.Fatal(err)
			}
			err := q.archive(context.Background(), j.InfoHash)
			if conflict {
				if err == nil {
					t.Fatal("conflicting proof replaced")
				}
				if _, e := os.Stat(active); e != nil {
					t.Fatal("active evidence lost")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = os.Lstat(active); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("durable duplicate not retired")
			}
			all, err := q.allHashes()
			if err != nil || len(all) != 1 {
				t.Fatal("link cut duplicated job")
			}
		})
	}
}

func TestCompletionHistoryLimitsAndUnknownRetention(t *testing.T) {
	q := historyQueue(t)
	ctx := context.Background()
	for i := 0; i < completionHistoryMaxFiles/128; i++ {
		j := historyJob(t, q, fmt.Sprintf("many%d", i), 128)
		if err := q.archive(ctx, j.InfoHash); err != nil {
			t.Fatal(err)
		}
	}
	j := historyJob(t, q, "full", 1)
	if err := q.archive(ctx, j.InfoHash); !errors.Is(err, errCompletionHistoryFull) {
		t.Fatal("unbounded file seals", err)
	}
	if _, err := os.Stat(filepath.Join(q.dir, j.InfoHash+".job")); err != nil {
		t.Fatal("full history lost active evidence")
	}
	j.State = "blocked"
	if err := q.save(j.InfoHash+".job", j, false); err != nil {
		t.Fatal(err)
	}
	if err := q.archive(ctx, j.InfoHash); err != nil {
		t.Fatal(err)
	}
	status, err := q.jobStatus(ctx, j.InfoHash)
	if err != nil || status.Archived || !status.NeedsReview {
		t.Fatal("unknown operation archived")
	}
}

func TestCompletionHistoryRejectsUnsafeDirectoryAndCorruptReceipt(t *testing.T) {
	for _, kind := range []string{"symlink", "corrupt", "uncompleted"} {
		t.Run(kind, func(t *testing.T) {
			q := historyQueue(t)
			j := historyJob(t, q, "unsafe", 1)
			history := filepath.Join(q.dir, "history")
			if kind == "symlink" {
				if err := os.Symlink(t.TempDir(), history); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(history, 0700); err != nil {
					t.Fatal(err)
				}
				if kind == "corrupt" {
					if err := os.WriteFile(filepath.Join(history, j.InfoHash+".job"), []byte("bad"), 0600); err != nil {
						t.Fatal(err)
					}
				} else {
					j.State = "blocked"
					hq := &completionQueue{dir: history}
					if err := hq.save(j.InfoHash+".job", j, true); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := q.allHashes(); err == nil {
				t.Fatal("unsafe history accepted")
			}
			if err := q.archive(context.Background(), j.InfoHash); err == nil {
				t.Fatal("unsafe archive mutated")
			}
		})
	}
}
