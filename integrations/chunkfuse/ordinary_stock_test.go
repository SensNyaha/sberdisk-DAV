//go:build linux

package main

import (
	"bytes"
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
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"golang.org/x/sys/unix"
)

type ordinaryStockFault int

const (
	ordinaryStockNoFault ordinaryStockFault = iota
	ordinaryStockLateVisibility
	ordinaryStockSignedReset
)

func TestOrdinaryStockSDKKernelAutomaticLifecycle(t *testing.T) {
	ordinaryStockLifecycle(t, false, true, false, ordinaryStockNoFault)
}
func TestOrdinaryStockSDKKernelLateChunkVisibility(t *testing.T) {
	ordinaryStockLifecycle(t, false, true, false, ordinaryStockLateVisibility)
}
func TestOrdinaryStockSDKKernelSignedChunkReset(t *testing.T) {
	ordinaryStockLifecycle(t, false, true, false, ordinaryStockSignedReset)
}
func TestOrdinaryStockSDKKernelRetainedPreparation(t *testing.T) {
	ordinaryStockLifecycle(t, false, false, false, ordinaryStockNoFault)
}
func TestOrdinaryStockKernelProgressBetweenStagingTurns(t *testing.T) {
	ordinaryStockLifecycle(t, false, false, true, ordinaryStockNoFault)
}
func TestOrdinaryStockRealProgressBetweenStagingTurns(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_STAGING_PROGRESS") != "1" {
		t.Skip("fresh real ordinary staging progress scope")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" || os.Getenv("SBERDISK_APPROVE_LIVE_CLEANUP") != "" || os.Getenv("SBERDISK_APPROVE_OWNED_PURGE") != "" {
		t.Fatal("staging progress requires writes and forbids deletion or purge approvals")
	}
	ordinaryStockLifecycle(t, true, false, true, ordinaryStockNoFault)
}
func TestOrdinaryStockRealRetainedPreparation(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_STOCK_PREPARE") != "1" {
		t.Skip("fresh real ordinary stock preparation without deletion")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" || os.Getenv("SBERDISK_APPROVE_LIVE_CLEANUP") != "" || os.Getenv("SBERDISK_APPROVE_OWNED_PURGE") != "" {
		t.Fatal("preparation requires writes and forbids deletion/purge approvals")
	}
	ordinaryStockLifecycle(t, true, false, false, ordinaryStockNoFault)
}
func TestOrdinaryStockRealAutomaticLifecycle(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_STOCK") != "1" {
		t.Skip("fresh real ordinary stock lifecycle")
	}
	for _, flag := range []string{"SBERDISK_APPROVE_LIVE_WRITES", "SBERDISK_APPROVE_LIVE_CLEANUP", "SBERDISK_APPROVE_OWNED_PURGE"} {
		if os.Getenv(flag) != "1" {
			t.Fatal("owned disposable lifecycle authority required")
		}
	}
	ordinaryStockLifecycle(t, true, true, false, ordinaryStockNoFault)
}

const stockDockerToken = "/run/sberdisk/token.json"

func stockLivePaths(t *testing.T, envPrefix string) (parent, token string) {
	t.Helper()
	parent, token = os.Getenv(envPrefix+"_PARENT"), os.Getenv(envPrefix+"_TOKEN")
	if parent == "" && token == "" {
		return "/data", stockDockerToken
	}
	if err := privateDir(parent); err != nil {
		t.Fatal("native stock test requires an absolute private state parent")
	}
	if _, err := privateFile(token); err != nil {
		t.Fatal("native stock test requires a private token file")
	}
	var fs unix.Statfs_t
	if err := unix.Statfs(token, &fs); err != nil || fs.Type != unix.TMPFS_MAGIC || containedPath(token, parent) {
		t.Fatal("native stock test requires a tmpfs token outside the state parent")
	}
	return parent, token
}

func stockCgroupMemoryPeak() string {
	membership, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(membership), "\n") {
		if group, ok := strings.CutPrefix(line, "0::/"); ok {
			peak, _ := os.ReadFile(filepath.Join("/sys/fs/cgroup", group, "memory.peak"))
			return strings.TrimSpace(string(peak))
		}
	}
	return ""
}

func ordinaryStockLifecycle(t *testing.T, live, cleanup, stagingProgress bool, fault ordinaryStockFault) {
	t.Helper()
	for _, bin := range []string{"transmission-cli", "transmission-create", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("stock/kernel dependency missing")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	cli := currentCompletionCLI(t, live)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	base := t.TempDir()
	root := "/_go_sberdisk_rwtest_v96mockonly"
	token := stockDockerToken
	if live {
		root = os.Getenv("SBERDISK_ORDINARY_STOCK_ROOT")
		scope := `^/_go_sberdisk_rwtest_v135ordinary_[a-f0-9]{16}$`
		if stagingProgress {
			scope = `^/_go_sberdisk_rwtest_v146stagefair_[a-f0-9]{16}$`
		}
		if !regexp.MustCompile(scope).MatchString(root) {
			t.Fatal("fresh exact disposable root required")
		}
		var parent string
		parent, token = stockLivePaths(t, "SBERDISK_ORDINARY_STOCK")
		base = filepath.Join(parent, "ordinary-stock")
		if err := os.Mkdir(base, 0700); err != nil {
			t.Fatal("one-use scope exists; no replay", err)
		}
	}
	state, journal, queue, mnt, seed := base+"/state", base+"/journal", base+"/queue", base+"/mnt", base+"/seed"
	for _, dir := range []string{state, journal, queue, mnt, seed, seed + "/Release", seed + "/Release/alpha", seed + "/Release/beta"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	var client *sdk.Client
	var cloud *v96Cloud
	if live {
		var err error
		client, err = sdk.New(privateJSONCredentials{path: token})
		if err != nil {
			t.Fatal(err)
		}
		if err = client.ProfileReachable(ctx); err != nil {
			t.Fatal("verified TLS server authority", err)
		}
		probe, err := client.ProbeUpload(ctx)
		if err != nil || !probe.TLSVerified || probe.StatusCode != 405 {
			t.Fatal("verified TLS upload probe", err)
		}
		w, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("fresh root; retain uncertain evidence, no replay", err)
		}
	} else {
		cloud = newV96Cloud()
		switch fault {
		case ordinaryStockLateVisibility:
			cloud.visibilityDelay = &v96ChunkVisibilityDelay{duration: 7 * time.Second}
		case ordinaryStockSignedReset:
			cloud.signedReset = &v96ChunkSignedReset{}
		}
		server := httptest.NewTLSServer(cloud)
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
	const block int64 = 65536
	const maximum int64 = 20_000_000
	const maxFile int64 = 1 << 20
	stageMax, stageTotal := int64(131072), int64(262144)
	policy := completionCrashPolicy()
	soloBytes := 70001
	if stagingProgress {
		stageMax, stageTotal = 8*block, 12*block
		soloBytes = int(6*block + 13)
		if !live {
			policy.BytesPerSecond = block
		}
	}
	quotaReader, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	quotaBefore, err := quotaReader.ReadQuota(ctx)
	if err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	var gc *completionCleanupConfig
	var purge *completionOwnerPurgeConfig
	var mounted, terminal bool
	var done <-chan error
	var held *os.File
	mountCount := 0
	unmount := func() {
		if !mounted {
			return
		}
		if held != nil {
			held.Close()
			held = nil
		}
		if err := exec.Command("fusermount3", "-u", mnt).Run(); err != nil {
			t.Fatal("same owner unmount", err)
		}
		select {
		case err := <-done:
			terminal = true
			if err != nil {
				t.Fatal("same owner terminal", err)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("same owner terminal unconfirmed; no replacement")
		}
		mounted = false
	}
	defer func() {
		if held != nil {
			held.Close()
			held = nil
		}
		if mounted {
			unmount()
		}
	}()
	mount := func(ro bool) {
		mountCount++
		terminal = false
		out := make(chan error, 1)
		done = out
		if live {
			args := []string{"-multi", "-backend=sberdisk", "-state=" + state, "-mountpoint=" + mnt, "-completion-queue=" + queue, "-sandbox-root=" + root, "-sdk-journal-dir=" + journal, "-token-file=" + token, "-block-bytes=65536", fmt.Sprintf("-stage-max-bytes=%d", stageMax), fmt.Sprintf("-total-stage-max-bytes=%d", stageTotal), "-max-live-file-bytes=1048576", "-max-live-transfer-bytes=20000000", "-network-max-requests=4", "-network-rate-mibps=4"}
			if ro {
				args = append(args, "-read-only")
			} else {
				args = append(args, "-approve-live-writes")
			}
			if gc != nil && !ro {
				args = append(args, "-completion-cleanup-policy="+base+"/gc-policy.json", "-completion-cleanup-policy-sha256="+gc.SHA256, "-approve-chunk-delete", "-approve-live-cleanup", "-completion-purge-policy="+base+"/purge-policy.json", "-completion-purge-policy-sha256="+purge.SHA256, "-approve-trash-purge")
			}
			log, err := os.OpenFile(fmt.Sprintf("%s/owner-%d.log", base, mountCount), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, cli, args...)
			cmd.Stdout, cmd.Stderr = log, log
			if err = cmd.Start(); err != nil {
				log.Close()
				t.Fatal(err)
			}
			go func() { err := cmd.Wait(); err = errors.Join(err, log.Close()); out <- err }()
		} else {
			var writer *sdk.SandboxWriter
			if !ro {
				writer, err = sdk.NewSandboxWriterWithJournal(client, root, journal)
				if err != nil {
					t.Fatal(err)
				}
			}
			a, err := chunkfs.NewSberDiskPublicationAdapter(client, writer, root, journal, block, maxFile)
			if err != nil {
				t.Fatal(err)
			}
			b, err := chunkfs.NewTransferBudget(a, state, root, maximum, block, maxFile)
			if err != nil {
				t.Fatal(err)
			}
			cleanup, purging := gc, purge
			if ro {
				cleanup, purging = nil, nil
			}
			go func() {
				err := runMultiMountLifecycleLayout(mnt, state, b, block, stageMax, stageTotal, maxFile, ro, queue, cleanup, purging, queue, policy)
				out <- errors.Join(err, b.Close())
			}()
		}
		deadline := time.Now().Add(time.Minute)
		for exec.Command("mountpoint", "-q", mnt).Run() != nil {
			select {
			case err := <-done:
				terminal = true
				t.Fatal("same owner stopped before readiness; inspect private log", err)
			case <-ctx.Done():
				t.Fatal("mount deadline")
			case <-time.After(50 * time.Millisecond):
			}
			if time.Now().After(deadline) {
				t.Fatal("same owner mount readiness unconfirmed")
			}
		}
		mounted = true
	}
	// Real acceptance deliberately lets the current production CLI initialize
	// the default layout before any policy, metainfo, source or final exists.
	mount(false)
	unmount()
	a, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, state, root, maximum, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	n, err := openNamespaceForReview(state, b, block, 131072, 262144, maxFile, true, completionCrashPolicy())
	if err != nil {
		b.Close()
		t.Fatal(err)
	}
	if err = q.prepare(ctx, n, mnt); err != nil {
		n.close()
		b.Close()
		t.Fatal(err)
	}
	if n.publicationPrefix != ordinaryPublicationPrefix || b.Stats().ReservedBytes != 0 {
		n.close()
		b.Close()
		t.Fatal("default namespace bootstrap did not remain payload-free ordinary")
	}
	if cleanup {
		// This fixture has two completed jobs and four 64-KiB source blocks.
		// Keep the lifetime policy at those exact fixture ceilings instead of
		// granting the generic 32-source allowance used by larger stress cases.
		gcValue := rehashOwnedConfig(t, completionCleanupConfig{Policy: completionCleanupPolicy{Version: 3, Mode: "owned-soft-delete-scoped", Owned: &completionCleanupOwnedPolicy{State: state, Queue: queue, Scope: root, QueueID: n.completionQueueID, MaxJobs: 2, MaxSourceObjects: 4, MaxSourceBytes: 4 * block}}, Journal: journal})
		gc = &gcValue
		purgePolicy := completionOwnerPurgePolicy{Version: 1, Mode: "owned-scoped-purge", GCPolicySHA256: gc.SHA256, Owned: *gc.Policy.Owned}
		raw, err := ownerPurgePolicyBytes(purgePolicy)
		if err != nil {
			t.Fatal(err)
		}
		purge = &completionOwnerPurgeConfig{Policy: purgePolicy, SHA256: reviewSHA(raw), Journal: journal}
		gcBytes, err := cleanupPolicyBytes(gc.Policy)
		if err != nil {
			t.Fatal(err)
		}
		ordinaryExclusiveBytes(t, base+"/gc-policy.json", gcBytes)
		ordinaryExclusiveBytes(t, base+"/purge-policy.json", raw)
	}
	n.close()
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
	expected := map[string][]byte{"solo.bin": deterministicStockPayload(soloBytes), "Release/alpha/same.bin": deterministicStockPayload(49003), "Release/beta/same.bin": deterministicStockPayload(65017)}
	for name, data := range expected {
		ordinaryExclusiveBytes(t, filepath.Join(seed, filepath.FromSlash(name)), data)
	}
	mount(false)
	var hashes []string
	waitHook := func(stock *fairnessClient, entered string) {
		t.Helper()
		for {
			if _, err = os.Stat(entered); err == nil {
				return
			}
			select {
			case <-stock.done:
				t.Fatal("same stock client stopped before callback")
			case <-ctx.Done():
				t.Fatal("stock callback deadline")
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	var nextStock *fairnessClient
	var nextEntered, nextRelease string
	var nextMeta completionTorrent
	for index, source := range []string{"solo.bin", "Release"} {
		stock, entered, release, meta := nextStock, nextEntered, nextRelease, nextMeta
		if stock == nil {
			stock, entered, release, meta = ordinaryStartStock(t, ctx, base, seed, source, mnt, q, cli, index)
			defer stock.stop(t)
		}
		hashes = append(hashes, meta.InfoHash)
		waitHook(stock, entered)
		held, err = os.OpenFile(filepath.Join(mnt, meta.Files[0].File), os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		if stagingProgress && index == 0 {
			nextStock, nextEntered, nextRelease, nextMeta = ordinaryStartStock(t, ctx, base, seed, "Release", mnt, q, cli, 1)
			defer nextStock.stop(t)
			waitHook(nextStock, nextEntered)
			file := nextMeta.Files[0].File
			ordinaryProveDisjointStaging(t, ctx, base, release, file, expected[file])
		} else {
			ordinaryExclusiveBytes(t, release, []byte("release"))
		}
		for {
			var job completionJob
			err = q.locked(ctx, func() error { var e error; job, e = q.readJob(meta.InfoHash); return e })
			if err != nil {
				t.Fatal(err)
			}
			if job.State == "complete" {
				break
			}
			if job.State == "blocked" {
				t.Fatal("ordinary automatic final blocked; inspect retained owner log")
			}
			select {
			case <-ctx.Done():
				t.Fatal("same automatic completion deadline")
			case <-done:
				terminal = true
				t.Fatal("same owner stopped during stock job")
			case <-time.After(100 * time.Millisecond):
			}
		}
		want := expected[meta.Files[0].File]
		got := make([]byte, len(want))
		if nr, e := held.ReadAt(got, 0); e != nil || nr != len(got) || !bytes.Equal(got, want) {
			t.Fatal("same FD ordinary bytes", e)
		}
		if err = held.Sync(); err != nil {
			t.Fatal("same sealed FD fsync", err)
		}
		if _, err = held.WriteAt([]byte{0}, 0); !errors.Is(err, syscall.EROFS) {
			t.Fatal("same FD write not refused", err)
		}
		held.Close()
		held = nil
		stock.stop(t)
	}
	if !cleanup {
		unmount()
		ordinaryRetainedReview(t, ctx, live, cli, base, root, token, client, q, hashes, expected, mount, unmount)
		if cloud != nil && (cloud.deletes != 0 || cloud.purges != 0) {
			t.Fatal("preparation performed a destructive effect")
		}
		return
	}
	for {
		complete := false
		err = q.locked(ctx, func() error {
			g, e := q.gcReceiptsLocked()
			if e != nil {
				return e
			}
			p, e := q.purgeReceiptsLocked()
			if e != nil {
				return e
			}
			complete = len(g) == 2 && len(p) == 2
			for _, tx := range g {
				complete = complete && tx.Phase == "complete" && tx.Plan.PublicationProtocol == 1
			}
			for _, tx := range p {
				complete = complete && tx.Phase == "complete"
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if complete {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("same automatic GC/purge deadline; never replay")
		case <-done:
			terminal = true
			t.Fatal("same owner stopped before lifecycle proof")
		case <-time.After(100 * time.Millisecond):
		}
	}
	unmount()
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	a, err = chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	b, err = chunkfs.NewTransferBudget(a, state, root, maximum, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	n, err = openNamespaceForReview(state, b, block, 131072, 262144, maxFile, true, completionCrashPolicy())
	if err != nil {
		b.Close()
		t.Fatal(err)
	}
	if err = q.prepare(ctx, n, mnt); err != nil {
		n.close()
		b.Close()
		t.Fatal(err)
	}
	proof, err := chunkfs.NewNetworkStore(b, n.networkBudget, block)
	if err != nil {
		t.Fatal(err)
	}
	objects, sourceBytes := 0, int64(0)
	var txs []completionGCTx
	if err = q.locked(ctx, func() error { var e error; txs, e = q.gcReceiptsLocked(); return e }); err != nil {
		t.Fatal(err)
	}
	for _, tx := range txs {
		objects += tx.Plan.SourceObjects
		sourceBytes += tx.Plan.SourceBytes
		if err = verifyGCExecutionObjects(ctx, n, &tx, proof, false); err != nil {
			t.Fatal("original final IDs/SHA after source purge", err)
		}
		for _, file := range tx.Plan.Files {
			if !bytes.Equal(expected[file.File], seedRead(t, seed, file.File)) || file.Final.SHA256 != reviewSHA(expected[file.File]) {
				t.Fatal("original seed proof changed")
			}
			for _, source := range file.Sources {
				obs, e := proof.InspectOwnedPurge(ctx, source.Key, source.Identity, journal)
				if e != nil || !obs.ExpectedAbsent || !obs.CompletionRecorded || obs.PendingRecorded || obs.ExpectedStillActive || obs.ExpectedInTrash {
					t.Fatal("source absence/completion proof", e)
				}
			}
		}
	}
	if objects != 4 || sourceBytes != 4*block {
		t.Fatal("source lifetime scope")
	}
	for file, want := range expected {
		v, _, e := n.completionVolume(file)
		if e != nil {
			t.Fatal(e)
		}
		refs, e := v.InspectReferences()
		if e != nil || len(refs.References) != 0 || refs.Final == nil || !refs.Final.GCDone || refs.Final.Key != "files/"+file || refs.Final.SHA256 != reviewSHA(want) {
			t.Fatal("ordinary final-only manifest", e)
		}
		pub := chunkfs.Publication{VolumeID: v.VolumeID(), Key: refs.Final.Key, Size: int64(len(want)), SHA256: reviewSHA(want)}
		r, e := proof.OpenPublished(ctx, pub)
		if e != nil {
			t.Fatal(e)
		}
		got, e := io.ReadAll(io.LimitReader(r, int64(len(want))+1))
		e = errors.Join(e, r.Close())
		if e != nil || !bytes.Equal(got, want) {
			t.Fatal("nil writer ordinary bytes", e)
		}
	}
	if pending, e := sdk.ListSandboxPendingUploads(root, journal); e != nil || len(pending) != 0 {
		t.Fatal("pending SDK lifecycle evidence", e)
	}
	for parent, want := range map[string]map[string]bool{root + "/files": {"solo.bin": false, "Release": true}, root + "/files/Release": {"alpha": true, "beta": true}, root + "/files/Release/alpha": {"same.bin": false}, root + "/files/Release/beta": {"same.bin": false}} {
		entries, e := client.ListAll(ctx, parent)
		if e != nil || len(entries) != len(want) {
			t.Fatal("normal SDK output tree", e)
		}
		for _, entry := range entries {
			folder, ok := want[entry.Name]
			if !ok || entry.IsFolder != folder {
				t.Fatal("unexpected service/output object")
			}
		}
	}
	n.close()
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
	mount(true)
	var fs unix.Statfs_t
	if err := unix.Statfs(mnt, &fs); err != nil || fs.Type != unix.FUSE_SUPER_MAGIC || fs.Flags&unix.ST_RDONLY == 0 {
		t.Fatalf("cold kernel FUSE mount not read-only: type=%#x flags=%#x err=%v", fs.Type, fs.Flags, err)
	}
	for file, want := range expected {
		got, e := os.ReadFile(filepath.Join(mnt, filepath.FromSlash(file)))
		if e != nil || !bytes.Equal(got, want) {
			t.Fatal("cold RO ordinary bytes", e)
		}
		fd, e := os.OpenFile(filepath.Join(mnt, filepath.FromSlash(file)), os.O_WRONLY, 0)
		if fd != nil {
			fd.Close()
		}
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("cold kernel RO write guard", e)
		}
	}
	unmount()
	after, err := gcEvidenceDigest(base)
	if err != nil || after != before {
		t.Fatal("nil writer/cold remount changed non-budget evidence", err)
	}
	quotaAfter, err := a.ReadQuota(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := os.ReadFile(filepath.Join(state, "transfer-budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = completionCrashWrite(base+"/ordinary-result.json", map[string]any{"live": live, "ordinary_namespace": true, "files": 3, "stock_jobs": 2, "automatic_final_gc_purge": true, "source_objects": objects, "source_bytes": sourceBytes, "all_sources_purged": true, "nil_writer_final_bytes": true, "cold_ro": true, "same_owner_terminal": terminal, "same_fd_erofs": true, "non_budget_evidence_unchanged": true, "quota_net_delta": quotaBefore.AvailableBytes - quotaAfter.AvailableBytes, "ledger": json.RawMessage(ledger), "memory_peak": stockCgroupMemoryPeak()}); err != nil {
		t.Fatal(err)
	}
	if cloud != nil && (cloud.deletes != objects || cloud.purges != objects) {
		t.Fatal("SDK effect scope counts")
	}
	switch fault {
	case ordinaryStockLateVisibility:
		cloud.mu.Lock()
		delay := *cloud.visibilityDelay
		cloud.mu.Unlock()
		if delay.file == "" || delay.misses == 0 || delay.replays != 0 {
			t.Fatal("late source fixture missed its fault boundary or replayed a mutation", delay.misses, delay.replays)
		}
		receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, delay.file, delay.id)
		if err != nil || receipt.FileID != delay.id || receipt.FileBytes != block || receipt.SourceSHA256 != delay.sha {
			t.Fatal("late source did not retain the exact original ownership receipt", err)
		}
		t.Logf("ORDINARY_STOCK_LATE_VISIBILITY_PASS missing_listings=%d mutation_replays=%d", delay.misses, delay.replays)
	case ordinaryStockSignedReset:
		cloud.mu.Lock()
		reset := *cloud.signedReset
		cloud.mu.Unlock()
		if reset.err != nil || reset.gets < 2 || reset.first == "" || reset.second == "" || reset.first == reset.second || reset.replays != 0 {
			t.Fatal("signed source reset did not recover on another connection without mutation replay", reset.gets, reset.replays, reset.err)
		}
		receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, reset.file, reset.id)
		if err != nil || receipt.FileID != reset.id || receipt.FileBytes != block || receipt.SourceSHA256 != reset.sha {
			t.Fatal("signed source reset did not retain the exact original ownership receipt", err)
		}
		t.Logf("ORDINARY_STOCK_SIGNED_RESET_PASS signed_gets=%d new_connection=true mutation_replays=%d", reset.gets, reset.replays)
	}
	t.Logf("ORDINARY_STOCK_AUTOMATIC_FINAL_GC_PURGE_COLD_PASS files=3 jobs=2 source_objects=%d same_basename=true actual_cli=%t", objects, live)
}

func ordinaryProveDisjointStaging(t *testing.T, ctx context.Context, base, release, sibling string, want []byte) {
	t.Helper()
	var tree nsDisk
	if err := completionRead(base+"/state/tree.json", &tree); err != nil {
		t.Fatal("staging namespace", err)
	}
	var id string
	for _, item := range tree.Items {
		if item.Parent == nsRoot && item.Name == "solo.bin" {
			id = item.ID
		}
	}
	if id == "" {
		t.Fatal("first stock volume unavailable")
	}
	type progress struct {
		Blocks  map[string]chunkfs.BlockRef
		Records []chunkfs.Record
		Pending *chunkfs.Intent
		Final   *chunkfs.FinalRecord
	}
	observe := func() progress {
		t.Helper()
		var state progress
		p, err := os.ReadFile(filepath.Join(base, "state", "volumes", id, "manifest.json"))
		if err != nil || json.Unmarshal(p, &state) != nil {
			t.Fatal("first stock manifest unavailable", err)
		}
		return state
	}
	before := observe()
	if before.Pending != nil || before.Final != nil || len(before.Records) < 3 {
		t.Fatal("first torrent needs multiple staged writes before its callback")
	}
	fd, err := os.OpenFile(filepath.Join(base, "mnt", filepath.FromSlash(sibling)), os.O_RDWR, 0)
	if err != nil {
		t.Fatal("second stock descriptor", err)
	}
	defer fd.Close()
	ordinaryExclusiveBytes(t, release, []byte("release"))
	for {
		if current := observe(); current.Pending != nil && len(current.Blocks) == len(before.Blocks) {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("first staging upload intent was not observed", ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
	if written, err := fd.WriteAt(want[:1], 0); err != nil || written != 1 {
		t.Fatal("second file write did not pass through the mounted namespace", err)
	}
	if err = fd.Sync(); err != nil {
		t.Fatal("second file fsync did not commit", err)
	}
	after := observe()
	if after.Final != nil || len(after.Blocks) <= len(before.Blocks) || len(after.Records) == 0 {
		t.Fatal("second file did not commit before the first torrent finished staging")
	}
	got := make([]byte, len(want))
	if nr, err := fd.ReadAt(got, 0); err != nil || nr != len(want) || !bytes.Equal(got, want) {
		t.Fatal("second file bytes after fsync", err)
	}
	if err = completionCrashWrite(base+"/staging-progress.json", map[string]any{
		"first_confirmed_blocks_before": len(before.Blocks), "first_confirmed_blocks_after": len(after.Blocks),
		"first_staged_records_remaining": len(after.Records), "second_kernel_write_fsync_and_read": true,
	}); err != nil {
		t.Fatal("durable staging progress evidence", err)
	}
	t.Logf("ORDINARY_STOCK_KERNEL_STAGING_PROGRESS_PASS first_staged_records_remaining=%d", len(after.Records))
}

// Preparation never supplies a cleanup policy or destructive flag. Plans and
// independent GET proofs are retained for a later, separately reviewed action.
func ordinaryRetainedReview(t *testing.T, ctx context.Context, live bool, cli, base, root, token string, client *sdk.Client, q *completionQueue, hashes []string, expected map[string][]byte, mount func(bool), unmount func()) {
	t.Helper()
	state, journal, queue, mnt := base+"/state", base+"/journal", base+"/queue", base+"/mnt"
	const block int64 = 65536
	var plans []completionGCPlan
	plansDir := base + "/retained-plans"
	if err := os.Mkdir(plansDir, 0700); err != nil {
		t.Fatal("one-use private plans directory", err)
	}
	for index, hash := range hashes {
		output := fmt.Sprintf("%s/plan-%d.json", plansDir, index)
		if live {
			args := []string{"-action=plan-completion-gc", "-multi", "-backend=sberdisk", "-state=" + state, "-mountpoint=" + mnt, "-completion-queue=" + queue, "-sandbox-root=" + root, "-sdk-journal-dir=" + journal, "-token-file=" + token, "-completion-infohash=" + hash, "-gc-plan-output=" + output, "-block-bytes=65536", "-stage-max-bytes=131072", "-total-stage-max-bytes=262144", "-max-live-file-bytes=1048576", "-max-live-transfer-bytes=20000000", "-network-max-requests=4", "-network-rate-mibps=4"}
			log, err := exec.CommandContext(ctx, cli, args...).CombinedOutput()
			ordinaryExclusiveBytes(t, fmt.Sprintf("%s/retained-planner-%d.log", base, index), log)
			if err != nil {
				t.Fatal("GET-only actual CLI planning; keep sources", err)
			}
		} else {
			a, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, block, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			b, err := chunkfs.NewTransferBudget(a, state, root, 20_000_000, block, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			err = runGCPlanAction(ctx, state, queue, mnt, hash, journal, output, b, block, 131072, 262144, 1<<20, completionCrashPolicy(), false)
			err = errors.Join(err, b.Close())
			if err != nil {
				t.Fatal(err)
			}
		}
		var plan completionGCPlan
		if err := completionRead(output, &plan); err != nil || !validPublicationPlan(plan) || plan.PublicationProtocol != 1 || !plan.DryRun || plan.MutationAuthorized {
			t.Fatal("retained observation plan", err)
		}
		plans = append(plans, plan)
	}
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, block, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, state, root, 20_000_000, block, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	objects, sourceBytes := 0, int64(0)
	for _, plan := range plans {
		objects += plan.SourceObjects
		sourceBytes += plan.SourceBytes
		for _, file := range plan.Files {
			want, ok := expected[file.File]
			if !ok || file.Final.Key != "files/"+file.File || file.Final.SHA256 != reviewSHA(want) {
				t.Fatal("original final route/SHA")
			}
			pub := publicationForGCFile(file)
			r, err := b.OpenPublished(ctx, pub)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(io.LimitReader(r, int64(len(want))+1))
			err = errors.Join(err, r.Close())
			if err != nil || !bytes.Equal(got, want) {
				t.Fatal("independent owner-bound final bytes", err)
			}
			for _, source := range file.Sources {
				receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+source.Key, source.Identity.ID)
				if err != nil || receipt.FileID != source.Identity.ID || receipt.FileBytes != source.Identity.Size || receipt.SourceSHA256 != source.SHA256 {
					t.Fatal("owned original retained source", err)
				}
			}
		}
	}
	if objects < 4 || objects > 32 || sourceBytes != int64(objects)*block {
		t.Fatal("retained source bounds")
	}
	if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatal("pending upload evidence", err)
	}
	if err = q.locked(ctx, func() error {
		g, err := q.gcReceiptsLocked()
		if err != nil {
			return err
		}
		p, err := q.purgeReceiptsLocked()
		if err != nil {
			return err
		}
		if len(g) != 0 || len(p) != 0 {
			return errNSInvalid
		}
		return nil
	}); err != nil {
		t.Fatal("preparation created a destructive transaction", err)
	}
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
	mount(true)
	for file, want := range expected {
		got, err := os.ReadFile(filepath.Join(mnt, filepath.FromSlash(file)))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("retained-source cold RO kernel bytes", err)
		}
		fd, err := os.OpenFile(filepath.Join(mnt, filepath.FromSlash(file)), os.O_WRONLY, 0)
		if fd != nil {
			fd.Close()
		}
		if !errors.Is(err, syscall.EROFS) {
			t.Fatal("cold RO write guard", err)
		}
	}
	unmount()
	after, err := gcEvidenceDigest(base)
	if err != nil || before != after {
		t.Fatal("GET-only review changed non-budget evidence", err)
	}
	ledger, err := os.ReadFile(filepath.Join(state, "transfer-budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = completionCrashWrite(base+"/retained-review.json", map[string]any{"live": live, "ordinary_namespace": true, "files": 3, "stock_jobs": 2, "automatic_final": true, "source_objects": objects, "source_bytes": sourceBytes, "all_sources_retained": true, "delete_posts": 0, "purge_posts": 0, "nil_writer_final_bytes": true, "cold_ro_retained_sources": true, "same_fd_erofs": true, "non_budget_evidence_unchanged": true, "plans": plans, "ledger": json.RawMessage(ledger)}); err != nil {
		t.Fatal(err)
	}
	t.Logf("ORDINARY_STOCK_RETAINED_PREPARATION_PASS files=3 jobs=2 source_objects=%d actual_cli=%t delete=0 purge=0", objects, live)
}

func ordinaryExclusiveBytes(t *testing.T, file string, body []byte) {
	t.Helper()
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("one-use private file", err)
	}
	_, err = f.Write(body)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		t.Fatal(err)
	}
	d, err := os.Open(filepath.Dir(file))
	if err != nil {
		t.Fatal(err)
	}
	err = errors.Join(d.Sync(), d.Close())
	if err != nil {
		t.Fatal(err)
	}
}
func seedRead(t *testing.T, seed, file string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(seed, filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func ordinaryStartStock(t *testing.T, ctx context.Context, base, seed, source, mnt string, q *completionQueue, cli string, index int) (*fairnessClient, string, string, completionTorrent) {
	t.Helper()
	work := filepath.Join(base, fmt.Sprintf("stock-%d", index))
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal("one-use stock work directory", err)
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/announce" {
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
			return
		}
		http.FileServer(http.Dir(seed)).ServeHTTP(w, r)
	}))
	t.Cleanup(web.Close)
	torrent := filepath.Join(work, "source.torrent")
	if out, err := exec.CommandContext(ctx, "transmission-create", "-p", "-s", "16", "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(seed, source)).CombinedOutput(); err != nil {
		t.Fatal("stock metainfo", err, string(out))
	}
	return startRegisteredStock(t, ctx, work, torrent, mnt, q, cli, index, 0)
}

func startRegisteredStock(t *testing.T, ctx context.Context, work, torrent, mnt string, q *completionQueue, cli string, index, cacheMiB int, verify ...bool) (*fairnessClient, string, string, completionTorrent) {
	t.Helper()
	if err := os.Chmod(torrent, 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(torrent)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(ctx, cli, "-action=register-completion", "-completion-queue="+q.dir, "-completion-torrent="+torrent).CombinedOutput(); err != nil {
		t.Fatal("actual producer registration", err, string(out))
	}
	clientDir := filepath.Join(work, "client")
	if err := os.Mkdir(clientDir, 0700); err != nil {
		t.Fatal(err)
	}
	settings := fmt.Sprintf(`{"bind-address-ipv4":"127.0.0.1","bind-address-ipv6":"::1","dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"cache-size-mb":%d}`, cacheMiB)
	ordinaryExclusiveBytes(t, filepath.Join(clientDir, "settings.json"), []byte(settings))
	stock, entered, release := launchRegisteredStock(t, ctx, work, torrent, clientDir, mnt, q, cli, index, verify...)
	return stock, entered, release, meta
}

func launchRegisteredStock(t *testing.T, ctx context.Context, work, torrent, clientDir, mnt string, q *completionQueue, cli string, index int, verify ...bool) (*fairnessClient, string, string) {
	t.Helper()
	if len(verify) > 1 {
		t.Fatal("one explicit stock recheck mode required")
	}
	hook, entered, release, abortHook := prepareRegisteredStockHook(t, work, cli, q.dir)
	log, err := os.OpenFile(filepath.Join(work, "stock.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-M", "-g", clientDir, "-w", mnt, "-p", fmt.Sprint(53830 + index), "-f", hook}
	if len(verify) == 1 && verify[0] {
		args = append(args, "--verify")
	}
	args = append(args, torrent)
	cmd := exec.CommandContext(ctx, "transmission-cli", args...)
	cmd.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "http_proxy=", "https_proxy=", "all_proxy=", "NO_PROXY=127.0.0.1,localhost")
	cmd.Stdout, cmd.Stderr = log, log
	if err = cmd.Start(); err != nil {
		log.Close()
		t.Fatal(err)
	}
	stock := &fairnessClient{proc: cmd, done: make(chan struct{}), log: log}
	go func() { _ = cmd.Wait(); close(stock.done) }()
	t.Cleanup(func() {
		stock.stop(t)
		abortHook()
	})
	return stock, entered, release
}

func prepareRegisteredStockHook(t *testing.T, work, cli, queue string) (hook, entered, release string, abort func()) {
	t.Helper()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	hook = filepath.Join(work, "hook.sh")
	entered = filepath.Join(work, "hook.entered")
	release = filepath.Join(work, "hook.release")
	abortPath := filepath.Join(work, "hook.abort")
	stopped := filepath.Join(work, "hook.stopped")
	script := strings.Join([]string{
		"#!/bin/sh",
		"set -eu",
		"stopped=" + quote(stopped),
		`trap ': > "$stopped"' EXIT`,
		": > " + quote(entered),
		"while [ ! -f " + quote(release) + " ]; do",
		"  [ ! -f " + quote(abortPath) + " ] || exit 0",
		"  sleep 0.05",
		"done",
		"[ ! -f " + quote(abortPath) + " ] || exit 0",
		quote(cli) + " -action enqueue-completion -completion-queue " + quote(queue),
		"",
	}, "\n")
	ordinaryExclusiveBytes(t, hook, []byte(script))
	if err := os.Chmod(hook, 0700); err != nil {
		t.Fatal(err)
	}
	abort = func() {
		t.Helper()
		if err := os.WriteFile(abortPath, nil, 0600); err != nil {
			t.Error("stop the owned stock callback", err)
			return
		}
		if _, err := os.Stat(entered); errors.Is(err, os.ErrNotExist) {
			return
		}
		for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); time.Sleep(25 * time.Millisecond) {
			if _, err := os.Stat(stopped); err == nil {
				return
			}
		}
		t.Error("owned stock callback exit unconfirmed")
	}
	return hook, entered, release, abort
}

func TestRegisteredStockCallbackAbortsBeforeEnqueue(t *testing.T) {
	work := t.TempDir()
	hook, entered, release, abort := prepareRegisteredStockHook(t, work, filepath.Join(work, "must-not-enqueue"), work)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, hook)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	for {
		if _, err := os.Stat(entered); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("owned callback did not reach its barrier")
		case <-time.After(25 * time.Millisecond):
		}
	}
	abort()
	if err := cmd.Wait(); err != nil {
		t.Fatal("callback did not exit at the barrier", err)
	}
	if _, err := os.Stat(release); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stop exposed an enqueue release", err)
	}
}
