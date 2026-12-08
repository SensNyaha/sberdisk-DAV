package chunkfs

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestPublishedSequentialSDKRangeProofsAndBoundedPayload(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_sequential_tls"
	mock := newLocalLoopbackCloud()
	mock.signedReads, mock.changedAt = true, "original-revision"
	var metadataGets atomic.Int64
	var mutateCreationRevision atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/files" && r.URL.Query().Get("parent") == root+"/files" {
			metadataGets.Add(1)
		}
		if strings.HasPrefix(r.URL.Path, "/signed/") && mutateCreationRevision.Swap(false) {
			mock.mu.Lock()
			mock.createdAt = "appeared-during-fill"
			mock.mu.Unlock()
		}
		mock.ServeHTTP(w, r)
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "example.com"}
	transport.DialContext = func(ctx context.Context, network, endpoint string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(endpoint)
		if err != nil || port != "443" || (host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, errors.New("test denies external network destination")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	http.DefaultTransport = transport
	client, err := sdk.New(noNetworkSource{})
	http.DefaultTransport = original
	if err != nil {
		t.Fatal(err)
	}
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, (33<<20)+37)
	sequentialFixtureBytes(data, 0)
	p := Publication{strings.Repeat("c", 32), "files/large.bin", int64(len(data)), digest(data)}
	author, err := NewSberDiskPublicationAdapter(client, writer, root, journal, 2<<20, p.Size)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	if err = author.PutPublishedOnce(ctx, p, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	metadataGets.Store(0)
	observer, err := NewSberDiskPublicationAdapter(client, nil, root, journal, 2<<20, p.Size)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := NewTransferBudget(observer, t.TempDir(), root, 8<<20, 2<<20, p.Size)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	gate, err := NewNetworkBudget(2, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	network, err := NewNetworkStore(budget, gate, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := NewReadCache(network, 3<<20)
	if err != nil {
		t.Fatal(err)
	}
	for at := int64(0); at < 4<<20; at += 128 << 10 {
		out := make([]byte, 128<<10)
		readCtx, timing := WithPublishedReadTiming(ctx)
		if n, err := cache.ReadPublishedAt(readCtx, p, out, at); n != len(out) || err != nil || !bytes.Equal(out, data[at:at+int64(len(out))]) {
			t.Fatal("SDK sequential bytes/close proof", at, n, err)
		}
		if timing.Lookup <= 0 {
			t.Fatal("read skipped metadata timing", at, timing)
		}
		if at == 0 || at == 128<<10 || at%(1<<20) == 0 {
			if timing.RangeOpen <= 0 || timing.RangeBody <= 0 || timing.RangeClose <= 0 {
				t.Fatal("exact or filled range skipped phase timing", at, timing)
			}
		} else if timing.RangeOpen != 0 || timing.RangeBody != 0 || timing.RangeClose != 0 {
			t.Fatal("cache hit reported a payload phase", at, timing)
		}
	}
	mock.mu.Lock()
	reads := mock.signedGets
	mock.mu.Unlock()
	stats := budget.Stats()
	if reads != 5 || metadataGets.Load() != 41 || stats.AttemptedOps != 36 || stats.ReservedBytes != (4<<20)+(128<<10) {
		t.Fatalf("sequential SDK proof counts: signed=%d metadata=%d ops=%d bytes=%d", reads, metadataGets.Load(), stats.AttemptedOps, stats.ReservedBytes)
	}
	// An optional revision field that appears during the fill is still
	// a changed revision for cache admission, even with the same ID and bytes.
	mutateCreationRevision.Store(true)
	out := bytes.Repeat([]byte{0xfa}, 128<<10)
	n, err := cache.ReadPublishedAt(ctx, p, out, 4<<20)
	if n != 0 || !errors.Is(err, ErrCorrupt) || !bytes.Equal(out, bytes.Repeat([]byte{0xfa}, len(out))) {
		t.Fatal("a changed fill escaped after the pinned close check", n, err)
	}
	mock.mu.Lock()
	mock.createdAt = ""
	mock.changedAt = "changed-revision"
	readsAfterFailedFill := mock.signedGets
	mock.mu.Unlock()
	if readsAfterFailedFill != reads+1 {
		t.Fatal("failed fill was retried", readsAfterFailedFill, reads)
	}
	if n, err := cache.ReadPublishedAt(ctx, p, make([]byte, 128<<10), (2<<20)+(128<<10)); n != 0 || !errors.Is(err, ErrCorrupt) {
		t.Fatal("SDK cache accepted changed revision", n, err)
	}
	mock.mu.Lock()
	mock.changedAt = "original-revision"
	mock.mu.Unlock()
	receipts, err := filepath.Glob(filepath.Join(journal, "*.upload-owned"))
	if err != nil || len(receipts) != 1 {
		t.Fatal("original publication receipt", err)
	}
	if err = os.Remove(receipts[0]); err != nil {
		t.Fatal(err)
	}
	if n, err := cache.ReadPublishedAt(ctx, p, make([]byte, 128<<10), (3<<20)+(128<<10)); n != 0 || !errors.Is(err, ErrPending) {
		t.Fatal("SDK cache invented missing ownership", n, err)
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if mock.signedGets != readsAfterFailedFill || mock.uploads != 1 || mock.deletes != 0 {
		t.Fatal("failed fresh proof reached transport or mutation")
	}
	if spent := budget.Stats().ReservedBytes; spent != (5<<20)+(128<<10) {
		t.Fatal("SDK prefetch was not exactly prepaid", spent)
	}
}
