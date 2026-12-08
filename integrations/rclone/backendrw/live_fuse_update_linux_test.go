//go:build linux

package backendrw

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backend"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type v125CacheStats struct {
	UploadsQueued     int  `json:"uploadsQueued"`
	UploadsInProgress int  `json:"uploadsInProgress"`
	ErroredFiles      int  `json:"erroredFiles"`
	OutOfSpace        bool `json:"outOfSpace"`
}

// Only the normal native plugin/host touches FUSE. This test does not kill
// its standalone mount on failure; inspect the same runtime, never reset.
func TestV125RealNativeFUSEReplacement(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_FUSE_UPDATE") != "1" {
		t.Skip("explicit real FUSE Update opt-in")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("explicit live write approval required")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v125_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("unique v125 scope required")
	}
	const base = "/data/v125-fuse"
	const token = "/run/sberdisk/token.json"
	const config = "/run/sberdisk/rclone.conf"
	const cli = "/opt/rclone/rclone-host"
	if os.Mkdir(base, 0700) != nil {
		t.Fatal("one-use fixture exists or unavailable; inspect, no reset")
	}
	journal, cache, mnt := filepath.Join(base, "journal"), filepath.Join(base, "cache"), filepath.Join(base, "mnt")
	for _, p := range []string{journal, cache, mnt} {
		if os.Mkdir(p, 0700) != nil {
			t.Fatal("private fixture directories unavailable")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	write := func(name string, value any) {
		t.Helper()
		f, e := os.OpenFile(filepath.Join(base, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal("exclusive fixture receipt unavailable")
		}
		e = json.NewEncoder(f).Encode(value)
		if errors.Join(e, f.Sync(), f.Close()) != nil {
			t.Fatal("fixture receipt durability")
		}
	}
	client, err := sdk.New(backend.TokenFile{Path: token})
	if err != nil {
		t.Fatal("private service client unavailable")
	}
	if client.ProfileReachable(ctx) != nil {
		t.Fatal("verified-TLS service authorization failed")
	}
	quota := func() int64 {
		t.Helper()
		p, e := client.QuoteRaw(ctx)
		if e != nil {
			t.Fatal("read-only quota unavailable")
		}
		var q struct{ All, Used struct{ Bytes int64 } }
		if json.Unmarshal(p, &q) != nil || q.All.Bytes <= q.Used.Bytes {
			t.Fatal("quota response rejected")
		}
		return q.All.Bytes - q.Used.Bytes
	}
	before := quota()
	old, newBytes := make([]byte, (128<<10)+11), make([]byte, (96<<10)+29)
	if _, err = rand.Read(old); err != nil {
		t.Fatal(err)
	}
	if _, err = rand.Read(newBytes); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string][]byte{"old.bin": old, "new.bin": newBytes} {
		if os.WriteFile(filepath.Join(base, name), p, 0600) != nil {
			t.Fatal("private independent source save")
		}
	}
	oldSHA, newSHA := sha256.Sum256(old), sha256.Sum256(newBytes)
	write("receipt.json", map[string]any{"root": root, "old_bytes": len(old), "new_bytes": len(newBytes), "old_sha256": hex.EncodeToString(oldSHA[:]), "new_sha256": hex.EncodeToString(newSHA[:]), "quota_before": before})
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal("journal-gated root writer unavailable")
	}
	if _, err = writer.CreateSandboxRoot(ctx); err != nil {
		t.Fatal("one-use scope creation failed; no retry")
	}
	ini := fmt.Sprintf("[rw]\ntype = sberdisk_rw_test\ntoken_file = %s\nsandbox_root = %s\njournal_dir = %s\nvfs_cache_dir = %s\nreplace_with_backup = true\n\n[ro]\ntype = sberdisk\ntoken_file = %s\n", token, root, journal, cache, token)
	if os.WriteFile(config, []byte(ini), 0600) != nil {
		t.Fatal("private config unavailable")
	}
	common := []string{"--config", config, "--cache-dir", cache, "--retries", "1", "--low-level-retries", "1", "--transfers", "1", "--checkers", "1", "--stats", "0"}
	command := func(name string, args ...string) {
		t.Helper()
		log, e := os.OpenFile(filepath.Join(base, name+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal("private CLI log unavailable")
		}
		defer log.Close()
		cmd := exec.CommandContext(ctx, cli, append(append([]string{}, common...), args...)...)
		cmd.Env = append(os.Environ(), "RCLONE_PLUGIN_PATH=/opt/rclone")
		cmd.Stdout, cmd.Stderr = log, log
		if cmd.Run() != nil {
			t.Fatal("CLI stage failed; inspect same private log", name)
		}
	}
	command("mkdir", "mkdir", "rw:case")
	command("seed", "copyto", filepath.Join(base, "old.bin"), "rw:case/payload.bin")
	t.Log("V125_REAL_NATIVE_CLI_SOURCE_READY")
	var pass [32]byte
	if _, err = rand.Read(pass[:]); err != nil {
		t.Fatal(err)
	}
	password := hex.EncodeToString(pass[:])
	// Kept only in tmpfs for same-process inspection if the controller must
	// continue after a timeout; never print its value or put it in argv.
	credentials, _ := json.Marshal(map[string]string{"user": "v125-local", "password": password})
	if os.WriteFile("/run/sberdisk/v125-rc.json", credentials, 0600) != nil {
		t.Fatal("private local RC credentials unavailable")
	}
	rcClient := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer rcClient.CloseIdleConnections()
	var mount *exec.Cmd
	var done chan error
	mounted := false
	success := false
	t.Cleanup(func() {
		if !success && mount != nil {
			t.Logf("V125_INSPECT_SAME_RUNTIME_PID pid=%d kernel_mount_observed=%t; no automatic kill/restart/reset", mount.Process.Pid, mounted)
		}
	})
	start := func(name, remote, mode string, readOnly bool) (string, string) {
		t.Helper()
		listener, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal("loopback RC allocation failed")
		}
		addr := listener.Addr().String()
		listener.Close()
		log, e := os.OpenFile(filepath.Join(base, name+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal("mount log unavailable")
		}
		t.Cleanup(func() { log.Close() })
		args := append(append([]string{}, common...), "mount", remote, mnt, "--vfs-cache-mode", mode, "--vfs-write-back", "5s", "--vfs-cache-max-size", "32M", "--vfs-cache-poll-interval", "1s", "--buffer-size", "0", "--dir-cache-time", "1s", "--attr-timeout", "100ms", "--poll-interval", "0", "--rc", "--rc-addr", addr)
		if readOnly {
			args = append(args, "--read-only")
		}
		// Independent child: failure keeps this exact mount available for
		// inspection instead of implicitly killing an uncertain upload.
		mount = exec.Command(cli, args...)
		mount.Env = append(os.Environ(), "RCLONE_PLUGIN_PATH=/opt/rclone", "RCLONE_RC_USER=v125-local", "RCLONE_RC_PASS="+password)
		mount.Stdout, mount.Stderr = log, log
		if mount.Start() != nil {
			t.Fatal("mount child start failed")
		}
		done = make(chan error, 1)
		cmd, ch := mount, done
		go func() { ch <- cmd.Wait() }()
		write(name+"-runtime.json", map[string]any{"pid": mount.Process.Pid, "rc_loopback": addr, "read_only": readOnly})
		for i := 0; i < 300; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				mounted = true
				id, e := exec.Command("findmnt", "-n", "-o", "ID", "--target", mnt).Output()
				if e != nil {
					t.Fatal("kernel mount identity unavailable")
				}
				return addr, string(bytes.TrimSpace(id))
			}
			select {
			case <-done:
				t.Fatal("same mount process terminated before readiness; inspect log")
			case <-ctx.Done():
				t.Fatal("same mount readiness deadline; inspect, no restart")
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatal("same mount readiness unproven; inspect, no restart")
		return "", ""
	}
	stop := func() {
		t.Helper()
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("same mount unmount failed")
		}
		select {
		case e := <-done:
			if e != nil {
				t.Fatal("same mount did not exit cleanly")
			}
			mounted = false
		case <-time.After(30 * time.Second):
			t.Fatal("same mount exit not confirmed; inspect, no replacement")
		}
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			t.Fatal("kernel mount still present after process exit")
		}
	}
	stats := func(addr string) (*v125CacheStats, error) {
		req, e := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+"/vfs/stats", strings.NewReader("{}"))
		if e != nil {
			return nil, e
		}
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth("v125-local", password)
		res, e := rcClient.Do(req)
		if e != nil {
			return nil, e
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, errors.New("RC stats rejected")
		}
		var value struct {
			DiskCache *v125CacheStats `json:"diskCache"`
		}
		e = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&value)
		return value.DiskCache, e
	}
	addr, rwID := start("rw-mount", "rw:", "full", false)
	rwPID := mount.Process.Pid
	rcReady := false
	for i := 0; i < 40; i++ {
		if s, e := stats(addr); e == nil && s != nil {
			rcReady = true
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !rcReady {
		t.Fatal("authenticated RC stats unavailable before FUSE write; inspect same mount")
	}
	mountedFile := filepath.Join(mnt, "case", "payload.bin")
	readCompare := func(file string, want []byte) {
		t.Helper()
		f, e := os.Open(file)
		if e != nil {
			t.Fatal("mounted open failed")
		}
		p, e := io.ReadAll(io.LimitReader(f, int64(len(want))+1))
		ce := f.Close()
		if e != nil || ce != nil || !bytes.Equal(p, want) {
			t.Fatal("mounted bytes differ from independent fixture")
		}
	}
	readCompare(mountedFile, old)
	write("write-started.json", map[string]any{"mount_id": rwID, "truncate_to_bytes": len(newBytes), "non_atomic_backend": true})
	f, err := os.OpenFile(mountedFile, os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal("FUSE write-open failed")
	}
	if n, e := f.Write(newBytes); e != nil || n != len(newBytes) {
		f.Close()
		t.Fatal("FUSE write failed")
	}
	if f.Sync() != nil || f.Close() != nil {
		t.Fatal("FUSE fsync/close failed")
	}
	readCompare(mountedFile, newBytes)
	t.Log("V125_REAL_FUSE_TRUNCATE_WRITE_LOCAL_READ_PASS_WAITING_REMOTE_WRITEBACK")
	sawUpload, clean := false, false
	var finalStats v125CacheStats
	for i := 0; i < 240; i++ {
		s, e := stats(addr)
		if e == nil && s != nil {
			if s.UploadsQueued > 0 || s.UploadsInProgress > 0 {
				sawUpload = true
			}
			if s.ErroredFiles > 0 || s.OutOfSpace {
				t.Fatal("VFS reports failed writeback; inspect retained mount/journal")
			}
			if sawUpload && s.UploadsQueued == 0 && s.UploadsInProgress == 0 {
				markers, e := sdk.ListSandboxPendingUploads(root, journal)
				plans, _ := filepath.Glob(filepath.Join(journal, "*.replacement"))
				if e == nil && len(markers) == 0 && len(plans) == 1 {
					p, e := os.ReadFile(plans[0])
					var state struct{ Phase string }
					if e == nil && json.Unmarshal(p, &state) == nil && state.Phase == "complete" {
						clean = true
						finalStats = *s
						break
					}
				}
			}
		}
		select {
		case <-done:
			t.Fatal("same RW mount ended before proof; no restart")
		case <-ctx.Done():
			t.Fatal("writeback deadline; inspect same mount")
		case <-time.After(time.Second):
		}
	}
	if !clean {
		t.Fatal("writeback completion not proved; retain same mount")
	}
	write("writeback.json", map[string]any{"observed_active_queue": sawUpload, "stats": finalStats, "same_mount_id": rwID})
	t.Log("V125_REAL_VFS_QUEUE_DRAINED_SDK_REPLACEMENT_COMPLETE")
	stop()
	_, roID := start("cold-ro-mount", "ro:"+strings.TrimPrefix(root, "/")+"/case", "off", true)
	// Kernel mount IDs can be immediately recycled after unmount. The
	// writer was reaped above; a different process plus cache=off proves
	// fresh userspace state without assuming monotonic kernel IDs.
	if mount.Process.Pid == rwPID {
		t.Fatal("cold RO process identity not distinct")
	}
	write("mount-lifetimes.json", map[string]any{"writer_pid": rwPID, "ro_pid": mount.Process.Pid, "rw_mount_id": rwID, "ro_mount_id": roID, "kernel_mount_id_reused": rwID == roID, "writer_reaped_before_ro": true})
	readCompare(filepath.Join(mnt, "payload.bin"), newBytes)
	entries, e := os.ReadDir(mnt)
	if e != nil || len(entries) != 2 {
		t.Fatal("cold cloud namespace does not contain exactly target and backup")
	}
	backup := ""
	for _, e := range entries {
		if regexp.MustCompile(`^\.go-sberdisk-previous-[a-f0-9]{64}\.bin$`).MatchString(e.Name()) {
			backup = e.Name()
		}
	}
	if backup == "" {
		t.Fatal("cold cloud backup missing")
	}
	readCompare(filepath.Join(mnt, backup), old)
	blocked, e := os.OpenFile(filepath.Join(mnt, "payload.bin"), os.O_WRONLY, 0600)
	if blocked != nil {
		blocked.Close()
	}
	if !errors.Is(e, syscall.EROFS) {
		t.Fatal("cold mount is not kernel read-only")
	}
	stop()
	after := quota()
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	write("result.json", map[string]any{"actual_rclone_fuse": true, "observed_vfs_writeback": true, "vfs_queue_empty": true, "replacement_complete": true, "cold_ro_new_bytes_match": true, "cold_ro_backup_bytes_match": true, "kernel_ro_erofs": true, "old_bytes": len(old), "new_bytes": len(newBytes), "old_sha256": hex.EncodeToString(oldSHA[:]), "new_sha256": hex.EncodeToString(newSHA[:]), "quota_before": before, "quota_after": after, "expected_stored_bytes": len(old) + len(newBytes), "memory_peak_bytes": string(peak), "deletion_stages": 0})
	success = true
	t.Log("V125_REAL_NATIVE_FUSE_UPDATE_COLD_RO_NEW_AND_BACKUP_BYTES_PASS_NO_DELETE")
}

// Complete the first attempt's already-running cold RO mount without
// replaying any writes. The first harness stopped on an invalid mount-ID
// monotonicity assertion after successful writeback and a clean RW exit.
func TestV125VerifyRetainedColdROMount(t *testing.T) {
	if os.Getenv("SBERDISK_V125_VERIFY_RO") != "1" {
		t.Skip("explicit same-fixture read-only verification")
	}
	const base = "/data/v125-fuse"
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v125_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact existing v125 scope required")
	}
	load := func(name string, out any) {
		t.Helper()
		p, e := os.ReadFile(filepath.Join(base, name))
		if e != nil || json.Unmarshal(p, out) != nil {
			t.Fatal("existing private receipt unavailable", name)
		}
	}
	var receipt struct {
		Root        string `json:"root"`
		QuotaBefore int64  `json:"quota_before"`
		OldSHA      string `json:"old_sha256"`
		NewSHA      string `json:"new_sha256"`
	}
	load("receipt.json", &receipt)
	if receipt.Root != root {
		t.Fatal("scope receipt differs")
	}
	var rw, ro struct {
		PID      int  `json:"pid"`
		ReadOnly bool `json:"read_only"`
	}
	load("rw-mount-runtime.json", &rw)
	load("cold-ro-mount-runtime.json", &ro)
	if rw.PID <= 0 || ro.PID <= 0 || rw.PID == ro.PID || rw.ReadOnly || !ro.ReadOnly {
		t.Fatal("fresh RO process not proven")
	}
	if _, e := os.Stat(fmt.Sprintf("/proc/%d", rw.PID)); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("original writer process still present; inspect, no restart")
	}
	args, e := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", ro.PID))
	if e != nil {
		t.Fatal("same retained RO process unavailable")
	}
	joined := string(args)
	if !strings.Contains(joined, "ro:"+strings.TrimPrefix(root, "/")+"/case\x00") || !strings.Contains(joined, "--vfs-cache-mode\x00off\x00") || !strings.Contains(joined, "--read-only\x00") {
		t.Fatal("retained mount is not the expected cold RO command")
	}
	var writeback struct {
		Observed bool           `json:"observed_active_queue"`
		Stats    v125CacheStats `json:"stats"`
	}
	load("writeback.json", &writeback)
	if !writeback.Observed || writeback.Stats.UploadsQueued != 0 || writeback.Stats.UploadsInProgress != 0 || writeback.Stats.ErroredFiles != 0 || writeback.Stats.OutOfSpace {
		t.Fatal("original writeback completion not proven")
	}
	start, e := os.OpenFile(filepath.Join(base, "ro-verification-started.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal("one-use RO verifier exists; inspect, no reset")
	}
	start.WriteString(`{"cloud_reads_only":true}`)
	start.Sync()
	start.Close()
	mnt := filepath.Join(base, "mnt")
	if exec.Command("mountpoint", "-q", mnt).Run() != nil {
		t.Fatal("same RO mount unavailable")
	}
	old, e := os.ReadFile(filepath.Join(base, "old.bin"))
	if e != nil {
		t.Fatal("independent old source missing")
	}
	newBytes, e := os.ReadFile(filepath.Join(base, "new.bin"))
	if e != nil {
		t.Fatal("independent new source missing")
	}
	oldHash, newHash := sha256.Sum256(old), sha256.Sum256(newBytes)
	if hex.EncodeToString(oldHash[:]) != receipt.OldSHA || hex.EncodeToString(newHash[:]) != receipt.NewSHA {
		t.Fatal("independent sources differ from original pre-write receipt")
	}
	compare := func(file string, want []byte) {
		t.Helper()
		f, e := os.Open(file)
		if e != nil {
			t.Fatal("cold mounted open failed")
		}
		p, e := io.ReadAll(io.LimitReader(f, int64(len(want))+1))
		ce := f.Close()
		if e != nil || ce != nil || !bytes.Equal(p, want) {
			t.Fatal("cold mounted bytes differ")
		}
	}
	compare(filepath.Join(mnt, "payload.bin"), newBytes)
	items, e := os.ReadDir(mnt)
	if e != nil || len(items) != 2 {
		t.Fatal("unexpected cold cloud namespace")
	}
	backup := ""
	for _, item := range items {
		if regexp.MustCompile(`^\.go-sberdisk-previous-[a-f0-9]{64}\.bin$`).MatchString(item.Name()) {
			backup = item.Name()
		}
	}
	if backup == "" {
		t.Fatal("retained old backup missing")
	}
	compare(filepath.Join(mnt, backup), old)
	f, e := os.OpenFile(filepath.Join(mnt, "payload.bin"), os.O_WRONLY, 0600)
	if f != nil {
		f.Close()
	}
	if !errors.Is(e, syscall.EROFS) {
		t.Fatal("retained RO mount does not return EROFS")
	}
	if exec.Command("fusermount3", "-u", mnt).Run() != nil {
		t.Fatal("same RO mount unmount failed")
	}
	terminal := false
	for i := 0; i < 100; i++ {
		p, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", ro.PID))
		if errors.Is(e, os.ErrNotExist) {
			terminal = true
			break
		}
		if e == nil {
			at := bytes.LastIndex(p, []byte(") "))
			if at >= 0 && at+2 < len(p) && (p[at+2] == 'Z' || p[at+2] == 'X') {
				terminal = true
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !terminal || exec.Command("mountpoint", "-q", mnt).Run() == nil {
		t.Fatal("same RO mount termination unproven")
	}
	client, e := sdk.New(backend.TokenFile{Path: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal("read-only quota client unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, e := client.QuoteRaw(ctx)
	if e != nil {
		t.Fatal("read-only final quota unavailable")
	}
	var q struct{ All, Used struct{ Bytes int64 } }
	if json.Unmarshal(p, &q) != nil {
		t.Fatal("quota JSON rejected")
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	result := map[string]any{"actual_rclone_fuse": true, "initial_harness_exit": 1, "initial_failure": "kernel_mount_id_reused", "writeback_queue_empty": true, "cold_ro_new_bytes_match": true, "cold_ro_backup_bytes_match": true, "kernel_ro_erofs": true, "no_write_replay": true, "writer_process_exited": true, "fresh_ro_process": true, "ro_process_terminal": terminal, "old_bytes": len(old), "new_bytes": len(newBytes), "quota_before": receipt.QuotaBefore, "quota_after": q.All.Bytes - q.Used.Bytes, "expected_stored_bytes": len(old) + len(newBytes), "memory_peak_bytes": strings.TrimSpace(string(peak)), "deletion_stages": 0}
	f, e = os.OpenFile(filepath.Join(base, "ro-verification-result.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal("exclusive RO result unavailable")
	}
	e = json.NewEncoder(f).Encode(result)
	if errors.Join(e, f.Sync(), f.Close()) != nil {
		t.Fatal("RO result durability")
	}
	t.Log("V125_RETAINED_COLD_RO_NEW_BACKUP_BYTES_EROFS_AND_TERMINAL_PASS_NO_WRITE_REPLAY")
}
