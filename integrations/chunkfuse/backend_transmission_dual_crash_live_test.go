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
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const v116DualRootPattern = `^/_go_sberdisk_rwtest_v116dual_[a-f0-9]{16}$`

type v116DualOwnerConfig struct {
	Base string
	Root string
}

// TestV116LiveDualCrashMountHelper is the separately owned FUSE process used
// by the real-provider dual-crash test. The mode is read from an env flag so
// the helper cannot be repurposed as an unbounded live mount command.
func TestV116LiveDualCrashMountHelper(t *testing.T) {
	base := os.Getenv("SBERDISK_V116_DUAL_CRASH_BASE")
	if base == "" {
		t.Skip("owned live dual-crash mount helper")
	}
	if os.Getenv("SBERDISK_LIVE_TRANSMISSION_DUAL_CRASH") != "1" || os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("explicit live dual-crash and write opt-ins required")
	}
	var cfg v116DualOwnerConfig
	if err := completionRead(filepath.Join(base, "dual-owner.json"), &cfg); err != nil || cfg.Base != base ||
		!regexp.MustCompile(v116DualRootPattern).MatchString(cfg.Root) {
		t.Fatal("invalid one-use live dual-crash owner configuration", err)
	}
	ro := os.Getenv("SBERDISK_V116_DUAL_CRASH_READONLY") == "1"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	root := filepath.Join(base, "state")
	journal := filepath.Join(base, "journal")
	mountpoint := filepath.Join(base, "mnt")
	policy := networkPolicy{MaxRequests: 4, BytesPerSecond: 4 << 20}
	store, err := newLiveStore(ctx, liveConfig{
		State: root, Mountpoint: mountpoint, SandboxRoot: cfg.Root,
		TokenFile: completionCrashLiveTokenFile(), JournalDir: journal,
		Action: "mount", ApproveWrites: !ro, ReadOnly: ro,
		MaxFinalBytes: v116MaxFile, BlockBytes: v116Block,
		MaxTransferBytes: v116Transfer,
	})
	if err != nil {
		t.Fatal("guarded live store setup failed")
	}
	budget, err := chunkfs.NewTransferBudget(store, root, cfg.Root, v116Transfer, v116Block, v116MaxFile)
	if err != nil {
		t.Fatal("same-scope transfer ledger open failed", err)
	}
	err = runMultiMountWithStore(mountpoint, root, budget, v116Block, v116Stage, v116TotalStage, v116MaxFile, ro, policy)
	if err = errors.Join(err, budget.Close()); err != nil {
		t.Fatal("owned live FUSE mount stopped with error", err)
	}
}

func TestV116RealProviderTransmissionAndOwnerDualSIGKILL(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_TRANSMISSION_DUAL_CRASH") != "1" {
		t.Skip("explicit real-provider dual-crash opt-in required")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("bounded live writes require explicit approval")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(v116DualRootPattern).MatchString(root) {
		t.Fatal("unique exact v116 dual-crash disposable scope required")
	}
	if _, err := exec.LookPath("transmission-cli"); err != nil {
		t.Fatal("stock Transmission is required", err)
	}
	if _, err := exec.LookPath("transmission-create"); err != nil {
		t.Fatal("stock Transmission creator is required", err)
	}
	for _, name := range []string{"fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatal("kernel FUSE tools required", err)
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Fatal("kernel FUSE unavailable", err)
	}
	token := completionCrashLiveTokenFile()
	if _, err := privateFile(token); err != nil {
		t.Fatal("live credential must be a non-empty regular JSON file with mode 0600")
	}

	suffix := strings.TrimPrefix(root, "/_go_sberdisk_rwtest_v116dual_")
	base := filepath.Join("/data", "v116-dualcrash-"+suffix)
	if os.Mkdir(base, 0700) != nil {
		t.Fatal("one-use live state already exists or unavailable; inspect, do not reset")
	}
	for _, name := range []string{"state", "journal", "mnt", "seed", "config", "client-first", "client-resume"} {
		if os.Mkdir(filepath.Join(base, name), 0700) != nil {
			t.Fatal("one-use private fixture setup failed")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := validateCloudDNS(ctx); err != nil {
		t.Fatal("official provider DNS validation failed")
	}
	client, err := sdk.New(privateJSONCredentials{path: token})
	if err != nil || client.ProfileReachable(ctx) != nil {
		t.Fatal("verified-TLS authorization preflight failed")
	}
	rawQuota, err := client.QuoteRaw(ctx)
	var quotaRecord struct {
		All  struct{ Bytes int64 }
		Used struct{ Bytes int64 }
	}
	if err != nil || json.Unmarshal(rawQuota, &quotaRecord) != nil || quotaRecord.All.Bytes-quotaRecord.Used.Bytes < 128<<20 {
		t.Fatal("real quota headroom below the reviewed 128 MiB precondition")
	}
	quotaBefore := quotaRecord.All.Bytes - quotaRecord.Used.Bytes

	seed := filepath.Join(base, "seed", "LiveV116")
	if os.Mkdir(seed, 0700) != nil {
		t.Fatal("independent torrent seed directory unavailable")
	}
	source := filepath.Join(seed, "payload.bin")
	f, err := os.OpenFile(source, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("independent seed file unavailable")
	}
	h := sha256.New()
	n, copyErr := io.CopyN(io.MultiWriter(f, h), rand.Reader, v116Bytes)
	closeErr := errors.Join(f.Sync(), f.Close())
	if copyErr != nil || n != v116Bytes || closeErr != nil {
		t.Fatal("8 MiB independent seed creation failed", copyErr, closeErr)
	}
	expectedSHA := hex.EncodeToString(h.Sum(nil))
	if err = v116Receipt(base, "plan.json", map[string]any{
		"root": root, "bytes": v116Bytes, "source_sha256": expectedSHA,
		"max_transfer_bytes": v116Transfer, "max_final_bytes": v116MaxFile,
		"block_bytes": v116Block, "max_source_objects": v116Bytes / v116Block,
		"quota_headroom_required": 128 << 20, "gc": false, "purge": false,
	}); err != nil {
		t.Fatal("one-use live plan unavailable")
	}
	planBytes, err := os.ReadFile(filepath.Join(base, "plan.json"))
	if err != nil {
		t.Fatal("one-use plan cannot be read back", err)
	}
	planSHA := sha256.Sum256(planBytes)
	if err = v116Receipt(base, "plan-seal.json", map[string]any{
		"sha256": hex.EncodeToString(planSHA[:]), "scope": root,
		"source_sha256": expectedSHA, "provider_quota_available": quotaBefore,
	}); err != nil {
		t.Fatal("sealed one-use live plan receipt unavailable")
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, filepath.Join(base, "journal"))
	if err != nil {
		t.Fatal("scoped writer setup failed")
	}
	if _, err = writer.CreateSandboxRoot(ctx); err != nil {
		t.Fatal("fresh exact provider scope creation failed; do not retry an uncertain create")
	}
	quotaStore, err := newLiveStore(ctx, liveConfig{
		State: filepath.Join(base, "state"), Mountpoint: filepath.Join(base, "mnt"),
		SandboxRoot: root, TokenFile: token, JournalDir: filepath.Join(base, "journal"),
		Action: "mount", ApproveWrites: true, MaxFinalBytes: v116MaxFile,
		BlockBytes: v116Block, MaxTransferBytes: v116Transfer,
	})
	if err != nil {
		t.Fatal("provider scope verification failed")
	}
	settings := `{"dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"utp-enabled":false,"preallocation":0,"rename-partial-files":false,"cache-size-mb":0}`
	if os.WriteFile(filepath.Join(base, "config", "settings.json"), []byte(settings), 0600) != nil {
		t.Fatal("private Transmission settings unavailable")
	}
	complete := filepath.Join(base, "complete")
	callback := filepath.Join(base, "complete.sh")
	if os.WriteFile(callback, []byte("#!/bin/sh\n: > '"+complete+"'\n"), 0700) != nil {
		t.Fatal("completion callback unavailable")
	}

	gate := &v116SeedGate{open: make(chan struct{})}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "read-only local seed", http.StatusMethodNotAllowed)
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
		seedFile, e := os.Open(source)
		if e != nil {
			http.Error(w, "independent seed unavailable", http.StatusInternalServerError)
			return
		}
		defer seedFile.Close()
		gate.active.Add(1)
		defer gate.active.Add(-1)
		http.ServeContent(v116SeedWriter{ResponseWriter: w, gate: gate, ctx: r.Context()}, r,
			"payload.bin", time.Time{}, seedFile)
	}))
	defer web.Close()
	torrent := filepath.Join(base, "client-first", "source.torrent")
	if out, err := exec.CommandContext(ctx, "transmission-create", "-p", "-s", "256", "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(base, "seed", "LiveV116")).CombinedOutput(); err != nil {
		t.Fatalf("stock private torrent creation failed: %v: %s", err, out)
	}
	metaRaw, err := os.ReadFile(torrent)
	if err != nil {
		t.Fatal("created torrent unavailable", err)
	}
	meta, err := parseCompletionTorrent(metaRaw)
	if err != nil || len(meta.Files) != 1 || meta.Files[0].Size != v116Bytes {
		t.Fatal("created torrent metadata does not match the reviewed one-file fixture", err)
	}
	if err = v116Receipt(base, "dual-owner.json", v116DualOwnerConfig{Base: base, Root: root}); err != nil {
		t.Fatal("exact owner scope unavailable")
	}

	mounted := func() bool { return exec.Command("mountpoint", "-q", filepath.Join(base, "mnt")).Run() == nil }
	type ownedMount struct {
		cmd  *exec.Cmd
		done chan error
		ro   bool
	}
	var owner *ownedMount
	startOwner := func(ro bool, phase string) {
		t.Helper()
		if owner != nil || mounted() {
			t.Fatal("previous owner or exact test mount still active")
		}
		logFile, err := os.OpenFile(filepath.Join(base, phase+"-owner.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal("private owner log cannot be created", err)
		}
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestV116LiveDualCrashMountHelper$")
		roFlag := "0"
		if ro {
			roFlag = "1"
		}
		cmd.Env = append(os.Environ(), "SBERDISK_V116_DUAL_CRASH_BASE="+base,
			"SBERDISK_V116_DUAL_CRASH_READONLY="+roFlag,
			"SBERDISK_LIVE_TRANSMISSION_DUAL_CRASH=1", "SBERDISK_APPROVE_LIVE_WRITES=1")
		cmd.Stdout, cmd.Stderr = logFile, logFile
		if err = cmd.Start(); err != nil {
			logFile.Close()
			t.Fatal("owned FUSE helper start failed", err)
		}
		done := make(chan error, 1)
		go func() { e := cmd.Wait(); _ = logFile.Close(); done <- e }()
		owner = &ownedMount{cmd: cmd, done: done, ro: ro}
		for i := 0; i < 300; i++ {
			if mounted() {
				return
			}
			select {
			case e := <-done:
				owner = nil
				b, _ := os.ReadFile(filepath.Join(base, phase+"-owner.log"))
				t.Fatalf("FUSE owner exited before readiness: %v: %s", e, b)
			case <-ctx.Done():
				t.Fatal("FUSE owner readiness deadline")
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatal("exact test mount readiness unconfirmed")
	}
	stopOwner := func(kill bool, phase string) {
		t.Helper()
		if owner == nil {
			t.Fatal("owned FUSE process missing")
		}
		o := owner
		if !kill && exec.Command("fusermount3", "-u", filepath.Join(base, "mnt")).Run() != nil {
			t.Fatal("normal recovery unmount failed")
		}
		var exitErr error
		alreadyDone := false
		select {
		case exitErr = <-o.done:
			alreadyDone = true
		default:
		}
		if kill && !alreadyDone {
			if err := o.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
				t.Fatal("SIGKILL exact FUSE owner", err)
			}
		}
		if !alreadyDone {
			select {
			case exitErr = <-o.done:
			case <-ctx.Done():
				t.Fatal("exact FUSE owner termination unconfirmed")
			case <-time.After(20 * time.Second):
				t.Fatal("exact FUSE owner did not terminate")
			}
		}
		if kill {
			exit, ok := exitErr.(*exec.ExitError)
			ws, good := syscall.WaitStatus(0), false
			if ok {
				ws, good = exit.Sys().(syscall.WaitStatus)
			}
			if !good || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
				t.Fatal("FUSE owner did not exit from the requested SIGKILL", exitErr)
			}
		} else if exitErr != nil {
			t.Fatal("recovery owner did not exit cleanly", exitErr)
		}
		owner = nil
		if kill && mounted() {
			if e := exec.Command("fusermount3", "-uz", filepath.Join(base, "mnt")).Run(); e != nil {
				t.Fatal("detach stale mount after exact owner SIGKILL", e)
			}
		}
		if mounted() {
			t.Fatal("test mount remains after owner termination")
		}
		if err := v116Receipt(base, phase+"-owner-exit.json", map[string]any{"killed": kill, "exit": "terminal", "mount_absent": true}); err != nil {
			t.Fatal("owner terminal receipt", err)
		}
	}

	var stock *exec.Cmd
	var stockDone chan error
	var stockLog *os.File
	startStock := func(verify bool, dir string) {
		t.Helper()
		args := []string{"-M", "-g", filepath.Join(base, "config"), "-w", filepath.Join(base, "mnt"), "-p", "51547", "-f", callback}
		if verify {
			args = append(args, "-v")
		}
		args = append(args, torrent)
		stock = exec.CommandContext(ctx, "transmission-cli", args...)
		stock.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "http_proxy=", "https_proxy=", "all_proxy=", "NO_PROXY=127.0.0.1,localhost")
		var e error
		stockLog, e = os.OpenFile(filepath.Join(base, dir+"-transmission.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal("private stock log unavailable", e)
		}
		stock.Stdout, stock.Stderr = stockLog, stockLog
		if e = stock.Start(); e != nil {
			stockLog.Close()
			t.Fatal("stock Transmission start failed", e)
		}
		stockDone = make(chan error, 1)
		cmd, done := stock, stockDone
		go func() { e := cmd.Wait(); _ = stockLog.Close(); done <- e }()
	}
	waitStock := func(signal os.Signal, killed bool) {
		t.Helper()
		if stock == nil {
			t.Fatal("stock client process missing")
		}
		cmd, done := stock, stockDone
		if signal != nil {
			if err := cmd.Process.Signal(signal); err != nil {
				t.Fatal("signal exact stock client", err)
			}
		}
		select {
		case e := <-done:
			if killed {
				exit, ok := e.(*exec.ExitError)
				ws, good := syscall.WaitStatus(0), false
				if ok {
					ws, good = exit.Sys().(syscall.WaitStatus)
				}
				if !good || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
					t.Fatal("stock client did not exit from the requested SIGKILL", e)
				}
			} else if e != nil {
				t.Fatal("resumed stock Transmission failed", e)
			}
		case <-ctx.Done():
			t.Fatal("exact stock client termination unconfirmed")
		case <-time.After(20 * time.Second):
			t.Fatal("exact stock client did not terminate")
		}
		stock = nil
	}
	t.Cleanup(func() {
		if stock != nil {
			_ = stock.Process.Kill()
			select {
			case <-stockDone:
			case <-time.After(5 * time.Second):
				t.Error("owned stock client remains live; preserve scope")
			}
		}
		if owner != nil {
			_ = owner.cmd.Process.Kill()
			select {
			case <-owner.done:
			case <-time.After(5 * time.Second):
				t.Error("owned FUSE owner remains live; preserve scope")
			}
			if mounted() {
				_ = exec.Command("fusermount3", "-uz", filepath.Join(base, "mnt")).Run()
			}
		}
		gate.release()
	})

	startedAt := time.Now()
	startOwner(false, "owner-initial")
	startStock(false, "client-first")
	var partial v116Manifest
	ready := false
	for i := 0; i < 450; i++ {
		if _, e := os.Stat(complete); e == nil {
			t.Fatal("stock client completed before the crash boundary")
		}
		m, e := v116Snapshot(filepath.Join(base, "state"))
		if e == nil && len(m.Blocks) >= 2 && gate.count() == v116Bytes/2 {
			partial, ready = m, true
			break
		}
		select {
		case e := <-stockDone:
			stock = nil
			t.Fatal("stock client exited before the crash boundary", e)
		case e := <-owner.done:
			owner = nil
			t.Fatal("FUSE owner exited before the crash boundary", e)
		case <-ctx.Done():
			t.Fatal("partial transfer boundary deadline")
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !ready {
		t.Fatalf("partial provider-backed state unavailable: blocks=%d seed_bytes=%d", len(partial.Blocks), gate.count())
	}
	if err = stock.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal("freeze exact stock client before crash cut", err)
	}
	quiescent := false
	for i := 0; i < 450; i++ {
		m, e := v116Snapshot(filepath.Join(base, "state"))
		pending, pe := sdk.ListSandboxPendingUploads(root, filepath.Join(base, "journal"))
		if e == nil && pe == nil && m.Pending == nil && len(pending) == 0 && len(m.Blocks) >= 2 {
			time.Sleep(500 * time.Millisecond)
			fresh, fe := v116Snapshot(filepath.Join(base, "state"))
			if fe == nil && fresh.Seq == m.Seq && fresh.Pending == nil {
				partial, quiescent = fresh, true
				break
			}
		}
		select {
		case e := <-owner.done:
			owner = nil
			t.Fatal("FUSE owner exited before the simultaneous crash", e)
		case <-ctx.Done():
			t.Fatal("durable source boundary deadline")
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !quiescent {
		t.Fatal("stable, receipt-backed source state not established; preserve scope")
	}
	if len(partial.Blocks) < 2 || len(partial.Records) == 0 || partial.Pending != nil {
		t.Fatal("dual-crash boundary lacks committed and staged source state")
	}
	if err = v116Receipt(base, "dual-crash.json", map[string]any{
		"root": root, "source_sha256": expectedSHA, "client_pid": stock.Process.Pid,
		"owner_pid": owner.cmd.Process.Pid, "committed_blocks": len(partial.Blocks),
		"staged_records": len(partial.Records), "seed_body_bytes": gate.count(),
		"pending_source_intent": false, "gc": false, "purge": false,
	}); err != nil {
		t.Fatal("durable dual-crash boundary receipt unavailable")
	}
	if err = stock.Process.Kill(); err != nil {
		t.Fatal("signal exact stock client", err)
	}
	if err = owner.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Fatal("signal exact FUSE owner", err)
	}
	waitStock(nil, true)
	stopOwner(true, "dual-crash")
	for i := 0; i < 100 && gate.active.Load() != 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if gate.active.Load() != 0 {
		t.Fatal("webseed requests remain active after both exact processes exited")
	}
	crashBudget, err := v116ReadBudgetState(filepath.Join(base, "state", "transfer-budget.json"))
	if err != nil || crashBudget.Scope != root || crashBudget.MaximumBytes != v116Transfer {
		t.Fatal("original cumulative provider ledger unavailable", err)
	}
	if v116Receipt(base, "crash-terminal.json", map[string]any{
		"client_sigkill": true, "owner_sigkill": true, "both_exit_confirmed": true,
		"mount_absent": true, "reserved_bytes": crashBudget.ReservedBytes,
		"operations": crashBudget.AttemptedOps,
	}) != nil {
		t.Fatal("terminal dual-crash receipt unavailable")
	}

	startOwner(true, "owner-recovery-ro")
	afterOpen, err := v116Snapshot(filepath.Join(base, "state"))
	if err != nil || afterOpen.Pending != nil || afterOpen.VolumeID != partial.VolumeID || afterOpen.Size != partial.Size ||
		afterOpen.Seq != partial.Seq || !bytes.Equal(mustJSON(afterOpen.Blocks), mustJSON(partial.Blocks)) ||
		!bytes.Equal(mustJSON(afterOpen.Retired), mustJSON(partial.Retired)) ||
		!bytes.Equal(mustJSON(afterOpen.Records), mustJSON(partial.Records)) {
		t.Fatal("read-only recovery changed durable source identity", err)
	}
	actual, err := os.Open(filepath.Join(base, "mnt", "LiveV116", "payload.bin"))
	if err != nil {
		t.Fatal("recovered partial file unavailable", err)
	}
	seedFile, err := os.Open(source)
	if err != nil {
		actual.Close()
		t.Fatal("independent seed unavailable", err)
	}
	verifyRange := func(offset int64, size int) {
		t.Helper()
		want, got := make([]byte, size), make([]byte, size)
		if _, e := seedFile.ReadAt(want, offset); e != nil {
			t.Fatal("seed range read failed", e)
		}
		if _, e := actual.ReadAt(got, offset); e != nil || !bytes.Equal(got, want) {
			t.Fatalf("recovered source bytes differ at offset=%d size=%d: %v", offset, size, e)
		}
	}
	for index := range partial.Blocks {
		i, e := strconv.ParseInt(index, 10, 64)
		if e != nil || i < 0 || i*v116Block+v116Block > partial.Size {
			t.Fatal("invalid durable block index", index, e)
		}
		verifyRange(i*v116Block, int(v116Block))
	}
	for _, record := range partial.Records {
		verifyRange(record.Block*v116Block+record.Offset, int(record.Length))
	}
	if err = errors.Join(actual.Close(), seedFile.Close()); err != nil {
		t.Fatal("partial recovery file close failed", err)
	}
	if write, e := os.OpenFile(filepath.Join(base, "mnt", "LiveV116", "payload.bin"), os.O_WRONLY, 0); !errors.Is(e, syscall.EROFS) {
		if write != nil {
			write.Close()
		}
		t.Fatal("GET-only recovery mount permits writes", e)
	}
	readBudget, err := v116ReadBudgetState(filepath.Join(base, "state", "transfer-budget.json"))
	if err != nil || readBudget.ReservedBytes <= crashBudget.ReservedBytes || readBudget.AttemptedOps <= crashBudget.AttemptedOps || readBudget.ReservedBytes > v116Transfer {
		t.Fatal("cold recovery did not retain and advance the original bounded ledger", err)
	}
	stopOwner(false, "recovery-ro")
	if v116Receipt(base, "readonly-recovery.json", map[string]any{
		"provider_identities_unchanged": true, "verified_blocks": len(partial.Blocks),
		"verified_staged_records": len(partial.Records), "eroffs": true,
		"ledger_before": crashBudget.ReservedBytes, "ledger_after": readBudget.ReservedBytes,
	}); err != nil {
		t.Fatal("GET-only recovery receipt unavailable")
	}

	gate.release()
	startOwner(false, "owner-resume")
	startStock(true, "client-resume")
	finished := false
resumeWait:
	for i := 0; i < 900; i++ {
		if _, e := os.Stat(complete); e == nil {
			finished = true
			break
		}
		select {
		case e := <-stockDone:
			stock = nil
			t.Fatal("resumed stock client exited before its completion callback", e)
		case e := <-owner.done:
			owner = nil
			t.Fatal("resumed FUSE owner exited during transfer", e)
		case <-ctx.Done():
			break resumeWait
		case <-time.After(500 * time.Millisecond):
		}
	}
	if !finished {
		t.Fatal("resumed stock Transmission did not complete; preserve all state")
	}
	waitStock(os.Interrupt, false)
	file, err := os.OpenFile(filepath.Join(base, "mnt", "LiveV116", "payload.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal("completed provider-backed file unavailable", err)
	}
	if err = errors.Join(file.Sync(), file.Close()); err != nil {
		t.Fatal("completed source fsync failed", err)
	}
	verifyFull := func() {
		t.Helper()
		f, e := os.Open(filepath.Join(base, "mnt", "LiveV116", "payload.bin"))
		if e != nil {
			t.Fatal("cold source open failed", e)
		}
		digest := sha256.New()
		count, e := io.CopyBuffer(digest, io.LimitReader(f, v116Bytes+1), make([]byte, 32<<10))
		e = errors.Join(e, f.Close())
		if e != nil || count != v116Bytes || hex.EncodeToString(digest.Sum(nil)) != expectedSHA {
			t.Fatal("completed source SHA-256 mismatch", e, count)
		}
	}
	verifyFull()
	stopOwner(false, "resume-rw")
	finalSource, err := v116Snapshot(filepath.Join(base, "state"))
	if err != nil || finalSource.Pending != nil || finalSource.Size != v116Bytes || len(finalSource.Blocks) > int(v116Bytes/v116Block) {
		t.Fatal("completed source manifest unavailable", err)
	}
	for index, ref := range partial.Blocks {
		if finalSource.Blocks[index] != ref {
			t.Fatal("pre-crash immutable block identity changed after resume", index)
		}
	}
	startOwner(true, "owner-final-ro")
	verifyFull()
	if write, e := os.OpenFile(filepath.Join(base, "mnt", "LiveV116", "payload.bin"), os.O_WRONLY, 0); !errors.Is(e, syscall.EROFS) {
		if write != nil {
			write.Close()
		}
		t.Fatal("final cold read-only mount permits writes", e)
	}
	stopOwner(false, "final-ro")
	finalBudget, err := v116ReadBudgetState(filepath.Join(base, "state", "transfer-budget.json"))
	if err != nil || finalBudget.ReservedBytes <= readBudget.ReservedBytes || finalBudget.ReservedBytes > v116Transfer || finalBudget.MaximumBytes != v116Transfer {
		t.Fatal("final ledger state is missing, reset, or over ceiling", err)
	}
	quotaAfter, err := quotaStore.ReadQuota(ctx)
	if err != nil {
		t.Fatal("post-test provider quota observation failed")
	}
	result := map[string]any{
		"root": root, "source_bytes": v116Bytes, "source_sha256": expectedSHA,
		"plan_sha256":             hex.EncodeToString(planSHA[:]),
		"pre_crash_blocks_reused": len(partial.Blocks), "pre_crash_records_verified": len(partial.Records),
		"ledger_bytes": finalBudget.ReservedBytes, "ledger_operations": finalBudget.AttemptedOps,
		"quota_before_available": quotaBefore, "quota_after_available": quotaAfter.AvailableBytes,
		"gc": false, "purge": false,
		"all_owned_processes_terminal": true, "test_mount_absent": true,
		"elapsed_seconds": int64(time.Since(startedAt).Seconds()),
	}
	if err = v116Receipt(base, "result.json", result); err != nil {
		t.Fatal("terminal live dual-crash result receipt unavailable", err)
	}
	t.Logf("V116_LIVE_TRANSMISSION_OWNER_DUAL_SIGKILL_READONLY_RECOVERY_RESUME_PASS plan_sha256=%s bytes=%d sha256=%s reused_blocks=%d staged_records=%d ledger_bytes=%d ops=%d", hex.EncodeToString(planSHA[:]), v116Bytes, expectedSHA, len(partial.Blocks), len(partial.Records), finalBudget.ReservedBytes, finalBudget.AttemptedOps)
}

func v116ReadBudgetState(path string) (chunkfs.TransferBudgetStats, error) {
	var state chunkfs.TransferBudgetStats
	p, err := os.ReadFile(path)
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(p, &state)
	return state, err
}

func mustJSON(value any) []byte {
	p, _ := json.Marshal(value)
	return p
}
