//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Two entirely separate STOCK Transmission clients download two independent
// private torrents at the same time into ONE kernel FUSE mount. FUSE shares
// one persistent namespace, one 16-MiB read cache and one durable global
// cloud payload admission ledger for both torrents.
//
// Every SDK HTTPS request is forcibly routed to an httptest server; any
// unexpected external destination fails. The torrents have no external
// peers (private flag + a loopback tracker with an empty peer list).
func TestV103TwoConcurrentStockTransmissionTorrentsSDKKernelFUSE(t *testing.T) {
	for _, bin := range []string{"transmission-cli", "transmission-create", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("offline test dependency %s missing", bin)
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 190*time.Second)
	defer cancel()
	const cloudRoot = "/_go_sberdisk_rwtest_v96mockonly"
	const block int64 = 65536
	base := t.TempDir()
	state := filepath.Join(base, "state")
	journal := filepath.Join(base, "sdk-journal")
	mnt := filepath.Join(base, "mnt")
	seeds := filepath.Join(base, "webseed")
	for _, name := range []string{state, journal, mnt, seeds} {
		if err := os.MkdirAll(name, 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Independent fixture bytes: two distinct multi-file torrents whose
	// file sizes deliberately straddle the 64KiB immutable block boundary.
	sources := map[string]map[string][]byte{
		"Alpha": {"alpha-a.bin": make([]byte, 524288), "alpha-b.bin": make([]byte, 393216)},
		"Beta":  {"beta-a.bin": make([]byte, 655360), "beta-b.bin": make([]byte, 262144)},
	}
	rng := rand.New(rand.NewSource(1032026))
	fileCount, totalBytes := 0, 0
	for top, files := range sources {
		if err := os.Mkdir(filepath.Join(seeds, top), 0700); err != nil {
			t.Fatal(err)
		}
		for name, p := range files {
			if _, err := rng.Read(p); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(seeds, top, name), p, 0600); err != nil {
				t.Fatal(err)
			}
			fileCount++
			totalBytes += len(p)
		}
	}
	mock := newV96Cloud()
	api := httptest.NewTLSServer(mock)
	defer api.Close()
	addr := api.Listener.Addr().String()
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, hostport string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(hostport)
		if err != nil || port != "443" ||
			(host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, fmt.Errorf("v103 denied any external SDK dial")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
	}
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true} // strictly loopback TEST ONLY
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = original }()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, cloudRoot, journal)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, writer, cloudRoot, block, 100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := chunkfs.NewTransferBudget(adapter, state, cloudRoot, 100_000_000, block, 100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()

	// The webseed barrier guarantees both clients request data during one
	// shared interval. A sequential execution would block and fail.
	barrier := make(chan struct{})
	seen := map[string]bool{}
	var barrierMu sync.Mutex
	var simultaneous atomic.Int64
	var webseedGets atomic.Int64
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
			http.Error(w, "loopback only", 403)
			return
		}
		if r.URL.Path == "/announce" {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("d8:intervali2e5:peers0:e"))
			return
		}
		var top string
		switch {
		case strings.HasPrefix(r.URL.Path, "/Alpha/"):
			top = "Alpha"
		case strings.HasPrefix(r.URL.Path, "/Beta/"):
			top = "Beta"
		default:
			http.NotFound(w, r)
			return
		}
		webseedGets.Add(1)
		barrierMu.Lock()
		seen[top] = true
		if len(seen) == 2 {
			select {
			case <-barrier:
			default:
				close(barrier)
			}
		}
		barrierMu.Unlock()
		select {
		case <-barrier:
			simultaneous.Add(1)
		case <-ctx.Done():
			http.Error(w, "concurrent clients not observed", 503)
			return
		}
		http.FileServer(http.Dir(seeds)).ServeHTTP(w, r)
	}))
	defer web.Close()
	type torrentProc struct {
		top      string
		cmd      *exec.Cmd
		log      *os.File
		logPath  string
		complete string
		started  bool
		stopped  bool
	}
	jobs := []*torrentProc{{top: "Alpha"}, {top: "Beta"}}
	for i, job := range jobs {
		torrent := filepath.Join(base, job.top+".torrent")
		create := exec.CommandContext(ctx, "transmission-create", "-p", "-s", "256",
			"-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(seeds, job.top))
		if data, err := create.CombinedOutput(); err != nil {
			t.Fatalf("torrent %s: %v %s", job.top, err, data)
		}
		cfg := filepath.Join(base, "transmission-config-"+job.top)
		if err := os.Mkdir(cfg, 0700); err != nil {
			t.Fatal(err)
		}
		job.complete = filepath.Join(base, "complete-"+job.top)
		finish := filepath.Join(base, "complete-"+job.top+".sh")
		if err := os.WriteFile(finish, []byte("#!/bin/sh\nprintf complete > \""+job.complete+"\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		job.cmd = exec.CommandContext(ctx, "transmission-cli", "-M", "-g", cfg, "-w", mnt,
			"-p", fmt.Sprint(51610+i), "-f", finish, torrent)
		job.cmd.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=",
			"NO_PROXY=localhost,127.0.0.1", "http_proxy=", "https_proxy=", "all_proxy=")
		job.logPath = filepath.Join(base, "transmission-"+job.top+".log")
		job.log, err = os.OpenFile(job.logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			t.Fatal(err)
		}
		job.cmd.Stdout = job.log
		job.cmd.Stderr = job.log
	}
	t.Cleanup(func() {
		for _, job := range jobs {
			if job.started && !job.stopped && job.cmd.Process != nil {
				_ = job.cmd.Process.Kill()
				_ = job.cmd.Wait()
			}
			if job.log != nil {
				_ = job.log.Close()
			}
		}
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			_ = exec.Command("fusermount3", "-uz", mnt).Run()
		}
	})
	mount := func() chan error {
		done := make(chan error, 1)
		go func() { done <- runMultiWithStore(mnt, state, budget, block, 262144, 524288, 100_000_000) }()
		for i := 0; i < 110; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				return done
			}
			select {
			case err := <-done:
				t.Fatalf("FUSE stopped on mount: %v", err)
			default:
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("FUSE did not mount")
		return nil
	}
	unmount := func(done chan error) {
		if data, err := exec.Command("fusermount3", "-u", mnt).CombinedOutput(); err != nil {
			t.Fatalf("FUSE unmount: %v: %s", err, data)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("FUSE server did not stop")
		}
	}
	mounted := mount()
	// Start both jobs BEFORE waiting for either; webseed barrier proves
	// that their network data phase overlaps.
	for _, job := range jobs {
		if err := job.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		job.started = true
	}
	completed := map[string]bool{}
	deadline := time.NewTimer(120 * time.Second)
	defer deadline.Stop()
	for len(completed) < len(jobs) {
		for _, job := range jobs {
			if completed[job.top] {
				continue
			}
			if _, err := os.Stat(job.complete); err == nil {
				completed[job.top] = true
			}
		}
		if len(completed) == len(jobs) {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("concurrent Transmission timeout")
		case <-deadline.C:
			for _, job := range jobs {
				logData, _ := os.ReadFile(job.logPath)
				if len(logData) > 1800 {
					logData = logData[len(logData)-1800:]
				}
				t.Logf("%s incomplete; Transmission tail: %s", job.top, logData)
			}
			t.Fatal("concurrent torrents did not complete")
		default:
			time.Sleep(200 * time.Millisecond)
		}
	}
	select {
	case <-barrier:
	default:
		t.Fatal("both torrent clients did not reach the concurrent webseed barrier")
	}
	if simultaneous.Load() < 2 || webseedGets.Load() < 2 {
		t.Fatal("two independent concurrent local webseed requests not proven")
	}
	for top, files := range sources {
		for name, original := range files {
			f, err := os.Open(filepath.Join(mnt, top, name))
			if err != nil {
				t.Fatal(err)
			}
			h := sha256.New()
			n, err := io.Copy(h, f)
			_ = f.Close()
			digest := sha256.Sum256(original)
			if err != nil || n != int64(len(original)) || !bytes.Equal(h.Sum(nil), digest[:]) {
				t.Fatalf("Transmission/FUSE content mismatch %s/%s: %v", top, name, err)
			}
		}
	}
	for _, job := range jobs {
		_ = job.cmd.Process.Signal(os.Interrupt)
		_ = job.cmd.Wait()
		job.stopped = true
		_ = job.log.Close()
		job.log = nil
	}
	unmount(mounted)
	// All torrents have stopped; publish ALL verified final normal files
	// through the same SDK ledger, then GC each one's historical chunks.
	for top, files := range sources {
		for name, data := range files {
			digest := sha256.Sum256(data)
			sha := hex.EncodeToString(digest[:])
			logical := top + "/" + name
			if err := runStoreAction("finalize", state, budget, logical, sha, int64(len(data)),
				block, 262144, 524288, 100_000_000, true, false); err != nil {
				t.Fatalf("finalize %s: %v", logical, err)
			}
			if err := runStoreAction("cleanup", state, budget, logical, sha, int64(len(data)),
				block, 262144, 524288, 100_000_000, false, true); err != nil {
				t.Fatalf("source cleanup %s: %v", logical, err)
			}
		}
	}
	mounted = mount()
	for top, files := range sources {
		for name, original := range files {
			got, err := os.ReadFile(filepath.Join(mnt, top, name))
			if err != nil || !bytes.Equal(got, original) {
				t.Fatalf("post-GC FUSE readback %s/%s: %v", top, name, err)
			}
		}
	}
	unmount(mounted)
	mock.mu.Lock()
	uploads, deletes := mock.uploads, mock.deletes
	inventory := make(map[string][]byte, len(mock.files))
	for key, data := range mock.files {
		inventory[key] = append([]byte(nil), data...)
	}
	mock.mu.Unlock()
	if len(inventory) != fileCount || deletes == 0 || uploads <= fileCount {
		t.Fatalf("bad final-only inventory objects=%d expected=%d uploads=%d deletes=%d",
			len(inventory), fileCount, uploads, deletes)
	}
	for key, data := range inventory {
		if !strings.HasPrefix(key, cloudRoot+"/final/") {
			t.Fatal("cloud contains a temporary chunk after full GC")
		}
		name := filepath.Base(key)
		found := false
		for _, files := range sources {
			if expected, exists := files[name]; exists {
				if !bytes.Equal(expected, data) {
					t.Fatalf("final object differs: %s", name)
				}
				found = true
			}
		}
		if !found {
			t.Fatal("cloud contains unexpected ordinary final object")
		}
	}
	pending, err := sdk.ListSandboxPendingUploads(cloudRoot, journal)
	if err != nil || len(pending) != 0 {
		t.Fatalf("SDK has pending uploads=%d: %v", len(pending), err)
	}
	stats := budget.Stats()
	if stats.ReservedBytes <= 0 || stats.ReservedBytes > stats.MaximumBytes || stats.AttemptedOps == 0 {
		t.Fatalf("durable budget invalid: %+v", stats)
	}
	t.Logf("V103_TWO_CONCURRENT_REAL_TRANSMISSION_SDK_FUSE_PASS torrents=2 final_files=%d final_bytes=%d uploads=%d deletes=%d reserved_payload_bytes=%d requests=%d",
		fileCount, totalBytes, uploads, deletes, stats.ReservedBytes, stats.AttemptedOps)
}
