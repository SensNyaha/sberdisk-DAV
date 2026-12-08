//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/hanwen/go-fuse/v2/fs"
)

func TestKernelStagingCompactsRecordsWithNoTransfer(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	const block, staging, fragment, records, logical = 4 << 20, 192 << 20, 16 << 10, 6144, 1 << 30
	base := t.TempDir()
	state, mnt := filepath.Join(base, "state"), filepath.Join(base, "mnt")
	if err := os.Mkdir(mnt, 0700); err != nil {
		t.Fatal(err)
	}
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	ledger, err := chunkfs.NewTransferBudget(store, filepath.Join(base, "ledger"), "kernel-staging-compaction", 16<<20, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	n, err := openNamespaceWithConfig(state, ledger, block, staging, staging, logical)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := n.create(nsRoot, "fixture.bin", "file")
	volume := n.volumePath(entry.ID)
	n.close()
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(volume, "manifest.json")
	var seed struct {
		Version, BlockBytes, Size int
		VolumeID                  string
		Seq                       uint64
		Blocks                    map[string]chunkfs.BlockRef
		Records                   []chunkfs.Record
	}
	raw, err := os.ReadFile(manifest)
	if err != nil || json.Unmarshal(raw, &seed) != nil {
		t.Fatal("read initial Volume manifest", err)
	}
	seed.Size = logical
	for i := 0; i < records; i++ {
		data := bytes.Repeat([]byte{byte(i % 251)}, fragment)
		seed.Seq++
		seed.Records = append(seed.Records, chunkfs.Record{Seq: seed.Seq, Block: int64(i % 128),
			Offset: int64(i / 128 * fragment), Length: fragment, SHA256: fmt.Sprintf("%x", sha256.Sum256(data))})
		if err := os.WriteFile(filepath.Join(volume, "stage", fmt.Sprintf("record-%020d.bin", seed.Seq)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := completionCrashWrite(manifest+".fixture", seed); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(manifest+".fixture", manifest); err != nil {
		t.Fatal(err)
	}
	n, err = openNamespaceWithConfig(state, ledger, block, staging, staging, logical)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	server, err := fs.Mount(mnt, &treeDir{ns: n, id: nsRoot}, &fs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Unmount(); err != nil {
			t.Error(err)
			return
		}
		server.Wait()
	}()
	fd, err := os.OpenFile(filepath.Join(mnt, "fixture.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	written := bytes.Repeat([]byte{0xfa}, fragment)
	if count, err := fd.WriteAt(written, 128*block); err != nil || count != len(written) {
		t.Fatal("kernel write at record pressure failed", count, err)
	}
	stats := ledger.Stats()
	if stats.ReservedBytes != 0 || stats.AttemptedOps != 0 {
		t.Fatal("local compaction incurred a remote transfer", stats)
	}
	for _, check := range []struct {
		offset int64
		value  byte
	}{
		{46 * fragment, byte((46 * 128) % 251)},
		{48 * fragment, 0},
		{128 * block, 0xfa},
	} {
		got := make([]byte, fragment)
		if count, err := fd.ReadAt(got, check.offset); count != len(got) || err != nil || !bytes.Equal(got, bytes.Repeat([]byte{check.value}, fragment)) {
			t.Fatal("kernel staged bytes differ", check.offset, count, err)
		}
	}
	manifestAfter, err := completionCrashManifest(n, entry.ID)
	if err != nil || len(manifestAfter.Records) != records-48+2 || manifestAfter.Pending != nil {
		t.Fatal("compaction did not leave the expected durable staging", err)
	}
	if _, err := os.Lstat(store.Root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected remote storage after local compaction", err)
	}
}
