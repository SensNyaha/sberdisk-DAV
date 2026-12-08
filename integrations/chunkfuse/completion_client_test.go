//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestCompletionStockTransmissionSDKKernelFUSE(t *testing.T) { runCompletionClient(t, false) }
func TestCompletionRealProviderStockTransmission(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_COMPLETION_TEST") != "1" {
		t.Skip("explicit live completion opt-in")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("live write opt-in required")
	}
	runCompletionClient(t, true)
}

// Single and multi-file stock-client completion through the production CLI,
// on a live kernel mount, WITHOUT manual per-file size/hash/finalize commands.
// Sources are retained. No GC/purge/deletion operation exists in this harness.
func runCompletionClient(t *testing.T, live bool) {
	runCompletionClientScenario(t, live, false)
}

func runCompletionClientScenario(t *testing.T, live, prepareGC bool) {
	for _, bin := range []string{"transmission-cli", "transmission-create", "mountpoint", "fusermount3"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("missing offline dependency")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	cli := currentCompletionCLI(t, live)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	base := t.TempDir()
	root := "/_go_sberdisk_rwtest_v96mockonly"
	if live {
		base = "/data/completion"
		root = os.Getenv("SBERDISK_LIVE_TEST_ROOT")
		pattern := `^/_go_sberdisk_rwtest_v126_[a-f0-9]{16}$`
		if prepareGC {
			base = "/data/completion-gc-prepare"
			pattern = `^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`
		}
		if !regexp.MustCompile(pattern).MatchString(root) {
			t.Fatal("unique completion sandbox required")
		}
		if os.Mkdir(base, 0700) != nil {
			t.Fatal("one-use fixture exists; inspect, no reset")
		}
	}
	state, journal, mnt, queue, seed := filepath.Join(base, "state"), filepath.Join(base, "journal"), filepath.Join(base, "mnt"), filepath.Join(base, "queue"), filepath.Join(base, "seed")
	for _, p := range []string{state, journal, mnt, queue, seed, filepath.Join(seed, "Release")} {
		if os.Mkdir(p, 0700) != nil {
			t.Fatal("fixture directories unavailable")
		}
	}
	const block int64 = 65536
	maxFile, capBytes := int64(4<<20), int64(40_000_000)
	if prepareGC {
		maxFile, capBytes = 1<<20, 5_000_000
	}
	var client *sdk.Client
	if live {
		if os.Getenv("SBERDISK_LIVE_TOKEN_FILE") != "/run/sberdisk/token.json" {
			t.Fatal("private tmpfs token required")
		}
		var err error
		client, err = sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
		if err != nil {
			t.Fatal("client unavailable")
		}
		if client.ProfileReachable(ctx) != nil {
			t.Fatal("verified-TLS auth preflight failed")
		}
		if prepareGC {
			// Read-only preflight precedes creation of the fresh cloud scope.
			quota, err := client.QuoteRaw(ctx)
			if err != nil {
				logProviderFailure(err)
				t.Fatal("quota GET failed before scope creation")
			}
			var q struct{ All, Used struct{ Bytes int64 } }
			if json.Unmarshal(quota, &q) != nil || q.All.Bytes-q.Used.Bytes < 32<<20 {
				t.Fatal("quota schema/headroom failed before scope creation")
			}
			probe, err := client.ProbeUpload(ctx)
			if err != nil || !probe.TLSVerified || probe.StatusCode != http.StatusMethodNotAllowed {
				logProviderFailure(err)
				t.Fatal("read-only upload-route probe failed before scope creation")
			}
			t.Logf("GC_NORMAL_READONLY_PREFLIGHT quota_ok=true upload_get_http=%d protocol=%s tls_verified=true", probe.StatusCode, probe.Protocol)
		}
		writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = writer.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("fresh scope creation stopped; no retry")
		}
	} else {
		cloud := httptest.NewTLSServer(newV96Cloud())
		defer cloud.Close()
		old := http.DefaultTransport
		tr := old.(*http.Transport).Clone()
		tr.Proxy = nil
		tr.DialContext = func(ctx context.Context, network, hostport string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(hostport)
			if err != nil || port != "443" || (host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
				return nil, errors.New("external SDK destination refused")
			}
			return (&net.Dialer{}).DialContext(ctx, network, cloud.Listener.Addr().String())
		}
		pool := x509.NewCertPool()
		pool.AddCert(cloud.Certificate())
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool, ServerName: cloud.Certificate().DNSNames[0]}
		http.DefaultTransport = tr
		defer func() { http.DefaultTransport = old }()
		var err error
		client, err = sdk.New(v96Creds{})
		if err != nil {
			t.Fatal(err)
		}
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, writer, root, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	var quotaBefore int64
	if live {
		q, err := adapter.ReadQuota(ctx)
		if err != nil || q.AvailableBytes < 32<<20 {
			t.Fatal("quota headroom failed")
		}
		quotaBefore = q.AvailableBytes
	}
	store, err := chunkfs.NewTransferBudget(adapter, state, root, capBytes, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	policy := networkPolicy{MaxRequests: 4, BytesPerSecond: 4 << 20}
	originals := map[string][]byte{"solo.bin": make([]byte, 70001), "Release/alpha.bin": make([]byte, 49003), "Release/beta.bin": make([]byte, 65017)}
	for name, p := range originals {
		if _, err = rand.Read(p); err != nil {
			t.Fatal(err)
		}
		if os.WriteFile(filepath.Join(seed, name), p, 0600) != nil {
			t.Fatal("independent source unavailable")
		}
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/announce" {
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
			return
		}
		http.FileServer(http.Dir(seed)).ServeHTTP(w, r)
	}))
	defer web.Close()
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	var mounted bool
	var mountDone chan error
	unmount := func() {
		if !mounted {
			return
		}
		unmountCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if exec.CommandContext(unmountCtx, "fusermount3", "-u", mnt).Run() != nil {
			if errors.Is(unmountCtx.Err(), context.DeadlineExceeded) {
				t.Fatal("same mount unmount deadline exceeded; no replacement")
			}
			t.Fatal("same mount unmount failed")
		}
		select {
		case err := <-mountDone:
			if err != nil {
				t.Fatal("mount exit failed")
			}
			mounted = false
		case <-unmountCtx.Done():
			t.Fatal("mount termination unconfirmed; no replacement")
		}
	}
	t.Cleanup(func() {
		if mounted {
			unmount()
		}
	})
	mount := func() {
		mountDone = make(chan error, 1)
		go func() {
			mountDone <- runMultiMountWithCompletion(mnt, state, store, block, 128<<10, 256<<10, maxFile, false, queue, policy)
		}()
		for i := 0; i < 150; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				mounted = true
				return
			}
			select {
			case <-mountDone:
				t.Fatal("mount ended before readiness")
			default:
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("same mount not ready; no restart")
	}
	mount()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	for index, source := range []string{"solo.bin", "Release"} {
		cfg := filepath.Join(base, fmt.Sprintf("client-%d", index))
		if os.Mkdir(cfg, 0700) != nil {
			t.Fatal("private client config")
		}
		settings := []byte(`{"dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"cache-size-mb":0}`)
		if os.WriteFile(filepath.Join(cfg, "settings.json"), settings, 0600) != nil {
			t.Fatal("client settings")
		}
		torrent := filepath.Join(base, fmt.Sprintf("source-%d.torrent", index))
		if _, err = exec.CommandContext(ctx, "transmission-create", "-p", "-s", "16", "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(seed, source)).CombinedOutput(); err != nil {
			t.Fatal("private torrent creation failed")
		}
		if os.Chmod(torrent, 0600) != nil {
			t.Fatal("private metainfo")
		}
		raw, err := os.ReadFile(torrent)
		if err != nil {
			t.Fatal(err)
		}
		meta, err := parseCompletionTorrent(raw)
		if err != nil {
			t.Fatal("stock metadata rejected")
		}
		if _, err = exec.CommandContext(ctx, cli, "-action", "register-completion", "-completion-queue", queue, "-completion-torrent", torrent).CombinedOutput(); err != nil {
			t.Fatal("production registration CLI failed")
		}
		hook := filepath.Join(base, fmt.Sprintf("hook-%d.sh", index))
		entered, release := hook+".entered", hook+".release"
		script := "#!/bin/sh\nset -eu\n: > " + quote(entered) + "\nwhile [ ! -f " + quote(release) + " ]; do sleep 0.05; done\nexec " + quote(cli) + " -action enqueue-completion -completion-queue " + quote(queue) + "\n"
		if os.WriteFile(hook, []byte(script), 0700) != nil {
			t.Fatal("hook unavailable")
		}
		proc := exec.CommandContext(ctx, "transmission-cli", "-M", "-g", cfg, "-w", mnt, "-p", fmt.Sprint(51550+index), "-f", hook, torrent)
		proc.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "http_proxy=", "https_proxy=", "all_proxy=", "NO_PROXY=127.0.0.1,localhost")
		logfile, err := os.OpenFile(filepath.Join(base, fmt.Sprintf("client-%d.log", index)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		proc.Stdout, proc.Stderr = logfile, logfile
		if proc.Start() != nil {
			t.Fatal("stock client failed to start")
		}
		done := make(chan error, 1)
		go func() { done <- proc.Wait() }()
		stopped := false
		stop := func() {
			if stopped {
				return
			}
			_ = proc.Process.Signal(os.Interrupt)
			select {
			case <-done:
				stopped = true
			case <-time.After(6 * time.Second):
				_ = proc.Process.Kill()
				select {
				case <-done:
					stopped = true
				case <-time.After(3 * time.Second):
					t.Fatal("owned client terminal state unconfirmed")
				}
			}
			logfile.Close()
		}
		t.Cleanup(stop)
		for {
			if _, err = os.Stat(entered); err == nil {
				break
			}
			select {
			case <-done:
				stopped = true
				t.Fatal("client ended before hook")
			case <-ctx.Done():
				t.Fatal("same client completion deadline")
			case <-time.After(100 * time.Millisecond):
			}
		}
		// Keep this exact O_RDWR FD open across sealing/publication.
		fd, err := os.OpenFile(filepath.Join(mnt, meta.Files[0].File), os.O_RDWR, 0)
		if err != nil {
			t.Fatal("pre-completion FD unavailable")
		}
		if os.WriteFile(release, []byte("ready"), 0600) != nil {
			t.Fatal("hook gate release")
		}
		for {
			job, e := q.readJob(meta.InfoHash)
			if e == nil && job.State == "complete" {
				break
			}
			if e == nil && job.State == "blocked" {
				t.Fatal("automatic completion blocked; retained evidence")
			}
			select {
			case <-ctx.Done():
				t.Fatal("same automatic job deadline; no replay")
			case <-time.After(200 * time.Millisecond):
			}
		}
		want := originals[meta.Files[0].File]
		got := make([]byte, len(want))
		if nr, e := fd.ReadAt(got, 0); e != nil || nr != len(want) || !bytes.Equal(got, want) {
			t.Fatal("existing FD read after automatic final differs")
		}
		if e := fd.Sync(); e != nil {
			t.Fatal("existing FD fsync after verified final failed")
		}
		if _, e := fd.WriteAt([]byte{0}, 0); !errors.Is(e, syscall.EROFS) {
			t.Fatal("existing FD still permits write")
		}
		fd.Close()
		before := completionProofBytes(t, q, meta.InfoHash)
		duplicate := exec.CommandContext(ctx, cli, "-action", "enqueue-completion", "-completion-queue", queue, "-completion-infohash", meta.InfoHash)
		if duplicate.Run() != nil {
			t.Fatal("duplicate event failed")
		}
		after := completionProofBytes(t, q, meta.InfoHash)
		if !bytes.Equal(before, after) {
			t.Fatal("duplicate reset completed job")
		}
		stop()
		t.Logf("COMPLETION_STOCK_CLIENT_AUTOMATIC_FINAL_PASS layout=%d files=%d open_fd_read=true write_erofs=true", index, len(meta.Files))
	}
	unmount()
	n, err := openNamespaceWithConfig(state, store, block, 128<<10, 256<<10, maxFile, policy)
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range originals {
		v, _, err := n.completionVolume(file)
		if err != nil {
			t.Fatal(err)
		}
		rec, ok := v.FinalState()
		if !ok || !rec.Verified || rec.GCDone {
			t.Fatal("final receipt/source retention differs")
		}
		r, err := store.OpenFinal(ctx, rec.Key)
		if err != nil {
			t.Fatal("independent ordinary final read unavailable")
		}
		got, e := io.ReadAll(io.LimitReader(r, int64(len(want))+1))
		ce := r.Close()
		if e != nil || ce != nil || !bytes.Equal(got, want) {
			t.Fatal("independent ordinary final bytes differ")
		}
	}
	n.close()
	mount()
	for file, want := range originals {
		got, e := os.ReadFile(filepath.Join(mnt, file))
		if e != nil || !bytes.Equal(got, want) {
			t.Fatal("cold remount differs")
		}
	}
	unmount()
	var quotaAfter int64
	if live {
		q, err := adapter.ReadQuota(ctx)
		if err != nil {
			t.Fatal("final quota unavailable")
		}
		quotaAfter = q.AvailableBytes
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	result := map[string]any{"single_and_multifile": true, "automatic_finalization": true, "independent_final_bytes": true, "cold_remount": true, "existing_fd_read_and_erofs": true, "sources_retained": true, "gc_or_purge": false, "files": len(originals), "quota_before": quotaBefore, "quota_after": quotaAfter, "reserved_payload_bytes": store.Stats().ReservedBytes, "memory_peak_bytes": strings.TrimSpace(string(peak))}
	f, e := os.OpenFile(filepath.Join(base, "result.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal("exclusive result")
	}
	if e = json.NewEncoder(f).Encode(result); e != nil {
		t.Fatal(e)
	}
	if errors.Join(f.Sync(), f.Close()) != nil {
		t.Fatal("result durability")
	}
	pending, err := sdk.ListSandboxPendingUploads(root, journal)
	if err != nil || len(pending) != 0 {
		t.Fatal("SDK pending operations remain")
	}
	t.Log("COMPLETION_SINGLE_MULTI_STOCK_TRANSMISSION_AUTOMATIC_SDK_FUSE_FINAL_COLD_PASS_SOURCES_RETAINED")
	if prepareGC {
		if err = store.Close(); err != nil {
			t.Fatal("original ledger owner did not close")
		}
		prepareNormalCompletionGCPlans(t, ctx, base, root, cli, live, client, block, maxFile, capBytes, policy)
	}
}

func completionProofBytes(t *testing.T, q *completionQueue, hash string) []byte {
	t.Helper()
	var proof []byte
	err := q.locked(context.Background(), func() error {
		if _, err := q.readJob(hash); err != nil {
			return err
		}
		var err error
		proof, err = os.ReadFile(filepath.Join(q.dir, hash+".job"))
		if errors.Is(err, os.ErrNotExist) {
			proof, err = os.ReadFile(filepath.Join(q.dir, "history", hash+".job"))
		}
		return err
	})
	if err != nil {
		t.Fatal("retained completion proof unavailable")
	}
	return proof
}

func currentCompletionCLI(t *testing.T, live bool) string {
	t.Helper()
	if cli := os.Getenv("SBERDISK_COMPLETION_CLI"); cli != "" {
		return cli
	}
	if live {
		t.Fatal("live acceptance requires its exact immutable production CLI")
	}
	compiler, err := exec.LookPath("go")
	if err != nil {
		t.Fatal("Go compiler or explicit current completion CLI required")
	}
	cli := filepath.Join(t.TempDir(), "sberdisk-chunkfuse")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err = exec.CommandContext(ctx, compiler, "build", "-o", cli, ".").Run(); err != nil {
		t.Fatal("current completion CLI build failed")
	}
	return cli
}
