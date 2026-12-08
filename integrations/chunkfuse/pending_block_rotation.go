//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const (
	planPendingBlockRotation  = "plan-pending-block-rotation"
	applyPendingBlockRotation = "apply-pending-block-rotation"
)

type localPendingBlockPlan struct {
	Version                              int
	State, Queue, Journal, Scope, File   string
	QueueID, NodeID                      string
	NamespaceSHA256, QueueSHA256         string
	BudgetSHA256, MarkerSHA256           string
	BlockBytes, StageBytes, MaxFileBytes int64
	Rotation                             chunkfs.PendingBlockRotation
	PredecessorFile                      string `json:",omitempty"`
}

func readRotationPredecessor(file string, block int64) ([]byte, error) {
	if !filepath.IsAbs(file) || filepath.Clean(file) != file || block < 4096 || block > 16<<20 {
		return nil, errNSInvalid
	}
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() != block {
		return nil, errNSInvalid
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		f.Close()
		return nil, errNSInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, block+1))
	closed := f.Close()
	if err != nil || closed != nil || int64(len(data)) != block {
		return nil, errNSInvalid
	}
	return data, nil
}

func pendingRotationNode(tree nsDisk, file string) (string, error) {
	nodes := make(map[string]entryMeta, len(tree.Items))
	for _, entry := range tree.Items {
		if _, exists := nodes[entry.ID]; exists {
			return "", errNSInvalid
		}
		nodes[entry.ID] = entry
	}
	if err := checkTree(nodes, tree.Tombstones); err != nil {
		return "", err
	}
	id := nsRoot
	for _, part := range strings.Split(file, "/") {
		if !validName(part) {
			return "", errNSInvalid
		}
		parent := id
		id = ""
		for _, entry := range nodes {
			if entry.Parent == parent && entry.Name == part {
				id = entry.ID
				break
			}
		}
		if id == "" {
			return "", errNSMissing
		}
	}
	if nodes[id].Kind != "file" {
		return "", errNSInvalid
	}
	for _, seal := range tree.CompletionSeals {
		if seal.ID == id {
			return "", errNSSealed
		}
	}
	return id, nil
}

func runPendingBlockRotationCLI(ctx context.Context, action, state, queue, journal, file, planPath, approval string, block, stage, maximum int64, predecessorPath ...string) error {
	if len(predecessorPath) > 1 {
		return errNSInvalid
	}
	var predecessor [][]byte
	proofFile := ""
	if len(predecessorPath) == 1 && predecessorPath[0] != "" {
		proofFile = predecessorPath[0]
		for _, dir := range []string{state, queue, journal} {
			if containedPath(proofFile, dir) || containedPath(dir, proofFile) {
				return errNSInvalid
			}
		}
		data, err := readRotationPredecessor(proofFile, block)
		if err != nil {
			return err
		}
		predecessor = [][]byte{data}
	}
	for _, dir := range []string{state, queue, journal} {
		if privateDir(dir) != nil || filepath.Clean(dir) != dir || containedPath(planPath, dir) || containedPath(dir, planPath) {
			return errNSInvalid
		}
	}
	if !filepath.IsAbs(planPath) || privateDir(filepath.Dir(planPath)) != nil || containedPath(journal, state) || containedPath(state, journal) ||
		containedPath(journal, queue) || containedPath(queue, journal) || maximum < block || maximum > chunkfs.MaxLivePublicationBytes {
		return errNSInvalid
	}
	var approved []byte
	switch action {
	case planPendingBlockRotation:
		if approval != "" {
			return errNSInvalid
		}
	case applyPendingBlockRotation:
		raw, err := rotationReadBytes(planPath)
		digest := sha256.Sum256(raw)
		if err != nil || !validGCSHA(approval) || hex.EncodeToString(digest[:]) != approval {
			return errNSInvalid
		}
		approved = raw
	default:
		return errNSInvalid
	}
	var initial nsDisk
	treePath := filepath.Join(state, "tree.json")
	if err := completionRead(treePath, &initial); err != nil || initial.Backend != "sberdisk" || initial.Scope == "" || initial.CompletionQueue != queue {
		return errNSInvalid
	}
	return withRotationLocks(ctx, state, queue, initial.Scope, func(q *completionQueue, _ *chunkfs.TransferLedger) error {
		var tree nsDisk
		if err := completionRead(treePath, &tree); err != nil || !validCompletionDisk(tree) || tree.Backend != initial.Backend || tree.Scope != initial.Scope || tree.CompletionQueue != queue {
			return errNSInvalid
		}
		id, err := pendingRotationNode(tree, file)
		if err != nil {
			return err
		}
		queueID, err := q.identityLocked(false)
		if err != nil || queueID != tree.CompletionQueueID {
			return errNSCompletionRequired
		}
		if err := q.checkGCFenceLocked(); err != nil {
			return err
		}
		_, queueSHA, err := q.reviewJobsLocked()
		if err != nil {
			return err
		}
		volumeDir := filepath.Join(state, "volumes", id)
		if privateDir(filepath.Dir(volumeDir)) != nil || privateDir(volumeDir) != nil || privateDir(filepath.Join(volumeDir, "stage")) != nil {
			return errNSInvalid
		}
		for _, name := range []string{".volume-lock", "manifest.json"} {
			st, err := os.Lstat(filepath.Join(volumeDir, name))
			if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 4<<20 {
				return errNSInvalid
			}
		}
		v, err := chunkfs.OpenExisting(chunkfs.Options{Dir: volumeDir, BlockBytes: block, MaxStageBytes: stage, MaxSizeBytes: maximum, Store: noCloudRotationStore{}})
		if err != nil {
			return err
		}
		defer v.Close()
		rotation, err := v.ReviewPendingBlockRotation(predecessor...)
		if err != nil {
			return err
		}
		marker, err := sdk.ReadSandboxPendingUpload(tree.Scope, journal, tree.Scope+"/"+rotation.Intent.Key)
		// Streaming markers can lack a source checksum. A prepared-source
		// marker already pins one before the session. In both cases the
		// Volume has independently reconstructed the full block. Keep the
		// exact marker and never reuse its key.
		if err != nil || (marker.Version != 2 && marker.Version != sdk.PendingUploadPrehashedVersion) || marker.ExpectedSize != block ||
			(marker.SourceSHA256 != "" && marker.SourceSHA256 != rotation.Intent.SHA256) {
			return chunkfs.ErrPending
		}
		markerSHA, err := rotationFileSHA(filepath.Join(journal, marker.PathDigest+".pending"))
		if err != nil {
			return err
		}
		treeSHA, err := rotationFileSHA(treePath)
		if err != nil {
			return err
		}
		budgetSHA, err := rotationFileSHA(filepath.Join(state, "transfer-budget.json"))
		if err != nil {
			return err
		}
		plan := localPendingBlockPlan{Version: 1, State: state, Queue: queue, Journal: journal, Scope: tree.Scope,
			File: file, QueueID: queueID, NodeID: id, NamespaceSHA256: treeSHA, QueueSHA256: queueSHA,
			BudgetSHA256: budgetSHA, MarkerSHA256: markerSHA, BlockBytes: block, StageBytes: stage, MaxFileBytes: maximum, Rotation: rotation}
		plan.PredecessorFile = proofFile
		raw, err := rotationEncoded(plan, true)
		if err != nil {
			return err
		}
		if action == planPendingBlockRotation {
			sha, err := writePrivateRotationPlan(planPath, raw)
			if err == nil {
				fmt.Printf("CHUNKFS_PENDING_BLOCK_ROTATION_PLAN_SHA256 %s\n", sha)
			}
			return err
		}
		if !bytes.Equal(approved, raw) {
			return chunkfs.ErrPending
		}
		return v.ApplyPendingBlockRotation(ctx, rotation, markerSHA, predecessor...)
	})
}
