//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// No credentials are provisioned directly: both good JWTs must arrive
// through the native Windows mTLS agent via the production remote-pull CLI.
// It uses an exact local snapshot of v116's namespace/ledger, with the
// original volume attached read-only. No cloud data is created; FUSE is ro.
func TestV118RealMountedTokenRotationFromWindowsAgent(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_MOUNT_AUTH_TEST") != "1" {
		t.Skip("explicit read-only mounted-auth test opt-in required")
	}
	runMountedTokenRotation(t, 118, false)
}

func TestV119AutomaticAgentAndWatcherMountedRecovery(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_AUTO_AUTH_TEST") != "1" {
		t.Skip("explicit automatic agent/watcher opt-in required")
	}
	runMountedTokenRotation(t, 119, true)
}

func TestV120ServerRejectedAgentAndWatcherMountedRecovery(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_REJECTED_AGENT_TEST") != "1" {
		t.Skip("explicit server-rejected PC candidate opt-in required")
	}
	runMountedTokenRotation(t, 120, true)
}

func runMountedTokenRotation(t *testing.T, version int, automatic bool) {
	root := os.Getenv("SBERDISK_AUTH_READ_SCOPE")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v116_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact existing own v116 scope required")
	}
	base := fmt.Sprintf("/data/v%d-auth", version)
	const token = "/run/sberdisk/consumer-token.json"
	state := fmt.Sprintf("/data/v%d-snapshot-state", version)
	journal := fmt.Sprintf("/data/v%d-snapshot-journal", version)
	const block int64 = 256 << 10
	const capBytes int64 = 150_000_000
	const maxFile int64 = 16 << 20
	if os.Mkdir(base, 0700) != nil {
		t.Fatal("one-use mounted-auth run exists or unavailable; inspect, no reset")
	}
	if _, err := os.Lstat(token); !os.IsNotExist(err) {
		t.Fatal("consumer state already exists; no reset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	endpoint := os.Getenv("SBERDISK_WINDOWS_AGENT_ENDPOINT")
	cli := fmt.Sprintf("/opt/sberdisk/sberdisk-auth-v%d-linux-amd64", version)
	pull := func(name string) error {
		cmd := exec.CommandContext(ctx, cli, "auth", "remote-pull", "--endpoint", endpoint, "--server-name", name, "--ca", "/run/sberdisk/pki/ca.crt", "--cert", "/run/sberdisk/pki/client.crt", "--key", "/run/sberdisk/pki/client.key", "--token-file", token)
		_, err := cmd.CombinedOutput()
		return err
	}
	if pull("wrong.test") == nil {
		t.Fatal("consumer accepted the wrong Windows agent identity")
	}
	if _, err := os.Lstat(token); !os.IsNotExist(err) {
		t.Fatal("failed TLS identity check created consumer credentials")
	}
	var watcher *exec.Cmd
	var watchDone chan error
	var watchLog *os.File
	t.Cleanup(func() {
		if watcher != nil {
			_ = watcher.Process.Signal(os.Interrupt)
			select {
			case <-watchDone:
			case <-time.After(20 * time.Second):
				t.Error("same remote watcher still active; no replacement")
			}
		}
		if watchLog != nil {
			_ = watchLog.Close()
		}
	})
	if automatic {
		var err error
		watchLog, err = os.OpenFile(filepath.Join(base, "watcher.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		watcher = exec.CommandContext(ctx, cli, "auth", "remote-watch", "--endpoint", endpoint, "--server-name", "agent.test", "--ca", "/run/sberdisk/pki/ca.crt", "--cert", "/run/sberdisk/pki/client.crt", "--key", "/run/sberdisk/pki/client.key", "--token-file", token, "--interval", "90s", "--attempt-timeout", "45s")
		watcher.Stdout, watcher.Stderr = watchLog, watchLog
		if watcher.Start() != nil {
			t.Fatal("periodic consumer start failed")
		}
		watchDone = make(chan error, 1)
		cmd, done := watcher, watchDone
		go func() { done <- cmd.Wait() }()
		ready := false
		for i := 0; i < 600; i++ {
			if _, err := os.Stat(token); err == nil {
				ready = true
				break
			}
			select {
			case <-watchDone:
				watcher = nil
				t.Fatal("same watcher ended before initial token")
			default:
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !ready {
			t.Fatal("watcher did not establish initial validated token")
		}
	} else if pull("agent.test") != nil {
		t.Fatal("native Windows mTLS credential pull failed")
	}
	first, err := (privateJSONCredentials{path: token}).Credentials(ctx)
	if err != nil || first.APISession != "" {
		t.Fatal("service-JWT-only initial handoff failed")
	}
	mnt := filepath.Join(base, "mnt")
	if os.Mkdir(mnt, 0700) != nil {
		t.Fatal("private mountpoint unavailable")
	}
	adapter, err := newLiveStore(ctx, liveConfig{State: state, Mountpoint: mnt, SandboxRoot: root, TokenFile: token, JournalDir: journal, Action: "mount", ReadOnly: true, MaxFinalBytes: maxFile, BlockBytes: block, MaxTransferBytes: capBytes})
	if err != nil {
		t.Fatal("read-only guarded backend setup failed")
	}
	store, err := chunkfs.NewTransferBudget(adapter, state, root, capBytes, block, maxFile)
	if err != nil {
		t.Fatal("original ledger snapshot unavailable; do not reset")
	}
	t.Cleanup(func() { _ = store.Close() })
	before := store.Stats()
	done := make(chan error, 1)
	go func() {
		done <- runMultiReadOnlyWithStore(mnt, state, store, block, 1<<20, 2<<20, maxFile, networkPolicy{MaxRequests: 4, BytesPerSecond: 4 << 20})
	}()
	mounted := false
	t.Cleanup(func() {
		if mounted {
			_ = exec.Command("fusermount3", "-u", mnt).Run()
			select {
			case <-done:
			case <-time.After(15 * time.Second):
				t.Error("same mounted reader still active; no replacement")
			}
		}
	})
	for i := 0; i < 300; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			mounted = true
			break
		}
		select {
		case <-done:
			t.Fatal("read-only mount terminated before readiness")
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !mounted {
		t.Fatal("same mount readiness unproven; no restart")
	}
	mountID := func() string {
		p, err := exec.Command("findmnt", "-n", "-o", "ID", "--target", mnt).Output()
		if err != nil {
			t.Fatal("kernel mount identity unavailable")
		}
		return string(p)
	}
	id := mountID()
	f, err := os.Open(filepath.Join(mnt, "LiveV116", "payload.bin"))
	if err != nil {
		t.Fatal("retained fixture unavailable")
	}
	defer f.Close()
	seed, err := os.Open("/fixture/v116-transmission/seed/LiveV116/payload.bin")
	if err != nil {
		t.Fatal("independent fixture unavailable")
	}
	defer seed.Close()
	readAndCompare := func(offset int64) {
		want, got := make([]byte, 4096), make([]byte, 4096)
		_, e1 := seed.ReadAt(want, offset)
		_, e2 := f.ReadAt(got, offset)
		if e1 != nil || e2 != nil || !bytes.Equal(want, got) {
			t.Fatal("mounted remote bytes did not match independent fixture")
		}
	}
	readAndCompare(0)
	blocked, writeErr := os.OpenFile(filepath.Join(mnt, "LiveV116", "payload.bin"), os.O_WRONLY, 0)
	if blocked != nil {
		blocked.Close()
	}
	if !errors.Is(writeErr, syscall.EROFS) {
		t.Fatal("real mount is not kernel read-only")
	}
	if automatic {
		if v116Receipt(base, "request-source-loss.json", map[string]bool{"initial_ro_read_passed": true}) != nil {
			t.Fatal("source-loss request receipt unavailable")
		}
		t.Log("V119_INITIAL_PERIODIC_PULL_RO_READ_PASS_REQUEST_SOURCE_LOSS")
		ack := false
		for i := 0; i < 1200; i++ {
			if _, err := os.Stat(filepath.Join(base, "source-missing")); err == nil {
				ack = true
				break
			}
			if ctx.Err() != nil {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if !ack {
			t.Fatal("own candidate-loss injection not acknowledged")
		}
	}
	// Use an UNCACHED block; a legitimate cached read would not need auth.
	tmp, err := os.CreateTemp(filepath.Dir(token), ".invalid-token-*")
	if err != nil {
		t.Fatal("private failure fixture unavailable")
	}
	if tmp.Chmod(0600) != nil {
		t.Fatal("private failure fixture mode failed")
	}
	if _, err = tmp.WriteString(`{"authorization":"v118-invalid-local-fixture"}`); err != nil {
		t.Fatal("failure fixture write failed")
	}
	if tmp.Sync() != nil || tmp.Close() != nil || os.Rename(tmp.Name(), token) != nil {
		t.Fatal("private atomic failure fixture failed")
	}
	if _, err := f.ReadAt(make([]byte, 4096), block); !errors.Is(err, syscall.EIO) {
		t.Fatal("uncached real unauthorized read did not fail as EIO")
	}
	if v116Receipt(base, "needs-rotation.json", map[string]any{"same_mount_id": id, "real_read_failed_eio": true, "first_pull_succeeded": true}) != nil {
		t.Fatal("rotation boundary receipt unavailable")
	}
	t.Log("V118_REAL_RO_FUSE_INITIAL_READ_THEN_UNCACHED_401_EIO_PASS_WAITING_WINDOWS_RENEWAL")
	ready := false
	for i := 0; i < 1800; i++ {
		if automatic {
			current, err := (privateJSONCredentials{path: token}).Credentials(ctx)
			if err == nil && current.Authorization != first.Authorization && current.Authorization != "v118-invalid-local-fixture" {
				ready = true
				break
			}
		} else if _, err := os.Stat(filepath.Join(base, "agent-rotated")); err == nil {
			ready = true
			break
		}
		if ctx.Err() != nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !ready {
		t.Fatal("same Windows agent renewal not established; no remount or reset")
	}
	if !automatic && pull("agent.test") != nil {
		t.Fatal("second native Windows mTLS pull failed")
	}
	second, err := (privateJSONCredentials{path: token}).Credentials(ctx)
	if err != nil || second.Authorization == first.Authorization || second.APISession != "" {
		t.Fatal("consumer did not receive a new service JWT")
	}
	if mountID() != id {
		t.Fatal("mount identity changed during token rotation")
	}
	readAndCompare(block)
	if automatic {
		_ = watcher.Process.Signal(os.Interrupt)
		select {
		case err := <-watchDone:
			watcher = nil
			if err != nil {
				t.Fatal("watcher did not cancel cleanly")
			}
		case <-time.After(20 * time.Second):
			t.Fatal("same watcher termination unconfirmed")
		}
	}
	after := store.Stats()
	if after.MaximumBytes != before.MaximumBytes || after.ReservedBytes <= before.ReservedBytes {
		t.Fatal("copied ledger baseline was reset or did not account for reads")
	}
	if v116Receipt(base, "result.json", map[string]any{"automatic_watcher": automatic, "manual_second_pull": !automatic, "wrong_server_name_rejected": true, "jwt_changed": true, "same_mount": true, "same_open_file": true, "recovered_uncached_read": true, "read_only_erofs": true, "reserved_before": before.ReservedBytes, "reserved_after": after.ReservedBytes, "maximum_bytes": after.MaximumBytes, "provider_file_writes": 0}) != nil {
		t.Fatal("mounted-auth result durability failed")
	}
	t.Logf("V118_WINDOWS_MTLS_NEW_JWT_SAME_KERNEL_MOUNT_FD_READ_RECOVERY_PASS reserved_before=%d reserved_after=%d", before.ReservedBytes, after.ReservedBytes)
	if automatic {
		t.Log("V119_BACKGROUND_SSO_AND_PERIODIC_PULL_SAME_MOUNT_READ_RECOVERY_PASS")
		pool := x509.NewCertPool()
		ca, err := os.ReadFile("/run/sberdisk/pki/ca.crt")
		if err != nil || !pool.AppendCertsFromPEM(ca) {
			t.Fatal("completion CA unavailable")
		}
		cert, err := tls.LoadX509KeyPair("/run/sberdisk/pki/client.crt", "/run/sberdisk/pki/client.key")
		if err != nil {
			t.Fatal("completion client identity unavailable")
		}
		tr := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool, ServerName: "agent.test", Certificates: []tls.Certificate{cert}}}
		defer tr.CloseIdleConnections()
		httpClient := &http.Client{Transport: tr, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/v1/fixture/complete", nil)
		if err != nil {
			t.Fatal("completion request invalid")
		}
		response, err := httpClient.Do(req)
		if err != nil {
			t.Fatal("authenticated fixture completion failed")
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusNoContent {
			t.Fatal("fixture completion not acknowledged")
		}
		peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
		if v116Receipt(base, "completed.json", map[string]string{"host_completion": "acknowledged", "memory_peak_bytes": string(peak)}) != nil {
			t.Fatal("completion receipt unavailable")
		}
		t.Log("V119_WINDOWS_HOST_AUTOMATIC_SHUTDOWN_ACKNOWLEDGED")
	}
}
