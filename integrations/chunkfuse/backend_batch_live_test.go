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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// Two independent source volumes; actual production CLI performs the batch.
// No FUSE claim in this test: source writes use the production Volume API.
// A run is one-use and preserves all sources, results and uncertain intents.
func TestV121RealConcurrentBatchFinals(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_BATCH_TEST") != "1" {
		t.Skip("explicit bounded live batch opt-in required")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("write approval required")
	}
	root, token := os.Getenv("SBERDISK_LIVE_TEST_ROOT"), os.Getenv("SBERDISK_LIVE_TOKEN_FILE")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v121_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("unique v121 scope required")
	}
	const base = "/data/v121-batch"
	const block int64 = 1 << 20
	const maxFile int64 = 48 << 20
	const capBytes int64 = 850_000_000
	if os.Mkdir(base, 0700) != nil {
		t.Fatal("one-use scope exists or unavailable; inspect, no reset")
	}
	state, journal := filepath.Join(base, "state"), filepath.Join(base, "journal")
	for _, p := range []string{state, journal} {
		if os.Mkdir(p, 0700) != nil {
			t.Fatal("private state unavailable")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	defer cancel()
	cfg := liveConfig{State: state, JournalDir: journal, TokenFile: token, SandboxRoot: root, Action: "finalize-batch", ApproveWrites: true, BlockBytes: block, MaxFinalBytes: maxFile, MaxTransferBytes: capBytes}
	adapter, err := newLiveStore(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	quotaBefore, err := adapter.ReadQuota(ctx)
	if err != nil || quotaBefore.AvailableBytes < 500_000_000 {
		t.Fatal("quota preflight")
	}
	store, err := chunkfs.NewTransferBudget(adapter, state, root, capBytes, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	policy := networkPolicy{MaxRequests: 8, BytesPerSecond: 8 << 20}
	ns, err := openNamespaceWithConfig(state, store, block, 2<<20, 4<<20, maxFile, policy)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	entries := make([]finalBatchEntry, 2)
	volumes := make([]*chunkfs.Volume, 2)
	for i, name := range []string{"alpha.bin", "beta.bin"} {
		size := int64(33<<20) + int64(99+i*4096)
		file, err := os.OpenFile(filepath.Join(base, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		n, e := io.CopyN(io.MultiWriter(file, h), rand.Reader, size)
		if e != nil || n != size || file.Sync() != nil || file.Close() != nil {
			t.Fatal("independent source generation")
		}
		entries[i] = finalBatchEntry{name, size, hex.EncodeToString(h.Sum(nil))}
		it, err := ns.create(nsRoot, name, "file")
		if err != nil {
			t.Fatal(err)
		}
		volumes[i] = ns.volume(it.ID)
	}
	manifest := filepath.Join(base, "completed-files.json")
	data, _ := json.Marshal(entries)
	if os.WriteFile(manifest, data, 0600) != nil {
		t.Fatal("private manifest")
	}
	if v116Receipt(base, "receipt.json", map[string]any{"root": root, "files": entries, "transfer_cap": capBytes, "quota_before": quotaBefore.AvailableBytes}) != nil {
		t.Fatal("exclusive fixture receipt")
	}
	var wg sync.WaitGroup
	failures := make(chan error, 2)
	for i := range entries {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			f, e := os.Open(filepath.Join(base, entries[i].File))
			if e != nil {
				failures <- e
				return
			}
			defer f.Close()
			p := make([]byte, block)
			for at := int64(0); at < entries[i].Size; at += block {
				n := block
				if entries[i].Size-at < n {
					n = entries[i].Size - at
				}
				if _, e = io.ReadFull(f, p[:n]); e != nil {
					failures <- e
					return
				}
				if nw, err := volumes[i].WriteAt(ctx, p[:n], at); err != nil || int64(nw) != n {
					failures <- fmt.Errorf("source write %d: %w", i, err)
					return
				}
				if e = volumes[i].Sync(ctx); e != nil {
					failures <- e
					return
				}
				t.Logf("V121_REAL_SOURCE_FSYNC file=%d block=%d", i, at/block)
			}
			failures <- nil
		}(i)
	}
	wg.Wait()
	close(failures)
	for e := range failures {
		if e != nil {
			t.Fatal("source failure; retained journals, no retry", e)
		}
	}
	for _, v := range volumes {
		if v.StageBytes() != 0 || v.HasPending() || len(v.RemoteBlocks()) != 34 || len(v.RetiredBlocks()) != 0 {
			t.Fatal("source state not clean")
		}
	}
	ns.close()
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	if v116Receipt(base, "batch-started.json", map[string]bool{"production_cli": true, "sources_clean": true}) != nil {
		t.Fatal("one-use batch receipt")
	}
	cli := exec.CommandContext(ctx, "/opt/sberdisk/sberdisk-v121-chunkfuse", "-backend", "sberdisk", "-multi", "-action", "finalize-batch", "-final-manifest", manifest, "-confirm-client-complete", "-approve-live-writes", "-state", state, "-sdk-journal-dir", journal, "-sandbox-root", root, "-token-file", token, "-block-bytes", "1048576", "-stage-max-bytes", "2097152", "-total-stage-max-bytes", "4194304", "-max-live-file-bytes", "50331648", "-max-live-transfer-bytes", "850000000", "-network-max-requests", "8", "-network-rate-mibps", "8")
	batchLog, err := os.OpenFile(filepath.Join(base, "batch.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer batchLog.Close()
	cli.Stdout, cli.Stderr = io.MultiWriter(os.Stdout, batchLog), io.MultiWriter(os.Stderr, batchLog)
	if err = cli.Run(); err != nil {
		t.Fatal("production batch failed; inspect same state, no re-POST", err)
	}
	if batchLog.Sync() != nil {
		t.Fatal("batch log durability")
	}
	logBytes, err := os.ReadFile(filepath.Join(base, "batch.log"))
	if err != nil || !strings.Contains(string(logBytes), "reserved_peak_bytes=50331648 ") {
		t.Fatal("simultaneous 48-MiB finalizer reservation not observed")
	}
	// Fresh read-only adapter and namespace: verify only, never construct a writer.
	cfg.Action, cfg.ReadOnly, cfg.ApproveWrites, cfg.Mountpoint = "mount", true, false, filepath.Join(base, "unused-ro-mount")
	reader, err := newLiveStore(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	audit, err := chunkfs.NewTransferBudget(reader, state, root, capBytes, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	ns2, err := openNamespaceWithConfig(state, audit, block, 2<<20, 4<<20, maxFile, policy)
	if err != nil {
		t.Fatal(err)
	}
	defer ns2.close()
	finalStore := ns2.store.(chunkfs.FinalStore)
	for _, e := range entries {
		it, ok := ns2.child(nsRoot, e.File)
		if !ok {
			t.Fatal("missing logical file")
		}
		v := ns2.volume(it.ID)
		f, ok := v.FinalState()
		if !ok || !f.Verified || f.SHA256 != e.SHA256 || len(v.RemoteBlocks()) != 34 || len(v.RetiredBlocks()) != 0 {
			t.Fatal("final or retained source mismatch")
		}
		r, err := finalStore.OpenFinal(ctx, f.Key)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		n, err := io.CopyBuffer(h, io.LimitReader(r, e.Size+1), make([]byte, 64<<10))
		ce := r.Close()
		if err != nil || ce != nil || n != e.Size || hex.EncodeToString(h.Sum(nil)) != e.SHA256 {
			t.Fatal("independent ordinary final SHA256 mismatch")
		}
		seed, err := os.Open(filepath.Join(base, e.File))
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range []int64{block - 123, 16*block + 99, e.Size - 99} {
			n := int64(512)
			if e.Size-at < n {
				n = e.Size - at
			}
			want, got := make([]byte, n), make([]byte, n)
			_, e1 := seed.ReadAt(want, at)
			nr, e2 := finalStore.ReadFinalAt(ctx, f.Key, got, at)
			if e1 != nil || e2 != nil || nr != len(want) || string(want) != string(got) {
				t.Fatal("independent range mismatch")
			}
		}
		seed.Close()
		t.Logf("V121_INDEPENDENT_FINAL_SHA256_RANGE_PASS file=%s bytes=%d", e.File, e.Size)
	}
	quotaAfter, err := reader.ReadQuota(ctx)
	if err != nil {
		t.Fatal(err)
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	if v116Receipt(base, "result.json", map[string]any{"production_batch_cli": true, "verified_finals": 2, "retained_source_blocks": 68, "file_bytes": entries[0].Size + entries[1].Size, "ledger": audit.Stats(), "quota_before": quotaBefore.AvailableBytes, "quota_after": quotaAfter.AvailableBytes, "memory_peak_bytes": string(peak), "provider_deletes": 0}) != nil {
		t.Fatal("durable result")
	}
	t.Log("V121_REAL_CONCURRENT_BATCH_FINALS_INDEPENDENT_SHA256_RANGE_PASS_SOURCES_RETAINED")
}
