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
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

const completionCrashBytes = 16384 + 123
const completionCrashBlock int64 = 4096
const completionCrashCap int64 = 5_000_000

func completionCrashPolicy() networkPolicy {
	return networkPolicy{MaxRequests: 4, BytesPerSecond: 4 << 20}
}

var completionCrashStages = []string{"pending", "sealed", "intent", "receipt", "verified", "complete"}

type completionCrashConfig struct {
	Version                             int
	Root, Base, Stage, InfoHash, SHA256 string
	Live, Ordinary                      bool
	MockAddress, MockCA                 string
}

func (cfg completionCrashConfig) file() string {
	if cfg.Ordinary {
		return "payload-" + cfg.Stage + ".bin"
	}
	return "payload.bin"
}

func (cfg completionCrashConfig) fileBytes() int {
	if cfg.Stage == "body" {
		return 65536 + 37
	}
	return completionCrashBytes
}

func (cfg completionCrashConfig) validLiveScope() bool {
	pattern := `^/_go_sberdisk_rwtest_v127_[a-f0-9]{16}$`
	flag := "SBERDISK_LIVE_COMPLETION_CRASH"
	if cfg.Ordinary {
		pattern = `^/_go_sberdisk_rwtest_v136ordinarycrash_[a-f0-9]{16}$`
		flag = "SBERDISK_LIVE_ORDINARY_COMPLETION_CRASH"
	}
	if cfg.Ordinary && cfg.Stage == "response" {
		pattern = `^/_go_sberdisk_rwtest_v139ordinaryresponse_[a-f0-9]{16}$`
		flag = "SBERDISK_LIVE_ORDINARY_COMPLETION_RESPONSE"
	}
	if cfg.Ordinary && cfg.Stage == multipartResponseStage {
		pattern = `^/_go_sberdisk_rwtest_v144ordinarymultipart_[a-f0-9]{16}$`
		flag = "SBERDISK_LIVE_ORDINARY_MULTIPART_RESPONSE"
	}
	if cfg.Ordinary && earlyPublicationCut(cfg.Stage) {
		pattern = `^/_go_sberdisk_rwtest_v140ordinaryinterrupt_[a-f0-9]{16}$`
		flag = "SBERDISK_LIVE_ORDINARY_COMPLETION_INTERRUPT"
	}
	if cfg.Ordinary && cfg.Stage == "settle" {
		pattern = `^/_go_sberdisk_rwtest_v141confirmedmarker_[a-f0-9]{16}$`
		flag = "SBERDISK_LIVE_ORDINARY_CONFIRMED_MARKER"
	}
	return os.Getenv(flag) == "1" && os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") == "1" && regexp.MustCompile(pattern).MatchString(cfg.Root)
}

type completionCrashBoundary struct {
	Stage, QueueState                                              string
	PID                                                            int
	Sealed, FinalIntent, FinalVerified, StoreReturned, CleanSource bool
	FinalCalls                                                     int32
	SDKPending                                                     int
}
type completionCrashVolume struct {
	Version        int
	PublicationKey string
	Final          *chunkfs.FinalRecord
	Pending        *chunkfs.Intent
	Records        []chunkfs.Record
}

func completionCrashWrite(name string, value any) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(value)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(name))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func completionCrashManifest(n *namespace, id string) (completionCrashVolume, error) {
	var m completionCrashVolume
	err := completionRead(filepath.Join(n.volumePath(id), "manifest.json"), &m)
	// Volume manifest has other established fields; only observation fields
	// are decoded here. Strict job parsing remains in production readJob.
	if err != nil {
		p, e := os.ReadFile(filepath.Join(n.volumePath(id), "manifest.json"))
		if e != nil {
			return m, e
		}
		err = json.Unmarshal(p, &m)
	}
	return m, err
}

func completionCrashTLS(cfg completionCrashConfig) (func(), error) {
	if cfg.Live {
		return func() {}, nil
	}
	host, _, err := net.SplitHostPort(cfg.MockAddress)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("loopback mock required")
	}
	ca, err := os.ReadFile(cfg.MockCA)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("test CA unavailable")
	}
	old := http.DefaultTransport
	tr := old.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool, ServerName: "example.com"}
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil || port != "443" || (host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, errors.New("external SDK dial refused")
		}
		return (&net.Dialer{}).DialContext(ctx, network, cfg.MockAddress)
	}
	http.DefaultTransport = tr
	return func() { tr.CloseIdleConnections(); http.DefaultTransport = old }, nil
}

func completionCrashLiveTokenFile() string {
	if p := strings.TrimSpace(os.Getenv("SBERDISK_LIVE_TOKEN_FILE")); p != "" {
		return p
	}
	return "/run/sberdisk/token.json"
}

func completionCrashStore(cfg completionCrashConfig) (*chunkfs.TransferBudget, *chunkfs.SberDiskAdapter, error) {
	return openCompletionCrashStore(cfg, true)
}

func openCompletionCrashStore(cfg completionCrashConfig, writable bool) (*chunkfs.TransferBudget, *chunkfs.SberDiskAdapter, error) {
	var source sdk.CredentialSource = v96Creds{}
	if cfg.Live {
		source = privateJSONCredentials{path: completionCrashLiveTokenFile()}
	}
	c, err := sdk.New(source)
	if err != nil {
		return nil, nil, err
	}
	journal := filepath.Join(cfg.Base, "journal")
	var writer *sdk.SandboxWriter
	if writable {
		writer, err = sdk.NewSandboxWriterWithJournal(c, cfg.Root, journal)
		if err != nil {
			return nil, nil, err
		}
	}
	var a *chunkfs.SberDiskAdapter
	if cfg.Ordinary {
		a, err = chunkfs.NewSberDiskPublicationAdapter(c, writer, cfg.Root, journal, completionCrashBlock, 1<<20)
	} else {
		a, err = chunkfs.NewSberDiskAdapter(c, writer, cfg.Root, completionCrashBlock, 1<<20)
	}
	if err != nil {
		return nil, nil, err
	}
	b, err := chunkfs.NewTransferBudget(a, filepath.Join(cfg.Base, "state"), cfg.Root, completionCrashCap, completionCrashBlock, 1<<20)
	return b, a, err
}

func TestCompletionSDKLookupFailureBeforeSessionPreservesSource(t *testing.T) {
	t.Run("forbidden", func(t *testing.T) {
		testCompletionSDKLookupFailureBeforeSessionPreservesSource(t, http.StatusForbidden)
	})
	t.Run("listing-endpoint-not-found", func(t *testing.T) {
		testCompletionSDKLookupFailureBeforeSessionPreservesSource(t, http.StatusNotFound)
	})
}

func testCompletionSDKLookupFailureBeforeSessionPreservesSource(t *testing.T, status int) {
	t.Helper()
	const root = "/_go_sberdisk_rwtest_v96mockonly"
	const block = completionCrashBlock
	ctx := t.Context()
	base := t.TempDir()
	journal := filepath.Join(base, "journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	cloud := newV96Cloud()
	var refuse atomic.Bool
	var rejectedLookups, uploadPosts atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/upload/") {
			uploadPosts.Add(1)
		}
		if refuse.Load() && r.Method == http.MethodGet && r.URL.Path == "/files" {
			pending, err := sdk.ListSandboxPendingUploads(root, journal)
			if err != nil {
				t.Error(err)
			}
			if len(pending) == 1 {
				rejectedLookups.Add(1)
				w.WriteHeader(status)
				return
			}
		}
		cloud.ServeHTTP(w, r)
	}))
	defer server.Close()
	ca := filepath.Join(base, "mock-ca.crt")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := completionCrashConfig{Base: base, Root: root, Ordinary: true, MockCA: ca, MockAddress: server.Listener.Addr().String()}
	restore, err := completionCrashTLS(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restore()
	store, _, err := completionCrashStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	open := func() *chunkfs.Volume {
		v, err := chunkfs.Open(chunkfs.Options{Dir: filepath.Join(base, "volume"), BlockBytes: block, MaxStageBytes: block, Store: store, FinalStore: store})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { v.Close() })
		return v
	}
	checkRefusal := func(err error, wantRefusals, wantPosts int32) {
		t.Helper()
		if !sdk.IsStatus(err, status) || !errors.Is(err, sdk.ErrSandboxUploadNotDispatched) || errors.Is(err, chunkfs.ErrPending) {
			t.Fatalf("pre-session outcome lost: %v", err)
		}
		pending, err := sdk.ListSandboxPendingUploads(root, journal)
		if err != nil || len(pending) != 0 || rejectedLookups.Load() != wantRefusals || uploadPosts.Load() != wantPosts {
			t.Fatalf("pre-session traffic or journal changed: GET=%d POST=%d pending=%d %v", rejectedLookups.Load(), uploadPosts.Load(), len(pending), err)
		}
	}
	v := open()
	payload := bytes.Repeat([]byte{0x3e}, int(block))
	if n, err := v.WriteAt(ctx, payload, 0); err != nil || n != len(payload) {
		t.Fatalf("stage: %d %v", n, err)
	}
	refuse.Store(true)
	checkRefusal(v.Sync(ctx), 1, 0)
	if v.HasPending() || v.StageBytes() != block || store.Stats().ReservedBytes != block {
		t.Fatal("failed lookup froze staging or refunded the attempt")
	}
	if err = v.Close(); err != nil {
		t.Fatal(err)
	}
	v = open()
	got := make([]byte, block)
	if n, err := v.ReadAt(ctx, got, 0); err != nil || n != len(got) || !bytes.Equal(got, payload) {
		t.Fatalf("cold staging changed: %d %v", n, err)
	}
	refuse.Store(false)
	if err = v.Sync(ctx); err != nil || v.StageBytes() != 0 || len(v.RemoteBlocks()) != 1 {
		t.Fatalf("first dispatched source upload failed: %v", err)
	}
	const key = "files/lookup.bin"
	if err := v.BindPublication(ctx, key); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	expected := hex.EncodeToString(sum[:])
	refuse.Store(true)
	checkRefusal(v.Finalize(ctx, key, block, expected), 2, 2)
	if _, ok := v.FinalState(); ok || len(v.RemoteBlocks()) != 1 || v.PublicationKey() != key {
		t.Fatal("pre-session publication refusal changed source or route")
	}
	refuse.Store(false)
	if err := v.Finalize(ctx, key, block, expected); err != nil || uploadPosts.Load() != 4 {
		t.Fatalf("first dispatched final upload failed: %v", err)
	}
	if final, ok := v.FinalState(); !ok || !final.Verified || final.SHA256 != expected {
		t.Fatal("verified final missing after successful explicit retry")
	}
}

type completionCrashProbe struct {
	chunkfs.Store
	final         chunkfs.FinalStore
	q             *completionQueue
	n             *namespace
	id, mode      string
	cfg           completionCrashConfig
	finalCalls    atomic.Int32
	chunkCalls    atomic.Int32
	storeReturned atomic.Bool
}

func (p *completionCrashProbe) boundary() (completionCrashBoundary, error) {
	j, err := p.q.readJob(p.cfg.InfoHash)
	if err != nil {
		return completionCrashBoundary{}, err
	}
	m, err := completionCrashManifest(p.n, p.id)
	if err != nil {
		return completionCrashBoundary{}, err
	}
	pending, err := sdk.ListSandboxPendingUploads(p.cfg.Root, filepath.Join(p.cfg.Base, "journal"))
	if err != nil {
		return completionCrashBoundary{}, err
	}
	return completionCrashBoundary{Stage: p.cfg.Stage, QueueState: j.State, PID: os.Getpid(), Sealed: len(j.Entries) == 1, FinalIntent: m.Final != nil, FinalVerified: m.Final != nil && m.Final.Verified, StoreReturned: p.storeReturned.Load(), CleanSource: m.Pending == nil && len(m.Records) == 0, FinalCalls: p.finalCalls.Load(), SDKPending: len(pending)}, nil
}
func (p *completionCrashProbe) selfKill() error {
	b, err := p.boundary()
	if err != nil {
		return err
	}
	if err = completionCrashWrite(filepath.Join(p.cfg.Base, "crash-boundary.json"), b); err != nil {
		return err
	}
	if err = syscall.Kill(os.Getpid(), syscall.SIGKILL); err != nil {
		return err
	}
	select {} // Only this owned helper is killed; do not return to worker.
}
func (p *completionCrashProbe) Get(ctx context.Context, key string) ([]byte, error) {
	if p.mode == "crash" && (p.cfg.Stage == "pending" || p.cfg.Stage == "sealed") {
		j, err := p.q.readJob(p.cfg.InfoHash)
		if err != nil {
			return nil, err
		}
		if p.cfg.Stage == "pending" && j.State == "pending" || p.cfg.Stage == "sealed" && j.State == "verified" {
			return nil, p.selfKill()
		}
	}
	return p.Store.Get(ctx, key)
}
func (p *completionCrashProbe) PutOnce(context.Context, string, []byte) error {
	p.chunkCalls.Add(1)
	return errors.New("crash helper sources are clean; immutable PUT refused")
}
func (p *completionCrashProbe) PutStreamOnce(ctx context.Context, key string, size int64, r io.Reader) error {
	return p.putFinal(size, r, func(source io.Reader) error {
		return p.final.PutStreamOnce(ctx, key, size, source)
	})
}

func (p *completionCrashProbe) publicationStore() chunkfs.PublicationStore {
	return p.Store.(chunkfs.PublicationStore)
}

func (p *completionCrashProbe) CheckPublicationRoute(key string) error {
	return p.publicationStore().CheckPublicationRoute(key)
}

func (p *completionCrashProbe) PreflightPublication(ctx context.Context, pub chunkfs.Publication, existing bool) error {
	return p.publicationStore().PreflightPublication(ctx, pub, existing)
}

func (p *completionCrashProbe) PutPublishedOnce(ctx context.Context, pub chunkfs.Publication, r io.Reader) error {
	return p.putFinal(pub.Size, r, func(source io.Reader) error {
		if pub.Key != "files/"+p.cfg.file() || pub.SHA256 != p.cfg.SHA256 || !p.cfg.Ordinary {
			return errors.New("unexpected crash publication route")
		}
		if p.mode == "crash" && (heldResponseStage(p.cfg.Stage) || p.cfg.Stage == "settle") {
			ctx = p.holdPublicationResponse(ctx, pub)
		}
		if p.mode == "crash" && earlyPublicationCut(p.cfg.Stage) {
			ctx, source = p.interruptPublicationRequest(ctx, pub, source)
		}
		if err := p.publicationStore().PutPublishedOnce(ctx, pub, source); err != nil {
			return err
		}
		identity, err := p.inspectPublication(ctx, pub)
		if err != nil {
			return err
		}
		if err := completionCrashWrite(filepath.Join(p.cfg.Base, "publication-receipt.json"), identity); err != nil {
			return err
		}
		if p.mode == "crash" && p.cfg.Stage == "settle" {
			return p.recreateConfirmedMarker()
		}
		return nil
	})
}

func (p *completionCrashProbe) inspectPublication(ctx context.Context, pub chunkfs.Publication) (chunkfs.ObjectIdentity, error) {
	identity, err := p.Store.(chunkfs.ObjectInspector).InspectObject(ctx, pub.Key)
	if err != nil {
		return identity, err
	}
	owner, err := pub.OwnerSHA256()
	if err != nil {
		return identity, err
	}
	receipt, err := sdk.ReadSandboxOwnedUploadFor(p.cfg.Root, filepath.Join(p.cfg.Base, "journal"), p.cfg.Root+"/"+pub.Key, identity.ID, owner)
	if err != nil {
		return identity, err
	}
	if identity.ID <= 0 || identity.Size != pub.Size || receipt.FileID != identity.ID || receipt.FileBytes != pub.Size || receipt.SourceSHA256 != pub.SHA256 {
		return identity, errors.New("publication receipt identity differs")
	}
	return identity, nil
}

func (p *completionCrashProbe) putFinal(size int64, r io.Reader, upload func(io.Reader) error) error {
	count := p.finalCalls.Add(1)
	if err := completionCrashWrite(filepath.Join(p.cfg.Base, fmt.Sprintf("%s-final-call-%d.json", p.mode, count)), map[string]any{"size": size}); err != nil {
		return err
	}
	if p.mode == "recover" && p.cfg.Stage != "pending" && p.cfg.Stage != "sealed" {
		return errors.New("recovery final POST forbidden")
	}
	if p.mode == "crash" && p.cfg.Stage == "intent" {
		return p.selfKill()
	}
	h := sha256.New()
	if err := upload(io.TeeReader(r, h)); err != nil {
		return err
	}
	if size != int64(p.cfg.fileBytes()) || hex.EncodeToString(h.Sum(nil)) != p.cfg.SHA256 {
		return errors.New("final source differs before crash")
	}
	p.storeReturned.Store(true)
	if p.mode == "crash" && (p.cfg.Stage == "receipt" || p.cfg.Stage == "settle") {
		return p.selfKill()
	}
	return nil
}

type completionCrashReader struct {
	io.ReadCloser
	probe *completionCrashProbe
	once  sync.Once
	read  int64
	hash  hash.Hash
}

func (r *completionCrashReader) Read(b []byte) (int, error) {
	n, err := r.ReadCloser.Read(b)
	r.read += int64(n)
	r.hash.Write(b[:n])
	return n, err
}
func (r *completionCrashReader) Close() error {
	err := r.ReadCloser.Close()
	r.once.Do(func() {
		if err != nil || r.read != completionCrashBytes || hex.EncodeToString(r.hash.Sum(nil)) != r.probe.cfg.SHA256 {
			err = errors.New("readback before commit gate differs")
			return
		}
		if err = completionCrashWrite(filepath.Join(r.probe.cfg.Base, "verified-readback-ready.json"), map[string]int{"pid": os.Getpid()}); err != nil {
			return
		}
		deadline := time.NewTimer(30 * time.Second)
		defer deadline.Stop()
		for {
			if _, e := os.Stat(filepath.Join(r.probe.cfg.Base, "queue-guard-held.json")); e == nil {
				return
			}
			select {
			case <-deadline.C:
				err = errors.New("same parent guard not observed")
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	})
	return err
}
func (p *completionCrashProbe) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	r, err := p.final.OpenFinal(ctx, key)
	return p.gateReadback(r, err)
}

func (p *completionCrashProbe) OpenPublished(ctx context.Context, pub chunkfs.Publication) (io.ReadCloser, error) {
	r, err := p.publicationStore().OpenPublished(ctx, pub)
	return p.gateReadback(r, err)
}

func (p *completionCrashProbe) OpenPublishedRecovery(ctx context.Context, pub chunkfs.Publication) (io.ReadCloser, func() error, error) {
	if s, ok := p.Store.(interface {
		OpenPublishedRecovery(context.Context, chunkfs.Publication) (io.ReadCloser, func() error, error)
	}); ok {
		return s.OpenPublishedRecovery(ctx, pub)
	}
	r, err := p.OpenPublished(ctx, pub)
	return r, nil, err
}

func (p *completionCrashProbe) ReadPublishedAt(ctx context.Context, pub chunkfs.Publication, b []byte, offset int64) (int, error) {
	return p.publicationStore().ReadPublishedAt(ctx, pub, b, offset)
}

func (p *completionCrashProbe) gateReadback(r io.ReadCloser, err error) (io.ReadCloser, error) {
	if err != nil {
		return nil, err
	}
	if p.mode == "crash" && p.cfg.Stage == "verified" && p.storeReturned.Load() {
		h := sha256.New()
		return &completionCrashReader{ReadCloser: r, probe: p, hash: h}, nil
	}
	return r, nil
}
func (p *completionCrashProbe) ReadFinalAt(ctx context.Context, key string, b []byte, offset int64) (int, error) {
	return p.final.ReadFinalAt(ctx, key, b, offset)
}

func TestCompletionCrashHelper(t *testing.T) {
	mode := os.Getenv("SBERDISK_COMPLETION_CRASH_HELPER")
	if mode == "" {
		t.Skip("owned crash/recovery helper only")
	}
	if mode != "crash" && mode != "recover" {
		t.Fatal("invalid helper mode")
	}
	base := os.Getenv("SBERDISK_COMPLETION_CRASH_BASE")
	var cfg completionCrashConfig
	if completionRead(filepath.Join(base, "config.json"), &cfg) != nil || cfg.Version != 1 || cfg.Base != base || !validCompletionHash(cfg.InfoHash) {
		t.Fatal("one-use helper config invalid")
	}
	if cfg.Live && !cfg.validLiveScope() {
		t.Fatal("live helper approval/scope invalid")
	}
	restore, err := completionCrashTLS(cfg)
	if err != nil {
		t.Fatal("helper TLS setup failed")
	}
	defer restore()
	writable := !cfg.Ordinary || mode == "crash" || cfg.Stage == "pending" || cfg.Stage == "sealed"
	store, _, err := openCompletionCrashStore(cfg, writable)
	if err != nil {
		t.Fatal("same ledger unavailable")
	}
	defer store.Close()
	n, err := openNamespaceWithConfig(filepath.Join(base, "state"), store, completionCrashBlock, 8192, 16384, 1<<20, completionCrashPolicy())
	if err != nil {
		t.Fatal("same namespace unavailable")
	}
	defer n.close()
	q, err := openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	mnt := filepath.Join(base, "mnt")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	if err = q.prepare(ctx, n, mnt); err != nil {
		t.Fatal("seal restore failed")
	}
	v, id, err := n.completionVolume(cfg.file())
	if err != nil {
		t.Fatal(err)
	}
	probe := &completionCrashProbe{Store: n.store, final: n.store.(chunkfs.FinalStore), q: q, n: n, id: id, mode: mode, cfg: cfg}
	if err = v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = chunkfs.Open(chunkfs.Options{Dir: n.volumePath(id), Store: probe, BlockBytes: completionCrashBlock, MaxStageBytes: 8192, MaxSizeBytes: 1 << 20, SpoolBudget: n.spoolBudget, FinalRAMBudget: n.finalRAMBudget})
	if err != nil {
		t.Fatal(err)
	}
	n.volumes[id] = v
	server, err := fs.Mount(mnt, &treeDir{ns: n, id: nsRoot}, &fs.Options{MountOptions: fuse.MountOptions{FsName: "chunkfs-completion-crash", Name: "chunkfs-completion-crash"}})
	if err != nil {
		t.Fatal("helper FUSE failed")
	}
	defer func() { _ = server.Unmount(); server.Wait() }()
	if err = completionCrashWrite(filepath.Join(base, mode+"-mount.json"), map[string]any{"pid": os.Getpid(), "queue_restored": true}); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); q.run(ctx, n) }()
	defer func() { cancel(); <-done }()
	for {
		var j completionJob
		if err := q.locked(ctx, func() error {
			var readErr error
			j, readErr = q.readJob(cfg.InfoHash)
			return readErr
		}); err != nil {
			t.Fatal("same job unavailable", err)
		}
		if mode == "crash" && cfg.Stage == "complete" && j.State == "complete" {
			if err = probe.selfKill(); err != nil {
				t.Fatal(err)
			}
		}
		if mode == "crash" && (heldResponseStage(cfg.Stage) || cfg.Stage == "settle" || earlyPublicationCut(cfg.Stage)) && (j.State == "complete" || j.State == "blocked") {
			t.Fatal("expected publication fault boundary was not reached")
		}
		if mode == "recover" && (j.State == "complete" || j.State == "blocked") {
			expect := "complete"
			if cfg.Stage == "intent" || heldResponseStage(cfg.Stage) || earlyPublicationCut(cfg.Stage) {
				expect = "blocked"
			}
			if j.State != expect {
				t.Fatal("recovery state differs; no replay")
			}
			want, err := os.ReadFile(filepath.Join(base, "original.bin"))
			if err != nil || len(want) != cfg.fileBytes() {
				t.Fatal("independent fixture unavailable")
			}
			h := sha256.Sum256(want)
			if hex.EncodeToString(h[:]) != cfg.SHA256 {
				t.Fatal("independent fixture changed")
			}
			fd, err := os.OpenFile(filepath.Join(mnt, cfg.file()), os.O_RDWR, 0)
			if err != nil {
				t.Fatal("fresh FUSE FD unavailable")
			}
			got := make([]byte, len(want))
			nr, readErr := fd.ReadAt(got, 0)
			if readErr != nil || nr != len(want) || !bytes.Equal(got, want) {
				fd.Close()
				t.Fatal("fresh FUSE bytes differ")
			}
			if _, err = fd.WriteAt([]byte{0}, 0); !errors.Is(err, syscall.EROFS) {
				fd.Close()
				t.Fatal("restored seal permits write")
			}
			fd.Close()
			if expect == "complete" {
				rec, ok := v.FinalState()
				if !ok || !rec.Verified {
					t.Fatal("ordinary final not verified")
				}
				var r io.ReadCloser
				if cfg.Ordinary {
					pub := chunkfs.Publication{VolumeID: v.VolumeID(), Key: rec.Key, Size: rec.Size, SHA256: rec.SHA256}
					var original chunkfs.ObjectIdentity
					if rec.Key != "files/"+cfg.file() || v.PublicationKey() != rec.Key || completionRead(filepath.Join(base, "publication-receipt.json"), &original) != nil {
						t.Fatal("original ordinary route/receipt unavailable")
					}
					current, e := probe.inspectPublication(ctx, pub)
					if e != nil || current != original {
						t.Fatal("original provider identity not preserved", e)
					}
					r, err = store.OpenPublished(ctx, pub)
				} else {
					r, err = store.OpenFinal(ctx, rec.Key)
				}
				if err != nil {
					t.Fatal("independent final unavailable")
				}
				got, e := io.ReadAll(io.LimitReader(r, int64(len(want))+1))
				ce := r.Close()
				if e != nil || ce != nil || !bytes.Equal(got, want) {
					t.Fatal("independent ordinary final differs")
				}
			}
			calls := int32(0)
			if cfg.Stage == "pending" || cfg.Stage == "sealed" {
				calls = 1
			}
			if probe.finalCalls.Load() != calls || probe.chunkCalls.Load() != 0 {
				t.Fatal("unexpected recovery mutation attempt")
			}
			if err = completionCrashWrite(filepath.Join(base, "recovery-result.json"), map[string]any{"state": expect, "fresh_fuse_bytes": true, "sealed_erofs": true, "independent_final": expect == "complete", "new_final_calls": calls, "ledger_reserved": store.Stats().ReservedBytes}); err != nil {
				t.Fatal(err)
			}
			t.Log("COMPLETION_CRASH_FRESH_PROCESS_FUSE_SEAL_AND_NO_REPOST_PASS")
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("same helper deadline; retain evidence")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func TestCompletionQueueSIGKILLSDKKernelFUSE(t *testing.T) { completionCrashMatrix(t, false, false) }
func TestCompletionRealProviderQueueSIGKILL(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_COMPLETION_CRASH") != "1" {
		t.Skip("explicit live completion crash opt-in")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("live writes require opt-in")
	}
	completionCrashMatrix(t, true, false)
}

func TestOrdinaryCompletionQueueSIGKILLSDKKernelFUSE(t *testing.T) {
	completionCrashMatrix(t, false, true)
}

func TestOrdinaryCompletionRealProviderQueueSIGKILL(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_ORDINARY_COMPLETION_CRASH") != "1" {
		t.Skip("explicit fresh ordinary completion crash opt-in")
	}
	completionCrashMatrix(t, true, true)
}

func completionCrashMatrix(t *testing.T, live, ordinary bool) {
	completionCrashStagesRun(t, live, ordinary, completionCrashStages)
}

func completionCrashStagesRun(t *testing.T, live, ordinary bool, stages []string) {
	responseCut := len(stages) == 1 && heldResponseStage(stages[0])
	requestCut := len(stages) == 1 && earlyPublicationCut(stages[0])
	settlementCut := len(stages) == 1 && stages[0] == "settle"
	template := completionCrashConfig{Version: 1, Root: "/_go_sberdisk_rwtest_v96mockonly", Live: live, Ordinary: ordinary}
	if responseCut || requestCut || settlementCut {
		template.Stage = stages[0]
	}
	for _, bin := range []string{"fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(bin); err != nil {
			if live {
				t.Fatal("live FUSE dependency missing")
			}
			t.Skip("FUSE dependency missing")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		if live {
			t.Fatal("live FUSE unavailable")
		}
		t.Skip("FUSE unavailable")
	}
	base := t.TempDir()
	if live {
		base = "/data/completion-crash"
		template.Root = os.Getenv("SBERDISK_LIVE_TEST_ROOT")
		if ordinary {
			base = "/data/ordinary-completion-crash"
		}
		if responseCut {
			base = "/data/ordinary-completion-response"
		}
		if requestCut {
			// Each real API root is one-use because the interrupted POST must
			// never be replayed. Keep evidence for separate roots in distinct
			// directories so a later stage cannot overwrite an earlier result.
			suffix := strings.TrimPrefix(template.Root, "/_go_sberdisk_rwtest_v140ordinaryinterrupt_")
			base = filepath.Join("/data", "ordinary-completion-interruption-"+suffix)
		}
		if settlementCut {
			base = "/data/ordinary-confirmed-marker"
		}
		if !template.validLiveScope() {
			t.Fatal("fresh disposable root and live write approval required")
		}
		if os.Mkdir(base, 0700) != nil {
			t.Fatal("one-use fixture exists; inspect, never reset")
		}
	}
	root := template.Root
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	var cloud *v96Cloud
	if !live {
		cloud = newV96Cloud()
		server := httptest.NewTLSServer(cloud)
		defer server.Close()
		ca := filepath.Join(base, "mock-ca.crt")
		if os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600) != nil {
			t.Fatal("mock CA unavailable")
		}
		template.MockAddress, template.MockCA = server.Listener.Addr().String(), ca
	}
	restore, err := completionCrashTLS(template)
	if err != nil {
		t.Fatal("TLS setup unavailable")
	}
	defer restore()
	var source sdk.CredentialSource = v96Creds{}
	if live {
		source = privateJSONCredentials{path: completionCrashLiveTokenFile()}
	}
	client, err := sdk.New(source)
	if err != nil {
		t.Fatal("SDK unavailable")
	}
	var before int64
	quota := func() int64 {
		t.Helper()
		p, err := client.QuoteRaw(ctx)
		if err != nil {
			t.Fatal("quota unavailable")
		}
		var q struct{ All, Used struct{ Bytes int64 } }
		if json.Unmarshal(p, &q) != nil || q.All.Bytes <= q.Used.Bytes {
			t.Fatal("quota schema invalid")
		}
		return q.All.Bytes - q.Used.Bytes
	}
	if live {
		if client.ProfileReachable(ctx) != nil {
			t.Fatal("verified-TLS auth unavailable")
		}
		before = quota()
		if before < 32<<20 {
			t.Fatal("quota headroom unavailable")
		}
		setup := filepath.Join(base, "setup-journal")
		if os.Mkdir(setup, 0700) != nil {
			t.Fatal("setup journal unavailable")
		}
		writer, err := sdk.NewSandboxWriterWithJournal(client, root, setup)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = writer.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("fresh root setup failed; no replay")
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var totalReserved int64
	for _, stage := range stages {
		cfg := template
		cfg.Stage = stage
		cfg.Base = filepath.Join(base, stage)
		if os.Mkdir(cfg.Base, 0700) != nil {
			t.Fatal("one-use stage unavailable")
		}
		for _, name := range []string{"state", "journal", "queue", "mnt"} {
			if os.Mkdir(filepath.Join(cfg.Base, name), 0700) != nil {
				t.Fatal("private stage unavailable")
			}
		}
		original := make([]byte, cfg.fileBytes())
		if _, err = rand.Read(original); err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(original)
		cfg.SHA256 = hex.EncodeToString(h[:])
		if os.WriteFile(filepath.Join(cfg.Base, "original.bin"), original, 0600) != nil {
			t.Fatal("independent fixture unavailable")
		}
		raw := completionMetainfo([]string{cfg.file()}, [][]byte{original}, false)
		meta, err := parseCompletionTorrent(raw)
		if err != nil {
			t.Fatal(err)
		}
		cfg.InfoHash = meta.InfoHash
		if err = completionCrashWrite(filepath.Join(cfg.Base, "config.json"), cfg); err != nil {
			t.Fatal(err)
		}
		store, _, err := completionCrashStore(cfg)
		if err != nil {
			t.Fatal("stage ledger unavailable")
		}
		mnt := filepath.Join(cfg.Base, "mnt")
		done := make(chan error, 1)
		queue := filepath.Join(cfg.Base, "queue")
		publicationQueue := ""
		if ordinary {
			publicationQueue = queue
		}
		go func() {
			err := runMultiMountLifecycleLayout(mnt, filepath.Join(cfg.Base, "state"), store, completionCrashBlock, 8192, 16384, 1<<20, false, queue, nil, nil, publicationQueue, completionCrashPolicy())
			done <- errors.Join(err, store.Close())
		}()
		mounted := false
		for i := 0; i < 200; i++ {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				mounted = true
				break
			}
			select {
			case <-done:
				t.Fatal("initial mount terminal before readiness")
			default:
			}
			time.Sleep(25 * time.Millisecond)
		}
		if !mounted {
			t.Fatal("same initial mount readiness unconfirmed")
		}
		q, err := openCompletionQueue(filepath.Join(cfg.Base, "queue"))
		if err != nil {
			t.Fatal(err)
		}
		if err = q.register(ctx, raw); err != nil {
			t.Fatal(err)
		}
		fd, err := os.OpenFile(filepath.Join(mnt, cfg.file()), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			t.Fatal("initial FUSE source unavailable")
		}
		if nr, e := fd.WriteAt(original, 0); e != nil || nr != len(original) {
			fd.Close()
			t.Fatal("initial FUSE source write failed; no replay")
		}
		if err = fd.Sync(); err != nil {
			fd.Close()
			t.Fatal("initial FUSE fsync failed; no replay")
		}
		fd.Close()
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("initial mount unmount failed")
		}
		select {
		case err = <-done:
			if err != nil {
				t.Fatal("initial mount exit failed")
			}
		case <-time.After(20 * time.Second):
			t.Fatal("initial mount terminal state unconfirmed")
		}
		if err = q.enqueue(ctx, cfg.InfoHash, "", false); err != nil {
			t.Fatal(err)
		}
		start := func(mode string) (*exec.Cmd, <-chan error) {
			t.Helper()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestCompletionCrashHelper$", "-test.v", "-test.timeout=14m")
			cmd.Env = append(os.Environ(), "SBERDISK_COMPLETION_CRASH_HELPER="+mode, "SBERDISK_COMPLETION_CRASH_BASE="+cfg.Base)
			log, err := os.OpenFile(filepath.Join(cfg.Base, mode+"-helper.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			cmd.Stdout, cmd.Stderr = log, log
			if cmd.Start() != nil {
				log.Close()
				t.Fatal("owned helper start failed")
			}
			wait := make(chan error, 1)
			go func() { err := cmd.Wait(); log.Close(); wait <- err }()
			return cmd, wait
		}
		cmd, wait := start("crash")
		var killed error
		var observation heldPublicationResponse
		if heldResponseStage(stage) {
			observation, killed = crashAfterHeldResponse(t, ctx, cfg, cmd, wait, client)
		} else if stage == "verified" {
			ready := false
			for !ready {
				if _, e := os.Stat(filepath.Join(cfg.Base, "verified-readback-ready.json")); e == nil {
					ready = true
					break
				}
				select {
				case <-wait:
					t.Fatal("same verified helper exited before gate")
				case <-ctx.Done():
					t.Fatal("same helper gate deadline")
				case <-time.After(20 * time.Millisecond):
				}
			}
			if err = q.locked(ctx, func() error {
				if e := completionCrashWrite(filepath.Join(cfg.Base, "queue-guard-held.json"), map[string]int{"pid": cmd.Process.Pid}); e != nil {
					return e
				}
				for {
					j, e := q.readJob(cfg.InfoHash)
					if e != nil {
						return e
					}
					if len(j.Entries) != 1 {
						return errors.New("seal lost before local commit")
					}
					m, e := completionCrashManifest(&namespace{dir: filepath.Join(cfg.Base, "state")}, j.Entries[0].ID)
					if e != nil {
						return e
					}
					if m.Final != nil && m.Final.Verified {
						pending, e := sdk.ListSandboxPendingUploads(root, filepath.Join(cfg.Base, "journal"))
						if e != nil {
							return e
						}
						b := completionCrashBoundary{Stage: stage, PID: cmd.Process.Pid, QueueState: j.State, Sealed: true, FinalIntent: true, FinalVerified: true, StoreReturned: true, CleanSource: m.Pending == nil && len(m.Records) == 0, FinalCalls: 1, SDKPending: len(pending)}
						if e = completionCrashWrite(filepath.Join(cfg.Base, "crash-boundary.json"), b); e != nil {
							return e
						}
						if e = cmd.Process.Kill(); e != nil {
							return e
						}
						killed = <-wait
						return nil
					}
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(10 * time.Millisecond):
					}
				}
			}); err != nil {
				t.Fatal("verified local commit injection failed; preserve helper", err)
			}
		} else {
			select {
			case killed = <-wait:
			case <-ctx.Done():
				t.Fatal("same crash helper terminal state unconfirmed")
			}
		}
		var exit *exec.ExitError
		if !errors.As(killed, &exit) || ctx.Err() != nil {
			t.Fatal("guarded crash not established")
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
			t.Fatal("owned helper did not die by SIGKILL")
		}
		var b completionCrashBoundary
		pendingCount := 0
		if heldResponseStage(stage) || stage == "settle" || earlyPublicationCut(stage) {
			pendingCount = 1
		}
		if completionRead(filepath.Join(cfg.Base, "crash-boundary.json"), &b) != nil || b.Stage != stage || b.PID != cmd.Process.Pid || b.SDKPending != pendingCount || !b.CleanSource {
			t.Fatal("durable crash boundary invalid")
		}
		expectSeal := stage != "pending"
		expectIntent := stage != "pending" && stage != "sealed"
		expectVerified := stage == "verified" || stage == "complete"
		expectReturned := stage == "receipt" || stage == "settle" || stage == "verified" || stage == "complete"
		calls := int32(0)
		if expectIntent {
			calls = 1
		}
		if b.Sealed != expectSeal || b.FinalIntent != expectIntent || b.FinalVerified != expectVerified || b.FinalCalls != calls || b.StoreReturned != expectReturned {
			t.Fatal("crash boundary layout differs")
		}
		if ordinary && expectIntent {
			j, err := q.readJob(cfg.InfoHash)
			if err != nil || len(j.Entries) != 1 {
				t.Fatal("ordinary durable seal is missing", err)
			}
			rec, err := completionCrashManifest(&namespace{dir: filepath.Join(cfg.Base, "state")}, j.Entries[0].ID)
			key := "files/" + cfg.file()
			if err != nil || rec.Version != 2 || rec.PublicationKey != key || rec.Final == nil || rec.Final.Key != key {
				t.Fatal("ordinary crash route is missing", err)
			}
		}
		if stage == "complete" && b.QueueState != "complete" || stage != "complete" && b.QueueState != map[bool]string{true: "verified", false: "pending"}[expectSeal] {
			t.Fatal("crash queue phase differs")
		}
		// Kernel process termination is authoritative; only now detach its stale mount.
		if exec.Command("fusermount3", "-uz", mnt).Run() != nil {
			t.Fatal("stale owned mount detach failed")
		}
		if e := exec.Command("mountpoint", "-q", mnt).Run(); e == nil {
			t.Fatal("stale mount still attached")
		}
		mountInfo, err := os.ReadFile(filepath.Join(cfg.Base, "crash-mount.json"))
		if err != nil || !bytes.Contains(mountInfo, []byte("queue_restored")) {
			t.Fatal("real crash mount not established")
		}
		t.Logf("COMPLETION_REAL_SIGKILL_BOUNDARY_PASS stage=%s queue=%s final_intent=%t verified=%t", stage, b.QueueState, b.FinalIntent, b.FinalVerified)
		_, recovered := start("recover")
		select {
		case err = <-recovered:
			if err != nil {
				t.Fatal("same-state fresh helper failed; inspect preserved logs")
			}
		case <-ctx.Done():
			t.Fatal("same recovery helper terminal state unconfirmed")
		}
		p, err := os.ReadFile(filepath.Join(cfg.Base, "recover-helper.log"))
		if err != nil || !bytes.Contains(p, []byte("COMPLETION_CRASH_FRESH_PROCESS_FUSE_SEAL_AND_NO_REPOST_PASS")) {
			t.Fatal("fresh helper positive proof missing")
		}
		var result struct {
			State            string
			FreshFUSEBytes   bool  `json:"fresh_fuse_bytes"`
			SealedEROFS      bool  `json:"sealed_erofs"`
			IndependentFinal bool  `json:"independent_final"`
			NewFinalCalls    int   `json:"new_final_calls"`
			LedgerReserved   int64 `json:"ledger_reserved"`
		}
		if completionRead(filepath.Join(cfg.Base, "recovery-result.json"), &result) != nil || !result.FreshFUSEBytes || !result.SealedEROFS {
			t.Fatal("independent recovery result unavailable")
		}
		if heldResponseStage(stage) {
			verifyHeldResponseRecovery(t, ctx, cfg, client, observation, q)
			if result.State != "blocked" || result.IndependentFinal || result.NewFinalCalls != 0 {
				t.Fatal("fresh helper incorrectly adopted or replayed the final")
			}
		}
		if earlyPublicationCut(stage) {
			verifyInterruptedPublication(t, ctx, cfg, client, q, result.State, result.NewFinalCalls)
			if cloud != nil {
				cloud.mu.Lock()
				blocks := (int64(cfg.fileBytes()) + completionCrashBlock - 1) / completionCrashBlock
				unchanged := int64(cloud.uploads) == blocks && int64(len(cloud.files)) == blocks && len(cloud.sessions) == 1
				for _, target := range cloud.sessions {
					unchanged = unchanged && target == cfg.Root+"/files/"+cfg.file()
				}
				cloud.mu.Unlock()
				if !unchanged {
					t.Fatal("offline peer did not observe exactly one final session and zero completed final bodies")
				}
			}
		}
		if stage == "settle" {
			pending, err := sdk.ListSandboxPendingUploads(root, filepath.Join(cfg.Base, "journal"))
			if err != nil || len(pending) != 0 || result.State != "complete" || result.NewFinalCalls != 0 || !result.IndependentFinal {
				t.Fatal("recovery did not settle only the confirmed marker", err)
			}
		}
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			t.Fatal("fresh helper mount not removed")
		}
		totalReserved += result.LedgerReserved
		t.Logf("COMPLETION_CRASH_RECOVERY_PASS stage=%s state=%s new_final_calls=%d", stage, result.State, result.NewFinalCalls)
	}
	var after int64
	if live {
		after = quota()
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	if settlementCut {
		result := map[string]any{"stage": "settle", "actual_sigkill": true, "reconstructed_confirmed_marker": true, "real_kernel_fuse": true, "ordinary_namespace": true, "pending_marker_settled": true, "new_final_calls": 0, "reserved_payload_bytes": totalReserved, "quota_before": before, "quota_after": after, "memory_peak_bytes": strings.TrimSpace(string(peak))}
		if err = completionCrashWrite(filepath.Join(base, "result.json"), result); err != nil {
			t.Fatal(err)
		}
		t.Log("COMPLETION_CONFIRMED_MARKER_SETTLED_GET_ONLY_PASS")
		return
	}
	if requestCut {
		result := map[string]any{"stage": stages[0], "actual_sigkill": true, "real_kernel_fuse": true, "ordinary_namespace": true, "pending_marker_preserved": true, "remote_directory_empty_after_restart": true, "new_final_calls": 0, "reserved_payload_bytes": totalReserved, "quota_before": before, "quota_after": after, "memory_peak_bytes": strings.TrimSpace(string(peak))}
		if err = completionCrashWrite(filepath.Join(base, "result.json"), result); err != nil {
			t.Fatal(err)
		}
		t.Log("COMPLETION_INTERRUPTED_REQUEST_SIGKILL_GET_ONLY_BLOCKED_PASS")
		return
	}
	if responseCut {
		result := map[string]any{"stage": stages[0], "multipart_first_byte": stages[0] == multipartResponseStage, "actual_sigkill": true, "real_kernel_fuse": true, "ordinary_namespace": true, "server_final_verified_before_and_after": true, "pending_marker_preserved": true, "new_final_calls": 0, "reserved_payload_bytes": totalReserved, "observer_reserved_bytes": 2 * (completionCrashBytes + 1), "quota_before": before, "quota_after": after, "memory_peak_bytes": strings.TrimSpace(string(peak))}
		if err = completionCrashWrite(filepath.Join(base, "result.json"), result); err != nil {
			t.Fatal(err)
		}
		t.Log("COMPLETION_APPLIED_MULTIPART_RESPONSE_SIGKILL_GET_ONLY_BLOCKED_PASS")
		return
	}
	result := map[string]any{"stages": len(completionCrashStages), "ordinary_namespace": ordinary, "actual_sigkill": true, "real_kernel_fuse": true, "five_completed_one_safely_blocked": true, "uncertain_final_reposts": 0, "source_blocks_retained": true, "cloud_delete_or_purge": false, "reserved_payload_bytes": totalReserved, "quota_before": before, "quota_after": after, "expected_stored_bytes": 6*5*4096 + 5*completionCrashBytes, "memory_peak_bytes": strings.TrimSpace(string(peak))}
	if err = completionCrashWrite(filepath.Join(base, "result.json"), result); err != nil {
		t.Fatal(err)
	}
	t.Log("COMPLETION_SIX_SIGKILL_BOUNDARIES_FRESH_PROCESS_FUSE_READ_SEALS_NO_UNCERTAIN_POST_REPLAY_PASS")
}
