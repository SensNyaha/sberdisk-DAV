//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"example.com/go-sberdisk/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
	"golang.org/x/sys/unix"
)

func fillStagingFilesystem(t *testing.T, root string, freePages uint64) func() {
	t.Helper()
	var stats syscall.Statfs_t
	if err := syscall.Statfs(root, &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Type != unix.TMPFS_MAGIC || stats.Blocks != 32 || int64(stats.Bsize) != int64(os.Getpagesize()) || stats.Bavail <= freePages {
		t.Fatalf("expected an isolated 32-page tmpfs: %+v", stats)
	}
	filler := filepath.Join(root, "test-filler")
	f, err := os.OpenFile(filler, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	err = unix.Fallocate(int(f.Fd()), 0, 0, int64(stats.Bavail-freePages)*int64(stats.Bsize))
	if err = errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Statfs(root, &stats); err != nil || stats.Bavail != freePages {
		t.Fatalf("tmpfs has %d free blocks, want %d: %v", stats.Bavail, freePages, err)
	}
	return func() {
		if err := os.Remove(filler); err != nil {
			t.Fatal(err)
		}
	}
}

func TestKernelStagingENOSPCPreservesAcknowledgedWrites(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	block := int64(os.Getpagesize())
	for name, freePages := range map[string]uint64{"before-record": 0, "before-manifest": 1} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			base := t.TempDir()
			disk, mnt := filepath.Join(base, "staging"), filepath.Join(base, "mnt")
			for _, path := range []string{disk, mnt} {
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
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
			manifest := filepath.Join(ns.volumePath(entry.ID), "manifest.json")
			before, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			clear := fillStagingFilesystem(t, disk, freePages)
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
