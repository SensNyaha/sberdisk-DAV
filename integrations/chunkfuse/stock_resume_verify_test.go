//go:build linux

package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The original resume claims two pieces received and every piece checked.
// One claimed piece is wrong on disk, while its saved mtime still matches.
// Stock --verify must repair it before the ordinary completion callback.
func TestStockForcedVerifyRepairsStaleReceivedClaimsBeforeCallback(t *testing.T) {
	for _, verify := range []bool{false, true} {
		t.Run(fmt.Sprintf("verify=%t", verify), func(t *testing.T) { stockVerifyStaleClaimsScenario(t, verify) })
	}
}

func stockVerifyStaleClaimsScenario(t *testing.T, verify bool) {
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
	const piece = 16 << 10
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
	if out, err := exec.CommandContext(ctx, "transmission-create", "-p", "-s", "16", "-t", web.URL+"/announce", "-w", web.URL+"/", "-o", torrent, filepath.Join(seed, name)).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	raw, err := os.ReadFile(torrent)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := parseCompletionTorrent(raw)
	if err != nil || meta.PieceLength != piece || len(meta.Hashes) != 4 {
		t.Fatal("original torrent differs", err)
	}
	actual := make([]byte, len(want))
	copy(actual[:2*piece], want[:2*piece])
	actual[17] ^= 1
	file := filepath.Join(data, name)
	ordinaryExclusiveBytes(t, file, actual)
	mtime := time.Unix(1700000000, 0)
	if err := os.Chtimes(file, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	// Canonical Transmission 4.x resume: checked=all, received=1100.
	resume := fmt.Appendf(nil, "d11:destination%d:%s4:name%d:%s8:progressd6:blocks1:", len(data), data, len(name), name)
	resume = append(resume, 0xc0)
	resume = fmt.Appendf(resume, "6:mtimesli%dee6:pieces3:allee", mtime.Unix())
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
	if err != nil || bytes.Equal(got, want) != verify {
		t.Fatal("stock completion trusted corrupt received bytes", err)
	}
	if n, err := os.Stat(file); err != nil || n.Size() != int64(len(want)) {
		t.Fatal("stock final size changed", err)
	}
	t.Logf("STOCK_STALE_RESUME_CONTROL_PASS forced_verify=%t repaired=%t callback_held=true provider_requests=0", verify, bytes.Equal(got, want))
}
