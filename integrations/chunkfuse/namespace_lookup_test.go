//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"example.com/go-sberdisk/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type heldFinalUpload struct {
	chunkfs.OfflineStore
	started, release chan struct{}
}

func (s *heldFinalUpload) PutStreamOnce(ctx context.Context, key string, size int64, r io.Reader) error {
	close(s.started)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.release:
		return s.OfflineStore.PutStreamOnce(ctx, key, size, r)
	}
}

func TestNamespaceColdLookupReturnsDurableFileSize(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	ctx := t.Context()
	root := t.TempDir()
	state := filepath.Join(root, "state")
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "objects")}
	open := func() *namespace {
		t.Helper()
		n, err := openNamespace(state, store, 4096, 8192)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	n := open()
	entry, err := n.create(nsRoot, "sparse.bin", "file")
	if err == nil {
		err = n.Truncate(ctx, entry.ID, 9493)
	}
	n.close()
	if err != nil {
		t.Fatal(err)
	}
	n = open()
	defer n.close()
	mnt := filepath.Join(root, "mnt")
	if err := os.Mkdir(mnt, 0700); err != nil {
		t.Fatal(err)
	}
	dir := &treeDir{ns: n, id: nsRoot}
	server, err := fs.Mount(mnt, dir, &fs.Options{MountOptions: fuse.MountOptions{FsName: "lookup-test"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Unmount(); err != nil {
			t.Error(err)
		}
		server.Wait()
	}()
	var lookup fuse.EntryOut
	if _, errno := dir.Lookup(ctx, "sparse.bin", &lookup); errno != 0 || lookup.Attr.Size != 9493 {
		t.Fatalf("first LOOKUP size=%d errno=%d", lookup.Attr.Size, errno)
	}
	if info, err := os.Stat(filepath.Join(mnt, "sparse.bin")); err != nil || info.Size() != 9493 {
		t.Fatalf("kernel stat did not return the same persisted size: %v", err)
	}
}

func TestKernelStatfsIncludesConfiguredFileCeiling(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	const limit = 100_000_000
	const block = 4096
	root := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "objects")}
	ledger, err := chunkfs.NewTransferBudget(store, filepath.Join(root, "budget"), "file-ceiling", 16*block, block, limit)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	n, err := openNamespaceWithConfig(filepath.Join(root, "state"), ledger, block, 2*block, 2*block, limit)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	mnt := filepath.Join(root, "mnt")
	if err := os.Mkdir(mnt, 0700); err != nil {
		t.Fatal(err)
	}
	server, err := fs.Mount(mnt, &treeDir{ns: n, id: nsRoot}, &fs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Unmount(); err != nil {
			t.Error(err)
		}
		server.Wait()
	}()
	var stats syscall.Statfs_t
	if err := syscall.Statfs(mnt, &stats); err != nil {
		t.Fatal(err)
	}
	if available := stats.Bavail * uint64(stats.Bsize); available < limit || available >= limit+uint64(stats.Bsize) {
		t.Fatalf("kernel advertised %d bytes for exact limit %d", available, limit)
	}
	staged, err := n.create(nsRoot, "staged.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x36}, 2*block-1)
	if count, err := n.WriteAt(t.Context(), staged.ID, payload, 0); count != len(payload) || err != nil {
		t.Fatalf("fill shared stage: %d bytes, %v", count, err)
	}
	f, err := os.Create(filepath.Join(mnt, "at-limit.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if count, err := f.WriteAt([]byte{0x5c}, limit-1); count != 1 || err != nil {
		t.Fatalf("write at configured limit: %d bytes, %v", count, err)
	}
	entry, ok := n.child(nsRoot, "at-limit.bin")
	if !ok {
		t.Fatal("target missing from namespace")
	}
	readManifest := func(id string) []byte {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(n.volumePath(id), "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	before := ledger.Stats()
	if before.ReservedBytes != 0 || before.AttemptedOps != 0 {
		t.Fatal("fixture moved data outside staging")
	}
	stagedManifest, targetManifest := readManifest(staged.ID), readManifest(entry.ID)
	// This crosses both a block boundary and the configured file ceiling.
	// The failed FUSE write must leave even its in-range prefix untouched.
	const start = limit/block*block - 1
	if count, err := f.WriteAt(bytes.Repeat([]byte{0xff}, limit-start+1), start); count != 0 || err == nil {
		t.Fatalf("write crossing configured limit: %d bytes, %v", count, err)
	}
	if count, err := f.WriteAt([]byte{0xff}, limit); count != 0 || err == nil {
		t.Fatalf("write past configured limit: %d bytes, %v", count, err)
	}
	if err := n.Truncate(t.Context(), staged.ID, -1); !errors.Is(err, chunkfs.ErrInvalid) {
		t.Fatalf("negative truncate: %v", err)
	}
	if after := ledger.Stats(); after != before {
		t.Fatalf("rejected ranges spent %d bytes and %d operations", after.ReservedBytes, after.AttemptedOps)
	}
	if !bytes.Equal(stagedManifest, readManifest(staged.ID)) || !bytes.Equal(targetManifest, readManifest(entry.ID)) {
		t.Fatal("rejected ranges changed a volume manifest")
	}
	info, err := f.Stat()
	if err != nil || info.Size() != limit {
		t.Fatalf("unexpected file after limit checks: %v, %v", info, err)
	}
}

func TestKernelStatReturnsDurableSizeDuringHeldFinalUpload(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	root := t.TempDir()
	store := &heldFinalUpload{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(root, "objects")},
		started: make(chan struct{}), release: make(chan struct{})}
	n, err := openNamespace(filepath.Join(root, "state"), store.OfflineStore, 4096, 8192)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	n.store = store
	entry, err := n.create(nsRoot, "held.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	v := n.volume(entry.ID)
	payload := bytes.Repeat([]byte{31}, 4096)
	if wrote, err := v.WriteAt(t.Context(), payload, 0); err != nil || wrote != len(payload) {
		t.Fatalf("stage file: n=%d err=%v", wrote, err)
	}
	if err := v.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	mnt := filepath.Join(root, "mnt")
	if err := os.Mkdir(mnt, 0700); err != nil {
		t.Fatal(err)
	}
	const size = 4096
	cacheTimeout := time.Duration(0)
	server, err := fs.Mount(mnt, &treeDir{ns: n, id: nsRoot}, &fs.Options{
		AttrTimeout: &cacheTimeout, EntryTimeout: &cacheTimeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Unmount(); err != nil {
			t.Error(err)
		}
		server.Wait()
	}()
	name := filepath.Join(mnt, "held.bin")
	fd, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	key := "final/" + v.VolumeID() + "/held.bin"
	finalDone := make(chan struct{})
	var finalErr error
	go func() {
		finalErr = v.Finalize(ctx, key, size, fmt.Sprintf("%x", sha256.Sum256(payload)))
		close(finalDone)
	}()
	defer func() { cancel(); <-finalDone }()
	select {
	case <-store.started:
	case <-finalDone:
		t.Fatal("did not reach the held upload", finalErr)
	case <-ctx.Done():
		t.Fatal("upload did not start before deadline")
	}
	statDone := make(chan error, 1)
	go func() {
		for _, stat := range []func() (os.FileInfo, error){func() (os.FileInfo, error) { return os.Stat(name) }, fd.Stat} {
			info, err := stat()
			if err != nil {
				statDone <- err
				return
			}
			if info.Size() != size {
				statDone <- fmt.Errorf("size %d, expected %d", info.Size(), size)
				return
			}
		}
		statDone <- nil
	}()
	select {
	case err := <-statDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("kernel stat waited for the unrelated final upload")
	}
	close(store.release)
	<-finalDone
	if finalErr != nil {
		t.Fatal(finalErr)
	}
}
