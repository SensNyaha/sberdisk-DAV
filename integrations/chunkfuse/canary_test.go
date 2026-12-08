//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestV101CanaryEndToEndSDKHTTPSLoopback(t *testing.T) {
	const sandbox = "/_go_sberdisk_rwtest_v96mockonly"
	const id = "v101safe123456"
	const block int64 = 65536
	const size int64 = 2 << 20
	root := t.TempDir()
	state := filepath.Join(root, "state")
	journal := filepath.Join(root, "sdk-journal")
	for _, p := range []string{state, journal} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	mock := newV96Cloud()
	srv := httptest.NewTLSServer(mock)
	defer srv.Close()
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.Proxy = nil
	endpoint := srv.Listener.Addr().String()
	transport.DialContext = func(ctx context.Context, network, hostport string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(hostport)
		if err != nil || port != "443" || (host != "apigw.sberdisk.ru" &&
			host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, fmt.Errorf("external traffic forbidden by test")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, endpoint)
	}
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = original }()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, sandbox, journal)
	if err != nil {
		t.Fatal(err)
	}
	store, err := chunkfs.NewSberDiskAdapter(client, writer, sandbox, block, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := chunkfs.NewTransferBudget(store, state, sandbox, 50_000_000, block, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	if err := canaryAction(ctx, "canary-write", state, id, size, block, 256<<10, 8<<20, budget); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(ctx, "canary-check", state, id, size, block, 256<<10, 8<<20, budget); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(ctx, "canary-write", state, id, size, block, 256<<10, 8<<20, budget); !errors.Is(err, os.ErrExist) {
		t.Fatalf("unsafe automatic canary retry was not blocked: %v", err)
	}
	mock.mu.Lock()
	beforeDeletes := mock.deletes
	mock.mu.Unlock()
	if beforeDeletes != 0 {
		t.Fatal("canary-write unexpectedly deleted source objects")
	}
	if err := budget.Close(); err != nil {
		t.Fatal(err)
	}
	budget, err = chunkfs.NewTransferBudget(store, state, sandbox, 50_000_000, block, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	if err := canaryAction(ctx, "canary-check", state, id, size, block, 256<<10, 8<<20, budget); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(ctx, "canary-cleanup", state, id, size, block, 256<<10, 8<<20, budget); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(ctx, "canary-check", state, id, size, block, 256<<10, 8<<20, budget); err != nil {
		t.Fatal(err)
	}
	mock.mu.Lock()
	count := len(mock.files)
	deletes := mock.deletes
	uploads := mock.uploads
	var key string
	var actual []byte
	for k, p := range mock.files {
		key = k
		actual = append([]byte(nil), p...)
	}
	mock.mu.Unlock()
	if count != 1 || !strings.HasPrefix(key, sandbox+"/final/") || !strings.HasSuffix(key, "/canary.bin") ||
		int64(len(actual)) != size || deletes < 3 || uploads < 3 {
		t.Fatalf("wrong final inventory files=%d uploads=%d deletes=%d size=%d", count, uploads, deletes, len(actual))
	}
	sha, _ := expectedCanary(id, size, block)
	h := sha256.Sum256(actual)
	if hex.EncodeToString(h[:]) != sha {
		t.Fatal("final object not equal independent source")
	}
	pending, err := sdk.ListSandboxPendingUploads(sandbox, journal)
	if err != nil || len(pending) != 0 {
		t.Fatalf("SDK journal pending: %d %v", len(pending), err)
	}
	st := budget.Stats()
	if st.ReservedBytes <= 0 || st.ReservedBytes > st.MaximumBytes {
		t.Fatalf("invalid budget %+v", st)
	}
	t.Logf("V101_ISOLATED_CANARY_SDK_FINAL_GC_PASS files=1 bytes=%d sdk_uploads=%d sdk_deletes=%d reserved=%d", size, uploads, deletes, st.ReservedBytes)
}
func TestV101CanaryInvalidStateNeverMutates(t *testing.T) {
	root := t.TempDir()
	s := chunkfs.OfflineStore{Root: filepath.Join(root, "offline")}
	ctx := context.Background()
	for _, tc := range []struct {
		id, action string
		size       int64
	}{
		{"../../x", "canary-write", 2 << 20},
		{"v101short", "canary-write", 2 << 20},
		{"v101longenough1234", "canary-write", 9 << 20},
		{"v101longenough1234", "not-a-command", 2 << 20},
	} {
		err := canaryAction(ctx, tc.action, root, tc.id, tc.size, 65536, 262144, 8<<20, s)
		if err == nil {
			t.Fatalf("unsafe action admitted: %+v", tc)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "canary-v101longenough1234")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid canary created persistent directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "offline")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid canary mutated fake cloud: %v", err)
	}
}
