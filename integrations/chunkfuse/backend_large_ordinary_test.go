//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const largeStockName = "large-ordinary.bin"
const largeColdFullReadTimeout = 110 * time.Minute

type largeColdReadProgress struct {
	reader io.Reader
	bytes  *atomic.Int64
}

func (r largeColdReadProgress) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	r.bytes.Add(int64(n))
	return n, err
}

func readLargeColdFullSHA(t *testing.T, ctx context.Context, path string, stop func()) (int64, string, error) {
	t.Helper()
	reader, err := exec.LookPath("dd")
	if err != nil {
		return 0, "", errors.New("cold full SHA reader unavailable")
	}
	readCtx, cancel := context.WithTimeout(ctx, largeColdFullReadTimeout)
	defer cancel()
	cmd := exec.CommandContext(readCtx, reader, "if="+path, "bs=1048576", "status=none")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, "", errors.New("cold full SHA pipe unavailable")
	}
	if err := cmd.Start(); err != nil {
		return 0, "", errors.New("cold full SHA consumer did not start")
	}
	var copied atomic.Int64
	digest := sha256.New()
	copyDone := make(chan error, 1)
	started := time.Now()
	go func() {
		_, copyErr := io.CopyBuffer(digest, largeColdReadProgress{reader: stdout, bytes: &copied}, make([]byte, 1<<20))
		copyDone <- copyErr
	}()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case copyErr := <-copyDone:
			waitErr := cmd.Wait()
			if readCtx.Err() != nil {
				return copied.Load(), hex.EncodeToString(digest.Sum(nil)), errors.Join(readCtx.Err(), copyErr, waitErr)
			}
			return copied.Load(), hex.EncodeToString(digest.Sum(nil)), errors.Join(copyErr, waitErr)
		case <-ticker.C:
			t.Logf("LARGE_ORDINARY_COLD_FULL_RUNNING elapsed=%s bytes=%d", time.Since(started).Round(time.Second), copied.Load())
		case <-readCtx.Done():
			_ = cmd.Process.Kill()
			stop()
			copyErr := <-copyDone
			waitErr := cmd.Wait()
			return copied.Load(), hex.EncodeToString(digest.Sum(nil)), errors.Join(readCtx.Err(), copyErr, waitErr)
		}
	}
}

type largeStockTier struct {
	scopePattern          string
	size                  int64
	maxFile               int64
	block                 int64
	stage                 int64
	directStage           int64
	ledger                int64
	timeout               time.Duration
	coldFull              bool
	requireQuotaAdmission bool
}

var largeStock112MiB = largeStockTier{
	scopePattern: `^/_go_sberdisk_rwtest_v137large_[a-f0-9]{16}$`,
	size:         (112 << 20) + 37,
	maxFile:      128 << 20,
	block:        2 << 20,
	stage:        16 << 20,
	directStage:  96 << 20,
	ledger:       2_000_000_000,
	timeout:      65 * time.Minute,
}

var largeStock256MiB = largeStockTier{
	scopePattern: `^/_go_sberdisk_rwtest_v142large_[a-f0-9]{16}$`,
	size:         (256 << 20) - 37,
	maxFile:      256 << 20,
	block:        2 << 20,
	stage:        32 << 20,
	directStage:  128 << 20,
	ledger:       6_000_000_000,
	timeout:      180 * time.Minute,
}

var largeStock512MiB = largeStockTier{
	scopePattern: `^/_go_sberdisk_rwtest_v145large_[a-f0-9]{16}$`,
	size:         (512 << 20) - 37,
	maxFile:      512 << 20,
	block:        2 << 20,
	stage:        64 << 20,
	directStage:  192 << 20,
	ledger:       12_000_000_000,
	timeout:      330 * time.Minute,
}

var largeStock1GiB = largeStockTier{
	scopePattern: `^/_go_sberdisk_rwtest_v147large_[a-f0-9]{16}$`,
	size:         (1 << 30) - 37,
	maxFile:      1 << 30,
	block:        2 << 20,
	stage:        128 << 20,
	directStage:  256 << 20,
	ledger:       24_000_000_000,
	timeout:      75 * time.Minute,
}

var largeStock1GiBFourMiB = largeStockTier{
	scopePattern: largeStock1GiB.scopePattern,
	size:         largeStock1GiB.size,
	maxFile:      largeStock1GiB.maxFile,
	block:        4 << 20,
	stage:        192 << 20,
	directStage:  192 << 20,
	ledger:       largeStock1GiB.ledger,
	timeout:      largeStock1GiB.timeout,
}

var largeStock3GiBFourMiB = largeStockTier{
	scopePattern: `^/_go_sberdisk_rwtest_v150large_[a-f0-9]{16}$`,
	size:         (3 << 30) - 37,
	maxFile:      3 << 30,
	block:        4 << 20,
	stage:        768 << 20,
	directStage:  768 << 20,
	ledger:       64_000_000_000,
	timeout:      220 * time.Minute,
	coldFull:     true,
}

var largeStock4GiBFourMiB = largeStockTier{
	scopePattern: `^/_go_sberdisk_rwtest_v151large_[a-f0-9]{16}$`,
	size:         (4 << 30) - 37,
	maxFile:      4 << 30,
	block:        4 << 20,
	stage:        768 << 20,
	directStage:  768 << 20,
	ledger:       96_000_000_000,
	timeout:      8 * time.Hour,
	coldFull:     true,
}

// The webseed and metainfo generator share a deterministic byte source. It
// supports overlapping ranges without materializing a full seed file.
type largeStockSeed struct {
	size int64
	salt uint64
}

func (seed largeStockSeed) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fs.ErrInvalid
	}
	if off >= seed.size {
		return 0, io.EOF
	}
	n := min(int64(len(p)), seed.size-off)
	for i := int64(0); i < n; i++ {
		pos := uint64(off + i)
		word := (pos/8 + 1 + seed.salt) * 0x9e3779b97f4a7c15
		word ^= word >> 29
		word *= 0xbf58476d1ce4e5b9
		p[i] = byte(word >> ((pos % 8) * 8))
	}
	if n != int64(len(p)) {
		return int(n), io.EOF
	}
	return int(n), nil
}

func largeStockMetainfo(t *testing.T, baseURL, name string, seed largeStockSeed) ([]byte, string) {
	t.Helper()
	const piece = 256 << 10
	var pieces bytes.Buffer
	full := sha256.New()
	for at := int64(0); at < seed.size; at += piece {
		next := min(int64(piece), seed.size-at)
		h := sha1.New()
		if read, err := io.Copy(io.MultiWriter(h, full), io.NewSectionReader(seed, at, next)); err != nil || read != next {
			t.Fatal("virtual seed piece", read, err)
		}
		pieces.Write(h.Sum(nil))
	}
	announce := baseURL + "/announce"
	url := baseURL + "/"
	var torrent bytes.Buffer
	fmt.Fprintf(&torrent, "d8:announce%d:%s4:infod6:lengthi%de4:name%d:%s12:piece lengthi%de6:pieces%d:", len(announce), announce, seed.size, len(name), name, piece, pieces.Len())
	torrent.Write(pieces.Bytes())
	fmt.Fprintf(&torrent, "7:privatei1ee8:url-listl%d:%see", len(url), url)
	return torrent.Bytes(), hex.EncodeToString(full.Sum(nil))
}

func TestLargeOrdinaryStockKernelOffline(t *testing.T) {
	tier := largeStock112MiB
	tier.coldFull = true
	runLargeOrdinaryStock(t, tier, false)
}

func TestLargeOrdinaryStock256MiBKernelOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_256_MIB_STOCK") != "1" {
		t.Skip("explicit 256 MiB stock kernel test")
	}
	runLargeOrdinaryStock(t, largeStock256MiB, false)
}

func TestLargeOrdinaryStock512MiBKernelOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_512_MIB_STOCK") != "1" {
		t.Skip("explicit 512 MiB stock kernel test")
	}
	runLargeOrdinaryStock(t, largeStock512MiB, false)
}

func TestLargeOrdinaryStock1GiBKernelOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_1_GIB_STOCK") != "1" {
		t.Skip("explicit 1 GiB stock kernel test")
	}
	runLargeOrdinaryStock(t, largeStock1GiB, false)
}

func TestLargeOrdinaryStock1GiBFourMiBKernelOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_1_GIB_4_MIB_STOCK") != "1" {
		t.Skip("explicit 1 GiB stock kernel test with 4 MiB blocks")
	}
	runLargeOrdinaryStock(t, largeStock1GiBFourMiB, false)
}

func TestLargeOrdinaryStock3GiBFourMiBKernelOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_3_GIB_4_MIB_STOCK") != "1" {
		t.Skip("explicit 3 GiB stock kernel test with 4 MiB blocks")
	}
	runLargeOrdinaryStock(t, largeStock3GiBFourMiB, false)
}

func TestLargeOrdinaryStock4GiBFourMiBKernelOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_4_GIB_4_MIB_STOCK") != "1" {
		t.Skip("explicit 4 GiB stock kernel test with 4 MiB blocks")
	}
	runLargeOrdinaryStock(t, largeStock4GiBFourMiB, false)
}

func TestLargeOrdinaryStockRealProvider(t *testing.T) {
	runLargeOrdinaryStockLive(t, largeStock112MiB, "SBERDISK_LIVE_LARGE_ORDINARY_STOCK")
}

func TestLargeOrdinaryStock256MiBRealProvider(t *testing.T) {
	runLargeOrdinaryStockLive(t, largeStock256MiB, "SBERDISK_LIVE_256_MIB_STOCK")
}

func TestLargeOrdinaryStock512MiBRealProvider(t *testing.T) {
	runLargeOrdinaryStockLive(t, largeStock512MiB, "SBERDISK_LIVE_512_MIB_STOCK")
}

func TestLargeOrdinaryStock1GiBRealProvider(t *testing.T) {
	tier := largeStock1GiB
	tier.timeout = 8 * time.Hour
	runLargeOrdinaryStockLive(t, tier, "SBERDISK_LIVE_1_GIB_STOCK")
}

func TestLargeOrdinaryStock1GiBFourMiBRealProvider(t *testing.T) {
	tier := largeStock1GiBFourMiB
	tier.timeout = 8 * time.Hour
	runLargeOrdinaryStockLive(t, tier, "SBERDISK_LIVE_1_GIB_4_MIB_STOCK")
}

func TestLargeOrdinaryStock3GiBFourMiBRealProvider(t *testing.T) {
	tier := largeStock3GiBFourMiB
	tier.timeout = 24 * time.Hour
	tier.requireQuotaAdmission = true
	runLargeOrdinaryStockLive(t, tier, "SBERDISK_LIVE_3_GIB_4_MIB_STOCK")
}

func TestLargeOrdinaryStock4GiBFourMiBRealProvider(t *testing.T) {
	tier := largeStock4GiBFourMiB
	tier.timeout = 24 * time.Hour
	tier.requireQuotaAdmission = true
	runLargeOrdinaryStockLive(t, tier, "SBERDISK_LIVE_4_GIB_4_MIB_STOCK")
}

// TestLargeOrdinaryStock4GiBRetainedColdReadOnly resumes only the read-only
// acceptance phase of a completed actor. It binds to the exact retained plan,
// final identity and queue/namespace digests; the SDK client itself rejects
// every mutation request.
func TestLargeOrdinaryStock4GiBRetainedColdReadOnly(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_4_GIB_RETAINED_COLD_RO") != "1" {
		t.Skip("explicit retained 4 GiB cold read-only acceptance")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(largeStock4GiBFourMiB.scopePattern).MatchString(root) || root != "/_go_sberdisk_rwtest_v151large_427b23417cd641d0" {
		t.Fatal("exact retained 4 GiB disposable scope required")
	}
	parent, token := stockLivePaths(t, "SBERDISK_LARGE_STOCK")
	base := filepath.Join(parent, "large-ordinary")
	state, queue, journal := filepath.Join(base, "state"), filepath.Join(base, "queue"), filepath.Join(base, "journal")
	planPath := os.Getenv("SBERDISK_LARGE_STOCK_RETAINED_PLAN")
	if planPath == "" {
		planPath = filepath.Join(base, "retained-plan.json")
	}
	rawPlan, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal("retained read-only plan unavailable", err)
	}
	planSHA := sha256.Sum256(rawPlan)
	if hex.EncodeToString(planSHA[:]) != "94271e5e4a65b6d7ba9c328a75381c22e42102e01839d19adfc8d7a0083f53ed" {
		t.Fatal("retained plan digest differs")
	}
	var plan completionGCPlan
	if err := completionRead(planPath, &plan); err != nil {
		t.Fatal("decode retained plan", err)
	}
	const expectedSHA = "8dc6df63d95e4a7b2970402b7592f7e3de5f899748efb5de87e0b3e2548f973b"
	const expectedBytes int64 = 4_294_967_259
	if plan.Backend != "sberdisk" || plan.Scope != root || filepath.Clean(plan.State) != filepath.Clean(state) || filepath.Clean(plan.Queue) != filepath.Clean(queue) ||
		plan.SourceObjects != 1491 || plan.SourceBytes != 6_253_707_264 || plan.FinalBytes != expectedBytes || plan.MutationAuthorized ||
		plan.PublicationProtocol != 1 || plan.PublicationPrefix != ordinaryPublicationPrefix || len(plan.Files) != 1 {
		t.Fatal("retained plan scope or final set differs")
	}
	file := plan.Files[0]
	if file.File != largeStockName || file.Final.Key != ordinaryPublicationPrefix+"/"+largeStockName || file.Final.Identity.ID != 1_535_182_494 ||
		file.Final.Identity.Size != expectedBytes || file.Final.SHA256 != expectedSHA || len(file.Sources) != plan.SourceObjects || !validPublicationPlan(plan) {
		t.Fatal("retained final identity differs")
	}
	var beforeTree nsDisk
	if err := completionRead(filepath.Join(state, "tree.json"), &beforeTree); err != nil {
		t.Fatal("read retained namespace", err)
	}
	treeDigest, err := reviewDigest(beforeTree)
	if err != nil || treeDigest != plan.NamespaceSHA256 {
		t.Fatal("retained namespace digest differs", err)
	}
	q, err := openCompletionQueueForReview(queue)
	if err != nil {
		t.Fatal("open retained queue for read-only review", err)
	}
	jobs, queueDigest, err := q.reviewJobs(context.Background())
	if err != nil || queueDigest != plan.QueueSHA256 {
		t.Fatal("retained queue digest differs", err)
	}
	job, err := q.readJob(plan.InfoHash)
	if err != nil || job.State != "complete" || len(job.Entries) != 1 || job.Entries[0].File != file.File || job.Entries[0].ID != file.ID ||
		job.Entries[0].Size != expectedBytes || job.Entries[0].SHA256 != expectedSHA || len(jobs) == 0 {
		t.Fatal("retained completed job differs", err)
	}
	if _, err := os.Stat(filepath.Join(base, "mnt")); err != nil {
		t.Fatal("original read-only mount directory unavailable", err)
	}
	if exec.Command("mountpoint", "-q", filepath.Join(base, "mnt")).Run() == nil {
		t.Fatal("retained mountpoint is already mounted")
	}
	for _, name := range []string{"fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatal("kernel FUSE prerequisite unavailable", name)
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Fatal("kernel FUSE device unavailable", err)
	}
	client, err := sdk.NewReadOnly(privateJSONCredentials{path: token})
	if err != nil {
		t.Fatal("create mutation-blocked SDK client", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	if err := client.ProfileReachable(ctx); err != nil {
		t.Fatal("verified TLS/auth preflight", err)
	}
	adapter, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, largeStock4GiBFourMiB.block, largeStock4GiBFourMiB.maxFile)
	if err != nil {
		t.Fatal("read-only publication adapter", err)
	}
	budget, err := chunkfs.NewTransferBudget(adapter, state, root, largeStock4GiBFourMiB.ledger, largeStock4GiBFourMiB.block, largeStock4GiBFourMiB.maxFile)
	if err != nil {
		t.Fatal("reopen cumulative transfer ledger", err)
	}
	defer budget.Close()
	beforeBudget := budget.Stats()
	if beforeBudget.ReservedBytes < 45_935_067_025 || beforeBudget.AttemptedOps < 9_481 || beforeBudget.MaximumBytes != largeStock4GiBFourMiB.ledger || beforeBudget.RemainingBytes <= 0 {
		t.Fatal("retained cumulative ledger differs")
	}
	mnt := filepath.Join(base, "mnt")
	mountDone := make(chan error, 1)
	go func() {
		mountDone <- runMultiMountLifecycleLayout(mnt, state, budget, largeStock4GiBFourMiB.block, largeStock4GiBFourMiB.stage,
			largeStock4GiBFourMiB.stage+largeStock4GiBFourMiB.block, largeStock4GiBFourMiB.maxFile, true, queue, nil, nil, queue,
			networkPolicy{MaxRequests: 4, BytesPerSecond: 8 << 20})
	}()
	stopped := false
	mountExited := false
	var mountErr error
	stop := func() {
		t.Helper()
		if stopped {
			return
		}
		stopped = true
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			if err := exec.Command("fusermount3", "-u", mnt).Run(); err != nil {
				t.Errorf("unmount retained cold reader: %v", err)
			}
		}
		if !mountExited {
			select {
			case mountErr = <-mountDone:
				mountExited = true
			case <-time.After(30 * time.Second):
				t.Errorf("read-only FUSE owner did not exit")
			}
		}
		if mountErr != nil {
			t.Errorf("read-only FUSE owner exit: %v", mountErr)
		}
	}
	defer stop()
	mountTimer := time.NewTimer(90 * time.Second)
	defer mountTimer.Stop()
	for exec.Command("mountpoint", "-q", mnt).Run() != nil {
		select {
		case err := <-mountDone:
			mountExited, mountErr = true, err
			t.Fatal("read-only FUSE owner stopped before mount", err)
		case <-mountTimer.C:
			t.Fatal("read-only FUSE mount not confirmed")
		case <-ctx.Done():
			t.Fatal("read-only FUSE mount deadline", ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	seed := largeStockSeed{size: expectedBytes}
	fd, err := os.Open(filepath.Join(mnt, largeStockName))
	if err != nil {
		t.Fatal("open retained final through cold FUSE", err)
	}
	for _, at := range []int64{0, expectedBytes/2 - 4096, expectedBytes - 32768} {
		var got, want [32768]byte
		_, seedErr := seed.ReadAt(want[:], at)
		if n, readErr := fd.ReadAt(got[:], at); readErr != nil || seedErr != nil || n != len(want) || got != want {
			_ = fd.Close()
			t.Fatal("retained cold range differs", at, readErr)
		}
	}
	if err := fd.Close(); err != nil {
		t.Fatal("close retained cold range reader", err)
	}
	n, gotSHA, readErr := readLargeColdFullSHA(t, ctx, filepath.Join(mnt, largeStockName), stop)
	if readErr != nil || n != expectedBytes || gotSHA != expectedSHA {
		t.Fatal("retained cold full SHA differs", n, gotSHA, readErr)
	}
	w, err := os.OpenFile(filepath.Join(mnt, largeStockName), os.O_WRONLY, 0)
	if w != nil {
		_ = w.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatal("retained cold mount did not enforce EROFS", err)
	}
	stop()
	if exec.Command("mountpoint", "-q", mnt).Run() == nil {
		t.Fatal("retained read-only mount remains active")
	}
	var afterTree nsDisk
	if err := completionRead(filepath.Join(state, "tree.json"), &afterTree); err != nil {
		t.Fatal("re-read retained namespace", err)
	}
	afterTreeDigest, err := reviewDigest(afterTree)
	if err != nil || afterTreeDigest != plan.NamespaceSHA256 {
		t.Fatal("read-only cold audit changed namespace", err)
	}
	_, afterQueueDigest, err := q.reviewJobs(context.Background())
	if err != nil || afterQueueDigest != plan.QueueSHA256 {
		t.Fatal("read-only cold audit changed completion queue", err)
	}
	afterBudget := budget.Stats()
	if afterBudget.ReservedBytes <= beforeBudget.ReservedBytes || afterBudget.AttemptedOps <= beforeBudget.AttemptedOps ||
		afterBudget.ReservedBytes > afterBudget.MaximumBytes || afterBudget.AttemptedOps > chunkfs.MaxLiveTransferOps {
		t.Fatal("read-only GET spend was not durably recorded within the original limits")
	}
	t.Logf("LARGE_ORDINARY_4_GIB_RETAINED_COLD_READ_ONLY_PASS bytes=%d final_id=%d sha256=%s ledger_bytes=%d ledger_ops=%d mutations=blocked", n, file.Final.Identity.ID, gotSHA, afterBudget.ReservedBytes, afterBudget.AttemptedOps)
}

// TestLargeOrdinaryStock4GiBGetOnlyScopePreflight proves the exact disposable
// root is absent and the account has enough room before the separately gated
// stock publication test can send its first mutation. The client itself blocks
// every non-GET request.
func TestLargeOrdinaryStock4GiBGetOnlyScopePreflight(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_4_GIB_SCOPE_PREFLIGHT") != "1" {
		t.Skip("explicit GET-only 4 GiB scope and quota preflight")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(largeStock4GiBFourMiB.scopePattern).MatchString(root) {
		t.Fatal("fresh disposable 4 GiB scope required")
	}
	parent, token := stockLivePaths(t, "SBERDISK_LARGE_STOCK")
	client, err := sdk.NewReadOnly(privateJSONCredentials{path: token})
	if err != nil {
		t.Fatal("read-only SDK client", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := client.ProfileReachable(ctx); err != nil {
		t.Fatal("verified TLS profile preflight", err)
	}
	if _, err := client.Find(ctx, root); !sdk.IsPathMissing(err) {
		t.Fatal("fresh test root must be absent", err)
	}
	journal := filepath.Join(parent, "4g-get-only-preflight-journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal("create private GET-only preflight journal", err)
	}
	defer os.Remove(journal)
	store, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, largeStock4GiBFourMiB.block, largeStock4GiBFourMiB.maxFile)
	if err != nil {
		t.Fatal("read-only quota adapter", err)
	}
	quota, err := store.ReadQuota(ctx)
	minimum := 4 * largeStock4GiBFourMiB.size
	if err != nil || !quota.Valid() || quota.AvailableBytes < minimum {
		t.Fatal("insufficient or invalid quota for planned 4 GiB tier", err)
	}
	t.Logf("LARGE_ORDINARY_4_GIB_GET_ONLY_PREFLIGHT_PASS scope_absent=true available_bytes=%d used_bytes=%d total_bytes=%d required_minimum_bytes=%d", quota.AvailableBytes, quota.UsedBytes, quota.TotalBytes, minimum)
}

func runLargeOrdinaryStockLive(t *testing.T, tier largeStockTier, env string) {
	t.Helper()
	if os.Getenv(env) != "1" {
		t.Skip("explicit fresh large ordinary test")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("real scoped writes require authorization")
	}
	runLargeOrdinaryStock(t, tier, true)
}

func runLargeOrdinaryStock(t *testing.T, tier largeStockTier, live bool) {
	t.Helper()
	runLargeOrdinaryStockActor(t, tier, live, nil)
}

func runLargeOrdinaryStockActor(t *testing.T, tier largeStockTier, live bool, retained *retainedStockPlan) {
	t.Helper()
	admittedAvailable := int64(0)
	if live && tier.requireQuotaAdmission {
		admittedAvailable = admittedQuotaFromEnv(t, "SBERDISK_LARGE_STOCK_EXPECT_AVAILABLE_BYTES")
		if admittedAvailable == 0 {
			t.Fatal("fresh admitted quota balance required")
		}
	}
	requireStagedPublication := retained == nil && os.Getenv("SBERDISK_LARGE_STOCK_STAGED") == "1"
	if requireStagedPublication {
		tier.stage = tier.directStage
	}
	for _, name := range []string{"transmission-cli", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(name); err != nil {
			if live {
				t.Fatal("live dependency unavailable", name)
			}
			t.Skip("kernel or stock client unavailable")
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		if live {
			t.Fatal("live FUSE unavailable")
		}
		t.Skip("kernel FUSE unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), tier.timeout)
	defer cancel()
	cli := currentCompletionCLI(t, live)
	base, root := "", ""
	token := stockDockerToken
	if live {
		root = os.Getenv("SBERDISK_LIVE_TEST_ROOT")
		if !regexp.MustCompile(tier.scopePattern).MatchString(root) {
			t.Fatal("fresh disposable scope required")
		}
		var parent string
		parent, token = stockLivePaths(t, "SBERDISK_LARGE_STOCK")
		base = filepath.Join(parent, "large-ordinary")
	} else {
		base = largeStockBase(t, "large-ordinary")
	}
	state, queue, journal, mnt := base+"/state", base+"/queue", base+"/journal", base+"/mnt"
	artifacts, work := base, base+"/stock"
	var meta completionTorrent
	var savedTorrent []byte
	if retained == nil {
		for _, dir := range []string{base, state, queue, journal, mnt, work} {
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal("one-use scope unavailable", err)
			}
		}
	}
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if retained != nil {
		meta, savedTorrent = retainedStockVerify(t, q, base, root, tier, retained)
		artifacts = filepath.Join(base, "retained-resume-02")
		work = filepath.Join(artifacts, "stock")
		for _, dir := range []string{artifacts, work} {
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal("retained continuation already consumed or unavailable", err)
			}
		}
		mntInfo, err := os.Lstat(mnt)
		if err != nil || !mntInfo.IsDir() || mntInfo.Mode()&os.ModeSymlink != 0 || exec.Command("mountpoint", "-q", mnt).Run() == nil {
			t.Fatal("retained mountpoint must be the saved, currently unmounted directory", err)
		}
		t.Log("RETAINED_STOCK_CHECKPOINT_PROOF_MATCH")
	}
	common := []string{
		"-multi", "-state=" + state, "-completion-queue=" + queue, "-mountpoint=" + mnt,
		fmt.Sprintf("-block-bytes=%d", tier.block), fmt.Sprintf("-stage-max-bytes=%d", tier.stage), fmt.Sprintf("-total-stage-max-bytes=%d", tier.stage+tier.block),
		"-network-max-requests=4", "-network-rate-mibps=8",
	}
	var adapter *chunkfs.SberDiskAdapter
	var beforeQuota chunkfs.QuotaSnapshot
	if live {
		if err := validateCloudDNS(ctx); err != nil {
			t.Fatal("validate public cloud DNS", err)
		}
		client, err := sdk.New(privateJSONCredentials{path: token})
		if err != nil {
			t.Fatal(err)
		}
		if err = client.ProfileReachable(ctx); err != nil {
			t.Fatal("verified TLS profile", err)
		}
		adapter, err = chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, tier.block, tier.maxFile)
		if err != nil {
			t.Fatal(err)
		}
		beforeQuota, err = adapter.ReadQuota(ctx)
		minimumQuota := max(512<<20, 4*tier.size)
		if err != nil || beforeQuota.AvailableBytes < minimumQuota {
			t.Fatal("read-only quota preflight")
		}
		if admittedAvailable != 0 {
			if err = recordInitialLifecycleQuota(filepath.Join(artifacts, "quota-before.json"), beforeQuota,
				minimumQuota, admittedAvailable); err != nil {
				t.Fatal(err)
			}
		}
		if retained == nil {
			writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = writer.CreateSandboxRoot(ctx); err != nil {
				t.Fatal("one-use root setup failed; retain state", err)
			}
		}
		common = append(common, "-backend=sberdisk", "-sdk-journal-dir="+journal, "-sandbox-root="+root, "-token-file="+token,
			"-max-live-file-bytes="+strconv.FormatInt(tier.maxFile, 10), "-max-live-transfer-bytes="+strconv.FormatInt(tier.ledger, 10))
	} else {
		common = append(common, "-backend=offline", "-offline-cloud="+base+"/cloud")
	}
	startOwner := func(name string, ro bool) (<-chan struct{}, func()) {
		args := append([]string{}, common...)
		if ro {
			args = append(args, "-read-only")
		} else if live {
			args = append(args, "-approve-live-writes")
		}
		return startLargeStockOwner(t, ctx, cli, mnt, artifacts+"/"+name+".log", args)
	}
	seed := largeStockSeed{size: tier.size}
	var seedReserved atomic.Int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/announce":
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
		case "/" + largeStockName:
			if retained != nil {
				w = retainedStockSeedWriter{w, &seedReserved}
			}
			http.ServeContent(w, r, largeStockName, time.Time{}, io.NewSectionReader(seed, 0, seed.size))
		default:
			http.NotFound(w, r)
		}
	})
	var server *httptest.Server
	if retained == nil {
		server = httptest.NewServer(handler)
	} else {
		server = startRetainedStockWebseed(t, savedTorrent, handler)
	}
	defer server.Close()
	raw, wantSHA := largeStockMetainfo(t, server.URL, largeStockName, seed)
	torrent := work + "/source.torrent"
	if retained == nil {
		ordinaryExclusiveBytes(t, torrent, raw)
	} else {
		if !bytes.Equal(raw, savedTorrent) {
			t.Fatal("original torrent does not match the exact restored webseed")
		}
		torrent = filepath.Join(base, "stock/source.torrent")
	}
	ownerDone, stop := startOwner("owner", false)
	defer stop()
	var stock *fairnessClient
	var entered, release string
	if retained == nil {
		stock, entered, release, meta = startRegisteredStock(t, ctx, work, torrent, mnt, q, cli, 0, 32)
	} else {
		stock, entered, release = launchRegisteredStock(t, ctx, work, torrent, filepath.Join(base, "stock/client"), mnt, q, cli, 0, true)
		t.Log("LARGE_ORDINARY_RETAINED_STOCK_RESUME_STARTED forced_disk_verify=true")
	}
	defer stock.stop(t)
	if len(meta.Files) != 1 || meta.Files[0].File != largeStockName || meta.Files[0].Size != seed.size {
		t.Fatal("original torrent metainfo differs")
	}
	var peakLocal int64
	sampleDisk := func() {
		peakLocal = max(peakLocal, largeStockAllocatedState(t, state))
		if peakLocal > 2*tier.stage {
			t.Fatalf("namespace state allocated %d bytes, exceeds %d", peakLocal, 2*tier.stage)
		}
	}
	wait := func(reason string) {
		if seedReserved.Load() > retainedStockSeedLimit {
			t.Fatal("retained Transmission exceeded the webseed allowance")
		}
		if failed, err := stockApplicationIOFailure(stock.log.Name()); err != nil || failed {
			t.Fatal("stock application write EIO or unavailable log during " + reason + "; preserve actor evidence")
		}
		select {
		case <-ownerDone:
			t.Fatal("same owner stopped during " + reason)
		case <-stock.done:
			t.Fatal("same stock client stopped during " + reason)
		case <-ctx.Done():
			t.Fatal("deadline during " + reason)
		case <-time.After(time.Second):
			sampleDisk()
		}
	}
	for {
		if _, err = os.Stat(entered); err == nil {
			break
		}
		wait("stock download")
	}
	sampleDisk()
	t.Log("LARGE_ORDINARY_STOCK_CALLBACK_ENTERED")
	readManifest := func() (int, int, map[string]string) {
		var snapshot struct {
			Version int
			Records []chunkfs.Record
			Blocks  map[string]chunkfs.BlockRef
			Retired []chunkfs.BlockRef
		}
		raw, err := largeStockManifestBytes(ctx, state)
		if err != nil {
			t.Fatal("read source manifest", err)
		}
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			t.Fatal("decode source manifest", err)
		}
		refs := make(map[string]string)
		for _, ref := range snapshot.Blocks {
			refs[ref.Key] = ref.SHA256
		}
		for _, ref := range snapshot.Retired {
			refs[ref.Key] = ref.SHA256
		}
		return snapshot.Version, len(snapshot.Records), refs
	}
	_, stagedAtHook, refsAtHook := readManifest()
	ordinaryExclusiveBytes(t, release, []byte("release"))
	for {
		var job completionJob
		err = q.locked(ctx, func() error { var e error; job, e = q.readJob(meta.InfoHash); return e })
		if err != nil || job.State == "blocked" {
			t.Fatal("automatic final blocked; keep all evidence", err)
		}
		if job.State == "complete" {
			if len(job.Entries) != 1 || job.Entries[0].Size != seed.size || job.Entries[0].SHA256 != wantSHA {
				t.Fatal("sealed completion differs from original seed")
			}
			break
		}
		wait("automatic ordinary publication")
	}
	stock.stop(t)
	stop()
	t.Log("LARGE_ORDINARY_AUTOMATIC_FINAL_COMPLETE")
	if raw, err := os.ReadFile(artifacts + "/owner.log"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, "CHUNKFS_NETWORK_ADMISSION_STATS") || strings.Contains(line, "CHUNKFS_READ_CACHE_STATS") || strings.Contains(line, "CHUNKFS_TRANSFER_BUDGET") {
				t.Log(line)
			}
		}
	}
	planPath := artifacts + "/retained-plan.json"
	args := append(append([]string{}, common...), "-action=plan-completion-gc", "-completion-infohash="+meta.InfoHash, "-gc-plan-output="+planPath)
	if tier.maxFile > chunkfs.LargePublicationThreshold {
		args = append(args, "-gc-extended-review")
	}
	t.Log("LARGE_ORDINARY_INDEPENDENT_REVIEW_BEGIN")
	_, err = runLargeStockReviewWithLog(ctx, cli, args, artifacts+"/retained-plan.log", func(elapsed time.Duration) {
		t.Logf("LARGE_ORDINARY_INDEPENDENT_REVIEW_RUNNING elapsed=%s", elapsed.Round(time.Second))
	})
	if err != nil {
		t.Fatal("independent GET-only final/source review failed; inspect retained-plan.log", err)
	}
	t.Log("LARGE_ORDINARY_INDEPENDENT_REVIEW_COMPLETE")
	var plan completionGCPlan
	if err = completionRead(planPath, &plan); err != nil || len(plan.Files) != 1 || plan.FinalBytes != seed.size || plan.Files[0].Final.SHA256 != wantSHA || plan.Files[0].Final.Key != "files/"+largeStockName || plan.PublicationProtocol != 1 ||
		plan.SourceBytes != int64(plan.SourceObjects)*tier.block || !validPublicationPlan(plan) || plan.MutationAuthorized {
		t.Fatal("independent GET proof differs", err)
	}
	version, remaining, refsAfter := readManifest()
	if remaining != 0 || len(refsAfter) != plan.SourceObjects || len(plan.Files[0].Sources) != len(refsAfter) {
		t.Fatal("publication left staging or changed the reviewed source set")
	}
	for _, source := range plan.Files[0].Sources {
		if refsAfter[source.Key] != source.SHA256 {
			t.Fatal("independent source proof does not match the retained manifest")
		}
	}
	if requireStagedPublication && stagedAtHook == 0 {
		t.Fatal("expected acknowledged staging at the stock completion callback")
	}
	if stagedAtHook != 0 && tier.block <= 4<<20 {
		if version != 4 || len(refsAtHook) != len(refsAfter) {
			t.Fatal("staged publication created an extra immutable block")
		}
		for key, sum := range refsAtHook {
			if refsAfter[key] != sum {
				t.Fatal("staged publication changed a retained block reference")
			}
		}
	} else if int64(plan.SourceObjects) < (seed.size+tier.block-1)/tier.block {
		t.Fatal("expected cloud sources covering the clean original")
	}
	if live {
		if plan.Files[0].Final.Identity.ID <= 0 {
			t.Fatal("final identity missing")
		}
		if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
			t.Fatal("SDK pending evidence", err)
		}
	}
	_, stop = startOwner("cold-ro", true)
	defer stop()
	fd, err := os.Open(mnt + "/" + largeStockName)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []int64{0, seed.size/2 - 4096, seed.size - 32768} {
		var got, want [32768]byte
		_, seedErr := seed.ReadAt(want[:], at)
		if n, e := fd.ReadAt(got[:], at); e != nil || seedErr != nil || n != len(want) || got != want {
			fd.Close()
			t.Fatal("cold kernel range differs", at, e)
		}
	}
	if err := fd.Close(); err != nil {
		t.Fatal("close cold kernel file", err)
	}
	if tier.coldFull {
		n, gotSHA, readErr := readLargeColdFullSHA(t, ctx, mnt+"/"+largeStockName, stop)
		if readErr != nil || n != seed.size || gotSHA != wantSHA {
			t.Fatal("cold kernel full SHA differs", n, readErr)
		}
	}
	w, err := os.OpenFile(mnt+"/"+largeStockName, os.O_WRONLY, 0)
	if w != nil {
		w.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatal("cold kernel write guard", err)
	}
	stop()
	sampleDisk()
	result := map[string]any{
		"real_provider": live, "stock": true, "size": seed.size, "source_objects": plan.SourceObjects,
		"source_bytes": plan.SourceBytes, "automatic_final": true, "independent_full_final_sha": true,
		"cold_ro_ranges": 3, "seed_disk_bytes": 0, "sampled_state_peak_allocated": peakLocal,
		"staged_records_at_hook": stagedAtHook, "final_manifest_version": version,
		"per_file_stage_ceiling_bytes": tier.stage, "total_stage_ceiling_bytes": tier.stage + tier.block,
		"memory_peak_bytes": stockCgroupMemoryPeak(), "metadata_sha256": wantSHA,
	}
	if tier.coldFull {
		result["cold_full_sha"] = true
		t.Logf("LARGE_ORDINARY_COLD_FULL bytes=%d sha256=%s erofs=true", seed.size, wantSHA)
	}
	if live {
		quota, err := adapter.ReadQuota(ctx)
		if err != nil {
			t.Fatal("read-only quota observation", err)
		}
		if admittedAvailable != 0 {
			if err = recordRetainedFinalQuota(filepath.Join(artifacts, "quota-after.json"), beforeQuota, quota,
				plan.FinalBytes+plan.SourceBytes); err != nil {
				t.Fatal(err)
			}
			result["quota_window_recorded"] = true
			result["quota_before_sha256"] = stockSHA256(t, filepath.Join(artifacts, "quota-before.json"), 4096)
			result["quota_after_sha256"] = stockSHA256(t, filepath.Join(artifacts, "quota-after.json"), 4096)
			result["retained_plan_sha256"] = stockSHA256(t, planPath, 4<<20)
		}
		ledger, err := os.ReadFile(state + "/transfer-budget.json")
		if err != nil {
			t.Fatal(err)
		}
		result["ledger"] = json.RawMessage(ledger)
		result["quota_used_delta"] = quota.UsedBytes - beforeQuota.UsedBytes
	}
	if retained != nil {
		if n := seedReserved.Load(); n <= 0 || n > retainedStockSeedLimit {
			t.Fatal("retained stock webseed accounting differs", n)
		}
		result["retained_stock"] = true
		result["carried_reserved_bytes"] = retained.ReservedBytes
		result["carried_attempted_ops"] = retained.AttemptedOps
		result["webseed_reserved_bytes"] = seedReserved.Load()
	}
	if err = completionCrashWrite(artifacts+"/result.json", result); err != nil {
		t.Fatal(err)
	}
	t.Logf("LARGE_ORDINARY_STOCK_FINAL_GET_AND_COLD_RANGES_PASS bytes=%d sources=%d staged_at_hook=%d manifest_version=%d peak_sampled_state=%d real=%t", seed.size, plan.SourceObjects, stagedAtHook, version, peakLocal, live)
}

func largeStockAllocatedState(t *testing.T, root string) int64 {
	t.Helper()
	var allocated int64
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			allocated += st.Blocks * 512
		}
		return nil
	})
	if err != nil {
		t.Fatal("sample allocated state bytes", err)
	}
	return allocated
}

func startLargeStockOwner(t *testing.T, ctx context.Context, cli, mnt, logPath string, args []string) (<-chan struct{}, func()) {
	_, done, stop := startLargeStockOwnerProcess(t, ctx, cli, mnt, logPath, args)
	return done, stop
}

func startLargeStockOwnerProcess(t *testing.T, ctx context.Context, cli, mnt, logPath string, args []string) (*exec.Cmd, <-chan struct{}, func()) {
	t.Helper()
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Stdout, cmd.Stderr = log, log
	if err = cmd.Start(); err != nil {
		log.Close()
		t.Fatal(err)
	}
	done := make(chan struct{})
	var ownerErr error
	go func() { ownerErr = errors.Join(cmd.Wait(), log.Close()); close(done) }()
	deadline := time.NewTimer(90 * time.Second)
	defer deadline.Stop()
	for exec.Command("mountpoint", "-q", mnt).Run() != nil {
		select {
		case <-done:
			t.Fatal("same owner stopped before mount", ownerErr)
		case <-deadline.C:
			t.Fatal("same owner mount unconfirmed")
		case <-time.After(100 * time.Millisecond):
		}
	}
	stopped := false
	return cmd, done, func() {
		t.Helper()
		if stopped {
			return
		}
		stopped = true
		if err := exec.Command("fusermount3", "-u", mnt).Run(); err != nil {
			t.Fatal("same owner unmount", err)
		}
		select {
		case <-done:
			if ownerErr != nil {
				t.Fatal("same owner exit", ownerErr)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("same owner terminal state unconfirmed")
		}
	}
}
