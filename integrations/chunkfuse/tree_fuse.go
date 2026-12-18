//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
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

// Every inode belongs to the process that owns the FUSE mount. Leaving
// Owner zero-valued reports root:root even when an unprivileged service owns
// the mount, making its 0700/0600 nodes inaccessible to the service itself.
func setMountOwner(out *fuse.Attr) {
	out.Owner.Uid = uint32(os.Geteuid())
	out.Owner.Gid = uint32(os.Getegid())
}
func attrsFor(it entryMeta, out *fuse.Attr) {
	setMountOwner(out)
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
	logProviderFailure(err)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, chunkfs.ErrPending):
		return syscall.EIO // Uncertainty dominates wrapped cancellation/budget causes.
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
	case errors.Is(err, errNSSealed):
		return syscall.EROFS
	case errors.Is(err, chunkfs.ErrNetworkBusy):
		return syscall.EBUSY
	case errors.Is(err, chunkfs.ErrBudget), errors.Is(err, syscall.ENOSPC):
		return syscall.ENOSPC
	case errors.Is(err, context.Canceled):
		return syscall.EINTR
	default:
		return syscall.EIO
	}
}

// Statfs must return nonzero space to real torrent clients: go-fuse's
// default implementation reports zeros. In offline mode use local backing
// filesystem capacity. A configured per-file test ceiling is reported
// as a virtual capacity rounded up to a filesystem block.
func (n *treeDir) Statfs(ctx context.Context, out *fuse.StatfsOut) syscall.Errno {
	var st syscall.Statfs_t
	if err := syscall.Statfs(n.ns.dir, &st); err != nil {
		return fs.ToErrno(err)
	}
	out.FromStatfsT(&st)
	if n.ns.maxLogical > 0 {
		const block = uint64(4096)
		total := (uint64(n.ns.maxLogical) + block - 1) / block
		out.Bsize = uint32(block)
		out.Frsize = uint32(block)
		out.Blocks = total
		out.Bfree = total
		out.Bavail = total
	}
	return 0
}
func (n *treeDir) Getattr(ctx context.Context, fh fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	out.Attr.Mode = syscall.S_IFDIR | 0700
	out.Attr.Ino = inodeNumber(n.id)
	setMountOwner(&out.Attr)
	return 0
}
func (n *treeDir) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	it, ok := n.ns.child(n.id, name)
	if !ok {
		return nil, syscall.ENOENT
	}
	attrsFor(it, &out.Attr)
	if it.Kind == "file" {
		v := n.ns.volume(it.ID)
		if v == nil {
			return nil, syscall.ENOENT
		}
		// LOOKUP can populate the kernel's attribute cache before GETATTR.
		// Existing files must expose their durable logical size in both.
		out.Attr.Size = uint64(v.Size())
	}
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
		return treeIOErr("getattr", os.ErrNotExist)
	}
	out.Attr.Mode = syscall.S_IFREG | 0600
	out.Attr.Ino = inodeNumber(n.id)
	out.Attr.Size = uint64(v.Size())
	setMountOwner(&out.Attr)
	return 0
}
func (n *treeFile) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	v := n.vol()
	if v == nil {
		return nil, 0, treeIOErr("open", os.ErrNotExist)
	}
	if flags&syscall.O_TRUNC != 0 {
		if err := n.ns.Truncate(ctx, n.id, 0); err != nil {
			return nil, 0, treeIOErr("open_truncate", err)
		}
	}
	return nil, fuse.FOPEN_DIRECT_IO, 0
}
func (n *treeFile) Read(ctx context.Context, fh fs.FileHandle, p []byte, offset int64) (fuse.ReadResult, syscall.Errno) {
	v := n.vol()
	if v == nil {
		return nil, treeIOErr("read", os.ErrNotExist)
	}
	var timing *chunkfs.PublishedReadTiming
	var started time.Time
	if n.ns.backend == "sberdisk" {
		ctx, timing = chunkfs.WithPublishedReadTiming(ctx)
		started = time.Now()
	}
	count, err := v.ReadAt(ctx, p, offset)
	if timing != nil {
		logSlowPublishedRead(*timing, time.Since(started), len(p), count)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, treeIOErr("read", err)
	}
	return fuse.ReadResultData(p[:count]), 0
}
func (n *treeFile) Write(ctx context.Context, fh fs.FileHandle, p []byte, offset int64) (uint32, syscall.Errno) {
	ctx, finish := traceTreeWrite(ctx)
	defer finish()
	v := n.vol()
	if v == nil {
		return 0, treeIOErr("write", os.ErrNotExist)
	}
	count, err := n.ns.WriteAt(ctx, n.id, p, offset)
	return treeWriteResult(offset, len(p), count, err)
}
func (n *treeFile) Fsync(ctx context.Context, fh fs.FileHandle, flags uint32) syscall.Errno {
	v := n.vol()
	if v == nil {
		return treeIOErr("fsync", os.ErrNotExist)
	}
	return treeIOErr("fsync", n.ns.Sync(ctx, n.id))
}
func (n *treeFile) Setattr(ctx context.Context, fh fs.FileHandle, in *fuse.SetAttrIn, out *fuse.AttrOut) syscall.Errno {
	v := n.vol()
	if v == nil {
		return treeIOErr("setattr", os.ErrNotExist)
	}
	if sz, ok := in.GetSize(); ok {
		if sz > uint64(^uint64(0)>>1) {
			return syscall.EFBIG
		}
		if err := n.ns.Truncate(ctx, n.id, int64(sz)); err != nil {
			return treeIOErr("setattr", err)
		}
	}
	return n.Getattr(ctx, fh, out)
}

// runMulti preserves the original offline-only FUSE workflow.
func runMulti(mountpoint, state, cloud string, block, budget, totalBudget int64) error {
	return runMultiWithStore(mountpoint, state, chunkfs.OfflineStore{Root: cloud}, block, budget, totalBudget, 0)
}

// runMultiWithStore uses an explicit prevalidated Store. Selecting a
// production-capable Store requires the CLI's independent safety gates.
func runMultiWithStore(mountpoint, state string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, network ...networkPolicy) error {
	return runMultiMountWithStore(mountpoint, state, store, block, budget, totalBudget, maxLogical, false, network...)
}

func runMultiReadOnlyWithStore(mountpoint, state string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, network ...networkPolicy) error {
	return runMultiMountWithStore(mountpoint, state, store, block, budget, totalBudget, maxLogical, true, network...)
}

func runMultiMountWithStore(mountpoint, state string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, readOnly bool, network ...networkPolicy) error {
	return runMultiMountWithCompletion(mountpoint, state, store, block, budget, totalBudget, maxLogical, readOnly, "", network...)
}

func runMultiMountWithCompletion(mountpoint, state string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, readOnly bool, queueDir string, network ...networkPolicy) error {
	return runMultiMountWithCleanup(mountpoint, state, store, block, budget, totalBudget, maxLogical, readOnly, queueDir, nil, network...)
}

func runMultiMountWithCleanup(mountpoint, state string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, readOnly bool, queueDir string, cleanup *completionCleanupConfig, network ...networkPolicy) error {
	return runMultiMountWithLifecycle(mountpoint, state, store, block, budget, totalBudget, maxLogical, readOnly, queueDir, cleanup, nil, network...)
}

func runMultiMountWithLifecycle(mountpoint, state string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, readOnly bool, queueDir string, cleanup *completionCleanupConfig, purge *completionOwnerPurgeConfig, network ...networkPolicy) error {
	return runMultiMountLifecycleLayout(mountpoint, state, store, block, budget, totalBudget, maxLogical, readOnly, queueDir, cleanup, purge, "", network...)
}

func runMultiMountLifecycleLayout(mountpoint, state string, store chunkfs.Store, block, budget, totalBudget, maxLogical int64, readOnly bool, queueDir string, cleanup *completionCleanupConfig, purge *completionOwnerPurgeConfig, publicationQueue string, network ...networkPolicy) error {
	if err := os.MkdirAll(mountpoint, 0700); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(state, "manifest.json")); err == nil {
		return fmt.Errorf("legacy single-file volume cannot be used as multi-file tree")
	}
	mode := namespaceMount
	if readOnly {
		mode = namespaceReadOnlyMount
	}
	ns, err := openNamespaceWithLayout(state, store, block, budget, totalBudget, maxLogical, mode, publicationQueue, network...)
	if err != nil {
		return err
	}
	defer ns.close()
	var queue *completionQueue
	if queueDir != "" {
		if readOnly {
			queue, err = openCompletionQueueForReview(queueDir)
		} else {
			queue, err = openCompletionQueue(queueDir)
		}
		if err != nil {
			return err
		}
		if err = queue.prepare(context.Background(), ns, mountpoint); err != nil {
			return err
		}
		if !readOnly && (cleanup == nil || !cleanup.ResumeRecovered) && (purge == nil || !purge.ResumeRecovered) {
			if err = queue.gcFence(context.Background()); err != nil {
				return err
			}
		}
	}
	if err := ns.completionGuard(); err != nil {
		return err
	}
	if cleanup != nil {
		if queue == nil || readOnly || !cleanup.Policy.valid() || !validGCSHA(cleanup.SHA256) {
			return errNSInvalid
		}
		first := cleanup.Policy.binding()
		if first.State != ns.dir || first.Scope != ns.scope || first.Backend != ns.backend || first.Queue != queue.dir || first.QueueID != ns.completionQueueID {
			return errNSInvalid
		}
		canonical, e := cleanupPolicyBytes(cleanup.Policy)
		if e != nil {
			return e
		}
		sum := sha256.Sum256(canonical)
		if hex.EncodeToString(sum[:]) != cleanup.SHA256 {
			return errNSInvalid
		}
		if err := privateDir(cleanup.Journal); err != nil {
			return err
		}
		proof, e := chunkfs.NewNetworkStore(store, ns.networkBudget, block)
		if e != nil {
			return e
		}
		ledger, _ := store.(*chunkfs.TransferBudget)
		queue.cleanup = &completionCleanupWorker{cfg: *cleanup, proof: proof, ledger: ledger, done: map[string]bool{}}
		if cleanup.Policy.owned() {
			if err := queue.cleanup.prepareOwned(context.Background(), ns, queue); err != nil {
				return err
			}
		}
		if cleanup.ResumeRecovered {
			ctx, cancel := context.WithTimeout(context.Background(), cleanup.Policy.attemptTimeout())
			err := queue.cleanup.resumeStartup(ctx, ns, queue)
			cancel()
			if err != nil {
				logCleanupFailure(err)
				logProviderFailure(err)
				return err
			}
		}
	}
	if purge != nil {
		if readOnly || queue == nil || !purge.Policy.valid() || cleanup != nil && cleanup.ResumeRecovered && purge.ResumeRecovered {
			return errNSInvalid
		}
		if err := privateDir(purge.Journal); err != nil {
			return err
		}
		proof, e := chunkfs.NewNetworkStore(store, ns.networkBudget, block)
		if e != nil {
			return e
		}
		queue.ownerPurge = &completionOwnerPurgeWorker{cfg: *purge, proof: proof, done: map[string]bool{}}
		if e = queue.ownerPurge.prepare(context.Background(), ns, queue); e != nil {
			return e
		}
		if purge.ResumeRecovered {
			ctx, cancel := context.WithTimeout(context.Background(), purge.Policy.attemptTimeout())
			e = queue.ownerPurge.resumeStartup(ctx, ns, queue)
			cancel()
			if e != nil {
				return e
			}
		}
	}
	fsName := "chunkfs-tree-offline"
	if ns.backend == "sberdisk" {
		fsName = "chunkfs-sberdisk-sandbox"
	}
	mountOptions := fuse.MountOptions{FsName: fsName, Name: fsName, Debug: false}
	if readOnly {
		mountOptions.Options = []string{"ro"}
		if ns.backend == "sberdisk" && ns.publicationPrefix != "" && maxLogical > chunkfs.FinalDiskSpoolMaxBytes {
			// go-fuse uses this limit for max_read and the kernel page count.
			// Larger direct reads carry one fresh proof per requested range.
			mountOptions.MaxWrite = 1 << 20
		}
	}
	server, err := fs.Mount(mountpoint, &treeDir{ns: ns, id: nsRoot}, &fs.Options{
		MountOptions: mountOptions,
	})
	if err != nil {
		return err
	}
	var stopCompletion func()
	if queue != nil && !readOnly {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); queue.run(ctx, ns) }()
		stopCompletion = func() { cancel(); <-done }
		defer stopCompletion()
	}
	if ns.backend == "sberdisk" {
		log.Printf("CHUNKFS_V96_GUARDED_SBERDISK_TEST_MOUNT_READY %s", mountpoint)
	} else {
		log.Printf("CHUNKFS_V91_OFFLINE_TREE_MOUNT_READY %s", mountpoint)
	}
	if ns.networkBudget != nil {
		st := ns.networkBudget.Stats()
		log.Printf("CHUNKFS_NETWORK_ADMISSION_ACTIVE max_requests=%d payload_mibps=%.2f",
			st.Limit, float64(st.RateBytesPerSecond)/float64(1<<20))
	}
	server.Wait()
	if stopCompletion != nil {
		stopCompletion()
	}
	if ns.networkBudget != nil {
		st := ns.networkBudget.Stats()
		log.Printf("CHUNKFS_NETWORK_ADMISSION_STATS active=%d peak=%d admitted_application_bytes=%d rate_bytes_per_second=%d",
			st.Active, st.Peak, st.ApplicationBytes, st.RateBytesPerSecond)
	}
	if ns.readCache != nil {
		st := ns.readCache.Stats()
		log.Printf("CHUNKFS_READ_CACHE_STATS hits=%d misses=%d evictions=%d entries=%d bytes=%d capacity=%d",
			st.Hits, st.Misses, st.Evictions, st.Entries, st.Bytes, st.CapacityBytes)
	}
	return nil
}
