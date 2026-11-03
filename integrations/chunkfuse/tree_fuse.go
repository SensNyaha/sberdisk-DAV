//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"example.com/go-sberdisk/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type treeDir struct {
	fs.Inode
	ns *namespace
	id string
}
type treeFile struct {
	fs.Inode
	ns *namespace
	id string
}

func inodeNumber(id string) uint64 {
	if id == nsRoot {
		return 1
	}
	v, _ := strconv.ParseUint(id[:16], 16, 64)
	if v == 0 {
		return 2
	}
	return v
}
func attrsFor(it entryMeta, out *fuse.Attr) {
	if it.Kind == "dir" {
		out.Mode = syscall.S_IFDIR | 0700
	} else {
		out.Mode = syscall.S_IFREG | 0600
	}
	out.Ino = inodeNumber(it.ID)
}
func (n *treeDir) instantiate(ctx context.Context, it entryMeta) *fs.Inode {
	mode := uint32(syscall.S_IFREG)
	var node fs.InodeEmbedder = &treeFile{ns: n.ns, id: it.ID}
	if it.Kind == "dir" {
		mode = syscall.S_IFDIR
		node = &treeDir{ns: n.ns, id: it.ID}
	}
	return n.NewPersistentInode(ctx, node, fs.StableAttr{Mode: mode, Ino: inodeNumber(it.ID)})
}
func treeErr(err error) syscall.Errno {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errNSExist):
		return syscall.EEXIST
	case errors.Is(err, errNSMissing):
		return syscall.ENOENT
	case errors.Is(err, errNSNotDir):
		return syscall.ENOTDIR
	case errors.Is(err, errNSDirNotEmpty):
		return syscall.ENOTEMPTY
	case errors.Is(err, errNSInvalid):
		return syscall.EINVAL
	case errors.Is(err, chunkfs.ErrBudget):
		return syscall.ENOSPC
	case errors.Is(err, context.Canceled):
		return syscall.EINTR
	case errors.Is(err, chunkfs.ErrPending):
		return syscall.EIO
	default:
		return syscall.EIO
	}
}
func (n *treeDir) Getattr(ctx context.Context, fh fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	out.Attr.Mode = syscall.S_IFDIR | 0700
	out.Attr.Ino = inodeNumber(n.id)
	return 0
}
func (n *treeDir) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	it, ok := n.ns.child(n.id, name)
	if !ok {
		return nil, syscall.ENOENT
	}
	attrsFor(it, &out.Attr)
	return n.instantiate(ctx, it), 0
}
func (n *treeDir) Readdir(ctx context.Context) (fs.DirStream, syscall.Errno) {
	items := n.ns.children(n.id)
	list := make([]fuse.DirEntry, 0, len(items))
	for _, it := range items {
		mode := uint32(syscall.S_IFREG)
		if it.Kind == "dir" {
			mode = syscall.S_IFDIR
		}
		list = append(list, fuse.DirEntry{Name: it.Name, Mode: mode, Ino: inodeNumber(it.ID)})
	}
	return fs.NewListDirStream(list), 0
}
func (n *treeDir) Mkdir(ctx context.Context, name string, mode uint32, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	it, err := n.ns.create(n.id, name, "dir")
	if err != nil {
		return nil, treeErr(err)
	}
	attrsFor(it, &out.Attr)
	return n.instantiate(ctx, it), 0
}
func (n *treeDir) Create(ctx context.Context, name string, flags uint32, mode uint32, out *fuse.EntryOut) (*fs.Inode, fs.FileHandle, uint32, syscall.Errno) {
	it, err := n.ns.create(n.id, name, "file")
	if err != nil {
		return nil, nil, 0, treeErr(err)
	}
	attrsFor(it, &out.Attr)
	return n.instantiate(ctx, it), nil, fuse.FOPEN_DIRECT_IO, 0
}
func (n *treeDir) Unlink(ctx context.Context, name string) syscall.Errno {
	return treeErr(n.ns.unlink(n.id, name, false))
}
func (n *treeDir) Rmdir(ctx context.Context, name string) syscall.Errno {
	return treeErr(n.ns.unlink(n.id, name, true))
}
func (n *treeDir) Rename(ctx context.Context, name string, newParent fs.InodeEmbedder, newName string, flags uint32) syscall.Errno {
	dst, ok := newParent.(*treeDir)
	if !ok || dst.ns != n.ns {
		return syscall.EXDEV
	}
	if flags&^uint32(1) != 0 {
		return syscall.ENOTSUP
	}
	return treeErr(n.ns.rename(n.id, name, dst.id, newName, flags&1 != 0))
}
func (n *treeFile) vol() *chunkfs.Volume { return n.ns.volume(n.id) }
func (n *treeFile) Getattr(ctx context.Context, fh fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	v := n.vol()
	if v == nil {
		return syscall.EIO
	}
	out.Attr.Mode = syscall.S_IFREG | 0600
	out.Attr.Ino = inodeNumber(n.id)
	out.Attr.Size = uint64(v.Size())
	return 0
}
func (n *treeFile) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	v := n.vol()
	if v == nil {
		return nil, 0, syscall.EIO
	}
	if flags&syscall.O_TRUNC != 0 {
		if err := n.ns.Truncate(ctx, n.id, 0); err != nil {
			return nil, 0, treeErr(err)
		}
	}
	return nil, fuse.FOPEN_DIRECT_IO, 0
}
func (n *treeFile) Read(ctx context.Context, fh fs.FileHandle, p []byte, offset int64) (fuse.ReadResult, syscall.Errno) {
	v := n.vol()
	if v == nil {
		return nil, syscall.EIO
	}
	count, err := v.ReadAt(ctx, p, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, treeErr(err)
	}
	return fuse.ReadResultData(p[:count]), 0
}
func (n *treeFile) Write(ctx context.Context, fh fs.FileHandle, p []byte, offset int64) (uint32, syscall.Errno) {
	v := n.vol()
	if v == nil {
		return 0, syscall.EIO
	}
	count, err := n.ns.WriteAt(ctx, n.id, p, offset)
	if err != nil {
		return uint32(count), treeErr(err)
	}
	return uint32(count), 0
}
func (n *treeFile) Fsync(ctx context.Context, fh fs.FileHandle, flags uint32) syscall.Errno {
	v := n.vol()
	if v == nil {
		return syscall.EIO
	}
	return treeErr(n.ns.Sync(ctx, n.id))
}
func (n *treeFile) Setattr(ctx context.Context, fh fs.FileHandle, in *fuse.SetAttrIn, out *fuse.AttrOut) syscall.Errno {
	v := n.vol()
	if v == nil {
		return syscall.EIO
	}
	if sz, ok := in.GetSize(); ok {
		if sz > uint64(^uint64(0)>>1) {
			return syscall.EFBIG
		}
		if err := n.ns.Truncate(ctx, n.id, int64(sz)); err != nil {
			return treeErr(err)
		}
	}
	return n.Getattr(ctx, fh, out)
}

// runMulti starts the experimental nested-tree facade. This is strictly
// offline-only and will never construct the SberDisk client or use a JWT.
func runMulti(mountpoint, state, cloud string, block, budget, totalBudget int64) error {
	if err := os.MkdirAll(mountpoint, 0700); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(state, "manifest.json")); err == nil {
		return fmt.Errorf("legacy single-file volume cannot be used as multi-file tree")
	}
	ns, err := openNamespaceWithTotal(state, chunkfs.OfflineStore{Root: cloud}, block, budget, totalBudget)
	if err != nil {
		return err
	}
	defer ns.close()
	server, err := fs.Mount(mountpoint, &treeDir{ns: ns, id: nsRoot}, &fs.Options{
		MountOptions: fuse.MountOptions{FsName: "chunkfs-tree-offline", Name: "chunkfs-tree-offline", Debug: false},
	})
	if err != nil {
		return err
	}
	log.Printf("CHUNKFS_V91_OFFLINE_TREE_MOUNT_READY %s", mountpoint)
	server.Wait()
	return nil
}
