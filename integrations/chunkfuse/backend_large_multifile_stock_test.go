//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type largeStockMember struct {
	path []string
	seed largeStockSeed
}

func largeStockMultifileMetainfo(t *testing.T, server, name string, members []largeStockMember) ([]byte, []string) {
	t.Helper()
	const pieceBytes = 256 << 10
	readers := make([]io.Reader, 0, len(members))
	hashes := make([]hash.Hash, 0, len(members))
	var total int64
	for _, member := range members {
		h := sha256.New()
		hashes = append(hashes, h)
		readers = append(readers, io.TeeReader(io.NewSectionReader(member.seed, 0, member.seed.size), h))
		total += member.seed.size
	}
	content := io.MultiReader(readers...)
	var pieces bytes.Buffer
	for remaining := total; remaining > 0; {
		length := min(int64(pieceBytes), remaining)
		piece := sha1.New()
		if n, err := io.CopyN(piece, content, length); n != length || err != nil {
			t.Fatal("virtual cross-file piece", n, err)
		}
		pieces.Write(piece.Sum(nil))
		remaining -= length
	}
	sums := make([]string, len(hashes))
	for i, h := range hashes {
		sums[i] = hex.EncodeToString(h.Sum(nil))
	}
	announce, seedURL := server+"/announce", server+"/"
	var torrent bytes.Buffer
	fmt.Fprintf(&torrent, "d8:announce%d:%s4:infod5:filesl", len(announce), announce)
	for _, member := range members {
		fmt.Fprintf(&torrent, "d6:lengthi%de4:pathl", member.seed.size)
		for _, part := range member.path {
			fmt.Fprintf(&torrent, "%d:%s", len(part), part)
		}
		torrent.WriteString("ee")
	}
	fmt.Fprintf(&torrent, "e4:name%d:%s12:piece lengthi%de6:pieces%d:", len(name), name, pieceBytes, pieces.Len())
	torrent.Write(pieces.Bytes())
	fmt.Fprintf(&torrent, "7:privatei1ee8:url-listl%d:%see", len(seedURL), seedURL)
	return torrent.Bytes(), sums
}

func TestLargeOrdinaryMultifileStockKernelOffline(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_LARGE_MULTIFILE_STOCK") != "1" {
		t.Skip("explicit stock multifile disk profile")
	}
	runLargeOrdinaryMultifileStock(t, false)
}

func TestLargeOrdinaryMultifileStockRealProvider(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_LARGE_MULTIFILE_STOCK") != "1" {
		t.Skip("explicit fresh large multifile provider profile")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("real scoped writes require authorization")
	}
	runLargeOrdinaryMultifileStock(t, true)
}

func runLargeOrdinaryMultifileStock(t *testing.T, live bool) {
	t.Helper()
	for _, binary := range []string{"transmission-cli", "fusermount3", "mountpoint"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Fatal("requested stock profile dependency", binary, err)
		}
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Fatal("requested stock profile needs kernel FUSE", err)
	}
	const (
		name    = "large-bundle"
		maxFile = 256 << 20
		block   = 2 << 20
		stage   = 96 << 20
		ledger  = 12_000_000_000
	)
	members := []largeStockMember{
		{[]string{"alpha.bin"}, largeStockSeed{size: (160 << 20) - 37}},
		{[]string{"nested", "beta.bin"}, largeStockSeed{size: (224 << 20) + 53, salt: 29}},
	}
	paths := make([]string, len(members))
	webFiles := make(map[string]largeStockSeed)
	for i, member := range members {
		paths[i] = name + "/" + strings.Join(member.path, "/")
		webFiles["/"+paths[i]] = member.seed
	}
	unexpectedRoute := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/announce":
			_, _ = io.WriteString(w, "d8:intervali2e5:peers0:e")
			return
		case "/scrape":
			http.NotFound(w, r)
			return
		}
		seed, ok := webFiles[r.URL.Path]
		if !ok {
			select {
			case unexpectedRoute <- r.URL.Path:
			default:
			}
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, filepath.Base(r.URL.Path), time.Time{}, io.NewSectionReader(seed, 0, seed.size))
	}))
	defer server.Close()
	timeout := 50 * time.Minute
	var base, root string
	if live {
		root = os.Getenv("SBERDISK_LIVE_TEST_ROOT")
		if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v148multifile_[a-f0-9]{16}$`).MatchString(root) {
			t.Fatal("fresh disposable multifile scope required")
		}
		timeout = 4 * time.Hour
		base = "/data/large-multifile"
	} else {
		base = largeStockBase(t, "large-multifile")
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	cli := currentCompletionCLI(t, live)
	state, queue, mount, work := base+"/state", base+"/queue", base+"/mnt", base+"/stock"
	journal := base + "/journal"
	for _, dir := range []string{base, state, queue, mount, work, journal} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal("private profile directory", err)
		}
	}
	flags := []string{
		"-multi", "-state=" + state, "-completion-queue=" + queue, "-mountpoint=" + mount,
		fmt.Sprintf("-block-bytes=%d", block), fmt.Sprintf("-stage-max-bytes=%d", stage),
		fmt.Sprintf("-total-stage-max-bytes=%d", stage*len(members)),
		"-network-max-requests=4", "-network-rate-mibps=8",
	}
	var adapter *chunkfs.SberDiskAdapter
	var beforeQuota chunkfs.QuotaSnapshot
	if live {
		if err := validateCloudDNS(ctx); err != nil {
			t.Fatal("validate public cloud DNS", err)
		}
		const token = "/run/sberdisk/token.json"
		client, err := sdk.New(privateJSONCredentials{path: token})
		if err != nil {
			t.Fatal(err)
		}
		if err = client.ProfileReachable(ctx); err != nil {
			t.Fatal("verified TLS profile", err)
		}
		adapter, err = chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, block, maxFile)
		if err != nil {
			t.Fatal(err)
		}
		beforeQuota, err = adapter.ReadQuota(ctx)
		if err != nil || beforeQuota.AvailableBytes < 4*(members[0].seed.size+members[1].seed.size) {
			t.Fatal("read-only quota preflight")
		}
		writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = writer.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("one-use multifile root setup failed; retain state", err)
		}
		flags = append(flags, "-backend=sberdisk", "-sdk-journal-dir="+journal, "-sandbox-root="+root, "-token-file="+token,
			fmt.Sprintf("-max-live-file-bytes=%d", maxFile), fmt.Sprintf("-max-live-transfer-bytes=%d", int64(ledger)))
	} else {
		flags = append(flags, "-backend=offline", "-offline-cloud="+base+"/cloud")
	}
	raw, sums := largeStockMultifileMetainfo(t, server.URL, name, members)
	torrent := work + "/source.torrent"
	ordinaryExclusiveBytes(t, torrent, raw)
	ownerFlags := append([]string{}, flags...)
	if live {
		ownerFlags = append(ownerFlags, "-approve-live-writes")
	}
	ownerDone, stop := startLargeStockOwner(t, ctx, cli, mount, base+"/owner.log", ownerFlags)
	defer stop()
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal("open completion queue", err)
	}
	stock, entered, release, meta := startRegisteredStock(t, ctx, work, torrent, mount, q, cli, 0, 32)
	defer stock.stop(t)
	if len(meta.Files) != len(members) || members[0].seed.size%meta.PieceLength == 0 {
		t.Fatal("expected one piece crossing both files")
	}
	for i, file := range meta.Files {
		if file.File != paths[i] || file.Size != members[i].seed.size {
			t.Fatal("torrent route or size differs")
		}
	}
	var peak int64
	wait := func() {
		select {
		case path := <-unexpectedRoute:
			t.Fatal("stock client requested unexpected virtual file", path)
		case <-ownerDone:
			t.Fatal("owner stopped during multifile profile")
		case <-stock.done:
			t.Fatal("stock client stopped during multifile profile")
		case <-ctx.Done():
			t.Fatal("multifile profile deadline")
		case <-time.After(time.Second):
			peak = max(peak, largeStockAllocatedState(t, state))
			if peak > 204<<20 {
				t.Fatal("multifile namespace exceeded staging and metadata allowance", peak)
			}
		}
	}
	for {
		if _, err := os.Stat(entered); err == nil {
			break
		}
		wait()
	}
	t.Log("LARGE_MULTIFILE_STOCK_CALLBACK_ENTERED")
	ordinaryExclusiveBytes(t, release, []byte("release"))
	for {
		status, err := q.jobStatus(ctx, meta.InfoHash)
		if err != nil || status.State == "blocked" {
			t.Fatal("multifile completion blocked", err)
		}
		if status.State == "complete" {
			if status.SealedFiles != len(members) {
				t.Fatal("original completion seal count differs")
			}
			break
		}
		wait()
	}
	stock.stop(t)
	stop()
	t.Log("LARGE_MULTIFILE_STOCK_AUTOMATIC_FINALS")
	planPath := base + "/review.json"
	planFlags := append(append([]string{}, flags...), "-action=plan-completion-gc", "-completion-infohash="+meta.InfoHash, "-gc-plan-output="+planPath)
	log, err := exec.CommandContext(ctx, cli, planFlags...).CombinedOutput()
	ordinaryExclusiveBytes(t, base+"/review.log", log)
	if err != nil {
		t.Fatal("independent whole final and source read", err)
	}
	var plan completionGCPlan
	if err := completionRead(planPath, &plan); err != nil || !validPublicationPlan(plan) || len(plan.Files) != len(members) ||
		plan.MutationAuthorized || plan.SourceObjects == 0 {
		t.Fatal("independent proof differs", err)
	}
	providerIDs := make(map[int64]struct{}, len(members))
	for i, file := range plan.Files {
		if file.File != paths[i] || file.Final.Key != "files/"+paths[i] || file.Final.SHA256 != sums[i] ||
			file.Final.Identity.Size != members[i].seed.size || len(file.Sources) == 0 {
			t.Fatal("independent original file proof differs", i)
		}
		if live {
			if _, duplicate := providerIDs[file.Final.Identity.ID]; duplicate || file.Final.Identity.ID <= 0 {
				t.Fatal("distinct final provider identity required", i)
			}
			providerIDs[file.Final.Identity.ID] = struct{}{}
		}
	}
	if live {
		if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
			t.Fatal("SDK pending evidence", err)
		}
	}
	_, coldStop := startLargeStockOwner(t, ctx, cli, mount, base+"/cold.log", append(flags, "-read-only"))
	defer coldStop()
	for i, member := range members {
		target := mount + "/" + paths[i]
		file, err := os.Open(target)
		if err != nil {
			t.Fatal("cold file unavailable", err)
		}
		for _, offset := range []int64{0, member.seed.size / 2, member.seed.size - 32768} {
			var got, want [32768]byte
			n, readErr := file.ReadAt(got[:], offset)
			_, seedErr := member.seed.ReadAt(want[:], offset)
			if n != len(want) || readErr != nil || seedErr != nil || got != want {
				file.Close()
				t.Fatal("cold file bytes differ", i, offset, readErr)
			}
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		writer, err := os.OpenFile(target, os.O_WRONLY, 0)
		if writer != nil {
			writer.Close()
		}
		if !errors.Is(err, syscall.EROFS) {
			t.Fatal("cold file accepted writes", err)
		}
	}
	coldStop()
	if live {
		quota, err := adapter.ReadQuota(ctx)
		if err != nil {
			t.Fatal("read-only quota observation", err)
		}
		t.Logf("LARGE_MULTIFILE_STOCK_QUOTA_USED_DELTA bytes=%d", quota.UsedBytes-beforeQuota.UsedBytes)
	}
	t.Logf("LARGE_MULTIFILE_STOCK_FULL_SHA_AND_COLD_PASS bytes=%d sources=%d peak_sampled_state=%d",
		plan.FinalBytes, plan.SourceObjects, peak)
}
