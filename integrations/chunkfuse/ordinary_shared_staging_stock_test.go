//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"golang.org/x/sys/unix"
)

func TestOrdinaryStockSharedStagingOnExt4(t *testing.T) {
	testOrdinaryStockSharedStaging(t, sharedStagingStockTier{
		sizes:      [2]int64{(40 << 20) + 17, (48 << 20) - 29},
		imageBytes: 16 << 20, stageBytes: 6 << 20, maxSampled: 8 << 20,
		blockBytes: 1 << 20, minOverlapBlocks: 1, timeout: 15 * time.Minute,
	}, nil)
}

func TestOrdinaryStockSharedStagingOwnerRestartOnNativeExt4(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_TWO_STOCK_OWNER_RESTART") != "1" {
		t.Skip("explicit native ext4 and kernel FUSE profile")
	}
	parent := os.Getenv("SBERDISK_LARGE_STOCK_ARTIFACT_PARENT")
	if parent == "" {
		parent = os.TempDir()
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(parent, &fs) != nil || fs.Type != unix.EXT4_SUPER_MAGIC {
		t.Fatal("owner restart test requires a private native ext4 state parent")
	}
	tier := sharedStagingOwnerRestart
	tier.imageBytes = 0
	testOrdinaryStockSharedStaging(t, tier, nil)
}

func TestOrdinaryStockLargeSharedStagingOnExt4(t *testing.T) {
	testOrdinaryStockSharedStaging(t, sharedStagingStockTier{
		sizes:      [2]int64{(144 << 20) + 17, (136 << 20) - 29},
		imageBytes: 64 << 20, stageBytes: 24 << 20, maxSampled: 32 << 20,
		blockBytes: 2 << 20, minOverlapBlocks: 8, timeout: 15 * time.Minute,
	}, nil)
}

func TestOrdinaryStockEnduranceSharedStagingOnExt4(t *testing.T) {
	if os.Getenv("SBERDISK_SHARED_STAGING_ENDURANCE") != "1" {
		t.Skip("explicit shared staging endurance profile")
	}
	testOrdinaryStockSharedStaging(t, sharedStagingEndurance, nil)
}

func TestOrdinaryStockEnduranceSharedStagingOnNativeExt4(t *testing.T) {
	if os.Getenv("SBERDISK_NATIVE_STAGING_ENDURANCE") != "1" {
		t.Skip("explicit native ext4 shared staging endurance profile")
	}
	parent := os.Getenv("SBERDISK_LARGE_STOCK_ARTIFACT_PARENT")
	var fs syscall.Statfs_t
	if !filepath.IsAbs(parent) || syscall.Statfs(parent, &fs) != nil || fs.Type != unix.EXT4_SUPER_MAGIC {
		t.Fatal("native endurance requires an absolute ext4 artifact directory")
	}
	tier := sharedStagingEndurance
	tier.imageBytes = 0
	tier.timeout = 75 * time.Minute
	testOrdinaryStockSharedStaging(t, tier, nil)
}

var sharedStagingEndurance = sharedStagingStockTier{
	sizes:      [2]int64{(320 << 20) + 17, (288 << 20) - 29},
	imageBytes: 96 << 20, stageBytes: 32 << 20, maxSampled: 48 << 20,
	blockBytes: 2 << 20, minOverlapBlocks: 16, timeout: 40 * time.Minute,
}

var sharedStagingTwoStock = sharedStagingStockTier{
	sizes:      [2]int64{(112 << 20) + 17, (120 << 20) - 29},
	stageBytes: 64 << 20, maxSampled: 80 << 20,
	blockBytes: 2 << 20, minOverlapBlocks: 8, timeout: 40 * time.Minute,
}

var sharedStagingOwnerRestart = sharedStagingStockTier{
	sizes:      [2]int64{(32 << 20) + 17, (32 << 20) - 29},
	stageBytes: 8 << 20, maxSampled: 12 << 20,
	blockBytes: 1 << 20, minOverlapBlocks: 2, timeout: 15 * time.Minute,
	restartAfterOverlap: true,
}

func TestOrdinaryStockSharedStagingNativeOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_TWO_STOCK_STAGING") != "1" {
		t.Skip("explicit native-disk shared staging profile")
	}
	testOrdinaryStockSharedStaging(t, sharedStagingTwoStock, nil)
}

func TestOrdinaryStockSharedStagingRealProvider(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_TWO_STOCK_STAGING") != "1" {
		t.Skip("explicit fresh real-provider shared staging profile")
	}
	tier := sharedStagingTwoStock
	tier.timeout = 4 * time.Hour
	live := sharedStagingLiveConfig(t, "SBERDISK_LIVE_TWO_STOCK_STAGING", `^/_go_sberdisk_rwtest_v149shared_[a-f0-9]{16}$`, 6_000_000_000)
	testOrdinaryStockSharedStaging(t, tier, &live)
}

func TestOrdinaryStockSharedStagingOwnerRestartRealProvider(t *testing.T) {
	const profile = "SBERDISK_LIVE_TWO_STOCK_OWNER_RESTART"
	if os.Getenv(profile) != "1" {
		t.Skip("explicit fresh real-provider owner-restart profile")
	}
	transferBytes := int64(1_000_000_000)
	live := sharedStagingLiveConfig(t, profile, `^/_go_sberdisk_rwtest_restart_[a-f0-9]{16}$`, transferBytes)
	live.quotaMinimumBytes = 500_000_000
	live.admittedAvailableBytes = admittedQuotaFromEnv(t, profile+"_EXPECT_AVAILABLE_BYTES")
	for _, approval := range []string{"SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_CHUNK_DELETE", "SBERDISK_APPROVE_TRASH_PURGE"} {
		if os.Getenv(approval) != "" {
			t.Fatal("owner restart must retain all sources and finals")
		}
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(live.parent, &fs) != nil || fs.Type != unix.EXT4_SUPER_MAGIC {
		t.Fatal("native live owner-restart acceptance requires a private ext4 state parent")
	}
	testOrdinaryStockSharedStaging(t, retainedRestartTier(), &live)
}

func retainedRestartTier() sharedStagingStockTier {
	return sharedStagingStockTier{
		sizes: [2]int64{v116Bytes, v116Bytes}, stageBytes: 2 << 20, maxSampled: 6 << 20,
		blockBytes: 512 << 10, minOverlapBlocks: 2, timeout: 45 * time.Minute,
		restartAfterOverlap: true, halfSeed: true,
	}
}

func TestOrdinaryStockRetainedRestartOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_RETAINED_RESTART") != "1" {
		t.Skip("explicit retained restart rehearsal")
	}
	testOrdinaryStockSharedStaging(t, retainedRestartTier(), nil)
}

func TestOrdinaryStockEnduranceSharedStagingRealProvider(t *testing.T) {
	const profile = "SBERDISK_LIVE_TWO_STOCK_ENDURANCE"
	if os.Getenv(profile) != "1" {
		t.Skip("explicit fresh real-provider native ext4 endurance profile")
	}
	if os.Getenv(profile+"_PARENT") == "" || os.Getenv(profile+"_TOKEN") == "" {
		t.Fatal("native live endurance requires explicit state and credential paths")
	}
	cleanupAfterPublish := os.Getenv(profile+"_GC_PURGE") == "1"
	transferBytes := int64(24_000_000_000)
	if cleanupAfterPublish {
		// The retained 608 MiB scope required 48 GB across independent review,
		// bounded GC/purge passes and cold reads. Each pass reproves finals.
		// Admit the complete existing acceptance path without rotating/resetting
		// its ledger mid-run. This remains within the ordinary-file SDK ceiling.
		transferBytes = 64_000_000_000
	}
	live := sharedStagingLiveConfig(t, profile, `^/_go_sberdisk_rwtest_shareden_[a-f0-9]{16}$`, transferBytes)
	live.cleanupAfterPublish = cleanupAfterPublish
	if live.cleanupAfterPublish {
		for _, approval := range []string{"SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_CHUNK_DELETE", "SBERDISK_APPROVE_TRASH_PURGE"} {
			if os.Getenv(approval) != "1" {
				t.Fatal("mixed endurance GC/purge requires explicit cleanup, chunk-delete and trash-purge approval flags")
			}
		}
	}
	// Unless the explicit GC_PURGE selector is set, this profile retains all
	// uploaded generations and both finals for quota observation. The transfer
	// ledger charges every uploaded byte before dispatch, so its ceiling also
	// bounds the new payload retained by this run.
	live.quotaMinimumBytes = live.transferBytes
	live.admittedAvailableBytes = admittedQuotaFromEnv(t, profile+"_EXPECT_AVAILABLE_BYTES")
	var fs syscall.Statfs_t
	if syscall.Statfs(live.parent, &fs) != nil || fs.Type != unix.EXT4_SUPER_MAGIC {
		t.Fatal("native live endurance requires a private ext4 state parent")
	}
	tier := sharedStagingEndurance
	tier.imageBytes = 0
	tier.timeout = 8 * time.Hour
	if cleanupAfterPublish {
		// Include the measured multi-hour proof and cleanup passes in the
		// one uninterrupted run; individual GET deadlines remain unchanged.
		tier.timeout = 12 * time.Hour
	}
	testOrdinaryStockSharedStaging(t, tier, &live)
}

type sharedStagingLive struct {
	parent, token, scope   string
	transferBytes          int64
	quotaMinimumBytes      int64
	admittedAvailableBytes int64
	cleanupAfterPublish    bool
}

func sharedStagingLiveConfig(t *testing.T, profile, scopePattern string, transferBytes int64) sharedStagingLive {
	t.Helper()
	scope := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" || !regexp.MustCompile(scopePattern).MatchString(scope) {
		t.Fatal("real shared staging requires write authorization and a fresh dedicated scope")
	}
	parent, token := stockLivePaths(t, profile)
	return sharedStagingLive{parent: parent, token: token, scope: scope, transferBytes: transferBytes}
}

type sharedStagingStockTier struct {
	sizes               [2]int64
	imageBytes          uint64
	stageBytes          uint64
	maxSampled          uint64
	blockBytes          int64
	minOverlapBlocks    int
	timeout             time.Duration
	restartAfterOverlap bool
	halfSeed            bool
}

func testOrdinaryStockSharedStaging(t *testing.T, tier sharedStagingStockTier, live *sharedStagingLive) {
	t.Helper()
	var base string
	if live != nil {
		base = filepath.Join(live.parent, "shared-staging-stock")
	} else {
		base = largeStockBase(t, "shared-stock")
	}
	state := base + "/state"
	var root string
	if tier.imageBytes != 0 {
		root = privateStagingExt4Root(t, tier.imageBytes)
		state = root + "/state"
	}
	for _, name := range []string{"transmission-cli", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatal("required kernel or stock client tool", name, err)
		}
	}
	cli := currentCompletionCLI(t, live != nil)
	ctx, cancel := context.WithTimeout(context.Background(), tier.timeout)
	defer cancel()
	queue, mnt, journal, cloud := base+"/queue", base+"/mnt", base+"/journal", base+"/cloud"
	freeBytes := func() uint64 {
		t.Helper()
		var fs syscall.Statfs_t
		if err := syscall.Statfs(root, &fs); err != nil {
			t.Fatal(err)
		}
		return fs.Bavail * uint64(fs.Bsize)
	}
	block, stage := tier.blockBytes, tier.stageBytes
	if tier.halfSeed && (!tier.restartAfterOverlap || tier.sizes != [2]int64{v116Bytes, v116Bytes} || live != nil && live.cleanupAfterPublish) {
		t.Fatal("invalid retained restart profile")
	}
	var initialFree uint64
	if root != "" {
		initialFree = freeBytes()
		if initialFree < tier.maxSampled || initialFree > tier.imageBytes {
			t.Fatal("unexpected staging capacity", initialFree)
		}
	}
	var peak uint64
	sample := func() {
		t.Helper()
		if root == "" {
			peak = max(peak, uint64(largeStockAllocatedState(t, state)))
		} else if free := freeBytes(); free < initialFree {
			peak = max(peak, initialFree-free)
		}
		if peak > tier.maxSampled {
			t.Fatal("sampled staging disk consumption exceeded the test bound", peak)
		}
	}
	for _, dir := range []string{base, state, queue, mnt, journal, cloud} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-multi", "-state=" + state,
		"-mountpoint=" + mnt, "-completion-queue=" + queue, fmt.Sprintf("-block-bytes=%d", block),
		fmt.Sprintf("-stage-max-bytes=%d", stage), fmt.Sprintf("-total-stage-max-bytes=%d", stage),
		"-network-max-requests=4", "-network-rate-mibps=8"}
	var observer *chunkfs.SberDiskAdapter
	var reader *sdk.Client
	var initialQuota chunkfs.QuotaSnapshot
	if live != nil {
		maxFile := max(128<<20, tier.sizes[0], tier.sizes[1])
		if err := validateCloudDNS(ctx); err != nil {
			t.Fatal("verify shared staging provider DNS", err)
		}
		credentials := privateJSONCredentials{path: live.token}
		reader, err = sdk.NewReadOnly(credentials)
		if err != nil {
			t.Fatal(err)
		}
		if err = reader.ProfileReachable(ctx); err != nil {
			t.Fatal("verified TLS shared staging profile", err)
		}
		observer, err = chunkfs.NewSberDiskPublicationAdapter(reader, nil, live.scope, journal, block, maxFile)
		if err != nil {
			t.Fatal(err)
		}
		initialQuota, err = observer.ReadQuota(ctx)
		if err != nil {
			t.Fatal("read-only shared staging quota preflight", err)
		}
		minimumQuota := max(live.quotaMinimumBytes, 4*(tier.sizes[0]+tier.sizes[1]))
		if err = recordInitialLifecycleQuota(filepath.Join(base, "quota-before.json"), initialQuota,
			minimumQuota, live.admittedAvailableBytes); err != nil {
			t.Fatal("read-only shared staging quota preflight", err)
		}
		client, err := sdk.New(credentials)
		if err != nil {
			t.Fatal(err)
		}
		writer, err := sdk.NewSandboxWriterWithJournal(client, live.scope, journal)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("one-use shared staging scope setup", err)
		}
		if tier.halfSeed {
			children, err := reader.ListAll(ctx, live.scope)
			if err != nil || len(children) != 0 {
				t.Fatal("fresh sandbox not verified empty")
			}
			preflight := []string{"-action=preflight", "-multi", "-backend=sberdisk", "-state=" + state,
				"-sdk-journal-dir=" + journal, "-sandbox-root=" + live.scope, "-token-file=" + live.token,
				fmt.Sprintf("-block-bytes=%d", block), fmt.Sprintf("-max-live-file-bytes=%d", v116Bytes)}
			if err := exec.CommandContext(ctx, cli, preflight...).Run(); err != nil {
				t.Fatal("live CLI preflight", err)
			}
		}
		args = append(args, "-backend=sberdisk", "-sdk-journal-dir="+journal, "-sandbox-root="+live.scope, "-token-file="+live.token,
			fmt.Sprintf("-max-live-file-bytes=%d", maxFile), fmt.Sprintf("-max-live-transfer-bytes=%d", live.transferBytes))
	} else {
		args = append(args, "-backend=offline", "-offline-cloud="+cloud)
	}
	type torrent struct {
		name string
		seed largeStockSeed
		seen atomic.Bool
		sha  string
		meta completionTorrent
		*fairnessClient
		entered, release string
		callback, sealed bool
		gate             v116SeedGate
		downloaded       time.Time
	}
	jobs := []*torrent{
		{name: "alpha.bin", seed: largeStockSeed{size: tier.sizes[0]}},
		{name: "beta.bin", seed: largeStockSeed{size: tier.sizes[1], salt: 7919}},
	}
	barrier := make(chan struct{})
	for _, job := range jobs {
		job.gate.open = make(chan struct{})
	}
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
				if tier.halfSeed {
					w = v116SeedWriter{ResponseWriter: w, gate: &job.gate, ctx: r.Context()}
				}
				http.ServeContent(w, r, job.name, time.Time{}, io.NewSectionReader(job.seed, 0, job.seed.size))
			case <-ctx.Done():
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer func() {
		cancel()
		for _, job := range jobs {
			job.gate.release()
		}
		server.Close()
	}()
	ownerArgs := append([]string{}, args...)
	if live != nil {
		ownerArgs = append(ownerArgs, "-approve-live-writes")
	}
	ownerProcess, ownerDone, stopOwner := startLargeStockOwnerProcess(t, ctx, cli, mnt, base+"/owner.log", ownerArgs)
	defer func() {
		if stopOwner != nil {
			stopOwner()
		}
	}()
	started := time.Now()
	for i, job := range jobs {
		work := filepath.Join(base, job.name)
		if err := os.Mkdir(work, 0700); err != nil {
			t.Fatal(err)
		}
		raw, sha := largeStockMetainfo(t, server.URL, job.name, job.seed)
		job.sha = sha
		if tier.halfSeed && sha != [2]string{"9ce7f961670795c537680e189101c6141acb936315777d838356dd256bbc8262", "ba65600e887d946e4ac67fd21fa2f47805225a17178c600b2667bc551b3547c0"}[i] {
			t.Fatal("seed differs from reviewed digest")
		}
		path := filepath.Join(work, "source.torrent")
		ordinaryExclusiveBytes(t, path, raw)
		job.fairnessClient, job.entered, job.release, job.meta = startRegisteredStock(t, ctx, work, path, mnt, q, cli, i, 2)
		defer func() { job.stop(t) }()
	}
	var lastStockCheck time.Time
	checkAlive := func() {
		t.Helper()
		checkStock := live != nil && time.Since(lastStockCheck) >= time.Second
		if checkStock {
			lastStockCheck = time.Now()
		}
		for _, job := range jobs {
			if checkStock {
				if failed, err := stockApplicationIOFailure(job.log.Name()); err != nil || failed {
					t.Fatal("stock client I/O failure during shared staging", job.name, err)
				}
			}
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
			if min(blocks[0], blocks[1]) >= tier.minOverlapBlocks && (!tier.halfSeed ||
				jobs[0].gate.count() == v116Bytes/2 && jobs[1].gate.count() == v116Bytes/2) {
				overlappingBlocks = blocks
			}
		}
		if tier.restartAfterOverlap && overlappingBlocks != [2]int{} {
			break
		}
		checkAlive()
	}
	if overlappingBlocks == [2]int{} || arrivals.Load() != 2 || peak < stage/2 {
		t.Fatal("both stock clients must confirm source blocks during the same bounded staging interval", overlappingBlocks, peak)
	}
	t.Logf("SHARED_STAGING_BOTH_STOCKS_ADVANCED blocks=%v peak_physical_bytes=%d", overlappingBlocks, peak)
	if tier.restartAfterOverlap {
		if tier.halfSeed {
			checkAlive()
			for _, job := range jobs {
				if err := job.proc.Process.Signal(syscall.SIGSTOP); err != nil {
					t.Fatal(err)
				}
				defer job.proc.Process.Signal(syscall.SIGCONT)
			}
			waitRetainedCut(t, ctx, state, live, journal, false)
		}
		if err := ownerProcess.Process.Kill(); err != nil {
			t.Fatal("SIGKILL shared owner during concurrent stock writes", err)
		}
		select {
		case <-ownerDone:
			if ownerProcess.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
				t.Fatal("wrong owner exit")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("SIGKILL shared owner exit was not confirmed")
		}
		if out, err := exec.Command("fusermount3", "-uz", mnt).CombinedOutput(); err != nil {
			t.Fatal("detach dead owner's kernel mount", err, string(out))
		}
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			t.Fatal("dead owner's mount remains attached")
		}
		for _, job := range jobs {
			if tier.halfSeed {
				_ = job.proc.Process.Signal(syscall.SIGCONT)
			}
			job.stop(t)
		}
		stopOwner = nil
		if tier.halfSeed {
			waitRetainedCut(t, ctx, state, live, journal, true)
			for _, job := range jobs {
				job.gate.release()
			}
		}
		_, ownerDone, stopOwner = startLargeStockOwnerProcess(t, ctx, cli, mnt, base+"/owner-recovered.log", ownerArgs)
		for i, job := range jobs {
			resumeDir := filepath.Join(base, job.name+"-resume")
			if err := os.Mkdir(resumeDir, 0700); err != nil {
				t.Fatal("fresh post-restart Transmission state directory", job.name, err)
			}
			// A new Transmission profile can infer completion from the sparse
			// file length and fire its hook while forced verification is still
			// running. Keep the actual client state and recheck its disk claims.
			original := filepath.Join(base, job.name)
			job.fairnessClient, job.entered, job.release = launchRegisteredStock(t, ctx, resumeDir,
				filepath.Join(original, "source.torrent"), filepath.Join(original, "client"), mnt, q, cli, i, true)
			job.callback, job.sealed = false, false
		}
		t.Log("SHARED_STAGING_OWNER_SIGKILL_DURING_TWO_STOCK_WRITES_RECOVERED")
	}
	for _, job := range jobs {
		if !tier.halfSeed {
			ordinaryExclusiveBytes(t, job.release, []byte("release"))
		}
	}
	for !jobs[0].sealed || !jobs[1].sealed {
		sample()
		for _, job := range jobs {
			if tier.halfSeed && job.downloaded.IsZero() {
				if _, err := os.Stat(job.entered); errors.Is(err, os.ErrNotExist) {
					continue
				} else if err != nil {
					t.Fatal(err)
				}
				job.downloaded = time.Now()
				t.Logf("RESTART_DOWNLOAD file=%s elapsed_ms=%d", job.name, job.downloaded.Sub(started).Milliseconds())
				ordinaryExclusiveBytes(t, job.release, []byte("release"))
			}
			if tier.halfSeed && job.sealed {
				continue
			}
			var status completionJob
			err := q.locked(ctx, func() error { var e error; status, e = q.readJob(job.meta.InfoHash); return e })
			if err != nil || status.State == "blocked" {
				t.Fatal("shared staging final blocked", job.name, err)
			}
			job.sealed = status.State == "complete"
			if tier.halfSeed && job.sealed {
				t.Logf("RESTART_PUBLICATION file=%s elapsed_ms=%d attempts=%d", job.name, time.Since(job.downloaded).Milliseconds(), status.Attempts)
			}
			if job.sealed && (len(status.Entries) != 1 || status.Entries[0].Size != job.seed.size || status.Entries[0].SHA256 != job.sha) {
				t.Fatal("shared staging seal differs", job.name)
			}
		}
		checkAlive()
	}
	for _, job := range jobs {
		job.stop(t)
	}
	stopOwner()
	stopOwner = nil
	sources := 0
	var sourceBytes int64
	plans := make([]completionGCPlan, 0, len(jobs))
	for _, job := range jobs {
		planPath := filepath.Join(base, job.name+".plan.json")
		planArgs := append(append([]string{}, args...), "-action=plan-completion-gc", "-completion-infohash="+job.meta.InfoHash, "-gc-plan-output="+planPath)
		if output, err := exec.CommandContext(ctx, cli, planArgs...).CombinedOutput(); err != nil {
			t.Fatal("independent final and source review", job.name, err, string(output))
		}
		var plan completionGCPlan
		if err := completionRead(planPath, &plan); err != nil || len(plan.Files) != 1 || plan.FinalBytes != job.seed.size || plan.Files[0].Final.SHA256 != job.sha || plan.Files[0].Final.Key != "files/"+job.name ||
			plan.SourceObjects <= 0 || plan.SourceBytes != int64(plan.SourceObjects)*block || !validPublicationPlan(plan) || plan.MutationAuthorized {
			t.Fatal("shared staging independent proof differs", job.name, plan.SourceObjects, err)
		}
		checkSharedStagingSources(t, state, plan.Files[0], plan.SourceObjects)
		if live != nil {
			for _, source := range plan.Files[0].Sources {
				receipt, err := sdk.ReadSandboxOwnedUpload(live.scope, journal, live.scope+"/"+source.Key, source.Identity.ID)
				if err != nil || receipt.FileBytes != source.Identity.Size || receipt.SourceSHA256 != source.SHA256 {
					t.Fatal("shared staging source differs from the original ownership receipt", job.name)
				}
			}
		}
		plans = append(plans, plan)
		t.Logf("SHARED_STAGING_FINAL_VERIFIED bytes=%d sha256=%s sources=%d", plan.FinalBytes, job.sha, plan.SourceObjects)
		sources += plan.SourceObjects
		sourceBytes += plan.SourceBytes
	}
	verifyColdFinals := func(logName string) {
		t.Helper()
		_, stopCold := startLargeStockOwner(t, ctx, cli, mnt, base+"/"+logName, append(append([]string{}, args...), "-read-only"))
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
			digest := sha256.New()
			full, err := io.CopyBuffer(digest, io.LimitReader(fd, job.seed.size+1), make([]byte, 1<<20))
			closed := fd.Close()
			if err != nil || closed != nil || full != job.seed.size || fmt.Sprintf("%x", digest.Sum(nil)) != job.sha {
				t.Fatal("cold shared staging full SHA differs", job.name, full, err, closed)
			}
			w, err := os.OpenFile(path, os.O_WRONLY, 0)
			if w != nil {
				w.Close()
			}
			if !errors.Is(err, syscall.EROFS) {
				t.Fatal("cold shared staging write guard", job.name, err)
			}
			t.Logf("SHARED_STAGING_COLD_FULL bytes=%d sha256=%s erofs=true", full, job.sha)
		}
		stopCold()
	}
	verifyColdFinals("cold.log")
	sample()
	if tier.halfSeed && live != nil {
		checkRetainedPublications(t, ctx, reader, live.scope, journal, plans)
	}
	if live != nil {
		quota, err := observer.ReadQuota(ctx)
		want := tier.sizes[0] + tier.sizes[1] + sourceBytes
		if err != nil {
			t.Fatal("read-only final shared staging quota", err)
		}
		if live.cleanupAfterPublish {
			if err = recordQuotaObservation(filepath.Join(base, "quota-after.json"), initialQuota, quota); err != nil {
				t.Fatal("valid account quota observation before cleanup", err)
			}
		} else if err = recordRetainedFinalQuota(filepath.Join(base, "quota-after.json"), initialQuota, quota, want); err != nil {
			t.Fatal(err)
		}
		t.Logf("SHARED_STAGING_REAL_QUOTA_USED_DELTA bytes=%d", quota.UsedBytes-initialQuota.UsedBytes)
		if live.cleanupAfterPublish {
			purgedQuota := runSharedStagingOwnedCleanup(t, ctx, live, base, state, queue, mnt, journal, block, int64(stage), int64(stage), max(128<<20, tier.sizes[0], tier.sizes[1]), initialQuota, plans)
			if err = recordQuotaObservation(filepath.Join(base, "quota-purged.json"), initialQuota, purgedQuota); err != nil {
				t.Fatal("valid account quota observation after cleanup", err)
			}
			verifyColdFinals("cold-after-purge.log")
		}
	}
	label := "SHARED_STAGING_NATIVE_FINALS_PASS"
	if root != "" {
		label = "SHARED_STAGING_EXT4_FINALS_PASS"
	}
	t.Logf("%s bytes=%d sources=%d staged_payload_limit=%d peak_physical_bytes=%d initial_free_bytes=%d", label, jobs[0].seed.size+jobs[1].seed.size, sources, stage, peak, initialFree)
}

// A crash between acknowledged writes is distinct from an in-flight POST cut.
// Once the owner exits no pending intent may be retried by this fixture.
func waitRetainedCut(t *testing.T, ctx context.Context, state string, live *sharedStagingLive, journal string, stopped bool) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(state, "volumes", "*", "manifest.json"))
	if err != nil || len(paths) != 2 {
		t.Fatal("expected exactly two volumes")
	}
	var previous [2][32]byte
	deadline := time.Now().Add(2 * time.Minute)
	for {
		var current [2][32]byte
		clear := true
		for i, path := range paths {
			raw, err := os.ReadFile(path)
			var m v116Manifest
			if err != nil || json.Unmarshal(raw, &m) != nil || len(m.Blocks) < 2 {
				t.Fatal("lost partial source proof")
			}
			current[i] = sha256.Sum256(raw)
			clear = clear && m.Pending == nil
		}
		if live != nil {
			pending, err := sdk.ListSandboxPendingUploads(live.scope, journal)
			if err != nil {
				t.Fatal("pending journal unavailable")
			}
			clear = clear && len(pending) == 0
		}
		if stopped {
			if !clear {
				t.Fatal("uncertain upload at crash, preserve state without remount")
			}
			if err := v116Receipt(filepath.Dir(state), "cut.json", current); err != nil {
				t.Fatal(err)
			}
			return
		}
		if clear && current == previous {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("owner did not drain before crash")
		}
		previous = current
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Second):
		}
	}
}

func checkRetainedPublications(t *testing.T, ctx context.Context, reader *sdk.Client, scope, journal string, plans []completionGCPlan) {
	t.Helper()
	pending, err := sdk.ListSandboxPendingUploads(scope, journal)
	if err != nil || len(pending) != 0 {
		t.Fatal("unsettled upload journal")
	}
	expected := map[string]chunkfs.ObjectIdentity{}
	ids := map[int64]bool{}
	for _, plan := range plans {
		file := plan.Files[0]
		expected[file.Final.Key] = file.Final.Identity
		for _, obj := range append([]completionGCObject{file.Final}, file.Sources...) {
			if ids[obj.Identity.ID] {
				t.Fatal("duplicate provider ID")
			}
			ids[obj.Identity.ID] = true
		}
	}
	receipts, err := filepath.Glob(filepath.Join(journal, "*.upload-owned"))
	if err != nil || len(receipts) != len(ids) {
		t.Fatal("unexpected upload count")
	}
	for _, path := range receipts {
		var r sdk.OwnedUploadInfo
		if completionRead(path, &r) != nil || !ids[r.FileID] {
			t.Fatal("unmatched upload receipt")
		}
		delete(ids, r.FileID)
	}
	files, err := reader.ListAll(ctx, scope+"/files")
	if err != nil || len(files) != 2 || len(expected) != 2 {
		t.Fatal("expected two published files")
	}
	for _, file := range files {
		key := "files/" + file.Name
		want, ok := expected[key]
		if !ok || file.IsFolder || file.ID != want.ID || file.Bytes != want.Size {
			t.Fatal("unexpected final identity")
		}
		delete(expected, key)
	}
	t.Logf("RESTART_UNIQUE_FINALS files=2 receipts=%d pending=0", len(receipts))
}

func recordRetainedFinalQuota(path string, initial, final chunkfs.QuotaSnapshot, retainedBytes int64) error {
	if !initial.Valid() || !final.Valid() {
		return errors.New("invalid retained final quota observation")
	}
	if err := completionCrashWrite(path, final); err != nil {
		return fmt.Errorf("persist final quota observation: %w", err)
	}
	if initial.TotalBytes != final.TotalBytes || final.UsedBytes-initial.UsedBytes != retainedBytes {
		return errors.New("quota difference does not match retained finals and sources")
	}
	return nil
}

func recordQuotaObservation(path string, initial, observed chunkfs.QuotaSnapshot) error {
	if !initial.Valid() || !observed.Valid() || initial.TotalBytes != observed.TotalBytes {
		return errors.New("invalid quota observation or account capacity changed")
	}
	if err := completionCrashWrite(path, observed); err != nil {
		return fmt.Errorf("persist quota observation: %w", err)
	}
	return nil
}

func runSharedStagingOwnedCleanup(t *testing.T, ctx context.Context, live *sharedStagingLive, base, state, queue, mount, journal string, block, stage, totalStage, maxFile int64, initialQuota chunkfs.QuotaSnapshot, originalPlans []completionGCPlan) chunkfs.QuotaSnapshot {
	t.Helper()
	if live == nil || !live.cleanupAfterPublish || len(originalPlans) != 2 || !initialQuota.Valid() {
		t.Fatal("exact two-job live cleanup scope is required")
	}
	cleanupDir := filepath.Join(base, "gc-purge")
	if err := os.Mkdir(cleanupDir, 0700); err != nil {
		t.Fatal("cleanup evidence exists; inspect and never repeat", err)
	}
	credentials := privateJSONCredentials{path: live.token}
	reader, err := sdk.NewReadOnly(credentials)
	if err != nil {
		t.Fatal("read-only cleanup reviewer", err)
	}
	client, err := sdk.New(credentials)
	if err != nil {
		t.Fatal("owned cleanup writer", err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, live.scope, journal)
	if err != nil {
		t.Fatal("owned cleanup journal", err)
	}
	adapter, err := chunkfs.NewSberDiskPublicationAdapter(reader, writer, live.scope, journal, block, maxFile)
	if err != nil {
		t.Fatal("owned cleanup adapter", err)
	}
	budget, err := chunkfs.NewTransferBudget(adapter, state, live.scope, live.transferBytes, block, maxFile)
	if err != nil {
		t.Fatal("reopen original cumulative transfer ledger", err)
	}
	defer func() {
		if err := budget.Close(); err != nil {
			t.Errorf("close original cumulative transfer ledger: %v", err)
		}
	}()
	network := defaultNetworkPolicy()
	allSources := make(map[string]completionGCObject)
	var sourceBytes, finalBytes int64
	for i, original := range originalPlans {
		if original.Scope != live.scope || original.State != state || original.Queue != queue || len(original.Files) != 1 || original.SourceObjects <= 0 {
			t.Fatal("original two-stock source plan binding differs", i)
		}
		for _, source := range original.Files[0].Sources {
			if _, exists := allSources[source.Key]; exists {
				t.Fatal("overlapping source key across two torrent jobs")
			}
			allSources[source.Key] = source
			receipt, err := sdk.ReadSandboxOwnedUpload(live.scope, journal, live.scope+"/"+source.Key, source.Identity.ID)
			if err != nil || receipt.FileBytes != source.Identity.Size || receipt.SourceSHA256 != source.SHA256 {
				t.Fatal("source no longer matches its original ownership receipt", err)
			}
			sourceBytes += source.Identity.Size
		}
		sourceBytesFromPlan := original.SourceBytes
		if sourceBytesFromPlan != int64(len(original.Files[0].Sources))*block || original.SourceBytes != int64(original.SourceObjects)*block {
			t.Fatal("bounded source plan size differs")
		}
		finalBytes += original.FinalBytes
	}
	if len(allSources) == 0 || sourceBytes <= 0 || finalBytes <= 0 || int64(len(allSources))*block != sourceBytes {
		t.Fatal("source/final cleanup bounds differ")
	}
	for i, original := range originalPlans {
		path := filepath.Join(cleanupDir, fmt.Sprintf("gc-plan-%d.json", i))
		if err := runGCPlanAction(ctx, state, queue, mount, original.InfoHash, journal, path, budget, block, stage, totalStage, maxFile, network, false); err != nil {
			t.Fatal("fresh read-only complete source/final plan failed; no cleanup POST sent", err)
		}
		var reviewed completionGCPlan
		if err := completionRead(path, &reviewed); err != nil || !cleanupSameTargets(original, reviewed) || reviewed.MutationAuthorized {
			t.Fatal("fresh GC plan differs from the original reviewed source IDs/finals", err)
		}
		sha, err := gcPlanSHA(reviewed)
		if err != nil {
			t.Fatal("canonical GC plan digest", err)
		}
		if _, err = readApprovedGCPlan(path, sha); err != nil {
			t.Fatal("fresh GC plan failed exact SHA verification", err)
		}
		q, err := openCompletionQueue(queue)
		if err != nil {
			t.Fatal("open original completion queue", err)
		}
		action := "execute-completion-gc"
		for pass := 0; pass <= reviewed.SourceObjects/64+1; pass++ {
			if err = runGCExecutionAction(ctx, action, state, queue, mount, journal, path, sha, budget, block, stage, totalStage, maxFile, network, 64); err != nil {
				t.Fatal("bounded GC stopped; preserve transaction and never replay uncertain POST", err)
			}
			tx, readErr := q.readGCTx(sha)
			if readErr != nil {
				t.Fatal("read durable GC transaction", readErr)
			}
			if tx.Phase == "complete" {
				break
			}
			if tx.Phase != "paused" || pass == reviewed.SourceObjects/64+1 {
				t.Fatal("GC did not reach a resumable bounded checkpoint", tx.Phase)
			}
			action = "resume-completion-gc"
		}
		tx, err := q.readGCTx(sha)
		if err != nil || tx.Phase != "complete" || len(tx.Attempts) != reviewed.SourceObjects {
			t.Fatal("GC receipts do not confirm every reviewed source", err, tx.Phase)
		}
		t.Logf("SHARED_STAGING_GC_COMPLETE job=%d source_objects=%d source_bytes=%d", i, reviewed.SourceObjects, reviewed.SourceBytes)
	}
	purgePath := filepath.Join(cleanupDir, "purge-plan.json")
	if err := runPurgeAction(ctx, "plan-completion-purge", state, queue, mount, journal, purgePath, "", "", budget, block, stage, totalStage, maxFile, network, 0); err != nil {
		t.Fatal("fresh read-only purge plan failed; no purge POST sent", err)
	}
	purgePlan, err := readPurgePlanForSharedStaging(purgePath)
	if err != nil || purgePlan.Scope != live.scope || purgePlan.State != state || purgePlan.Queue != queue || purgePlan.SourceObjects != len(allSources) || purgePlan.SourceBytes != sourceBytes || purgePlan.FinalBytes != finalBytes {
		t.Fatal("whole-scope purge plan exceeds exact two-job source/final bounds", err)
	}
	for _, source := range purgePlan.Sources {
		if want, ok := allSources[source.Key]; !ok || want != source {
			t.Fatal("purge plan contains a source outside the two original GC plans")
		}
		delete(allSources, source.Key)
	}
	if len(allSources) != 0 || len(purgePlan.Contexts) != len(originalPlans) {
		t.Fatal("purge plan omitted a source or final-only job context")
	}
	for _, ctxPlan := range purgePlan.Contexts {
		var original *completionGCPlan
		for i := range originalPlans {
			if originalPlans[i].InfoHash == ctxPlan.InfoHash {
				original = &originalPlans[i]
				break
			}
		}
		if original == nil || ctxPlan.SourceObjects != 0 || ctxPlan.SourceBytes != 0 || len(ctxPlan.Files) != 1 ||
			ctxPlan.Files[0].Final.Identity != original.Files[0].Final.Identity || ctxPlan.Files[0].Final.SHA256 != original.Files[0].Final.SHA256 ||
			ctxPlan.Files[0].Final.Key != original.Files[0].Final.Key {
			t.Fatal("purge context does not preserve the exact original final")
		}
	}
	purgeSHA, err := purgePlanSHA(purgePlan)
	if err != nil {
		t.Fatal("canonical purge plan digest", err)
	}
	if _, err = readApprovedPurgePlan(purgePath, purgeSHA); err != nil {
		t.Fatal("purge plan failed exact SHA verification", err)
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal("open original completion queue for purge", err)
	}
	action := "execute-completion-purge"
	for pass := 0; pass <= purgePlan.SourceObjects/64+1; pass++ {
		if err = runPurgeAction(ctx, action, state, queue, mount, journal, "", purgePath, purgeSHA, budget, block, stage, totalStage, maxFile, network, 64); err != nil {
			t.Fatal("bounded purge stopped; preserve transaction and never replay uncertain POST", err)
		}
		tx, readErr := q.readPurgeTx(purgeSHA)
		if readErr != nil {
			t.Fatal("read durable purge transaction", readErr)
		}
		if tx.Phase == "complete" {
			if !tx.QuotaObserved || tx.QuotaBefore.TotalBytes != tx.QuotaAfter.TotalBytes || tx.QuotaBefore.UsedBytes-tx.QuotaAfter.UsedBytes != sourceBytes || tx.QuotaAfter.AvailableBytes-tx.QuotaBefore.AvailableBytes != sourceBytes {
				t.Fatal("provider quota release differs from the exact source purge", tx.QuotaBefore, tx.QuotaAfter, sourceBytes)
			}
			t.Logf("SHARED_STAGING_PURGE_COMPLETE source_objects=%d source_bytes=%d quota_released=%d", purgePlan.SourceObjects, sourceBytes, sourceBytes)
			return tx.QuotaAfter
		}
		if tx.Phase != "paused" || pass == purgePlan.SourceObjects/64+1 {
			t.Fatal("purge did not reach a resumable bounded checkpoint", tx.Phase)
		}
		action = "resume-completion-purge"
	}
	t.Fatal("purge loop ended without a terminal transaction")
	return chunkfs.QuotaSnapshot{}
}

func readPurgePlanForSharedStaging(path string) (completionPurgePlan, error) {
	var p completionPurgePlan
	if err := completionRead(path, &p); err != nil {
		return p, err
	}
	if !p.valid() {
		return p, errNSInvalid
	}
	return p, nil
}

func TestSharedStagingFinalQuotaWindow(t *testing.T) {
	initial := chunkfs.QuotaSnapshot{TotalBytes: 120, UsedBytes: 30, AvailableBytes: 90}
	for _, tt := range []struct {
		name                string
		final               chunkfs.QuotaSnapshot
		wantErr, wantRecord bool
	}{
		{name: "exact", final: chunkfs.QuotaSnapshot{TotalBytes: 120, UsedBytes: 40, AvailableBytes: 80}, wantRecord: true},
		{name: "changed capacity", final: chunkfs.QuotaSnapshot{TotalBytes: 121, UsedBytes: 40, AvailableBytes: 81}, wantErr: true, wantRecord: true},
		{name: "changed delta", final: chunkfs.QuotaSnapshot{TotalBytes: 120, UsedBytes: 41, AvailableBytes: 79}, wantErr: true, wantRecord: true},
		{name: "invalid snapshot", final: chunkfs.QuotaSnapshot{TotalBytes: 120, UsedBytes: 40, AvailableBytes: 81}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "quota-after.json")
			if err := recordRetainedFinalQuota(path, initial, tt.final, 10); (err != nil) != tt.wantErr {
				t.Fatalf("final quota disposition: %v", err)
			}
			var got chunkfs.QuotaSnapshot
			err := completionRead(path, &got)
			if tt.wantRecord && (err != nil || got != tt.final) {
				t.Fatalf("final quota observation was not retained: %+v, %v", got, err)
			}
			if !tt.wantRecord && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected final quota file: %v", err)
			}
		})
	}
}

func checkSharedStagingSources(t *testing.T, state string, file completionGCFile, count int) {
	t.Helper()
	if !isHexID(file.ID) {
		t.Fatal("shared staging plan volume ID differs")
	}
	var manifest struct {
		Blocks  map[string]chunkfs.BlockRef
		Retired []chunkfs.BlockRef
	}
	raw, err := os.ReadFile(filepath.Join(state, "volumes", file.ID, "manifest.json"))
	if err != nil || json.Unmarshal(raw, &manifest) != nil {
		t.Fatal("shared staging source manifest unavailable", err)
	}
	// Staged publication may contain bytes that never needed a temporary
	// source object. Verify the exact retained references, including retired.
	refs := make(map[string]string, len(manifest.Blocks)+len(manifest.Retired))
	for _, ref := range manifest.Blocks {
		refs[ref.Key] = ref.SHA256
	}
	for _, ref := range manifest.Retired {
		refs[ref.Key] = ref.SHA256
	}
	for _, source := range file.Sources {
		if refs[source.Key] != source.SHA256 {
			t.Fatal("shared staging plan includes an unreferenced source")
		}
		delete(refs, source.Key)
	}
	if len(refs) != 0 || len(file.Sources) != count {
		t.Fatal("shared staging plan omitted retained references")
	}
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
