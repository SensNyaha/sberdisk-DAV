//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Test-only direct verified TLS connection. HTTP/1.1 or HTTP/2 makes upload
// attempts countable without parsing/persisting HTTP or credentials.
// A final response is withheld only AFTER the SDK fsyncs the source checksum.
// No proxy, certificate bypass, production SDK option or fault flag is added.
type completionHTTPGate struct {
	armed              func() bool
	held, exited       chan struct{}
	heldOnce, exitOnce sync.Once
	dials              atomic.Int32
	verified           atomic.Bool
	mu                 sync.Mutex
	connections        []*completionHTTPGateConn
	onlyFirst          bool
	uploadHTTP2        bool
	negotiatedUploadH2 atomic.Bool
	selected           atomic.Pointer[completionHTTPGateConn]
	resume             <-chan struct{}
}
type completionHTTPGateConn struct {
	*tls.Conn
	gate   *completionHTTPGate
	closed chan struct{}
	once   sync.Once
}

func (c *completionHTTPGateConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	hold := n > 0 && c.gate.armed != nil && c.gate.armed()
	if hold && c.gate.onlyFirst {
		c.gate.selected.CompareAndSwap(nil, c)
		hold = c.gate.selected.Load() == c
	}
	if hold {
		c.gate.heldOnce.Do(func() { close(c.gate.held) })
		select {
		case <-c.gate.resume:
			c.gate.exitOnce.Do(func() { close(c.gate.exited) })
			return n, err
		case <-c.closed:
		}
		c.gate.exitOnce.Do(func() { close(c.gate.exited) })
		return 0, net.ErrClosed
	}
	return n, err
}
func (c *completionHTTPGateConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}
func (g *completionHTTPGate) closeAll() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range g.connections {
		_ = c.Close()
	}
}
func (g *completionHTTPGate) waitForStreamCancellation(ctx context.Context) {
	g.heldOnce.Do(func() { close(g.held) })
	<-ctx.Done()
	g.exitOnce.Do(func() { close(g.exited) })
}
func (g *completionHTTPGate) transport(mock *httptest.Server) func() {
	old := http.DefaultTransport
	tr := old.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.ForceAttemptHTTP2 = true
	tr.DisableKeepAlives = true
	tr.TLSNextProto = nil
	tr.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || port != "443" || (host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, errors.New("fault test refuses unexpected HTTPS destination")
		}
		cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host, NextProtos: []string{"http/1.1"}}
		if host != "upload.sberdisk.ru" || g.uploadHTTP2 {
			cfg.NextProtos = []string{"h2", "http/1.1"}
		}
		if mock != nil {
			pool := x509.NewCertPool()
			pool.AddCert(mock.Certificate())
			cfg.RootCAs = pool
			cfg.ServerName = mock.Certificate().DNSNames[0]
			address = mock.Listener.Addr().String()
		}
		c, err := (&tls.Dialer{NetDialer: &net.Dialer{Timeout: 15 * time.Second}, Config: cfg}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		tc := c.(*tls.Conn)
		if len(tc.ConnectionState().VerifiedChains) == 0 {
			c.Close()
			return nil, errors.New("verified TLS chain required")
		}
		if host != "upload.sberdisk.ru" {
			return tc, nil
		}
		if tc.ConnectionState().NegotiatedProtocol == "h2" {
			g.negotiatedUploadH2.Store(true)
		}
		g.dials.Add(1)
		g.verified.Store(true)
		if g.uploadHTTP2 {
			if tc.ConnectionState().NegotiatedProtocol != "h2" {
				c.Close()
				return nil, errors.New("HTTP/2 required for final upload cancellation fixture")
			}
			// HTTP/2 server settings arrive before the first request. Hold the
			// final response in the handler, not a raw TLS read, so this test
			// observes cancellation of the actual request stream.
			return tc, nil
		}
		wrapped := &completionHTTPGateConn{Conn: tc, gate: g, closed: make(chan struct{})}
		g.mu.Lock()
		g.connections = append(g.connections, wrapped)
		g.mu.Unlock()
		return wrapped, nil
	}
	http.DefaultTransport = tr
	return func() { g.closeAll(); tr.CloseIdleConnections(); http.DefaultTransport = old }
}

func TestCompletionShutdownDuringUnknownHTTP(t *testing.T) {
	for _, protocol := range []struct {
		name string
		h2   bool
	}{{name: "http1"}, {name: "http2", h2: true}} {
		t.Run(protocol.name, func(t *testing.T) {
			for _, applied := range []bool{true, false} {
				name := map[bool]string{true: "applied", false: "absent"}[applied]
				t.Run(name, func(t *testing.T) { completionShutdown(t, false, applied, protocol.h2) })
			}
		})
	}
}
func TestCompletionRealProviderShutdownUnknownHTTP(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_COMPLETION_SHUTDOWN") != "1" {
		t.Skip("explicit live response-loss shutdown opt-in")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("live write opt-in required")
	}
	completionShutdown(t, true, true, false)
}

// Read-only postmortem for a failed, retained source intent. It never opens
// a writer or changes the original namespace, ledger, queue or SDK journal.
func TestCompletionRealProviderShutdownReadOnlyAudit(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_SHUTDOWN_READONLY_AUDIT") != "1" {
		t.Skip("explicit read-only postmortem opt-in")
	}
	root, full := os.Getenv("SBERDISK_LIVE_TEST_ROOT"), os.Getenv("SBERDISK_LIVE_AUDIT_PATH")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v128_[a-f0-9]{16}$`).MatchString(root) || !strings.HasPrefix(full, root+"/chunkfs/") || path.Clean(full) != full {
		t.Fatal("retained source scope required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	if os.Getenv("SBERDISK_LIVE_AUDIT_GATE_TRANSPORT") == "1" {
		g := &completionHTTPGate{held: make(chan struct{}), exited: make(chan struct{})}
		restore := g.transport(nil) // unarmed: never withhold a response
		defer restore()
	}
	for _, target := range []string{root, root + "/chunkfs", path.Dir(full), full} {
		c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
		if err != nil {
			t.Fatal("read-only client unavailable")
		}
		entry, err := c.Find(ctx, target)
		status := 0
		var api *sdk.APIError
		if errors.As(err, &api) {
			status = api.StatusCode
		}
		t.Logf("READONLY exists=%t folder=%t bytes=%d status=%d cause=%s error_type=%T", err == nil, entry.IsFolder, entry.Bytes, status, sdk.TransportFailureKind(err), err)
		if target == full && err == nil {
			if entry.IsFolder || entry.Bytes < 0 || entry.Bytes > completionCrashBlock {
				t.Fatal("retained source exceeds audit read bound")
			}
			var r sdk.DownloadResponse
			if entry.DownloadURL != "" {
				r, err = c.DownloadURL(ctx, entry.DownloadURL, 0)
			} else {
				r, err = c.Download(ctx, entry.ID, 0)
			}
			if err != nil {
				status = 0
				if errors.As(err, &api) {
					status = api.StatusCode
				}
				t.Fatalf("read-only source download failed: http=%d cause=%s error_type=%T signed=%t unsafe=%t", status, sdk.TransportFailureKind(err), err, entry.DownloadURL != "", errors.Is(err, sdk.ErrUnsafeDownloadURL))
			}
			data, err := io.ReadAll(io.LimitReader(r.Body, completionCrashBlock+1))
			ce := r.Body.Close()
			h := sha256.Sum256(data)
			want := os.Getenv("SBERDISK_LIVE_AUDIT_SHA256")
			if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(want) || err != nil || ce != nil || int64(len(data)) != entry.Bytes || hex.EncodeToString(h[:]) != want {
				t.Fatal("retained source bounded SHA-256 comparison failed")
			}
			t.Log("READONLY_SOURCE_SHA256_PASS")
		}
	}
}

func completionShutdown(t *testing.T, live, applied, uploadHTTP2 bool) {
	for _, bin := range []string{"mountpoint", "fusermount3"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("kernel test dependency unavailable")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("FUSE unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	base := t.TempDir()
	root := "/_go_sberdisk_rwtest_v96mockonly"
	if live {
		base = "/data/completion-shutdown"
		root = os.Getenv("SBERDISK_LIVE_TEST_ROOT")
		if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v128_[a-f0-9]{16}$`).MatchString(root) {
			t.Fatal("unique v128 scope required")
		}
		if os.Mkdir(base, 0700) != nil {
			t.Fatal("one-use state exists; inspect, no reset")
		}
	}
	for _, name := range []string{"state", "journal", "queue", "mnt"} {
		if os.Mkdir(filepath.Join(base, name), 0700) != nil {
			t.Fatal("private fixture unavailable")
		}
	}
	var mock *v96Cloud
	var server *httptest.Server
	var finalPosts atomic.Int32
	g := &completionHTTPGate{held: make(chan struct{}), exited: make(chan struct{}), uploadHTTP2: uploadHTTP2}
	if !live {
		mock = newV96Cloud()
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/upload/file/") {
				if uploadHTTP2 && r.ProtoMajor != 2 {
					t.Errorf("final upload did not use HTTP/2: %s", r.Proto)
				}
				mock.mu.Lock()
				target := mock.sessions[strings.TrimPrefix(r.URL.Path, "/upload/file/")]
				mock.mu.Unlock()
				if strings.Contains(target, "/final/") {
					finalPosts.Add(1)
					if uploadHTTP2 {
						if applied {
							// Apply the mock provider mutation, but withhold its response
							// until unmount cancels this HTTP/2 stream.
							recorder := httptest.NewRecorder()
							mock.ServeHTTP(recorder, r)
							if recorder.Code < http.StatusOK || recorder.Code >= http.StatusMultipleChoices {
								t.Errorf("applied HTTP/2 mock final returned status %d", recorder.Code)
							}
						} else {
							if _, err := io.Copy(io.Discard, r.Body); err != nil {
								t.Errorf("consume absent-outcome upload body: %v", err)
							}
						}
						g.waitForStreamCancellation(r.Context())
						return
					}
					if !applied {
						_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
						r.Body.Close()
						w.WriteHeader(503)
						return
					}
				}
			}
			mock.ServeHTTP(w, r)
		})
		server = httptest.NewUnstartedServer(handler)
		server.EnableHTTP2 = uploadHTTP2
		server.StartTLS()
		t.Cleanup(server.Close)
	}
	restore := g.transport(server)
	defer restore()
	var source sdk.CredentialSource = v96Creds{}
	if live {
		if err := validateCloudDNS(ctx); err != nil {
			t.Fatal("official provider DNS invalid")
		}
		source = privateJSONCredentials{path: "/run/sberdisk/token.json"}
	}
	c, err := sdk.New(source)
	if err != nil {
		t.Fatal(err)
	}
	quota := func() int64 {
		t.Helper()
		p, err := c.QuoteRaw(ctx)
		if err != nil {
			t.Fatal("quota unavailable")
		}
		var q struct{ All, Used struct{ Bytes int64 } }
		if json.Unmarshal(p, &q) != nil || q.All.Bytes <= q.Used.Bytes {
			t.Fatal("quota schema invalid")
		}
		return q.All.Bytes - q.Used.Bytes
	}
	var before int64
	if live {
		if c.ProfileReachable(ctx) != nil {
			t.Fatal("verified TLS authorization unavailable")
		}
		before = quota()
		if before < 16<<20 {
			t.Fatal("quota headroom unavailable")
		}
		w, err := sdk.NewSandboxWriterWithJournal(c, root, filepath.Join(base, "journal"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("root creation stopped; no replay")
		}
	}
	cfg := completionCrashConfig{Version: 1, Root: root, Base: base, Live: live}
	store, _, err := completionCrashStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	mnt := filepath.Join(base, "mnt")
	var mounted bool
	var done chan error
	mount := func() {
		done = make(chan error, 1)
		go func() {
			done <- runMultiMountWithCompletion(mnt, filepath.Join(base, "state"), store, completionCrashBlock, 8192, 16384, 1<<20, false, q.dir, completionCrashPolicy())
		}()
		for i := 0; i < 200; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				mounted = true
				return
			}
			select {
			case <-done:
				t.Fatal("mount ended before readiness")
			default:
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("same mount readiness unconfirmed")
	}
	unmount := func() {
		if !mounted {
			return
		}
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("normal unmount failed")
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal("owner shutdown failed")
			}
			mounted = false
		case <-time.After(5 * time.Second):
			t.Fatal("owner did not cancel unknown HTTP; no replacement")
		}
	}
	t.Cleanup(func() {
		if mounted {
			g.closeAll()
			unmount()
		}
		_ = store.Close()
	})
	original := make([]byte, completionCrashBytes)
	if _, err = rand.Read(original); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(original)
	expected := hex.EncodeToString(h[:])
	if os.WriteFile(filepath.Join(base, "original.bin"), original, 0600) != nil {
		t.Fatal("independent source unavailable")
	}
	metaRaw := completionMetainfo([]string{"payload.bin"}, [][]byte{original}, false)
	meta, err := parseCompletionTorrent(metaRaw)
	if err != nil {
		t.Fatal(err)
	}
	g.armed = func() bool {
		j, err := q.readJob(meta.InfoHash)
		if err != nil || j.State != "verified" || len(j.Entries) != 1 {
			return false
		}
		var manifest struct{ VolumeID string }
		data, err := os.ReadFile(filepath.Join(base, "state", "volumes", j.Entries[0].ID, "manifest.json"))
		if err != nil || json.Unmarshal(data, &manifest) != nil || !isHexID(manifest.VolumeID) {
			return false
		}
		full := root + "/final/" + manifest.VolumeID + "/payload.bin"
		info, err := sdk.ReadSandboxPendingUpload(root, filepath.Join(base, "journal"), full)
		return err == nil && info.SourceSHA256 == expected && info.ExpectedSize == completionCrashBytes
	}
	mount()
	if err = q.register(ctx, metaRaw); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(mnt, "payload.bin"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if nr, e := f.WriteAt(original, 0); e != nil || nr != len(original) {
		f.Close()
		t.Fatalf("source FUSE write failed: acknowledged=%d eio=%t enospc=%t", nr, errors.Is(e, syscall.EIO), errors.Is(e, syscall.ENOSPC))
	}
	if err = f.Sync(); err != nil {
		f.Close()
		t.Fatal("source fsync failed")
	}
	f.Close()

	if err = q.enqueue(ctx, meta.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	for held := false; !held; {
		select {
		case <-g.held:
			held = true
		case <-ctx.Done():
			t.Fatal("same final HTTP response was not held; no replay")
		case <-time.After(25 * time.Millisecond):
			if job, e := q.readJob(meta.InfoHash); e == nil && (job.State == "complete" || job.State == "blocked") {
				t.Fatal("observer missed the final HTTP boundary; preserve state, no replay")
			}
		}
	}
	if !g.verified.Load() {
		t.Fatal("TLS verification not established")
	}
	if g.negotiatedUploadH2.Load() != uploadHTTP2 {
		t.Fatalf("upload ALPN mismatch: expected_http2=%t negotiated_http2=%t", uploadHTTP2, g.negotiatedUploadH2.Load())
	}
	j, err := q.readJob(meta.InfoHash)
	if err != nil || j.State != "verified" || len(j.Entries) != 1 {
		t.Fatal("durable seal unavailable")
	}
	var manifest struct{ VolumeID string }
	data, err := os.ReadFile(filepath.Join(base, "state", "volumes", j.Entries[0].ID, "manifest.json"))
	if err != nil || json.Unmarshal(data, &manifest) != nil {
		t.Fatal("final volume identity unavailable")
	}
	key := "final/" + manifest.VolumeID + "/payload.bin"
	full := root + "/" + key
	if applied {
		probeCtx, stop := context.WithTimeout(ctx, 2*time.Minute)
		proven := false
		for !proven && probeCtx.Err() == nil {
			entry, e := c.Find(probeCtx, full)
			if e == nil && entry.Bytes == completionCrashBytes {
				var r sdk.DownloadResponse
				if entry.DownloadURL != "" {
					r, e = c.DownloadURL(probeCtx, entry.DownloadURL, 0)
				} else {
					r, e = c.Download(probeCtx, entry.ID, 0)
				}
				if e == nil {
					p, e := io.ReadAll(io.LimitReader(r.Body, completionCrashBytes+1))
					ce := r.Body.Close()
					proven = e == nil && ce == nil && bytes.Equal(p, original)
				}
			} else if e != nil && !sdk.IsStatus(e, 404) {
				break
			}
			if !proven {
				time.Sleep(100 * time.Millisecond)
			}
		}
		stop()
		if !proven {
			t.Fatal("independent cloud bytes not established before shutdown")
		}
	} else {
		if _, e := c.Find(ctx, full); !sdk.IsStatus(e, 404) {
			t.Fatal("absent outcome not established")
		}
	}
	if err = completionCrashWrite(filepath.Join(base, "held-boundary.json"), map[string]any{"source_sha256_durable": true, "tls_verified": true, "provider_bytes_proven": applied, "sdk_receipt_unobserved": true}); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	unmount()
	shutdownMillis := time.Since(started).Milliseconds()
	select {
	case <-g.exited:
	case <-time.After(time.Second):
		t.Fatal("held response reader did not exit without test teardown")
	}
	j, err = q.readJob(meta.InfoHash)
	if err != nil || j.State != "blocked" || len(j.Entries) != 1 {
		t.Fatal("shutdown did not retain blocked sealed job")
	}
	info, err := sdk.ReadSandboxPendingUpload(root, filepath.Join(base, "journal"), full)
	if err != nil || info.SourceSHA256 != expected {
		t.Fatal("SDK source quarantine lost during cancellation")
	}
	marker := filepath.Join(base, "journal", info.PathDigest+".pending")
	markerBefore, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	dialsBefore := g.dials.Load()
	if !live && finalPosts.Load() != 1 {
		t.Fatal("final request count differs")
	}
	ledgerBefore := store.Stats().ReservedBytes
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	readOnlyAdapter, err := chunkfs.NewSberDiskAdapter(c, nil, root, completionCrashBlock, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	store, err = chunkfs.NewTransferBudget(readOnlyAdapter, filepath.Join(base, "state"), root, completionCrashCap, completionCrashBlock, 1<<20)
	if err != nil {
		t.Fatal("same ledger reopen failed")
	}
	if store.Stats().ReservedBytes != ledgerBefore {
		t.Fatal("ledger reset during reopen")
	}
	mount()
	want := "blocked"
	if applied {
		want = "complete"
	}
	completionShutdownColdRecovery(t, ctx, q, meta.InfoHash, mnt, original, want)
	if g.dials.Load() != dialsBefore || !live && finalPosts.Load() != 1 {
		t.Fatal("recovery repeated upload HTTP")
	}
	markerAfter, err := os.ReadFile(marker)
	if err != nil || !bytes.Equal(markerBefore, markerAfter) {
		t.Fatal("read-only final recovery cleared or changed SDK quarantine")
	}
	unmount()
	if !live && applied {
		if store.Close() != nil {
			t.Fatal("read-only ledger close failed")
		}
		store, _, err = completionCrashStore(cfg) // mock-only GC admission probe
		if err != nil {
			t.Fatal(err)
		}
		n, err := openNamespaceWithConfig(filepath.Join(base, "state"), store, completionCrashBlock, 8192, 16384, 1<<20, completionCrashPolicy())
		if err != nil {
			t.Fatal(err)
		}
		v, _, err := n.completionVolume("payload.bin")
		if err != nil {
			n.close()
			t.Fatal(err)
		}
		err = v.GarbageCollect(ctx)
		rec, ok := v.FinalState()
		refs := len(v.RemoteBlocks())
		n.close()
		mock.mu.Lock()
		deletes := mock.deletes
		mock.mu.Unlock()
		if !errors.Is(err, chunkfs.ErrPending) || !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) || deletes != 0 || !ok || rec.Pruning || rec.GCKey != "" || refs != 5 {
			t.Fatal("GC ignored unresolved SDK upload quarantine", err, "deletes", deletes)
		}
	}
	var after int64
	if live {
		after = quota()
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	stored := 5 * 4096
	if applied {
		stored += completionCrashBytes
	}
	if err = completionCrashWrite(filepath.Join(base, "result.json"), map[string]any{"provider_applied": applied, "upload_http2": uploadHTTP2, "blocked_durable": true, "sdk_quarantine_retained": true, "response_reader_exited": true, "cold_fuse_bytes": true, "recovery_state": want, "upload_replays": 0, "quota_before": before, "quota_after": after, "expected_stored_bytes": stored, "ledger_reserved_bytes": store.Stats().ReservedBytes, "memory_peak_bytes": strings.TrimSpace(string(peak))}); err != nil {
		t.Fatal(err)
	}
	t.Logf("COMPLETION_UNKNOWN_HTTP_SHUTDOWN_QUARANTINE_COLD_FUSE_NO_REPOST_PASS applied=%t upload_http2=%t shutdown_ms=%d state=%s", applied, uploadHTTP2, shutdownMillis, want)
}

// Only for a Store whose SDK adapter has NO writer. These bounded retries
// repeat reads/reconciliation, never a cloud mutation. A successful byte
// mismatch fails immediately, rather than being retried until it disappears.
func completionShutdownColdRecovery(t *testing.T, ctx context.Context, q *completionQueue, hash, mnt string, original []byte, want string) {
	t.Helper()
	fd, err := os.OpenFile(filepath.Join(mnt, "payload.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal("cold source open unavailable")
	}
	defer fd.Close()
	for attempt := 1; ; attempt++ {
		got := make([]byte, len(original))
		nr, err := fd.ReadAt(got, 0)
		if err == nil {
			if nr != len(got) || !bytes.Equal(got, original) {
				t.Fatal("cold source successful read has different bytes")
			}
			break
		}
		if attempt >= 3 || !errors.Is(err, syscall.EIO) || ctx.Err() != nil {
			t.Fatal("cold source read unavailable; no byte comparison or upload replay")
		}
		t.Logf("READONLY_COLD_READ_RETRY attempt=%d eio=true", attempt)
	}
	if _, err = fd.WriteAt([]byte{0}, 0); !errors.Is(err, syscall.EROFS) {
		t.Fatal("restored seal permits write")
	}
	for attempt := 1; attempt <= 3; attempt++ {
		if err = q.enqueue(ctx, hash, "", true); err != nil {
			t.Fatal("explicit read-only recovery enqueue failed")
		}
		for {
			// The mounted worker can replace the record while recovery runs.
			// Observe it through the same locked status path as the CLI.
			job, err := q.jobStatus(ctx, hash)
			if err != nil {
				t.Fatal("local recovery state unavailable")
			}
			if job.State == want {
				return
			}
			if job.State == "blocked" {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal("same GET-only recovery job deadline")
			case <-time.After(20 * time.Millisecond):
			}
		}
		t.Logf("READONLY_FINAL_RECOVERY_RETRY attempt=%d", attempt)
	}
	t.Fatal("final GET-only verification unavailable; retained blocked state")
}

func TestCompletionRealProviderShutdownGETOnlyFollowup(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_SHUTDOWN_GETONLY_FOLLOWUP") != "1" {
		t.Skip("explicit same-fixture GET-only completion opt-in")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v128_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("retained v128 scope required")
	}
	base := "/data/completion-shutdown"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var boundary struct {
		Checksum   bool `json:"source_sha256_durable"`
		TLS        bool `json:"tls_verified"`
		Bytes      bool `json:"provider_bytes_proven"`
		Unobserved bool `json:"sdk_receipt_unobserved"`
	}
	data, err := os.ReadFile(filepath.Join(base, "held-boundary.json"))
	if err != nil || json.Unmarshal(data, &boundary) != nil || !boundary.Checksum || !boundary.TLS || !boundary.Bytes || !boundary.Unobserved {
		t.Fatal("original guarded response-loss boundary unavailable")
	}
	original, err := os.ReadFile(filepath.Join(base, "original.bin"))
	if err != nil || len(original) != completionCrashBytes {
		t.Fatal("independent original unavailable")
	}
	q, err := openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := q.hashes()
	if err != nil || len(hashes) != 1 {
		t.Fatal("exact original queue fixture required")
	}
	j, err := q.readJob(hashes[0])
	h := sha256.Sum256(original)
	if err != nil || j.State != "blocked" || len(j.Entries) != 1 || j.Entries[0].SHA256 != hex.EncodeToString(h[:]) {
		t.Fatal("original blocked seal unavailable; no state reset")
	}
	var m struct {
		VolumeID string
		Final    *chunkfs.FinalRecord
		Pending  *chunkfs.Intent
		Blocks   map[string]chunkfs.BlockRef
	}
	data, err = os.ReadFile(filepath.Join(base, "state", "volumes", j.Entries[0].ID, "manifest.json"))
	if err != nil || json.Unmarshal(data, &m) != nil || m.Final == nil || m.Final.Verified || m.Pending != nil || len(m.Blocks) != 5 || m.Final.Key != "final/"+m.VolumeID+"/payload.bin" {
		t.Fatal("same clean source/final intent required")
	}
	info, err := sdk.ReadSandboxPendingUpload(root, filepath.Join(base, "journal"), root+"/"+m.Final.Key)
	if err != nil || info.SourceSHA256 != hex.EncodeToString(h[:]) || info.ExpectedSize != completionCrashBytes {
		t.Fatal("original SDK quarantine unavailable")
	}
	marker := filepath.Join(base, "journal", info.PathDigest+".pending")
	before, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := chunkfs.NewSberDiskAdapter(c, nil, root, completionCrashBlock, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	store, err := chunkfs.NewTransferBudget(a, filepath.Join(base, "state"), root, completionCrashCap, completionCrashBlock, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mnt := filepath.Join(base, "mnt")
	done := make(chan error, 1)
	go func() {
		done <- runMultiMountWithCompletion(mnt, filepath.Join(base, "state"), store, completionCrashBlock, 8192, 16384, 1<<20, false, q.dir, completionCrashPolicy())
	}()
	mounted := false
	for i := 0; i < 200; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			mounted = true
			break
		}
		select {
		case <-done:
			t.Fatal("GET-only mount ended before readiness")
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !mounted {
		t.Fatal("GET-only mount readiness unavailable")
	}
	unmount := func() {
		if !mounted {
			return
		}
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("GET-only unmount failed")
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal("GET-only owner exit failed")
			}
			mounted = false
		case <-time.After(5 * time.Second):
			t.Fatal("GET-only owner exit unconfirmed")
		}
	}
	defer unmount()
	completionShutdownColdRecovery(t, ctx, q, hashes[0], mnt, original, "complete")
	unmount()
	after, err := os.ReadFile(marker)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("GET-only completion changed SDK quarantine")
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	if err = completionCrashWrite(filepath.Join(base, "readonly-followup-result.json"), map[string]any{"same_fixture": true, "original_writer_test_exit": 1, "source_bytes": len(original), "cold_fuse_bytes": true, "seal_erofs": true, "recovery_state": "complete", "sdk_quarantine_unchanged": true, "sdk_writer_present": false, "ledger_reserved_bytes": store.Stats().ReservedBytes, "memory_peak_bytes": strings.TrimSpace(string(peak))}); err != nil {
		t.Fatal(err)
	}
	t.Log("SAME_FIXTURE_GET_ONLY_COLD_FUSE_COMPLETION_QUARANTINE_PASS")
}
