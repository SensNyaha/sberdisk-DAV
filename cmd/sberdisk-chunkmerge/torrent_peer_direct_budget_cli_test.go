package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

func TestV87CLIDirectBudgetPartialSuccess(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "chunkmerge-v87")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("CLI build failed: %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		label := "single"
		if multi {
			label = "multi"
		}
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			body := bytes.Repeat([]byte("Q"), 16<<10)
			torrent, _ := v66TorrentMetadata(t, dir, body, multi)
			stage := filepath.Join(dir, "stage")
			spool := filepath.Join(dir, "spool")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(spool, 0700); err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(body)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
				SHA256: hex.EncodeToString(digest[:]), BlockBytes: 16 << 10}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			infohash := ""
			if multi {
				m, e := merge.ReadTorrentV1MultiFile(torrent)
				if e != nil {
					t.Fatal(e)
				}
				infohash = m.InfoHash
				if e := merge.InitializeTorrentV1MultiSubslot(context.Background(), m, 0, stage, spool, 0, 4096); e != nil {
					t.Fatal(e)
				}
			} else {
				m, e := merge.ReadTorrentV1SingleFile(torrent)
				if e != nil {
					t.Fatal(e)
				}
				infohash = m.InfoHash
				if e := merge.InitializeTorrentV1SingleSubslot(context.Background(), m, 0, stage, spool, 0, 4096); e != nil {
					t.Fatal(e)
				}
			}
			peer, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer peer.Close()
			done := make(chan error, 1)
			go func() {
				conn, e := peer.Accept()
				if e != nil {
					done <- e
					return
				}
				done <- serveV74OneFragment(conn, infohash, body)
			}()
			mode := "torrent-peer-run"
			if multi {
				mode = "torrent-multi-peer-run"
			}
			out, err := exec.Command(bin, "-mode", mode, "-torrent-file", torrent,
				"-torrent-piece-index", "0", "-stage-dir", stage, "-subslot-dir", spool,
				"-block-index", "0", "-peer-request-bytes", "4096",
				"-peer-request-limit", "4", "-peer-wire-rx-limit", "4188",
				"-peer-wire-tx-limit", "90", "-peer-address", peer.Addr().String(),
				"-peer-allow-ip", "127.0.0.1", "-approve-peer-network").CombinedOutput()
			if err != nil || !strings.Contains(string(out), "status=success") ||
				!strings.Contains(string(out), "requests=1") ||
				!strings.Contains(string(out), "bytes=4096") ||
				!strings.Contains(string(out), "remaining=3") ||
				!strings.Contains(string(out), "wire_rx_bytes=4188") ||
				!strings.Contains(string(out), "wire_tx_bytes=90") {
				t.Fatalf("CLI direct partial success missing: %v %s", err, out)
			}
			if e := <-done; e != nil {
				t.Fatal(e)
			}
		})
	}
}
