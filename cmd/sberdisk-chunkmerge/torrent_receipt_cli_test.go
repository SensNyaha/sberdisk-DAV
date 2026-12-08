package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

func TestV67CLIReceiptCreateAndReadOnlyVerify(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "sberdisk-chunkmerge-cli")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("CLI build: %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		variant := "single"
		if multi {
			variant = "multi"
		}
		t.Run(variant, func(t *testing.T) {
			root := t.TempDir()
			payload := bytes.Repeat([]byte("Q"), 16<<10)
			torrentFile, _ := v66TorrentMetadata(t, root, payload, multi)
			stage := filepath.Join(root, "stage")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(payload)
			spec := merge.SparseStageSpec{
				Version: 1, Offset: 0, Size: int64(len(payload)),
				SHA256: hex.EncodeToString(digest[:]), BlockBytes: 4096,
			}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			for _, slot := range []int{3, 0, 2, 1} {
				block := payload[slot*4096 : (slot+1)*4096]
				var err error
				if multi {
					meta, e := merge.ReadTorrentV1MultiFile(torrentFile)
					if e != nil {
						t.Fatal(e)
					}
					_, err = merge.PutTorrentV1MultiPieceBlock(context.Background(), meta, 0, stage, slot, block)
				} else {
					meta, e := merge.ReadTorrentV1SingleFile(torrentFile)
					if e != nil {
						t.Fatal(e)
					}
					_, err = merge.PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, slot, block)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			proofs := filepath.Join(root, "proofs")
			if err := os.Mkdir(proofs, 0700); err != nil {
				t.Fatal(err)
			}
			receipt := filepath.Join(proofs, "piece0.json")
			create, verify := "torrent-proof-create", "torrent-proof-verify"
			if multi {
				create, verify = "torrent-multi-proof-create", "torrent-multi-proof-verify"
			}
			call := func(mode string) (string, error) {
				cmd := exec.Command(bin, "-mode", mode, "-torrent-file", torrentFile,
					"-stage-dir", stage, "-torrent-piece-index", "0", "-receipt-file", receipt)
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			for _, mode := range []string{create, verify, create} {
				out, err := call(mode)
				if err != nil || !strings.Contains(out, "TORRENT_PIECE_PROOF") ||
					!strings.Contains(out, fmt.Sprintf("mode=%s", mode)) {
					t.Fatalf("CLI %s failed: %v %s", mode, err, out)
				}
			}
			if _, err := os.Lstat(receipt); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(mergeSparseSlotPath(stage, 2), bytes.Repeat([]byte("X"), 4096), 0600); err != nil {
				t.Fatal(err)
			}
			if out, err := call(verify); err == nil {
				t.Fatalf("CLI accepted a corrupt local stage: %s", out)
			}
		})
	}
}
func mergeSparseSlotPath(dir string, index int) string {
	return filepath.Join(dir, fmt.Sprintf("block-%05d", index))
}
