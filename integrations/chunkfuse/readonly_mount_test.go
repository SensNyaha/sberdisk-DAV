//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func TestV118ReadOnlyLiveConfigRejectsMutationApprovals(t *testing.T) {
	c := testLiveConfig(t)
	c.ReadOnly = true
	c.ApproveWrites = false
	if err := validateLiveConfig(c); err != nil {
		t.Fatal(err)
	}
	for _, f := range []func(*liveConfig){func(c *liveConfig) { c.ApproveWrites = true }, func(c *liveConfig) { c.ApproveDeletes = true }, func(c *liveConfig) { c.ApproveChunkDelete = true }, func(c *liveConfig) { c.Action = "finalize" }} {
		bad := c
		f(&bad)
		if validateLiveConfig(bad) == nil {
			t.Fatal("read-only mode accepted a mutation action/approval")
		}
	}
}

func TestV118KernelReadOnlyMountBlocksMutations(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	base := t.TempDir()
	state, mnt := filepath.Join(base, "state"), filepath.Join(base, "mnt")
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	ns, err := openNamespaceWithConfig(state, store, 65536, 262144, 524288, 1048576)
	if err != nil {
		t.Fatal(err)
	}
	file, err := ns.create(nsRoot, "fixture.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ns.WriteAt(context.Background(), file.ID, []byte("read-only-fixture"), 0); err != nil {
		t.Fatal(err)
	}
	if ns.Sync(context.Background(), file.ID) != nil {
		t.Fatal("fixture sync failed")
	}
	ns.close()
	manifest, err := os.ReadFile(filepath.Join(state, "volumes", file.ID, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- runMultiReadOnlyWithStore(mnt, state, store, 65536, 262144, 524288, 1048576) }()
	mounted := false
	t.Cleanup(func() {
		if mounted {
			if output, unmountErr := exec.Command("fusermount3", "-u", mnt).CombinedOutput(); unmountErr != nil {
				t.Logf("normal read-only test unmount failed: %v: %s", unmountErr, output)
			}
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				if output, unmountErr := exec.Command("fusermount3", "-uz", mnt).CombinedOutput(); unmountErr != nil {
					t.Errorf("lazy read-only test unmount failed: %v: %s", unmountErr, output)
				}
			}
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Error("same read-only mount still active")
			}
		}
	})
	for i := 0; i < 100; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			mounted = true
			break
		}
		select {
		case <-done:
			t.Fatal("read-only mount terminated")
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !mounted {
		t.Fatal("read-only mount not ready; no replacement")
	}
	path := filepath.Join(mnt, "fixture.bin")
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "read-only-fixture" {
		t.Fatal("read-only content mismatch")
	}
	for name, op := range map[string]func() error{
		"create": func() error {
			f, e := os.OpenFile(filepath.Join(mnt, "new.bin"), os.O_CREATE|os.O_WRONLY, 0600)
			if f != nil {
				f.Close()
			}
			return e
		},
		"write": func() error {
			f, e := os.OpenFile(path, os.O_WRONLY, 0)
			if f != nil {
				f.Close()
			}
			return e
		},
		"truncate": func() error { return os.Truncate(path, 0) },
		"mkdir":    func() error { return os.Mkdir(filepath.Join(mnt, "newdir"), 0700) },
		"rename":   func() error { return os.Rename(path, filepath.Join(mnt, "moved.bin")) },
		"unlink":   func() error { return os.Remove(path) },
	} {
		t.Run(name, func(t *testing.T) {
			if !errors.Is(op(), syscall.EROFS) {
				t.Fatal("kernel did not reject mutation as EROFS")
			}
		})
	}
	after, err := os.ReadFile(filepath.Join(state, "volumes", file.ID, "manifest.json"))
	if err != nil || string(after) != string(manifest) {
		t.Fatal("read-only mount changed volume data state")
	}
	t.Log("V118_KERNEL_RO_READ_PASS_ALL_MUTATIONS_EROFS_MANIFEST_UNCHANGED")
}
