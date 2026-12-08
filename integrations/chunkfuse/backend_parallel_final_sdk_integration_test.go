//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// A 9-MiB multi-block file crosses the 8-MiB in-memory prefetch limit.
// It exercises REAL SDK HTTPS uploads and downloads against a strictly
// loopback-only provider. No account credentials or external Internet.
func TestV108RealSDKHTTPS34MiBParallelFinalAndGC(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_v96mockonly"
	const block int64 = 1 << 20
	const finalBytes = 34*block + 123
	ctx, cancel := context.WithTimeout(context.Background(), 130*time.Second)
	defer cancel()
	local := t.TempDir()
	journal := filepath.Join(local, "sdk-journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	remote := newV96Cloud()
	var inflight, peak atomic.Int64
	tracked := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/download/file/") {
			n := inflight.Add(1)
			for {
				previous := peak.Load()
				if previous >= n || peak.CompareAndSwap(previous, n) {
					break
				}
			}
			defer inflight.Add(-1)
			time.Sleep(13 * time.Millisecond)
		}
		remote.ServeHTTP(w, r)
	})
	server := httptest.NewTLSServer(tracked)
	defer server.Close()
	origin := http.DefaultTransport
	transport := origin.(*http.Transport).Clone()
	transport.Proxy = nil
	addr := server.Listener.Addr().String()
	transport.DialContext = func(ctx context.Context, network, hostport string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(hostport)
		if err != nil || port != "443" ||
			(host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, fmt.Errorf("v108 strictly disallows external cloud host")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
	}
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true} // LOOPBACK ONLY
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = origin }()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, writer, root, block, 100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	volDir := filepath.Join(local, "volume")
	volume, err := chunkfs.Open(chunkfs.Options{Dir: volDir, Store: adapter, BlockBytes: block, MaxStageBytes: 2 << 20, MaxSizeBytes: 100_000_000})
	if err != nil {
		t.Fatal(err)
	}
	original := make([]byte, finalBytes)
	for i := range original {
		original[i] = byte((i*37 + 11) % 251)
	}
	for i := int64(0); i < int64(len(original)); i += block {
		end := i + block
		if end > int64(len(original)) {
			end = int64(len(original))
		}
		part := original[int(i):int(end)]
		if n, err := volume.WriteAt(ctx, part, i); err != nil || n != len(part) {
			t.Fatalf("SDK immutable block upload at %d: %d %v", i, n, err)
		}
	}
	if err := volume.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	expected := sha256.Sum256(original)
	key := fmt.Sprintf("final/%s/parallel-v108.bin", volume.VolumeID())
	if err := volume.Finalize(ctx, key, int64(len(original)), hex.EncodeToString(expected[:])); err != nil {
		t.Fatalf("34MiB ordered parallel source to SDK HTTPS multipart failed: %v", err)
	}
	receipt, ok := volume.FinalState()
	if !ok || !receipt.Verified || receipt.Size != int64(len(original)) {
		t.Fatalf("final receipt not verified: %+v", receipt)
	}
	if err := volume.GarbageCollect(ctx); err != nil {
		t.Fatal(err)
	}
	if err := volume.Close(); err != nil {
		t.Fatal(err)
	}
	remote.mu.Lock()
	inventory := make(map[string][]byte, len(remote.files))
	for path, data := range remote.files {
		inventory[path] = append([]byte(nil), data...)
	}
	uploads, deletes := remote.uploads, remote.deletes
	remote.mu.Unlock()
	if len(inventory) != 1 || uploads != 36 || deletes != 35 {
		t.Fatalf("expected 35 chunks + 1 final, then 35 GC: objects=%d uploads=%d deletes=%d",
			len(inventory), uploads, deletes)
	}
	for k, data := range inventory {
		if !strings.HasPrefix(k, root+"/final/") || !bytes.Equal(data, original) {
			t.Fatalf("non-final cloud chunk or invalid ordinary file: %s", k)
		}
	}
	volume, err = chunkfs.Open(chunkfs.Options{Dir: volDir, Store: adapter, BlockBytes: block, MaxStageBytes: 2 << 20, MaxSizeBytes: 100_000_000})
	if err != nil {
		t.Fatal(err)
	}
	defer volume.Close()
	got := make([]byte, len(original))
	if n, err := volume.ReadAt(ctx, got, 0); err != nil || n != len(original) || !bytes.Equal(got, original) {
		t.Fatalf("post-GC SDK FUSE-volume byte-exact readback %d %v", n, err)
	}
	pending, err := sdk.ListSandboxPendingUploads(root, journal)
	if err != nil || len(pending) > 0 {
		t.Fatalf("unexpected SDK upload session quarantine: %d %v", len(pending), err)
	}
	if peak.Load() < 2 || peak.Load() > 4 {
		t.Fatalf("expected 2-4 concurrent TLS GETs for large final; peak=%d", peak.Load())
	}
	t.Logf("V108_REAL_SDK_HTTPS_34MIB_PARALLEL_FINAL_GC_PASS bytes=%d uploads=%d deletes=%d peak_gets=%d", finalBytes, uploads, deletes, peak.Load())
}
