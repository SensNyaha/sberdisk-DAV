//go:build linux

// Offline is the default backend. Explicit sandbox, credential, journal,
// resource and write-approval gates enable the experimental real-provider
// multi-file FUSE backend; ordinary rclone remains read-only.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type rootNode struct {
	fs.Inode
	mu       sync.Mutex
	vol      *chunkfs.Volume
	dir      string
	fileName string
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) < 240 &&
		!strings.ContainsAny(name, "/\\\x00\r\n")
}
func (r *rootNode) addFile(ctx context.Context, name string) *fs.Inode {
	node := r.NewPersistentInode(ctx, &fileNode{vol: r.vol}, fs.StableAttr{
		Mode: syscall.S_IFREG, Ino: 2})
	r.AddChild(name, node, true)
	return node
}
func (r *rootNode) OnAdd(ctx context.Context) {
	if r.fileName != "" {
		r.addFile(ctx, r.fileName)
	}
}
func (r *rootNode) Getattr(ctx context.Context, fh fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	out.Mode = syscall.S_IFDIR | 0700
	setMountOwner(&out.Attr)
	return 0
}
func (r *rootNode) Create(ctx context.Context, name string, flags uint32, mode uint32, out *fuse.EntryOut) (*fs.Inode, fs.FileHandle, uint32, syscall.Errno) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !validName(name) {
		return nil, nil, 0, syscall.EINVAL
	}
	if r.fileName != "" {
		return nil, nil, 0, syscall.ENOSPC
	}
	// Persist the namespace BEFORE advertising the new inode.
	path := filepath.Join(r.dir, "file.name")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, nil, 0, syscall.EIO
	}
	if _, err = f.WriteString(name); err != nil {
		f.Close()
		return nil, nil, 0, syscall.EIO
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return nil, nil, 0, syscall.EIO
	}
	if err = f.Close(); err != nil {
		return nil, nil, 0, syscall.EIO
	}
	// fsync directory for durability of create.
	dd, err := os.Open(r.dir)
	if err != nil {
		return nil, nil, 0, syscall.EIO
	}
	err = dd.Sync()
	dd.Close()
	if err != nil {
		return nil, nil, 0, syscall.EIO
	}
	r.fileName = name
	inode := r.addFile(ctx, name)
	out.Attr.Mode = syscall.S_IFREG | 0600
	setMountOwner(&out.Attr)
	return inode, nil, fuse.FOPEN_DIRECT_IO, 0
}
func (r *rootNode) Unlink(context.Context, string) syscall.Errno { return syscall.ENOTSUP }
func (r *rootNode) Rmdir(context.Context, string) syscall.Errno  { return syscall.ENOTSUP }
func (r *rootNode) Rename(context.Context, string, fs.InodeEmbedder, string, uint32) syscall.Errno {
	return syscall.ENOTSUP
}

type fileNode struct {
	fs.Inode
	vol *chunkfs.Volume
}

func (f *fileNode) Getattr(ctx context.Context, fh fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	out.Mode = syscall.S_IFREG | 0600
	out.Size = uint64(f.vol.Size())
	setMountOwner(&out.Attr)
	return 0
}
func (f *fileNode) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	if flags&syscall.O_TRUNC != 0 && f.vol.Size() != 0 {
		return nil, 0, syscall.ENOTSUP
	}
	return nil, fuse.FOPEN_DIRECT_IO, 0
}
func (f *fileNode) Read(ctx context.Context, fh fs.FileHandle, buf []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	n, err := f.vol.ReadAt(ctx, buf, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, syscall.EIO
	}
	return fuse.ReadResultData(buf[:n]), 0
}
func (f *fileNode) Write(ctx context.Context, fh fs.FileHandle, p []byte, off int64) (uint32, syscall.Errno) {
	n, err := f.vol.WriteAt(ctx, p, off)
	return treeWriteResult(off, len(p), n, err)
}
func (f *fileNode) Fsync(ctx context.Context, fh fs.FileHandle, flags uint32) syscall.Errno {
	if err := f.vol.Sync(ctx); err != nil {
		return syscall.EIO
	}
	return 0
}
func (f *fileNode) Setattr(ctx context.Context, fh fs.FileHandle, in *fuse.SetAttrIn, out *fuse.AttrOut) syscall.Errno {
	if sz, ok := in.GetSize(); ok && sz != uint64(f.vol.Size()) {
		return syscall.ENOTSUP
	}
	return f.Getattr(ctx, fh, out)
}
func main() {
	var mountpoint, state, offlineCloud string
	var blockBytes, stageBytes, totalStageBytes, expectedSize, liveMaxBytes, liveTransferBytes int64
	var networkRateMiBps int64
	var networkMaxRequests int
	var action, logicalFile, expectedHash, backend, sandboxRoot, tokenFile, sdkJournal, canaryID string
	var canarySize int64
	flag.StringVar(&canaryID, "canary-id", "", "unique v101<lowercase-alphanumeric> isolated test identifier")
	flag.Int64Var(&canarySize, "canary-bytes", 2<<20, "canary logical size: 1..8 MiB; under the per-file and transfer caps")
	var confirmComplete, approveDelete, approveLiveWrites, approveLiveCleanup bool
	flag.StringVar(&backend, "backend", "offline", "offline (default) or sberdisk guarded sandbox-only")
	flag.StringVar(&sandboxRoot, "sandbox-root", "", "dedicated existing SberDisk test root, never a personal folder")
	flag.StringVar(&tokenFile, "token-file", "", "private 0600 JSON Authorization cookie file; never logged")
	flag.StringVar(&sdkJournal, "sdk-journal-dir", "", "pre-existing private 0700 SDK upload-session quarantine directory")
	flag.BoolVar(&approveLiveWrites, "approve-live-writes", false, "explicitly allow live test-sandbox uploads, separate from cleanup")
	flag.BoolVar(&approveLiveCleanup, "approve-live-cleanup", false, "explicitly allow live test-sandbox chunk deletion, separate from writes")
	var approveTrashPurge bool
	flag.BoolVar(&approveTrashPurge, "approve-trash-purge", false, "explicit irreversible exact-owned-ID trash purge consent; separate from soft-delete")
	flag.Int64Var(&liveMaxBytes, "max-live-file-bytes", chunkfs.DefaultLiveObjectMax, fmt.Sprintf("per-file test cap (ordinary files layout up to %d bytes)", chunkfs.MaxLivePublicationBytes))
	flag.Int64Var(&liveTransferBytes, "max-live-transfer-bytes", 500_000_000, fmt.Sprintf("cumulative cloud payload cap (<=%d bytes, <=%d for ordinary files over 1 GiB)", chunkfs.MaxLiveTransferBudget, chunkfs.MaxLargeLiveTransferBudget))
	var multi, readOnly, legacyPublication bool
	var finalSpoolMax int64
	var autoReconcilePublication bool
	flag.BoolVar(&autoReconcilePublication, "auto-reconcile-publication", false, "bounded GET-only reconciliation of interrupted ordinary final uploads; never replay an unknown POST")
	flag.Int64Var(&finalSpoolMax, "final-spool-max-bytes", 0, "opt-in private final assembly on disk; 0 preserves default, up to 4 GiB with 2 GiB free-space floor")
	flag.BoolVar(&legacyPublication, "legacy-publication", false, "create a new experimental legacy final layout; existing namespaces always retain their original layout")
	flag.BoolVar(&readOnly, "read-only", false, "kernel read-only multi-file mount; no SDK writer is created")
	flag.StringVar(&action, "action", "mount", "mount, preflight, canary-write/check/resume/recover-block/recover-final/cleanup/recover-cleanup, finalize, finalize-batch, recover-final, cleanup, recover-acknowledged-block, increase-transfer-limit, reserve-readback-budget, plan/apply-pending-block-rotation, plan/execute/recover/resume/review-interrupted-completion-gc, plan/execute/recover/resume-completion-purge, completion-cleanup-status")
	var gcPlanOutput string
	flag.StringVar(&gcPlanOutput, "gc-plan-output", "", "new private observation-only GC plan; never deletion authorization")
	var extendedGCReview bool
	flag.BoolVar(&extendedGCReview, "gc-extended-review", false, "observation-only GC report for up to 8192 references; cannot authorize cleanup")
	var gcPlanFile, gcPlanApproval string
	var gcMaxSourceDeletes int
	flag.StringVar(&gcPlanFile, "gc-plan-file", "", "existing private completed-torrent GC plan")
	flag.StringVar(&gcPlanApproval, "gc-plan-sha256", "", "exact reviewed plan SHA256; execution also requires explicit deletion approvals")
	flag.IntVar(&gcMaxSourceDeletes, "gc-max-source-deletes", 0, "bound each manual source cleanup pass to 1..64 deletes; bound persists across resumes")
	var purgePlanOutput, purgePlanFile, purgePlanApproval string
	var purgeMaxSourceDeletes int
	flag.StringVar(&purgePlanOutput, "purge-plan-output", "", "new private observation-only whole-list purge plan")
	flag.StringVar(&purgePlanFile, "purge-plan-file", "", "existing exact reviewed private purge plan")
	flag.StringVar(&purgePlanApproval, "purge-plan-sha256", "", "exact reviewed purge plan SHA256; never permission by itself")
	flag.IntVar(&purgeMaxSourceDeletes, "purge-max-source-deletes", 0, "bound each manual permanent purge pass to 1..64 deletes; bound persists across resumes")
	var finalBatchFile string
	var completionQueueDir, completionTorrentFile, completionInfoHash string
	flag.StringVar(&completionQueueDir, "completion-queue", "", "private durable queue binding on multi mount; read-only restores seals without a worker")
	var cleanupPolicyFile, cleanupPolicyApproval string
	var cleanupResumeRecovered bool
	flag.BoolVar(&cleanupResumeRecovered, "completion-cleanup-resume-recovered", false, "explicitly resume an exact-policy GET-recovered GC tx before exposing the RW mount; never recover/replay unknown intents")
	flag.StringVar(&cleanupPolicyFile, "completion-cleanup-policy", "", "private exact-ID or bounded owned-source soft-delete policy for experimental owner-side cleanup")
	flag.StringVar(&cleanupPolicyApproval, "completion-cleanup-policy-sha256", "", "exact policy SHA256; mount also requires explicit chunk/live cleanup approvals")
	flag.StringVar(&completionTorrentFile, "completion-torrent", "", "original private .torrent for register-completion")
	flag.StringVar(&completionInfoHash, "completion-infohash", "", "registered v1 infohash; enqueue defaults to TR_TORRENT_HASH")
	flag.StringVar(&finalBatchFile, "final-manifest", "", "private JSON list of completed file/size/sha256 entries for finalize-batch")
	flag.StringVar(&logicalFile, "file", "", "relative logical file path for finalization")
	flag.StringVar(&expectedHash, "expected-sha256", "", "independent trusted full-file SHA256 required before publication")
	flag.Int64Var(&expectedSize, "expected-size", -1, "trusted full-file size")
	flag.BoolVar(&confirmComplete, "confirm-client-complete", false, "operator confirms torrent client completed and verified this file")
	flag.BoolVar(&approveDelete, "approve-chunk-delete", false, "explicit approval for offline post-publication temporary chunk cleanup")
	flag.BoolVar(&multi, "multi", false, "experimental persistent directories and multiple offline file volumes")
	flag.StringVar(&mountpoint, "mountpoint", "", "existing Linux mount directory")
	flag.StringVar(&state, "state", "", "private persistent local journal directory")
	flag.StringVar(&offlineCloud, "offline-cloud", "", "separate local filesystem emulator directory")
	flag.Int64Var(&blockBytes, "block-bytes", 256<<10, "immutable block size")
	flag.Int64Var(&stageBytes, "stage-max-bytes", 1<<20, "max per-file staged dirty payload bytes")
	flag.Int64Var(&totalStageBytes, "total-stage-max-bytes", 64<<20, "max total staged payload across all files")
	flag.IntVar(&networkMaxRequests, "network-max-requests", chunkfs.DefaultNetworkConcurrentRequests, "maximum concurrent backend operations per FUSE namespace (1..64)")
	flag.Int64Var(&networkRateMiBps, "network-rate-mibps", chunkfs.DefaultNetworkBytesPerSecond/(1<<20), "shared application payload pacing MiB/s per FUSE namespace (1..1024)")
	var ownerPurgeFile, ownerPurgeSHA string
	var ownerPurgeResume bool
	flag.StringVar(&ownerPurgeFile, "completion-purge-policy", "", "private bounded permanent-purge policy for dynamically owned completed GC jobs")
	flag.StringVar(&ownerPurgeSHA, "completion-purge-policy-sha256", "", "exact permanent-purge policy SHA256; requires separate trash/live-cleanup approvals")
	flag.BoolVar(&ownerPurgeResume, "completion-purge-resume-recovered", false, "explicitly resume same-policy GET-recovered untouched purge sources before exposing RW mount")
	var rotationOutput, rotationFile, rotationApproval string
	var approveRotation, approveTransferIncrease bool
	flag.StringVar(&rotationOutput, "lifecycle-rotation-output", "", "new private observation-only cumulative policy/transfer limit change plan")
	flag.StringVar(&rotationFile, "lifecycle-rotation-plan", "", "exact reviewed local cumulative policy/transfer limit plan")
	flag.StringVar(&rotationApproval, "lifecycle-rotation-sha256", "", "exact local rotation plan SHA256")
	flag.BoolVar(&approveRotation, "approve-lifecycle-expansion", false, "explicitly authorize the reviewed cumulative policy ceilings without spend reset")
	flag.BoolVar(&approveTransferIncrease, "approve-transfer-limit-increase", false, "separately authorize the exact reviewed transfer ceiling increase; spent bytes/ops preserved")
	var transferLedgerSHA string
	var newTransferLimit, readbackBytes int64
	var approveReadbackReservation bool
	flag.Int64Var(&readbackBytes, "readback-bytes", 0, "reviewed ordinary final size for a bounded independent readback")
	flag.BoolVar(&approveReadbackReservation, "approve-readback-budget-reservation", false, "reserve reviewed final size plus one byte and three logical operations without cloud access")
	flag.StringVar(&transferLedgerSHA, "transfer-ledger-sha256", "", "exact reviewed SHA256 of the stopped namespace transfer ledger")
	flag.Int64Var(&newTransferLimit, "new-transfer-limit-bytes", 0, "explicit higher cumulative limit for increase-transfer-limit")
	var blockPlanPath, blockPlanSHA, blockPredecessorFile string
	flag.StringVar(&blockPlanPath, "pending-block-plan", "", "private local plan path for one reviewed pending block generation")
	flag.StringVar(&blockPlanSHA, "pending-block-plan-sha256", "", "exact approved plan SHA256 for a local pending block rotation")
	flag.StringVar(&blockPredecessorFile, "pending-block-predecessor", "", "private exact predecessor block bytes for local pending block rotation; verified against manifest SHA")
	var acknowledgment acknowledgedBlockReview
	flag.Int64Var(&acknowledgment.Index, "acknowledged-block-index", -1, "current immutable block index for exact receipt recovery")
	flag.Int64Var(&acknowledgment.ProviderID, "acknowledged-block-id", 0, "independently reviewed provider ID of that exact generation")
	flag.StringVar(&acknowledgment.MarkerSHA, "acknowledged-marker-sha256", "", "exact reviewed SHA256 of the original acknowledged SDK marker")
	flag.StringVar(&acknowledgment.LedgerSHA, "acknowledged-ledger-sha256", "", "exact reviewed SHA256 of the current cumulative transfer ledger")
	flag.Parse()
	if finalSpoolMax != 0 && (finalSpoolMax <= chunkfs.FinalDiskSpoolMaxBytes || finalSpoolMax > chunkfs.MaxLivePublicationBytes ||
		action != "mount" || !multi || readOnly || completionQueueDir == "") {
		log.Fatal("final spool opt-in requires a writable multi-file completion mount and a limit above 32 MiB up to 4 GiB")
	}
	if action == reserveReadbackBudgetAction || readbackBytes != 0 || approveReadbackReservation {
		allowed := action == reserveReadbackBudgetAction && backend == "sberdisk" && multi && approveReadbackReservation && flag.NArg() == 0
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "action", "backend", "multi", "state", "completion-queue", "sandbox-root", "max-live-file-bytes", "transfer-ledger-sha256", "readback-bytes", "approve-readback-budget-reservation":
			default:
				allowed = false
			}
		})
		if !allowed {
			log.Fatal("local readback reservation requires exact approval and forbids credentials, mount and provider flags")
		}
		before, after, err := reserveReadbackBudget(context.Background(), state, completionQueueDir, sandboxRoot, transferLedgerSHA, readbackBytes, liveMaxBytes)
		if err != nil {
			log.Fatal("local readback reservation refused; check the original stopped namespace and reviewed ledger")
		}
		fmt.Printf("CHUNKFS_READBACK_BUDGET_RESERVED_PASS maximum_bytes=%d reserved_bytes=%d attempted_ops=%d payload_delta=%d operation_delta=%d no_cloud=true\n",
			after.MaximumBytes, after.ReservedBytes, after.AttemptedOps, after.ReservedBytes-before.ReservedBytes, after.AttemptedOps-before.AttemptedOps)
		return
	}
	if action == increaseTransferLimitAction || transferLedgerSHA != "" || newTransferLimit != 0 {
		allowed := action == increaseTransferLimitAction && backend == "sberdisk" && multi && approveTransferIncrease && flag.NArg() == 0
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "action", "backend", "multi", "state", "completion-queue", "sandbox-root", "max-live-file-bytes", "transfer-ledger-sha256", "new-transfer-limit-bytes", "approve-transfer-limit-increase":
			default:
				allowed = false
			}
		})
		if !allowed {
			log.Fatal("local transfer increase requires exact approval and forbids credentials, mount and provider flags")
		}
		before, after, err := increaseTransferLimit(context.Background(), state, completionQueueDir, sandboxRoot, transferLedgerSHA, newTransferLimit, liveMaxBytes)
		if err != nil {
			log.Fatal("local transfer increase refused; check the original stopped namespace and reviewed ledger")
		}
		fmt.Printf("CHUNKFS_TRANSFER_LIMIT_INCREASE_PASS previous_bytes=%d maximum_bytes=%d reserved_bytes=%d attempted_ops=%d no_cloud=true\n",
			before.MaximumBytes, after.MaximumBytes, after.ReservedBytes, after.AttemptedOps)
		return
	}
	if action == recoverAcknowledgedBlock || acknowledgment != (acknowledgedBlockReview{Index: -1}) {
		allowed := action == recoverAcknowledgedBlock && backend == "sberdisk" && multi && flag.NArg() == 0
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "action", "backend", "multi", "state", "completion-queue", "sdk-journal-dir", "file", "sandbox-root", "token-file", "block-bytes", "stage-max-bytes", "max-live-file-bytes", "acknowledged-block-index", "acknowledged-block-id", "acknowledged-marker-sha256", "acknowledged-ledger-sha256":
			default:
				allowed = false
			}
		})
		if !allowed {
			log.Fatal("acknowledged block recovery forbids mutation approvals and unrelated flags")
		}
		cfg := liveConfig{State: state, SandboxRoot: sandboxRoot, TokenFile: tokenFile, JournalDir: sdkJournal,
			Action: action, MaxFinalBytes: liveMaxBytes, BlockBytes: blockBytes}
		if err := runAcknowledgedBlockRecovery(context.Background(), cfg, completionQueueDir, logicalFile, stageBytes, acknowledgment); err != nil {
			logProviderFailure(err)
			log.Fatal("acknowledged block receipt recovery stopped; inspect the original marker, receipt and ledger")
		}
		return
	}
	if extendedGCReview && action != "plan-completion-gc" {
		log.Fatal("-gc-extended-review requires -action plan-completion-gc")
	}
	if gcMaxSourceDeletes < 0 || gcMaxSourceDeletes > maxCleanupPassSources || gcMaxSourceDeletes > 0 && action != "execute-completion-gc" && action != "resume-completion-gc" {
		log.Fatal("-gc-max-source-deletes requires execute-completion-gc or resume-completion-gc and a bound of 1..64")
	}
	if purgeMaxSourceDeletes < 0 || purgeMaxSourceDeletes > maxCleanupPassSources || purgeMaxSourceDeletes > 0 && action != "execute-completion-purge" && action != "resume-completion-purge" {
		log.Fatal("-purge-max-source-deletes requires execute-completion-purge or resume-completion-purge and a bound of 1..64")
	}
	blockRotationAction := action == planPendingBlockRotation || action == applyPendingBlockRotation
	if blockRotationAction || blockPlanPath != "" || blockPlanSHA != "" || blockPredecessorFile != "" {
		allowed := blockRotationAction && backend == "sberdisk" && multi && flag.NArg() == 0
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "action", "backend", "multi", "state", "completion-queue", "sdk-journal-dir", "file", "pending-block-plan", "pending-block-plan-sha256", "pending-block-predecessor", "block-bytes", "stage-max-bytes", "max-live-file-bytes":
			default:
				allowed = false
			}
		})
		if !allowed {
			log.Fatal("local pending block rotation forbids credentials, cloud operations and unrelated flags")
		}
		if err := runPendingBlockRotationCLI(context.Background(), action, state, completionQueueDir, sdkJournal, logicalFile, blockPlanPath, blockPlanSHA, blockBytes, stageBytes, liveMaxBytes, blockPredecessorFile); err != nil {
			logCleanupFailure(&cleanupStageError{"guard", err})
			log.Fatal("local pending block rotation refused; evidence retained")
		}
		return
	}
	rotationAction := action == "plan-lifecycle-rotation" || action == "apply-lifecycle-rotation" || action == "recover-lifecycle-rotation"
	if rotationAction || rotationOutput != "" || rotationFile != "" || rotationApproval != "" || approveRotation || approveTransferIncrease {
		if !rotationAction || backend != "sberdisk" || !multi || readOnly || tokenFile != "" || mountpoint != "" || sandboxRoot != "" || approveLiveWrites || approveLiveCleanup || approveDelete || approveTrashPurge || offlineCloud != "" || cleanupResumeRecovered || ownerPurgeResume || completionTorrentFile != "" || completionInfoHash != "" || gcPlanFile != "" || gcPlanOutput != "" || gcPlanApproval != "" || purgePlanFile != "" || purgePlanOutput != "" || purgePlanApproval != "" || finalBatchFile != "" || confirmComplete || expectedHash != "" || expectedSize != -1 || logicalFile != "" {
			log.Fatal("local policy rotation forbids credentials, cloud mutation roles and unrelated actions")
		}
		if err := runLifecycleRotationCLI(context.Background(), action, state, completionQueueDir, sdkJournal, cleanupPolicyFile, cleanupPolicyApproval, ownerPurgeFile, ownerPurgeSHA, liveTransferBytes, rotationOutput, rotationFile, rotationApproval, approveRotation, approveTransferIncrease); err != nil {
			logCleanupFailure(&cleanupStageError{"guard", err})
			log.Fatal("local policy rotation refused; evidence retained")
		}
		return
	}

	ownerPurgeRequested := ownerPurgeFile != "" || ownerPurgeSHA != "" || ownerPurgeResume
	var ownerPurgeConfig *completionOwnerPurgeConfig
	if ownerPurgeRequested {
		if action != "mount" || backend != "sberdisk" || !multi || readOnly || completionQueueDir == "" || !filepath.IsAbs(ownerPurgeFile) || !validGCSHA(ownerPurgeSHA) || !approveTrashPurge || !approveLiveCleanup || cleanupResumeRecovered && ownerPurgeResume || purgePlanFile != "" || purgePlanOutput != "" || purgePlanApproval != "" {
			log.Fatal("owner purge requires original live RW multi namespace/queue, private policy/hash and separate trash-purge/live-cleanup approvals")
		}
		policy, e := readOwnerPurgePolicy(ownerPurgeFile, ownerPurgeSHA)
		if e != nil {
			log.Fatal("private owner purge policy invalid; no SDK action")
		}
		if policy.Owned.State != state || policy.Owned.Queue != completionQueueDir || policy.Owned.Scope != sandboxRoot {
			log.Fatal("owner purge policy does not match original namespace")
		}
		ownerPurgeConfig = &completionOwnerPurgeConfig{Policy: policy, SHA256: ownerPurgeSHA, Journal: sdkJournal, ResumeRecovered: ownerPurgeResume}
	}

	var cleanupConfig *completionCleanupConfig
	if cleanupPolicyFile != "" || cleanupPolicyApproval != "" || cleanupResumeRecovered {
		if action != "mount" || backend != "sberdisk" || !multi || readOnly || completionQueueDir == "" || !filepath.IsAbs(cleanupPolicyFile) || !validGCSHA(cleanupPolicyApproval) || !approveDelete || !approveLiveCleanup || approveTrashPurge && !ownerPurgeRequested {
			log.Fatal("owner cleanup requires live RW multi mount, original queue, exact private policy/hash and separate chunk/live-cleanup approvals; purge forbidden")
		}
		policy, err := readCleanupPolicy(cleanupPolicyFile, cleanupPolicyApproval)
		if err != nil {
			log.Fatal("private owner cleanup policy invalid; no SDK action")
		}
		first := policy.binding()
		if first.State != state || first.Queue != completionQueueDir || first.Scope != sandboxRoot {
			log.Fatal("owner cleanup policy does not match original state/queue/scope")
		}
		cleanupConfig = &completionCleanupConfig{Policy: policy, SHA256: cleanupPolicyApproval, Journal: sdkJournal, ResumeRecovered: cleanupResumeRecovered}
	}
	purgeAction := action == "plan-completion-purge" || action == "execute-completion-purge" || action == "resume-completion-purge" || action == "recover-completion-purge"
	if purgeAction || purgePlanOutput != "" || purgePlanFile != "" || purgePlanApproval != "" || approveTrashPurge && !ownerPurgeRequested {
		if !purgeAction || backend != "sberdisk" || offlineCloud != "" || !multi || completionQueueDir == "" || !filepath.IsAbs(mountpoint) || readOnly || approveLiveWrites || approveDelete || confirmComplete || logicalFile != "" || expectedHash != "" || expectedSize != -1 || finalBatchFile != "" || completionTorrentFile != "" || completionInfoHash != "" || gcPlanOutput != "" || gcPlanFile != "" || gcPlanApproval != "" {
			log.Fatal("purge requires original live multi namespace/queue/mountpoint; unrelated options forbidden")
		}
		if action == "plan-completion-purge" {
			if !filepath.IsAbs(purgePlanOutput) || purgePlanFile != "" || purgePlanApproval != "" || approveTrashPurge || approveLiveCleanup {
				log.Fatal("purge review requires a new private output and forbids mutation approvals")
			}
		} else {
			if !filepath.IsAbs(purgePlanFile) || !validGCSHA(purgePlanApproval) || purgePlanOutput != "" {
				log.Fatal("purge execution/recovery requires exact private plan/hash")
			}
			if action == "recover-completion-purge" {
				if approveTrashPurge || approveLiveCleanup {
					log.Fatal("GET-only purge recovery forbids mutation approvals")
				}
			} else if !approveTrashPurge || !approveLiveCleanup {
				log.Fatal("irreversible purge requires separate -approve-trash-purge and -approve-live-cleanup")
			}
		}
	}
	gcExecution := action == "execute-completion-gc" || action == "resume-completion-gc" || action == "recover-completion-gc"
	gcInterruptedReview := action == "review-interrupted-completion-gc"
	if gcExecution || gcInterruptedReview || gcPlanFile != "" || gcPlanApproval != "" {
		if (!gcExecution && !gcInterruptedReview) || !multi || completionQueueDir == "" || !filepath.IsAbs(mountpoint) || !filepath.IsAbs(gcPlanFile) || !validGCSHA(gcPlanApproval) || gcPlanOutput != "" || readOnly || approveLiveWrites || confirmComplete || logicalFile != "" || expectedHash != "" || expectedSize != -1 || finalBatchFile != "" || completionTorrentFile != "" || completionInfoHash != "" {
			log.Fatal("GC execution/recovery requires original multi namespace/queue/mountpoint and exact private plan/hash; unrelated options forbidden")
		}
		if action == "recover-completion-gc" || gcInterruptedReview {
			if approveDelete || approveLiveCleanup || approveTrashPurge {
				log.Fatal("GET-only GC recovery forbids mutation approvals")
			}
		} else if !approveDelete {
			log.Fatal("GC execution requires explicit -approve-chunk-delete")
		}
	}
	switch action {
	case "register-completion", "enqueue-completion", "retry-completion", "completion-status", "completion-cleanup-status", "reconcile-cleanup-events":
		if approveLiveWrites || approveLiveCleanup || approveDelete {
			log.Fatal("local completion actions forbid cloud mutation approvals")
		}
		if err := runCompletionCLI(action, completionQueueDir, completionTorrentFile, completionInfoHash); err != nil {
			log.Fatal("local completion action failed; queue retained")
		}
		return
	}
	if action == "plan-completion-gc" || gcPlanOutput != "" {
		if action != "plan-completion-gc" || !multi || completionQueueDir == "" || !validCompletionHash(completionInfoHash) || !filepath.IsAbs(mountpoint) || !filepath.IsAbs(gcPlanOutput) || approveLiveWrites || approveLiveCleanup || approveDelete || confirmComplete || logicalFile != "" || expectedHash != "" || expectedSize != -1 || readOnly || finalBatchFile != "" || completionTorrentFile != "" {
			log.Fatal("GC plan requires -multi, original -completion-queue/-mountpoint, -completion-infohash and new -gc-plan-output; mutation/finalization options forbidden")
		}
		if offlineCloud != "" && containedPath(gcPlanOutput, offlineCloud) {
			log.Fatal("GC plan output must be outside offline cloud data")
		}
	}
	sealedFinalRecovery := action == "recover-final" && completionQueueDir != ""
	if sealedFinalRecovery && (!multi || !filepath.IsAbs(completionQueueDir) || !filepath.IsAbs(mountpoint) || logicalFile == "" || approveLiveWrites || approveLiveCleanup || approveDelete || confirmComplete || expectedHash != "" || expectedSize != -1) {
		log.Fatal("sealed final recovery requires the original multi namespace, queue, mountpoint and logical file; mutation approvals are forbidden")
	}
	if completionQueueDir != "" && (!multi || action != "mount" && action != "plan-completion-gc" && !gcExecution && !gcInterruptedReview && !purgeAction && !sealedFinalRecovery) {
		log.Fatal("completion queue requires an explicit multi-file mount")
	}
	if completionTorrentFile != "" || completionInfoHash != "" && action != "plan-completion-gc" {
		log.Fatal("completion producer options require a local completion action")
	}
	if completionQueueDir != "" && backend == "sberdisk" && (containedPath(completionQueueDir, sdkJournal) || containedPath(sdkJournal, completionQueueDir) || containedPath(tokenFile, completionQueueDir)) {
		log.Fatal("completion queue must be separate from credentials and SDK journal")
	}
	var finalBatch []finalBatchEntry
	if action == "finalize-batch" || finalBatchFile != "" {
		if action != "finalize-batch" || finalBatchFile == "" || !multi || !confirmComplete || logicalFile != "" || expectedHash != "" || expectedSize != -1 || approveDelete || approveLiveCleanup {
			log.Fatal("finalize-batch requires -multi -confirm-client-complete -final-manifest; omit single-file/deletion options")
		}
		var err error
		finalBatch, err = readFinalBatch(finalBatchFile)
		if err != nil {
			log.Fatal(err)
		}
	}
	batchCtx := context.Background()
	if action == "finalize-batch" || action == "plan-completion-gc" || gcExecution || gcInterruptedReview || purgeAction || sealedFinalRecovery {
		var stopBatch context.CancelFunc
		batchCtx, stopBatch = signal.NotifyContext(batchCtx, os.Interrupt, syscall.SIGTERM)
		defer stopBatch()
	}
	if readOnly && (!multi || action != "mount" || approveLiveWrites || approveLiveCleanup || approveDelete) {
		log.Fatal("-read-only requires a multi-file mount without mutation approvals")
	}
	publicationMode := false
	mountWithStore := func(mountpoint, state string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, network ...networkPolicy) error {
		publicationQueue := ""
		if publicationMode {
			publicationQueue = completionQueueDir
		}
		return runMultiMountLifecycleLayout(mountpoint, state, store, block, budget, totalBudget, maxLogical, readOnly, completionQueueDir, cleanupConfig, ownerPurgeConfig, publicationQueue, network...)
	}
	if networkMaxRequests < 1 || networkMaxRequests > 64 || networkRateMiBps < 1 || networkRateMiBps > 1024 {
		log.Fatal("network admission parameters out of allowed bounds")
	}
	network := networkPolicy{MaxRequests: networkMaxRequests, BytesPerSecond: networkRateMiBps << 20, FinalSpoolMaxBytes: finalSpoolMax, AutoReconcilePublication: autoReconcilePublication}
	if state == "" {
		log.Fatal("-state is required")
	}
	if multi {
		var err error
		publicationMode, err = selectNamespacePublication(state, completionQueueDir, action == "mount", legacyPublication)
		if err != nil {
			log.Fatal(err)
		}
	}
	if autoReconcilePublication && (action != "mount" || !publicationMode || readOnly || completionQueueDir == "") {
		log.Fatal("automatic reconciliation requires a writable ordinary completion mount")
	}
	if finalSpoolMax != 0 && !publicationMode {
		log.Fatal("final spool opt-in requires the ordinary publication layout")
	}
	if backend == "sberdisk" {
		if !multi || offlineCloud != "" {
			log.Fatal("live test backend requires -multi and forbids -offline-cloud")
		}
		cfg := liveConfig{State: state, Mountpoint: mountpoint, SandboxRoot: sandboxRoot,
			TokenFile: tokenFile, JournalDir: sdkJournal, Action: action,
			ApproveWrites: approveLiveWrites, ReadOnly: readOnly, ApproveDeletes: approveLiveCleanup,
			ApproveChunkDelete: approveDelete, MaxFinalBytes: liveMaxBytes, BlockBytes: blockBytes, MaxTransferBytes: liveTransferBytes}
		cfg.ApprovePurge = approveTrashPurge
		cfg.Publication = publicationMode
		cfg.OwnerPurge = ownerPurgeConfig != nil
		if err := validateLiveConfig(cfg); err != nil {
			log.Fatal(err)
		}
		store, err := newLiveStore(context.Background(), cfg)
		if err != nil {
			log.Fatal(err)
		}
		if action == "preflight" {
			quota, err := store.ReadQuota(context.Background())
			if err != nil {
				log.Fatal("read-only account quota preflight failed: ", err)
			}
			fmt.Printf("CHUNKFS_LIVE_READONLY_PREFLIGHT_PASS available_bytes=%d quota_bytes=%d used_bytes=%d max_test_file_bytes=%d\n",
				quota.AvailableBytes, quota.TotalBytes, quota.UsedBytes, liveMaxBytes)
			return
		}
		metered, err := chunkfs.NewTransferBudget(store, state, sandboxRoot, liveTransferBytes, blockBytes, liveMaxBytes)
		if err != nil {
			log.Fatal("durable transfer budget admission: ", err)
		}
		defer metered.Close()
		if purgeAction {
			if err := runPurgeAction(batchCtx, action, state, completionQueueDir, mountpoint, sdkJournal, purgePlanOutput, purgePlanFile, purgePlanApproval, metered, blockBytes, stageBytes, totalStageBytes, liveMaxBytes, network, purgeMaxSourceDeletes); err != nil {
				logProviderFailure(err)
				stage := "execute"
				if action == "plan-completion-purge" {
					stage = "review"
				}
				logCleanupFailure(&cleanupStageError{stage, err})
				log.Fatal("purge stopped; retain private plan/receipts/fence; never resend uncertain POST")
			}
			return
		}
		if gcInterruptedReview {
			if err := runGCInterruptedReviewAction(batchCtx, state, completionQueueDir, mountpoint, sdkJournal, gcPlanFile, gcPlanApproval, metered, blockBytes, stageBytes, totalStageBytes, liveMaxBytes, network); err != nil {
				logProviderFailure(err)
				logCleanupFailure(&cleanupStageError{"review", err})
				log.Fatal("GET-only interrupted GC review refused; preserve sources, receipts and fence")
			}
			return
		}
		if gcExecution {
			if err := runGCExecutionAction(batchCtx, action, state, completionQueueDir, mountpoint, sdkJournal, gcPlanFile, gcPlanApproval, metered, blockBytes, stageBytes, totalStageBytes, liveMaxBytes, network, gcMaxSourceDeletes); err != nil {
				logProviderFailure(err)
				logCleanupFailure(&cleanupStageError{"execute", err})
				log.Fatal("GC execution/recovery stopped; retain plan, receipts and fence; never replay uncertain POST")
			}
			return
		}
		if action == "plan-completion-gc" {
			if err := runGCPlanAction(batchCtx, state, completionQueueDir, mountpoint, completionInfoHash, sdkJournal, gcPlanOutput, metered, blockBytes, stageBytes, totalStageBytes, liveMaxBytes, network, extendedGCReview); err != nil {
				logProviderFailure(err)
				logCleanupFailure(&cleanupStageError{"review", err})
				log.Fatal("GC plan refused; no cloud mutation; private evidence retained")
			}
			return
		}
		if strings.HasPrefix(action, "canary-") {
			if err := canaryAction(context.Background(), action, state, canaryID, canarySize, blockBytes, stageBytes, liveMaxBytes, metered); err != nil {
				log.Fatal(err)
			}
			st := metered.Stats()
			log.Printf("V101_CANARY_ADMITTED_PAYLOAD_BYTES %d / %d attempted_ops=%d", st.ReservedBytes, st.MaximumBytes, st.AttemptedOps)
			return
		}
		if sealedFinalRecovery {
			if err := recoverSealedCompletionFinal(batchCtx, state, completionQueueDir, mountpoint, logicalFile, metered, blockBytes, stageBytes, totalStageBytes, liveMaxBytes, network); err != nil {
				logProviderFailure(err)
				log.Fatal("sealed final GET-only recovery stopped; evidence retained")
			}
			return
		}
		if action != "mount" {
			if action == "finalize-batch" {
				if err := runBatchAction(batchCtx, state, metered, finalBatch, blockBytes, stageBytes, totalStageBytes, liveMaxBytes, network); err != nil {
					log.Fatal(err)
				}
				return
			}
			if err := runStoreAction(action, state, metered, logicalFile, expectedHash, expectedSize, blockBytes, stageBytes, totalStageBytes, liveMaxBytes, confirmComplete, approveDelete, network); err != nil {
				log.Fatal(err)
			}
			return
		}
		if err := mountWithStore(mountpoint, state, metered, blockBytes, stageBytes, totalStageBytes, liveMaxBytes, network); err != nil {
			log.Fatal(err)
		}
		stats := metered.Stats()
		log.Printf("CHUNKFS_TRANSFER_BUDGET attempted_payload_bytes=%d max_bytes=%d attempts=%d", stats.ReservedBytes, stats.MaximumBytes, stats.AttemptedOps)
		return
	}
	if backend != "offline" {
		log.Fatal("unsupported backend")
	}
	if offlineCloud == "" {
		log.Fatal("-offline-cloud is required for offline backend")
	}
	if sealedFinalRecovery {
		if err := recoverSealedCompletionFinal(batchCtx, state, completionQueueDir, mountpoint, logicalFile, chunkfs.OfflineStore{Root: offlineCloud}, blockBytes, stageBytes, totalStageBytes, 0, network); err != nil {
			log.Fatal("offline sealed final GET-only recovery stopped; evidence retained")
		}
		return
	}
	if action != "mount" {
		if !multi {
			log.Fatal("offline finalization actions require -multi")
		}
		if gcInterruptedReview {
			if err := runGCInterruptedReviewAction(batchCtx, state, completionQueueDir, mountpoint, "", gcPlanFile, gcPlanApproval, chunkfs.OfflineStore{Root: offlineCloud}, blockBytes, stageBytes, totalStageBytes, 0, network); err != nil {
				logCleanupFailure(&cleanupStageError{"review", err})
				log.Fatal("offline GET-only interrupted GC review refused; local receipts retained")
			}
			return
		}
		if gcExecution {
			if err := runGCExecutionAction(batchCtx, action, state, completionQueueDir, mountpoint, "", gcPlanFile, gcPlanApproval, chunkfs.OfflineStore{Root: offlineCloud}, blockBytes, stageBytes, totalStageBytes, 0, network, gcMaxSourceDeletes); err != nil {
				logCleanupFailure(&cleanupStageError{"execute", err})
				log.Fatal("offline GC execution/recovery stopped; receipts retained")
			}
			return
		}
		if action == "plan-completion-gc" {
			if err := runGCPlanAction(batchCtx, state, completionQueueDir, mountpoint, completionInfoHash, "", gcPlanOutput, chunkfs.OfflineStore{Root: offlineCloud}, blockBytes, stageBytes, totalStageBytes, 0, network, extendedGCReview); err != nil {
				logCleanupFailure(&cleanupStageError{"review", err})
				log.Fatal("offline GC plan refused; evidence retained")
			}
			return
		}
		if action == "finalize-batch" {
			if err := runBatchAction(batchCtx, state, chunkfs.OfflineStore{Root: offlineCloud}, finalBatch, blockBytes, stageBytes, totalStageBytes, 0, network); err != nil {
				log.Fatal(err)
			}
			return
		}
		if err := runOfflineAction(action, state, offlineCloud, logicalFile, expectedHash, expectedSize, blockBytes, stageBytes, totalStageBytes, confirmComplete, approveDelete, network); err != nil {
			log.Fatal(err)
		}
		return
	}
	if mountpoint == "" {
		log.Fatal("-mountpoint is required for mount")
	}
	if multi {
		if err := mountWithStore(mountpoint, state, chunkfs.OfflineStore{Root: offlineCloud}, blockBytes, stageBytes, totalStageBytes, 0, network); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(mountpoint, 0700); err != nil {
		log.Fatal(err)
	}
	vol, err := chunkfs.Open(chunkfs.Options{
		Dir: state, BlockBytes: blockBytes, MaxStageBytes: stageBytes,
		Store: chunkfs.OfflineStore{Root: offlineCloud},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer vol.Close()
	nameBytes, err := os.ReadFile(filepath.Join(state, "file.name"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal(err)
	}
	name := string(nameBytes)
	if name != "" && !validName(name) {
		log.Fatal("corrupted persistent file name")
	}
	if vol.HasPending() {
		log.Fatal("uncertain remote upload: use read-only reconciliation before mounting")
	}
	root := &rootNode{vol: vol, dir: state, fileName: name}
	server, err := fs.Mount(mountpoint, root, &fs.Options{
		MountOptions: fuse.MountOptions{FsName: "chunkfs-offline", Name: "chunkfs-offline", Debug: false},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("CHUNKFS_OFFLINE_FUSE_MOUNT_READY", mountpoint)
	server.Wait()
}
