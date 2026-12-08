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
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// v97 closes the full integration chain with the STOCK Transmission client:
// local HTTP webseed -> Transmission -> Linux kernel FUSE -> chunkfs ->
// production SDK -> strictly local HTTPS simulated SberDisk -> verified
// ordinary final objects -> explicit temp chunk cleanup -> FUSE remount.
// No account token or real provider is accessed. No external torrent peer.
func TestV97RealTransmissionKernelFUSESDKHTTPSLoopback(t *testing.T) {
	for _, bin := range []string{"transmission-cli", "transmission-create", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not installed in offline Linux test container", bin)
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("no Linux FUSE device")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 140*time.Second)
	defer cancel()
	const root = "/_go_sberdisk_rwtest_v96mockonly"
	private := t.TempDir()
	state := filepath.Join(private, "state")
	journal := filepath.Join(private, "sdk-journal")
	mnt := filepath.Join(private, "mnt")
	seed := filepath.Join(private, "seeding")
	cfg := filepath.Join(private, "transmission-config")
	for _, dir := range []string{state, journal, mnt, cfg, filepath.Join(seed, "Release")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Independent trusted content, not sourced from the FUSE destination.
	originals := map[string][]byte{
		"episode1.bin": make([]byte, 786432),
		"episode2.bin": make([]byte, 524288),
	}
	rng := rand.New(rand.NewSource(975))
	for name, p := range originals {
		if _, err := rng.Read(p); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(seed, "Release", name), p, 0600); err != nil {
			t.Fatal(err)
		}
	}
	mock := newV96Cloud()
	api := httptest.NewTLSServer(mock)
	defer api.Close()
	// Host-specific local TLS transport. Reject all Internet destinations.
	addr := api.Listener.Addr().String()
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, hostport string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(hostport)
		if err != nil || port != "443" ||
			(host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, fmt.Errorf("v97 refuses external SDK destination")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
	}
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true} // TEST TLS ONLY
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = original }()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, writer, root, 65536, 100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	// The v99 durable transfer admission wraps THE SAME production SDK
	// path used by the guard-enabled cloud CLI.
	metered, err := chunkfs.NewTransferBudget(adapter, state, root, 40_000_000, 65536, 100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	defer metered.Close()
	// Both tracker and webseed respond ONLY to loopback clients. The torrent
	// has the private flag and the tracker returns no external peer records.
	var webseedGets atomic.Int64
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
			http.Error(w, "loopback only", 403)
			return
		}
		if r.URL.Path == "/announce" {
			if r.URL.Query().Get("info_hash") == "" || r.URL.Query().Get("peer_id") == "" {
				http.Error(w, "missing private torrent query", 400)
				return
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("d8:intervali2e5:peers0:e"))
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/Release/") {
			http.NotFound(w, r)
			return
		}
		webseedGets.Add(1)
		http.FileServer(http.Dir(seed)).ServeHTTP(w, r)
	}))
	defer web.Close()
	torrentPath := filepath.Join(private, "private-v97.torrent")
	makeTorrent := exec.CommandContext(ctx, "transmission-create", "-p", "-s", "256",
		"-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrentPath, filepath.Join(seed, "Release"))
	if output, err := makeTorrent.CombinedOutput(); err != nil {
		t.Fatalf("create private local fixture: %v: %s", err, output)
	}
	t.Cleanup(func() {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			_ = exec.Command("fusermount3", "-uz", mnt).Run()
		}
	})
	mount := func() chan error {
		done := make(chan error, 1)
		go func() { done <- runMultiWithStore(mnt, state, metered, 65536, 262144, 524288, 100_000_000) }()
		for i := 0; i < 100; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				return done
			}
			select {
			case err := <-done:
				t.Fatalf("FUSE mount ended: %v", err)
			default:
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("FUSE mount failed")
		return done
	}
	unmount := func(done chan error) {
		if out, err := exec.Command("fusermount3", "-u", mnt).CombinedOutput(); err != nil {
			t.Fatalf("FUSE unmount: %v %s", err, out)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("FUSE mount process did not exit")
		}
	}
	done := mount()
	complete := filepath.Join(private, "transmission-verified")
	finish := filepath.Join(private, "complete.sh")
	if err := os.WriteFile(finish, []byte("#!/bin/sh\nprintf done > "+complete+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	proc := exec.CommandContext(ctx, "transmission-cli", "-M", "-g", cfg, "-w", mnt,
		"-p", "51547", "-f", finish, torrentPath)
	proc.Env = append(os.Environ(), "HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=",
		"NO_PROXY=127.0.0.1,localhost", "http_proxy=", "https_proxy=", "all_proxy=")
	logPath := filepath.Join(private, "transmission.log")
	logfile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal(err)
	}
	proc.Stdout = logfile
	proc.Stderr = logfile
	if err := proc.Start(); err != nil {
		logfile.Close()
		t.Fatal(err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped && proc.Process != nil {
			_ = proc.Process.Kill()
			_, _ = proc.Process.Wait()
		}
	})
	finished := false
	for i := 0; i < 125; i++ {
		if _, err := os.Stat(complete); err == nil {
			finished = true
			break
		}
		if ctx.Err() != nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !finished {
		_ = proc.Process.Kill()
		_, _ = proc.Process.Wait()
		stopped = true
		_ = logfile.Close()
		data, _ := os.ReadFile(logPath)
		if len(data) > 3000 {
			data = data[len(data)-3000:]
		}
		t.Fatalf("Transmission did not finish local webseed torrent: %s", data)
	}
	for name, expected := range originals {
		f, err := os.Open(filepath.Join(mnt, "Release", name))
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		n, err := io.Copy(h, f)
		_ = f.Close()
		exp := sha256.Sum256(expected)
		if err != nil || n != int64(len(expected)) || !bytes.Equal(h.Sum(nil), exp[:]) {
			t.Fatalf("FUSE byte verification failed for %s (%d %v)", name, n, err)
		}
	}
	// Transmission is allowed to exit before dismounting, proving close/fsync
	// semantics and avoiding FUSE unmount while an app owns file handles.
	_ = proc.Process.Signal(os.Interrupt)
	_ = proc.Wait()
	stopped = true
	_ = logfile.Close()
	unmount(done)
	for name, data := range originals {
		sha := sha256.Sum256(data)
		digest := hex.EncodeToString(sha[:])
		logical := "Release/" + name
		if err := runStoreAction("finalize", state, metered, logical, digest, int64(len(data)),
			65536, 262144, 524288, 100_000_000, true, false); err != nil {
			t.Fatalf("finalize %s: %v", name, err)
		}
		if err := runStoreAction("cleanup", state, metered, logical, digest, int64(len(data)),
			65536, 262144, 524288, 100_000_000, false, true); err != nil {
			t.Fatalf("cleanup %s: %v", name, err)
		}
	}
	done = mount()
	for name, expected := range originals {
		got, err := os.ReadFile(filepath.Join(mnt, "Release", name))
		if err != nil || !bytes.Equal(got, expected) {
			t.Fatalf("post-GC FUSE read %s: %v", name, err)
		}
	}
	unmount(done)
	mock.mu.Lock()
	uploads, deletes := mock.uploads, mock.deletes
	files := make(map[string][]byte, len(mock.files))
	for key, data := range mock.files {
		files[key] = append([]byte(nil), data...)
	}
	mock.mu.Unlock()
	if uploads < 3 || deletes < 2 || len(files) != 2 {
		t.Fatalf("final object inventory uploads=%d deletes=%d objects=%d", uploads, deletes, len(files))
	}
	for key, content := range files {
		if !strings.HasPrefix(key, root+"/final/") {
			t.Fatalf("leftover chunk object %q", key)
		}
		name := filepath.Base(key)
		expected, exists := originals[name]
		if !exists || !bytes.Equal(expected, content) {
			t.Fatalf("unexpected final payload %q", name)
		}
	}
	pending, err := sdk.ListSandboxPendingUploads(root, journal)
	if err != nil || len(pending) != 0 {
		t.Fatalf("SDK session journal pending=%d err=%v", len(pending), err)
	}
	if webseedGets.Load() == 0 {
		t.Fatal("no loopback webseed request observed")
	}
	stats := metered.Stats()
	if stats.ReservedBytes <= 0 || stats.ReservedBytes > stats.MaximumBytes || stats.AttemptedOps == 0 {
		t.Fatalf("durable transfer admission invalid: %+v", stats)
	}
	t.Logf("V99_DURABLE_TRANSFER_ADMISSION_PASS pessimistic_reserved_bytes=%d max_bytes=%d ops=%d", stats.ReservedBytes, stats.MaximumBytes, stats.AttemptedOps)
	t.Logf("V97_REAL_TRANSMISSION_KERNEL_FUSE_SDK_HTTPS_FINAL_GC_PASS files=2 bytes=%s uploads=%d deletes=%d", strconv.Itoa(1310720), uploads, deletes)
}
