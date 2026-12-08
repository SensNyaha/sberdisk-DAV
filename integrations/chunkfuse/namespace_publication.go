//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

const ordinaryPublicationPrefix = "files"

// Called before constructing a network client. New CLI multi mounts default
// to ordinary publication; existing durable layouts never change implicitly.
func selectNamespacePublication(state, queue string, create, legacy bool) (bool, error) {
	var disk nsDisk
	err := completionRead(filepath.Join(state, "tree.json"), &disk)
	if errors.Is(err, os.ErrNotExist) {
		if !create || legacy {
			return false, nil
		}
		if !filepath.IsAbs(state) || filepath.Clean(state) != state || privateDir(queue) != nil || containedPath(state, queue) || containedPath(queue, state) {
			return false, errors.New("new ordinary namespaces require an absolute state and separate private -completion-queue; use -legacy-publication only for legacy experiments")
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !validCompletionDisk(disk) {
		return false, errNSInvalid
	}
	if disk.Version != 3 {
		return false, nil
	}
	if legacy || create && queue == "" || queue != "" && filepath.Clean(queue) != disk.CompletionQueue {
		return false, errNSCompletionRequired
	}
	return true, nil
}

// Creation only, under namespace ownership. Never reinterpret an orphaned
// volume tree as a fresh ordinary namespace after its tree.json was lost.
func checkFreshPublicationState(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		switch entry.Name() {
		case ".tree-lock", ".transfer-budget.lock", "transfer-budget.json":
			if !entry.Type().IsRegular() {
				return errNSInvalid
			}
		case "volumes":
			if !entry.IsDir() {
				return errNSInvalid
			}
			files, err := os.ReadDir(filepath.Join(dir, "volumes"))
			if err != nil {
				return err
			}
			if len(files) != 0 {
				return errNSInvalid
			}
		default:
			return errNSInvalid
		}
	}
	return nil
}

func validPublicationBindingFields(b completionBinding) bool {
	return b.PublicationProtocol == 0 && b.PublicationPrefix == "" ||
		b.PublicationProtocol == 1 && b.PublicationPrefix == ordinaryPublicationPrefix && b.Version == completionBindingVersion
}

func (q *completionQueue) validatePublicationBootstrapLocked(b completionBinding) error {
	if b.PublicationProtocol == 0 {
		return nil
	}
	var disk nsDisk
	if !filepath.IsAbs(b.State) || filepath.Clean(b.State) != b.State || completionRead(filepath.Join(b.State, "tree.json"), &disk) != nil || !validCompletionDisk(disk) || disk.Version != 3 || disk.PublicationPrefix != b.PublicationPrefix || disk.CompletionQueue != q.dir || disk.Backend != b.Backend || disk.Scope != b.Scope {
		return errNSCompletionRequired
	}
	if disk.CompletionQueueID != "" {
		id, err := q.identityLocked(false)
		if err != nil || id != disk.CompletionQueueID {
			return errNSCompletionRequired
		}
	}
	return nil
}

func (n *namespace) logicalPathLocked(id string) (string, error) {
	var parts []string
	seen := map[string]bool{}
	for id != nsRoot {
		entry, ok := n.nodes[id]
		if !ok || seen[id] || !validName(entry.Name) || len(parts) >= cleanupPlanMaxVolumes {
			return "", errNSInvalid
		}
		seen[id] = true
		parts = append(parts, entry.Name)
		id = entry.Parent
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	if len(parts) == 0 {
		return "", errNSInvalid
	}
	return strings.Join(parts, "/"), nil
}

func (n *namespace) canPublishStaging(v *chunkfs.Volume) bool {
	return n.publicationPrefix != "" && v.SupportsStagedPublication()
}

func (n *namespace) completionSourceReady(v *chunkfs.Volume) bool {
	return !v.HasPending() && (v.StageBytes() == 0 || n.canPublishStaging(v))
}

func (n *namespace) validatePublicationRoutes() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	claimed := map[string]string{}
	for id, v := range n.volumes {
		key := v.PublicationKey()
		if n.publicationPrefix == "" {
			if key != "" {
				return errNSInvalid
			}
			continue
		}
		final, hasFinal := v.FinalState()
		if key == "" {
			if hasFinal {
				return errNSInvalid
			}
			continue
		}
		file, err := n.logicalPathLocked(id)
		if err != nil {
			return err
		}
		seal, ok := n.completionSeals[id]
		if key != n.publicationPrefix+"/"+file || !ok || !n.sealed[id] || v.Size() != seal.Size || !n.completionSourceReady(v) {
			return errNSCompletionRequired
		}
		if hasFinal && (final.Key != key || final.Size != seal.Size || final.SHA256 != seal.SHA256) {
			return errNSInvalid
		}
		if old := claimed[key]; old != "" && old != id {
			return errNSInvalid
		}
		claimed[key] = id
	}
	return nil
}

func (q *completionQueue) checkPublicationProducerLocked(meta completionTorrent) error {
	var binding completionBinding
	if err := completionRead(filepath.Join(q.dir, "binding.json"), &binding); err != nil {
		return err
	}
	return q.validatePublicationBindingLocked(binding, meta)
}

// No namespace lock or cloud IO. Producers read only bounded durable metadata;
// a bootstrap namespace cannot accept work until its original ID is attached.
func (q *completionQueue) validatePublicationBindingLocked(b completionBinding, meta completionTorrent) error {
	if !validPublicationBindingFields(b) {
		return errNSInvalid
	}
	var disk nsDisk
	err := completionRead(filepath.Join(b.State, "tree.json"), &disk)
	if b.PublicationProtocol == 0 {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		} // legacy detached producer fixtures
		if err != nil {
			return err
		}
		if disk.Version == 3 || disk.PublicationPrefix != "" {
			return errNSCompletionRequired
		}
		return nil
	}
	if err != nil || !validCompletionDisk(disk) || disk.Version != 3 || disk.PublicationPrefix != b.PublicationPrefix || disk.Backend != b.Backend || disk.Scope != b.Scope || disk.CompletionQueue != q.dir || disk.CompletionQueueID == "" {
		return errNSCompletionRequired
	}
	id, err := q.identityLocked(false)
	if err != nil || id != disk.CompletionQueueID {
		return errNSCompletionRequired
	}
	for _, file := range meta.Files {
		key := b.PublicationPrefix + "/" + file.File
		if len(key) >= 256 || b.Backend == "sberdisk" && len(key) > 220 {
			return errNSInvalid
		}
	}
	return nil
}

func (n *namespace) publicationBatchGuard(ctx context.Context) error {
	if n.publicationPrefix == "" {
		return nil
	}
	q, err := openCompletionQueue(n.completionQueue)
	if err != nil {
		return err
	}
	if err = q.locked(ctx, func() error { return q.checkPublicationProducerLocked(completionTorrent{}) }); err != nil {
		return err
	}
	return n.validatePublicationRoutes()
}

func (n *namespace) publicationKey(file string, v *chunkfs.Volume) string {
	if n.publicationPrefix != "" {
		return n.publicationPrefix + "/" + file
	}
	parts := strings.Split(file, "/")
	return "final/" + v.VolumeID() + "/" + parts[len(parts)-1]
}
