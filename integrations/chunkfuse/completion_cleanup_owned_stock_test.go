//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

func TestCompletionCleanupOwnedStockFutureJob(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := ownedConsumerConfig(t, f)
	cfg.Policy.Owned.MaxJobs = 1
	cfg.Policy.Owned.MaxSourceObjects = 1
	cfg.Policy.Owned.MaxSourceBytes = 4096
	cfg = rehashOwnedConfig(t, cfg)
	ownedStockFutureJob(t, scopedProgressFixture{f.n, f.q, f.budget, f.proof, f.client, cfg, filepath.Dir(f.state), f.mnt, 4096, false}, nil)
	if f.cloud.deletes != 1 || f.cloud.purges != 0 {
		t.Fatal("future job cleanup expanded scope")
	}
}

func TestCompletionCleanupOwnedRealStockFutureJob(t *testing.T) {
	if os.Getenv("SBERDISK_OWNED_CLEANUP_STOCK") != "1" {
		t.Skip("explicit bounded dynamic source-GC live acceptance")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_CLEANUP") != "1" || os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("live write/cleanup authority required")
	}
	p, e := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if e != nil || !p.owned() {
		t.Fatal("bounded owned policy required", e)
	}
	const base = "/data/completion-gc-prepare"
	if p.Owned.State != base+"/state" || p.Owned.Queue != base+"/queue" || p.Owned.MaxJobs != 1 || p.Owned.MaxSourceObjects != 1 || p.Owned.MaxSourceBytes != 65536 {
		t.Fatal("one-source disposable acceptance cap required")
	}
	old, e := readCleanupPolicy(os.Getenv("SBERDISK_OWNED_PRESERVE_POLICY"), os.Getenv("SBERDISK_OWNED_PRESERVE_POLICY_SHA256"))
	if e != nil || !old.scoped() || old.owned() || len(old.Plans) != 2 || old.binding().Scope != p.Owned.Scope {
		t.Fatal("original retained-final review required", e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if e = checkGCReviewJournal(ctx, p.Owned.Scope, base+"/journal"); e != nil {
		t.Fatal("pending evidence; inspect without replay", e)
	}
	c, e := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	if e = c.ProfileReachable(ctx); e != nil {
		t.Fatal("verified-TLS auth GET before writer", e)
	}
	q, e := openCompletionQueue(p.Owned.Queue)
	if e != nil {
		t.Fatal(e)
	}
	if e = q.gcFence(ctx); e != nil {
		t.Fatal(e)
	}
	w, e := sdk.NewSandboxWriterWithJournal(c, p.Owned.Scope, base+"/journal")
	if e != nil {
		t.Fatal(e)
	}
	a, e := chunkfs.NewSberDiskAdapter(c, w, p.Owned.Scope, 65536, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	b, e := chunkfs.NewTransferBudget(a, p.Owned.State, p.Owned.Scope, 5_000_000, 65536, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = b.Close() })
	if b.Stats().ReservedBytes != 4_068_135 {
		t.Fatal("original ledger changed; never replay acceptance")
	}
	n, e := openNamespaceWithConfig(p.Owned.State, b, 65536, 131072, 262144, 1<<20, completionCrashPolicy())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(n.close)
	if e = q.prepare(ctx, n, base+"/mnt"); e != nil {
		t.Fatal(e)
	}
	proof, e := chunkfs.NewNetworkStore(b, n.networkBudget, 65536)
	if e != nil {
		t.Fatal(e)
	}
	cfg := completionCleanupConfig{Policy: p, SHA256: os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"), Journal: base + "/journal"}
	ownedStockFutureJob(t, scopedProgressFixture{n, q, b, proof, c, cfg, base, base + "/mnt", 65536, true}, old.Plans)
}

func startOwnedStock(t *testing.T, ctx context.Context, f scopedProgressFixture, cli, name string, data []byte) (*fairnessClient, string, completionTorrent) {
	t.Helper()
	return startOwnedStockAtPort(t, ctx, f, cli, name, data, "53558")
}

func startOwnedStockAtPort(t *testing.T, ctx context.Context, f scopedProgressFixture, cli, name string, data []byte, port string) (*fairnessClient, string, completionTorrent) {
	t.Helper()
	work := filepath.Join(f.base, "owned-cleanup-stock")
	if e := os.Mkdir(work, 0700); e != nil {
		t.Fatal("one-use stock work directory exists", e)
	}
	seed := filepath.Join(work, "seed")
	if e := os.Mkdir(seed, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(seed, name), data, 0600); e != nil {
		t.Fatal(e)
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/announce" {
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
			return
		}
		http.FileServer(http.Dir(seed)).ServeHTTP(w, r)
	}))
	t.Cleanup(web.Close)
	torrent := filepath.Join(work, "source.torrent")
	if _, e := exec.CommandContext(ctx, "transmission-create", "-p", "-s", "16", "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(seed, name)).CombinedOutput(); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(torrent, 0600); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(torrent)
	if e != nil {
		t.Fatal(e)
	}
	meta, e := parseCompletionTorrent(raw)
	if e != nil {
		t.Fatal(e)
	}
	if e = exec.CommandContext(ctx, cli, "-action", "register-completion", "-completion-queue", f.q.dir, "-completion-torrent", torrent).Run(); e != nil {
		t.Fatal("actual new producer registration", e)
	}
	clientDir := filepath.Join(work, "client")
	if e = os.Mkdir(clientDir, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(clientDir, "settings.json"), []byte(`{"dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"cache-size-mb":0}`), 0600); e != nil {
		t.Fatal(e)
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	hook, hookDone := filepath.Join(work, "hook.sh"), filepath.Join(work, "hook.done")
	script := "#!/bin/sh\nset -eu\n" + quote(cli) + " -action enqueue-completion -completion-queue " + quote(f.q.dir) + "\n: > " + quote(hookDone) + "\n"
	if e = os.WriteFile(hook, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	proc := exec.CommandContext(ctx, "transmission-cli", "-M", "-g", clientDir, "-w", f.mnt, "-p", port, "-f", hook, torrent)
	proc.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "http_proxy=", "https_proxy=", "all_proxy=", "NO_PROXY=127.0.0.1,localhost")
	log, e := os.OpenFile(filepath.Join(work, "stock.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	proc.Stdout, proc.Stderr = log, log
	if e = proc.Start(); e != nil {
		log.Close()
		t.Fatal(e)
	}
	c := &fairnessClient{proc: proc, done: make(chan struct{}), log: log}
	go func() { _ = proc.Wait(); close(c.done) }()
	return c, hookDone, meta
}

func ownedStockFutureJob(t *testing.T, f scopedProgressFixture, preserve []completionGCPlan) {
	ownedStockFutureLifecycle(t, f, preserve, nil)
}

func ownedStockFutureLifecycle(t *testing.T, f scopedProgressFixture, preserve []completionGCPlan, purgeCfg *completionOwnerPurgeConfig) {
	t.Helper()
	for _, bin := range []string{"transmission-cli", "transmission-create", "fusermount3"} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skip("stock/FUSE unavailable")
		}
	}
	if _, e := os.Stat("/dev/fuse"); e != nil {
		t.Skip("kernel FUSE unavailable")
	}
	cli := currentCompletionCLI(t, f.live)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	preservedSources := map[string]completionGCObject{}
	if f.live {
		for _, name := range []string{"during-gc.bin", "owned-source-canary.bin"} {
			v, _, e := f.n.completionVolume(name)
			if e != nil {
				t.Fatal(e)
			}
			r, e := v.InspectReferences()
			if e != nil || len(r.References) != 1 {
				t.Fatal("original source snapshot", e)
			}
			ref := r.References[0]
			id, e := f.proof.InspectObject(ctx, ref.Key)
			if e != nil || id.ID <= 0 || id.Size != f.block {
				t.Fatal("original source identity", e)
			}
			preservedSources[name] = completionGCObject{Key: ref.Key, SHA256: ref.SHA256, Identity: id}
			if r.Final != nil {
				id, e := f.proof.InspectObject(ctx, r.Final.Key)
				if e != nil || id.ID <= 0 || id.Size != r.Final.Size {
					t.Fatal(e)
				}
				d := sha256.Sum256([]byte(f.n.scope + "\x00" + r.Final.Key))
				preserve = append(preserve, completionGCPlan{Files: []completionGCFile{{File: name, Final: completionGCObject{Key: r.Final.Key, PathDigest: hex.EncodeToString(d[:]), SHA256: r.Final.SHA256, Identity: id}}}})
			}
		}
	}
	w := &completionCleanupWorker{cfg: f.cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.prepareOwned(ctx, f.n, f.q); e != nil {
		t.Fatal(e)
	}
	// Policy is already persisted while this future torrent hash/ID is unknown.
	if len(ownedLedger(t, f.q).Admissions) != 0 {
		t.Fatal("new one-use policy already spent")
	}
	if e := os.MkdirAll(f.mnt, 0700); e != nil {
		t.Fatal(e)
	}
	server, e := fs.Mount(f.mnt, &treeDir{ns: f.n, id: nsRoot}, &fs.Options{})
	if e != nil {
		t.Fatal(e)
	}
	mounted := true
	f.q.cleanup = w
	var pw *completionOwnerPurgeWorker
	if purgeCfg != nil {
		pw = &completionOwnerPurgeWorker{cfg: *purgeCfg, proof: f.proof, done: map[string]bool{}}
		if e := pw.prepare(ctx, f.n, f.q); e != nil {
			t.Fatal(e)
		}
		f.q.ownerPurge = pw
	}
	done := make(chan struct{})
	go func() { defer close(done); f.q.run(ctx, f.n) }()
	var stock *fairnessClient
	t.Cleanup(func() {
		cancel()
		if stock != nil {
			stock.stop(t)
		}
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Error("same owner terminal unconfirmed")
		}
		if mounted {
			if e := server.Unmount(); e != nil {
				t.Error(e)
			}
			server.Wait()
		}
	})
	const name = "dynamic-owned.bin"
	data := bytes.Repeat([]byte{107}, 4096)
	var hook string
	var meta completionTorrent
	stock, hook, meta = startOwnedStock(t, ctx, f, cli, name, data)
	for {
		if w.stopped.Load() || pw != nil && pw.stopped.Load() {
			t.Fatal("same worker stopped; retain evidence")
		}
		if _, e := os.Stat(hook); e == nil && w.completed.Load() == 1 && (pw == nil || pw.completed.Load() == 1) {
			break
		}
		select {
		case <-done:
			t.Fatal("same owner ended")
		case <-stock.done:
			t.Fatal("same stock client ended before completion")
		case <-ctx.Done():
			t.Fatal("same owner deadline; no replacement")
		case <-time.After(50 * time.Millisecond):
		}
	}
	l := ownedLedger(t, f.q)
	if len(l.Admissions) != 1 || l.Admissions[0].Plan.InfoHash != meta.InfoHash || l.Admissions[0].Plan.SourceObjects != 1 || l.Admissions[0].Plan.SourceBytes != f.block {
		t.Fatal("wrong dynamic exact admission")
	}
	var tx completionGCTx
	if e = f.q.locked(ctx, func() error {
		all, e := f.q.gcReceiptsLocked()
		if e != nil {
			return e
		}
		for _, x := range all {
			if x.Plan.InfoHash == meta.InfoHash {
				tx = x
			}
		}
		return nil
	}); e != nil || tx.Phase != "complete" || tx.OwnedPolicySHA256 != f.cfg.SHA256 || len(tx.Attempts) != 1 {
		t.Fatal("dynamic transaction incomplete", e)
	}
	if e = checkGCReviewJournal(ctx, f.n.scope, f.cfg.Journal); e != nil {
		t.Fatal(e)
	}
	if e = f.q.gcFence(ctx); e != nil {
		t.Fatal(e)
	}
	stock.stop(t)
	cancel()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("same owner terminal unconfirmed")
	}
	if e = server.Unmount(); e != nil {
		t.Fatal(e)
	}
	server.Wait()
	mounted = false
	f.n.close()
	if e = f.budget.Close(); e != nil {
		t.Fatal(e)
	}
	// Reopen without a writer: fresh provider final/owned-trash proof and cold
	// kernel reads. Original finals and unrelated source-backed files survive.
	coldCtx, coldCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer coldCancel()
	a, e := chunkfs.NewSberDiskAdapter(f.client, nil, f.n.scope, f.block, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	b, e := chunkfs.NewTransferBudget(a, f.n.dir, f.n.scope, 5_000_000, f.block, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	cold, e := openNamespaceForReview(f.n.dir, b, f.block, 131072, 262144, 1<<20, true, completionCrashPolicy())
	if e != nil {
		t.Fatal(e)
	}
	defer cold.close()
	if e = f.q.prepare(coldCtx, cold, f.mnt); e != nil {
		t.Fatal(e)
	}
	proof, e := chunkfs.NewNetworkStore(b, cold.networkBudget, f.block)
	if e != nil {
		t.Fatal(e)
	}
	if e = verifyGCExecutionObjects(coldCtx, cold, &tx, proof, false); e != nil {
		t.Fatal("fresh new final ID/SHA", e)
	}
	for _, file := range tx.Plan.Files {
		for _, s := range file.Sources {
			if pw != nil {
				obs, e := proof.InspectOwnedPurge(coldCtx, s.Key, s.Identity, f.cfg.Journal)
				if e != nil || !obs.ExpectedAbsent || !obs.CompletionRecorded || obs.PendingRecorded {
					t.Fatal("automatic source purge proof", e)
				}
			} else {
				removed, e := proof.InspectChunkRemoval(coldCtx, s.Key, s.Identity, f.cfg.Journal)
				if e != nil || !removed {
					t.Fatal("exact new source not in owned Trash", e)
				}
			}
		}
	}
	expected := map[string]string{}
	h := sha256.Sum256(data)
	expected[name] = hex.EncodeToString(h[:])
	for _, p := range preserve {
		for _, f := range p.Files {
			id, e := proof.InspectObject(coldCtx, f.Final.Key)
			if e != nil || id != f.Final.Identity {
				t.Fatal("original final ID before cold read", e)
			}
			expected[f.File] = f.Final.SHA256
		}
	}
	if f.live {
		for file, value := range map[string]byte{"during-gc.bin": 73, "owned-source-canary.bin": 91} {
			v, _, e := cold.completionVolume(file)
			if e != nil {
				t.Fatal(e)
			}
			r, e := v.InspectReferences()
			if e != nil || len(r.References) != 1 {
				t.Fatal("unrelated source removed", e)
			}
			h := sha256.Sum256(bytes.Repeat([]byte{value}, 4096))
			expected[file] = hex.EncodeToString(h[:])
		}
	}
	for name, original := range preservedSources {
		v, _, e := cold.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 || r.References[0].Key != original.Key || r.References[0].SHA256 != original.SHA256 {
			t.Fatal("original source reference changed", e)
		}
		id, e := proof.InspectObject(coldCtx, original.Key)
		if e != nil || id != original.Identity {
			t.Fatal("original source ID changed", e)
		}
		if name == "during-gc.bin" {
			p, e := proof.Get(coldCtx, original.Key)
			h := sha256.Sum256(p)
			if e != nil || hex.EncodeToString(h[:]) != original.SHA256 {
				t.Fatal("unrelated legacy source whole SHA", e)
			}
		}
		// The canary has no final: its cold kernel read below fetches and
		// validates the entire immutable source block against this manifest.

	}
	ro, e := fs.Mount(f.mnt, &treeDir{ns: cold, id: nsRoot}, &fs.Options{MountOptions: fuse.MountOptions{Options: []string{"ro"}}})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := ro.Unmount(); e != nil {
			t.Error(e)
		}
		ro.Wait()
	}()
	for file, want := range expected {
		p, e := os.ReadFile(filepath.Join(f.mnt, file))
		h := sha256.Sum256(p)
		if e != nil || hex.EncodeToString(h[:]) != want {
			t.Fatal("cold kernel whole SHA", e)
		}
		fd, e := os.OpenFile(filepath.Join(f.mnt, file), os.O_WRONLY, 0)
		if fd != nil {
			fd.Close()
		}
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("cold mount not RO", e)
		}
	}
	for _, p := range preserve {
		for _, f := range p.Files {
			id, e := proof.InspectObject(coldCtx, f.Final.Key)
			if e != nil || id != f.Final.Identity {
				t.Fatal("original final ID after cold whole SHA read", e)
			}
		}
	}
	if f.live {
		if e = completionCrashWrite(filepath.Join(f.base, "owned-cleanup-stock-result.json"), map[string]any{"policy_sha256": f.cfg.SHA256, "future_info_hash": meta.InfoHash, "source": tx.Plan.Files[0].Sources[0], "final": tx.Plan.Files[0].Final, "tx_phase": tx.Phase, "confirmed_attempts": len(tx.Attempts), "original_final_id_sha_matches": true, "unrelated_sources_retained": 2, "cold_files": len(expected), "cold_writer": false, "purge": pw != nil, "ledger_after": b.Stats().ReservedBytes}); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("OWNED_DYNAMIC_STOCK_FINAL_GC_COLD_PASS source_objects=1 source_bytes=%d cold_files=%d ledger=%d purge=%t", f.block, len(expected), b.Stats().ReservedBytes, pw != nil)
}
