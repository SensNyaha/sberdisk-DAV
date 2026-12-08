//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

func TestOwnedSourceKernelProvenance(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	ownedSourceCanary(t, scopedProgressFixture{f.n, f.q, f.budget, f.proof, f.client, completionCleanupConfig{Journal: f.journal}, filepath.Dir(f.state), f.mnt, 4096, false})
	if f.cloud.deletes != 0 || f.cloud.purges != 0 {
		t.Fatal("provenance canary deleted an object")
	}
}

func TestOwnedSourceRealKernelProvenance(t *testing.T) {
	if os.Getenv("SBERDISK_OWNED_SOURCE_CANARY") != "1" {
		t.Skip("explicit bounded real write canary")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("live write approval required")
	}
	const base = "/data/completion-gc-prepare"
	root := os.Getenv("SBERDISK_OWNED_SOURCE_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("original disposable root required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := checkGCReviewJournal(ctx, root, base+"/journal"); err != nil {
		t.Fatal("pending evidence; no replay", err)
	}
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.ProfileReachable(ctx); err != nil {
		t.Fatal("verified-TLS auth GET before writer", err)
	}
	q, err := openCompletionQueue(base + "/queue")
	if err != nil {
		t.Fatal(err)
	}
	if err = q.gcFence(ctx); err != nil {
		t.Fatal("unfinished cleanup evidence", err)
	}
	w, err := sdk.NewSandboxWriterWithJournal(c, root, base+"/journal")
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskAdapter(c, w, root, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, base+"/state", root, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	if b.Stats().ReservedBytes != 3_805_991 {
		t.Fatal("original ledger changed; do not replay this canary")
	}
	n, err := openNamespaceWithConfig(base+"/state", b, 65536, 131072, 262144, 1<<20, completionCrashPolicy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.close)
	if err = q.prepare(ctx, n, base+"/mnt"); err != nil {
		t.Fatal(err)
	}
	p, err := chunkfs.NewNetworkStore(b, n.networkBudget, 65536)
	if err != nil {
		t.Fatal(err)
	}
	ownedSourceCanary(t, scopedProgressFixture{n, q, b, p, c, completionCleanupConfig{Journal: base + "/journal"}, base, base + "/mnt", 65536, true})
}

// This tests new immutable-source provenance, not dynamic cleanup or torrent
// completion. One 4-KiB file and its padded block remain referenced; no GC runs.
func ownedSourceCanary(t *testing.T, f scopedProgressFixture) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := os.MkdirAll(f.mnt, 0700); err != nil {
		t.Fatal(err)
	}
	server, err := fs.Mount(f.mnt, &treeDir{ns: f.n, id: nsRoot}, &fs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	mounted := true
	t.Cleanup(func() {
		if mounted {
			if e := server.Unmount(); e != nil {
				t.Error(e)
			}
			server.Wait()
		}
	})
	const name = "owned-source-canary.bin"
	data := bytes.Repeat([]byte{91}, 4096)
	fd, err := os.OpenFile(filepath.Join(f.mnt, name), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal("exclusive canary creation; never replay", err)
	}
	nw, we := fd.Write(data)
	se := fd.Sync()
	ce := fd.Close()
	if nw != len(data) || errors.Join(we, se, ce) != nil {
		t.Fatal("kernel write/fsync; retain pending evidence", errors.Join(we, se, ce))
	}
	v, _, err := f.n.completionVolume(name)
	if err != nil {
		t.Fatal(err)
	}
	r, err := v.InspectReferences()
	if err != nil || r.Pending != nil || r.DirtyBytes != 0 || r.Final != nil || len(r.References) != 1 {
		t.Fatal("expected one clean retained source", err)
	}
	ref := r.References[0]
	id, err := f.proof.InspectObject(ctx, ref.Key)
	if err != nil || id.ID <= 0 || id.Size != f.block {
		t.Fatal("independent source identity", err)
	}
	origin, err := sdk.ReadSandboxOwnedUpload(f.n.scope, f.cfg.Journal, f.n.scope+"/"+ref.Key, id.ID)
	if err != nil || origin.FileID != id.ID || origin.FileBytes != f.block || origin.SourceSHA256 != ref.SHA256 {
		t.Fatal("owned receipt does not bind source", err)
	}
	got, err := f.proof.Get(ctx, ref.Key)
	h := sha256.Sum256(got)
	want := make([]byte, f.block)
	copy(want, data)
	if err != nil || !bytes.Equal(got, want) || hex.EncodeToString(h[:]) != origin.SourceSHA256 {
		t.Fatal("independent whole source SHA/bytes", err)
	}
	if f.live {
		legacy, _, e := f.n.completionVolume("during-gc.bin")
		if e != nil {
			t.Fatal(e)
		}
		lr, e := legacy.InspectReferences()
		if e != nil || len(lr.References) != 1 {
			t.Fatal("legacy source changed", e)
		}
		li, e := f.proof.InspectObject(ctx, lr.References[0].Key)
		if e != nil {
			t.Fatal(e)
		}
		_, e = sdk.ReadSandboxOwnedUpload(f.n.scope, f.cfg.Journal, f.n.scope+"/"+lr.References[0].Key, li.ID)
		if !errors.Is(e, os.ErrNotExist) {
			t.Fatal("legacy source silently adopted", e)
		}
	}
	if err = checkGCReviewJournal(ctx, f.n.scope, f.cfg.Journal); err != nil {
		t.Fatal(err)
	}
	if err = server.Unmount(); err != nil {
		t.Fatal(err)
	}
	server.Wait()
	mounted = false
	f.n.close()
	if err = f.budget.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopen with a fresh nil-writer adapter and the SAME persisted ledger.
	a, err := chunkfs.NewSberDiskAdapter(f.client, nil, f.n.scope, f.block, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, f.n.dir, f.n.scope, 5_000_000, f.block, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	cold, err := openNamespaceForReview(f.n.dir, b, f.block, 131072, 262144, 1<<20, true, completionCrashPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer cold.close()
	if err = f.q.prepare(ctx, cold, f.mnt); err != nil {
		t.Fatal(err)
	}
	again, err := sdk.ReadSandboxOwnedUpload(cold.scope, f.cfg.Journal, cold.scope+"/"+ref.Key, id.ID)
	if err != nil || again != origin {
		t.Fatal("restart provenance changed", err)
	}
	ro, err := fs.Mount(f.mnt, &treeDir{ns: cold, id: nsRoot}, &fs.Options{MountOptions: fuse.MountOptions{Options: []string{"ro"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if e := ro.Unmount(); e != nil {
			t.Error(e)
		}
		ro.Wait()
	}()
	p, err := os.ReadFile(filepath.Join(f.mnt, name))
	if err != nil || !bytes.Equal(p, data) {
		t.Fatal("nil-writer cold kernel bytes", err)
	}
	x, e := os.OpenFile(filepath.Join(f.mnt, name), os.O_WRONLY, 0)
	if x != nil {
		x.Close()
	}
	if !errors.Is(e, syscall.EROFS) {
		t.Fatal("cold mount must be kernel RO", e)
	}
	if f.live {
		if err = completionCrashWrite(filepath.Join(f.base, "owned-source-canary-result.json"), map[string]any{"source_id": id.ID, "source_key": ref.Key, "source_bytes": id.Size, "source_sha256": ref.SHA256, "receipt": origin, "file_bytes": len(data), "legacy_source_not_adopted": true, "cold_writer": false, "kernel_ro": true, "ledger_after": b.Stats().ReservedBytes, "delete": false, "purge": false}); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("OWNED_SOURCE_KERNEL_PROVENANCE_PASS file_bytes=4096 source_bytes=%d cold_writer=false source_retained=true ledger=%d", f.block, b.Stats().ReservedBytes)
}
