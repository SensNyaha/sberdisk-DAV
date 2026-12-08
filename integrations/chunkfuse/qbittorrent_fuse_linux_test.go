//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const (
	qbittorrentLiveTransferCap   int64 = 8 << 20
	qbittorrentLiveMaxFinalBytes int64 = 16 << 20
)

type qbittorrentLivePlannedFile struct {
	Path   string
	Size   int
	SHA256 string
}

type qbittorrentLiveScopePlan struct {
	Version                int
	ScopeRoot              string
	TorrentInfoHash        string
	PlannedFiles           []qbittorrentLivePlannedFile
	SourcePayloadBytes     int64
	CumulativePayloadLimit int64
	MaxFinalBytes          int64
	MaxTorrentJobs         int
	MaxTransferOperations  uint64
	RootCreationRequests   int
	Cleanup                string
}

func makeQBittorrentLiveScopePlan(root, infoHash string, originals map[string][]byte) (qbittorrentLiveScopePlan, []byte, error) {
	plan := qbittorrentLiveScopePlan{
		Version: 1, ScopeRoot: root, TorrentInfoHash: infoHash,
		CumulativePayloadLimit: qbittorrentLiveTransferCap,
		MaxFinalBytes:          qbittorrentLiveMaxFinalBytes,
		MaxTorrentJobs:         1, MaxTransferOperations: chunkfs.MaxLiveTransferOps,
		RootCreationRequests: 1, Cleanup: "retain sources and both finals; no GC, soft-delete, or purge",
	}
	names := make([]string, 0, len(originals))
	for name, data := range originals {
		if name == "" || data == nil || int64(len(data)) > qbittorrentLiveMaxFinalBytes {
			return qbittorrentLiveScopePlan{}, nil, errors.New("invalid planned qBittorrent file")
		}
		names = append(names, name)
		plan.SourcePayloadBytes += int64(len(data))
		if plan.SourcePayloadBytes > qbittorrentLiveTransferCap {
			return qbittorrentLiveScopePlan{}, nil, errors.New("planned qBittorrent payload exceeds live cap")
		}
	}
	sort.Strings(names)
	plan.PlannedFiles = make([]qbittorrentLivePlannedFile, 0, len(names))
	for _, name := range names {
		data := originals[name]
		sum := sha256.Sum256(data)
		plan.PlannedFiles = append(plan.PlannedFiles, qbittorrentLivePlannedFile{
			Path: "files/Release/" + name, Size: len(data), SHA256: hex.EncodeToString(sum[:]),
		})
	}
	var encoded bytes.Buffer
	if err := json.NewEncoder(&encoded).Encode(plan); err != nil {
		return qbittorrentLiveScopePlan{}, nil, err
	}
	return plan, encoded.Bytes(), nil
}

func validateQBittorrentLivePlan(reviewed, expected []byte, approvedSHA string) error {
	if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(approvedSHA) {
		return errors.New("invalid reviewed plan SHA-256")
	}
	if !bytes.Equal(reviewed, expected) {
		return errors.New("reviewed plan differs from this run")
	}
	sum := sha256.Sum256(reviewed)
	if hex.EncodeToString(sum[:]) != approvedSHA {
		return errors.New("reviewed plan SHA-256 mismatch")
	}
	return nil
}

func TestQBittorrentLiveScopePlanIsDeterministicAndBounded(t *testing.T) {
	first := map[string][]byte{"beta/b.bin": []byte("beta"), "alpha/a.bin": []byte("alpha")}
	second := map[string][]byte{"alpha/a.bin": []byte("alpha"), "beta/b.bin": []byte("beta")}
	p1, encoded1, err := makeQBittorrentLiveScopePlan("/_go_sberdisk_rwtest_v153qbittorrent_0123456789abcdef", strings.Repeat("a", 40), first)
	if err != nil {
		t.Fatal(err)
	}
	p2, encoded2, err := makeQBittorrentLiveScopePlan("/_go_sberdisk_rwtest_v153qbittorrent_0123456789abcdef", strings.Repeat("a", 40), second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded1, encoded2) || len(p1.PlannedFiles) != 2 || p1.SourcePayloadBytes != 9 ||
		p1.CumulativePayloadLimit != 8<<20 || p1.MaxFinalBytes != 16<<20 || p1.MaxTorrentJobs != 1 ||
		p1.MaxTransferOperations != chunkfs.MaxLiveTransferOps || p1.RootCreationRequests != 1 ||
		p1.Cleanup != "retain sources and both finals; no GC, soft-delete, or purge" ||
		p1.PlannedFiles[0].Path != "files/Release/alpha/a.bin" || p1.PlannedFiles[1].Path != "files/Release/beta/b.bin" ||
		p2.SourcePayloadBytes != p1.SourcePayloadBytes {
		t.Fatalf("scope plan is not deterministic or has unexpected bounds: %+v", p1)
	}
	if _, _, err := makeQBittorrentLiveScopePlan("/_go_sberdisk_rwtest_v153qbittorrent_0123456789abcdef", strings.Repeat("a", 40), map[string][]byte{"large.bin": make([]byte, qbittorrentLiveTransferCap+1)}); err == nil {
		t.Fatal("oversized live scope plan was accepted")
	}
}

func TestQBittorrentLiveScopePlanRequiresExactApproval(t *testing.T) {
	_, expected, err := makeQBittorrentLiveScopePlan("/_go_sberdisk_rwtest_v153qbittorrent_0123456789abcdef", strings.Repeat("b", 40), map[string][]byte{"alpha/a.bin": []byte("payload")})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(expected)
	approved := hex.EncodeToString(sum[:])
	if err := validateQBittorrentLivePlan(expected, expected, approved); err != nil {
		t.Fatalf("exact reviewed plan refused: %v", err)
	}
	if err := validateQBittorrentLivePlan(expected, expected, strings.Repeat("0", 64)); err == nil {
		t.Fatal("mismatched reviewed plan SHA was accepted")
	}
	changed := append(append([]byte(nil), expected...), ' ')
	if err := validateQBittorrentLivePlan(changed, expected, approved); err == nil {
		t.Fatal("modified plan bytes were accepted")
	}
	if err := validateQBittorrentLivePlan(expected, expected, ""); err == nil {
		t.Fatal("missing approval SHA was accepted")
	}
}

// TestQBittorrentPOSIXKernelFUSELoopback exercises the stock Ubuntu client
// against the real ChunkFUSE mount. The only tracker and webseed are loopback;
// no provider credentials or external peer are used.
func TestQBittorrentPOSIXKernelFUSELoopback(t *testing.T) {
	runQBittorrentPOSIXKernelFUSE(t, false)
}

func TestQBittorrentPOSIXKernelFUSERealSberDisk(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_QBITTORRENT_FUSE") != "1" {
		t.Skip("explicit qBittorrent real-provider acceptance required")
	}
	prepareOnly := os.Getenv("SBERDISK_LIVE_QBITTORRENT_PREPARE_ONLY") == "1"
	if !prepareOnly && os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("real qBittorrent publication requires explicit live-write approval")
	}
	runQBittorrentPOSIXKernelFUSE(t, true)
}

func runQBittorrentPOSIXKernelFUSE(t *testing.T, live bool) {
	prepareOnly := live && os.Getenv("SBERDISK_LIVE_QBITTORRENT_PREPARE_ONLY") == "1"
	bins := []string{"transmission-create"}
	if !prepareOnly {
		bins = []string{"qbittorrent-nox", "transmission-create", "fusermount3", "mountpoint"}
	}
	for _, bin := range bins {
		if _, err := exec.LookPath(bin); err != nil {
			if live {
				t.Fatalf("live qBittorrent acceptance dependency missing: %s", bin)
			}
			t.Skipf("%s is not installed", bin)
		}
	}
	if !prepareOnly {
		if _, err := os.Stat("/dev/fuse"); err != nil {
			if live {
				t.Fatal("live qBittorrent acceptance requires kernel FUSE")
			}
			t.Skip("no Linux FUSE device")
		}
	}
	timeout := 90 * time.Second
	if live {
		timeout = 20 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var cli string
	if !prepareOnly {
		cli = currentCompletionCLI(t, live)
	}
	base := t.TempDir()
	root := "/_go_sberdisk_rwtest_v96mockonly"
	var token string
	var plannedInfoHash string
	if live {
		root = os.Getenv("SBERDISK_LIVE_TEST_ROOT")
		if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v153qbittorrent_[a-f0-9]{16}$`).MatchString(root) {
			t.Fatal("fresh unique qBittorrent cloud scope required")
		}
		var parent string
		if prepareOnly {
			// Plan preparation has no provider client and must remain possible
			// while credentials are absent or expired. The writer path below
			// still validates the token file and tmpfs boundary.
			parent = os.Getenv("SBERDISK_QBITTORRENT_PARENT")
			if err := privateDir(parent); err != nil {
				t.Fatal("qBittorrent preparation requires a private state parent")
			}
		} else {
			var tokenPath string
			parent, tokenPath = stockLivePaths(t, "SBERDISK_QBITTORRENT")
			token = tokenPath
		}
		base = filepath.Join(parent, "qbittorrent-"+filepath.Base(root))
		if err := os.Mkdir(base, 0700); err != nil {
			if !errors.Is(err, os.ErrExist) || prepareOnly || os.Getenv("SBERDISK_LIVE_QBITTORRENT_PLAN_SHA256") == "" {
				t.Fatal("one-use private qBittorrent state scope unavailable")
			}
			info, statErr := os.Lstat(base)
			if statErr != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				t.Fatal("prepared qBittorrent state scope is not a private directory")
			}
			if _, markerErr := os.Lstat(filepath.Join(base, "live-run-consumed.json")); !errors.Is(markerErr, os.ErrNotExist) {
				t.Fatal("qBittorrent live scope was already consumed; never replay it")
			}
		}
	}
	for _, dir := range []string{"config", "state", "cloud", "mnt", "queue", "journal", "seed/Release/alpha", "seed/Release/beta"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	var liveClient *sdk.Client
	var liveWriter *sdk.SandboxWriter
	var liveBudget *chunkfs.TransferBudget
	var store chunkfs.Store
	var err error
	if !live {
		store = chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	}
	originals := map[string][]byte{"alpha/a.bin": make([]byte, 192*1024+17), "beta/b.bin": make([]byte, 131*1024+9)}
	rng := rand.New(rand.NewSource(20261208))
	for _, name := range []string{"alpha/a.bin", "beta/b.bin"} {
		data := originals[name]
		if _, err := rng.Read(data); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "seed/Release", filepath.FromSlash(name)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var seedGets atomic.Int64
	web := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/announce" {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "d8:intervali2e5:peers0:e")
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/Release/") {
			http.NotFound(w, r)
			return
		}
		seedGets.Add(1)
		http.FileServer(http.Dir(filepath.Join(base, "seed"))).ServeHTTP(w, r)
	})}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	webURL := "http://" + listener.Addr().String()
	go func() { _ = web.Serve(listener) }()
	defer web.Close()

	torrentFile, err := os.CreateTemp(base, "fixture-*.torrent")
	if err != nil {
		t.Fatal("allocate private torrent file")
	}
	torrent := torrentFile.Name()
	if err := errors.Join(torrentFile.Close(), os.Remove(torrent)); err != nil {
		t.Fatal("prepare private torrent path")
	}
	if out, err := exec.CommandContext(ctx, "transmission-create", "-p", "-s", "64", "-t", webURL+"/announce", "-w", webURL+"/", "-o", torrent, filepath.Join(base, "seed/Release")).CombinedOutput(); err != nil {
		t.Fatalf("create loopback torrent: %v: %s", err, out)
	}
	if err := os.Chmod(torrent, 0600); err != nil {
		t.Fatal(err)
	}
	if live {
		torrentBytes, err := os.ReadFile(torrent)
		if err != nil {
			t.Fatal("read original torrent for scope plan")
		}
		meta, err := parseCompletionTorrent(torrentBytes)
		if err != nil {
			t.Fatal("original torrent failed local validation")
		}
		plannedInfoHash = meta.InfoHash
		plan, expectedPlan, err := makeQBittorrentLiveScopePlan(root, meta.InfoHash, originals)
		if err != nil {
			t.Fatal("could not construct bounded live scope plan")
		}
		planPath := filepath.Join(base, "live-scope-plan.json")
		if prepareOnly {
			if err := completionCrashWrite(planPath, plan); err != nil {
				t.Fatal("durable live scope plan unavailable")
			}
			planBytes, err := os.ReadFile(planPath)
			if err != nil {
				t.Fatal("read durable live scope plan")
			}
			if !bytes.Equal(planBytes, expectedPlan) {
				t.Fatal("durable live scope plan differs from planned bytes")
			}
			sum := sha256.Sum256(planBytes)
			t.Logf("QBITTORRENT_SBERDISK_SCOPE_PREPARED plan=%s sha256=%s root=%s", planPath, hex.EncodeToString(sum[:]), root)
			return
		}
		approvedPlanSHA := os.Getenv("SBERDISK_LIVE_QBITTORRENT_PLAN_SHA256")
		planBytes, err := os.ReadFile(planPath)
		if err != nil {
			t.Fatal("reviewed live qBittorrent scope plan is missing")
		}
		if err := validateQBittorrentLivePlan(planBytes, expectedPlan, approvedPlanSHA); err != nil {
			t.Fatal("live qBittorrent scope review failed")
		}
	}
	profile := filepath.Join(base, "profile")
	conf := filepath.Join(profile, "qBittorrent/config/qBittorrent.conf")
	if err := os.MkdirAll(filepath.Dir(conf), 0700); err != nil {
		t.Fatal(err)
	}
	portListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := portListener.Addr().(*net.TCPAddr).Port
	_ = portListener.Close()
	config := fmt.Sprintf("[BitTorrent]\nSession\\DiskIOType=Posix\nSession\\DHTEnabled=false\nSession\\LSDEnabled=false\nSession\\PeXEnabled=false\n[Preferences]\nWebUI\\Address=127.0.0.1\nWebUI\\Port=%d\nWebUI\\LocalHostAuth=false\nWebUI\\AuthSubnetWhitelistEnabled=true\nWebUI\\AuthSubnetWhitelist=127.0.0.1/32\nWebUI\\CSRFProtection=false\nWebUI\\HostHeaderValidation=false\n", port)
	if err := os.WriteFile(conf, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "qbittorrent-nox", "--profile="+profile, "--webui-port="+strconv.Itoa(port))
	hookDir := filepath.Join(base, "hook bin")
	if err := os.MkdirAll(hookDir, 0700); err != nil {
		t.Fatal(err)
	}
	hookCapture := filepath.Join(hookDir, "captured argv")
	hookCalls := filepath.Join(hookDir, "invocation count")
	fakeCLI := filepath.Join(hookDir, "fake chunkfuse")
	fakeProgram := "#!/bin/sh\nset -eu\nprintf x >> \"$HOOK_CALLS\"\nprintf '%s\\n' \"$@\" > \"$HOOK_CAPTURE.$$\"\nmv \"$HOOK_CAPTURE.$$\" \"$HOOK_CAPTURE\"\nexec \"$REAL_CHUNKFUSE_BIN\" \"$@\"\n"
	if err := os.WriteFile(fakeCLI, []byte(fakeProgram), 0700); err != nil {
		t.Fatal(err)
	}
	completionHook, err := filepath.Abs("../../deploy/qbittorrent/sberdisk-complete.sh")
	if err != nil {
		t.Fatal(err)
	}
	queueDir := filepath.Join(base, "queue")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + base, "TMPDIR=" + base, "XDG_CONFIG_HOME=" + filepath.Join(base, "config"), "XDG_DATA_HOME=" + filepath.Join(base, "data"), "QBT_CONFIRM_LEGAL_NOTICE=1", "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "http_proxy=", "https_proxy=", "all_proxy=", "NO_PROXY=127.0.0.1,localhost", "SBERDISK_COMPLETION_QUEUE=" + queueDir, "SBERDISK_CHUNKFUSE_BIN=" + fakeCLI, "REAL_CHUNKFUSE_BIN=" + cli, "HOOK_CAPTURE=" + hookCapture, "HOOK_CALLS=" + hookCalls}
	logFile, err := os.OpenFile(filepath.Join(base, "qbittorrent.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		t.Fatal(err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped && cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
		_ = logFile.Close()
	})
	api := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	baseAPI := fmt.Sprintf("http://127.0.0.1:%d/api/v2", port)
	ready := false
	readyDeadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(readyDeadline) {
		resp, requestErr := api.Get(baseAPI + "/app/version")
		if requestErr == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("qBittorrent Web API did not become ready")
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !ready {
		t.Fatal("qBittorrent Web API did not become ready")
	}
	versionResp, err := api.Get(baseAPI + "/app/version")
	if err != nil {
		t.Fatal(err)
	}
	version, _ := io.ReadAll(versionResp.Body)
	_ = versionResp.Body.Close()
	if strings.TrimSpace(string(version)) != "v4.6.3" {
		t.Fatalf("unexpected qBittorrent version %q", version)
	}
	prefsResp, err := api.Get(baseAPI + "/app/preferences")
	if err != nil {
		t.Fatal(err)
	}
	var prefs map[string]any
	if err := json.NewDecoder(prefsResp.Body).Decode(&prefs); err != nil {
		_ = prefsResp.Body.Close()
		t.Fatal(err)
	}
	_ = prefsResp.Body.Close()
	if diskIO, ok := prefs["disk_io_type"].(float64); !ok || diskIO != 2 {
		t.Fatalf("qBittorrent POSIX disk I/O is not active: disk_io_type=%v", prefs["disk_io_type"])
	}
	for _, key := range []string{"dht", "lsd", "pex"} {
		if prefs[key] != false {
			t.Fatalf("qBittorrent external peer discovery %s is enabled: %v", key, prefs[key])
		}
	}
	wantHookProgram := "sh " + strconv.Quote(completionHook) + " %I"
	setPrefs, _ := json.Marshal(map[string]any{
		"autorun_enabled": true,
		"autorun_program": wantHookProgram,
	})
	setPrefsResp, err := api.PostForm(baseAPI+"/app/setPreferences", url.Values{"json": {string(setPrefs)}})
	if err != nil {
		t.Fatal(err)
	}
	_ = setPrefsResp.Body.Close()
	if setPrefsResp.StatusCode != http.StatusOK {
		t.Fatalf("enable qBittorrent completion hook: HTTP %d", setPrefsResp.StatusCode)
	}
	verifyHookPrefsResp, err := api.Get(baseAPI + "/app/preferences")
	if err != nil {
		t.Fatal(err)
	}
	var hookPrefs map[string]any
	if err := json.NewDecoder(verifyHookPrefsResp.Body).Decode(&hookPrefs); err != nil {
		_ = verifyHookPrefsResp.Body.Close()
		t.Fatal(err)
	}
	_ = verifyHookPrefsResp.Body.Close()
	if hookPrefs["autorun_enabled"] != true || hookPrefs["autorun_program"] != wantHookProgram {
		t.Fatalf("qBittorrent did not retain the completion hook: enabled=%v program=%v", hookPrefs["autorun_enabled"], hookPrefs["autorun_program"])
	}

	state, mnt := filepath.Join(base, "state"), filepath.Join(base, "mnt")
	if live {
		if err := validateCloudDNS(ctx); err != nil {
			t.Fatal("cloud DNS preflight failed")
		}
		liveClient, err = sdk.New(privateJSONCredentials{path: token})
		if err != nil || liveClient.ProfileReachable(ctx) != nil {
			t.Fatal("verified-TLS authentication preflight failed")
		}
		if _, err := liveClient.Find(ctx, root); !sdk.IsPathMissing(err) {
			t.Fatal("fresh qBittorrent cloud root is not absent")
		}
		liveWriter, err = sdk.NewSandboxWriterWithJournal(liveClient, root, filepath.Join(base, "journal"))
		if err != nil {
			t.Fatal("sandbox writer preflight failed")
		}
		adapter, err := chunkfs.NewSberDiskPublicationAdapter(liveClient, liveWriter, root, filepath.Join(base, "journal"), 65536, qbittorrentLiveMaxFinalBytes)
		if err != nil {
			t.Fatal("publication adapter preflight failed")
		}
		quota, err := adapter.ReadQuota(ctx)
		if err != nil || !quota.Valid() || quota.AvailableBytes < qbittorrentLiveTransferCap {
			t.Fatal("provider quota preflight failed")
		}
		liveBudget, err = chunkfs.NewTransferBudget(adapter, state, root, qbittorrentLiveTransferCap, 65536, qbittorrentLiveMaxFinalBytes)
		if err != nil {
			t.Fatal("bounded transfer ledger unavailable")
		}
		defer func() {
			if liveBudget != nil {
				if err := liveBudget.Close(); err != nil {
					t.Errorf("close live transfer ledger: %v", err)
				}
			}
		}()
		store = liveBudget
		if err := completionCrashWrite(filepath.Join(base, "live-run-consumed.json"), struct {
			ScopeRoot string
			PlanSHA   string
		}{root, os.Getenv("SBERDISK_LIVE_QBITTORRENT_PLAN_SHA256")}); err != nil {
			t.Fatal("could not durably consume the reviewed live scope")
		}
		if _, err := liveWriter.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("fresh provider sandbox creation failed; preserve scope")
		}
	} else {
		store = chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	}
	mountDone := make(chan error, 1)
	go func() {
		mountDone <- runMultiMountLifecycleLayout(mnt, state, store, 65536, 4<<20, 8<<20, qbittorrentLiveMaxFinalBytes, false, queueDir, nil, nil, queueDir, networkPolicy{MaxRequests: 4, BytesPerSecond: 4 << 20})
	}()
	t.Cleanup(func() {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			_ = exec.Command("fusermount3", "-uz", mnt).Run()
		}
	})
	for i := 0; i < 100; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			break
		}
		select {
		case err := <-mountDone:
			t.Fatalf("FUSE mount failed: %v", err)
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	if exec.Command("mountpoint", "-q", mnt).Run() != nil {
		t.Fatal("FUSE mount did not become ready")
	}
	var namespaceDisk nsDisk
	if err := completionRead(filepath.Join(state, "tree.json"), &namespaceDisk); err != nil {
		t.Fatal("read mounted qBittorrent namespace format")
	}
	if namespaceDisk.Version != 3 || namespaceDisk.PublicationPrefix != ordinaryPublicationPrefix || namespaceDisk.CompletionQueue != queueDir {
		t.Fatalf("qBittorrent test requires the bound ordinary publication namespace, got version=%d prefix=%q", namespaceDisk.Version, namespaceDisk.PublicationPrefix)
	}
	register := exec.CommandContext(ctx, cli, "-action", "register-completion", "-completion-queue", queueDir, "-completion-torrent", torrent)
	if output, err := register.CombinedOutput(); err != nil {
		t.Fatalf("register original torrent in production completion queue: %v: %s", err, output)
	}
	f, err := os.Open(torrent)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("torrents", filepath.Base(torrent))
	if err == nil {
		_, err = io.Copy(part, f)
	}
	_ = f.Close()
	if err == nil {
		err = mw.WriteField("savepath", mnt)
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	addReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseAPI+"/torrents/add", &body)
	if err != nil {
		t.Fatal(err)
	}
	addReq.Header.Set("Content-Type", mw.FormDataContentType())
	addResp, err := api.Do(addReq)
	if err != nil {
		t.Fatal(err)
	}
	addBody, _ := io.ReadAll(addResp.Body)
	_ = addResp.Body.Close()
	if addResp.StatusCode != http.StatusOK || strings.TrimSpace(string(addBody)) != "Ok." {
		t.Fatalf("add torrent: status=%d body=%q", addResp.StatusCode, addBody)
	}
	complete := false
	var infohash string
	downloadDeadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(downloadDeadline) {
		resp, err := api.Get(baseAPI + "/torrents/info")
		if err == nil {
			data, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var torrents []map[string]any
				if json.Unmarshal(data, &torrents) == nil {
					for _, torrent := range torrents {
						if progress, ok := torrent["progress"].(float64); ok && progress == 1 {
							infohash, _ = torrent["hash"].(string)
							complete = true
							break
						}
					}
				}
				if complete {
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("qBittorrent did not finish loopback torrent; last API response=%v", err)
		case <-time.After(250 * time.Millisecond):
		}
	}
	if !complete {
		t.Fatal("qBittorrent did not finish loopback torrent")
	}
	if len(infohash) != 40 {
		t.Fatalf("qBittorrent returned invalid v1 infohash %q", infohash)
	}
	if infohash != strings.ToLower(infohash) {
		t.Fatalf("qBittorrent returned non-canonical infohash %q", infohash)
	}
	if live && infohash != plannedInfoHash {
		t.Fatal("qBittorrent infohash differs from the pre-mutation scope plan")
	}
	queue, err := openCompletionQueue(queueDir)
	if err != nil {
		t.Fatal(err)
	}
	jobTimeout := 20 * time.Second
	if live {
		jobTimeout = 8 * time.Minute
	}
	jobDeadline := time.Now().Add(jobTimeout)
	var completedJob completionJob
	var lastJob completionJob
	var lastReadErr error
	for time.Now().Before(jobDeadline) {
		job, readErr := queue.readJob(infohash)
		lastReadErr = readErr
		if readErr == nil && job.State == "complete" {
			completedJob = job
			break
		}
		if readErr == nil && job.State == "blocked" {
			t.Fatalf("qBittorrent completion job blocked after %d attempts", job.Attempts)
		}
		if readErr == nil {
			lastJob = job
		}
		select {
		case <-ctx.Done():
			t.Fatal("completion queue did not finalize qBittorrent torrent before test deadline")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if completedJob.State != "complete" {
		hookCallsBytes, _ := os.ReadFile(hookCalls)
		hookArgsBytes, _ := os.ReadFile(hookCapture)
		qbLog, _ := os.ReadFile(filepath.Join(base, "qbittorrent.log"))
		if len(qbLog) > 2048 {
			qbLog = qbLog[len(qbLog)-2048:]
		}
		t.Fatalf("production completion worker did not publish qBittorrent torrent: state=%q attempts=%d entries=%d last_read_error=%v hook_invocations=%d hook_args=%q qbittorrent_log_tail=%q", lastJob.State, lastJob.Attempts, len(lastJob.Entries), lastReadErr, len(hookCallsBytes), hookArgsBytes, qbLog)
	}
	if len(completedJob.Entries) != len(originals) {
		t.Fatalf("completed final entry count=%d want=%d", len(completedJob.Entries), len(originals))
	}
	seenFinals := make(map[string]bool, len(originals))
	for _, entry := range completedJob.Entries {
		if !strings.HasPrefix(entry.File, "Release/") {
			t.Fatalf("completed final escaped torrent root: %q", entry.File)
		}
		name := strings.TrimPrefix(entry.File, "Release/")
		expected, ok := originals[name]
		if !ok || seenFinals[name] || entry.Size != int64(len(expected)) {
			t.Fatalf("unexpected completed final entry %q size=%d", entry.File, entry.Size)
		}
		if live && entry.ID == "" {
			t.Fatalf("provider final ID is missing for %s", entry.File)
		}
		seenFinals[name] = true
		sum := sha256.Sum256(expected)
		if entry.SHA256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("completion receipt SHA-256 mismatch for %s", entry.File)
		}
	}
	if len(seenFinals) != len(originals) {
		t.Fatalf("unique completed final count=%d want=%d", len(seenFinals), len(originals))
	}
	if live {
		if err := completionCrashWrite(filepath.Join(base, "live-final-receipts.json"), struct {
			ScopeRoot string
			Job       completionJob
			Ledger    chunkfs.TransferBudgetStats
		}{root, completedJob, liveBudget.Stats()}); err != nil {
			t.Fatal("durable final receipt audit unavailable")
		}
	}
	for name, expected := range originals {
		got, err := os.ReadFile(filepath.Join(mnt, "Release", filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(got, expected) {
			t.Fatalf("FUSE result mismatch for %s: %v", name, err)
		}
		gotDigest, wantDigest := sha256.Sum256(got), sha256.Sum256(expected)
		if hex.EncodeToString(gotDigest[:]) != hex.EncodeToString(wantDigest[:]) {
			t.Fatalf("SHA-256 mismatch for %s", name)
		}
	}
	if seedGets.Load() == 0 {
		t.Fatal("qBittorrent did not fetch the loopback webseed")
	}
	var hookArgs []string
	hookDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(hookDeadline) {
		if calls, err := os.ReadFile(hookCalls); err == nil && len(calls) > 0 {
			if data, readErr := os.ReadFile(hookCapture); readErr == nil {
				hookArgs = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("qBittorrent completion hook did not run")
		case <-time.After(100 * time.Millisecond):
		}
	}
	wantHookArgs := []string{"-action", "enqueue-completion", "-completion-queue", queueDir, "-completion-infohash", infohash}
	if !reflect.DeepEqual(hookArgs, wantHookArgs) {
		t.Fatalf("qBittorrent completion hook argv mismatch: got %q want %q", hookArgs, wantHookArgs)
	}
	if calls, err := os.ReadFile(hookCalls); err != nil || string(calls) != "x" {
		t.Fatalf("qBittorrent completion hook invocation count=%q err=%v", calls, err)
	}
	time.Sleep(500 * time.Millisecond)
	if calls, err := os.ReadFile(hookCalls); err != nil || string(calls) != "x" {
		t.Fatalf("qBittorrent completion hook was invoked more than once: count=%q err=%v", calls, err)
	}
	writeProbe, err := os.OpenFile(filepath.Join(mnt, "Release", "alpha", "a.bin"), os.O_WRONLY, 0)
	if err == nil {
		_, err = writeProbe.Write([]byte{0})
		_ = writeProbe.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatalf("completed qBittorrent final still accepts writes: %v", err)
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("stop qBittorrent: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("qBittorrent did not exit cleanly after SIGINT: %v", err)
	}
	stopped = true
	_ = logFile.Close()
	if err := exec.Command("fusermount3", "-u", mnt).Run(); err != nil {
		t.Fatalf("unmount qBittorrent FUSE test: %v", err)
	}
	select {
	case err := <-mountDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("FUSE process did not exit")
	}
	if live {
		if err := liveBudget.Close(); err != nil {
			t.Fatal("close RW transfer ledger before cold reopen")
		}
		readClient, err := sdk.NewReadOnly(privateJSONCredentials{path: token})
		if err != nil || readClient.ProfileReachable(ctx) != nil {
			t.Fatal("fresh read-only provider client preflight failed")
		}
		readAdapter, err := chunkfs.NewSberDiskPublicationAdapter(readClient, nil, root, filepath.Join(base, "journal"), 65536, qbittorrentLiveMaxFinalBytes)
		if err != nil {
			t.Fatal("cold read-only publication adapter unavailable")
		}
		liveBudget, err = chunkfs.NewTransferBudget(readAdapter, state, root, qbittorrentLiveTransferCap, 65536, qbittorrentLiveMaxFinalBytes)
		if err != nil {
			t.Fatal("cold read-only transfer ledger reopen failed")
		}
		store = liveBudget
	} else {
		store = chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	}
	mountDone = make(chan error, 1)
	go func() {
		mountDone <- runMultiMountLifecycleLayout(mnt, state, store, 65536, 4<<20, 8<<20, qbittorrentLiveMaxFinalBytes, true, queueDir, nil, nil, queueDir, networkPolicy{MaxRequests: 4, BytesPerSecond: 4 << 20})
	}()
	for i := 0; i < 100; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			break
		}
		select {
		case err := <-mountDone:
			t.Fatalf("cold read-only FUSE mount failed: %v", err)
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	if exec.Command("mountpoint", "-q", mnt).Run() != nil {
		t.Fatal("cold read-only FUSE mount did not become ready")
	}
	for name, expected := range originals {
		got, err := os.ReadFile(filepath.Join(mnt, "Release", filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(got, expected) {
			t.Fatalf("cold final-only FUSE read mismatch for %s: %v", name, err)
		}
	}
	if err := exec.Command("fusermount3", "-u", mnt).Run(); err != nil {
		t.Fatalf("unmount cold qBittorrent FUSE test: %v", err)
	}
	select {
	case err := <-mountDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cold FUSE process did not exit")
	}
	marker := "QBITTORRENT_POSIX_KERNEL_FUSE_COMPLETION_AND_COLD_FINAL_PASS"
	if live {
		if err := completionCrashWrite(filepath.Join(base, "live-cold-audit.json"), struct {
			ScopeRoot     string
			ColdFinalRead bool
			EROFS         bool
			Ledger        chunkfs.TransferBudgetStats
			FinalReceipts []completionEntry
		}{root, true, true, liveBudget.Stats(), completedJob.Entries}); err != nil {
			t.Fatal("durable cold read-only audit unavailable")
		}
		marker = "QBITTORRENT_SBERDISK_POSIX_KERNEL_FUSE_COMPLETION_AND_COLD_FINAL_PASS"
		stats := liveBudget.Stats()
		t.Logf("%s scope=%s version=%s files=%d bytes=%d reserved_bytes=%d attempts=%d", marker, root, strings.TrimSpace(string(version)), len(originals), len(originals["alpha/a.bin"])+len(originals["beta/b.bin"]), stats.ReservedBytes, stats.AttemptedOps)
	} else {
		t.Logf("%s version=%s files=%d bytes=%d", marker, strings.TrimSpace(string(version)), len(originals), len(originals["alpha/a.bin"])+len(originals["beta/b.bin"]))
	}
}
