//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func fixtureNS(t *testing.T) (*namespace, string, chunkfs.OfflineStore) {
	t.Helper()
	root := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	state := filepath.Join(root, "state")
	ns, err := openNamespace(state, store, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	return ns, state, store
}
func TestPersistentNamespaceRenameReplaceAndNoCycle(t *testing.T) {
	ctx := context.Background()
	ns, state, store := fixtureNS(t)
	dir, err := ns.create(nsRoot, "Release", "dir")
	if err != nil {
		t.Fatal(err)
	}
	inner, err := ns.create(dir.ID, "Season", "dir")
	if err != nil {
		t.Fatal(err)
	}
	a, err := ns.create(dir.ID, "episode.part", "file")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ns.create(inner.ID, "episode.mkv", "file")
	if err != nil {
		t.Fatal(err)
	}
	aVol := ns.volume(a.ID)
	bVol := ns.volume(b.ID)
	if _, err = aVol.WriteAt(ctx, []byte("OLD"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err = bVol.WriteAt(ctx, []byte("DESTINATION"), 0); err != nil {
		t.Fatal(err)
	}
	if err = aVol.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if err = bVol.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if err = ns.rename(nsRoot, "Release", inner.ID, "cyclic", false); !errors.Is(err, errNSInvalid) {
		t.Fatalf("cycle accepted: %v", err)
	}
	if err = ns.rename(dir.ID, "episode.part", inner.ID, "episode.mkv", true); !errors.Is(err, errNSExist) {
		t.Fatalf("no-replace ignored: %v", err)
	}
	if err = ns.rename(dir.ID, "episode.part", inner.ID, "episode.mkv", false); err != nil {
		t.Fatal(err)
	}
	meta, ok := ns.child(inner.ID, "episode.mkv")
	if !ok || meta.ID != a.ID {
		t.Fatal("source volume changed after atomic replace")
	}
	if _, ok = ns.nodes[b.ID]; ok {
		t.Fatal("replaced target still active")
	}
	if len(ns.tomb) != 1 || ns.tomb[0] != b.ID {
		t.Fatal("replaced target not retained for GC")
	}
	if !bytes.Equal(getAll(t, aVol, 3), []byte("OLD")) {
		t.Fatal("wrong rename content")
	}
	if !bytes.Equal(getAll(t, bVol, 11), []byte("DESTINATION")) {
		t.Fatal("old target prematurely deleted")
	}
	if err = ns.unlink(dir.ID, "Season", true); !errors.Is(err, errNSDirNotEmpty) {
		t.Fatalf("nonempty rmdir accepted: %v", err)
	}
	ns.close()
	ns, err = openNamespace(state, store, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	meta, ok = ns.child(inner.ID, "episode.mkv")
	if !ok || meta.ID != a.ID {
		t.Fatal("namespace lost replacement across restart")
	}
	if len(ns.tomb) != 1 || ns.tomb[0] != b.ID {
		t.Fatal("tombstone lost across restart")
	}
}
func getAll(t *testing.T, v *chunkfs.Volume, n int) []byte {
	t.Helper()
	buf := make([]byte, n)
	count, err := v.ReadAt(context.Background(), buf, 0)
	if err != nil || count != n {
		t.Fatalf("ReadAt %d: %v", count, err)
	}
	return buf
}
func TestNamespaceUniqueFileIdentityAcrossUnlink(t *testing.T) {
	ns, state, store := fixtureNS(t)
	a, err := ns.create(nsRoot, "retry.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	if err = ns.unlink(nsRoot, "retry.bin", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := ns.child(nsRoot, "retry.bin"); ok {
		t.Fatal("deleted entry still visible")
	}
	b, err := ns.create(nsRoot, "retry.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID {
		t.Fatal("new file reused old identity")
	}
	if err = checkTree(ns.nodes, ns.tomb); err != nil {
		t.Fatal(err)
	}
	ns.close()
	ns, err = openNamespace(state, store, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	current, ok := ns.child(nsRoot, "retry.bin")
	if !ok || current.ID != b.ID {
		t.Fatal("recreated name corrupted")
	}
	if len(ns.tomb) != 1 || ns.tomb[0] != a.ID {
		t.Fatal("old file cleanup identity lost")
	}
}

func TestNamespaceFailedTreeRenameDiscardsNewVolume(t *testing.T) {
	ns, state, store := fixtureNS(t)
	t.Cleanup(ns.close)
	ctx := t.Context()
	keep, err := ns.create(nsRoot, "keep.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("acknowledged bytes")
	if count, err := ns.WriteAt(ctx, keep.ID, payload, 0); err != nil || count != len(payload) {
		t.Fatalf("fixture write: %d %v", count, err)
	}

	tree := ns.statePath()
	saved := filepath.Join(state, "tree.saved")
	if err := os.Rename(tree, saved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(tree, 0700); err != nil {
		t.Fatal(err)
	}
	// An existing directory blocks installation of the regular tree file.
	_, err = ns.create(nsRoot, "new.bin", "file")
	var renameErr *os.LinkError
	if !errors.As(err, &renameErr) || renameErr.Op != "rename" || renameErr.New != tree || ns.poison {
		t.Fatalf("fixture did not fail before the tree commit: %v", err)
	}
	if err := os.Remove(tree); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(saved, tree); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(state, "volumes"))
	if err != nil || len(entries) != 1 || entries[0].Name() != keep.ID {
		t.Fatalf("failed create left an untracked volume: directory entries=%d err=%v", len(entries), err)
	}
	if _, exists := ns.child(nsRoot, "new.bin"); exists {
		t.Fatal("failed create became visible")
	}

	retry, err := ns.create(nsRoot, "new.bin", "file")
	if err != nil {
		t.Fatal("retry create", err)
	}
	ns.close()
	reopened, err := openNamespace(state, store, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.close()
	file, exists := reopened.child(nsRoot, "new.bin")
	if !exists || file.ID != retry.ID || reopened.volume(file.ID).Size() != 0 {
		t.Fatal("retried file did not reopen with the committed identity")
	}
	if !bytes.Equal(getAll(t, reopened.volume(keep.ID), len(payload)), payload) {
		t.Fatal("failed create changed the existing file")
	}
}

func TestGlobalStagingBudgetAcrossMultipleFiles(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	state := filepath.Join(root, "state")
	ns, err := openNamespaceWithTotal(state, store, 4096, 8192, 4096)
	if err != nil {
		t.Fatal(err)
	}
	a, err := ns.create(nsRoot, "first.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ns.create(nsRoot, "second.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ns.WriteAt(ctx, a.ID, bytes.Repeat([]byte("A"), 4096), 0); err != nil {
		t.Fatal(err)
	}
	_, used := ns.stagePressure()
	if used != 4096 {
		t.Fatalf("first write: usage %d", used)
	}
	if _, err := ns.WriteAt(ctx, b.ID, bytes.Repeat([]byte("B"), 4096), 0); err != nil {
		t.Fatal(err)
	}
	_, used = ns.stagePressure()
	if used > 4096 {
		t.Fatalf("aggregate over budget: %d", used)
	}
	if got := getAll(t, ns.volume(a.ID), 4096); !bytes.Equal(got, bytes.Repeat([]byte("A"), 4096)) {
		t.Fatal("first file changed")
	}
	if got := getAll(t, ns.volume(b.ID), 4096); !bytes.Equal(got, bytes.Repeat([]byte("B"), 4096)) {
		t.Fatal("second file changed")
	}
	if len(ns.volume(a.ID).RemoteBlocks()) == 0 {
		t.Fatal("backpressure did not evict first staged block")
	}
	// Tombstoning a dirty file must retain its staged bytes in the global
	// accounting even after restart, not leak unaccounted SSD occupation.
	if err := ns.unlink(nsRoot, "second.bin", false); err != nil {
		t.Fatal(err)
	}
	ns.close()
	ns, err = openNamespaceWithTotal(state, store, 4096, 8192, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	_, used = ns.stagePressure()
	if used > 4096 || used != 4096 {
		t.Fatalf("tombstoned journal not counted: %d", used)
	}
	if _, err := ns.WriteAt(ctx, a.ID, bytes.Repeat([]byte("C"), 4096), 4096); err != nil {
		t.Fatal(err)
	}
	_, used = ns.stagePressure()
	if used > 4096 {
		t.Fatalf("global limit violated after tombstone: %d", used)
	}
}

type heldStagingUpload struct {
	chunkfs.Store
	entered, release chan struct{}
}

func (s heldStagingUpload) PutOnce(ctx context.Context, key string, payload []byte) error {
	close(s.entered)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.release:
		return s.Store.PutOnce(ctx, key, payload)
	}
}

func TestNamespaceCanceledIOLeavesSharedAdmissionQueue(t *testing.T) {
	const block = 4096
	root := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "objects")}
	n, err := openNamespaceWithTotal(filepath.Join(root, "state"), store, block, 2*block, 2*block)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	ctx := t.Context()
	upload := heldStagingUpload{Store: n.store, entered: make(chan struct{}), release: make(chan struct{})}
	n.store = upload
	first, err := n.create(nsRoot, "flushing.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	// Give only the already-running flush a held Store. The disjoint file
	// uses the normal store and can proceed after that flush completes.
	n.store = upload.Store
	second, err := n.create(nsRoot, "queued.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x52}, block)
	for _, file := range []entryMeta{first, second} {
		if count, err := n.WriteAt(ctx, file.ID, payload, 0); count != block || err != nil {
			t.Fatalf("stage fixture data: %d bytes, %v", count, err)
		}
	}
	var workers sync.WaitGroup
	defer workers.Wait()
	release := sync.OnceFunc(func() { close(upload.release) })
	defer release()
	flushed := make(chan error, 1)
	workers.Go(func() { flushed <- n.Sync(ctx, first.ID) })
	select {
	case <-upload.entered:
	case <-time.After(time.Second):
		t.Fatal("first fsync did not enter the held upload")
	}
	waits := []struct {
		name string
		call func(context.Context) error
	}{
		{"write", func(ctx context.Context) error {
			count, err := n.WriteAt(ctx, second.ID, []byte{0xff}, 0)
			if count != 0 {
				t.Errorf("expired write committed %d bytes", count)
			}
			return err
		}},
		{"truncate", func(ctx context.Context) error { return n.Truncate(ctx, second.ID, 0) }},
		{"fsync", func(ctx context.Context) error { return n.Sync(ctx, second.ID) }},
	}
	for _, wait := range waits {
		deadline, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
		defer cancel()
		result := make(chan error, 1)
		workers.Go(func() { result <- wait.call(deadline) })
		select {
		case err := <-result:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("queued %s did not return its deadline: %v", wait.name, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("queued %s waited past its deadline for the unrelated fsync", wait.name)
		}
	}
	secondVolume := n.volume(second.ID)
	if secondVolume.StageBytes() != block || len(secondVolume.RemoteBlocks()) != 0 || !bytes.Equal(getAll(t, secondVolume, block), payload) {
		t.Fatal("cancelled requests changed the staged file")
	}
	release()
	if err := <-flushed; err != nil {
		t.Fatal(err)
	}
	if count, err := n.WriteAt(ctx, second.ID, []byte{0x26}, block); count != 1 || err != nil {
		t.Fatalf("live retry did not acquire released admission: %d bytes, %v", count, err)
	}
}

func TestNamespaceSealedStagingCountsAgainstSharedBudget(t *testing.T) {
	const block = 4096
	ctx := t.Context()
	root := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	ns, err := openNamespaceWithTotal(filepath.Join(root, "state"), store, block, 2*block, 2*block)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	a, err := ns.create(nsRoot, "first.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ns.create(nsRoot, "second.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{19}, block)
	if n, err := ns.WriteAt(ctx, a.ID, payload, 0); n != block || err != nil {
		t.Fatalf("stage first: %d %v", n, err)
	}
	if ns.sealedStageRoom() != block {
		t.Fatal("finalization must reserve one block of shared headroom")
	}
	ns.sealed = map[string]bool{a.ID: true}
	if candidates, used := ns.stagePressure(); used != block || len(candidates) != 0 || ns.sealedStageRoom() != 0 {
		t.Fatal("sealed source still occupies capacity and cannot be flushed")
	}
	for _, offset := range []int64{0, block} {
		if n, err := ns.WriteAt(ctx, b.ID, payload, offset); n != block || err != nil {
			t.Fatalf("disjoint write %d: %d %v", offset, n, err)
		}
	}
	if _, used := ns.stagePressure(); used != 2*block || len(ns.volume(a.ID).RemoteBlocks()) != 0 || len(ns.volume(b.ID).RemoteBlocks()) != 1 {
		t.Fatal("pressure failed to flush only the disjoint source")
	}
}

func TestGlobalStagingFlushesOnlyEnoughForIncomingWrite(t *testing.T) {
	const block = 4096
	ctx := context.Background()
	root := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	ns, err := openNamespaceWithTotal(filepath.Join(root, "state"), store, block, 2*block, 2*block)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	a, err := ns.create(nsRoot, "first.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ns.create(nsRoot, "second.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	first := bytes.Repeat([]byte{0x41}, block)
	second := bytes.Repeat([]byte{0x42}, block)
	for i, payload := range [][]byte{first, second} {
		if n, err := ns.WriteAt(ctx, a.ID, payload, int64(i*block)); n != len(payload) || err != nil {
			t.Fatalf("first file block %d: %d %v", i, n, err)
		}
	}
	third := bytes.Repeat([]byte{0x43}, block)
	if n, err := ns.WriteAt(ctx, b.ID, third, 0); n != len(third) || err != nil {
		t.Fatalf("second file write: %d %v", n, err)
	}
	volume := ns.volume(a.ID)
	if staged, committed := volume.StageBytes(), len(volume.RemoteBlocks()); staged != block || committed != 1 {
		t.Fatalf("first file staged %d bytes and committed %d blocks", staged, committed)
	}
	if _, used := ns.stagePressure(); used != 2*block {
		t.Fatalf("global staged bytes %d, want %d", used, 2*block)
	}
	if got := getAll(t, volume, 2*block); !bytes.Equal(got, append(first, second...)) {
		t.Fatal("pressure flush changed first file bytes")
	}
	if got := getAll(t, ns.volume(b.ID), block); !bytes.Equal(got, third) {
		t.Fatal("second file bytes differ")
	}
	if err := ns.Sync(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if volume.StageBytes() != 0 || len(volume.RemoteBlocks()) != 2 {
		t.Fatal("explicit fsync must commit all remaining blocks")
	}
}

func TestNamespaceExclusiveWriterLock(t *testing.T) {
	ns, state, store := fixtureNS(t)
	if _, err := openNamespace(state, store, 4096, 4096); !errors.Is(err, errNSBusy) {
		t.Fatalf("second namespace writer not rejected: %v", err)
	}
	ns.close()
	ns, err := openNamespace(state, store, 4096, 4096)
	if err != nil {
		t.Fatalf("restart lock not released: %v", err)
	}
	ns.close()
}
