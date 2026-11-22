//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

	"example.com/go-sberdisk/pkg/chunkfs"
)

func TestOrdinaryStockSharedStagingOnExt4(t *testing.T) {
	testOrdinaryStockSharedStagingOnExt4(t, sharedStagingStockTier{
		sizes:      [2]int64{(40 << 20) + 17, (48 << 20) - 29},
		imageBytes: 16 << 20, stageBytes: 6 << 20, maxSampled: 8 << 20,
		blockBytes: 1 << 20, minOverlapBlocks: 1, timeout: 15 * time.Minute,
	})
}

func TestOrdinaryStockLargeSharedStagingOnExt4(t *testing.T) {
	testOrdinaryStockSharedStagingOnExt4(t, sharedStagingStockTier{
		sizes:      [2]int64{(144 << 20) + 17, (136 << 20) - 29},
		imageBytes: 64 << 20, stageBytes: 24 << 20, maxSampled: 32 << 20,
		blockBytes: 2 << 20, minOverlapBlocks: 8, timeout: 15 * time.Minute,
	})
}

func TestOrdinaryStockEnduranceSharedStagingOnExt4(t *testing.T) {
	if os.Getenv("SBERDISK_SHARED_STAGING_ENDURANCE") != "1" {
		t.Skip("explicit shared staging endurance profile")
	}
	testOrdinaryStockSharedStagingOnExt4(t, sharedStagingStockTier{
		sizes:      [2]int64{(320 << 20) + 17, (288 << 20) - 29},
		imageBytes: 96 << 20, stageBytes: 32 << 20, maxSampled: 48 << 20,
		blockBytes: 2 << 20, minOverlapBlocks: 16, timeout: 40 * time.Minute,
	})
}

type sharedStagingStockTier struct {
	sizes            [2]int64
	imageBytes       uint64
	stageBytes       uint64
	maxSampled       uint64
	blockBytes       int64
	minOverlapBlocks int
	timeout          time.Duration
}

func testOrdinaryStockSharedStagingOnExt4(t *testing.T, tier sharedStagingStockTier) {
	t.Helper()
	root := privateStagingExt4Root(t, tier.imageBytes)
	for _, name := range []string{"transmission-cli", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatal("required kernel or stock client tool", name, err)
		}
	}
	cli := currentCompletionCLI(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), tier.timeout)
	defer cancel()
	base := filepath.Join(t.TempDir(), "shared-stock")
	state, queue, mnt, cloud := root+"/state", base+"/queue", base+"/mnt", base+"/cloud"
	freeBytes := func() uint64 {
		t.Helper()
		var fs syscall.Statfs_t
		if err := syscall.Statfs(root, &fs); err != nil {
			t.Fatal(err)
		}
		return fs.Bavail * uint64(fs.Bsize)
	}
	block, stage := tier.blockBytes, tier.stageBytes
	initialFree := freeBytes()
	if initialFree < tier.maxSampled || initialFree > tier.imageBytes {
		t.Fatal("unexpected staging capacity", initialFree)
	}
	var peak uint64
	sample := func() {
		t.Helper()
		if free := freeBytes(); free < initialFree {
			peak = max(peak, initialFree-free)
		}
		if peak > tier.maxSampled {
			t.Fatal("sampled staging disk consumption exceeded the test bound", peak)
		}
	}
	for _, dir := range []string{base, state, queue, mnt, cloud} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-multi", "-backend=offline", "-offline-cloud=" + cloud, "-state=" + state,
		"-mountpoint=" + mnt, "-completion-queue=" + queue, fmt.Sprintf("-block-bytes=%d", block),
		fmt.Sprintf("-stage-max-bytes=%d", stage), fmt.Sprintf("-total-stage-max-bytes=%d", stage),
		"-network-max-requests=4", "-network-rate-mibps=8"}
	type torrent struct {
		name string
		seed largeStockSeed
		seen atomic.Bool
		sha  string
		meta completionTorrent
		*fairnessClient
		entered, release string
		callback, sealed bool
	}
	jobs := []*torrent{
		{name: "alpha.bin", seed: largeStockSeed{size: tier.sizes[0]}},
		{name: "beta.bin", seed: largeStockSeed{size: tier.sizes[1], salt: 7919}},
	}
	barrier := make(chan struct{})
	var arrivals atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/announce" {
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
			return
		}
		for _, job := range jobs {
			if r.URL.Path != "/"+job.name {
				continue
			}
			if job.seen.CompareAndSwap(false, true) && arrivals.Add(1) == int64(len(jobs)) {
				close(barrier)
			}
			select {
			case <-barrier:
				http.ServeContent(w, r, job.name, time.Time{}, io.NewSectionReader(job.seed, 0, job.seed.size))
			case <-ctx.Done():
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer func() { cancel(); server.Close() }()
	ownerDone, stop := startLargeStockOwner(t, ctx, cli, mnt, base+"/owner.log", args)
	defer stop()
	for i, job := range jobs {
		work := filepath.Join(base, job.name)
		if err := os.Mkdir(work, 0700); err != nil {
			t.Fatal(err)
		}
		raw, sha := largeStockMetainfo(t, server.URL, job.name, job.seed)
		job.sha = sha
		path := filepath.Join(work, "source.torrent")
		ordinaryExclusiveBytes(t, path, raw)
		job.fairnessClient, job.entered, job.release, job.meta = startRegisteredStock(t, ctx, work, path, mnt, q, cli, i, 2)
		defer job.stop(t)
	}
	checkAlive := func() {
		t.Helper()
		for _, job := range jobs {
			select {
			case <-job.done:
				t.Fatal("stock client stopped before accepted results", job.name)
			default:
			}
		}
		select {
		case <-ownerDone:
			t.Fatal("same kernel owner stopped before accepted results")
		case <-ctx.Done():
			t.Fatal("shared staging deadline", ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	var overlappingBlocks [2]int
	for {
		sample()
		for _, job := range jobs {
			_, err := os.Stat(job.entered)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			job.callback = err == nil
		}
		if jobs[0].callback && jobs[1].callback {
			break
		}
		if !jobs[0].callback && !jobs[1].callback && overlappingBlocks == [2]int{} {
			var tree nsDisk
			if err := completionRead(filepath.Join(state, "tree.json"), &tree); err != nil {
				t.Fatal(err)
			}
			var blocks [2]int
			for _, item := range tree.Items {
				for i, job := range jobs {
					if item.Parent == nsRoot && (item.Name == job.name || item.Name == job.name+".part") {
						blocks[i] = sharedStagingCommittedBlocks(t, state, item.ID)
					}
				}
			}
			if min(blocks[0], blocks[1]) >= tier.minOverlapBlocks {
				overlappingBlocks = blocks
			}
		}
		checkAlive()
	}
	if overlappingBlocks == [2]int{} || arrivals.Load() != 2 || peak < stage/2 {
		t.Fatal("both stock clients must confirm source blocks during the same bounded staging interval", overlappingBlocks, peak)
	}
	t.Logf("SHARED_STAGING_BOTH_STOCKS_ADVANCED blocks=%v peak_physical_bytes=%d", overlappingBlocks, peak)
	for _, job := range jobs {
		ordinaryExclusiveBytes(t, job.release, []byte("release"))
	}
	for !jobs[0].sealed || !jobs[1].sealed {
		sample()
		for _, job := range jobs {
			var status completionJob
			err := q.locked(ctx, func() error { var e error; status, e = q.readJob(job.meta.InfoHash); return e })
			if err != nil || status.State == "blocked" {
				t.Fatal("shared staging final blocked", job.name, err)
			}
			job.sealed = status.State == "complete"
			if job.sealed && (len(status.Entries) != 1 || status.Entries[0].Size != job.seed.size || status.Entries[0].SHA256 != job.sha) {
				t.Fatal("shared staging seal differs", job.name)
			}
		}
		checkAlive()
	}
	for _, job := range jobs {
		job.stop(t)
	}
	stop()
	sources := 0
	for _, job := range jobs {
		planPath := filepath.Join(base, job.name+".plan.json")
		planArgs := append(append([]string{}, args...), "-action=plan-completion-gc", "-completion-infohash="+job.meta.InfoHash, "-gc-plan-output="+planPath)
		if output, err := exec.CommandContext(ctx, cli, planArgs...).CombinedOutput(); err != nil {
			t.Fatal("independent final and source review", job.name, err, string(output))
		}
		var plan completionGCPlan
		if err := completionRead(planPath, &plan); err != nil || len(plan.Files) != 1 || plan.FinalBytes != job.seed.size || plan.Files[0].Final.SHA256 != job.sha || plan.Files[0].Final.Key != "files/"+job.name ||
			int64(plan.SourceObjects) < (job.seed.size+block-1)/block || plan.SourceBytes != int64(plan.SourceObjects)*block || !validPublicationPlan(plan) || plan.MutationAuthorized {
			t.Fatal("shared staging independent proof differs", job.name, err)
		}
		sources += plan.SourceObjects
	}
	_, stopCold := startLargeStockOwner(t, ctx, cli, mnt, base+"/cold.log", append(append([]string{}, args...), "-read-only"))
	defer stopCold()
	for _, job := range jobs {
		path := filepath.Join(mnt, job.name)
		fd, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range []int64{0, job.seed.size / 2, job.seed.size - 32768} {
			var got, want [32768]byte
			_, seedErr := job.seed.ReadAt(want[:], at)
			if n, err := fd.ReadAt(got[:], at); err != nil || seedErr != nil || n != len(want) || got != want {
				fd.Close()
				t.Fatal("cold shared staging bytes differ", job.name, at, err)
			}
		}
		fd.Close()
		w, err := os.OpenFile(path, os.O_WRONLY, 0)
		if w != nil {
			w.Close()
		}
		if !errors.Is(err, syscall.EROFS) {
			t.Fatal("cold shared staging write guard", job.name, err)
		}
	}
	stopCold()
	sample()
	t.Logf("SHARED_STAGING_EXT4_FINALS_PASS bytes=%d sources=%d staged_payload_limit=%d peak_physical_bytes=%d initial_free_bytes=%d", jobs[0].seed.size+jobs[1].seed.size, sources, stage, peak, initialFree)
}

func sharedStagingCommittedBlocks(t *testing.T, state, id string) int {
	t.Helper()
	var manifest struct{ Blocks map[string]chunkfs.BlockRef }
	raw, err := os.ReadFile(filepath.Join(state, "volumes", id, "manifest.json"))
	if err != nil || json.Unmarshal(raw, &manifest) != nil {
		t.Fatal("shared staging source manifest unavailable", err)
	}
	return len(manifest.Blocks)
}
