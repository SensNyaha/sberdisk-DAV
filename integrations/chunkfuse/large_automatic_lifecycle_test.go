//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type largeLifecycleProfile struct {
	tier                   largeStockTier
	maxSources             int
	revisionCache          bool
	coldReadTiming         bool
	coldRangeCut           bool
	prepublicationReadCut  bool
	admittedAvailableBytes int64
	quotaCapacityIncrease  int64
}

func largeLifecycleSmokeProfile() largeLifecycleProfile {
	return largeLifecycleProfile{tier: largeStockTier{size: chunkfs.FinalDiskSpoolMaxBytes + 37, maxFile: 64 << 20, block: 2 << 20, stage: 8 << 20, ledger: 4_000_000_000, timeout: 15 * time.Minute}, maxSources: 128}
}

func TestLargeOrdinaryAutomaticLifecycleSDKKernel(t *testing.T) {
	profile := largeLifecycleSmokeProfile()
	profile.quotaCapacityIncrease = 15 << 30
	runLargeAutomaticLifecycle(t, profile, false)
}

func TestLargeLifecycleKeepsSourceProofAfterKernelReadFailure(t *testing.T) {
	if os.Getenv("SBERDISK_LARGE_LIFECYCLE_SOURCE_PROOF") != "1" {
		t.Skip("explicit held-callback kernel read interruption")
	}
	profile := largeLifecycleSmokeProfile()
	profile.prepublicationReadCut = true
	runLargeAutomaticLifecycle(t, profile, false)
}

func TestLargeOrdinaryAutomaticLifecycleRevisionCacheSDKKernel(t *testing.T) {
	if os.Getenv("SBERDISK_PUBLICATION_KERNEL_WINDOW") != "1" {
		t.Skip("explicit revision-backed kernel cache profile")
	}
	profile := largeLifecycleSmokeProfile()
	profile.revisionCache = true
	profile.coldReadTiming = true
	runLargeAutomaticLifecycle(t, profile, false)
}

func TestLargeOrdinaryLifecycleColdRangeRetrySDKKernel(t *testing.T) {
	if os.Getenv("SBERDISK_PUBLICATION_KERNEL_RANGE_RETRY") != "1" {
		t.Skip("explicit truncated cold kernel cache range")
	}
	profile := largeLifecycleSmokeProfile()
	profile.revisionCache = true
	profile.coldRangeCut = true
	runLargeAutomaticLifecycle(t, profile, false)
}

func TestLargeOrdinaryAutomaticLifecycle112MiBSDKKernel(t *testing.T) {
	if os.Getenv("SBERDISK_LARGE_LIFECYCLE_112") != "1" {
		t.Skip("explicit large local TLS lifecycle profile")
	}
	tier := largeStock112MiB
	tier.ledger = 8_000_000_000
	tier.timeout = 35 * time.Minute
	runLargeAutomaticLifecycle(t, largeLifecycleProfile{tier: tier, maxSources: 256}, false)
}

func largeLifecycle1GiBProfile() largeLifecycleProfile {
	tier := largeStock1GiBFourMiB
	tier.scopePattern = `^/_go_sberdisk_rwtest_v151lifecycle_[a-f0-9]{16}$`
	tier.ledger = chunkfs.MaxLiveTransferBudget
	tier.timeout = 12 * time.Hour
	return largeLifecycleProfile{tier: tier, maxSources: 1024}
}

func TestLargeOrdinaryAutomaticLifecycle1GiBSDKKernel(t *testing.T) {
	if os.Getenv("SBERDISK_LARGE_LIFECYCLE_1G_OFFLINE") != "1" {
		t.Skip("explicit 1 GiB local TLS lifecycle profile")
	}
	profile := largeLifecycle1GiBProfile()
	profile.revisionCache = true
	runLargeAutomaticLifecycle(t, profile, false)
}

func TestLargeOrdinaryAutomaticLifecycle1GiBRealProvider(t *testing.T) {
	if os.Getenv("SBERDISK_LARGE_LIFECYCLE_1G") != "1" {
		t.Skip("explicit fresh one-owner large provider lifecycle")
	}
	for _, name := range []string{"SBERDISK_APPROVE_LIVE_WRITES", "SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_OWNED_PURGE"} {
		if os.Getenv(name) != "1" {
			t.Fatal("independent owned lifecycle approvals required")
		}
	}
	profile := largeLifecycle1GiBProfile()
	profile.admittedAvailableBytes = admittedQuotaFromEnv(t, "SBERDISK_LARGE_LIFECYCLE_EXPECT_AVAILABLE_BYTES")
	runLargeAutomaticLifecycle(t, profile, true)
}

func admittedQuotaFromEnv(t *testing.T, name string) int64 {
	t.Helper()
	value, present := os.LookupEnv(name)
	if !present {
		return 0
	}
	admitted, err := strconv.ParseInt(value, 10, 64)
	if err != nil || admitted <= 0 {
		t.Fatal("invalid admitted quota balance")
	}
	return admitted
}

func recordInitialLifecycleQuota(path string, quota chunkfs.QuotaSnapshot, minimum, admitted int64) error {
	if !quota.Valid() || quota.AvailableBytes < minimum {
		return errors.New("invalid or insufficient initial quota")
	}
	if err := completionCrashWrite(path, quota); err != nil {
		return fmt.Errorf("persist quota before the first provider mutation: %w", err)
	}
	if admitted != 0 && quota.AvailableBytes != admitted {
		return fmt.Errorf("initial quota differs from admission: got %d bytes, expected %d",
			quota.AvailableBytes, admitted)
	}
	return nil
}

func lifecycleQuotaCapacityDelta(initial, beforePurge, afterPurge, terminal chunkfs.QuotaSnapshot, finalBytes, sourceBytes int64) (int64, error) {
	if !initial.Valid() || !beforePurge.Valid() || !afterPurge.Valid() || terminal != afterPurge {
		return 0, errors.New("invalid or inconsistent lifecycle quota snapshots")
	}
	if beforePurge.TotalBytes != afterPurge.TotalBytes ||
		beforePurge.UsedBytes-afterPurge.UsedBytes != sourceBytes ||
		afterPurge.AvailableBytes-beforePurge.AvailableBytes != sourceBytes {
		return 0, errors.New("purge quota must return exactly the original source bytes")
	}
	if terminal.UsedBytes-initial.UsedBytes != finalBytes {
		return 0, errors.New("whole lifecycle quota must retain only final")
	}
	return terminal.TotalBytes - initial.TotalBytes, nil
}

func TestLargeLifecycleQuotaSeparatesAccountCapacityFromPurge(t *testing.T) {
	quota := func(total, used int64) chunkfs.QuotaSnapshot {
		return chunkfs.QuotaSnapshot{TotalBytes: total, UsedBytes: used, AvailableBytes: total - used}
	}
	const increase = int64(15) << 30
	for _, tt := range []struct {
		name                             string
		initial, before, after, terminal chunkfs.QuotaSnapshot
		wantDelta                        int64
		wantErr                          bool
	}{
		{"stable capacity", quota(100, 10), quota(100, 45), quota(100, 15), quota(100, 15), 0, false},
		{"independent capacity increase", quota(100, 10), quota(increase+100, 45), quota(increase+100, 15), quota(increase+100, 15), increase, false},
		{"capacity change during purge", quota(100, 10), quota(100, 45), quota(increase+100, 15), quota(increase+100, 15), 0, true},
		{"unrelated spent bytes", quota(100, 10), quota(increase+100, 46), quota(increase+100, 16), quota(increase+100, 16), 0, true},
		{"terminal quota drift", quota(100, 10), quota(increase+100, 45), quota(increase+100, 15), quota(increase+101, 15), 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := lifecycleQuotaCapacityDelta(tt.initial, tt.before, tt.after, tt.terminal, 5, 30)
			if (err != nil) != tt.wantErr || got != tt.wantDelta {
				t.Fatalf("capacity delta = %d, err = %v, want delta %d and error %t", got, err, tt.wantDelta, tt.wantErr)
			}
		})
	}
}

func TestLargeLifecycleInitialQuotaMatchesAdmission(t *testing.T) {
	quota := chunkfs.QuotaSnapshot{TotalBytes: 120, UsedBytes: 30, AvailableBytes: 90}
	for _, tt := range []struct {
		name                string
		minimum, admitted   int64
		wantErr, wantRecord bool
	}{
		{name: "exact admitted balance", minimum: 80, admitted: 90, wantRecord: true},
		{name: "drift above the admission floor", minimum: 80, admitted: 91, wantErr: true, wantRecord: true},
		{name: "below minimum", minimum: 92, admitted: 92, wantErr: true},
		{name: "no sealed admission", minimum: 80, wantRecord: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "quota-before.json")
			err := recordInitialLifecycleQuota(path, quota, tt.minimum, tt.admitted)
			if (err != nil) != tt.wantErr {
				t.Fatalf("initial quota disposition: %v", err)
			}
			var got chunkfs.QuotaSnapshot
			err = completionRead(path, &got)
			if tt.wantRecord && (err != nil || got != quota) {
				t.Fatalf("initial quota was not retained: %+v, %v", got, err)
			}
			if !tt.wantRecord && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected initial quota file: %v", err)
			}
		})
	}
}

// Observe all original sources while stock's callback is held, before any
// final exists. A separate nil-writer/network wrapper performs full GETs.
// Its maximum two source attempts plus one later ordinary final read are
// prepaid before mounting, so the live owner's ledger never needs bypassing.
func runLargeAutomaticLifecycle(t *testing.T, profile largeLifecycleProfile, live bool) {
	t.Helper()
	tier := profile.tier
	maxSourceBytes := int64(profile.maxSources) * tier.block
	reserveBytes := 2*maxSourceBytes + tier.size
	reserveOps := uint64(4*profile.maxSources + 3)
	if profile.maxSources < 1 || profile.maxSources > chunkfs.MaxCleanupReviewReferences || maxSourceBytes > largeOwnedCleanupSourceBytes || reserveBytes >= tier.ledger {
		t.Fatal("invalid bounded lifecycle profile")
	}
	for _, name := range []string{"transmission-cli", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			if live {
				t.Fatal("native dependency missing", name)
			}
			t.Skip("kernel/stock dependency missing")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		if live {
			t.Fatal(err)
		}
		t.Skip("kernel FUSE unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), tier.timeout)
	defer cancel()
	cli := currentCompletionCLI(t, live)
	base := t.TempDir()
	root := "/_go_sberdisk_rwtest_v96mockonly"
	token := stockDockerToken
	if live {
		root = os.Getenv("SBERDISK_LARGE_LIFECYCLE_ROOT")
		if !regexp.MustCompile(tier.scopePattern).MatchString(root) {
			t.Fatal("fresh lifecycle scope required")
		}
		parent, credential := stockLivePaths(t, "SBERDISK_LARGE_LIFECYCLE")
		token = credential
		base = filepath.Join(parent, "large-automatic-lifecycle")
		if err := os.Mkdir(base, 0700); err != nil {
			t.Fatal("one-use lifecycle already consumed", err)
		}
	}
	state, queue, journal, mnt, work := base+"/state", base+"/queue", base+"/journal", base+"/mnt", base+"/stock"
	for _, dir := range []string{state, queue, journal, mnt, work} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	var client *sdk.Client
	var cloud *v96Cloud
	var cutSourceReads atomic.Bool
	var cutSourceGETs atomic.Int32
	var delayColdRange atomic.Bool
	if live {
		if err := validateCloudDNS(ctx); err != nil {
			t.Fatal(err)
		}
		var err error
		client, err = sdk.New(privateJSONCredentials{path: token})
		if err != nil {
			t.Fatal(err)
		}
		if err = client.ProfileReachable(ctx); err != nil {
			t.Fatal("normal TLS authority", err)
		}
	} else {
		cloud = newV96Cloud()
		cloud.maxUploadBytes = tier.maxFile
		cloud.quotaBytes = max(cloud.quotaBytes, maxSourceBytes+tier.size)
		cloud.spoolDir = filepath.Join(base, "cloud")
		if err := os.Mkdir(cloud.spoolDir, 0700); err != nil {
			t.Fatal("local TLS payload spool", err)
		}
		if profile.revisionCache {
			cloud.createdAt = "2026-11-28T00:00:00Z"
		}
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cutSourceReads.Load() && r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/download/file/") {
				cutSourceGETs.Add(1)
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if r.Method == http.MethodGet && r.Header.Get("Range") != "" &&
				(strings.HasPrefix(r.URL.Path, "/download/file/") || strings.HasPrefix(r.URL.Path, "/signed/")) && delayColdRange.Swap(false) {
				time.Sleep(2300 * time.Millisecond)
			}
			cloud.ServeHTTP(w, r)
		}))
		defer server.Close()
		gate := &completionHTTPGate{held: make(chan struct{}), exited: make(chan struct{})}
		restore := gate.transport(server)
		defer restore()
		var err error
		client, err = sdk.New(v96Creds{})
		if err != nil {
			t.Fatal(err)
		}
	}
	reader, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, tier.block, tier.maxFile)
	if err != nil {
		t.Fatal(err)
	}
	beforeQuota, err := reader.ReadQuota(ctx)
	if err != nil {
		t.Fatal("quota preflight", err)
	}
	if err = recordInitialLifecycleQuota(base+"/quota-before.json", beforeQuota, maxSourceBytes+tier.size,
		profile.admittedAvailableBytes); err != nil {
		t.Fatal(err)
	}
	if live {
		writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = writer.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("fresh root, preserve uncertain evidence", err)
		}
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := chunkfs.NewTransferBudget(reader, state, root, tier.ledger, tier.block, tier.maxFile)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	// Establish the empty local namespace/binding together. Creating a queue
	// identity without its binding is correctly rejected as orphaned evidence.
	bootstrap, err := openNamespaceWithLayout(state, budget, tier.block, tier.stage, tier.stage+tier.block, tier.maxFile, namespaceMount, queue, networkPolicy{MaxRequests: 4, BytesPerSecond: 8 << 20})
	if err != nil {
		budget.Close()
		t.Fatal("empty local namespace bootstrap", err)
	}
	err = q.prepare(ctx, bootstrap, mnt)
	bootstrap.close()
	if err != nil {
		budget.Close()
		t.Fatal("empty local completion binding", err)
	}
	var queueID string
	if err = q.locked(ctx, func() error { var e error; queueID, e = q.identityLocked(false); return e }); err != nil {
		budget.Close()
		t.Fatal(err)
	}
	owned := completionCleanupOwnedPolicy{State: state, Queue: queue, Scope: root, QueueID: queueID, MaxJobs: 1, MaxSourceObjects: profile.maxSources, MaxSourceBytes: maxSourceBytes}
	gc := completionCleanupPolicy{Version: 4, Mode: "owned-soft-delete-scoped-large", Owned: &owned}
	gcRaw, err := cleanupPolicyBytes(gc)
	if err != nil || !gc.valid() {
		t.Fatal("large GC policy", err)
	}
	gcSHA := policySHA(gc)
	purge := completionOwnerPurgePolicy{Version: 2, Mode: "owned-scoped-purge-large", GCPolicySHA256: gcSHA, Owned: owned}
	purgeRaw, err := ownerPurgePolicyBytes(purge)
	if err != nil || !purge.valid() {
		t.Fatal("large purge policy", err)
	}
	purgeSHA := ownerPolicySHA(purge)
	ordinaryExclusiveBytes(t, base+"/gc-policy.json", gcRaw)
	ordinaryExclusiveBytes(t, base+"/purge-policy.json", purgeRaw)
	raw, err := os.ReadFile(state + "/transfer-budget.json")
	if err != nil {
		budget.Close()
		t.Fatal(err)
	}
	h := sha256.Sum256(raw)
	err = budget.CarryForwardSpend(ctx, hex.EncodeToString(h[:]), reserveBytes, reserveOps)
	closed := budget.Close()
	if err != nil || closed != nil {
		t.Fatal("one-use conservative observer prepayment", err, closed)
	}
	if err = completionCrashWrite(base+"/observer-reservation.json", map[string]any{"maximum_source_bytes": maxSourceBytes, "source_attempts": 2, "ordinary_final_bytes": tier.size, "reserved_bytes": reserveBytes, "reserved_ops": reserveOps, "refund": false}); err != nil {
		t.Fatal(err)
	}
	logSpend := func(phase string) {
		var v struct {
			Version       int
			Scope         string
			MaximumBytes  int64
			ReservedBytes int64
			AttemptedOps  uint64
		}
		if e := completionRead(state+"/transfer-budget.json", &v); e != nil {
			t.Fatal("spend checkpoint", e)
		}
		t.Logf("LARGE_LIFECYCLE_SPEND phase=%s reserved=%d attempts=%d", phase, v.ReservedBytes, v.AttemptedOps)
	}
	common := []string{"-backend=sberdisk", "-multi", "-state=" + state, "-completion-queue=" + queue, "-mountpoint=" + mnt, "-sandbox-root=" + root, "-sdk-journal-dir=" + journal, "-token-file=" + token,
		fmt.Sprintf("-block-bytes=%d", tier.block), fmt.Sprintf("-stage-max-bytes=%d", tier.stage), fmt.Sprintf("-total-stage-max-bytes=%d", tier.stage+tier.block), fmt.Sprintf("-max-live-file-bytes=%d", tier.maxFile), fmt.Sprintf("-max-live-transfer-bytes=%d", tier.ledger), "-network-max-requests=4", "-network-rate-mibps=8"}
	gcCfg := completionCleanupConfig{Policy: gc, SHA256: gcSHA, Journal: journal}
	purgeCfg := completionOwnerPurgeConfig{Policy: purge, SHA256: purgeSHA, Journal: journal}
	var ownerDone chan error
	running := false
	mounts := 0
	var held *os.File
	stop := func() {
		if held != nil {
			held.Close()
			held = nil
		}
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			if e := exec.Command("fusermount3", "-u", mnt).Run(); e != nil {
				t.Fatal("same lifecycle owner unmount", e)
			}
		}
		if !running {
			return
		}
		select {
		case e := <-ownerDone:
			running = false
			if e != nil {
				t.Fatal("same lifecycle owner terminal", e)
			}
		case <-time.After(60 * time.Second):
			t.Fatal("same lifecycle owner terminal unproven")
		}
	}
	defer stop()
	mount := func(ro bool) {
		if running {
			t.Fatal("concurrent owner")
		}
		mounts++
		ownerDone = make(chan error, 1)
		log, err := os.OpenFile(fmt.Sprintf("%s/owner-%d.log", base, mounts), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if live {
			args := append([]string{}, common...)
			if ro {
				args = append(args, "-read-only")
			} else {
				args = append(args, "-approve-live-writes", "-approve-live-cleanup", "-approve-chunk-delete", "-approve-trash-purge", "-completion-cleanup-policy="+base+"/gc-policy.json", "-completion-cleanup-policy-sha256="+gcSHA, "-completion-purge-policy="+base+"/purge-policy.json", "-completion-purge-policy-sha256="+purgeSHA)
			}
			cmd := exec.CommandContext(ctx, cli, args...)
			cmd.Stdout, cmd.Stderr = log, log
			if err = cmd.Start(); err != nil {
				log.Close()
				t.Fatal(err)
			}
			go func() { ownerDone <- errors.Join(cmd.Wait(), log.Close()) }()
		} else {
			var writer *sdk.SandboxWriter
			if !ro {
				writer, err = sdk.NewSandboxWriterWithJournal(client, root, journal)
				if err != nil {
					log.Close()
					t.Fatal(err)
				}
			}
			adapter, e := chunkfs.NewSberDiskPublicationAdapter(client, writer, root, journal, tier.block, tier.maxFile)
			if e != nil {
				log.Close()
				t.Fatal(e)
			}
			b, e := chunkfs.NewTransferBudget(adapter, state, root, tier.ledger, tier.block, tier.maxFile)
			if e != nil {
				log.Close()
				t.Fatal(e)
			}
			var cleaning *completionCleanupConfig
			var purging *completionOwnerPurgeConfig
			if !ro {
				cleaning = &gcCfg
				purging = &purgeCfg
			}
			go func() {
				e := runMultiMountLifecycleLayout(mnt, state, b, tier.block, tier.stage, tier.stage+tier.block, tier.maxFile, ro, queue, cleaning, purging, queue, networkPolicy{MaxRequests: 4, BytesPerSecond: 8 << 20})
				ownerDone <- errors.Join(e, b.Close(), log.Close())
			}()
		}
		running = true
		until := time.NewTimer(90 * time.Second)
		defer until.Stop()
		for exec.Command("mountpoint", "-q", mnt).Run() != nil {
			select {
			case e := <-ownerDone:
				running = false
				t.Fatal("same lifecycle owner ended before readiness", e)
			case <-ctx.Done():
				t.Fatal("owner readiness deadline")
			case <-until.C:
				t.Fatal("same owner mount unproven")
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	seed := largeStockSeed{size: tier.size}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/announce" {
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
			return
		}
		if r.URL.Path != "/"+largeStockName {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, largeStockName, time.Time{}, io.NewSectionReader(seed, 0, seed.size))
	}))
	defer web.Close()
	torrent, wantSHA := largeStockMetainfo(t, web.URL, largeStockName, seed)
	ordinaryExclusiveBytes(t, work+"/source.torrent", torrent)
	mount(false)
	logSpend("owner_started")
	stock, entered, release, meta := startRegisteredStock(t, ctx, work, work+"/source.torrent", mnt, q, cli, 0, 0)
	defer stock.stop(t)
	if len(meta.Files) != 1 || meta.Files[0].File != largeStockName || meta.Files[0].Size != tier.size {
		t.Fatal("original producer metadata differs")
	}
	peakState := int64(0)
	sample := func() {
		peakState = max(peakState, largeStockAllocatedState(t, state))
		if peakState > 2*tier.stage {
			t.Fatal("bounded local state exceeded")
		}
	}
	wait := func(phase string) {
		if bad, e := stockApplicationIOFailure(stock.log.Name()); e != nil || bad {
			t.Fatal("stock EIO during "+phase, e)
		}
		if live {
			raw, _ := os.ReadFile(base + "/owner-1.log")
			if strings.Contains(string(raw), "STOPPED") {
				t.Fatal("same owner stopped; preserve evidence")
			}
		}
		if e := q.locked(ctx, func() error {
			job, e := q.readJob(meta.InfoHash)
			if e != nil {
				return e
			}
			if job.State == "blocked" {
				return errors.New("original completion blocked")
			}
			return nil
		}); e != nil {
			t.Fatal("original job retained during "+phase, e)
		}
		select {
		case e := <-ownerDone:
			running = false
			t.Fatal("same owner ended during "+phase, e)
		case <-stock.done:
			t.Fatal("same stock ended during " + phase)
		case <-ctx.Done():
			t.Fatal("deadline during " + phase)
		case <-time.After(time.Second):
			sample()
		}
	}
	for {
		if _, e := os.Stat(entered); e == nil {
			break
		}
		wait("stock transfer")
	}
	t.Log("LARGE_LIFECYCLE_CALLBACK_HELD_FOR_INDEPENDENT_SOURCE_GET")
	logSpend("callback_held")
	snapshot, err := largeStockManifestBytes(ctx, state)
	if err != nil {
		t.Fatal(err)
	}
	var before struct {
		VolumeID string
		Blocks   map[string]chunkfs.BlockRef
		Retired  []chunkfs.BlockRef
		Records  []chunkfs.Record
		Pending  json.RawMessage
	}
	if json.Unmarshal(snapshot, &before) != nil || string(before.Pending) != "null" && len(before.Pending) != 0 {
		t.Fatal("unresolved callback source manifest")
	}
	sourceSHA := map[string]string{}
	for _, r := range before.Blocks {
		sourceSHA[r.Key] = r.SHA256
	}
	for _, r := range before.Retired {
		sourceSHA[r.Key] = r.SHA256
	}
	if len(sourceSHA) == 0 || len(sourceSHA) > profile.maxSources {
		t.Fatal("source count exceeds prepaid scope")
	}
	sources := make([]completionGCObject, 0, len(sourceSHA))
	for key, sha := range sourceSHA {
		if !reviewSourceKey(key, before.VolumeID) {
			t.Fatal("foreign source namespace")
		}
		sources = append(sources, completionGCObject{Key: key, SHA256: sha, Identity: chunkfs.ObjectIdentity{Size: tier.block}})
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Key < sources[j].Key })
	proofBudget, e := chunkfs.NewNetworkBudget(4, 8<<20)
	if e != nil {
		t.Fatal(e)
	}
	proof, e := chunkfs.NewNetworkStore(reader, proofBudget, tier.block)
	if e != nil {
		t.Fatal(e)
	}
	if e = proveCompletionGCSources(ctx, completionGCPlan{Scope: root, Backend: "sberdisk"}, sources, proof, proof, min(4, int((8<<20)/tier.block)), false); e != nil {
		logCleanupFailure(&cleanupStageError{"review", e})
		logProviderFailure(e)
		t.Fatal("independent prepublication full source GET failed")
	}
	identities := map[int64]bool{}
	for _, s := range sources {
		r, e := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+s.Key, s.Identity.ID)
		if e != nil || r.SourceSHA256 != s.SHA256 || r.FileBytes != s.Identity.Size || identities[s.Identity.ID] {
			t.Fatal("source ID/receipt proof", e)
		}
		identities[s.Identity.ID] = true
	}
	if fresh, e := largeStockManifestBytes(ctx, state); e != nil || !reflect.DeepEqual(fresh, snapshot) {
		t.Fatal("callback source snapshot changed", e)
	}
	// Preserve the independent source checks while the callback is still
	// held. A later kernel read can fail without invalidating this evidence.
	sourceProofPath := base + "/prepublication-sources.json"
	sourceManifestPath := base + "/prepublication-manifest.json"
	manifestSHA := fmt.Sprintf("%x", sha256.Sum256(snapshot))
	type prepublicationProof struct {
		Sources      []completionGCObject `json:"sources"`
		SourceBytes  int64                `json:"source_bytes"`
		SHA256       string               `json:"sha256"`
		ManifestSHA  string               `json:"source_manifest_sha256"`
		StageRecords int                  `json:"staged_records"`
	}
	sourceProof := prepublicationProof{sources, int64(len(sources)) * tier.block, wantSHA, manifestSHA, len(before.Records)}
	ordinaryExclusiveBytes(t, sourceManifestPath, snapshot)
	if err = completionCrashWrite(sourceProofPath, sourceProof); err != nil {
		t.Fatal(err)
	}
	logSpend("independent_sources_verified")
	verifyKernel := func(bufferOffset int) error {
		f, e := os.Open(mnt + "/" + largeStockName)
		if e != nil {
			return e
		}
		h := sha256.New()
		buffer := make([]byte, (256<<10)+bufferOffset)[bufferOffset:]
		n, e := io.CopyBuffer(h, io.LimitReader(f, tier.size+1), buffer)
		if e = errors.Join(e, f.Close()); e != nil {
			return fmt.Errorf("kernel read stopped at %d bytes: %w", n, e)
		}
		if n != tier.size || hex.EncodeToString(h.Sum(nil)) != wantSHA {
			return fmt.Errorf("kernel size or SHA-256 differs after reading %d bytes", n)
		}
		return nil
	}
	cutSourceReads.Store(profile.prepublicationReadCut)
	err = verifyKernel(0)
	if profile.prepublicationReadCut {
		if !errors.Is(err, syscall.EIO) || cutSourceGETs.Load() == 0 {
			t.Fatal("expected interrupted kernel read after source proof", err)
		}
		var retained prepublicationProof
		if err = completionRead(sourceProofPath, &retained); err != nil || !reflect.DeepEqual(retained, sourceProof) {
			t.Fatal("original source proof lost after kernel read failure", err)
		}
		if retained, e := os.ReadFile(sourceManifestPath); e != nil || !reflect.DeepEqual(retained, snapshot) {
			t.Fatal("persisted source manifest differs after kernel read failure", e)
		}
		if fresh, e := largeStockManifestBytes(ctx, state); e != nil || !reflect.DeepEqual(fresh, snapshot) {
			t.Fatal("source manifest changed after kernel read failure", e)
		}
		if _, e := os.Stat(release); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("completion callback released despite kernel read failure", e)
		}
		if e := q.locked(ctx, func() error {
			job, e := q.readJob(meta.InfoHash)
			if e == nil && (job.State != "registered" || job.Attempts != 0) {
				return errors.New("publication started after failed kernel proof")
			}
			return e
		}); e != nil {
			t.Fatal(e)
		}
		t.Logf("LARGE_LIFECYCLE_SOURCE_PROOF_RETAINED sources=%d source_bytes=%d denied_gets=%d",
			len(retained.Sources), retained.SourceBytes, cutSourceGETs.Load())
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	logSpend("independent_sources_and_kernel_verified")
	held, err = os.Open(mnt + "/" + largeStockName)
	if err != nil {
		t.Fatal(err)
	}
	oldFD := make([]byte, 32768)
	if _, err = held.ReadAt(oldFD, 0); err != nil {
		t.Fatal(err)
	}
	if cloud != nil && profile.quotaCapacityIncrease != 0 {
		cloud.mu.Lock()
		cloud.quotaBytes += profile.quotaCapacityIncrease
		cloud.mu.Unlock()
	}
	ordinaryExclusiveBytes(t, release, []byte("release"))
	var gcTx completionGCTx
	var purgeTx completionPurgeTx
	lastGC, lastPurge := "", ""
	for {
		gcs, err := filepath.Glob(queue + "/gc-tx-*.json")
		if err != nil || len(gcs) > 1 {
			t.Fatal("GC tx scope", err)
		}
		pts, err := filepath.Glob(queue + "/purge-tx-*.json")
		if err != nil || len(pts) > 1 {
			t.Fatal("purge tx scope", err)
		}
		if len(gcs) == 1 {
			if e := completionRead(gcs[0], &gcTx); e != nil {
				t.Fatal(e)
			}
			if len(gcTx.Plan.Files) != 1 || !sameLargeLifecycleSources(gcTx.Plan.Files[0].Sources, sources) || gcTx.Plan.SourceBytes != int64(len(sources))*tier.block {
				t.Fatalf("automatic GC differs from independent sources: before=%d after=%d files=%d bytes_before=%d bytes_after=%d", len(sources), gcTx.Plan.SourceObjects, len(gcTx.Plan.Files), int64(len(sources))*tier.block, gcTx.Plan.SourceBytes)
			}
			// The executor first saves a prepared plan, then the owner binds
			// its policy before any attempt. Polling can see either snapshot.
			unboundPreparation := gcTx.OwnedPolicySHA256 == "" && gcTx.Phase == "prepared" && len(gcTx.Attempts) == 0
			if gcTx.OwnedPolicySHA256 != gcSHA && !unboundPreparation {
				t.Fatal("automatic GC is missing the reviewed owner policy")
			}
		}
		if len(pts) == 1 {
			if e := completionRead(pts[0], &purgeTx); e != nil {
				t.Fatal(e)
			}
			if !sameLargeLifecycleSources(purgeTx.Plan.Sources, sources) {
				t.Fatal("purge escaped original sources")
			}
		}
		if gcTx.Phase != "" && gcTx.Phase != lastGC {
			lastGC = gcTx.Phase
			logSpend("gc_" + lastGC)
		}
		if purgeTx.Phase != "" && purgeTx.Phase != lastPurge {
			lastPurge = purgeTx.Phase
			logSpend("purge_" + lastPurge)
		}
		if gcTx.Phase == "complete" && purgeTx.Phase == "complete" && q.gcFence(ctx) == nil {
			break
		}
		wait("automatic final/GC/purge")
	}
	if len(gcTx.Attempts) != len(sources) || len(purgeTx.Attempts) != len(sources) || !purgeTx.QuotaObserved || purgeTx.QuotaAfter.AvailableBytes-purgeTx.QuotaBefore.AvailableBytes != gcTx.Plan.SourceBytes {
		t.Fatal("exact automatic quota/effects proof")
	}
	for _, states := range []map[string]string{gcTx.Attempts, purgeTx.Attempts} {
		for _, state := range states {
			if state != "confirmed" {
				t.Fatal("unknown POST retained")
			}
		}
	}
	currentFD := make([]byte, len(oldFD))
	if _, err = held.ReadAt(currentFD, 0); err != nil || !reflect.DeepEqual(currentFD, oldFD) {
		t.Fatal("old FD changed", err)
	}
	stock.stop(t)
	stop()
	if mounts != 1 {
		t.Fatal("RW owner was replaced")
	}
	final := gcTx.Plan.Files[0].Final
	if final.Key != "files/"+largeStockName || final.SHA256 != wantSHA || final.Identity.Size != tier.size || final.Identity.ID <= 0 || identities[final.Identity.ID] {
		t.Fatal("ordinary final binding differs")
	}
	pending, e := sdk.ListSandboxPendingUploads(root, journal)
	if e != nil || len(pending) != 0 {
		t.Fatal("pending upload evidence", e)
	}
	ordinary, e := client.Find(ctx, root+"/"+final.Key)
	if e != nil || ordinary.ID != final.Identity.ID || ordinary.Bytes != tier.size {
		t.Fatal("ordinary SDK final identity", e)
	}
	var download sdk.DownloadResponse
	if ordinary.DownloadURL != "" {
		download, e = client.DownloadURL(ctx, ordinary.DownloadURL, 0)
	} else {
		download, e = client.Download(ctx, ordinary.ID, 0)
	}
	if e != nil {
		t.Fatal(e)
	}
	full := sha256.New()
	n, e := io.CopyBuffer(full, io.LimitReader(download.Body, tier.size+1), make([]byte, 256<<10))
	closed = download.Body.Close()
	if e != nil || closed != nil || n != tier.size || hex.EncodeToString(full.Sum(nil)) != wantSHA {
		t.Fatal("normal SDK final full SHA", e, closed)
	}
	fresh, e := client.Find(ctx, root+"/"+final.Key)
	if e != nil || fresh.ID != ordinary.ID || fresh.Bytes != ordinary.Bytes || !sameLifecycleRevision(ordinary, fresh) {
		t.Fatal("ordinary SDK final changed on close", e)
	}
	coldReadStart := 0
	if cloud != nil {
		cloud.mu.Lock()
		coldReadStart = cloud.finalReads
		if profile.coldRangeCut {
			cloud.coldCutFinalID = ordinary.ID
		}
		cloud.mu.Unlock()
	}
	mount(true)
	coldBufferOffset := 0
	if profile.revisionCache {
		// An unaligned destination makes direct FUSE reads split off a
		// short fragment when the kernel reaches its page limit.
		coldBufferOffset = 37
	}
	if profile.coldReadTiming {
		var output pendingDiagnosticLog
		func() {
			old := log.Writer()
			log.SetOutput(&output)
			defer log.SetOutput(old)
			delayColdRange.Store(true)
			if err := verifyKernel(coldBufferOffset); err != nil {
				t.Fatal(err)
			}
		}()
		rows := regexp.MustCompile(`CHUNKFS_SLOW_PUBLISHED_READ [^\n]*range_open_ms=(\d+)`).FindAllStringSubmatch(output.String(), -1)
		measured := false
		for _, row := range rows {
			ms, err := strconv.Atoi(row[1])
			if err == nil && ms >= 2300 {
				measured = true
				break
			}
		}
		if !measured || delayColdRange.Load() {
			t.Fatal("cold FUSE did not identify the delayed range open")
		}
		t.Log("LARGE_LIFECYCLE_COLD_RANGE_TIMING_PASS")
	} else if err := verifyKernel(coldBufferOffset); err != nil {
		t.Fatal(err)
	}
	write, e := os.OpenFile(mnt+"/"+largeStockName, os.O_WRONLY, 0)
	if write != nil {
		write.Close()
	}
	if !errors.Is(e, syscall.EROFS) {
		t.Fatal("cold EROFS", e)
	}
	stop()
	if profile.revisionCache && cloud != nil {
		cloud.mu.Lock()
		coldGETs := cloud.finalReads - coldReadStart
		coldCutGETs := cloud.coldCutGETs
		cloud.mu.Unlock()
		if coldGETs < 1 || coldGETs > int(tier.size/(1<<20))*3+8 {
			t.Fatal("cold kernel did not share revision-backed payload windows", coldGETs)
		}
		if profile.coldRangeCut {
			if coldCutGETs != 2 {
				t.Fatal("cold FUSE window must recover with one repeat GET", coldCutGETs)
			}
			t.Logf("LARGE_LIFECYCLE_COLD_RANGE_RETRY_PASS range=%s attempts=%d", v96ColdCutRange, coldCutGETs)
		}
		t.Logf("LARGE_LIFECYCLE_COLD_REVISION_CACHE_PASS bytes=%d payload_gets=%d", tier.size, coldGETs)
	}
	sample()
	logSpend("cold_complete")
	afterQuota, e := reader.ReadQuota(ctx)
	if e != nil {
		t.Fatal("read terminal quota", e)
	}
	if e = completionCrashWrite(base+"/quota-after.json", afterQuota); e != nil {
		t.Fatal("persist terminal quota", e)
	}
	capacityDelta, e := lifecycleQuotaCapacityDelta(beforeQuota, purgeTx.QuotaBefore, purgeTx.QuotaAfter, afterQuota, tier.size, gcTx.Plan.SourceBytes)
	if e != nil {
		t.Fatal(e)
	}
	var after struct {
		Blocks  map[string]chunkfs.BlockRef
		Retired []chunkfs.BlockRef
		Records []chunkfs.Record
		Pending json.RawMessage
		Final   *chunkfs.FinalRecord
	}
	raw, e = largeStockManifestBytes(ctx, state)
	if e != nil || json.Unmarshal(raw, &after) != nil || len(after.Blocks)+len(after.Retired)+len(after.Records) != 0 || after.Final == nil || !after.Final.GCDone {
		t.Fatal("cold final-only manifest", e)
	}
	ledger, e := os.ReadFile(state + "/transfer-budget.json")
	if e != nil {
		t.Fatal(e)
	}
	var account struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}
	if json.Unmarshal(ledger, &account) != nil || account.Version != 1 || account.Scope != root || account.MaximumBytes != tier.ledger || account.ReservedBytes < reserveBytes || account.ReservedBytes > tier.ledger || account.AttemptedOps < reserveOps || account.AttemptedOps > chunkfs.MaxLiveTransferOps {
		t.Fatal("observer prepayment or cumulative ledger lost")
	}
	if cloud != nil {
		cloud.mu.Lock()
		correct := cloud.deletes == len(sources) && cloud.purges == len(sources)
		cloud.mu.Unlock()
		if !correct || capacityDelta != profile.quotaCapacityIncrease {
			t.Fatal("mock effect counts or capacity change differ")
		}
	}
	result := map[string]any{
		"real_provider": live, "stock": true, "uninterrupted_rw_owners": 1,
		"file_bytes": tier.size, "sha256": wantSHA, "source_objects": len(sources),
		"source_bytes": gcTx.Plan.SourceBytes, "gc_confirmed": len(gcTx.Attempts),
		"purge_confirmed": len(purgeTx.Attempts), "quota_net_used_bytes": afterQuota.UsedBytes - beforeQuota.UsedBytes,
		"quota_window_recorded": true, "quota_capacity_delta_bytes": capacityDelta, "prepublication_manifest_recorded": true,
		"normal_sdk_full_sha": true, "cold_full_kernel_sha": true,
		"cold_erofs": true, "old_fd": true, "seed_disk_bytes": 0, "prepaid_observer_bytes": reserveBytes,
		"prepaid_observer_ops": reserveOps, "ledger": json.RawMessage(ledger),
		"sampled_state_peak": peakState, "memory_peak_bytes": stockCgroupMemoryPeak(),
	}
	if e = completionCrashWrite(base+"/result.json", result); e != nil {
		t.Fatal(e)
	}
	t.Logf("LARGE_ONE_OWNER_STOCK_FINAL_GC_PURGE_COLD_PASS bytes=%d sources=%d real=%t", tier.size, len(sources), live)
}

func sameLifecycleRevision(a, b sdk.Entry) bool {
	return (a.ChangedAt == "" || a.ChangedAt == b.ChangedAt) && (a.CreatedAt == "" || a.CreatedAt == b.CreatedAt)
}

func sameLargeLifecycleSources(a, b []completionGCObject) bool {
	if len(a) != len(b) {
		return false
	}
	left, right := map[string]completionGCObject{}, map[string]completionGCObject{}
	for _, s := range a {
		left[s.Key] = s
	}
	for _, s := range b {
		right[s.Key] = s
	}
	return len(left) == len(a) && len(right) == len(b) && reflect.DeepEqual(left, right)
}
