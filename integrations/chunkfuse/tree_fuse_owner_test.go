//go:build linux

package main

import (
	"context"
	"os"
	"syscall"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

func assertMountOwner(t *testing.T, attr fuse.Attr) {
	t.Helper()
	if got, want := attr.Owner.Uid, uint32(os.Geteuid()); got != want {
		t.Fatalf("FUSE uid=%d, want mount owner uid=%d", got, want)
	}
	if got, want := attr.Owner.Gid, uint32(os.Getegid()); got != want {
		t.Fatalf("FUSE gid=%d, want mount owner gid=%d", got, want)
	}
}

func TestFUSETreeAttributesUseMountOwner(t *testing.T) {
	var listed fuse.Attr
	attrsFor(entryMeta{ID: "0123456789abcdef0123456789abcdef", Kind: "dir"}, &listed)
	assertMountOwner(t, listed)
	if listed.Mode != syscall.S_IFDIR|0700 {
		t.Fatalf("listed directory mode=%#o", listed.Mode)
	}

	dir := &treeDir{id: nsRoot}
	var directory fuse.AttrOut
	if errno := dir.Getattr(context.Background(), nil, &directory); errno != 0 {
		t.Fatalf("directory getattr: %v", errno)
	}
	assertMountOwner(t, directory.Attr)

	state := t.TempDir()
	cloud := t.TempDir()
	vol, err := chunkfs.Open(chunkfs.Options{Dir: state, Store: chunkfs.OfflineStore{Root: cloud}})
	if err != nil {
		t.Fatal(err)
	}
	defer vol.Close()

	file := &treeFile{ns: &namespace{}, id: "0123456789abcdef0123456789abcdef"}
	file.ns.volumes = map[string]*chunkfs.Volume{file.id: vol}
	var fileAttr fuse.AttrOut
	if errno := file.Getattr(context.Background(), nil, &fileAttr); errno != 0 {
		t.Fatalf("file getattr: %v", errno)
	}
	assertMountOwner(t, fileAttr.Attr)
}

func TestLegacyFUSEAttributesUseMountOwner(t *testing.T) {
	var rootAttr fuse.AttrOut
	if errno := (&rootNode{}).Getattr(context.Background(), nil, &rootAttr); errno != 0 {
		t.Fatalf("root getattr: %v", errno)
	}
	assertMountOwner(t, rootAttr.Attr)

	state := t.TempDir()
	cloud := t.TempDir()
	vol, err := chunkfs.Open(chunkfs.Options{Dir: state, Store: chunkfs.OfflineStore{Root: cloud}})
	if err != nil {
		t.Fatal(err)
	}
	defer vol.Close()
	var fileAttr fuse.AttrOut
	if errno := (&fileNode{vol: vol}).Getattr(context.Background(), nil, &fileAttr); errno != 0 {
		t.Fatalf("file getattr: %v", errno)
	}
	assertMountOwner(t, fileAttr.Attr)
}
