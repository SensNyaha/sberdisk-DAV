//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/go-sberdisk/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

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
