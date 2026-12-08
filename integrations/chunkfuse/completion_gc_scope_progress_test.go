//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

// Test-only scheduling barrier, not an HTTP fault injector. It pauses exactly
// one fresh tx after owner admission/local proof/ioMu release, before the
// independent execution proof and any source POST. Normal TLS is unchanged.
type scopedAdmissionProof struct {
	*chunkfs.NetworkStore
	q       *completionQueue
	held    chan completionGCTx
	release chan struct{}
	once    sync.Once
	passed  atomic.Bool
}

func (p *scopedAdmissionProof) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	if !p.passed.Load() {
		var active *completionGCTx
		err := p.q.locked(ctx, func() error {
			txs, e := p.q.gcReceiptsLocked()
			if e != nil {
				return e
			}
			for _, tx := range txs {
				if tx.Scoped != nil && tx.Phase == "prepared" && len(tx.Attempts) == 0 {
					copy := tx
					active = &copy
					break
				}
			}
			return nil
		})
		if err != nil {
			return chunkfs.ObjectIdentity{}, err
		}
		paused := false
		if active != nil {
			p.once.Do(func() { paused = true; p.held <- *active })
		}
		if paused {
			select {
			case <-ctx.Done():
				return chunkfs.ObjectIdentity{}, ctx.Err()
			case <-p.release:
			}
			p.passed.Store(true)
		}
	}
	return p.NetworkStore.InspectObject(ctx, key)
}

type scopedProgressFixture struct {
	n         *namespace
	q         *completionQueue
	budget    *chunkfs.TransferBudget
	proof     *chunkfs.NetworkStore
	client    *sdk.Client
	cfg       completionCleanupConfig
	base, mnt string
	block     int64
	live      bool
}

func TestCompletionGCScopedReadOnlyPreflight(t *testing.T) {
	if os.Getenv("SBERDISK_SCOPED_READONLY_PREFLIGHT") != "1" {
		t.Skip("explicit GET-only auth/exact-ID review")
	}
	p, err := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if err != nil || !p.scoped() || len(p.Plans) != 2 {
		t.Fatal("exact scoped policy required", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	if err = client.ProfileReachable(ctx); err != nil {
		t.Fatal("verified-TLS auth GET failed", err)
	}
	objects := 0
	for _, plan := range p.Plans {
		for _, file := range plan.Files {
			all := append([]completionGCObject{file.Final}, file.Sources...)
			for _, object := range all {
				e, err := client.Find(ctx, plan.Scope+"/"+object.Key)
				if err != nil || e.ID != object.Identity.ID || e.Bytes != object.Identity.Size || e.IsFolder {
					t.Fatal("exact reviewed object identity changed; no mutation", err)
				}
				objects++
			}
		}
	}
	if objects != 7 {
		t.Fatal("bounded original seven-object review required")
	}
	t.Log("SCOPED_AUTH_EXACT_IDS_GET_ONLY_PASS objects=7 payload_bytes=0 writer=false")
}

func TestCompletionGCScopedStockProgressAfterAdmission(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	scopedStockProgress(t, scopedProgressFixture{f.n, f.q, f.budget, f.proof, f.client, scopedConsumerConfig(t, f), filepath.Dir(f.state), f.mnt, 4096, false})
	if f.cloud.deletes != 5 || f.cloud.purges != 0 {
		t.Fatal("stock progress changed exact cleanup scope")
	}
}

func TestCompletionGCScopedAdmittedProofCancellationKeepsEvidence(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	p := &scopedAdmissionProof{NetworkStore: f.proof, q: f.q, held: make(chan completionGCTx, 1), release: make(chan struct{})}
	w := &completionCleanupWorker{cfg: scopedConsumerConfig(t, f), proof: p, done: map[string]bool{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- w.ready(ctx, f.n, f.q) }()
	select {
	case <-p.held:
	case e := <-done:
		t.Fatal("worker ended before admission", e)
	case <-time.After(5 * time.Second):
		t.Fatal("admitted barrier not reached")
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal("cancel cause lost", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("same admitted worker terminal unconfirmed")
	}
	tx := singleScopedTx(t, f.q)
	if len(tx.Attempts) != 0 || !w.stopped.Load() || f.n.poison || f.cloud.deletes != 0 || p.passed.Load() {
		t.Fatal("cancellation lost evidence or launched a source POST")
	}
	if _, e := f.n.create(nsRoot, "after-cancel.bin", "file"); e != nil {
		t.Fatal("scoped cancellation froze unrelated writes", e)
	}
}

func TestCompletionGCScopedRealStockProgressAfterAdmission(t *testing.T) {
	if os.Getenv("SBERDISK_SCOPED_STOCK_PROGRESS") != "1" {
		t.Skip("separate exact-ID live scoped-cleanup acceptance")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_CLEANUP") != "1" || os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("explicit scoped cleanup/write approvals required")
	}
	file, hash := os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256")
	p, err := readCleanupPolicy(file, hash)
	if err != nil || !p.scoped() || len(p.Plans) != 2 {
		t.Fatal("exact scoped policy required", err)
	}
	first := p.Plans[0]
	const base = "/data/completion-gc-prepare"
	if first.State != base+"/state" || first.Queue != base+"/queue" || !regexp.MustCompile(`^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`).MatchString(first.Scope) {
		t.Fatal("original disposable fixture required")
	}
	objects, sourceBytes, finals := 0, int64(0), 0
	for _, plan := range p.Plans {
		objects += plan.SourceObjects
		sourceBytes += plan.SourceBytes
		finals += len(plan.Files)
	}
	if objects != 4 || sourceBytes != 262144 || finals != 3 {
		t.Fatal("reviewed source/final limits changed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err = checkGCReviewJournal(ctx, first.Scope, base+"/journal"); err != nil {
		t.Fatal("pending SDK evidence; inspect without retry", err)
	}
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	if err = client.ProfileReachable(ctx); err != nil {
		t.Fatal("verified-TLS auth preflight failed before writer", err)
	}
	q, err := openCompletionQueue(first.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.gcFence(ctx); err != nil {
		t.Fatal("unfinished evidence; no second owner/replay", err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, first.Scope, base+"/journal")
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskAdapter(client, writer, first.Scope, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, first.State, first.Scope, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	n, err := openNamespaceWithConfig(first.State, b, 65536, 131072, 262144, 1<<20, completionCrashPolicy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.close)
	if err = q.prepare(ctx, n, base+"/mnt"); err != nil {
		t.Fatal(err)
	}
	proof, err := chunkfs.NewNetworkStore(b, n.networkBudget, 65536)
	if err != nil {
		t.Fatal(err)
	}
	scopedStockProgress(t, scopedProgressFixture{n, q, b, proof, client, completionCleanupConfig{Policy: p, SHA256: hash, Journal: base + "/journal"}, base, base + "/mnt", 65536, true})
}

func scopedStockProgress(t *testing.T, f scopedProgressFixture) {
	t.Helper()
	for _, bin := range []string{"transmission-cli", "transmission-create", "fusermount3"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("stock/FUSE dependency unavailable")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	cli := currentCompletionCLI(t, f.live)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := os.MkdirAll(f.mnt, 0700); err != nil {
		t.Fatal(err)
	}
	server, err := fs.Mount(f.mnt, &treeDir{ns: f.n, id: nsRoot}, &fs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	mounted := true
	p := &scopedAdmissionProof{NetworkStore: f.proof, q: f.q, held: make(chan completionGCTx, 1), release: make(chan struct{})}
	worker := &completionCleanupWorker{cfg: f.cfg, proof: p, done: map[string]bool{}}
	f.q.cleanup = worker
	done := make(chan struct{})
	go func() { defer close(done); f.q.run(ctx, f.n) }()
	var release sync.Once
	var stock *fairnessClient
	fds := map[string]*os.File{}
	t.Cleanup(func() {
		cancel() // cancel before releasing: a failed test must not launch new POSTs
		release.Do(func() { close(p.release) })
		if stock != nil {
			stock.stop(t)
		}
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Error("same owner worker terminal unconfirmed")
		}
		for _, fd := range fds {
			_ = fd.Close()
		}
		if mounted {
			if e := server.Unmount(); e != nil {
				t.Error(e)
			}
			server.Wait()
		}
	})
	wait := func(label string, predicate func() bool) {
		for !predicate() {
			if worker.stopped.Load() {
				t.Fatal(label + ": same cleanup worker stopped; retain evidence")
			}
			select {
			case <-done:
				t.Fatal(label + ": same owner ended")
			case <-ctx.Done():
				t.Fatal(label + ": deadline; no replacement")
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	var admitted completionGCTx
	wait("admitted proof barrier", func() bool {
		select {
		case admitted = <-p.held:
			return true
		default:
			return false
		}
	})
	if admitted.Version != 2 || admitted.Scoped == nil || len(admitted.Attempts) != 0 {
		t.Fatal("proof barrier was not a fresh scoped admission")
	}
	if !f.n.ioMu.TryLock() {
		t.Fatal("admitted cleanup retained global write admission")
	}
	f.n.ioMu.Unlock()
	for _, plan := range f.cfg.Policy.Plans {
		for _, file := range plan.Files {
			fd, e := os.Open(filepath.Join(f.mnt, file.File))
			if e != nil {
				t.Fatal(e)
			}
			fds[file.File] = fd
		}
	}
	ledgerBefore := f.budget.Stats().ReservedBytes
	const name = "during-gc.bin"
	data := bytes.Repeat([]byte{73}, 4096)
	work := filepath.Join(f.base, "scoped-progress")
	if err = os.Mkdir(work, 0700); err != nil {
		t.Fatal("one-use progress fixture exists; inspect without replay", err)
	}
	seed := filepath.Join(work, "seed")
	if err = os.Mkdir(seed, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(seed, name), data, 0600); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/announce" {
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
			return
		}
		http.FileServer(http.Dir(seed)).ServeHTTP(w, r)
	}))
	defer web.Close()
	torrent := filepath.Join(work, "source.torrent")
	if _, err = exec.CommandContext(ctx, "transmission-create", "-p", "-s", "16", "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(seed, name)).CombinedOutput(); err != nil {
		t.Fatal("stock metainfo creation", err)
	}
	if err = os.Chmod(torrent, 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(torrent)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err = exec.CommandContext(ctx, cli, "-action", "register-completion", "-completion-queue", f.q.dir, "-completion-torrent", torrent).Run(); err != nil {
		t.Fatal("actual producer refused disjoint registration during admitted GC", err)
	}
	cfg := filepath.Join(work, "client")
	if err = os.Mkdir(cfg, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(`{"dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"cache-size-mb":0}`), 0600); err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	hook, hookDone := filepath.Join(work, "hook.sh"), filepath.Join(work, "hook.done")
	script := "#!/bin/sh\nset -eu\n" + quote(cli) + " -action enqueue-completion -completion-queue " + quote(f.q.dir) + "\n: > " + quote(hookDone) + "\n"
	if err = os.WriteFile(hook, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	proc := exec.CommandContext(ctx, "transmission-cli", "-M", "-g", cfg, "-w", f.mnt, "-p", "53557", "-f", hook, torrent)
	proc.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "http_proxy=", "https_proxy=", "all_proxy=", "NO_PROXY=127.0.0.1,localhost")
	output, err := os.OpenFile(filepath.Join(work, "stock.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	proc.Stdout, proc.Stderr = output, output
	if err = proc.Start(); err != nil {
		_ = output.Close()
		t.Fatal(err)
	}
	stock = &fairnessClient{proc: proc, done: make(chan struct{}), log: output}
	go func() { _ = proc.Wait(); close(stock.done) }()
	wait("stock download/callback before releasing GC", func() bool {
		if _, e := os.Stat(hookDone); e != nil {
			select {
			case <-stock.done:
				t.Fatal("same stock client ended before callback")
			default:
			}
			return false
		}
		var j completionJob
		e := f.q.locked(ctx, func() error { var e error; j, e = f.q.readJob(meta.InfoHash); return e })
		return e == nil && j.State == "pending"
	})
	fd, err := os.OpenFile(filepath.Join(f.mnt, name), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = fd.Sync(); err != nil {
		t.Fatal("stock destination fsync while GC admitted", err)
	}
	got := make([]byte, len(data))
	_, err = fd.ReadAt(got, 0)
	_ = fd.Close()
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("stock destination cloud read before GC release", err)
	}
	if !p.passed.Load() {
		tx := singleScopedTx(t, f.q)
		if tx.PlanSHA256 != admitted.PlanSHA256 || len(tx.Attempts) != 0 {
			t.Fatal("source POST advanced before progress barrier")
		}
	} else {
		t.Fatal("proof barrier released before stock completion")
	}
	t.Log("SCOPED_STOCK_DOWNLOAD_FSYNC_READ_CALLBACK_BEFORE_GC_RELEASE_PASS")
	release.Do(func() { close(p.release) })
	wait("automatic scoped GC and new final", func() bool {
		if worker.completed.Load() != int32(len(f.cfg.Policy.Plans)) {
			return false
		}
		return f.q.locked(ctx, func() error {
			j, e := f.q.readJob(meta.InfoHash)
			if e != nil || j.State != "complete" {
				return errNSBusy
			}
			want, e := f.q.cleanupEventLocked(j)
			if e != nil {
				return e
			}
			event, e := readCleanupEvent(filepath.Join(f.q.dir, cleanupEventName(meta.InfoHash)))
			if e != nil || event != want {
				return errNSBusy
			}
			return nil
		}) == nil
	})
	for _, plan := range f.cfg.Policy.Plans {
		for _, file := range plan.Files {
			b := make([]byte, file.Final.Identity.Size)
			nr, e := fds[file.File].ReadAt(b, 0)
			h := sha256.Sum256(b)
			if e != nil || int64(nr) != file.Final.Identity.Size || hex.EncodeToString(h[:]) != file.Final.SHA256 {
				t.Fatal("old open descriptor changed after GC", e)
			}
			v, _, e := f.n.completionVolume(file.File)
			if e != nil {
				t.Fatal(e)
			}
			r, e := v.InspectReferences()
			if e != nil || r.Final == nil || !r.Final.GCDone || len(r.References) != 0 {
				t.Fatal("approved source refs not retired", e)
			}
		}
	}
	v, _, err := f.n.completionVolume(name)
	if err != nil {
		t.Fatal(err)
	}
	newReview, err := v.InspectReferences()
	if err != nil || newReview.Final == nil || !newReview.Final.Verified || newReview.Final.GCDone || len(newReview.References) != 1 {
		t.Fatal("new unapproved source was removed", err)
	}
	stock.stop(t)
	cancel()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("same worker terminal unconfirmed")
	}
	for name, fd := range fds {
		_ = fd.Close()
		delete(fds, name)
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
	// Fresh nil-writer adapter/ledger owner; no cache or old namespace survives.
	coldCtx, coldCancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer coldCancel()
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
	if err = f.q.prepare(coldCtx, cold, f.mnt); err != nil {
		t.Fatal(err)
	}
	proof, err := chunkfs.NewNetworkStore(b, cold.networkBudget, f.block)
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range f.cfg.Policy.Plans {
		if err = verifyGCExecutionObjects(coldCtx, cold, &completionGCTx{Plan: plan}, proof, false); err != nil {
			t.Fatal("independent final-ID/SHA proof", err)
		}
		for _, file := range plan.Files {
			for _, s := range file.Sources {
				removed, e := proof.InspectChunkRemoval(coldCtx, s.Key, s.Identity, f.cfg.Journal)
				if e != nil || !removed {
					t.Fatal("original owned source not proven in Trash", e)
				}
			}
		}
	}
	newSHA := sha256.Sum256(data)
	newFinal, err := reviewGCObject(coldCtx, proof, cold.scope, cold.backend, newReview.Final.Key, int64(len(data)), hex.EncodeToString(newSHA[:]), func(_ chunkfs.ObjectIdentity) (int64, string, error) {
		r, e := proof.OpenFinal(coldCtx, newReview.Final.Key)
		if e != nil {
			return 0, "", e
		}
		p, e := io.ReadAll(io.LimitReader(r, int64(len(data))+1))
		e = errors.Join(e, r.Close())
		h := sha256.Sum256(p)
		return int64(len(p)), hex.EncodeToString(h[:]), e
	})
	if err != nil || newFinal.Identity.ID <= 0 {
		t.Fatal("independent new ordinary-final proof", err)
	}
	if err = checkGCReviewJournal(coldCtx, cold.scope, f.cfg.Journal); err != nil {
		t.Fatal(err)
	}
	if err = f.q.gcFence(coldCtx); err != nil {
		t.Fatal("completed scoped fence retained", err)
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
	expected := map[string]string{name: hex.EncodeToString(newSHA[:])}
	for _, plan := range f.cfg.Policy.Plans {
		for _, file := range plan.Files {
			expected[file.File] = file.Final.SHA256
		}
	}
	for file, want := range expected {
		p, e := os.ReadFile(filepath.Join(f.mnt, file))
		h := sha256.Sum256(p)
		if e != nil || hex.EncodeToString(h[:]) != want {
			t.Fatal("fresh nil-writer cold FUSE bytes", e)
		}
		_, e = os.OpenFile(filepath.Join(f.mnt, file), os.O_WRONLY, 0)
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("cold mount is not kernel readonly", e)
		}
	}
	if f.live {
		if err = completionCrashWrite(filepath.Join(f.base, "owner-scoped-progress-result.json"), map[string]any{"version": 1, "policy_sha256": f.cfg.SHA256, "stock_progress_after_admission": true, "cold_writer": false, "old_final_id_sha_matches": true, "new_final_id": newFinal.Identity.ID, "new_final_sha_matches": true, "new_file_bytes": 4096, "new_sources_retained": 1, "original_sources_in_owned_trash": 4, "final_files": len(expected), "ledger_at_barrier": ledgerBefore, "ledger_after": b.Stats().ReservedBytes, "purge": false}); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("SCOPED_STOCK_PROGRESS_GC_ORIGINAL_FINALS_OWNED_TRASH_NEW_SOURCE_COLD_RO_PASS")
}
