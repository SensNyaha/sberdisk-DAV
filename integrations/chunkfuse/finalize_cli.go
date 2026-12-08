//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// Finalization requires unmounting the FUSE writer. The offline entry point
// supplies an OfflineStore; the guarded live CLI supplies the SDK Store.
func runOfflineAction(action, state, cloud, logicalFile, expectedHash string, expectedSize, block, budget, totalBudget int64, confirmComplete, approveDelete bool, network ...networkPolicy) error {
	return runStoreAction(action, state, chunkfs.OfflineStore{Root: cloud}, logicalFile, expectedHash, expectedSize, block, budget, totalBudget, 0, confirmComplete, approveDelete, network...)
}

// The completion queue supplies the original publication seal. Recovery only
// reconciles the selected final; it does not requeue the torrent or make a PUT.
func recoverSealedCompletionFinal(ctx context.Context, state, queue, mountpoint, file string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, network networkPolicy) error {
	n, err := openNamespaceForReview(state, store, block, budget, totalBudget, maxLogical, true, network)
	if err != nil {
		return err
	}
	defer n.close()
	if n.publicationPrefix == "" || n.completionQueue != filepath.Clean(queue) {
		return errNSCompletionRequired
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		return err
	}
	if err := q.prepare(ctx, n, mountpoint); err != nil {
		return err
	}
	if err := q.gcFence(ctx); err != nil {
		return err
	}
	v, id, err := n.completionVolume(file)
	if err != nil {
		return err
	}
	seal, sealed := n.completionSeals[id]
	final, exists := v.FinalState()
	if !sealed || !exists || final.Key != n.publicationPrefix+"/"+file || final.Size != seal.Size || final.SHA256 != seal.SHA256 {
		return chunkfs.ErrPending
	}
	if err := v.RecoverFinal(ctx); err != nil {
		return err
	}
	fmt.Println("CHUNKFS_SEALED_FINAL_GET_ONLY_RECOVERY_PASS")
	return nil
}

func runStoreAction(action, state string, store chunkfs.Store, logicalFile, expectedHash string, expectedSize, block, budget, totalBudget, maxLogical int64, confirmComplete, approveDelete bool, network ...networkPolicy) error {
	if logicalFile == "" || strings.HasPrefix(logicalFile, "/") || strings.Contains(logicalFile, "\\") {
		return errors.New("invalid logical filename")
	}
	components := strings.Split(logicalFile, "/")
	for _, c := range components {
		if !validName(c) {
			return errors.New("invalid path component")
		}
	}
	ns, err := openNamespaceWithConfig(state, store, block, budget, totalBudget, maxLogical, network...)
	if err != nil {
		return err
	}
	defer ns.close()
	if action == "finalize" || action == "cleanup" {
		if err := ns.completionGuard(); err != nil {
			return err
		}
	}
	id := nsRoot
	var item entryMeta
	for i, name := range components {
		var ok bool
		item, ok = ns.child(id, name)
		if !ok {
			return errors.New("requested path not present")
		}
		if i < len(components)-1 && item.Kind != "dir" {
			return errors.New("intermediate component is not directory")
		}
		id = item.ID
	}
	if item.Kind != "file" {
		return errors.New("requested path is not a file")
	}
	v := ns.volume(id)
	if v == nil {
		return errors.New("volume missing")
	}
	ctx := context.Background()
	key := "final/" + v.VolumeID() + "/" + path.Base(logicalFile)
	switch action {
	case "finalize":
		if !confirmComplete {
			return errors.New("explicit torrent/client completion confirmation required")
		}
		if expectedSize < 0 || expectedHash == "" {
			return errors.New("expected size and independent SHA256 required")
		}
		// Flush all dirty blocks before sealing. A prior unknown upload
		// must be reconciled, never silently retried.
		if err := v.Sync(ctx); err != nil {
			return err
		}
		if err := v.Finalize(ctx, key, expectedSize, expectedHash); err != nil {
			return err
		}
		fmt.Println("CHUNKFS_V92_FINAL_INDEPENDENTLY_VERIFIED")
	case "recover-final":
		if err := v.RecoverFinal(ctx); err != nil {
			return err
		}
		fmt.Println("CHUNKFS_V92_FINAL_READONLY_RECOVERY_PASS")
	case "cleanup":
		if !approveDelete {
			return errors.New("explicit post-publication immutable chunk cleanup approval required")
		}
		if err := v.GarbageCollect(ctx); err != nil {
			return err
		}
		fmt.Println("CHUNKFS_V92_GC_FINALIZED_NO_SOURCE_CHUNKS")
	case "recover-cleanup":
		if err := v.RecoverGC(ctx); err != nil {
			return err
		}
		fmt.Println("CHUNKFS_V92_GC_READONLY_RECOVERY_PASS")
	default:
		return errors.New("unsupported offline action")
	}
	return nil
}
