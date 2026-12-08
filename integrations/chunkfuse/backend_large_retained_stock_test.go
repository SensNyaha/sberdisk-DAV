//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const retainedStockSeedLimit = 150 << 20

type retainedStockPlan struct {
	Base, WorkingCopy, Scope                                                            string
	ManifestSHA256, LedgerSHA256, JobSHA256, BindingSHA256, TorrentSHA256, ResumeSHA256 string
	ReservedBytes                                                                       int64
	AttemptedOps                                                                        uint64
}

func TestRetainedLargeOrdinaryStock512MiBRealProvider(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_RETAINED_512_MIB_STOCK") != "1" {
		t.Skip("explicit retained 512 MiB stock continuation")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("real scoped writes require authorization")
	}
	parent, _ := stockLivePaths(t, "SBERDISK_LARGE_STOCK")
	base := filepath.Join(parent, "large-ordinary")
	plan := readRetainedStockPlan(t, base)
	// Refuse to start Transmission until every received-block claim matches
	// the original torrent and deterministic fixture. The audit is nil-writer
	// and read-only; carry its exact GET spend forward without resetting it.
	retainedLargeOrdinaryReadOnlyAudit(t, true)
	retainedStockAdvancePlanLedger(t, base, &plan)
	runLargeOrdinaryStockActor(t, largeStock512MiB, true, &plan)
}

func TestNativeRetainedStockCheckpointPreflight(t *testing.T) {
	if os.Getenv("SBERDISK_RETAINED_STOCK_PREFLIGHT") != "1" {
		t.Skip("explicit read-only retained stock checkpoint validation")
	}
	parent := os.Getenv("SBERDISK_LARGE_STOCK_PARENT")
	if err := privateDir(parent); err != nil {
		t.Fatal("private original parent required", err)
	}
	base := filepath.Join(parent, "large-ordinary")
	plan := readRetainedStockPlan(t, base)
	q, err := openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	_, raw := retainedStockVerify(t, q, base, os.Getenv("SBERDISK_LIVE_TEST_ROOT"), largeStock512MiB, &plan)
	if _, err := retainedStockSeedAddress(raw); err != nil {
		t.Fatal(err)
	}
	retainedLargeOrdinaryReadOnlyAudit(t, true)
	var ledger struct {
		ReservedBytes int64
		AttemptedOps  uint64
	}
	if completionRead(filepath.Join(base, "state", "transfer-budget.json"), &ledger) != nil {
		t.Fatal("retained transfer ledger unavailable after read-only source audit")
	}
	t.Logf("RETAINED_STOCK_CHECKPOINT_PASS received_block_audit=true ledger_bytes=%d attempts=%d", ledger.ReservedBytes, ledger.AttemptedOps)
}

// TestRetainedLargeOrdinaryReadOnlyCorruptionAudit is a separate nil-writer
// audit for a consumed retained actor. It never enqueues or retries the job.
func TestRetainedLargeOrdinaryReadOnlyCorruptionAudit(t *testing.T) {
	if os.Getenv("SBERDISK_RETAINED_STOCK_READONLY_AUDIT") != "1" {
		t.Skip("explicit read-only retained stock corruption audit")
	}
	retainedLargeOrdinaryReadOnlyAudit(t, false)
}

func TestRetainedLargeOrdinaryReadOnlyPreResumeAudit(t *testing.T) {
	if os.Getenv("SBERDISK_RETAINED_STOCK_PRERESUME_AUDIT") != "1" {
		t.Skip("explicit read-only retained stock pre-resume audit")
	}
	retainedLargeOrdinaryReadOnlyAudit(t, true)
}

func retainedLargeOrdinaryReadOnlyAudit(t *testing.T, preResume bool) {
	t.Helper()
	parent, token := stockLivePaths(t, "SBERDISK_LARGE_STOCK")
	base := filepath.Join(parent, "large-ordinary")
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	plan := readRetainedStockPlan(t, base)
	if plan.Scope != root || plan.Base != base || !regexp.MustCompile(largeStock512MiB.scopePattern).MatchString(root) {
		t.Fatal("exact retained stock scope required")
	}
	queue, state, journal, mount := base+"/queue", base+"/state", base+"/journal", base+"/mnt"
	if err := privateDir(base); err != nil {
		t.Fatal("private retained scope required", err)
	}
	if mountInfo, err := os.Stat(mount); err != nil || !mountInfo.IsDir() || exec.Command("mountpoint", "-q", mount).Run() == nil {
		t.Fatal("saved mountpoint must exist and be unmounted", err)
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal("open retained queue", err)
	}
	expectedManifest := os.Getenv("SBERDISK_RETAINED_STOCK_AUDIT_MANIFEST_SHA256")
	expectedJobState, expectedJobAttempts := "blocked", 3
	expectedLedgerBytes, expectedLedgerOps := int64(3_642_753_024), uint64(1737)
	if preResume {
		expectedManifest = plan.ManifestSHA256
		expectedJobState, expectedJobAttempts = "registered", 0
		expectedLedgerBytes, expectedLedgerOps = plan.ReservedBytes, plan.AttemptedOps
		retainedStockVerify(t, q, base, root, largeStock512MiB, &plan)
	}
	if len(expectedManifest) != 64 || errStringHex(expectedManifest) {
		t.Fatal("exact retained manifest SHA-256 required")
	}
	meta := retainedAuditCheckpoint(t, q, base, root, &plan, expectedManifest, expectedJobState, expectedJobAttempts)
	jobPath := filepath.Join(queue, meta.InfoHash+".job")
	startJob := stockSHA256(t, jobPath, 1<<20)
	treePath, bindingPath := filepath.Join(state, "tree.json"), filepath.Join(queue, "binding.json")
	startTree, startBinding := stockSHA256(t, treePath, 1<<20), stockSHA256(t, bindingPath, 4096)
	readClient, err := sdk.New(privateJSONCredentials{path: token})
	if err != nil {
		t.Fatal("construct local no-writer SDK adapter", err)
	}
	readStore, err := chunkfs.NewSberDiskPublicationAdapter(readClient, nil, root, journal, largeStock512MiB.block, largeStock512MiB.maxFile)
	if err != nil {
		t.Fatal("construct local no-writer store", err)
	}
	localNS, err := openNamespaceWithLayout(state, readStore, largeStock512MiB.block, largeStock512MiB.stage,
		largeStock512MiB.stage+largeStock512MiB.block, largeStock512MiB.maxFile,
		namespaceReadOnlyMount, queue, networkPolicy{MaxRequests: 4, BytesPerSecond: 8 << 20})
	if err != nil {
		t.Fatalf("offline local namespace validation failed before API: %v", err)
	}
	if err = q.prepare(context.Background(), localNS, mount); err != nil {
		localNS.close()
		t.Fatalf("offline queue and seal binding validation failed before API: %v", err)
	}
	localNS.close()
	if stockSHA256(t, treePath, 1<<20) != startTree || stockSHA256(t, bindingPath, 4096) != startBinding {
		t.Fatal("offline namespace/queue binding validation changed durable evidence")
	}
	if os.Getenv("SBERDISK_RETAINED_STOCK_LOCAL_ONLY") == "1" {
		t.Log("RETAINED_OFFLINE_NAMESPACE_AND_QUEUE_OPEN_PASS; no provider request made")
		return
	}
	ledgerPath := filepath.Join(state, "transfer-budget.json")
	var ledger struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}
	if completionRead(ledgerPath, &ledger) != nil || ledger.Version != 1 || ledger.Scope != root || ledger.MaximumBytes != largeStock512MiB.ledger ||
		ledger.ReservedBytes != expectedLedgerBytes || ledger.AttemptedOps != expectedLedgerOps {
		t.Fatal("retained cumulative ledger changed; refusing audit")
	}
	startReserved, startOps := ledger.ReservedBytes, ledger.AttemptedOps
	manifests, err := filepath.Glob(filepath.Join(state, "volumes", "*", "manifest.json"))
	if err != nil || len(manifests) != 1 {
		t.Fatal("retained manifest unavailable", err)
	}
	startManifest := stockSHA256(t, manifests[0], 8<<20)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err = readClient.ProfileReachable(ctx); err != nil {
		t.Fatal("verified TLS profile preflight failed", err)
	}
	rootEntry, err := readClient.Find(ctx, root)
	if err != nil || !rootEntry.IsFolder {
		t.Fatal("retained sandbox root not verified as folder", err)
	}
	budgetedStore, err := chunkfs.NewTransferBudget(readStore, state, root, largeStock512MiB.ledger, largeStock512MiB.block, largeStock512MiB.maxFile)
	if err != nil {
		t.Fatal("open retained transfer ledger", err)
	}
	budgetClosed := false
	defer func() {
		if !budgetClosed {
			_ = budgetedStore.Close()
		}
	}()
	mountDone := make(chan error, 1)
	go func() {
		mountDone <- runMultiMountLifecycleLayout(mount, state, budgetedStore, largeStock512MiB.block,
			largeStock512MiB.stage, largeStock512MiB.stage+largeStock512MiB.block, largeStock512MiB.maxFile,
			true, queue, nil, nil, queue, networkPolicy{MaxRequests: 4, BytesPerSecond: 8 << 20})
	}()
	mountDeadline := time.NewTimer(90 * time.Second)
	for exec.Command("mountpoint", "-q", mount).Run() != nil {
		select {
		case mountErr := <-mountDone:
			t.Fatalf("read-only kernel FUSE mount failed: %v", mountErr)
		case <-mountDeadline.C:
			t.Fatal("read-only kernel FUSE mount readiness timed out")
		case <-time.After(100 * time.Millisecond):
		}
	}
	mountDeadline.Stop()
	mounted := true
	stopMount := func() {
		if !mounted {
			return
		}
		mounted = false
		if err := exec.Command("fusermount3", "-u", mount).Run(); err != nil {
			t.Fatal("unmount read-only retained FUSE", err)
		}
		select {
		case err := <-mountDone:
			if err != nil {
				t.Fatal("read-only retained FUSE shutdown", err)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("read-only retained FUSE shutdown timed out")
		}
	}
	defer stopMount()
	seed := largeStockSeed{size: largeStock512MiB.size}
	wantSHA := sha256.New()
	if !preResume {
		if n, err := io.CopyBuffer(wantSHA, io.NewSectionReader(seed, 0, seed.size), make([]byte, 2<<20)); err != nil || n != seed.size {
			stopMount()
			t.Fatal("compute original deterministic seed", err)
		}
	}
	fd, err := os.Open(filepath.Join(mount, largeStockName))
	if err != nil {
		stopMount()
		t.Fatal("open retained final through read-only FUSE", err)
	}
	defer fd.Close()
	var received retainedReceivedAudit
	if preResume {
		resumePath := filepath.Join(base, "stock/client/resume", meta.InfoHash+".resume")
		if stockSHA256(t, resumePath, 1<<20) != plan.ResumeSHA256 {
			t.Fatal("pinned received-block claims changed")
		}
		raw, readErr := os.ReadFile(resumePath)
		claims, parseErr := chunkmerge.ParseTransmission4ResumeBlocks(raw, meta.Files[0].Size)
		if readErr != nil || parseErr != nil {
			fd.Close()
			stopMount()
			t.Fatal("parse pinned Transmission received blocks", errors.Join(readErr, parseErr))
		}
		received, err = auditRetainedReceivedBlocks(ctx, fd, seed, meta, claims)
		if err != nil {
			fd.Close()
			stopMount()
			t.Fatal("received-block pre-resume audit failed", err)
		}
	}
	fullSHA := sha256.New()
	var offset int64
	pieceBuf := make([]byte, meta.PieceLength)
	for index := 0; !preResume && offset < meta.Files[0].Size; index++ {
		want := min(int64(len(pieceBuf)), meta.Files[0].Size-offset)
		if _, err = io.ReadFull(fd, pieceBuf[:want]); err != nil {
			fd.Close()
			stopMount()
			t.Fatalf("read-only source stream stopped at offset=%d: %v", offset, err)
		}
		fullSHA.Write(pieceBuf[:want])
		gotPiece := sha1.Sum(pieceBuf[:want])
		if index >= len(meta.Hashes) || !bytes.Equal(gotPiece[:], meta.Hashes[index][:]) {
			fd.Close()
			stopMount()
			t.Fatalf("read-only torrent piece mismatch index=%d offset=%d", index, offset)
		}
		offset += want
	}
	var extra [1]byte
	if !preResume {
		if n, readErr := fd.Read(extra[:]); n != 0 || !errors.Is(readErr, io.EOF) {
			fd.Close()
			stopMount()
			t.Fatal("read-only final has unexpected trailing bytes", n, readErr)
		}
	}
	if err = fd.Close(); err != nil {
		stopMount()
		t.Fatal("close read-only final", err)
	}
	gotSHA := hex.EncodeToString(fullSHA.Sum(nil))
	wantDigest := hex.EncodeToString(wantSHA.Sum(nil))
	if !preResume && gotSHA != wantDigest {
		stopMount()
		t.Fatalf("read-only full SHA differs from deterministic seed: got=%s want=%s", gotSHA, wantDigest)
	}
	stopMount()
	if err = budgetedStore.Close(); err != nil {
		t.Fatal("close retained transfer ledger", err)
	}
	budgetClosed = true
	if stockSHA256(t, manifests[0], 8<<20) != startManifest || stockSHA256(t, jobPath, 1<<20) != startJob {
		t.Fatal("read-only verification changed durable manifest or completion job")
	}
	if err := exec.Command("mountpoint", "-q", mount).Run(); err == nil {
		t.Fatal("read-only FUSE mount remained active")
	}
	if completionRead(ledgerPath, &ledger) != nil || ledger.Version != 1 || ledger.Scope != root || ledger.MaximumBytes != largeStock512MiB.ledger ||
		ledger.ReservedBytes < startReserved || ledger.AttemptedOps < startOps || ledger.ReservedBytes > ledger.MaximumBytes {
		t.Fatal("read-only ledger reconciliation differs")
	}
	if preResume {
		t.Logf("RETAINED_READONLY_RECEIVED_BLOCK_AUDIT_PASS received=%d missing=%d verified_bytes=%d ledger_bytes=%d ledger_ops=%d", received.ReceivedBlocks, received.MissingBlocks, received.VerifiedBytes, ledger.ReservedBytes, ledger.AttemptedOps)
	} else {
		t.Logf("RETAINED_READONLY_FULL_PIECE_AUDIT_PASS bytes=%d pieces=%d sha256=%s ledger_bytes=%d ledger_ops=%d", offset, len(meta.Hashes), gotSHA, ledger.ReservedBytes, ledger.AttemptedOps)
	}
}

func retainedAuditCheckpoint(t *testing.T, q *completionQueue, base, scope string, plan *retainedStockPlan,
	expectedManifest, expectedJobState string, expectedJobAttempts int) completionTorrent {
	t.Helper()
	if plan.Base != base || plan.Scope != scope || plan.WorkingCopy == base || privateDir(plan.WorkingCopy) != nil {
		t.Fatal("retained actor binding differs")
	}
	torrentPath := filepath.Join(base, "stock/source.torrent")
	if stockSHA256(t, torrentPath, 1<<20) != plan.TorrentSHA256 {
		t.Fatal("retained torrent changed")
	}
	raw, err := os.ReadFile(torrentPath)
	if err != nil {
		t.Fatal("read retained torrent", err)
	}
	meta, err := parseCompletionTorrent(raw)
	if err != nil || len(meta.Files) != 1 || meta.Files[0] != (completionFile{largeStockName, largeStock512MiB.size}) || meta.PieceLength != 256<<10 {
		t.Fatal("retained torrent metadata differs", err)
	}
	jobPath := filepath.Join(q.dir, meta.InfoHash+".job")
	var job completionJob
	jobErr := completionRead(jobPath, &job)
	if jobErr != nil || job.InfoHash != meta.InfoHash || job.State != expectedJobState || job.Attempts != expectedJobAttempts ||
		len(job.Entries) != 0 || !bytes.Equal(job.Metainfo, raw) {
		t.Fatalf("retained job preflight differs: decode=%t infohash=%t state=%s attempts=%d entries=%d metainfo=%t",
			jobErr == nil, job.InfoHash == meta.InfoHash, job.State, job.Attempts, len(job.Entries), bytes.Equal(job.Metainfo, raw))
	}
	manifestPaths, err := filepath.Glob(filepath.Join(base, "state", "volumes", "*", "manifest.json"))
	if err != nil || len(manifestPaths) != 1 || stockSHA256(t, manifestPaths[0], 8<<20) != expectedManifest {
		t.Fatal("retained manifest differs from the exact postrun read-only audit")
	}
	var manifest struct {
		Size           int64
		Pending, Final json.RawMessage
	}
	manifestBytes, manifestErr := os.ReadFile(manifestPaths[0])
	if manifestErr != nil || json.Unmarshal(manifestBytes, &manifest) != nil || manifest.Size != largeStock512MiB.size ||
		string(manifest.Pending) != "null" || string(manifest.Final) != "null" {
		t.Fatalf("retained manifest preflight differs: size=%d pending=%q final=%q", manifest.Size, string(manifest.Pending), string(manifest.Final))
	}
	if pending, err := sdk.ListSandboxPendingUploads(scope, filepath.Join(base, "journal")); err != nil || len(pending) != 0 {
		t.Fatal("retained SDK journal has pending uploads", err)
	}
	return meta
}

func readRetainedStockPlan(t *testing.T, base string) retainedStockPlan {
	t.Helper()
	var plan retainedStockPlan
	name := os.Getenv("SBERDISK_RETAINED_STOCK_PLAN_FILE")
	planSHA := os.Getenv("SBERDISK_RETAINED_STOCK_PLAN_SHA256")
	err := completionRead(name, &plan)
	if name == "" || len(planSHA) != 64 || errStringHex(planSHA) || err != nil || stockSHA256(t, name, 4096) != planSHA {
		t.Fatal("exact retained stock plan required", err)
	}
	return plan
}

func retainedStockAdvancePlanLedger(t *testing.T, base string, plan *retainedStockPlan) {
	t.Helper()
	var ledger struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}
	path := filepath.Join(base, "state", "transfer-budget.json")
	if completionRead(path, &ledger) != nil || ledger.Version != 1 || ledger.Scope != plan.Scope ||
		ledger.MaximumBytes != largeStock512MiB.ledger || ledger.ReservedBytes < plan.ReservedBytes || ledger.AttemptedOps < plan.AttemptedOps {
		t.Fatal("read-only retained audit ledger cannot be carried forward")
	}
	plan.LedgerSHA256 = stockSHA256(t, path, 4096)
	plan.ReservedBytes = ledger.ReservedBytes
	plan.AttemptedOps = ledger.AttemptedOps
}

func TestRetainedStockAdvancePlanLedgerCarriesReadOnlySpend(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	const scope = "/_go_sberdisk_rwtest_v145large_0123456789abcdef"
	ledger := struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}{Version: 1, Scope: scope, MaximumBytes: largeStock512MiB.ledger, ReservedBytes: 1234, AttemptedOps: 7}
	raw, err := json.Marshal(ledger)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(state, "transfer-budget.json")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	plan := retainedStockPlan{Scope: scope, ReservedBytes: 1000, AttemptedOps: 5}
	retainedStockAdvancePlanLedger(t, base, &plan)
	if plan.LedgerSHA256 != stockSHA256(t, path, 4096) || plan.ReservedBytes != ledger.ReservedBytes || plan.AttemptedOps != ledger.AttemptedOps {
		t.Fatal("read-only cumulative spend was not carried into the continuation plan")
	}
}

func errStringHex(value string) bool {
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return true
		}
	}
	return false
}

func stockSHA256(t *testing.T, path string, limit int64) string {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		t.Fatal("retained file missing, oversized or unsafe", err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, limit+1))
	if err = errors.Join(err, f.Close()); err != nil || n != info.Size() {
		t.Fatal("retained file changed while hashing", err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func retainedStockVerify(t *testing.T, q *completionQueue, base, scope string, tier largeStockTier, plan *retainedStockPlan) (completionTorrent, []byte) {
	t.Helper()
	view, viewErr := os.Stat(base)
	copyInfo, copyErr := os.Stat(plan.WorkingCopy)
	if plan.Base != base || plan.Scope != scope || plan.WorkingCopy == base || privateDir(plan.WorkingCopy) != nil || viewErr != nil || copyErr != nil ||
		!os.SameFile(view, copyInfo) {
		t.Fatal("retained actor requires its private bind-mounted working copy")
	}
	torrent := filepath.Join(base, "stock/source.torrent")
	if stockSHA256(t, torrent, 1<<20) != plan.TorrentSHA256 {
		t.Fatal("saved torrent differs")
	}
	raw, err := os.ReadFile(torrent)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := parseCompletionTorrent(raw)
	if err != nil || len(meta.Files) != 1 || meta.Files[0] != (completionFile{largeStockName, tier.size}) {
		t.Fatal("retained metainfo differs from the original fixture", err)
	}
	var job completionJob
	var binding completionBinding
	jobPath := filepath.Join(q.dir, meta.InfoHash+".job")
	bindingPath := filepath.Join(q.dir, "binding.json")
	if stockSHA256(t, jobPath, 1<<20) != plan.JobSHA256 || completionRead(jobPath, &job) != nil ||
		job.InfoHash != meta.InfoHash || job.State != "registered" || job.Attempts != 0 || len(job.Entries) != 0 || !bytes.Equal(raw, job.Metainfo) ||
		stockSHA256(t, bindingPath, 4096) != plan.BindingSHA256 || completionRead(bindingPath, &binding) != nil || binding.State != filepath.Join(base, "state") ||
		binding.Mountpoint != filepath.Join(base, "mnt") || binding.Scope != scope || binding.Backend != "sberdisk" {
		t.Fatal("retained queue registration or mount binding differs")
	}
	resumePath := filepath.Join(base, "stock/client/resume", meta.InfoHash+".resume")
	cachePath := filepath.Join(base, "stock/client/torrents", meta.InfoHash+".torrent")
	if stockSHA256(t, resumePath, 1<<20) != plan.ResumeSHA256 || stockSHA256(t, cachePath, 1<<20) != plan.TorrentSHA256 {
		t.Fatal("saved Transmission resume or cached metainfo differs")
	}
	manifests, err := filepath.Glob(filepath.Join(base, "state/volumes/*/manifest.json"))
	if err != nil || len(manifests) != 1 || stockSHA256(t, manifests[0], 8<<20) != plan.ManifestSHA256 {
		t.Fatal("retained manifest differs", err)
	}
	var manifest struct {
		Size, BlockBytes int64
		Pending, Final   json.RawMessage
	}
	m, err := os.ReadFile(manifests[0])
	if err != nil || json.Unmarshal(m, &manifest) != nil || manifest.Size != tier.size || manifest.BlockBytes != tier.block ||
		string(manifest.Pending) != "null" || string(manifest.Final) != "null" {
		t.Fatal("retained manifest still has an intent or differs", err)
	}
	if pending, err := sdk.ListSandboxPendingUploads(scope, filepath.Join(base, "journal")); err != nil || len(pending) != 0 {
		t.Fatal("retained scope still has SDK pending markers", err)
	}
	ledgerPath := filepath.Join(base, "state/transfer-budget.json")
	var ledger struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}
	if stockSHA256(t, ledgerPath, 4096) != plan.LedgerSHA256 || completionRead(ledgerPath, &ledger) != nil ||
		ledger.Version != 1 || ledger.Scope != scope || ledger.MaximumBytes != tier.ledger || ledger.ReservedBytes <= 0 || ledger.ReservedBytes >= tier.ledger ||
		ledger.ReservedBytes != plan.ReservedBytes || ledger.AttemptedOps == 0 || ledger.AttemptedOps != plan.AttemptedOps {
		t.Fatal("retained cumulative ledger differs")
	}
	return meta, raw
}

var retainedStockAnnounce = regexp.MustCompile(`^d8:announce([0-9]+):(http://(127\.0\.0\.1:[0-9]+)/announce)4:info`)

func retainedStockSeedAddress(raw []byte) (string, error) {
	match := retainedStockAnnounce.FindSubmatch(raw)
	if len(match) != 4 || string(match[1]) != strconv.Itoa(len(match[2])) {
		return "", errors.New("original IPv4 loopback announce required")
	}
	_, port, err := net.SplitHostPort(string(match[3]))
	n, convErr := strconv.Atoi(port)
	if err != nil || convErr != nil || n < 1024 || n > 65535 {
		return "", errors.New("invalid saved loopback port")
	}
	return string(match[3]), nil
}

func startRetainedStockWebseed(t *testing.T, raw []byte, handler http.Handler) *httptest.Server {
	t.Helper()
	address, err := retainedStockSeedAddress(raw)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal("original loopback webseed port is unavailable", err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	return server
}

type retainedStockSeedWriter struct {
	http.ResponseWriter
	reserved *atomic.Int64
}

func (w retainedStockSeedWriter) Write(p []byte) (int, error) {
	if w.reserved.Add(int64(len(p))) > retainedStockSeedLimit {
		return 0, fmt.Errorf("retained stock webseed exceeds %d bytes", retainedStockSeedLimit)
	}
	return w.ResponseWriter.Write(p)
}

func TestRetainedStockSeedAddressRejectsUnrelatedEndpoint(t *testing.T) {
	url := "http://127.0.0.1:55555/announce"
	raw := fmt.Appendf(nil, "d8:announce%d:%s4:info", len(url), url)
	if got, err := retainedStockSeedAddress(raw); err != nil || got != "127.0.0.1:55555" {
		t.Fatal("retained loopback port not preserved", got, err)
	}
	for _, bad := range []string{
		fmt.Sprintf("d8:announce%d:%s4:info", len(url)+1, url),
		"d8:announce29:http://10.0.0.1:55555/announce4:info",
		"d8:announce28:http://127.0.0.1:102/announce4:info",
	} {
		if _, err := retainedStockSeedAddress([]byte(bad)); err == nil {
			t.Fatal("invalid saved webseed accepted")
		}
	}
}

func TestRetainedStockSeedCannotServeBeyondAllowance(t *testing.T) {
	var reserved atomic.Int64
	reserved.Store(retainedStockSeedLimit - 1)
	response := httptest.NewRecorder()
	w := retainedStockSeedWriter{response, &reserved}
	if n, err := w.Write([]byte{1}); n != 1 || err != nil {
		t.Fatal("last budgeted byte was refused", n, err)
	}
	if n, err := w.Write([]byte{2}); n != 0 || err == nil || response.Body.Len() != 1 {
		t.Fatal("retained seed exceeded its budget", n, err)
	}
}
