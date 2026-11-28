//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync/atomic"
	"testing"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

const retainedStockSeedLimit = 150 << 20

type retainedStockPlan struct {
	Base, WorkingCopy, Scope                                                            string
	ManifestSHA256, LedgerSHA256, JobSHA256, BindingSHA256, TorrentSHA256, ResumeSHA256 string
	ReservedBytes                                                                       int64
	AttemptedOps                                                                        uint64
}

func TestRetainedLargeOrdinaryStock512MiBRealProvider(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_RETAINED_512_MIB_STOCK") != "1" {
		t.Skip("explicit retained 512 MiB stock continuation")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("real scoped writes require authorization")
	}
	parent, _ := stockLivePaths(t, "SBERDISK_LARGE_STOCK")
	base := filepath.Join(parent, "large-ordinary")
	plan := readRetainedStockPlan(t, base)
	runLargeOrdinaryStockActor(t, largeStock512MiB, true, &plan)
}

func TestNativeRetainedStockCheckpointPreflight(t *testing.T) {
	if os.Getenv("SBERDISK_RETAINED_STOCK_PREFLIGHT") != "1" {
		t.Skip("explicit read-only retained stock checkpoint validation")
	}
	parent := os.Getenv("SBERDISK_LARGE_STOCK_PARENT")
	if err := privateDir(parent); err != nil {
		t.Fatal("private original parent required", err)
	}
	base := filepath.Join(parent, "large-ordinary")
	plan := readRetainedStockPlan(t, base)
	q, err := openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	_, raw := retainedStockVerify(t, q, base, os.Getenv("SBERDISK_LIVE_TEST_ROOT"), largeStock512MiB, &plan)
	if _, err := retainedStockSeedAddress(raw); err != nil {
		t.Fatal(err)
	}
	t.Logf("RETAINED_STOCK_CHECKPOINT_PASS spent=%d attempts=%d", plan.ReservedBytes, plan.AttemptedOps)
}

func readRetainedStockPlan(t *testing.T, base string) retainedStockPlan {
	t.Helper()
	var plan retainedStockPlan
	name := os.Getenv("SBERDISK_RETAINED_STOCK_PLAN_FILE")
	planSHA := os.Getenv("SBERDISK_RETAINED_STOCK_PLAN_SHA256")
	err := completionRead(name, &plan)
	if name == "" || len(planSHA) != 64 || errStringHex(planSHA) || err != nil || stockSHA256(t, name, 4096) != planSHA {
		t.Fatal("exact retained stock plan required", err)
	}
	return plan
}

func errStringHex(value string) bool {
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return true
		}
	}
	return false
}

func stockSHA256(t *testing.T, path string, limit int64) string {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		t.Fatal("retained file missing, oversized or unsafe", err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, limit+1))
	if err = errors.Join(err, f.Close()); err != nil || n != info.Size() {
		t.Fatal("retained file changed while hashing", err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func retainedStockVerify(t *testing.T, q *completionQueue, base, scope string, tier largeStockTier, plan *retainedStockPlan) (completionTorrent, []byte) {
	t.Helper()
	view, viewErr := os.Stat(base)
	copyInfo, copyErr := os.Stat(plan.WorkingCopy)
	if plan.Base != base || plan.Scope != scope || plan.WorkingCopy == base || privateDir(plan.WorkingCopy) != nil || viewErr != nil || copyErr != nil ||
		!os.SameFile(view, copyInfo) {
		t.Fatal("retained actor requires its private bind-mounted working copy")
	}
	torrent := filepath.Join(base, "stock/source.torrent")
	if stockSHA256(t, torrent, 1<<20) != plan.TorrentSHA256 {
		t.Fatal("saved torrent differs")
	}
	raw, err := os.ReadFile(torrent)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := parseCompletionTorrent(raw)
	if err != nil || len(meta.Files) != 1 || meta.Files[0] != (completionFile{largeStockName, tier.size}) {
		t.Fatal("retained metainfo differs from the original fixture", err)
	}
	var job completionJob
	var binding completionBinding
	jobPath := filepath.Join(q.dir, meta.InfoHash+".job")
	bindingPath := filepath.Join(q.dir, "binding.json")
	if stockSHA256(t, jobPath, 1<<20) != plan.JobSHA256 || completionRead(jobPath, &job) != nil ||
		job.InfoHash != meta.InfoHash || job.State != "registered" || job.Attempts != 0 || len(job.Entries) != 0 || !bytes.Equal(raw, job.Metainfo) ||
		stockSHA256(t, bindingPath, 4096) != plan.BindingSHA256 || completionRead(bindingPath, &binding) != nil || binding.State != filepath.Join(base, "state") ||
		binding.Mountpoint != filepath.Join(base, "mnt") || binding.Scope != scope || binding.Backend != "sberdisk" {
		t.Fatal("retained queue registration or mount binding differs")
	}
	resumePath := filepath.Join(base, "stock/client/resume", meta.InfoHash+".resume")
	cachePath := filepath.Join(base, "stock/client/torrents", meta.InfoHash+".torrent")
	if stockSHA256(t, resumePath, 1<<20) != plan.ResumeSHA256 || stockSHA256(t, cachePath, 1<<20) != plan.TorrentSHA256 {
		t.Fatal("saved Transmission resume or cached metainfo differs")
	}
	manifests, err := filepath.Glob(filepath.Join(base, "state/volumes/*/manifest.json"))
	if err != nil || len(manifests) != 1 || stockSHA256(t, manifests[0], 8<<20) != plan.ManifestSHA256 {
		t.Fatal("retained manifest differs", err)
	}
	var manifest struct {
		Size, BlockBytes int64
		Pending, Final   json.RawMessage
	}
	m, err := os.ReadFile(manifests[0])
	if err != nil || json.Unmarshal(m, &manifest) != nil || manifest.Size != tier.size || manifest.BlockBytes != tier.block ||
		string(manifest.Pending) != "null" || string(manifest.Final) != "null" {
		t.Fatal("retained manifest still has an intent or differs", err)
	}
	if pending, err := sdk.ListSandboxPendingUploads(scope, filepath.Join(base, "journal")); err != nil || len(pending) != 0 {
		t.Fatal("retained scope still has SDK pending markers", err)
	}
	ledgerPath := filepath.Join(base, "state/transfer-budget.json")
	var ledger struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}
	if stockSHA256(t, ledgerPath, 4096) != plan.LedgerSHA256 || completionRead(ledgerPath, &ledger) != nil ||
		ledger.Version != 1 || ledger.Scope != scope || ledger.MaximumBytes != tier.ledger || ledger.ReservedBytes <= 0 || ledger.ReservedBytes >= tier.ledger ||
		ledger.ReservedBytes != plan.ReservedBytes || ledger.AttemptedOps == 0 || ledger.AttemptedOps != plan.AttemptedOps {
		t.Fatal("retained cumulative ledger differs")
	}
	return meta, raw
}

var retainedStockAnnounce = regexp.MustCompile(`^d8:announce([0-9]+):(http://(127\.0\.0\.1:[0-9]+)/announce)4:info`)

func retainedStockSeedAddress(raw []byte) (string, error) {
	match := retainedStockAnnounce.FindSubmatch(raw)
	if len(match) != 4 || string(match[1]) != strconv.Itoa(len(match[2])) {
		return "", errors.New("original IPv4 loopback announce required")
	}
	_, port, err := net.SplitHostPort(string(match[3]))
	n, convErr := strconv.Atoi(port)
	if err != nil || convErr != nil || n < 1024 || n > 65535 {
		return "", errors.New("invalid saved loopback port")
	}
	return string(match[3]), nil
}

func startRetainedStockWebseed(t *testing.T, raw []byte, handler http.Handler) *httptest.Server {
	t.Helper()
	address, err := retainedStockSeedAddress(raw)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal("original loopback webseed port is unavailable", err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	return server
}

type retainedStockSeedWriter struct {
	http.ResponseWriter
	reserved *atomic.Int64
}

func (w retainedStockSeedWriter) Write(p []byte) (int, error) {
	if w.reserved.Add(int64(len(p))) > retainedStockSeedLimit {
		return 0, fmt.Errorf("retained stock webseed exceeds %d bytes", retainedStockSeedLimit)
	}
	return w.ResponseWriter.Write(p)
}

func TestRetainedStockSeedAddressRejectsUnrelatedEndpoint(t *testing.T) {
	url := "http://127.0.0.1:55555/announce"
	raw := fmt.Appendf(nil, "d8:announce%d:%s4:info", len(url), url)
	if got, err := retainedStockSeedAddress(raw); err != nil || got != "127.0.0.1:55555" {
		t.Fatal("retained loopback port not preserved", got, err)
	}
	for _, bad := range []string{
		fmt.Sprintf("d8:announce%d:%s4:info", len(url)+1, url),
		"d8:announce29:http://10.0.0.1:55555/announce4:info",
		"d8:announce28:http://127.0.0.1:102/announce4:info",
	} {
		if _, err := retainedStockSeedAddress([]byte(bad)); err == nil {
			t.Fatal("invalid saved webseed accepted")
		}
	}
}

func TestRetainedStockSeedCannotServeBeyondAllowance(t *testing.T) {
	var reserved atomic.Int64
	reserved.Store(retainedStockSeedLimit - 1)
	response := httptest.NewRecorder()
	w := retainedStockSeedWriter{response, &reserved}
	if n, err := w.Write([]byte{1}); n != 1 || err != nil {
		t.Fatal("last budgeted byte was refused", n, err)
	}
	if n, err := w.Write([]byte{2}); n != 0 || err == nil || response.Body.Len() != 1 {
		t.Fatal("retained seed exceeded its budget", n, err)
	}
}
