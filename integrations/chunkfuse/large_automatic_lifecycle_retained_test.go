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
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// retainedLifecyclePlan is an external, one-use admission for continuing an
// independently inventoried copy of an interrupted one-owner lifecycle. The
// original actor is never a continuation branch. The plan pins every durable
// input which can authorize uploads, publication, GC or purge.
type retainedLifecyclePlan struct {
	Version                                                                    int
	Base, WorkingCopy, Scope, InfoHash                                         string
	TreeSHA256, ManifestSHA256, LedgerSHA256, QueueIdentitySHA256, JobSHA256   string
	BindingSHA256, TorrentSHA256, ResumeSHA256                                 string
	ClientSettingsSHA256, ClientBandwidthSHA256, ClientStatsSHA256             string
	OwnerSHA256                                                                string
	CleanupLedgerSHA256, PurgeLedgerSHA256, ClaimAuditSHA256, KernelReadSHA256 string
	ReservedBytes                                                              int64
	AttemptedOps                                                               uint64
	MaximumSeedBytes                                                           int64
}

const (
	retainedLifecycleInitialSources = 591
	retainedLifecycleBlockBytes     = 4 << 20
)

func (p retainedLifecyclePlan) validShape() bool {
	validSHA := func(v string) bool { return len(v) == 64 && !errStringHex(v) }
	if p.Version != 1 || !regexp.MustCompile(`^/_go_sberdisk_rwtest_v151lifecycle_[a-f0-9]{16}$`).MatchString(p.Scope) ||
		!regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(p.InfoHash) || !filepath.IsAbs(p.Base) || !filepath.IsAbs(p.WorkingCopy) ||
		filepath.Clean(p.Base) != p.Base || filepath.Clean(p.WorkingCopy) != p.WorkingCopy || p.Base == p.WorkingCopy ||
		p.ReservedBytes <= 0 || p.ReservedBytes >= chunkfs.MaxLiveTransferBudget || p.AttemptedOps == 0 ||
		p.MaximumSeedBytes < 64<<20 || p.MaximumSeedBytes > 1<<30 {
		return false
	}
	for _, v := range []string{p.TreeSHA256, p.ManifestSHA256, p.LedgerSHA256, p.QueueIdentitySHA256, p.JobSHA256, p.BindingSHA256, p.TorrentSHA256,
		p.ResumeSHA256, p.ClientSettingsSHA256, p.ClientBandwidthSHA256, p.ClientStatsSHA256,
		p.OwnerSHA256, p.CleanupLedgerSHA256, p.PurgeLedgerSHA256, p.ClaimAuditSHA256, p.KernelReadSHA256} {
		if !validSHA(v) {
			return false
		}
	}
	return true
}

func TestRetainedLifecyclePlanShapeRejectsUnboundedOrIncompleteAdmission(t *testing.T) {
	p := retainedLifecyclePlan{Version: 1, Base: "/private/original", WorkingCopy: "/private/copy",
		Scope: "/_go_sberdisk_rwtest_v151lifecycle_0123456789abcdef", InfoHash: "0123456789abcdef0123456789abcdef01234567",
		ReservedBytes: 1, AttemptedOps: 1, MaximumSeedBytes: 512 << 20}
	for i, target := range []*string{&p.TreeSHA256, &p.ManifestSHA256, &p.LedgerSHA256, &p.QueueIdentitySHA256, &p.JobSHA256, &p.BindingSHA256, &p.TorrentSHA256,
		&p.ResumeSHA256, &p.ClientSettingsSHA256, &p.ClientBandwidthSHA256, &p.ClientStatsSHA256,
		&p.OwnerSHA256, &p.CleanupLedgerSHA256, &p.PurgeLedgerSHA256, &p.ClaimAuditSHA256, &p.KernelReadSHA256} {
		*target = fmt.Sprintf("%064x", i+1)
	}
	if !p.validShape() {
		t.Fatal("bounded retained admission rejected")
	}
	for _, mutate := range []func(*retainedLifecyclePlan){
		func(v *retainedLifecyclePlan) { v.Version++ },
		func(v *retainedLifecyclePlan) { v.Base = v.WorkingCopy },
		func(v *retainedLifecyclePlan) { v.Scope = "/personal" },
		func(v *retainedLifecyclePlan) { v.LedgerSHA256 = "bad" },
		func(v *retainedLifecyclePlan) { v.ReservedBytes = chunkfs.MaxLiveTransferBudget },
		func(v *retainedLifecyclePlan) { v.MaximumSeedBytes = (1 << 30) + 1 },
	} {
		bad := p
		mutate(&bad)
		if bad.validShape() {
			t.Fatal("unsafe retained lifecycle admission accepted")
		}
	}
}

func readRetainedLifecyclePlan(t *testing.T) retainedLifecyclePlan {
	t.Helper()
	name, planSHA := os.Getenv("SBERDISK_RETAINED_LIFECYCLE_PLAN_FILE"), os.Getenv("SBERDISK_RETAINED_LIFECYCLE_PLAN_SHA256")
	var p retainedLifecyclePlan
	if name == "" || completionRead(name, &p) != nil || !p.validShape() || stockSHA256(t, name, 16<<10) != planSHA {
		t.Fatal("exact retained lifecycle plan required")
	}
	return p
}

func TestRetainedLargeAutomaticLifecycle1GiBRealProvider(t *testing.T) {
	if os.Getenv("SBERDISK_RETAINED_LIFECYCLE_1G") != "1" {
		t.Skip("explicit retained one-owner 1 GiB lifecycle continuation")
	}
	for _, name := range []string{"SBERDISK_APPROVE_LIVE_WRITES", "SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_OWNED_PURGE"} {
		if os.Getenv(name) != "1" {
			t.Fatal("independent owned lifecycle approvals required")
		}
	}
	runRetainedLargeAutomaticLifecycle(t, readRetainedLifecyclePlan(t))
}

func TestRetainedLargeAutomaticLifecycle1GiBCheckpointPreflight(t *testing.T) {
	if os.Getenv("SBERDISK_RETAINED_LIFECYCLE_PREFLIGHT") != "1" {
		t.Skip("explicit local retained lifecycle checkpoint preflight")
	}
	plan := readRetainedLifecyclePlan(t)
	baseInfo, baseErr := os.Stat(plan.Base)
	copyInfo, copyErr := os.Stat(plan.WorkingCopy)
	if baseErr != nil || copyErr != nil || !os.SameFile(baseInfo, copyInfo) || privateDir(plan.WorkingCopy) != nil {
		t.Fatal("retained lifecycle requires the reviewed copy bind-mounted at its original path")
	}
	if exec.Command("mountpoint", "-q", filepath.Join(plan.Base, "mnt")).Run() == nil {
		t.Fatal("retained lifecycle checkpoint is already mounted")
	}
	q, err := openCompletionQueue(filepath.Join(plan.Base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	meta, raw := retainedLifecycleCheckpoint(t, q, plan)
	addr, err := retainedStockSeedAddress(raw)
	if err != nil {
		t.Fatal(err)
	}
	retainedLifecycleSeedSHA(t, "http://"+addr, raw)
	if stockSHA256(t, currentCompletionCLI(t, true), 128<<20) != plan.OwnerSHA256 {
		t.Fatal("retained production owner binary differs")
	}
	gc, purge := retainedLifecyclePolicyLedgers(t, q, plan)
	if meta.InfoHash != plan.InfoHash || gc.Policy.Owned == nil || purge.Policy.GCPolicySHA256 != gc.PolicySHA256 {
		t.Fatal("retained lifecycle local preflight differs")
	}
	t.Logf("RETAINED_LIFECYCLE_CHECKPOINT_PREFLIGHT_PASS info_hash=%s refs=591 records=6112 ledger_bytes=%d ledger_ops=%d cloud_requests=0 writer=false", meta.InfoHash, plan.ReservedBytes, plan.AttemptedOps)
}

func runRetainedLargeAutomaticLifecycle(t *testing.T, plan retainedLifecyclePlan) {
	t.Helper()
	for _, name := range []string{"transmission-cli", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatal("native dependency missing", name)
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Fatal("kernel FUSE unavailable", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	_, token := stockLivePaths(t, "SBERDISK_RETAINED_LIFECYCLE")
	base, root := plan.Base, plan.Scope
	state, queue, journal, mnt := base+"/state", base+"/queue", base+"/journal", base+"/mnt"
	baseInfo, baseErr := os.Stat(base)
	copyInfo, copyErr := os.Stat(plan.WorkingCopy)
	if baseErr != nil || copyErr != nil || !os.SameFile(baseInfo, copyInfo) || privateDir(plan.WorkingCopy) != nil {
		t.Fatal("retained lifecycle requires the reviewed copy bind-mounted at its original path")
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	meta, raw := retainedLifecycleCheckpoint(t, q, plan)
	if meta.InfoHash != plan.InfoHash {
		t.Fatal("retained info hash differs")
	}
	artifacts := filepath.Join(base, "retained-lifecycle-resume-01")
	work := filepath.Join(artifacts, "stock")
	for _, dir := range []string{artifacts, work} {
		if err = os.Mkdir(dir, 0700); err != nil {
			t.Fatal("retained lifecycle action already consumed", err)
		}
	}
	cleanupPolicy, purgePolicy := retainedLifecyclePolicies(t, q, plan, artifacts)
	cli := currentCompletionCLI(t, true)
	if stockSHA256(t, cli, 128<<20) != plan.OwnerSHA256 {
		t.Fatal("retained production owner binary differs")
	}
	client, err := sdk.New(privateJSONCredentials{path: token})
	if err != nil {
		t.Fatal(err)
	}
	if err = client.ProfileReachable(ctx); err != nil {
		t.Fatal("verified TLS profile", err)
	}
	reader, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, 4<<20, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	beforeQuota, err := reader.ReadQuota(ctx)
	if err != nil || beforeQuota.AvailableBytes < 2<<30 {
		t.Fatal("retained quota preflight", err)
	}
	common := []string{"-backend=sberdisk", "-multi", "-state=" + state, "-completion-queue=" + queue, "-mountpoint=" + mnt,
		"-sandbox-root=" + root, "-sdk-journal-dir=" + journal, "-token-file=" + token,
		"-block-bytes=" + strconv.FormatInt(4<<20, 10), "-stage-max-bytes=" + strconv.FormatInt(192<<20, 10),
		"-total-stage-max-bytes=" + strconv.FormatInt(196<<20, 10), "-max-live-file-bytes=" + strconv.FormatInt(1<<30, 10),
		"-max-live-transfer-bytes=" + strconv.FormatInt(chunkfs.MaxLiveTransferBudget, 10), "-network-max-requests=4", "-network-rate-mibps=8",
		"-approve-live-writes", "-approve-live-cleanup", "-approve-chunk-delete", "-approve-trash-purge",
		"-completion-cleanup-policy=" + cleanupPolicy.path, "-completion-cleanup-policy-sha256=" + cleanupPolicy.sha,
		"-completion-purge-policy=" + purgePolicy.path, "-completion-purge-policy-sha256=" + purgePolicy.sha}
	seed := largeStockSeed{size: largeStock1GiBFourMiB.size}
	var served atomic.Int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/announce":
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
		case "/" + largeStockName:
			w = &boundedRetainedSeedWriter{ResponseWriter: w, maximum: plan.MaximumSeedBytes, served: &served}
			http.ServeContent(w, r, largeStockName, time.Time{}, io.NewSectionReader(seed, 0, seed.size))
		default:
			http.NotFound(w, r)
		}
	})
	server := startRetainedStockWebseed(t, raw, handler)
	defer server.Close()
	wantSHA := retainedLifecycleSeedSHA(t, server.URL, raw)
	ownerDone, stopOwner := startLargeStockOwner(t, ctx, cli, mnt, artifacts+"/owner.log", common)
	defer stopOwner()
	stock, entered, release := launchRegisteredStock(t, ctx, work, base+"/stock/source.torrent", base+"/stock/client", mnt, q, cli, 0, true)
	defer stock.stop(t)
	waitRetainedLifecycle(t, ctx, ownerDone, stock, artifacts+"/owner.log", func() bool {
		_, e := os.Stat(entered)
		return e == nil
	}, "stock verification and missing transfer")
	seedBytes := served.Load()
	if seedBytes <= 0 || seedBytes > plan.MaximumSeedBytes {
		t.Fatal("retained webseed accounting escaped plan", seedBytes)
	}
	sources, sourceBytes, manifestSHA := retainedLifecycleSources(t, ctx, state, root, journal, reader)
	verifyRetainedLifecycleKernel(t, mnt, largeStock1GiBFourMiB.size, wantSHA)
	held, err := os.Open(mnt + "/" + largeStockName)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	oldFD := make([]byte, 32768)
	if _, err = held.ReadAt(oldFD, 0); err != nil {
		t.Fatal(err)
	}
	snapshot, err := largeStockManifestBytes(ctx, state)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(snapshot)) != manifestSHA {
		t.Fatal("retained source manifest changed before completion", err)
	}
	if err = completionCrashWrite(artifacts+"/source-proof.json", map[string]any{
		"scope": root, "info_hash": meta.InfoHash, "manifest_sha256": manifestSHA,
		"final_key": "files/" + largeStockName, "final_sha256": wantSHA, "sources": sources,
	}); err != nil {
		t.Fatal(err)
	}
	ordinaryExclusiveBytes(t, release, []byte("release"))
	gcTx, purgeTx := waitRetainedLifecycleCleanup(t, ctx, ownerDone, stock, q, queue, sources)
	if len(gcTx.Attempts) != len(sources) || len(purgeTx.Attempts) != len(sources) || !purgeTx.QuotaObserved ||
		purgeTx.QuotaAfter.AvailableBytes-purgeTx.QuotaBefore.AvailableBytes != sourceBytes {
		t.Fatal("retained cleanup exact effects differ")
	}
	for _, attempts := range []map[string]string{gcTx.Attempts, purgeTx.Attempts} {
		for _, state := range attempts {
			if state != "confirmed" {
				t.Fatal("unknown cleanup POST retained")
			}
		}
	}
	currentFD := make([]byte, len(oldFD))
	if _, err = held.ReadAt(currentFD, 0); err != nil || !bytes.Equal(currentFD, oldFD) {
		t.Fatal("open file changed across publication and cleanup", err)
	}
	if err = held.Close(); err != nil {
		t.Fatal(err)
	}
	stock.stop(t)
	stopOwner()
	final := gcTx.Plan.Files[0].Final
	if final.Key != "files/"+largeStockName || final.SHA256 != wantSHA || final.Identity.Size != largeStock1GiBFourMiB.size {
		t.Fatal("retained final binding differs")
	}
	verifyRetainedLifecycleSDKFinal(t, ctx, client, root, final)
	verifyRetainedLifecycleCold(t, ctx, cli, common, mnt, artifacts, wantSHA)
	afterQuota, err := reader.ReadQuota(ctx)
	initialSourceBytes := int64(retainedLifecycleInitialSources) * retainedLifecycleBlockBytes
	if err != nil || afterQuota.UsedBytes-beforeQuota.UsedBytes != largeStock1GiBFourMiB.size-initialSourceBytes {
		t.Fatal("retained lifecycle quota delta differs", err)
	}
	manifestRaw, err := largeStockManifestBytes(ctx, state)
	if err != nil {
		t.Fatal(err)
	}
	var after struct {
		Blocks  map[string]chunkfs.BlockRef
		Retired []chunkfs.BlockRef
		Records []chunkfs.Record
		Pending json.RawMessage
		Final   *chunkfs.FinalRecord
	}
	if json.Unmarshal(manifestRaw, &after) != nil || len(after.Blocks)+len(after.Retired)+len(after.Records) != 0 || after.Final == nil || !after.Final.GCDone || string(after.Pending) != "null" {
		t.Fatal("retained lifecycle did not finish final-only")
	}
	ledgerRaw, err := os.ReadFile(state + "/transfer-budget.json")
	if err != nil {
		t.Fatal(err)
	}
	var ledger struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}
	if json.Unmarshal(ledgerRaw, &ledger) != nil || ledger.Version != 1 || ledger.Scope != root || ledger.MaximumBytes != chunkfs.MaxLiveTransferBudget ||
		ledger.ReservedBytes < plan.ReservedBytes || ledger.ReservedBytes > ledger.MaximumBytes || ledger.AttemptedOps < plan.AttemptedOps {
		t.Fatal("retained cumulative ledger lost")
	}
	if err = completionCrashWrite(artifacts+"/result.json", map[string]any{"real_provider": true, "retained_checkpoint": true,
		"file_bytes": largeStock1GiBFourMiB.size, "sha256": final.SHA256, "prepublication_manifest_sha256": manifestSHA,
		"source_objects": len(sources), "source_bytes": sourceBytes, "initial_source_bytes": initialSourceBytes,
		"gc_confirmed": len(gcTx.Attempts), "purge_confirmed": len(purgeTx.Attempts),
		"quota_delta_used_bytes": afterQuota.UsedBytes - beforeQuota.UsedBytes, "seed_bytes": seedBytes, "normal_sdk_full_sha": true,
		"cold_full_kernel_sha": true, "cold_erofs": true, "old_fd": true, "ledger": json.RawMessage(ledgerRaw), "memory_peak_bytes": stockCgroupMemoryPeak()}); err != nil {
		t.Fatal(err)
	}
	t.Logf("RETAINED_LARGE_ONE_OWNER_FINAL_GC_PURGE_COLD_PASS bytes=%d sources=%d seed_bytes=%d", largeStock1GiBFourMiB.size, len(sources), seedBytes)
}

func retainedLifecycleSeedSHA(t *testing.T, url string, raw []byte) string {
	t.Helper()
	regenerated, sha := largeStockMetainfo(t, url, largeStockName, largeStockSeed{size: largeStock1GiBFourMiB.size})
	if !bytes.Equal(regenerated, raw) {
		t.Fatal("retained virtual seed does not reproduce the original torrent")
	}
	return sha
}

type boundedRetainedSeedWriter struct {
	http.ResponseWriter
	maximum int64
	served  *atomic.Int64
}

func (w *boundedRetainedSeedWriter) Write(p []byte) (int, error) {
	amount := int64(len(p))
	for {
		prior := w.served.Load()
		if amount > w.maximum-prior {
			return 0, chunkfs.ErrBudget
		}
		if w.served.CompareAndSwap(prior, prior+amount) {
			break
		}
	}
	n, err := w.ResponseWriter.Write(p)
	w.served.Add(int64(n) - amount)
	return n, err
}

type retainedPolicyFile struct{ path, sha string }

func retainedLifecyclePolicies(t *testing.T, q *completionQueue, plan retainedLifecyclePlan, artifacts string) (retainedPolicyFile, retainedPolicyFile) {
	t.Helper()
	gc, purge := retainedLifecyclePolicyLedgers(t, q, plan)
	gcRaw, err := cleanupPolicyBytes(gc.Policy)
	if err != nil {
		t.Fatal(err)
	}
	purgeRaw, err := ownerPurgePolicyBytes(purge.Policy)
	if err != nil {
		t.Fatal(err)
	}
	gp, pp := artifacts+"/gc-policy.json", artifacts+"/purge-policy.json"
	ordinaryExclusiveBytes(t, gp, gcRaw)
	ordinaryExclusiveBytes(t, pp, purgeRaw)
	return retainedPolicyFile{gp, gc.PolicySHA256}, retainedPolicyFile{pp, purge.PolicySHA256}
}

func retainedLifecyclePolicyLedgers(t *testing.T, q *completionQueue, plan retainedLifecyclePlan) (ownedCleanupLedger, ownerPurgeLedger) {
	t.Helper()
	var gc ownedCleanupLedger
	var purge ownerPurgeLedger
	gcPath, purgePath := filepath.Join(q.dir, ownedCleanupLedgerName), filepath.Join(q.dir, ownerPurgeLedgerName)
	if stockSHA256(t, gcPath, 4<<20) != plan.CleanupLedgerSHA256 || stockSHA256(t, purgePath, 4<<20) != plan.PurgeLedgerSHA256 ||
		completionRead(gcPath, &gc) != nil || completionRead(purgePath, &purge) != nil || !gc.valid() || !purge.valid() ||
		len(gc.Admissions) != 0 || len(purge.Admissions) != 0 || gc.Policy.Owned == nil ||
		gc.Policy.Owned.Scope != plan.Scope || gc.Policy.Owned.State != plan.Base+"/state" || gc.Policy.Owned.Queue != plan.Base+"/queue" ||
		!reflect.DeepEqual(purge.Policy.Owned, *gc.Policy.Owned) || purge.Policy.GCPolicySHA256 != gc.PolicySHA256 {
		t.Fatal("retained lifecycle policies differ from empty reviewed admission")
	}
	return gc, purge
}

func retainedLifecycleCheckpoint(t *testing.T, q *completionQueue, plan retainedLifecyclePlan) (completionTorrent, []byte) {
	t.Helper()
	paths := []struct {
		want  string
		file  string
		limit int64
	}{
		{plan.TreeSHA256, filepath.Join(plan.Base, "state/tree.json"), 4 << 20},
		{plan.ManifestSHA256, filepath.Join(plan.Base, "state/volumes/ea9a8b14ecf7e6f992167f8e09df004b/manifest.json"), 8 << 20},
		{plan.LedgerSHA256, filepath.Join(plan.Base, "state/transfer-budget.json"), 4096},
		{plan.QueueIdentitySHA256, filepath.Join(q.dir, "identity.json"), 4096},
		{plan.JobSHA256, filepath.Join(q.dir, plan.InfoHash+".job"), 1 << 20},
		{plan.BindingSHA256, filepath.Join(q.dir, "binding.json"), 4096},
		{plan.TorrentSHA256, filepath.Join(plan.Base, "stock/source.torrent"), 1 << 20},
		{plan.TorrentSHA256, filepath.Join(plan.Base, "stock/client/torrents", plan.InfoHash+".torrent"), 1 << 20},
		{plan.ResumeSHA256, filepath.Join(plan.Base, "stock/client/resume", plan.InfoHash+".resume"), 1 << 20},
		{plan.ClientSettingsSHA256, filepath.Join(plan.Base, "stock/client/settings.json"), 16 << 10},
		{plan.ClientBandwidthSHA256, filepath.Join(plan.Base, "stock/client/bandwidth-groups.json"), 16 << 10},
		{plan.ClientStatsSHA256, filepath.Join(plan.Base, "stock/client/stats.json"), 16 << 10},
		{plan.ClaimAuditSHA256, filepath.Join(plan.Base, "claim-audit-result.json"), 64 << 10},
		{plan.KernelReadSHA256, filepath.Join(plan.Base, "kernel-read-v2-result.json"), 64 << 10},
	}
	for _, item := range paths {
		if stockSHA256(t, item.file, item.limit) != item.want {
			t.Fatal("retained checkpoint file differs", item.file)
		}
	}
	clientDir := filepath.Join(plan.Base, "stock/client")
	wantInventory := map[string]bool{".": true, "bandwidth-groups.json": true, "blocklists": true, "resume": true,
		"resume/" + plan.InfoHash + ".resume": true, "settings.json": true, "stats.json": true, "torrents": true,
		"torrents/" + plan.InfoHash + ".torrent": true}
	seen := map[string]bool{}
	if err := filepath.WalkDir(clientDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(clientDir, path)
		if err != nil || !wantInventory[filepath.ToSlash(rel)] || entry.Type()&os.ModeSymlink != 0 {
			return chunkfs.ErrInvalid
		}
		seen[filepath.ToSlash(rel)] = true
		return nil
	}); err != nil || len(seen) != len(wantInventory) {
		t.Fatal("retained Transmission client inventory differs", err)
	}
	torrentRaw, err := os.ReadFile(filepath.Join(plan.Base, "stock/source.torrent"))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := parseCompletionTorrent(torrentRaw)
	if err != nil || meta.InfoHash != plan.InfoHash || meta.PieceLength != 256<<10 || len(meta.Files) != 1 || meta.Files[0] != (completionFile{largeStockName, largeStock1GiBFourMiB.size}) {
		t.Fatal("retained metainfo differs", err)
	}
	var job completionJob
	var binding completionBinding
	var budget struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}
	if completionRead(filepath.Join(q.dir, plan.InfoHash+".job"), &job) != nil || job.InfoHash != plan.InfoHash || job.State != "registered" || job.Attempts != 0 || len(job.Entries) != 0 || !bytes.Equal(job.Metainfo, torrentRaw) ||
		completionRead(filepath.Join(q.dir, "binding.json"), &binding) != nil || binding.Version != completionBindingVersion || binding.State != plan.Base+"/state" || binding.Mountpoint != plan.Base+"/mnt" || binding.Scope != plan.Scope || binding.Backend != "sberdisk" ||
		completionRead(filepath.Join(plan.Base, "state/transfer-budget.json"), &budget) != nil || budget.Version != 1 || budget.Scope != plan.Scope || budget.MaximumBytes != chunkfs.MaxLiveTransferBudget || budget.ReservedBytes != plan.ReservedBytes || budget.AttemptedOps != plan.AttemptedOps {
		t.Fatal("retained queue binding or cumulative ledger differs")
	}
	manifests, err := filepath.Glob(filepath.Join(plan.Base, "state/volumes/*/manifest.json"))
	if err != nil || len(manifests) != 1 || stockSHA256(t, manifests[0], 8<<20) != plan.ManifestSHA256 {
		t.Fatal("retained manifest set differs")
	}
	var manifest struct {
		Size, BlockBytes int64
		Blocks           map[string]chunkfs.BlockRef
		Retired          []chunkfs.BlockRef
		Records          []chunkfs.Record
		Pending, Final   json.RawMessage
	}
	// The hash pins the complete manifest. Decode only the fields inspected here.
	manifestRaw, err := os.ReadFile(manifests[0])
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(manifestRaw)) != plan.ManifestSHA256 ||
		json.Unmarshal(manifestRaw, &manifest) != nil || manifest.Size != largeStock1GiBFourMiB.size ||
		manifest.BlockBytes != retainedLifecycleBlockBytes || len(manifest.Blocks)+len(manifest.Retired) != retainedLifecycleInitialSources ||
		len(manifest.Records) != 6112 || string(manifest.Pending) != "null" || string(manifest.Final) != "null" {
		t.Fatal("retained recovered manifest differs")
	}
	if pending, err := sdk.ListSandboxPendingUploads(plan.Scope, filepath.Join(plan.Base, "journal")); err != nil || len(pending) != 0 {
		t.Fatal("retained SDK pending marker remains", err)
	}
	return meta, torrentRaw
}

func TestRetainedLifecycleCheckpointPinsRecoveredStateAndTransmissionClient(t *testing.T) {
	base := t.TempDir()
	for _, dir := range []string{"state/volumes/ea9a8b14ecf7e6f992167f8e09df004b", "queue", "journal", "stock/client/torrents", "stock/client/resume", "stock/client/blocklists"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := largeStockMetainfo(t, "http://127.0.0.1:32941", largeStockName, largeStockSeed{size: largeStock1GiBFourMiB.size})
	meta, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	scope := "/_go_sberdisk_rwtest_v151lifecycle_0123456789abcdef"
	state, queue := filepath.Join(base, "state"), filepath.Join(base, "queue")
	files := map[string][]byte{
		"state/tree.json":      []byte(`{"fixture":true}`),
		"stock/source.torrent": raw,
		"stock/client/torrents/" + meta.InfoHash + ".torrent": raw,
		"stock/client/resume/" + meta.InfoHash + ".resume":    []byte("pinned-resume"),
		"stock/client/settings.json":                          []byte(`{"dht-enabled":false}`),
		"stock/client/bandwidth-groups.json":                  []byte(`{}`),
		"stock/client/stats.json":                             []byte(`{}`),
		"claim-audit-result.json":                             []byte(`{"passed":true}`),
		"kernel-read-v2-result.json":                          []byte(`{"passed":true}`),
	}
	for name, data := range files {
		ordinaryExclusiveBytes(t, filepath.Join(base, name), data)
	}
	manifest := struct {
		VolumeID         string
		Size, BlockBytes int64
		Blocks           map[string]chunkfs.BlockRef
		Retired          []chunkfs.BlockRef
		Records          []chunkfs.Record
		Pending, Final   json.RawMessage
	}{VolumeID: "ea9a8b14ecf7e6f992167f8e09df004b", Size: largeStock1GiBFourMiB.size, BlockBytes: 4 << 20, Blocks: map[string]chunkfs.BlockRef{}, Records: make([]chunkfs.Record, 6112), Pending: json.RawMessage("null"), Final: json.RawMessage("null")}
	for i := 0; i < 591; i++ {
		manifest.Blocks[strconv.Itoa(i)] = chunkfs.BlockRef{Key: fmt.Sprintf("chunk/fixture/%d", i), SHA256: fmt.Sprintf("%064x", i+1)}
	}
	manifestPath := filepath.Join(state, "volumes/ea9a8b14ecf7e6f992167f8e09df004b/manifest.json")
	if err = completionCrashWrite(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	jobPath := filepath.Join(queue, meta.InfoHash+".job")
	if err = completionCrashWrite(jobPath, completionJob{Version: 1, InfoHash: meta.InfoHash, Metainfo: raw, State: "registered"}); err != nil {
		t.Fatal(err)
	}
	if err = completionCrashWrite(filepath.Join(queue, "binding.json"), completionBinding{Version: completionBindingVersion, State: state, Backend: "sberdisk", Scope: scope, Mountpoint: filepath.Join(base, "mnt"), GCProtocol: 3, PurgeProtocol: 2, OwnedCleanupProtocol: 1, OwnedPurgeProtocol: 1, PublicationProtocol: 1, PublicationPrefix: "files"}); err != nil {
		t.Fatal(err)
	}
	if err = completionCrashWrite(filepath.Join(queue, "identity.json"), map[string]any{"Version": 1}); err != nil {
		t.Fatal(err)
	}
	if err = completionCrashWrite(filepath.Join(state, "transfer-budget.json"), map[string]any{"Version": 1, "Scope": scope, "MaximumBytes": chunkfs.MaxLiveTransferBudget, "ReservedBytes": int64(1234), "AttemptedOps": uint64(7)}); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	p := retainedLifecyclePlan{Version: 1, Base: base, WorkingCopy: base + "-copy", Scope: scope, InfoHash: meta.InfoHash,
		TreeSHA256: stockSHA256(t, filepath.Join(state, "tree.json"), 4<<20), ManifestSHA256: stockSHA256(t, manifestPath, 8<<20),
		LedgerSHA256: stockSHA256(t, filepath.Join(state, "transfer-budget.json"), 4096), QueueIdentitySHA256: stockSHA256(t, filepath.Join(queue, "identity.json"), 4096),
		JobSHA256: stockSHA256(t, jobPath, 1<<20), BindingSHA256: stockSHA256(t, filepath.Join(queue, "binding.json"), 4096),
		TorrentSHA256: stockSHA256(t, filepath.Join(base, "stock/source.torrent"), 1<<20), ResumeSHA256: stockSHA256(t, filepath.Join(base, "stock/client/resume", meta.InfoHash+".resume"), 1<<20),
		ClientSettingsSHA256: stockSHA256(t, filepath.Join(base, "stock/client/settings.json"), 16<<10), ClientBandwidthSHA256: stockSHA256(t, filepath.Join(base, "stock/client/bandwidth-groups.json"), 16<<10), ClientStatsSHA256: stockSHA256(t, filepath.Join(base, "stock/client/stats.json"), 16<<10),
		OwnerSHA256:      fmt.Sprintf("%064x", 3),
		ClaimAuditSHA256: stockSHA256(t, filepath.Join(base, "claim-audit-result.json"), 64<<10), KernelReadSHA256: stockSHA256(t, filepath.Join(base, "kernel-read-v2-result.json"), 64<<10),
		CleanupLedgerSHA256: fmt.Sprintf("%064x", 1), PurgeLedgerSHA256: fmt.Sprintf("%064x", 2), ReservedBytes: 1234, AttemptedOps: 7, MaximumSeedBytes: 512 << 20}
	if !p.validShape() {
		t.Fatal("fixture admission shape")
	}
	got, gotRaw := retainedLifecycleCheckpoint(t, q, p)
	if got.InfoHash != meta.InfoHash || !bytes.Equal(gotRaw, raw) {
		t.Fatal("exact retained checkpoint did not reopen")
	}
}

func waitRetainedLifecycle(t *testing.T, ctx context.Context, ownerDone <-chan struct{}, stock *fairnessClient, ownerLog string, ready func() bool, phase string) {
	t.Helper()
	for !ready() {
		if failed, err := stockApplicationIOFailure(stock.log.Name()); err != nil || failed {
			t.Fatal("retained stock application EIO during "+phase, err)
		}
		if raw, err := os.ReadFile(ownerLog); err != nil || bytes.Contains(raw, []byte("STOPPED")) {
			t.Fatal("retained owner stopped during "+phase, err)
		}
		select {
		case <-ownerDone:
			t.Fatal("retained owner ended during " + phase)
		case <-stock.done:
			t.Fatal("retained stock ended during " + phase)
		case <-ctx.Done():
			t.Fatal("retained lifecycle deadline during "+phase, ctx.Err())
		case <-time.After(time.Second):
		}
	}
}

func retainedLifecycleSources(t *testing.T, ctx context.Context, state, root, journal string, reader *chunkfs.SberDiskAdapter) ([]completionGCObject, int64, string) {
	t.Helper()
	raw, err := largeStockManifestBytes(ctx, state)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		VolumeID string
		Blocks   map[string]chunkfs.BlockRef
		Retired  []chunkfs.BlockRef
		Records  []chunkfs.Record
		Pending  json.RawMessage
		Final    *chunkfs.FinalRecord
	}
	if json.Unmarshal(raw, &m) != nil || string(m.Pending) != "null" || m.Final != nil || len(m.Blocks)+len(m.Retired) < 591 || len(m.Blocks)+len(m.Retired) > 1024 {
		t.Fatal("retained callback manifest differs")
	}
	unique := map[string]chunkfs.BlockRef{}
	for _, ref := range m.Blocks {
		unique[ref.Key] = ref
	}
	for _, ref := range m.Retired {
		if prior, ok := unique[ref.Key]; ok && prior != ref {
			t.Fatal("retained source key has mixed identity")
		}
		unique[ref.Key] = ref
	}
	sources := make([]completionGCObject, 0, len(unique))
	var sourceBytes int64
	for key, ref := range unique {
		if !reviewSourceKey(key, m.VolumeID) {
			t.Fatal("retained source ownership differs")
		}
		sourceBytes += 4 << 20
		sources = append(sources, completionGCObject{Key: key, SHA256: ref.SHA256, Identity: chunkfs.ObjectIdentity{Size: 4 << 20}})
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Key < sources[j].Key })
	proofBudget, err := chunkfs.NewNetworkBudget(4, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := chunkfs.NewNetworkStore(reader, proofBudget, 4<<20)
	if err != nil {
		t.Fatal("retained source identity and full SHA proof", err)
	}
	if err = proveCompletionGCSources(ctx, completionGCPlan{Scope: root, Backend: "sberdisk"}, sources, proof, proof, 2, false); err != nil {
		t.Fatal("retained source identity and full SHA proof", err)
	}
	ids := map[int64]bool{}
	for _, source := range sources {
		receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+source.Key, source.Identity.ID)
		if err != nil || receipt.SourceSHA256 != source.SHA256 || receipt.FileBytes != source.Identity.Size || ids[source.Identity.ID] {
			t.Fatal("retained source receipt differs", err)
		}
		ids[source.Identity.ID] = true
	}
	h := sha256.Sum256(raw)
	return sources, sourceBytes, hex.EncodeToString(h[:])
}

func verifyRetainedLifecycleKernel(t *testing.T, mount string, size int64, wantSHA string) {
	t.Helper()
	f, err := os.Open(filepath.Join(mount, largeStockName))
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	n, readErr := io.CopyBuffer(h, io.LimitReader(f, size+1), make([]byte, 256<<10))
	err = errors.Join(readErr, f.Close())
	if err != nil || n != size || hex.EncodeToString(h.Sum(nil)) != wantSHA {
		t.Fatal("retained full kernel bytes differ", err)
	}
}

func waitRetainedLifecycleCleanup(t *testing.T, ctx context.Context, ownerDone <-chan struct{}, stock *fairnessClient, q *completionQueue, queue string, sources []completionGCObject) (completionGCTx, completionPurgeTx) {
	t.Helper()
	var gc completionGCTx
	var purge completionPurgeTx
	ready := func() bool {
		gcs, err := filepath.Glob(filepath.Join(queue, "gc-tx-*.json"))
		if err != nil || len(gcs) > 1 {
			t.Fatal("retained GC transaction scope", err)
		}
		pts, err := filepath.Glob(filepath.Join(queue, "purge-tx-*.json"))
		if err != nil || len(pts) > 1 {
			t.Fatal("retained purge transaction scope", err)
		}
		if len(gcs) == 1 {
			if completionRead(gcs[0], &gc) != nil || len(gc.Plan.Files) != 1 || !sameLargeLifecycleSources(gc.Plan.Files[0].Sources, sources) {
				t.Fatal("retained GC escaped reviewed sources")
			}
		}
		if len(pts) == 1 {
			if completionRead(pts[0], &purge) != nil || !sameLargeLifecycleSources(purge.Plan.Sources, sources) {
				t.Fatal("retained purge escaped reviewed sources")
			}
		}
		return gc.Phase == "complete" && purge.Phase == "complete" && q.gcFence(ctx) == nil
	}
	waitRetainedLifecycle(t, ctx, ownerDone, stock, filepath.Join(filepath.Dir(queue), "retained-lifecycle-resume-01/owner.log"), ready, "automatic final, GC and purge")
	return gc, purge
}

func verifyRetainedLifecycleSDKFinal(t *testing.T, ctx context.Context, client *sdk.Client, root string, final completionGCObject) {
	t.Helper()
	entry, err := client.Find(ctx, root+"/"+final.Key)
	if err != nil || entry.ID != final.Identity.ID || entry.Bytes != final.Identity.Size {
		t.Fatal("retained ordinary final identity", err)
	}
	var download sdk.DownloadResponse
	if entry.DownloadURL != "" {
		download, err = client.DownloadURL(ctx, entry.DownloadURL, 0)
	} else {
		download, err = client.Download(ctx, entry.ID, 0)
	}
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	n, readErr := io.CopyBuffer(h, io.LimitReader(download.Body, final.Identity.Size+1), make([]byte, 256<<10))
	err = errors.Join(readErr, download.Body.Close())
	if err != nil || n != final.Identity.Size || hex.EncodeToString(h.Sum(nil)) != final.SHA256 {
		t.Fatal("retained SDK final full SHA differs", err)
	}
	fresh, err := client.Find(ctx, root+"/"+final.Key)
	if err != nil || fresh.ID != entry.ID || fresh.Bytes != entry.Bytes || !sameLifecycleRevision(entry, fresh) {
		t.Fatal("retained final changed after close", err)
	}
}

func verifyRetainedLifecycleCold(t *testing.T, ctx context.Context, cli string, writerArgs []string, mnt, artifacts, wantSHA string) {
	t.Helper()
	args := make([]string, 0, len(writerArgs)+1)
	for _, arg := range writerArgs {
		if arg == "-approve-live-writes" || arg == "-approve-live-cleanup" || arg == "-approve-chunk-delete" || arg == "-approve-trash-purge" ||
			bytes.HasPrefix([]byte(arg), []byte("-completion-cleanup-policy")) || bytes.HasPrefix([]byte(arg), []byte("-completion-purge-policy")) {
			continue
		}
		args = append(args, arg)
	}
	args = append(args, "-read-only")
	_, stop := startLargeStockOwner(t, ctx, cli, mnt, artifacts+"/cold-owner.log", args)
	defer stop()
	verifyRetainedLifecycleKernel(t, mnt, largeStock1GiBFourMiB.size, wantSHA)
	w, err := os.OpenFile(filepath.Join(mnt, largeStockName), os.O_WRONLY, 0)
	if w != nil {
		w.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatal("retained cold write guard", err)
	}
	stop()
}
