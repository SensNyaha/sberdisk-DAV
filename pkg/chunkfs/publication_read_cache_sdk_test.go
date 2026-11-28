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
	"testing"
	"time"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

func TestPublishedSequentialSDKRangeProofsAndBoundedPayload(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_sequential_tls"
	mock := newLocalLoopbackCloud()
	mock.signedReads, mock.changedAt = true, "original-revision"
	server := httptest.NewTLSServer(mock)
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
	cache, err := NewReadCache(network, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	for at := int64(0); at < 4<<20; at += 128 << 10 {
		out := make([]byte, 128<<10)
		if n, err := cache.ReadPublishedAt(ctx, p, out, at); n != len(out) || err != nil || !bytes.Equal(out, data[at:at+int64(len(out))]) {
			t.Fatal("SDK sequential bytes/close proof", at, n, err)
		}
	}
	mock.mu.Lock()
	reads := mock.signedGets
	mock.changedAt = "changed-revision"
	mock.mu.Unlock()
	if reads > 5 {
		t.Fatal("kernel reads still create one signed GET per call", reads)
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
	if mock.signedGets != reads || mock.uploads != 1 || mock.deletes != 0 {
		t.Fatal("failed fresh proof reached transport or mutation")
	}
	if spent := budget.Stats().ReservedBytes; spent != (4<<20)+(128<<10) {
		t.Fatal("SDK prefetch was not exactly prepaid", spent)
	}
}
