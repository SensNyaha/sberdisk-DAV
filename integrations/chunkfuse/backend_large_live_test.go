//go:build linux

package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// Explicit live opt-in only. No source directory is recreated, no credential
// is logged, and no provider object is deleted even on failure. A failed run
// must be inspected, not restarted by deleting its one-use fixture directory.
func TestV114RealProviderLargeParallelFinal(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_LARGE_TEST") != "1" {
		t.Skip("explicit real-provider large-file test opt-in required")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("explicit bounded cloud write approval required")
	}
	const base = "/data/v114-large"
	const block int64 = 1 << 20
	const finalBytes int64 = (33 << 20) + 99
	const maxFile int64 = 48 << 20
	const transferCap int64 = 350_000_000
	const stage int64 = 2 << 20
	const totalStage int64 = 4 << 20
	root, token := os.Getenv("SBERDISK_LIVE_TEST_ROOT"), os.Getenv("SBERDISK_LIVE_TOKEN_FILE")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v114_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("unique v114 disposable scope required")
	}
	if _, err := privateFile(token); err != nil {
		t.Fatal("private token unavailable")
	}
	if finalBytes <= chunkfs.FinalDiskSpoolMaxBytes {
		t.Fatal("fixture does not exercise the production parallel stream path")
	}
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal("one-use fixture exists or cannot be reserved; no reset/retry")
	}
	state, journal, mnt := filepath.Join(base, "state"), filepath.Join(base, "sdk-journal"), filepath.Join(base, "mnt")
	for _, p := range []string{state, journal, mnt} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	cfg := liveConfig{State: state, Mountpoint: mnt, SandboxRoot: root, TokenFile: token, JournalDir: journal, Action: "mount", ApproveWrites: true, MaxFinalBytes: maxFile, BlockBytes: block, MaxTransferBytes: transferCap}
	adapter, err := newLiveStore(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	} // verified TLS, public DNS, existing exact root
	quota, err := adapter.ReadQuota(ctx)
	if err != nil || quota.AvailableBytes < 500_000_000 {
		t.Fatal("read-only quota preflight failed or insufficient headroom")
	}
	store, err := chunkfs.NewTransferBudget(adapter, state, root, transferCap, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	policy := networkPolicy{MaxRequests: 8, BytesPerSecond: 8 << 20}
	source := filepath.Join(base, "fixture.bin")
	f, err := os.OpenFile(source, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	n, copyErr := io.CopyN(io.MultiWriter(f, h), rand.Reader, finalBytes)
	if copyErr != nil || n != finalBytes {
		f.Close()
		t.Fatal("independent fixture generation failed")
	}
	if err = f.Sync(); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	expected := hex.EncodeToString(h.Sum(nil))
	receipt, err := os.OpenFile(filepath.Join(base, "receipt.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.NewEncoder(receipt).Encode(map[string]any{"version": 1, "root": root, "bytes": finalBytes, "block_bytes": block, "sha256": expected}); err != nil {
		receipt.Close()
		t.Fatal(err)
	}
	if err = receipt.Sync(); err != nil {
		receipt.Close()
		t.Fatal(err)
	}
	if err = receipt.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Sync(); err != nil {
		d.Close()
		t.Fatal(err)
	}
	d.Close()
	t.Logf("V114_PRIVATE_SOURCE_READY bytes=%d sha256=%s", finalBytes, expected)
	mounted := false
	var done chan error
	unmount := func() {
		if !mounted {
			return
		}
		if out, err := exec.Command("fusermount3", "-u", mnt).CombinedOutput(); err != nil {
			t.Fatalf("live unmount failed: %v %s", err, out)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("same FUSE process did not finish after unmount")
		}
		mounted = false
	}
	t.Cleanup(func() {
		if mounted {
			unmount()
		}
	})
	mountLive := func() {
		done = make(chan error, 1)
		go func() { done <- runMultiWithStore(mnt, state, store, block, stage, totalStage, maxFile, policy) }()
		for i := 0; i < 300; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				mounted = true
				return
			}
			select {
			case err := <-done:
				t.Fatalf("live mount terminated: %v", err)
			default:
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("mount readiness timeout; do not restart the same run")
	}
	mountLive()
	if err = os.Mkdir(filepath.Join(mnt, "LargeV114"), 0700); err != nil {
		t.Fatal(err)
	}
	dst, err := os.OpenFile(filepath.Join(mnt, "LargeV114", "payload.bin"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.Open(source)
	if err != nil {
		dst.Close()
		t.Fatal(err)
	}
	buffer := make([]byte, block)
	for at := int64(0); at < finalBytes; {
		length := block
		if finalBytes-at < length {
			length = finalBytes - at
		}
		if _, err = io.ReadFull(src, buffer[:int(length)]); err != nil {
			src.Close()
			dst.Close()
			t.Fatal(err)
		}
		if nw, e := dst.Write(buffer[:int(length)]); e != nil || nw != int(length) {
			src.Close()
			dst.Close()
			t.Fatalf("live block write failed at %d: %v", at, e)
		}
		if err = dst.Sync(); err != nil {
			src.Close()
			dst.Close()
			t.Fatalf("live fsync failed at %d; inspect preserved state: %v", at, err)
		}
		t.Logf("V114_REAL_SOURCE_BLOCK_FSYNC_PASS index=%d logical_bytes=%d", at/block, length)
		at += length
	}
	src.Close()
	if err = dst.Close(); err != nil {
		t.Fatal(err)
	}
	unmount()
	mountLive() // New namespace/cache, same durable ledger and real SDK.
	actual, err := os.Open(filepath.Join(mnt, "LargeV114", "payload.bin"))
	if err != nil {
		t.Fatal(err)
	}
	h.Reset()
	n, err = io.CopyBuffer(h, io.LimitReader(actual, finalBytes+1), make([]byte, 64<<10))
	closeErr := actual.Close()
	if err != nil || closeErr != nil || n != finalBytes || hex.EncodeToString(h.Sum(nil)) != expected {
		t.Fatal("cold FUSE whole-file SHA256 mismatch")
	}
	t.Logf("V114_REAL_33MIB_COLD_FUSE_SHA256_PASS bytes=%d", n)
	unmount()
	ns, err := openNamespaceWithConfig(state, store, block, stage, totalStage, maxFile, policy)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	dir, ok := ns.child(nsRoot, "LargeV114")
	if !ok {
		t.Fatal("fixture namespace missing")
	}
	item, ok := ns.child(dir.ID, "payload.bin")
	if !ok {
		t.Fatal("fixture file missing")
	}
	v := ns.volume(item.ID)
	if v == nil || v.StageBytes() != 0 || v.HasPending() {
		t.Fatal("source not clean before finalization")
	}
	if len(v.RemoteBlocks()) != 34 || len(v.RetiredBlocks()) != 0 {
		t.Fatal("unexpected immutable generations")
	}
	key := "final/" + v.VolumeID() + "/payload.bin"
	t.Log("V114_REAL_PARALLEL_FINAL_BEGIN")
	if err = v.Finalize(ctx, key, finalBytes, expected); err != nil {
		t.Fatalf("real parallel final failed; retained journal, no re-POST: %v", err)
	}
	final, ok := v.FinalState()
	if !ok || !final.Verified || final.Size != finalBytes {
		t.Fatal("ordinary final not independently verified")
	}
	finalStore, ok := ns.store.(chunkfs.FinalStore)
	if !ok {
		t.Fatal("final reader unavailable")
	}
	r, err := finalStore.OpenFinal(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	h.Reset()
	n, err = io.CopyBuffer(h, io.LimitReader(r, finalBytes+1), make([]byte, 64<<10))
	closeErr = r.Close()
	if err != nil || closeErr != nil || n != finalBytes || hex.EncodeToString(h.Sum(nil)) != expected {
		t.Fatal("independent ordinary final SHA256 mismatch")
	}
	seed, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer seed.Close()
	for _, at := range []int64{block - 512, 16*block + 123, finalBytes - 99} {
		length := int64(1024)
		if finalBytes-at < length {
			length = finalBytes - at
		}
		want, got := make([]byte, length), make([]byte, length)
		if _, err = seed.ReadAt(want, at); err != nil {
			t.Fatal(err)
		}
		if nr, e := finalStore.ReadFinalAt(ctx, key, got, at); e != nil || nr != len(got) || string(got) != string(want) {
			t.Fatal("ordinary final Range mismatch")
		}
	}
	st := store.Stats()
	net := ns.networkBudget.Stats()
	if st.ReservedBytes > transferCap || net.Peak > 8 || net.Peak < 2 {
		t.Fatal("expected bounded parallel finalization not observed")
	}
	t.Logf("V114_REAL_PROVIDER_33MIB_PARALLEL_FINAL_SHA256_RANGE_PASS bytes=%d reserved_bytes=%d operations=%d peak_logical_requests=%d sha256=%s", finalBytes, st.ReservedBytes, st.AttemptedOps, net.Peak, expected)
	fmt.Println("V114_REAL_PROVIDER_LARGE_ACCEPTANCE_COMPLETE_SOURCES_RETAINED")
}
