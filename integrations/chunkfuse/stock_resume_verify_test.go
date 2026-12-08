//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
	"github.com/hanwen/go-fuse/v2/fs"
)

// The original resume claims two pieces received and every piece checked.
// One claimed piece is wrong on disk, while its saved mtime still matches.
// Stock --verify must repair it before the ordinary completion callback.
func TestStockForcedVerifyRepairsStaleReceivedClaimsBeforeCallback(t *testing.T) {
	for _, tc := range []struct{ verify, clear bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		t.Run(fmt.Sprintf("verify=%t/clear=%t", tc.verify, tc.clear), func(t *testing.T) { stockVerifyStaleClaimsScenario(t, tc.verify, tc.clear, false) })
	}
}

func TestStockClearedResumeRepairsMissingPieceOnKernelFUSE(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	stockVerifyStaleClaimsScenario(t, true, true, true)
}

func stockVerifyStaleClaimsScenario(t *testing.T, verify, clear, kernel bool) {
	for _, bin := range []string{"transmission-cli", "transmission-create"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("stock Transmission required")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	base := t.TempDir()
	seed, data, work, cfg := filepath.Join(base, "seed"), filepath.Join(base, "data"), filepath.Join(base, "work"), filepath.Join(base, "client")
	for _, dir := range []string{seed, data, work, cfg, filepath.Join(cfg, "resume"), filepath.Join(cfg, "torrents")} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	const name = "resume-fixture.bin"
	piece := 16 << 10
	state := filepath.Join(base, "state")
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	var stopMount func()
	if kernel {
		piece = 256 << 10
		const block = 4 << 20
		n, err := openNamespaceWithConfig(state, store, block, block, block, 0)
		if err != nil {
			t.Fatal(err)
		}
		server, err := fs.Mount(data, &treeDir{ns: n, id: nsRoot}, &fs.Options{})
		if err != nil {
			n.close()
			t.Fatal(err)
		}
		stopMount = func() {
			if err := server.Unmount(); err != nil {
				t.Error(err)
			}
			server.Wait()
			n.close()
		}
		defer func() {
			if stopMount != nil {
				stopMount()
			}
		}()
	}
	want := make([]byte, 4*piece)
	if _, err := (largeStockSeed{size: int64(len(want))}).ReadAt(want, 0); err != nil {
		t.Fatal(err)
	}
	ordinaryExclusiveBytes(t, filepath.Join(seed, name), want)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/announce" {
			fmt.Fprint(w, "d8:intervali2e5:peers0:e")
			return
		}
		http.FileServer(http.Dir(seed)).ServeHTTP(w, r)
	}))
	defer web.Close()
	torrent := filepath.Join(work, "source.torrent")
	if out, err := exec.CommandContext(ctx, "transmission-create", "-p", "-s", fmt.Sprint(piece>>10), "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(seed, name)).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	raw, err := os.ReadFile(torrent)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := parseCompletionTorrent(raw)
	if err != nil || meta.PieceLength != int64(piece) || len(meta.Hashes) != 4 {
		t.Fatal("original torrent differs", err)
	}
	actual := make([]byte, len(want))
	copy(actual[:2*piece], want[:2*piece])
	actual[17] ^= 1
	file := filepath.Join(data, name)
	mtime := time.Unix(1700000000, 0)
	if kernel {
		// Model an entire missing 256 KiB piece, not an altered byte.
		// The zero range is a real sparse hole in ChunkFS.
		fd, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			t.Fatal(err)
		}
		n, err := fd.WriteAt(want[piece:2*piece], int64(piece))
		if err != nil || n != piece {
			fd.Close()
			t.Fatal(n, err)
		}
		if err := errors.Join(fd.Truncate(int64(len(want))), fd.Sync(), fd.Close()); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		mtime = info.ModTime()
		initial, err := os.ReadFile(file)
		expected := make([]byte, len(want))
		copy(expected[piece:2*piece], want[piece:2*piece])
		if err != nil || !bytes.Equal(initial, expected) {
			t.Fatal("initial sparse FUSE bytes differ", err)
		}
		pieceMeta, err := chunkmerge.ParseTorrentV1SingleFile(raw)
		if err != nil {
			t.Fatal(err)
		}
		before, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		audit, auditErr := chunkmerge.AuditTorrentV1Stream(ctx, pieceMeta, before)
		if err := errors.Join(auditErr, before.Close()); err != nil {
			t.Fatal(err)
		}
		if audit.VerifiedPieces != 1 || audit.VerifiedBytes != int64(piece) || len(audit.Verified) != 4 ||
			audit.Verified[0] || !audit.Verified[1] || audit.Verified[2] || audit.Verified[3] {
			t.Fatal("sparse kernel piece audit differs", audit)
		}
		t.Log("KERNEL_SPARSE_PIECE_AUDIT_PASS verified=1 missing=3")
	} else {
		ordinaryExclusiveBytes(t, file, actual)
		if err := os.Chtimes(file, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	// Canonical Transmission 4.x resume: the first two pieces are
	// claimed received, with every piece marked checked.
	bitmap := []byte{0xc0}
	if kernel {
		bitmap = []byte{0xff, 0xff, 0xff, 0xff}
	}
	resume := fmt.Appendf(nil, "d11:destination%d:%s4:name%d:%s8:progressd6:blocks%d:", len(data), data, len(name), name, len(bitmap))
	resume = append(resume, bitmap...)
	resume = fmt.Appendf(resume, "6:mtimesli%dee6:pieces3:allee", mtime.Unix())
	claims, err := chunkmerge.ParseTransmission4ResumeBlocks(resume, int64(len(want)))
	if err != nil {
		t.Fatal(err)
	}
	for i, have := range claims {
		if have != (int64(i)*chunkmerge.TransmissionResumeBlockBytes < int64(2*piece)) {
			t.Fatal("fixture received claims differ")
		}
	}
	if clear {
		cleared, err := chunkmerge.ClearTransmission4ResumeProgress(resume, int64(len(want)))
		if err != nil {
			t.Fatal("invalidate retained claims", err)
		}
		resume = cleared
	}
	ordinaryExclusiveBytes(t, filepath.Join(cfg, "resume", meta.InfoHash+".resume"), resume)
	ordinaryExclusiveBytes(t, filepath.Join(cfg, "torrents", meta.InfoHash+".torrent"), raw)
	ordinaryExclusiveBytes(t, filepath.Join(cfg, "settings.json"), []byte(`{"dht-enabled":false,"pex-enabled":false,"lpd-enabled":false,"port-forwarding-enabled":false,"cache-size-mb":0}`))
	q := &completionQueue{dir: work}
	stock, entered, _ := launchRegisteredStock(t, ctx, work, torrent, cfg, data, q, filepath.Join(base, "must-not-enqueue"), 19, verify)
	defer stock.stop(t)
	for {
		if _, err := os.Stat(entered); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("forced stock recheck did not reach completion")
		case <-stock.done:
			t.Fatal("stock exited before verified callback")
		case <-time.After(50 * time.Millisecond):
		}
	}
	got, err := os.ReadFile(file)
	if err != nil || bytes.Equal(got, want) != (verify || clear) {
		t.Fatal("stock completion trusted corrupt received bytes", err)
	}
	if n, err := os.Stat(file); err != nil || n.Size() != int64(len(want)) {
		t.Fatal("stock final size changed", err)
	}
	if kernel {
		stock.stop(t)
		stopMount()
		stopMount = nil
		const block = 4 << 20
		n, err := openNamespaceWithConfig(state, store, block, block, block, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer n.close()
		entry, ok := n.child(nsRoot, name)
		if !ok {
			t.Fatal("cold file missing")
		}
		cold := make([]byte, len(want))
		nr, err := n.volume(entry.ID).ReadAt(t.Context(), cold, 0)
		if err != nil || nr != len(want) || !bytes.Equal(cold, want) {
			t.Fatal("cold content differs", nr, err)
		}
		pieceMeta, err := chunkmerge.ParseTorrentV1SingleFile(raw)
		if err != nil {
			t.Fatal(err)
		}
		audit, err := chunkmerge.AuditTorrentV1Stream(ctx, pieceMeta, bytes.NewReader(cold))
		if err != nil || audit.VerifiedPieces != 4 || audit.VerifiedBytes != int64(len(want)) {
			t.Fatal("cold piece audit differs", audit, err)
		}
		t.Log("KERNEL_SPARSE_RESUME_COLD_PASS piece_bytes=262144 verified=4 missing=0")
	}
	t.Logf("STOCK_STALE_RESUME_CONTROL_PASS forced_verify=%t cleared=%t repaired=%t callback_held=true provider_requests=0", verify, clear, bytes.Equal(got, want))
}
