//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const (
	stockDualRoot  = "/_go_sberdisk_rwtest_v96mockonly"
	stockDualCap   = 150_000_000
	stockDualStage = 2 * v116Block
)

// Each mount runs in its own process. This helper can only use the
// loopback TLS fixture and never accepts a real provider configuration.
func TestStockDualCrashMountHelper(t *testing.T) {
	base := os.Getenv("SBERDISK_STOCK_DUAL_CRASH_BASE")
	if base == "" {
		t.Skip("owned loopback mount helper")
	}
	var cfg completionCrashConfig
	if err := completionRead(base+"/loopback.json", &cfg); err != nil ||
		cfg.Base != base || cfg.Root != stockDualRoot || cfg.Live {
		t.Fatal("invalid loopback crash configuration", err)
	}
	restore, err := completionCrashTLS(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restore()
	ro := os.Getenv("SBERDISK_STOCK_DUAL_CRASH_RO") == "true"
	var c *sdk.Client
	var writer *sdk.SandboxWriter
	journal := base + "/journal"
	if ro {
		c, err = sdk.NewReadOnly(v96Creds{})
	} else {
		c, err = sdk.New(v96Creds{})
		if err == nil {
			writer, err = sdk.NewSandboxWriterWithJournal(c, stockDualRoot, journal)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskPublicationAdapter(c, writer, stockDualRoot, journal, v116Block, v116MaxFile)
	if err != nil {
		t.Fatal(err)
	}
	b, err := chunkfs.NewTransferBudget(a, base+"/state", stockDualRoot, stockDualCap, v116Block, v116MaxFile)
	if err != nil {
		t.Fatal(err)
	}
	queue := base + "/queue"
	err = runMultiMountLifecycleLayout(base+"/mnt", base+"/state", b, v116Block, stockDualStage,
		stockDualStage+v116Block, v116MaxFile, ro, queue, nil, nil, queue, completionCrashPolicy())
	if err = errors.Join(err, b.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestStockTransmissionAndOwnerSIGKILLDuringWrite(t *testing.T) {
	for _, name := range []string{"transmission-cli", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip("kernel FUSE and stock Transmission required")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE required")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	cli := currentCompletionCLI(t, false)
	base := t.TempDir()
	state, mount, first, resumed := base+"/state", base+"/mnt", base+"/stock", base+"/resume"
	for _, dir := range []string{state, base + "/journal", base + "/queue", mount, first, resumed} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	q, err := openCompletionQueue(base + "/queue")
	if err != nil {
		t.Fatal(err)
	}
	cloud := newV96Cloud()
	var posts atomic.Int64
	// Counters survive the emulator consuming a completed session, so both a
	// new session POST and a replay of the consumed multipart URL are visible.
	sessionAttempts := make(map[string]int)
	multipartAttempts := make(map[string]int)
	multipartTargets := make(map[string]string)
	cut := make(chan int64, 1)
	release := make(chan struct{})
	var cutOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			if r.URL.Path == "/upload/multisessions" {
				raw, err := io.ReadAll(io.LimitReader(r.Body, 8193))
				var request struct{ Files []sdk.UploadFileSpec }
				if err != nil || len(raw) > 8192 || json.Unmarshal(raw, &request) != nil || len(request.Files) != 1 {
					http.Error(w, "invalid fixture session request", http.StatusBadRequest)
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(raw))
				cloud.mu.Lock()
				sessionAttempts[request.Files[0].FilePath]++
				cloud.mu.Unlock()
			}
			if session, ok := strings.CutPrefix(r.URL.Path, "/upload/file/"); ok {
				cloud.mu.Lock()
				multipartAttempts[session]++
				if target := cloud.sessions[session]; target != "" {
					multipartTargets[session] = target
				}
				cloud.mu.Unlock()
			}
		}
		if id, ok := strings.CutPrefix(r.URL.Path, "/download/file/"); ok && r.Method == http.MethodGet {
			cloud.mu.Lock()
			current := cloud.next
			hold := cloud.uploads == 3 && id == strconv.FormatInt(current, 10)
			cloud.mu.Unlock()
			if hold {
				cutOnce.Do(func() { cut <- current })
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
			}
		}
		cloud.ServeHTTP(w, r)
	}))
	defer tls.Close()
	defer unblock()
	cfg := completionCrashConfig{Base: base, Root: stockDualRoot, MockAddress: tls.Listener.Addr().String(), MockCA: base + "/ca.pem"}
	ordinaryExclusiveBytes(t, cfg.MockCA, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tls.Certificate().Raw}))
	if err := completionCrashWrite(base+"/loopback.json", cfg); err != nil {
		t.Fatal(err)
	}
	restore, err := completionCrashTLS(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restore()

	const name = "dual-crash.bin"
	seed := largeStockSeed{size: v116Bytes}
	gate := &v116SeedGate{open: make(chan struct{})}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/announce":
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
		case "/" + name:
			gate.active.Add(1)
			defer gate.active.Add(-1)
			http.ServeContent(v116SeedWriter{ResponseWriter: w, gate: gate, ctx: r.Context()},
				r, name, time.Time{}, io.NewSectionReader(seed, 0, seed.size))
		default:
			http.NotFound(w, r)
		}
	}))
	defer web.Close()
	defer gate.release()
	metaBytes, wantSHA := largeStockMetainfo(t, web.URL, name, seed)
	torrent := first + "/source.torrent"
	ordinaryExclusiveBytes(t, torrent, metaBytes)
	mounted := func() bool {
		return exec.CommandContext(ctx, "mountpoint", "-q", mount).Run() == nil
	}
	unmount := func() {
		t.Helper()
		if mounted() {
			if err := exec.CommandContext(ctx, "fusermount3", "-u", mount).Run(); err != nil {
				t.Fatal("unmount the exact test mount", err)
			}
		}
		if mounted() {
			t.Fatal("test mount remains")
		}
	}
	defer func() {
		if exec.Command("mountpoint", "-q", mount).Run() == nil {
			if err := exec.Command("fusermount3", "-uz", mount).Run(); err != nil {
				t.Error("clean up the test mount", err)
			}
		}
	}()
	startOwner := func(phase string, ro bool) (*exec.Cmd, <-chan struct{}) {
		t.Helper()
		log, err := os.OpenFile(base+"/"+phase+".log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStockDualCrashMountHelper$")
		cmd.Env = append(os.Environ(), "SBERDISK_STOCK_DUAL_CRASH_BASE="+base, "SBERDISK_STOCK_DUAL_CRASH_RO="+strconv.FormatBool(ro))
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Start(); err != nil {
			log.Close()
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); _ = log.Close(); close(done) }()
		t.Cleanup(func() {
			select {
			case <-done:
			default:
				_ = cmd.Process.Kill()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Error("owned mount process termination unconfirmed")
				}
			}
		})
		for !mounted() {
			select {
			case <-done:
				raw, _ := os.ReadFile(log.Name())
				t.Fatal("mount helper exited before mount", cmd.ProcessState, string(raw))
			case <-ctx.Done():
				t.Fatal("mount readiness deadline")
			case <-time.After(25 * time.Millisecond):
			}
		}
		return cmd, done
	}
	waitExit := func(cmd *exec.Cmd, done <-chan struct{}, killed bool) {
		t.Helper()
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatal("same process exit unconfirmed")
		}
		st := cmd.ProcessState.Sys().(syscall.WaitStatus)
		if killed && st.Signal() != syscall.SIGKILL || !killed && st.ExitStatus() != 0 {
			t.Fatal("unexpected process exit", cmd.ProcessState)
		}
	}

	owner, ownerDone := startOwner("original", false)
	client, originalCallback, _, meta := startRegisteredStock(t, ctx, first, torrent, mount, q, cli, 0, 0)
	var pendingID int64
	select {
	case pendingID = <-cut:
	case <-client.done:
		t.Fatal("Transmission stopped before write cut", client.proc.ProcessState)
	case <-ownerDone:
		t.Fatal("owner stopped before write cut", owner.ProcessState)
	case <-ctx.Done():
		t.Fatal("source verification GET cut not reached")
	}
	for {
		raw, err := os.ReadFile(base + "/original.log")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "CHUNKFS_SLOW_WRITE phase=pressure_verify ") {
			if strings.Contains(string(raw), "returned=true") {
				t.Fatal("write returned during the held GET")
			}
			break
		}
		select {
		case <-client.done:
			t.Fatal("Transmission stopped while verifying its active write", client.proc.ProcessState)
		case <-ownerDone:
			t.Fatal("owner stopped while verifying its active write", owner.ProcessState)
		case <-ctx.Done():
			t.Fatal("active FUSE write phase unproven")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if _, err := os.Lstat(originalCallback); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("completion callback appeared before cut")
	}
	if err := q.locked(ctx, func() error {
		job, err := q.readJob(meta.InfoHash)
		if err == nil && (job.State != "registered" || job.Attempts != 0) {
			return errors.New("publication started before crash")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	before, err := v116Snapshot(state)
	if err != nil || before.Pending == nil || len(before.Blocks) != 2 || len(before.Records) == 0 {
		t.Fatal("durable source and active write intent required", err)
	}
	pending := before.Pending
	receipt, err := sdk.ReadSandboxOwnedUpload(stockDualRoot, base+"/journal", stockDualRoot+"/"+pending.Key, pendingID)
	if err != nil || receipt.FileID != pendingID || receipt.SourceSHA256 != pending.SHA256 || receipt.FileBytes != v116Block {
		t.Fatal("held request is not the original upload verification", err)
	}
	stages, err := filepath.Glob(state + "/volumes/*/stage")
	if err != nil || len(stages) != 1 {
		t.Fatal("exact original stage unavailable", err)
	}
	staged := make(map[uint64][]byte, len(before.Records))
	for _, record := range before.Records {
		data, err := os.ReadFile(filepath.Join(stages[0], fmt.Sprintf("record-%020d.bin", record.Seq)))
		if err != nil || int64(len(data)) != record.Length || reviewSHA(data) != record.SHA256 {
			t.Fatal("original durable stage bytes differ from their record", err)
		}
		off := record.Block*v116Block + record.Offset
		want := make([]byte, len(data))
		if _, err := seed.ReadAt(want, off); err != nil {
			t.Fatal(err)
		}
		// Transmission can extend a sparse file by writing one zero byte
		// at EOF before downloading that piece.
		sparseTail := off == seed.size-1 && len(data) == 1 && data[0] == 0
		if !bytes.Equal(data, want) && !sparseTail {
			t.Fatal("original staged range differs from the seed", off, len(data))
		}
		staged[record.Seq] = data
	}
	postCount := posts.Load()
	// Deliver both signals while the request is held, before joining either process.
	if err := errors.Join(client.proc.Process.Kill(), owner.Process.Kill()); err != nil {
		t.Fatal("signal exact owned processes", err)
	}
	waitExit(client.proc, client.done, true)
	waitExit(owner, ownerDone, true)
	t.Logf("STOCK_DUAL_SIGKILL_CONFIRMED pending_id=%d committed_blocks=%d staged_records=%d", pendingID, len(before.Blocks), len(before.Records))
	unblock()
	if err := exec.CommandContext(ctx, "fusermount3", "-uz", mount).Run(); err != nil || mounted() {
		t.Fatal("detach the disconnected mount after both SIGKILLs", err)
	}
	client.stop(t)
	for gate.active.Load() != 0 {
		select {
		case <-ctx.Done():
			t.Fatal("original webseed request did not end")
		case <-time.After(25 * time.Millisecond):
		}
	}
	ledger := func() chunkfs.TransferBudgetStats {
		t.Helper()
		var stats chunkfs.TransferBudgetStats
		raw, err := os.ReadFile(state + "/transfer-budget.json")
		if err != nil || json.Unmarshal(raw, &stats) != nil || stats.Scope != stockDualRoot || stats.MaximumBytes != stockDualCap {
			t.Fatal("original ledger unavailable", err)
		}
		return stats
	}
	crashSpend := ledger()
	owner, ownerDone = startOwner("recover-read-only", true)
	after, err := v116Snapshot(state)
	if err != nil || after.Pending != nil || after.VolumeID != before.VolumeID || after.Size != before.Size {
		t.Fatal("exact pending block was not recovered", err)
	}
	blocks := make(map[string]chunkfs.BlockRef)
	for i, ref := range before.Blocks {
		blocks[i] = ref
	}
	blocks[strconv.FormatInt(pending.Block, 10)] = chunkfs.BlockRef{Key: pending.Key, SHA256: pending.SHA256}
	if len(after.Blocks) != len(blocks) || !slices.Equal(after.Retired, before.Retired) {
		t.Fatal("unexpected recovered source set")
	}
	fd, err := os.Open(mount + "/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	proveRange := func(off int64, want []byte) {
		t.Helper()
		actual := make([]byte, len(want))
		if _, err := fd.ReadAt(actual, off); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(actual, want) {
			t.Fatal("durable stock range differs from original", off, len(want))
		}
	}
	for i, ref := range blocks {
		index, err := strconv.ParseInt(i, 10, 64)
		if err != nil || after.Blocks[i] != ref {
			t.Fatal("original source identity changed", i, err)
		}
		want := make([]byte, v116Block)
		if _, err := seed.ReadAt(want, index*v116Block); err != nil {
			t.Fatal(err)
		}
		proveRange(index*v116Block, want)
	}
	var retained []chunkfs.Record
	for _, record := range before.Records {
		if record.Block != pending.Block {
			retained = append(retained, record)
		}
		proveRange(record.Block*v116Block+record.Offset, staged[record.Seq])
	}
	if !slices.Equal(after.Records, retained) {
		t.Fatal("recovery changed unrelated staged records")
	}
	if err := fd.Close(); err != nil {
		t.Fatal(err)
	}
	if w, err := os.OpenFile(mount+"/"+name, os.O_WRONLY, 0); !errors.Is(err, syscall.EROFS) {
		if w != nil {
			w.Close()
		}
		t.Fatal("read-only recovery permits write open", err)
	}
	unmount()
	waitExit(owner, ownerDone, false)
	afterRecovery := ledger()
	if posts.Load() != postCount || afterRecovery.ReservedBytes <= crashSpend.ReservedBytes ||
		afterRecovery.AttemptedOps <= crashSpend.AttemptedOps {
		t.Fatal("read-only recovery replayed a POST or reset its ledger")
	}
	t.Logf("STOCK_DUAL_GET_RECOVERY_PASS original_pieces=%d retained_records=%d posts=0 ledger_before=%d ledger_after=%d",
		len(blocks), len(retained), crashSpend.ReservedBytes, afterRecovery.ReservedBytes)

	readFull := func(r io.ReadCloser) {
		t.Helper()
		got, err := io.ReadAll(io.LimitReader(r, seed.size+1))
		if err = errors.Join(err, r.Close()); err != nil || int64(len(got)) != seed.size || reviewSHA(got) != wantSHA {
			t.Fatal("full stock data differs from original", err)
		}
	}
	readMount := func() {
		t.Helper()
		r, err := os.Open(mount + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		readFull(r)
	}
	owner, ownerDone = startOwner("resume", false)
	resumeBase := gate.count()
	stock, entered, releaseHook := launchRegisteredStock(t, ctx, resumed, torrent, first+"/client", mount, q, cli, 0, true)
	gate.release()
	for {
		if _, err := os.Stat(entered); err == nil {
			break
		}
		select {
		case <-stock.done:
			t.Fatal("resumed Transmission stopped before callback", stock.proc.ProcessState)
		case <-ctx.Done():
			t.Fatal("resumed Transmission callback deadline")
		case <-time.After(25 * time.Millisecond):
		}
	}
	if resumedBytes := gate.count() - resumeBase; resumedBytes <= 0 || resumedBytes > seed.size-int64(len(blocks))*v116Block {
		t.Fatal("resumed Transmission did not reuse the recovered pieces", resumedBytes)
	}
	readMount()
	ordinaryExclusiveBytes(t, releaseHook, []byte("proved original bytes"))
	for {
		var job completionJob
		err := q.locked(ctx, func() error { var err error; job, err = q.readJob(meta.InfoHash); return err })
		if err != nil || job.State == "blocked" {
			t.Fatal("resumed automatic publication blocked", err)
		}
		if job.State == "complete" {
			break
		}
		select {
		case <-ownerDone:
			t.Fatal("owner exited during automatic publication", owner.ProcessState)
		case <-ctx.Done():
			t.Fatal("automatic publication deadline")
		case <-time.After(25 * time.Millisecond):
		}
	}
	stock.stop(t)
	unmount()
	waitExit(owner, ownerDone, false)
	c, err := sdk.NewReadOnly(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := c.Find(ctx, stockDualRoot+"/files/"+name)
	if err != nil || entry.IsFolder || entry.Bytes != seed.size {
		t.Fatal("ordinary final missing after resumed callback", err)
	}
	download, err := c.Download(ctx, entry.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	readFull(download.Body)
	owner, ownerDone = startOwner("cold-final", true)
	readMount()
	unmount()
	waitExit(owner, ownerDone, false)
	finalSpend := ledger()
	if finalSpend.ReservedBytes <= afterRecovery.ReservedBytes || finalSpend.AttemptedOps <= afterRecovery.AttemptedOps {
		t.Fatal("final cold read did not preserve cumulative spend")
	}
	target := stockDualRoot + "/" + pending.Key
	finalReceipt, err := sdk.ReadSandboxOwnedUpload(stockDualRoot, base+"/journal", target, pendingID)
	cloud.mu.Lock()
	sessions := sessionAttempts[target]
	multiparts := 0
	for session, path := range multipartTargets {
		if path == target {
			multiparts += multipartAttempts[session]
		}
	}
	cloud.mu.Unlock()
	if err != nil || finalReceipt != receipt || sessions != 1 || multiparts != 1 {
		t.Fatalf("interrupted source receipt changed or upload count differs: receipt_equal=%t sessions=%d multiparts=%d err=%v",
			finalReceipt == receipt, sessions, multiparts, err)
	}
	t.Logf("STOCK_DUAL_SIGKILL_RESUME_PASS bytes=%d sha256=%s original_pieces=%d retained_records=%d resumed_webseed_bytes=%d reserved_bytes=%d operations=%d",
		seed.size, wantSHA, len(blocks), len(retained), gate.count()-resumeBase, finalSpend.ReservedBytes, finalSpend.AttemptedOps)
}
