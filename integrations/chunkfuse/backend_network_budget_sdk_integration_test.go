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
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestV110RealSDKHTTPSNamespaceMixedNetworkAdmissionAndFinalGC(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_v96mockonly"
	const block int64 = 65536
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	base := t.TempDir()
	journal := filepath.Join(base, "sdk-journal")
	if err := os.MkdirAll(journal, 0700); err != nil {
		t.Fatal(err)
	}
	mock := newV96Cloud()
	server := httptest.NewTLSServer(mock)
	defer server.Close()
	originalTransport := http.DefaultTransport
	tr := originalTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	addr := server.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, network, hostport string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(hostport)
		if err != nil || port != "443" || (host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, fmt.Errorf("v110 blocked external SDK dial")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
	}
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true} // ONLY loopback emulator
	http.DefaultTransport = tr
	defer func() { http.DefaultTransport = originalTransport }()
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
	ns, err := openNamespaceWithConfig(filepath.Join(base, "state"), adapter, block, 1<<20, 4<<20, 100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	if ns.networkBudget == nil {
		t.Fatal("live namespace did not initialize shared network gate")
	}
	item, err := ns.create(nsRoot, "v110-net-io.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	v := ns.volume(item.ID)
	expected := make([]byte, 3*block+71)
	for i := range expected {
		expected[i] = byte((i*17 + 31) % 251)
	}
	if n, err := v.WriteAt(ctx, expected, 0); err != nil || n != len(expected) {
		t.Fatalf("staging: %d %v", n, err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	afterWrites := ns.networkBudget.Stats()
	if afterWrites.Active != 0 || afterWrites.ApplicationBytes < uint64(len(expected)) {
		t.Fatalf("chunk uploads bypassed shared network gate: %+v", afterWrites)
	}
	// The upload verification GET populated the LRU. Close/reopen the
	// namespace to force a genuinely uncached remote FUSE read.
	ns.close()
	ns, err = openNamespaceWithConfig(filepath.Join(base, "state"), adapter, block, 1<<20, 4<<20, 100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	v = ns.volume(item.ID)
	if v == nil {
		t.Fatal("restored volume missing")
	}
	beforeGET := ns.networkBudget.Stats()
	// A fresh namespace ReadAt must charge remote bytes; a second
	// identical read must be a cache hit with zero extra WAN admission.
	got := make([]byte, len(expected))
	n, err := v.ReadAt(ctx, got, 0)
	if err != nil || n != len(expected) || !bytes.Equal(got, expected) {
		t.Fatalf("FUSE remote read %d %v", n, err)
	}
	afterGET := ns.networkBudget.Stats()
	if afterGET.ApplicationBytes <= beforeGET.ApplicationBytes {
		t.Fatal("remote GET bypassed network admission")
	}
	n, err = v.ReadAt(ctx, got, 0)
	if err != nil || n != len(expected) {
		t.Fatalf("cached FUSE read %d %v", n, err)
	}
	if current := ns.networkBudget.Stats().ApplicationBytes; current != afterGET.ApplicationBytes {
		t.Fatalf("warm cache incorrectly consumed WAN budget: before=%d after=%d", afterGET.ApplicationBytes, current)
	}
	hash := sha256.Sum256(expected)
	key := "final/" + v.VolumeID() + "/v110.bin"
	if err := v.Finalize(ctx, key, int64(len(expected)), hex.EncodeToString(hash[:])); err != nil {
		t.Fatal(err)
	}
	if rec, ok := v.FinalState(); !ok || !rec.Verified {
		t.Fatal("real SDK final not verified")
	}
	if err := v.GarbageCollect(ctx); err != nil {
		t.Fatal(err)
	}
	n, err = v.ReadAt(ctx, got, 0)
	if err != nil || n != len(expected) || !bytes.Equal(got, expected) {
		t.Fatalf("final range read after GC %d %v", n, err)
	}
	finalStats := ns.networkBudget.Stats()
	if finalStats.Active != 0 || finalStats.ApplicationBytes <= afterGET.ApplicationBytes || finalStats.Peak > 8 {
		t.Fatalf("final read/upload/GC bypassed network gate: %+v", finalStats)
	}
	mock.mu.Lock()
	uploads, deletes, remaining := mock.uploads, mock.deletes, len(mock.files)
	mock.mu.Unlock()
	if uploads != 5 || deletes != 4 || remaining != 1 {
		t.Fatalf("unexpected HTTPS SDK object lifecycle: uploads=%d deletes=%d files=%d", uploads, deletes, remaining)
	}
	t.Logf("V110_REAL_SDK_HTTPS_NAMESPACE_ALL_IO_NETWORK_GATED_PASS uploads=%d deletes=%d payload_admitted=%d peak_requests=%d",
		uploads, deletes, finalStats.ApplicationBytes, finalStats.Peak)
}

func TestV110NamespaceNetworkPolicyOverridesAndFailClosed(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "state")
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "mockcloud")}
	policy := networkPolicy{MaxRequests: 2, BytesPerSecond: 1 << 20}
	ns, err := openNamespaceWithConfig(state, store, 4096, 8192, 16384, 0, policy)
	if err != nil {
		t.Fatal(err)
	}
	got := ns.networkBudget.Stats()
	if got.Limit != 2 || got.RateBytesPerSecond != 1<<20 {
		t.Fatalf("network CLI override not honored by mount: %+v", got)
	}
	ns.close()
	if _, err := openNamespaceWithConfig(state, store, 4096, 8192, 16384, 0, networkPolicy{}); err == nil {
		t.Fatal("zero/invalid network policy silently became unlimited")
	}
	t.Log("V110_MOUNT_NETWORK_POLICY_OVERRIDE_AND_FAIL_CLOSED_PASS")
}
