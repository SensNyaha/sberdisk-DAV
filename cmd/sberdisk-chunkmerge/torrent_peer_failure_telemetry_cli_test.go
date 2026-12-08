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

func TestV85InterruptedLocalPeerCLIReportsTrafficAndExitsNonzero(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "peer-v85")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	for _, kind := range []string{"single", "multi"} {
		for _, mode := range []string{"session", "batch"} {
			t.Run(kind+"-"+mode, func(t *testing.T) {
				dir := t.TempDir()
				body := bytes.Repeat([]byte("Z"), 16<<10)
				multi := kind == "multi"
				torrent, _ := v66TorrentMetadata(t, dir, body, multi)
				stage := filepath.Join(dir, "stage")
				root := filepath.Join(dir, "private")
				if err := os.Mkdir(stage, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(root, 0700); err != nil {
					t.Fatal(err)
				}
				digest := sha256.Sum256(body)
				sparse := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
					BlockBytes: 16 << 10, SHA256: hex.EncodeToString(digest[:])}
				if err := merge.InitializeSparseStage(stage, sparse, merge.DefaultStageLimit); err != nil {
					t.Fatal(err)
				}
				if mode == "session" {
					if multi {
						m, err := merge.ReadTorrentV1MultiFile(torrent)
						if err != nil {
							t.Fatal(err)
						}
						if err := merge.InitializeTorrentV1MultiSubslot(context.Background(), m, 0, stage, root, 0, 4096); err != nil {
							t.Fatal(err)
						}
					} else {
						m, err := merge.ReadTorrentV1SingleFile(torrent)
						if err != nil {
							t.Fatal(err)
						}
						if err := merge.InitializeTorrentV1SingleSubslot(context.Background(), m, 0, stage, root, 0, 4096); err != nil {
							t.Fatal(err)
						}
					}
				}
				listen, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer listen.Close()
				infohash := ""
				if multi {
					m, e := merge.ReadTorrentV1MultiFile(torrent)
					if e != nil {
						t.Fatal(e)
					}
					infohash = m.InfoHash
				} else {
					m, e := merge.ReadTorrentV1SingleFile(torrent)
					if e != nil {
						t.Fatal(e)
					}
					infohash = m.InfoHash
				}
				done := make(chan error, 1)
				go func() {
					conn, e := listen.Accept()
					if e != nil {
						done <- e
						return
					}
					// This peer intentionally stops after one valid 4096-byte
					// response, while the client expects additional fragments.
					done <- serveV74OneFragment(conn, infohash, body)
				}()
				op := "torrent-peer-run"
				if mode == "batch" {
					op = "torrent-peer-batch"
				}
				if multi {
					op = strings.Replace(op, "torrent-", "torrent-multi-", 1)
				}
				args := []string{"-mode", op, "-torrent-file", torrent,
					"-torrent-piece-index", "0", "-stage-dir", stage,
					"-peer-request-bytes", "4096", "-peer-address", listen.Addr().String(),
					"-peer-allow-ip", "127.0.0.1", "-approve-peer-network"}
				if mode == "batch" {
					args = append(args, "-peer-batch-root", root, "-peer-batch-bytes", "8192")
				} else {
					args = append(args, "-subslot-dir", root, "-block-index", "0", "-peer-request-limit", "2")
				}
				out, err := exec.Command(bin, args...).CombinedOutput()
				if err == nil {
					t.Fatalf("interrupted session should exit nonzero: %s", out)
				}
				result := string(out)
				if !strings.Contains(result, "status=failed") ||
					!strings.Contains(result, "wire_rx_bytes=4188") ||
					!strings.Contains(result, "wire_tx_bytes=") {
					t.Fatalf("missing failure traffic report: %v %s", err, out)
				}
				if mode == "session" {
					if !strings.Contains(result, "bytes=4096") || !strings.Contains(result, "requests=1") {
						t.Fatalf("partial single session data absent: %s", out)
					}
				} else if !strings.Contains(result, "network_bytes=4096") ||
					!strings.Contains(result, "slots_remaining=unknown") {
					t.Fatalf("partial batch report misrepresented stage: %s", out)
				}
				if e := <-done; e != nil {
					t.Fatal(e)
				}
			})
		}
	}
}
