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
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestCompletionStockTransmissionProgressWhileFinalHTTPHeld(t *testing.T) {
	completionFairness(t, false)
}
func TestCompletionRealProviderStockTransmissionProgressWhileFinalHTTPHeld(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_COMPLETION_FAIRNESS") != "1" {
		t.Skip("explicit new disposable fairness scope")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("scoped live writes required")
	}
	completionFairness(t, true)
}

type fairnessClient struct {
	proc *exec.Cmd
	done chan struct{}
	log  *os.File
	once sync.Once
}

func (c *fairnessClient) stop(t *testing.T) {
	t.Helper()
	c.once.Do(func() {
		_ = c.proc.Process.Signal(os.Interrupt)
		select {
		case <-c.done:
		case <-time.After(6 * time.Second):
			_ = c.proc.Process.Kill()
			select {
			case <-c.done:
			case <-time.After(3 * time.Second):
				t.Fatal("owned stock client exit unconfirmed")
			}
		}
		_ = c.log.Close()
	})
}

func completionFairness(t *testing.T, live bool) {
	for _, name := range []string{"transmission-cli", "transmission-create", "mountpoint", "fusermount3"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip("stock client/kernel dependency unavailable")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	cli := currentCompletionCLI(t, live)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	t.Cleanup(cancel)
	base, root := t.TempDir(), "/_go_sberdisk_rwtest_v96mockonly"
	if live {
		base = "/data/completion-fairness"
		root = os.Getenv("SBERDISK_LIVE_TEST_ROOT")
		if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v129fairness_[a-f0-9]{16}$`).MatchString(root) {
			t.Fatal("fresh exact fairness scope required")
		}
		if os.Mkdir(base, 0700) != nil {
			t.Fatal("one-use fixture exists; inspect, no reset")
		}
	}
	state, journal, mnt, queue, seed := filepath.Join(base, "state"), filepath.Join(base, "journal"), filepath.Join(base, "mnt"), filepath.Join(base, "queue"), filepath.Join(base, "seed")
	for _, dir := range []string{state, journal, mnt, queue, seed} {
		if os.Mkdir(dir, 0700) != nil {
			t.Fatal("private fixture creation failed")
		}
	}
	const block int64 = 65536
	const maxFile int64 = 1 << 20
	const capBytes int64 = 5_000_000
	originals := [][]byte{make([]byte, 32771), make([]byte, 49157)}
	names := []string{"alpha.bin", "beta.bin"}
	for i, data := range originals {
		if _, err := rand.Read(data); err != nil {
			t.Fatal(err)
		}
		if os.WriteFile(filepath.Join(seed, names[i]), data, 0600) != nil {
			t.Fatal("independent original unavailable")
		}
	}
	var mock *httptest.Server
	if !live {
		mock = httptest.NewTLSServer(newV96Cloud())
		t.Cleanup(mock.Close)
	}
	resume := make(chan struct{})
	var resumeOnce sync.Once
	gate := &completionHTTPGate{held: make(chan struct{}), exited: make(chan struct{}), onlyFirst: true, resume: resume}
	restore := gate.transport(mock)
	t.Cleanup(restore)
	var source sdk.CredentialSource = v96Creds{}
	if live {
		if validateCloudDNS(ctx) != nil {
			t.Fatal("official DNS preflight failed")
		}
		source = privateJSONCredentials{path: "/run/sberdisk/token.json"}
	}
	c, err := sdk.New(source)
	if err != nil {
		t.Fatal(err)
	}
	quota := func() int64 {
		p, err := c.QuoteRaw(ctx)
		if err != nil {
			t.Fatal("quota read unavailable")
		}
		var q struct{ All, Used struct{ Bytes int64 } }
		if json.Unmarshal(p, &q) != nil || q.All.Bytes <= q.Used.Bytes {
			t.Fatal("quota schema/headroom invalid")
		}
		return q.All.Bytes - q.Used.Bytes
	}
	var before int64
	w, err := sdk.NewSandboxWriterWithJournal(c, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	if live {
		if c.ProfileReachable(ctx) != nil {
			t.Fatal("verified TLS authorization unavailable")
		}
		before = quota()
		if before < 16<<20 {
			t.Fatal("quota headroom unavailable")
		}
		if _, err = w.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("scope creation stopped; preserve, no replay")
		}
	}
	a, err := chunkfs.NewSberDiskAdapter(c, w, root, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	store, err := chunkfs.NewTransferBudget(a, state, root, capBytes, block, maxFile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	allowB := make(chan struct{})
	var allowBOnce sync.Once
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/announce" {
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
			return
		}
		if r.URL.Path == "/"+names[1] {
			select {
			case <-allowB:
			case <-r.Context().Done():
				return
			}
		}
		http.FileServer(http.Dir(seed)).ServeHTTP(w, r)
	}))
	t.Cleanup(web.Close)
	torrents, metas := make([]string, 2), make([]completionTorrent, 2)
	for i := range names {
		torrents[i] = filepath.Join(base, fmt.Sprintf("source-%d.torrent", i))
		if _, err = exec.CommandContext(ctx, "transmission-create", "-p", "-s", "16", "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrents[i], filepath.Join(seed, names[i])).CombinedOutput(); err != nil {
			t.Fatal("private stock torrent creation failed")
		}
		if os.Chmod(torrents[i], 0600) != nil {
			t.Fatal("private metainfo mode failed")
		}
		raw, err := os.ReadFile(torrents[i])
		if err != nil {
			t.Fatal(err)
		}
		metas[i], err = parseCompletionTorrent(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	expectedA := sha256.Sum256(originals[0])
	gate.armed = func() bool {
		job, err := q.readJob(metas[0].InfoHash)
		if err != nil || job.State != "verified" || len(job.Entries) != 1 {
			return false
		}
		var m struct{ VolumeID string }
		p, err := os.ReadFile(filepath.Join(state, "volumes", job.Entries[0].ID, "manifest.json"))
		if err != nil || json.Unmarshal(p, &m) != nil {
			return false
		}
		info, err := sdk.ReadSandboxPendingUpload(root, journal, root+"/final/"+m.VolumeID+"/alpha.bin")
		return err == nil && info.SourceSHA256 == hex.EncodeToString(expectedA[:]) && info.ExpectedSize == int64(len(originals[0]))
	}
	var clients []*fairnessClient
	var mounted bool
	var mountDone chan error
	unmount := func() {
		if !mounted {
			return
		}
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("same mount unmount failed")
		}
		select {
		case err := <-mountDone:
			if err != nil {
				t.Fatal("owner exit failed")
			}
			mounted = false
		case <-time.After(20 * time.Second):
			t.Fatal("owner exit unconfirmed; no replacement")
		}
	}
	t.Cleanup(func() {
		resumeOnce.Do(func() { close(resume) })
		allowBOnce.Do(func() { close(allowB) })
		for _, client := range clients {
			client.stop(t)
		}
		unmount()
	})
	mount := func() {
		mountDone = make(chan error, 1)
		go func() {
			mountDone <- runMultiMountWithCompletion(mnt, state, store, block, 128<<10, 256<<10, maxFile, false, queue, completionCrashPolicy())
		}()
		for i := 0; i < 200; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				mounted = true
				return
			}
			select {
			case <-mountDone:
				t.Fatal("owner ended before readiness")
			default:
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("same mount readiness unavailable")
	}
	mount()
	for _, torrent := range torrents {
		if exec.CommandContext(ctx, cli, "-action", "register-completion", "-completion-queue", queue, "-completion-torrent", torrent).Run() != nil {
			t.Fatal("production registration failed")
		}
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	start := func(index int, heldHook bool) (*fairnessClient, string, string) {
		cfg := filepath.Join(base, fmt.Sprintf("client-%d", index))
		if os.Mkdir(cfg, 0700) != nil {
			t.Fatal("private stock config unavailable")
		}
		if os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(`{"dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"cache-size-mb":0}`), 0600) != nil {
			t.Fatal("stock settings failed")
		}
		hook := filepath.Join(base, fmt.Sprintf("hook-%d.sh", index))
		entered, release := hook+".entered", hook+".release"
		script := "#!/bin/sh\nset -eu\n: > " + quote(entered) + "\n"
		if heldHook {
			script += "while [ ! -f " + quote(release) + " ]; do sleep 0.05; done\n"
		}
		script += "exec " + quote(cli) + " -action enqueue-completion -completion-queue " + quote(queue) + "\n"
		if os.WriteFile(hook, []byte(script), 0700) != nil {
			t.Fatal("hook creation failed")
		}
		proc := exec.CommandContext(ctx, "transmission-cli", "-M", "-g", cfg, "-w", mnt, "-p", fmt.Sprint(52550+index), "-f", hook, torrents[index])
		proc.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "http_proxy=", "https_proxy=", "all_proxy=", "NO_PROXY=127.0.0.1,localhost")
		log, err := os.OpenFile(filepath.Join(base, fmt.Sprintf("client-%d.log", index)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		proc.Stdout, proc.Stderr = log, log
		if proc.Start() != nil {
			log.Close()
			t.Fatal("stock client start failed")
		}
		client := &fairnessClient{proc: proc, done: make(chan struct{}), log: log}
		go func() { _ = proc.Wait(); close(client.done) }()
		clients = append(clients, client)
		return client, entered, release
	}
	waitHook := func(client *fairnessClient, entered string) {
		for {
			if _, err := os.Stat(entered); err == nil {
				return
			}
			select {
			case <-client.done:
				t.Fatal("owned client ended before completion hook")
			case <-ctx.Done():
				t.Fatal("same client deadline; no replay")
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	clientA, enteredA, releaseHookA := start(0, true)
	waitHook(clientA, enteredA)
	fdA, err := os.OpenFile(filepath.Join(mnt, names[0]), os.O_RDWR, 0)
	if err != nil {
		t.Fatal("pre-seal descriptor unavailable")
	}
	var sealedSyncDone chan struct{}
	var sealedSyncErr error
	defer func() {
		resumeOnce.Do(func() { close(resume) })
		if sealedSyncDone != nil {
			select {
			case <-sealedSyncDone:
			case <-time.After(20 * time.Second):
				t.Error("owned sealed fsync exit unconfirmed")
				return
			}
		}
		fdA.Close()
	}()
	if os.WriteFile(releaseHookA, []byte("ready"), 0600) != nil {
		t.Fatal("first hook release failed")
	}
	for held := false; !held; {
		select {
		case <-gate.held:
			held = true
		case <-ctx.Done():
			t.Fatal("final HTTP boundary not reached; retain scope")
		case <-time.After(50 * time.Millisecond):
			if job, e := q.readJob(metas[0].InfoHash); e == nil && (job.State == "blocked" || job.State == "complete") {
				t.Fatal("job ended before guarded HTTP boundary; retain, no replay")
			}
		}
	}
	if !gate.verified.Load() {
		t.Fatal("verified upload TLS chain missing")
	}
	t.Log("FIRST_FINAL_HTTP_HELD_SOURCE_SHA_DURABLE")
	// Exec B before starting the parent FD's blocked fsync: closing an
	// inherited FUSE FD during exec can itself wait on that fsync. Its
	// independent webseed body stays gated until fsync is actually pending.
	clientB, enteredB, _ := start(1, false)
	sealedSyncDone = make(chan struct{})
	go func() { sealedSyncErr = fdA.Sync(); close(sealedSyncDone) }()
	select {
	case <-sealedSyncDone:
		t.Fatal("existing sealed FD fsync bypassed in-flight final")
	case <-time.After(50 * time.Millisecond):
	}
	startedB := time.Now()
	allowBOnce.Do(func() { close(allowB) })
	waitHook(clientB, enteredB)
	fdB, err := os.OpenFile(filepath.Join(mnt, names[1]), os.O_RDWR, 0)
	if err != nil {
		t.Fatal("second completed file unavailable")
	}
	defer fdB.Close()
	if err = fdB.Sync(); err != nil {
		t.Fatal("second source fsync failed; preserve uncertain operation, no replay")
	}
	gotB := make([]byte, len(originals[1]))
	if nr, e := fdB.ReadAt(gotB, 0); e != nil || nr != len(gotB) || !bytes.Equal(gotB, originals[1]) {
		t.Fatal("second file readback failed while first final held")
	}
	var tree nsDisk
	p, err := os.ReadFile(filepath.Join(state, "tree.json"))
	if err != nil || json.Unmarshal(p, &tree) != nil {
		t.Fatal("durable namespace unavailable")
	}
	var idB string
	for _, it := range tree.Items {
		if it.Name == names[1] && it.Parent == nsRoot {
			idB = it.ID
		}
	}
	var manifestB struct {
		Blocks  map[string]chunkfs.BlockRef
		Records []chunkfs.Record
		Pending *chunkfs.Intent
	}
	p, err = os.ReadFile(filepath.Join(state, "volumes", idB, "manifest.json"))
	if err != nil || json.Unmarshal(p, &manifestB) != nil || len(manifestB.Blocks) != 1 || len(manifestB.Records) != 0 || manifestB.Pending != nil {
		t.Fatal("second source was not durably cloud-committed")
	}
	var independentBytes int64
	verifyCloud := func(key string, want []byte) {
		e, err := c.Find(ctx, root+"/"+key)
		if err != nil || e.IsFolder || e.Bytes != int64(len(want)) {
			t.Fatal("independent cloud metadata differs")
		}
		var r sdk.DownloadResponse
		if e.DownloadURL != "" {
			r, err = c.DownloadURL(ctx, e.DownloadURL, 0)
		} else {
			r, err = c.Download(ctx, e.ID, 0)
		}
		if err != nil {
			t.Fatal("independent cloud download unavailable")
		}
		p, er := io.ReadAll(io.LimitReader(r.Body, int64(len(want))+1))
		ce := r.Body.Close()
		independentBytes += int64(len(p))
		if er != nil || ce != nil || !bytes.Equal(p, want) {
			t.Fatal("independent cloud bytes differ")
		}
	}
	paddedB := make([]byte, block)
	copy(paddedB, originals[1])
	for _, ref := range manifestB.Blocks {
		verifyCloud(ref.Key, paddedB)
	}
	jobA, err := q.readJob(metas[0].InfoHash)
	if err != nil || jobA.State != "verified" || len(tree.CompletionSeals) != 1 {
		t.Fatal("first final was not still sealed and in flight")
	}
	// The hook's marker is created before it execs the enqueue CLI.
	for {
		jobB, err := q.readJob(metas[1].InfoHash)
		if err != nil || jobB.State != "registered" && jobB.State != "pending" {
			t.Fatal("second stock job entered an unexpected state while the first final was held", err)
		}
		if jobB.State == "pending" {
			break
		}
		select {
		case <-clientB.done:
			t.Fatal("second stock client stopped before durable enqueue")
		case <-ctx.Done():
			t.Fatal("second stock enqueue did not commit behind the held first final")
		case <-time.After(25 * time.Millisecond):
		}
	}
	select {
	case <-resume:
		t.Fatal("first HTTP response resumed prematurely")
	default:
	}
	select {
	case <-sealedSyncDone:
		t.Fatal("sealed FD fsync completed before original final response")
	default:
	}
	progressMillis := time.Since(startedB).Milliseconds()
	if err = completionCrashWrite(filepath.Join(base, "second-progress-boundary.json"), map[string]any{"first_http_held": true, "sealed_fd_fsync_inflight": true, "second_stock_hook": true, "second_fsync": true, "second_read": true, "second_cloud_block_verified": true, "second_progress_ms": progressMillis}); err != nil {
		t.Fatal(err)
	}
	t.Logf("SECOND_STOCK_DOWNLOAD_FSYNC_CLOUD_READ_PASS_WHILE_FIRST_FINAL_HELD elapsed_ms=%d", progressMillis)
	resumeOnce.Do(func() { close(resume) })
	for i, meta := range metas {
		for {
			job, e := q.readJob(meta.InfoHash)
			if e == nil && job.State == "complete" {
				break
			}
			if e == nil && job.State == "blocked" {
				t.Fatal("automatic job blocked; preserve evidence, no replay")
			}
			select {
			case <-ctx.Done():
				t.Fatal("automatic completion deadline")
			case <-time.After(50 * time.Millisecond):
			}
		}
		if i == 0 {
			if _, err = fdA.WriteAt([]byte{0}, 0); !errors.Is(err, syscall.EROFS) {
				t.Fatal("first seal lost after publication")
			}
		}
		clients[i].stop(t)
	}
	if _, err = fdB.WriteAt([]byte{0}, 0); !errors.Is(err, syscall.EROFS) {
		t.Fatal("second seal lost after publication")
	}
	select {
	case <-sealedSyncDone:
		if sealedSyncErr != nil {
			t.Fatal("sealed FD fsync failed after successful final")
		}
	case <-ctx.Done():
		t.Fatal("sealed FD fsync did not drain after final response")
	}
	fdA.Close()
	fdB.Close()
	unmount()
	n, err := openNamespaceWithConfig(state, store, block, 128<<10, 256<<10, maxFile, completionCrashPolicy())
	if err != nil {
		t.Fatal("same namespace reopen failed")
	}
	for i, name := range names {
		v, _, err := n.completionVolume(name)
		if err != nil {
			n.close()
			t.Fatal(err)
		}
		f, ok := v.FinalState()
		if !ok || !f.Verified || f.GCDone {
			n.close()
			t.Fatal("ordinary final/source retention differs")
		}
		verifyCloud(f.Key, originals[i])
	}
	n.close()
	mount()
	for i, name := range names {
		p, err := os.ReadFile(filepath.Join(mnt, name))
		if err != nil || !bytes.Equal(p, originals[i]) {
			t.Fatal("cold remount bytes differ")
		}
	}
	unmount()
	pending, err := sdk.ListSandboxPendingUploads(root, journal)
	if err != nil || len(pending) != 0 {
		t.Fatal("pending SDK operation retained; do not replay")
	}
	var after int64
	if live {
		after = quota()
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	if err = completionCrashWrite(filepath.Join(base, "result.json"), map[string]any{"stock_clients": 2, "first_final_http_held": true, "sealed_fd_fsync_inflight": true, "sealed_fd_fsync_drained": true, "second_progress_before_response": true, "second_progress_ms": progressMillis, "second_source_cloud_verified": true, "both_automatic_finals": true, "both_cold_bytes": true, "both_seals_erofs": true, "sdk_pending": len(pending), "source_blocks_retained": 2, "expected_stored_bytes": 2*block + int64(len(originals[0])+len(originals[1])), "reserved_payload_bytes": store.Stats().ReservedBytes, "payload_cap_bytes": capBytes, "independent_read_bytes": independentBytes, "quota_before": before, "quota_after": after, "memory_peak_bytes": strings.TrimSpace(string(peak))}); err != nil {
		t.Fatal(err)
	}
	t.Log("STOCK_TRANSMISSION_CONCURRENT_DOWNLOAD_DURING_FINAL_HTTP_HOLD_AUTOMATIC_FINALS_COLD_PASS")
}
