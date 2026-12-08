//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
	"golang.org/x/sys/unix"
)

func fillStagingFilesystem(t *testing.T, root string, freeBlocks uint64) func() {
	t.Helper()
	var stats syscall.Statfs_t
	if err := syscall.Statfs(root, &stats); err != nil {
		t.Fatal(err)
	}
	privateTmpfs := stats.Type == unix.TMPFS_MAGIC && stats.Blocks == 32 && int64(stats.Bsize) == int64(os.Getpagesize())
	privateExt4 := stats.Type == unix.EXT4_SUPER_MAGIC && stats.Bsize == 4096 && stats.Blocks > 0 && stats.Blocks <= (16<<20)/4096
	if (!privateTmpfs && !privateExt4) || stats.Bavail <= freeBlocks {
		t.Fatalf("expected an isolated bounded staging filesystem: %+v", stats)
	}
	fillers := make([]string, 0, 17)
	allocate := func(blocks uint64) {
		name := filepath.Join(root, fmt.Sprintf("test-filler-%02d", len(fillers)))
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if err = errors.Join(unix.Fallocate(int(f.Fd()), 0, 0, int64(blocks)*int64(stats.Bsize)), f.Close()); err != nil {
			t.Fatal(err)
		}
		fillers = append(fillers, name)
		if err = syscall.Statfs(root, &stats); err != nil {
			t.Fatal(err)
		}
	}
	blocks := stats.Bavail - freeBlocks
	if privateExt4 {
		// Large extents can consume extra metadata blocks. Leave room for
		// those, then fill the tail with one extent stored in each file's inode.
		if blocks <= 16 {
			t.Fatal("ext4 staging fixture has too little free space")
		}
		blocks -= 16
	}
	allocate(blocks)
	for privateExt4 && stats.Bavail > freeBlocks && len(fillers) < cap(fillers) {
		allocate(1)
	}
	if err := syscall.Statfs(root, &stats); err != nil || stats.Bavail != freeBlocks {
		t.Fatalf("staging filesystem has %d free blocks, want %d: %v", stats.Bavail, freeBlocks, err)
	}
	return func() {
		for _, filler := range fillers {
			if err := os.Remove(filler); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestKernelStagingENOSPCPreservesAcknowledgedWrites(t *testing.T) {
	block := int64(os.Getpagesize())
	testKernelStagingENOSPC(t, block, func(t *testing.T, base string) string {
		t.Helper()
		disk := filepath.Join(base, "staging")
		if err := os.Mkdir(disk, 0700); err != nil {
			t.Fatal(err)
		}
		options := fmt.Sprintf("size=%d,mode=0700", 32*block)
		err := syscall.Mount("tmpfs", disk, "tmpfs", syscall.MS_NODEV|syscall.MS_NOSUID|syscall.MS_NOEXEC, options)
		if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			t.Skip("isolated tmpfs mount unavailable")
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := syscall.Unmount(disk, 0); err != nil {
				t.Error(err)
			}
		})
		return disk
	})
}

func TestKernelStagingENOSPCPreservesAcknowledgedWritesOnExt4(t *testing.T) {
	root := privateStagingExt4Root(t, 16<<20)
	testKernelStagingENOSPC(t, 4096, func(t *testing.T, _ string) string {
		t.Helper()
		disk, err := os.MkdirTemp(root, "staging-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(disk); err != nil {
				t.Error(err)
			}
		})
		return disk
	})
}

func privateStagingExt4Root(t *testing.T, maxBytes uint64) string {
	t.Helper()
	root := os.Getenv("SBERDISK_STAGING_ENOSPC_EXT4_ROOT")
	if root == "" {
		t.Skip("requires the private ext4 image from testdata/staging_ext4_enospc.sh")
	}
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() || !filepath.IsAbs(root) || filepath.Clean(root) != root {
		t.Fatal("expected the exact staging mount directory", err)
	}
	var stats, parent syscall.Statfs_t
	if err := syscall.Statfs(root, &stats); err != nil || stats.Type != unix.EXT4_SUPER_MAGIC || stats.Bsize != 4096 || stats.Blocks == 0 || stats.Blocks > maxBytes/4096 {
		t.Fatal("expected a bounded ext4 staging image", err)
	}
	if err := syscall.Statfs(filepath.Dir(root), &parent); err != nil || stats.Fsid == parent.Fsid {
		t.Fatal("expected a separate mounted filesystem", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "lost+found" || !entries[0].IsDir() {
		t.Fatal("expected a fresh ext4 staging image", err)
	}
	return root
}

func testKernelStagingENOSPC(t *testing.T, block int64, makeDisk func(*testing.T, string) string) {
	t.Helper()
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	for _, tc := range []struct {
		name       string
		freeBlocks uint64
		truncate   bool
	}{
		{name: "before-record"},
		{name: "before-manifest", freeBlocks: 1},
		{name: "truncate-before-manifest", freeBlocks: 1, truncate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			base := t.TempDir()
			disk := makeDisk(t, base)
			mnt := filepath.Join(base, "mnt")
			if err := os.Mkdir(mnt, 0700); err != nil {
				t.Fatal(err)
			}
			state := filepath.Join(disk, "state")
			remote := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
			ledgerDir := filepath.Join(base, "ledger")
			ledger, err := chunkfs.NewTransferBudget(remote, ledgerDir, "staging-disk-test", 16*block, block, block)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { ledger.Close() })
			ns, err := openNamespaceWithConfig(state, ledger, block, 4*block, 4*block, 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(ns.close)
			entry, err := ns.create(nsRoot, "fixture.bin", "file")
			if err != nil {
				t.Fatal(err)
			}
			server, err := fs.Mount(mnt, &treeDir{ns: ns, id: nsRoot}, &fs.Options{})
			if err != nil {
				t.Fatal(err)
			}
			mounted := true
			t.Cleanup(func() {
				if mounted {
					if err := server.Unmount(); err != nil {
						t.Error(err)
						return
					}
					server.Wait()
				}
			})
			fd, err := os.OpenFile(filepath.Join(mnt, "fixture.bin"), os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { fd.Close() })
			original := bytes.Repeat([]byte{0x5a}, int(block))
			next := bytes.Repeat([]byte{0xa5}, int(block))
			if wrote, err := fd.WriteAt(original, 0); err != nil || wrote != len(original) {
				t.Fatalf("initial write: %d %v", wrote, err)
			}
			if tc.truncate {
				if err := fd.Sync(); err != nil {
					t.Fatal(err)
				}
			}
			manifest := filepath.Join(ns.volumePath(entry.ID), "manifest.json")
			before, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			clear := fillStagingFilesystem(t, disk, tc.freeBlocks)
			if tc.truncate {
				tail := block / 2
				err := ns.Truncate(ctx, entry.ID, tail)
				var pathErr *os.PathError
				if !errors.Is(err, syscall.ENOSPC) || !errors.As(err, &pathErr) ||
					filepath.Dir(pathErr.Path) != filepath.Dir(manifest) || !strings.HasPrefix(filepath.Base(pathErr.Path), ".manifest-next-") {
					t.Fatalf("truncate did not reach the full manifest write: %v", err)
				}
				if err := fd.Truncate(tail); !errors.Is(err, syscall.ENOSPC) {
					t.Errorf("kernel truncate under full staging: %v", err)
				}
				if after, err := os.ReadFile(manifest); err != nil || !bytes.Equal(after, before) {
					t.Fatal("failed truncate changed the durable manifest", err)
				}
				stage := filepath.Join(filepath.Dir(manifest), "stage")
				if entries, err := os.ReadDir(stage); err != nil || len(entries) != 0 {
					t.Errorf("failed truncate left an unreferenced tail: %d entries, %v", len(entries), err)
				}
				got := make([]byte, len(original))
				if n, err := fd.ReadAt(got, 0); n != len(got) || err != nil || !bytes.Equal(got, original) {
					t.Errorf("accepted bytes unavailable after failed truncate: %d %v", n, err)
				}
				clear()
				if err := fd.Truncate(tail); err != nil {
					t.Fatalf("same FD truncate after freeing space: %v", err)
				}
				if err := fd.Truncate(block); err != nil {
					t.Fatal(err)
				}
				clearTail := make([]byte, len(original))
				copy(clearTail, original[:tail])
				if n, err := fd.ReadAt(got, 0); n != len(got) || err != nil || !bytes.Equal(got, clearTail) {
					t.Fatalf("reextension after truncate exposed stale bytes: %d %v", n, err)
				}
				if err := fd.Sync(); err != nil {
					t.Fatal(err)
				}
				return
			}
			// The direct path identifies the failed persistence step. The FD
			// below independently checks what kernel FUSE returns to the client.
			written, writeErr := ns.WriteAt(ctx, entry.ID, next, block)
			var pathErr *os.PathError
			if written != 0 || !errors.Is(writeErr, syscall.ENOSPC) || !errors.As(writeErr, &pathErr) {
				t.Fatalf("staging write did not report its failing path: %d %v", written, writeErr)
			}
			if tc.name == "before-record" && filepath.Dir(pathErr.Path) != filepath.Join(ns.volumePath(entry.ID), "stage") ||
				tc.name == "before-manifest" && (filepath.Dir(pathErr.Path) != ns.volumePath(entry.ID) || !strings.HasPrefix(filepath.Base(pathErr.Path), ".manifest-next-")) {
				t.Fatal("staging write did not reach the intended persistence step", pathErr.Op)
			}
			if wrote, err := fd.WriteAt(next, block); wrote != 0 || !errors.Is(err, syscall.ENOSPC) {
				t.Errorf("full filesystem write: %d %v", wrote, err)
			}
			if after, err := os.ReadFile(manifest); err != nil || !bytes.Equal(after, before) {
				t.Fatal("failed write changed the durable manifest", err)
			}
			read := make([]byte, len(original))
			if n, err := fd.ReadAt(read, 0); err != nil || n != len(read) || !bytes.Equal(read, original) {
				t.Errorf("accepted bytes unavailable under disk pressure: %d %v", n, err)
			}
			if stats := ledger.Stats(); stats.AttemptedOps != 0 || stats.ReservedBytes != 0 {
				t.Fatal("rejected staging write accessed the store", stats)
			}
			clear()
			if wrote, err := fd.WriteAt(next, block); err != nil || wrote != len(next) {
				t.Fatalf("same FD retry after freeing space: %d %v", wrote, err)
			}
			if err := errors.Join(fd.Sync(), fd.Close()); err != nil {
				t.Fatal(err)
			}
			if err := server.Unmount(); err != nil {
				t.Fatal(err)
			}
			server.Wait()
			mounted = false
			ns.close()
			spent := ledger.Stats()
			if spent.ReservedBytes != 4*block || spent.AttemptedOps != 4 {
				t.Fatal("expected two independently verified block uploads", spent)
			}
			if err := ledger.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := chunkfs.NewTransferBudget(remote, ledgerDir, spent.Scope, spent.MaximumBytes, block, block)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { reopened.Close() })
			if reopened.Stats() != spent {
				t.Fatal("reopen changed cumulative transfer accounting")
			}
			cold, err := openNamespaceWithConfig(state, reopened, block, 4*block, 4*block, 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(cold.close)
			volume := cold.volume(entry.ID)
			if volume == nil {
				t.Fatal("reopened volume missing")
			}
			got := make([]byte, 2*block)
			if read, err := volume.ReadAt(ctx, got, 0); err != nil || read != len(got) || !bytes.Equal(got, append(original, next...)) {
				t.Fatalf("reopened bytes differ: %d %v", read, err)
			}
		})
	}
}
