package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

func TestV69CLIPeerWireRequestBatchLimits(t *testing.T) {
	home := t.TempDir()
	binary := filepath.Join(home, "chunkmerge-cli")
	b := exec.Command("go", "build", "-o", binary, ".")
	if out, err := b.CombinedOutput(); err != nil {
		t.Fatalf("build CLI %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		label := "single"
		if multi {
			label = "multi"
		}
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			payload := bytes.Repeat([]byte("P"), 16<<10)
			torrent, _ := v66TorrentMetadata(t, dir, payload, multi)
			stage := filepath.Join(dir, "stage")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			sha := sha256.Sum256(payload)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
				BlockBytes: 4096, SHA256: hex.EncodeToString(sha[:])}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			mode := "torrent-peer-plan"
			if multi {
				mode = "torrent-multi-peer-plan"
			}
			call := func() (string, error) {
				cmd := exec.Command(binary, "-mode", mode,
					"-torrent-file", torrent, "-stage-dir", stage,
					"-torrent-piece-index", "0", "-peer-request-bytes", "1024",
					"-peer-request-limit", "2")
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			out, err := call()
			if err != nil || !strings.Contains(out, "pending_requests=16") ||
				!strings.Contains(out, "returned_requests=2") ||
				!strings.Contains(out, "truncated=true") ||
				strings.Count(out, "PEER_REQUEST seq=") != 2 ||
				!strings.Contains(out, "wire_hex=0000000d06") {
				t.Fatalf("bad bounded CLI response: %v %s", err, out)
			}
			for _, slot := range []int{2, 0, 3, 1} {
				var err error
				if multi {
					m, e := merge.ReadTorrentV1MultiFile(torrent)
					if e != nil {
						t.Fatal(e)
					}
					_, err = merge.PutTorrentV1MultiPieceBlock(context.Background(), m, 0, stage, slot,
						payload[slot*4096:(slot+1)*4096])
				} else {
					m, e := merge.ReadTorrentV1SingleFile(torrent)
					if e != nil {
						t.Fatal(e)
					}
					_, err = merge.PutTorrentV1SinglePieceBlock(context.Background(), m, 0, stage, slot,
						payload[slot*4096:(slot+1)*4096])
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			out, err = call()
			if err != nil || !strings.Contains(out, "pending_requests=0") ||
				!strings.Contains(out, "ready=true") ||
				strings.Contains(out, "PEER_REQUEST seq=") {
				t.Fatalf("finished piece was scheduled again: %v %s", err, out)
			}
		})
	}
}
