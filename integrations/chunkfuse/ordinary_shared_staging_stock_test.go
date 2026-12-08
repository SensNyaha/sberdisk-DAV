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

func TestOrdinaryStockEnduranceSharedStagingRealProvider(t *testing.T) {
	const profile = "SBERDISK_LIVE_TWO_STOCK_ENDURANCE"
	if os.Getenv(profile) != "1" {
		t.Skip("explicit fresh real-provider native ext4 endurance profile")
	}
	if os.Getenv(profile+"_PARENT") == "" || os.Getenv(profile+"_TOKEN") == "" {
		t.Fatal("native live endurance requires explicit state and credential paths")
	}
	live := sharedStagingLiveConfig(t, profile, `^/_go_sberdisk_rwtest_shareden_[a-f0-9]{16}$`, 24_000_000_000)
	// This profile retains all uploaded generations and both finals.
	// The transfer ledger charges every uploaded byte before dispatch,
	// so its ceiling also bounds the new payload retained by this run.
	live.quotaMinimumBytes = live.transferBytes
	live.admittedAvailableBytes = admittedQuotaFromEnv(t, profile+"_EXPECT_AVAILABLE_BYTES")
	var fs syscall.Statfs_t
	if syscall.Statfs(live.parent, &fs) != nil || fs.Type != unix.EXT4_SUPER_MAGIC {
		t.Fatal("native live endurance requires a private ext4 state parent")
	}
	tier := sharedStagingEndurance
	tier.imageBytes = 0
	tier.timeout = 8 * time.Hour
	testOrdinaryStockSharedStaging(t, tier, &live)
}

type sharedStagingLive struct {
	parent, token, scope   string
	transferBytes          int64
	quotaMinimumBytes      int64
	admittedAvailableBytes int64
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
	sizes            [2]int64
	imageBytes       uint64
	stageBytes       uint64
	maxSampled       uint64
	blockBytes       int64
	minOverlapBlocks int
	timeout          time.Duration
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
	var initialQuota chunkfs.QuotaSnapshot
	if live != nil {
		maxFile := max(128<<20, tier.sizes[0], tier.sizes[1])
		if err := validateCloudDNS(ctx); err != nil {
			t.Fatal("verify shared staging provider DNS", err)
		}
		credentials := privateJSONCredentials{path: live.token}
		reader, err := sdk.NewReadOnly(credentials)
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
	ownerArgs := append([]string{}, args...)
	if live != nil {
		ownerArgs = append(ownerArgs, "-approve-live-writes")
	}
	ownerDone, stop := startLargeStockOwner(t, ctx, cli, mnt, base+"/owner.log", ownerArgs)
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
	var sourceBytes int64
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
		t.Logf("SHARED_STAGING_FINAL_VERIFIED bytes=%d sha256=%s sources=%d", plan.FinalBytes, job.sha, plan.SourceObjects)
		sources += plan.SourceObjects
		sourceBytes += plan.SourceBytes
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
	sample()
	if live != nil {
		quota, err := observer.ReadQuota(ctx)
		want := tier.sizes[0] + tier.sizes[1] + sourceBytes
		if err != nil {
			t.Fatal("read-only final shared staging quota", err)
		}
		if err = recordRetainedFinalQuota(filepath.Join(base, "quota-after.json"), initialQuota, quota, want); err != nil {
			t.Fatal(err)
		}
		t.Logf("SHARED_STAGING_REAL_QUOTA_USED_DELTA bytes=%d", quota.UsedBytes-initialQuota.UsedBytes)
	}
	label := "SHARED_STAGING_NATIVE_FINALS_PASS"
	if root != "" {
		label = "SHARED_STAGING_EXT4_FINALS_PASS"
	}
	t.Logf("%s bytes=%d sources=%d staged_payload_limit=%d peak_physical_bytes=%d initial_free_bytes=%d", label, jobs[0].seed.size+jobs[1].seed.size, sources, stage, peak, initialFree)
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
