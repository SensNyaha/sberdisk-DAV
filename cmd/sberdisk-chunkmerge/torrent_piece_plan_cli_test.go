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

func TestV68CLIPlanShowsMissingAndVerifiedPieces(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "chunkmerge")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		label := "single"
		if multi {
			label = "multi"
		}
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			body := bytes.Repeat([]byte("P"), 16<<10)
			torrentFile, _ := v66TorrentMetadata(t, dir, body, multi)
			stage := filepath.Join(dir, "stage")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(body)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: int64(len(body)),
				SHA256: hex.EncodeToString(sum[:]), BlockBytes: 4096}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			mode := "torrent-piece-plan"
			if multi {
				mode = "torrent-multi-piece-plan"
			}
			call := func() (string, error) {
				cmd := exec.Command(bin, "-mode", mode,
					"-torrent-file", torrentFile, "-torrent-piece-index", "0",
					"-stage-dir", stage)
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			out, err := call()
			if err != nil || !strings.Contains(out, "next=0 ready=false") ||
				!strings.Contains(out, "missing_count=4") {
				t.Fatalf("empty plan failed: %v %s", err, out)
			}
			for _, i := range []int{2, 0, 1, 3} {
				var err error
				if multi {
					meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
					if e != nil {
						t.Fatal(e)
					}
					_, err = merge.PutTorrentV1MultiPieceBlock(context.Background(), meta, 0, stage, i, body[i*4096:(i+1)*4096])
				} else {
					meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
					if e != nil {
						t.Fatal(e)
					}
					_, err = merge.PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, i, body[i*4096:(i+1)*4096])
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			out, err = call()
			if err != nil || !strings.Contains(out, "next=-1 ready=true") ||
				!strings.Contains(out, "missing_count=0") {
				t.Fatalf("finished plan failed: %v %s", err, out)
			}
		})
	}
}
