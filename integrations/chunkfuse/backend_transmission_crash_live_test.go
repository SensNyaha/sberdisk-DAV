//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const v116Block int64 = 256 << 10
const v116Bytes int64 = 8 << 20
const v116Transfer int64 = 150_000_000
const v116MaxFile int64 = 16 << 20
const v116Stage int64 = 1 << 20
const v116TotalStage int64 = 2 << 20

// Crash tests stay explicit opt-ins. Transmission 4.0.5 publishes webseed
// blocks after a complete HTTP response, with batches up to 4 MiB. The
// fixture must exceed that batch so the half-file gate can finish a response.
// A skipped test is not acceptance.

// Gates aggregate HTTP response body bytes across ALL webseed requests.
// A deterministic half-file gate prevents a fast client finishing before
// the injector observes actual remote chunks. The source is independent.
type v116SeedGate struct {
	mu     sync.Mutex
	used   int64
	open   chan struct{}
	once   sync.Once
	active atomic.Int64
}

func (g *v116SeedGate) release()     { g.once.Do(func() { close(g.open) }) }
func (g *v116SeedGate) count() int64 { g.mu.Lock(); defer g.mu.Unlock(); return g.used }

type v116SeedWriter struct {
	http.ResponseWriter
	gate *v116SeedGate
	ctx  context.Context
}

func (w v116SeedWriter) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		w.gate.mu.Lock()
		limit := int64(len(p))
		select {
		case <-w.gate.open:
		default:
			if left := v116Bytes/2 - w.gate.used; left < limit {
				limit = left
			}
		}
		if limit <= 0 {
			w.gate.mu.Unlock()
			select {
			case <-w.gate.open:
				continue
			case <-w.ctx.Done():
				return n, w.ctx.Err()
			}
		}
		written, err := w.ResponseWriter.Write(p[:int(limit)])
		w.gate.used += int64(written)
		w.gate.mu.Unlock()
		n += written
		p = p[written:]
		if err != nil {
			return n, err
		}
		if written == 0 {
			return n, io.ErrShortWrite
		}
		if err := http.NewResponseController(w.ResponseWriter).Flush(); err != nil {
			return n, err
		}
	}
	return n, nil
}

type v116Manifest struct {
	VolumeID         string
	BlockBytes, Size int64
	Seq              uint64
	Blocks           map[string]chunkfs.BlockRef
	Retired          []chunkfs.BlockRef
	Records          []chunkfs.Record
	Pending          *chunkfs.Intent
}

func v116Snapshot(state string) (v116Manifest, error) {
	var m v116Manifest
	paths, err := filepath.Glob(filepath.Join(state, "volumes", "*", "manifest.json"))
	if err != nil || len(paths) != 1 {
		return m, errors.New("exactly one test volume required")
	}
	f, err := os.Open(paths[0])
	if err != nil {
		return m, err
	}
	defer f.Close()
	err = json.NewDecoder(io.LimitReader(f, 4<<20)).Decode(&m)
	return m, err
}
func v116Receipt(base, name string, value any) error {
	f, err := os.OpenFile(filepath.Join(base, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(value)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	d, err := os.Open(base)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

func TestV116StockTransmissionCrashResumeKernelFUSEOffline(t *testing.T) {
	if os.Getenv("SBERDISK_V116_OFFLINE_CRASH_TEST") != "1" {
		t.Skip("explicit offline Transmission crash opt-in required")
	}
	for _, name := range []string{"transmission-cli", "transmission-create", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip("offline FUSE/Transmission tools unavailable")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	base := t.TempDir()
	for _, name := range []string{"state", "journal", "mnt", "cloud"} {
		if os.Mkdir(filepath.Join(base, name), 0700) != nil {
			t.Fatal("offline fixture setup failed")
		}
	}
	v116TransmissionCase(t, base, "/_go_sberdisk_rwtest_v116_offlinefixture", chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")})
}

func TestV116RealProviderTransmissionCrashResume(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_TRANSMISSION_CRASH_TEST") != "1" {
		t.Skip("explicit real Transmission crash opt-in required")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("bounded live writes require separate approval")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v116_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("unique exact v116 disposable scope required")
	}
	const base = "/data/v116-transmission"
	if os.Mkdir(base, 0700) != nil {
		t.Fatal("one-use fixture already exists or unavailable; inspect, no reset")
	}
	for _, name := range []string{"state", "journal", "mnt"} {
		if os.Mkdir(filepath.Join(base, name), 0700) != nil {
			t.Fatal("private state setup failed")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if validateCloudDNS(ctx) != nil {
		t.Fatal("public provider DNS verification failed")
	}
	token := os.Getenv("SBERDISK_LIVE_TOKEN_FILE")
	if _, err := privateFile(token); err != nil {
		t.Fatal("private token unavailable")
	}
	c, err := sdk.New(privateJSONCredentials{path: token})
	if err != nil {
		t.Fatal("verified-TLS client unavailable")
	}
	w, err := sdk.NewSandboxWriterWithJournal(c, root, filepath.Join(base, "journal"))
	if err != nil {
		t.Fatal("private upload journal unavailable")
	}
	if _, err = w.CreateSandboxRoot(ctx); err != nil {
		t.Fatal("fresh exact cloud root setup failed; no replay")
	}
	adapter, err := newLiveStore(ctx, liveConfig{State: filepath.Join(base, "state"), Mountpoint: filepath.Join(base, "mnt"), SandboxRoot: root, TokenFile: token, JournalDir: filepath.Join(base, "journal"), Action: "mount", ApproveWrites: true, MaxFinalBytes: v116MaxFile, BlockBytes: v116Block, MaxTransferBytes: v116Transfer})
	if err != nil {
		t.Fatal("guarded real backend setup failed")
	}
	quota, err := adapter.ReadQuota(ctx)
	if err != nil || quota.AvailableBytes < 128<<20 {
		t.Fatal("real quota preflight failed")
	}
	v116TransmissionCase(t, base, root, adapter)
}

func v116TransmissionCase(t *testing.T, base, root string, underlying chunkfs.Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	state, journal, mnt := filepath.Join(base, "state"), filepath.Join(base, "journal"), filepath.Join(base, "mnt")
	store, err := chunkfs.NewTransferBudget(underlying, state, root, v116Transfer, v116Block, v116MaxFile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	policy := networkPolicy{MaxRequests: 4, BytesPerSecond: 4 << 20}
	seed, cfg := filepath.Join(base, "seed"), filepath.Join(base, "config")
	if os.MkdirAll(filepath.Join(seed, "LiveV116"), 0700) != nil || os.Mkdir(cfg, 0700) != nil {
		t.Fatal("private client fixture setup failed")
	}
	source := filepath.Join(seed, "LiveV116", "payload.bin")
	f, err := os.OpenFile(source, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	n, err := io.CopyN(io.MultiWriter(f, h), rand.Reader, v116Bytes)
	if err != nil || n != v116Bytes {
		f.Close()
		t.Fatal("independent source generation failed")
	}
	if errors.Join(f.Sync(), f.Close()) != nil {
		t.Fatal("source durability failed")
	}
	expected := hex.EncodeToString(h.Sum(nil))
	if v116Receipt(base, "fixture.json", map[string]any{"root": root, "bytes": v116Bytes, "sha256": expected}) != nil {
		t.Fatal("exclusive source receipt unavailable")
	}
	settings := `{"dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"utp-enabled":false,"preallocation":0,"rename-partial-files":false,"cache-size-mb":0}`
	if os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(settings), 0600) != nil {
		t.Fatal("client settings unavailable")
	}
	gate := &v116SeedGate{open: make(chan struct{})}
	webLog, err := os.OpenFile(filepath.Join(base, "webseed.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { webLog.Close() })
	webLogger := log.New(webLog, "", 0)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/announce" && len(r.URL.Path) < 128 && len(r.Header.Get("Range")) < 128 {
			webLogger.Printf("fixture_path=%q range=%q head=%t", r.URL.Path, r.Header.Get("Range"), r.Method == http.MethodHead)
		}
		addr, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || net.ParseIP(addr) == nil || !net.ParseIP(addr).IsLoopback() || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.Error(w, "loopback read only", 403)
			return
		}
		if r.URL.Path == "/announce" {
			_, _ = io.WriteString(w, "d8:intervali2e5:peers0:e")
			return
		}
		if r.URL.Path != "/LiveV116/payload.bin" {
			http.NotFound(w, r)
			return
		}
		gate.active.Add(1)
		defer gate.active.Add(-1)
		http.FileServer(http.Dir(seed)).ServeHTTP(v116SeedWriter{ResponseWriter: w, gate: gate, ctx: r.Context()}, r)
	}))
	var client *exec.Cmd
	var clientDone chan error
	var logfile *os.File
	t.Cleanup(func() {
		if logfile != nil {
			_ = logfile.Close()
		}
	})
	mounted := false
	var mountDone chan error
	stopClient := func(signal os.Signal) error {
		if client == nil {
			return nil
		}
		_ = client.Process.Signal(signal)
		select {
		case err := <-clientDone:
			client = nil
			if logfile != nil {
				logfile.Close()
				logfile = nil
			}
			return err
		case <-time.After(20 * time.Second):
			return errors.New("owned Transmission still live; inspect, no replacement")
		}
	}
	unmount := func() {
		if !mounted {
			return
		}
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("test unmount failed")
		}
		select {
		case err := <-mountDone:
			if err != nil {
				t.Fatal(err)
			}
			mounted = false
		case <-time.After(20 * time.Second):
			t.Fatal("same mount has not finished; no replacement")
		}
	}
	t.Cleanup(func() {
		if client != nil {
			_ = stopClient(syscall.SIGKILL)
			if client != nil {
				// Do not open the seed gate or replace a mount while this
				// exact owned process has not been confirmed terminal.
				web.CloseClientConnections()
				t.Error("owned client termination unconfirmed; gate/mount retained")
				return
			}
		}
		gate.release()
		web.Close()
		if mounted {
			unmount()
		}
	})
	mount := func() {
		mountDone = make(chan error, 1)
		go func() {
			mountDone <- runMultiWithStore(mnt, state, store, v116Block, v116Stage, v116TotalStage, v116MaxFile, policy)
		}()
		for i := 0; i < 300; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				mounted = true
				return
			}
			select {
			case <-mountDone:
				t.Fatal("mount terminated during readiness")
			default:
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("same mount readiness unproven; no restart")
	}
	torrent := filepath.Join(base, "private.torrent")
	if _, err := exec.CommandContext(ctx, "transmission-create", "-p", "-s", "256", "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(seed, "LiveV116")).CombinedOutput(); err != nil {
		t.Fatal("private local torrent creation failed")
	}
	complete := filepath.Join(base, "complete")
	callback := filepath.Join(base, "complete.sh")
	if os.WriteFile(callback, []byte("#!/bin/sh\n: > '"+complete+"'\n"), 0700) != nil {
		t.Fatal("completion callback unavailable")
	}
	startClient := func(verify bool) {
		args := []string{"-M", "-g", cfg, "-w", mnt, "-p", "51546", "-f", callback}
		if verify {
			args = append(args, "-v")
		}
		args = append(args, torrent)
		client = exec.CommandContext(ctx, "transmission-cli", args...)
		client.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "http_proxy=", "https_proxy=", "all_proxy=", "NO_PROXY=127.0.0.1,localhost")
		var err error
		logfile, err = os.OpenFile(filepath.Join(base, "transmission.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		client.Stdout, client.Stderr = logfile, logfile
		if client.Start() != nil {
			t.Fatal("stock client start failed")
		}
		clientDone = make(chan error, 1)
		cmd, done := client, clientDone
		go func() { done <- cmd.Wait() }()
	}
	mount()
	startClient(false)
	var partial v116Manifest
	ready := false
	for i := 0; i < 450; i++ {
		if _, err := os.Stat(complete); err == nil {
			t.Fatal("client completed before crash")
		}
		select {
		case <-clientDone:
			client = nil
			t.Fatal("client ended before crash")
		default:
		}
		m, err := v116Snapshot(state)
		if err == nil && len(m.Blocks) >= 2 && gate.count() == v116Bytes/2 {
			partial = m
			ready = true
			break
		}
		if ctx.Err() != nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !ready {
		t.Logf("V116_LOCAL_GATE_DIAG served_body_bytes=%d active_requests=%d", gate.count(), gate.active.Load())
		for _, name := range []string{"webseed.log", "transmission.log"} {
			p, _ := os.ReadFile(filepath.Join(base, name))
			if len(p) > 1800 {
				p = p[len(p)-1800:]
			}
			t.Logf("V116_LOCAL_FIXTURE_DIAG %s %s", name, p)
		}
		t.Fatal("partial backend state not established; live state must not be reset")
	}
	if client.Process.Signal(syscall.SIGSTOP) != nil {
		t.Fatal("owned client freeze failed")
	}
	quiescent := false
	for i := 0; i < 450; i++ {
		m, err := v116Snapshot(state)
		pending, jerr := sdk.ListSandboxPendingUploads(root, journal)
		if err == nil && jerr == nil && m.Pending == nil && len(pending) == 0 && len(m.Blocks) >= 2 {
			time.Sleep(500 * time.Millisecond)
			fresh, e := v116Snapshot(state)
			if e == nil && fresh.Seq == m.Seq && fresh.Pending == nil {
				partial = fresh
				quiescent = true
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !quiescent {
		t.Fatal("quiescent provider boundary not established; no cloud replay")
	}
	pid := client.Process.Pid
	if v116Receipt(base, "crash.json", map[string]any{"root": root, "pid": pid, "cloud_blocks": len(partial.Blocks), "dirty_records": len(partial.Records), "webseed_body_bytes": gate.count(), "pending": false}) != nil {
		t.Fatal("one-use crash receipt unavailable")
	}
	killed := stopClient(syscall.SIGKILL)
	var exit *exec.ExitError
	if !errors.As(killed, &exit) {
		t.Fatal("client SIGKILL not confirmed")
	}
	ws, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
		t.Fatal("client terminated outside expected crash boundary")
	}
	for i := 0; i < 100 && gate.active.Load() != 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if gate.active.Load() != 0 {
		t.Fatal("old webseed requests still active; no release/restart")
	}
	beforeResume := gate.count()
	t.Logf("V116_STOCK_TRANSMISSION_SIGKILL_CONFIRMED cloud_blocks=%d dirty_records=%d webseed_body_bytes=%d", len(partial.Blocks), len(partial.Records), beforeResume)
	unmount()
	mount() // Graceful FUSE lifecycle; the torrent client was hard-killed.
	actual, err := os.Open(filepath.Join(mnt, "LiveV116", "payload.bin"))
	if err != nil {
		t.Fatal("partial data missing after fresh mount")
	}
	seedFile, err := os.Open(source)
	if err != nil {
		actual.Close()
		t.Fatal(err)
	}
	good := make(map[string]chunkfs.BlockRef)
	for index, ref := range partial.Blocks {
		i, err := strconv.ParseInt(index, 10, 64)
		if err != nil || i < 0 || i >= v116Bytes/v116Block {
			t.Fatal("invalid partial block")
		}
		want, got := make([]byte, v116Block), make([]byte, v116Block)
		_, e1 := seedFile.ReadAt(want, i*v116Block)
		_, e2 := actual.ReadAt(got, i*v116Block)
		if e1 == nil && e2 == nil && bytes.Equal(want, got) {
			good[index] = ref
		}
	}
	actual.Close()
	seedFile.Close()
	if len(good) < 2 {
		t.Fatal("fewer than two full verified pieces survived cold remount")
	}
	if v116Receipt(base, "partial-verified.json", map[string]any{"root": root, "verified_pieces": len(good), "source_refs": good}) != nil {
		t.Fatal("partial verification receipt unavailable")
	}
	t.Logf("V116_FRESH_FUSE_PARTIAL_PIECES_VERIFIED pieces=%d", len(good))
	startClient(true)
	gate.release()
	finished := false
	for i := 0; i < 900; i++ {
		if _, err := os.Stat(complete); err == nil {
			finished = true
			break
		}
		select {
		case <-clientDone:
			client = nil
			t.Fatal("resumed client exited before completion")
		default:
		}
		if ctx.Err() != nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !finished {
		t.Fatal("same resumed client not complete; inspect preserved state")
	}
	if err := stopClient(os.Interrupt); err != nil {
		t.Fatal("completed client did not stop cleanly")
	}
	for i := 0; i < 100 && gate.active.Load() != 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if gate.active.Load() != 0 {
		t.Fatal("completed webseed requests still active")
	}
	resumedBody := gate.count() - beforeResume
	if resumedBody <= 0 || resumedBody > v116Bytes-int64(len(good))*v116Block {
		t.Fatal("resumed client did not reuse verified partial pieces")
	}
	actual, err = os.OpenFile(filepath.Join(mnt, "LiveV116", "payload.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if actual.Sync() != nil {
		actual.Close()
		t.Fatal("real completion fsync failed")
	}
	actual.Close()
	verifyWhole := func() {
		f, err := os.Open(filepath.Join(mnt, "LiveV116", "payload.bin"))
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		n, err := io.CopyBuffer(h, io.LimitReader(f, v116Bytes+1), make([]byte, 32<<10))
		closeErr := f.Close()
		if err != nil || closeErr != nil || n != v116Bytes || hex.EncodeToString(h.Sum(nil)) != expected {
			t.Fatal("full FUSE independent SHA mismatch")
		}
	}
	verifyWhole()
	unmount()
	mount()
	verifyWhole()
	unmount()
	ns, err := openNamespaceWithConfig(state, store, v116Block, v116Stage, v116TotalStage, v116MaxFile, policy)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	dir, ok := ns.child(nsRoot, "LiveV116")
	if !ok {
		t.Fatal("client directory missing")
	}
	item, ok := ns.child(dir.ID, "payload.bin")
	if !ok {
		t.Fatal("client file missing")
	}
	v := ns.volume(item.ID)
	if v == nil || v.HasPending() || v.StageBytes() != 0 {
		t.Fatal("resumed data not clean")
	}
	finalManifest, err := v116Snapshot(state)
	if err != nil {
		t.Fatal(err)
	}
	for index, ref := range good {
		if finalManifest.Blocks[index] != ref {
			t.Fatal("previously verified piece was re-uploaded")
		}
	}
	key := "final/" + v.VolumeID() + "/payload.bin"
	if err := v.Finalize(ctx, key, v116Bytes, expected); err != nil {
		t.Fatal("ordinary final failed; retain journal, no POST replay")
	}
	final, ok := v.FinalState()
	if !ok || !final.Verified {
		t.Fatal("ordinary final not verified")
	}
	st := store.Stats()
	if v116Receipt(base, "result.json", map[string]any{"root": root, "bytes": v116Bytes, "sha256": expected, "reused_pieces": len(good), "resume_webseed_body_bytes": resumedBody, "reserved_bytes": st.ReservedBytes, "operations": st.AttemptedOps, "sources": len(finalManifest.Blocks), "retired": len(finalManifest.Retired), "final_verified": true}) != nil {
		t.Fatal("result durability failed")
	}
	t.Logf("V116_STOCK_TRANSMISSION_CRASH_RESUME_FSYNC_COLD_SHA_FINAL_PASS bytes=%d reused_pieces=%d resumed_webseed_bytes=%d reserved_bytes=%d operations=%d sha256=%s", v116Bytes, len(good), resumedBody, st.ReservedBytes, st.AttemptedOps, expected)
}
