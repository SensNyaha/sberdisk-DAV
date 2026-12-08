// Command sberdisk-chunkmerge compacts verified cloud chunks without
// loading chunks into RAM or caching full output on local SSD.
// It is experimental and can write ONLY inside a dedicated sandbox.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type credentials struct{ file string }

func (f credentials) Credentials(context.Context) (sdk.Credentials, error) {
	info, e := os.Lstat(f.file)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return sdk.Credentials{}, errors.New("credential file must be regular and private 0600")
	}
	if info.Size() <= 0 || info.Size() > 16<<10 {
		return sdk.Credentials{}, errors.New("invalid token file size")
	}
	data, e := os.ReadFile(f.file)
	if e != nil {
		return sdk.Credentials{}, e
	}
	var creds sdk.Credentials
	if e = json.Unmarshal(data, &creds); e != nil {
		return sdk.Credentials{}, errors.New("invalid token JSON")
	}
	creds.Authorization = strings.TrimSpace(creds.Authorization)
	if creds.Authorization == "" {
		return sdk.Credentials{}, errors.New("missing authorization")
	}
	return creds, nil
}

func run() error {
	mode := flag.String("mode", "plan", "torrent-info | torrent-verify | torrent-verify-stage | torrent-multi-info | torrent-multi-verify | torrent-stage-put | torrent-multi-stage-put | torrent-proof-create | torrent-proof-verify | torrent-multi-proof-create | torrent-multi-proof-verify | torrent-piece-plan | torrent-multi-piece-plan | torrent-peer-plan | torrent-multi-peer-plan | torrent-subslot-init | torrent-subslot-put | torrent-subslot-promote | torrent-subslot-status | torrent-multi-subslot-init | torrent-multi-subslot-put | torrent-multi-subslot-promote | torrent-peer-run | torrent-multi-peer-run | torrent-peer-batch | torrent-multi-peer-batch | torrent-peer-batch-status | torrent-multi-peer-batch-status | torrent-peer-batch-recover | torrent-multi-peer-batch-recover | torrent-peer-batch-preview | torrent-multi-peer-batch-preview | torrent-peer-preview | torrent-multi-peer-preview | init | ingest | plan | stage-init | stage-append | stage-status | stage-register | sparse-init | sparse-put | sparse-status | sparse-register | sparse-upload | sparse-reconcile | sparse-review | sparse-prune-plan | sparse-prune | pipeline-status | compact | final | recover-committed | reconcile")
	manifestPath := flag.String("manifest", "", "path to private local metadata manifest")
	root := flag.String("sandbox-root", "", "existing unique sandbox root")
	token := flag.String("token-file", "", "private 0600 token file for mutations")
	journal := flag.String("journal-dir", "", "persistent private 0700 writer journal")
	approve := flag.Bool("approve-cloud-writes", false, "explicit permission to mutate only the chosen sandbox")
	minParts := flag.Int("min-parts", 8, "minimum adjacent raw chunks to combine")
	maxParts := flag.Int("max-parts", 100, "maximum chunks in one aggregate")
	maxBytes := flag.Int64("max-group-bytes", 128<<20, "maximum bytes per first-pass aggregate; tune ONLY after provider tests")
	maxReconcile := flag.Int64("max-reconcile-bytes", 100<<20, "maximum pending size for read-only reconciliation (requires two cloud reads)")
	jobName := flag.String("name", "", "ordinary output filename for a new empty manifest")
	jobSize := flag.Int64("file-bytes", 0, "total logical file size for a new empty manifest")
	chunkID := flag.String("chunk-path", "", "existing cloud chunk path under sandbox-root")
	chunkOffset := flag.Int64("chunk-offset", -1, "logical byte offset of this chunk")
	chunkSize := flag.Int64("chunk-size", 0, "exact verified chunk size in bytes")
	chunkSHA := flag.String("chunk-sha256", "", "expected SHA-256 from trusted source, lowercase hex")
	maxIngest := flag.Int64("max-ingest-bytes", 100<<20, "per-chunk verification cap in bytes")
	stageDir := flag.String("stage-dir", "", "existing private directory for one local staging chunk")
	fragmentFile := flag.String("fragment-file", "", "regular file containing at most 1 MiB of new fragment data")
	stageAt := flag.Int64("stage-at", -1, "sequential byte offset within the chunk spool")
	maxStage := flag.Int64("max-stage-bytes", merge.DefaultStageLimit, "max local disk bytes per stage directory")
	sparseIndex := flag.Int("block-index", -1, "out-of-order sparse block index, zero-based")
	sparseBlockBytes := flag.Int64("block-bytes", merge.DefaultSparseBlockBytes, "power-of-two sparse slot size, 4096..1048576 bytes")
	approveLocalPrune := flag.Bool("approve-local-prune", false, "explicit authorization to delete verified local stage blocks only")
	quotaRoot := flag.String("quota-root", "", "pre-existing private Linux directory for admitted sparse chunks")
	quotaBytes := flag.Int64("quota-bytes", merge.DefaultSparseRootQuota, "logical reserved-byte budget for quota-root, default 8 GiB")
	stageName := flag.String("stage-name", "", "new stage directory name, stage-<alnum-hyphen-underscore>")
	minFreeBytes := flag.Int64("min-free-bytes", merge.DefaultQuotaMinimumFreeBytes, "minimum real free bytes remaining after conservative quota admission, default 2 GiB")
	torrentFile := flag.String("torrent-file", "", "existing BitTorrent v1 single-file .torrent metadata (2 MiB limit)")
	torrentDataFile := flag.String("torrent-data-file", "", "existing regular data file for offline piece verification")
	torrentPieceIndex := flag.Int("torrent-piece-index", -1, "zero-based torrent piece index to verify against an existing complete sparse stage")
	torrentDataRoot := flag.String("torrent-root", "", "absolute directory containing the torrent's top-level multi-file folder")
	receiptFile := flag.String("receipt-file", "", "private create-only torrent-piece verification receipt path, Linux only")
	peerRequestBytes := flag.Int64("peer-request-bytes", merge.DefaultTorrentPeerRequestBytes, "BEP3 peer request payload: 1024..16384, multiple of 1024")
	peerRequestLimit := flag.Int("peer-request-limit", 32, "maximum queued peer requests, 1..1024")
	subslotDir := flag.String("subslot-dir", "", "pre-existing private Linux fragment spool dir, outside quota root")
	peerBegin := flag.Int64("peer-begin", -1, "relative-to-piece byte offset of peer response fragment")
	peerAddress := flag.String("peer-address", "", "explicit BitTorrent peer literal IP:port (no DNS)")
	peerAllowIP := flag.String("peer-allow-ip", "", "exact authorized IP address for a single outbound peer session")
	approvePeerNetwork := flag.Bool("approve-peer-network", false, "explicit one-shot approval for BitTorrent peer TCP dial; independent of SberDisk cloud approval")
	peerBatchRoot := flag.String("peer-batch-root", "", "pre-existing private 0700 root for per-slot torrent fragment spools")
	peerBatchBytes := flag.Int64("peer-batch-bytes", 64<<10, "per-run maximum useful peer response bytes (1..1048576)")
	peerWireRXLimit := flag.Int64("peer-wire-rx-limit", 2<<20, "maximum userspace TCP read bytes per peer-run or whole batch (1..16777216), includes handshake/control/framing")
	peerWireTXLimit := flag.Int64("peer-wire-tx-limit", 2<<20, "maximum userspace TCP written bytes per peer-run or whole batch (1..16777216), includes handshake/interested/requests")
	flag.Parse()
	if *mode == "torrent-peer-preview" || *mode == "torrent-multi-peer-preview" {
		return runTorrentPeerDirectPreviewCLI(*mode, *torrentFile, *stageDir, *subslotDir,
			*torrentPieceIndex, *sparseIndex, *peerRequestBytes, *peerRequestLimit,
			*peerWireRXLimit, *peerWireTXLimit)
	}
	if *mode == "torrent-peer-batch-preview" || *mode == "torrent-multi-peer-batch-preview" {
		return runTorrentBatchPreviewCLI(*mode, *torrentFile, *stageDir,
			*peerBatchRoot, *torrentPieceIndex, *peerRequestBytes, *peerBatchBytes, *peerWireRXLimit, *peerWireTXLimit)
	}
	if *mode == "torrent-peer-batch-recover" || *mode == "torrent-multi-peer-batch-recover" {
		return runTorrentBatchRecoverCLI(*mode, *torrentFile, *stageDir, *peerBatchRoot,
			*torrentPieceIndex, *peerRequestBytes)
	}
	if *mode == "torrent-peer-batch-status" || *mode == "torrent-multi-peer-batch-status" {
		return runTorrentBatchStatusCLI(*mode, *torrentFile, *stageDir, *peerBatchRoot,
			*torrentPieceIndex, *peerRequestBytes)
	}
	if *mode == "torrent-peer-batch" || *mode == "torrent-multi-peer-batch" {
		return runTorrentPeerBatchCLI(*mode, *torrentFile, *stageDir, *peerBatchRoot,
			*torrentPieceIndex, *peerRequestBytes, *peerBatchBytes,
			*peerAddress, *peerAllowIP, *approvePeerNetwork, *peerWireRXLimit, *peerWireTXLimit)
	}
	if *mode == "torrent-peer-run" || *mode == "torrent-multi-peer-run" {
		return runTorrentPeerNetworkCLI(*mode, *torrentFile, *stageDir, *subslotDir,
			*torrentPieceIndex, *sparseIndex, *peerRequestBytes, *peerRequestLimit,
			*peerAddress, *peerAllowIP, *approvePeerNetwork, *peerWireRXLimit, *peerWireTXLimit)
	}
	if *mode == "torrent-subslot-init" || *mode == "torrent-subslot-put" ||
		*mode == "torrent-subslot-promote" || *mode == "torrent-subslot-status" ||
		*mode == "torrent-multi-subslot-init" || *mode == "torrent-multi-subslot-put" ||
		*mode == "torrent-multi-subslot-promote" {
		return runTorrentSubslotCLI(*mode, *torrentFile, *stageDir, *subslotDir,
			*fragmentFile, *torrentPieceIndex, *sparseIndex, *peerRequestBytes, *peerBegin)
	}
	if *mode == "torrent-peer-plan" || *mode == "torrent-multi-peer-plan" {
		return runTorrentPeerPlan(*mode, *torrentFile, *stageDir, *torrentPieceIndex, *peerRequestBytes, *peerRequestLimit)
	}
	if *mode == "torrent-piece-plan" || *mode == "torrent-multi-piece-plan" {
		return runTorrentPiecePlanCommand(*mode, *torrentFile, *stageDir, *torrentPieceIndex)
	}
	if *mode == "torrent-proof-create" || *mode == "torrent-proof-verify" ||
		*mode == "torrent-multi-proof-create" || *mode == "torrent-multi-proof-verify" {
		return runTorrentReceiptCommand(*mode, *torrentFile, *stageDir, *receiptFile, *torrentPieceIndex)
	}
	if *mode == "torrent-stage-put" || *mode == "torrent-multi-stage-put" {
		return runTorrentStagePut(*mode, *torrentFile, *stageDir, *fragmentFile, *torrentPieceIndex, *sparseIndex)
	}
	if *mode == "torrent-multi-info" || *mode == "torrent-multi-verify" {
		if *torrentFile == "" {
			return errors.New("torrent-multi requires -torrent-file")
		}
		meta, e := merge.ReadTorrentV1MultiFile(*torrentFile)
		if e != nil {
			return e
		}
		fmt.Printf("TORRENT_V1_MULTI name=%q bytes=%d file_count=%d piece_bytes=%d pieces=%d infohash=%s\n",
			meta.Name, meta.TotalLength, len(meta.Files), meta.PieceLength, len(meta.PieceHashes), meta.InfoHash)
		if *mode == "torrent-multi-info" {
			return nil
		}
		if *torrentDataRoot == "" {
			return errors.New("torrent-multi-verify requires -torrent-root")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		count, e := merge.VerifyTorrentV1MultiFiles(ctx, meta, *torrentDataRoot)
		if e != nil {
			return e
		}
		fmt.Printf("TORRENT_V1_MULTI_PIECES_VERIFIED count=%d bytes=%d; no cloud access\n", count, meta.TotalLength)
		return nil
	}
	if *mode == "torrent-info" || *mode == "torrent-verify" || *mode == "torrent-verify-stage" {
		if *torrentFile == "" {
			return errors.New("-torrent-file required")
		}
		meta, e := merge.ReadTorrentV1SingleFile(*torrentFile)
		if e != nil {
			return e
		}
		fmt.Printf("TORRENT_V1_SINGLE name=%q bytes=%d piece_bytes=%d pieces=%d infohash=%s\n",
			meta.Name, meta.Length, meta.PieceLength, len(meta.PieceHashes), meta.InfoHash)
		if *mode == "torrent-info" {
			return nil
		}
		if *mode == "torrent-verify-stage" {
			if *stageDir == "" || *torrentPieceIndex < 0 {
				return errors.New("torrent-verify-stage requires -stage-dir and -torrent-piece-index")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
			defer cancel()
			if e := merge.VerifyTorrentV1SparsePiece(ctx, meta, *torrentPieceIndex, *stageDir); e != nil {
				return e
			}
			fmt.Printf("TORRENT_V1_STAGE_VERIFIED piece=%d; independent local SHA256 and torrent SHA1 match; no cloud access\n", *torrentPieceIndex)
			return nil
		}
		if *torrentDataFile == "" {
			return errors.New("torrent-verify requires -torrent-data-file")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		count, e := merge.VerifyTorrentV1LocalFile(ctx, meta, *torrentDataFile)
		if e != nil {
			return e
		}
		fmt.Printf("TORRENT_V1_PIECES_VERIFIED count=%d bytes=%d; no cloud access\n", count, meta.Length)
		return nil
	}
	if *manifestPath == "" {
		return errors.New("-manifest required")
	}
	if *mode == "init" {
		if e := merge.InitializeManifest(*manifestPath, *jobName, *jobSize); e != nil {
			return e
		}
		fmt.Printf("EMPTY_JOB_INITIALIZED size=%d bytes\n", *jobSize)
		return nil
	}
	// Hold an OS advisory lock across the entire cloud write or local-only
	// recovery. Atomic manifest rename alone cannot prevent lost updates.
	if *mode == "compact" || *mode == "final" {
		lock, err := merge.AcquireManifestLock(*manifestPath)
		if err != nil {
			return err
		}
		defer lock.Close()
	}
	m, e := merge.Load(*manifestPath)
	if e != nil {
		return e
	}
	policy := merge.Policy{MinParts: *minParts, MaxParts: *maxParts, MaxBytes: *maxBytes}
	switch *mode {
	case "recover-committed":
		recovered, e := merge.RecoverCommittedIntent(*manifestPath)
		if e != nil {
			return e
		}
		if recovered {
			fmt.Println("VERIFIED_MANIFEST_COMMIT_RECOVERED_LOCAL_ONLY")
		} else {
			fmt.Println("NO_PENDING_COMMIT")
		}
		return nil
	case "plan":
		progress, e := m.Progress()
		if e != nil {
			return e
		}
		fmt.Printf("verified=%d remaining=%d chunks=%d complete=%t\n", progress.VerifiedBytes, progress.RemainingBytes, progress.Parts, progress.Complete)
		if pending, e := merge.InspectIntent(*manifestPath); e == nil {
			fmt.Printf("WARNING: PENDING_%s size=%d; DO NOT REPEAT CLOUD UPLOAD without reconciliation\n", pending.Mode, pending.Size)
		} else if !os.IsNotExist(e) {
			return e
		}
		if progress.Parts == 0 {
			fmt.Println("whole-file-coverage=incomplete")
			return nil
		}
		groups, e := merge.PlanFirstPass(m.Parts, policy)
		if e != nil {
			return e
		}
		fmt.Printf("ready=%d total=%d bytes groups=%d\n", len(m.Parts), m.Size, len(groups))
		for i, g := range groups {
			fmt.Printf("group=%d offset=%d size=%d inputs=%d\n", i, g.Offset, g.Size, len(g.Parts))
		}
		if _, e = merge.PlanFinal(m.Parts, m.Size); e == nil {
			fmt.Println("whole-file-coverage=ready")
			estimate, e := merge.EstimateNetworkCost(m.Parts, m.Size, policy)
			if e != nil {
				return e
			}
			fmt.Printf("traffic-estimate-after-chunks: first-pass=%d final-pass=%d additional=%d total-including-initial=%d bytes (with independent readback)\n",
				estimate.FirstPassBytes, estimate.FinalPassBytes, estimate.AdditionalBytes, estimate.TotalBytes)
		} else {
			fmt.Println("whole-file-coverage=incomplete")
		}
		return nil
	case "sparse-init":
		if *stageDir == "" || *chunkOffset < 0 || *chunkSize <= 0 || *chunkOffset > m.Size || *chunkSize > m.Size-*chunkOffset {
			return errors.New("sparse-init requires a valid stage directory and bounded logical chunk range")
		}
		if e := merge.InitializeSparseStage(*stageDir, merge.SparseStageSpec{
			Version: 1, Offset: *chunkOffset, Size: *chunkSize,
			SHA256: *chunkSHA, BlockBytes: *sparseBlockBytes,
		}, *maxStage); e != nil {
			return e
		}
		fmt.Printf("SPARSE_STAGE_INITIALIZED offset=%d size=%d block-bytes=%d\n", *chunkOffset, *chunkSize, *sparseBlockBytes)
		return nil
	case "sparse-put":
		if *stageDir == "" || *fragmentFile == "" || *sparseIndex < 0 {
			return errors.New("sparse-put requires -stage-dir, -fragment-file and -block-index")
		}
		info, e := os.Lstat(*fragmentFile)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > merge.MaxFragmentBytes {
			return errors.New("sparse block source must be a regular file of 1..1048576 bytes")
		}
		f, e := os.Open(*fragmentFile)
		if e != nil {
			return e
		}
		opened, e := f.Stat()
		if e != nil || !os.SameFile(info, opened) {
			_ = f.Close()
			return errors.New("fragment changed during open")
		}
		data, e := io.ReadAll(io.LimitReader(f, merge.MaxFragmentBytes+1))
		closeErr := f.Close()
		if err := errors.Join(e, closeErr); err != nil {
			return err
		}
		if int64(len(data)) != info.Size() {
			return errors.New("fragment changed during read")
		}
		progress, e := merge.PutSparseBlock(context.Background(), *stageDir, *sparseIndex, data)
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_STAGE_PROGRESS received=%d total=%d blocks=%d/%d ready=%t\n",
			progress.ReceivedBytes, progress.Size, progress.Present, progress.Blocks, progress.Ready)
		return nil
	case "sparse-status":
		if *stageDir == "" {
			return errors.New("-stage-dir required")
		}
		progress, e := merge.InspectSparseStage(context.Background(), *stageDir)
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_STAGE_STATUS received=%d total=%d blocks=%d/%d ready=%t missing=%v\n",
			progress.ReceivedBytes, progress.Size, progress.Present, progress.Blocks, progress.Ready, progress.Missing)
		return nil
	case "pipeline-status":
		// Purely local; no token, HTTP or cloud mutation is involved.
		if *stageDir == "" || *root == "" || *journal == "" {
			return errors.New("pipeline-status requires -stage-dir, -sandbox-root and -journal-dir")
		}
		state, e := merge.InspectSparsePipelineStatus(*manifestPath, *stageDir, *root, *journal, time.Now().UTC())
		if e != nil {
			return e
		}
		fmt.Printf("PIPELINE_LOCAL manifest_parts=%d verified_bytes=%d remaining_bytes=%d stage_blocks=%d/%d stage_bytes=%d/%d stage_ready=%t\n",
			state.ManifestParts, state.ManifestVerifiedBytes, state.ManifestRemainingBytes,
			state.StagePresentBlocks, state.StageTotalBlocks, state.StageReceivedBytes, state.StageTotalBytes, state.StageReady)
		fmt.Printf("JOURNALS_LOCAL application_pending=%t pending_mode=%s pending_bytes=%d sdk_pending=%d sdk_bytes_known=%d sdk_missing_sha256=%d sdk_over_review_age=%d unresolved=%t\n",
			state.ApplicationPending, state.ApplicationPendingMode, state.ApplicationPendingBytes,
			state.SDKPendingCount, state.SDKPendingBytesKnown, state.SDKMissingSourceDigest, state.SDKOverReviewAge, state.Unresolved)
		fmt.Println("NOTE: empty local journals do not prove cloud session absence; never automatically retry an ambiguous upload")
		return nil
	case "sparse-upload":
		// Explicit opt-in ONLY. Durable local stage-upload intent is
		// persisted before the SDK SandboxWriter's first cloud POST.
		if !*approve || *stageDir == "" || *chunkID == "" || *token == "" ||
			*root == "" || *journal == "" {
			return errors.New("sparse-upload requires -approve-cloud-writes, -stage-dir, -chunk-path, -token-file, -sandbox-root and -journal-dir")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		client, e := sdk.New(credentials{file: *token})
		if e != nil {
			return e
		}
		writer, e := sdk.NewSandboxWriterWithJournal(client, *root, *journal)
		if e != nil {
			return e
		}
		store, e := merge.NewSberDiskStore(client, writer, *root)
		if e != nil {
			return e
		}
		part, e := merge.UploadSparseStage(ctx, *manifestPath, *stageDir, *chunkID, *root, store, *maxIngest)
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_VERIFIED_CLOUD_UPLOAD_COMMITTED offset=%d size=%d\n", part.Offset, part.Size)
		return nil
	case "quota-status":
		if *quotaRoot == "" {
			return errors.New("quota-status requires -quota-root")
		}
		q, e := merge.InspectSparseRootQuota(*quotaRoot, *quotaBytes)
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_QUOTA limit=%d reserved=%d available=%d active=%d pruned=%d disk_available_snapshot=%d\n",
			q.LimitBytes, q.ReservedBytes, q.AvailableBytes, q.ActiveStages, q.PrunedStages, q.DiskAvailableBytes)
		return nil
	case "quota-init":
		if *quotaRoot == "" || *stageName == "" || *chunkOffset < 0 ||
			*chunkSize <= 0 || *chunkOffset > m.Size || *chunkSize > m.Size-*chunkOffset {
			return errors.New("quota-init requires -quota-root, -stage-name and valid bounded chunk range")
		}
		q, e := merge.InitializeSparseStageWithPhysicalHeadroom(*quotaRoot, *stageName, merge.SparseStageSpec{
			Version: 1, Offset: *chunkOffset, Size: *chunkSize, SHA256: *chunkSHA,
			BlockBytes: *sparseBlockBytes,
		}, *quotaBytes, *maxStage, *minFreeBytes)
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_QUOTA_ADMITTED name=%s reserved=%d available=%d active=%d disk_available_snapshot=%d min_free=%d\n",
			*stageName, q.ReservedBytes, q.AvailableBytes, q.ActiveStages, q.DiskAvailableBytes, *minFreeBytes)
		return nil
	case "sparse-prune-plan", "sparse-prune":
		// Cloud is READ ONLY. Only sparse-prune with explicit opt-in
		// unlinks local block files after two-journal checks and GET.
		if *stageDir == "" || *token == "" || *root == "" || *journal == "" {
			return errors.New("sparse-prune requires -stage-dir, -token-file, -sandbox-root and -journal-dir")
		}
		if *mode == "sparse-prune" && !*approveLocalPrune {
			return errors.New("local stage deletion requires explicit -approve-local-prune")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		client, e := sdk.New(credentials{file: *token})
		if e != nil {
			return e
		}
		store, e := merge.NewSberDiskReadOnlyStore(client, *root)
		if e != nil {
			return e
		}
		var assessment merge.SparsePruneAssessment
		if *mode == "sparse-prune" {
			assessment, e = merge.PruneVerifiedSparseStage(ctx, *manifestPath, *stageDir, *root, *journal, store, *maxIngest, *approveLocalPrune)
		} else {
			assessment, e = merge.CheckSparsePruneEligible(ctx, *manifestPath, *stageDir, *root, *journal, store, *maxIngest)
		}
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_LOCAL_PRUNE mode=%s verified_bytes=%d blocks=%d cloud_verified=%t no_pending=%t no_sdk_pending=%t\n",
			*mode, assessment.Bytes, assessment.Blocks, assessment.CloudReadbackVerified, assessment.NoLocalPending, assessment.NoSDKPending)
		if *mode == "sparse-prune-plan" {
			fmt.Println("PLAN ONLY: no local stage deleted; no cloud mutation performed")
		} else {
			fmt.Println("LOCAL STAGE BLOCKS REMOVED; cloud and SDK journals unchanged")
		}
		return nil
	case "sparse-review":
		// Strictly read-only: compare the two independent pending journals,
		// verify local stage and GET/hash the exact target. No release.
		if *stageDir == "" || *token == "" || *root == "" || *journal == "" {
			return errors.New("sparse-review requires -stage-dir, -token-file, -sandbox-root and -journal-dir")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		client, e := sdk.New(credentials{file: *token})
		if e != nil {
			return e
		}
		store, e := merge.NewSberDiskReadOnlyStore(client, *root)
		if e != nil {
			return e
		}
		review, e := merge.ReviewSparseUploadQuarantine(ctx, *manifestPath, *stageDir, *root, *journal, store, *maxIngest)
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_QUARANTINE_REVIEW pending_mode=%s pending_bytes=%d local_verified=%t sdk_status=%s sdk_pending_total=%d cloud=%s manual_review_required=%t\n",
			review.PendingMode, review.PendingBytes, review.LocalSourceVerified,
			review.SDKQuarantine, review.SDKPendingTotal, review.CloudVerification, review.ManualReviewRequired)
		fmt.Println("NO JOURNAL WAS CLEARED; NO CLOUD POST WAS SENT; REVIEW NEVER AUTHORIZES AUTOMATIC RETRY")
		return nil
	case "sparse-reconcile":
		// Deliberately never constructs SandboxWriter or exposes upload.
		if *stageDir == "" || *token == "" || *root == "" {
			return errors.New("sparse-reconcile requires -stage-dir, -token-file and -sandbox-root")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		client, e := sdk.New(credentials{file: *token})
		if e != nil {
			return e
		}
		store, e := merge.NewSberDiskReadOnlyStore(client, *root)
		if e != nil {
			return e
		}
		part, e := merge.ReconcileSparseUploadPending(ctx, *manifestPath, *stageDir, *root, store, *maxIngest)
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_PENDING_UPLOAD_RECONCILED_READ_ONLY offset=%d size=%d\n", part.Offset, part.Size)
		return nil
	case "sparse-register":
		if *stageDir == "" || *chunkID == "" || *token == "" || *root == "" {
			return errors.New("sparse-register requires -stage-dir, -chunk-path, -token-file and -sandbox-root")
		}
		client, e := sdk.New(credentials{file: *token})
		if e != nil {
			return e
		}
		store, e := merge.NewSberDiskReadOnlyStore(client, *root)
		if e != nil {
			return e
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		part, e := merge.RegisterSparseStage(ctx, *manifestPath, *stageDir, *chunkID, store, *maxIngest)
		if e != nil {
			return e
		}
		fmt.Printf("SPARSE_CHUNK_REGISTERED_READ_ONLY offset=%d size=%d\n", part.Offset, part.Size)
		return nil
	case "stage-init":
		if *stageDir == "" || *chunkOffset < 0 || *chunkSize <= 0 || *chunkOffset > m.Size || *chunkSize > m.Size-*chunkOffset {
			return errors.New("invalid chunk range or stage directory")
		}
		e := merge.InitializeStage(*stageDir, merge.StageSpec{
			Offset: *chunkOffset, Size: *chunkSize, SHA256: *chunkSHA,
		}, *maxStage)
		if e != nil {
			return e
		}
		fmt.Printf("STAGE_INITIALIZED offset=%d size=%d\n", *chunkOffset, *chunkSize)
		return nil
	case "stage-append":
		if *stageDir == "" || *fragmentFile == "" || *stageAt < 0 {
			return errors.New("stage-append requires -stage-dir, -fragment-file and -stage-at")
		}
		info, e := os.Lstat(*fragmentFile)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > merge.MaxFragmentBytes {
			return errors.New("fragment must be a regular file of 1..1048576 bytes")
		}
		f, e := os.Open(*fragmentFile)
		if e != nil {
			return e
		}
		opened, e := f.Stat()
		if e != nil || !os.SameFile(info, opened) {
			f.Close()
			return errors.New("fragment changed during open")
		}
		data, e := io.ReadAll(io.LimitReader(f, merge.MaxFragmentBytes+1))
		closeErr := f.Close()
		if e != nil || closeErr != nil {
			return errors.Join(e, closeErr)
		}
		if int64(len(data)) != info.Size() {
			return errors.New("fragment size changed while reading")
		}
		progress, e := merge.AppendStageFragment(context.Background(), *stageDir, *stageAt, data)
		if e != nil {
			return e
		}
		fmt.Printf("STAGE_PROGRESS written=%d total=%d ready=%t\n", progress.Written, progress.Size, progress.Ready)
		return nil
	case "stage-status":
		if *stageDir == "" {
			return errors.New("-stage-dir required")
		}
		progress, e := merge.InspectStage(*stageDir)
		if e != nil {
			return e
		}
		fmt.Printf("STAGE_STATUS offset=%d written=%d total=%d ready=%t uncommitted=%d\n",
			progress.Offset, progress.Written, progress.Size, progress.Ready, progress.UncommittedBytes)
		return nil
	case "stage-register":
		// One trusted ready spool -> existing v54 independent cloud GET
		// verification. Upload and deletion are intentionally unavailable.
		if *stageDir == "" || *chunkID == "" || *token == "" || *root == "" {
			return errors.New("stage-register requires -stage-dir, -chunk-path, -token-file and -sandbox-root")
		}
		client, e := sdk.New(credentials{file: *token})
		if e != nil {
			return e
		}
		store, e := merge.NewSberDiskReadOnlyStore(client, *root)
		if e != nil {
			return e
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		part, e := merge.RegisterStagedChunk(ctx, *manifestPath, *stageDir, *chunkID, store, *maxIngest)
		if e != nil {
			return e
		}
		fmt.Printf("STAGED_CHUNK_REGISTERED_READ_ONLY offset=%d size=%d\n", part.Offset, part.Size)
		return nil
	case "ingest":
		// Read-only registration: verify a pre-existing cloud chunk and
		// commit metadata locally. Never construct a SandboxWriter.
		if *token == "" || *root == "" || path.Clean(*root) != *root ||
			path.Dir(*root) != "/" || !strings.HasPrefix(path.Base(*root), "_go_sberdisk_rwtest_") {
			return errors.New("chunk ingestion requires -token-file and an isolated -sandbox-root")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		client, e := sdk.New(credentials{file: *token})
		if e != nil {
			return e
		}
		store, e := merge.NewSberDiskReadOnlyStore(client, *root)
		if e != nil {
			return e
		}
		part, e := merge.IngestVerifiedChunk(ctx, *manifestPath, store, merge.ChunkCandidate{
			ID: *chunkID, Offset: *chunkOffset, Size: *chunkSize, ExpectedSHA256: *chunkSHA,
		}, *maxIngest)
		if e != nil {
			return e
		}
		fmt.Printf("VERIFIED_CHUNK_REGISTERED_READ_ONLY offset=%d size=%d level=%d\n", part.Offset, part.Size, part.Level)
		return nil
	case "reconcile":
		// No upload/delete capability is constructed in this mode.
		if *token == "" || *root == "" || path.Clean(*root) != *root ||
			path.Dir(*root) != "/" || !strings.HasPrefix(path.Base(*root), "_go_sberdisk_rwtest_") {
			return errors.New("read-only reconciliation requires -token-file and a dedicated -sandbox-root")
		}
		pending, e := merge.InspectIntent(*manifestPath)
		if e != nil {
			return e
		}
		if *maxReconcile <= 0 || pending.Size > *maxReconcile {
			return fmt.Errorf("pending size exceeds -max-reconcile-bytes: requires %d bytes of sources plus %d bytes of target readback", pending.Size, pending.Size)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		client, e := sdk.New(credentials{file: *token})
		if e != nil {
			return e
		}
		store, e := merge.NewSberDiskReadOnlyStore(client, *root)
		if e != nil {
			return e
		}
		part, e := merge.ReconcilePendingBounded(ctx, *manifestPath, store, 128<<10, *maxReconcile)
		if e != nil {
			return e
		}
		fmt.Printf("PENDING_OUTPUT_RECONCILED_READ_ONLY size=%d level=%d; no cloud mutations performed\n", part.Size, part.Level)
		return nil
	case "compact", "final":
	default:
		return errors.New("mode must be torrent-info, torrent-verify, torrent-verify-stage, torrent-multi-info, torrent-multi-verify, torrent-stage-put, torrent-multi-stage-put, torrent-proof-create, torrent-proof-verify, torrent-multi-proof-create, torrent-multi-proof-verify, torrent-piece-plan, torrent-multi-piece-plan, torrent-peer-plan, torrent-multi-peer-plan, torrent-subslot-init, torrent-subslot-put, torrent-subslot-promote, torrent-subslot-status, torrent-multi-subslot-init, torrent-multi-subslot-put, torrent-multi-subslot-promote, torrent-peer-run, torrent-multi-peer-run, torrent-peer-batch, torrent-multi-peer-batch, torrent-peer-batch-status, torrent-multi-peer-batch-status, torrent-peer-batch-recover, torrent-multi-peer-batch-recover, torrent-peer-batch-preview, torrent-multi-peer-batch-preview, torrent-peer-preview, torrent-multi-peer-preview, init, ingest, plan, stage-init, stage-append, stage-status, stage-register, sparse-init, sparse-put, sparse-status, sparse-register, sparse-upload, sparse-reconcile, sparse-review, sparse-prune-plan, sparse-prune, quota-init, quota-status, pipeline-status, compact, final, recover-committed or reconcile")
	}
	if !*approve || *token == "" || *root == "" || *journal == "" {
		return errors.New("cloud mutation requires explicit -approve-cloud-writes, -sandbox-root, -token-file and -journal-dir")
	}
	if path.Dir(*root) != "/" || !strings.HasPrefix(path.Base(*root), "_go_sberdisk_rwtest_") {
		return errors.New("must choose a dedicated sandbox root")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	client, e := sdk.New(credentials{file: *token})
	if e != nil {
		return e
	}
	writer, e := sdk.NewSandboxWriterWithJournal(client, *root, *journal)
	if e != nil {
		return e
	}
	store, e := merge.NewSberDiskStore(client, writer, *root)
	if e != nil {
		return e
	}
	if *mode == "final" {
		destination := path.Join(*root, m.Name)
		if len(m.Parts) == 1 && m.Parts[0].ID == destination && m.Parts[0].Verified {
			fmt.Println("FINAL_FILE_ALREADY_VERIFIED")
			return nil
		}
		g, e := merge.PlanFinal(m.Parts, m.Size)
		if e != nil {
			return e
		}
		intent, e := merge.BeginIntent(*manifestPath, m, "final", destination, g)
		if e != nil {
			return e
		}
		result, e := merge.Merge(ctx, store, g, destination, 128<<10)
		if e != nil {
			return e
		}
		// The final file is now an ORDINARY verified cloud file. No chunk removal.
		// The durable local manifest tracks its exact identity after readback.
		m.Parts = []merge.Part{result}
		if e = merge.SaveAtomic(*manifestPath, m); e != nil {
			return e
		}
		if e = merge.CompleteIntent(*manifestPath, intent, result); e != nil {
			return e
		}
		fmt.Printf("VERIFIED_FINAL_FILE_PUBLISHED size=%d level=%d\n", result.Size, result.Level)
		return nil
	}
	groups, e := merge.PlanFirstPass(m.Parts, policy)
	if e != nil {
		return e
	}
	if len(groups) == 0 {
		fmt.Println("NO_ELIGIBLE_GROUPS")
		return nil
	}
	// A single group per invocation minimizes damage from a network outage.
	// Call repeatedly only after inspecting the preceding confirmed result.
	g := groups[0]
	var nonce [12]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return e
	}
	destination := path.Join(*root, "_chunkmerge_"+hex.EncodeToString(nonce[:])+".bin")
	intent, e := merge.BeginIntent(*manifestPath, m, "compact", destination, g)
	if e != nil {
		return e
	}
	result, e := merge.Merge(ctx, store, g, destination, 128<<10)
	if e != nil {
		return e
	}
	if e = m.ReplaceGroup(g, result); e != nil {
		return e
	}
	if e = merge.SaveAtomic(*manifestPath, m); e != nil {
		return e
	}
	if e = merge.CompleteIntent(*manifestPath, intent, result); e != nil {
		return e
	}
	fmt.Printf("VERIFIED_GROUP_COMPACTED offset=%d size=%d parts=%d\n", result.Offset, result.Size, len(g.Parts))
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "chunkmerge:", e)
		os.Exit(1)
	}
}
