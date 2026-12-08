package main

import (
	"bytes"
	"crypto/sha1"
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

func v66TorrentMetadata(t *testing.T, root string, piece []byte, multi bool) (string, string) {
	t.Helper()
	hash := sha1.Sum(piece)
	var raw []byte
	if !multi {
		raw = append([]byte(fmt.Sprintf("d4:infod6:lengthi%de4:name9:piece.bin12:piece lengthi16384e6:pieces20:", len(piece))), hash[:]...)
	} else {
		raw = append([]byte(fmt.Sprintf("d4:infod5:filesld6:lengthi9000e4:pathl5:a.binee"+
			"d6:lengthi%de4:pathl5:b.binee"+
			"e4:name6:folder12:piece lengthi16384e6:pieces20:", len(piece)-9000)), hash[:]...)
	}
	raw = append(raw, 'e', 'e')
	file := filepath.Join(root, "piece.torrent")
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	mode := "torrent-stage-put"
	if multi {
		mode = "torrent-multi-stage-put"
	}
	return file, mode
}
func TestV66CLIPieceReceptionAcrossRestartAndTwoLayouts(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "sberdisk-chunkmerge-cli")
	build := exec.Command("go", "build", "-o", bin, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("CLI build: %v %s", err, output)
	}
	for _, multi := range []bool{false, true} {
		variant := "single"
		if multi {
			variant = "multi"
		}
		t.Run(variant, func(t *testing.T) {
			dir := t.TempDir()
			chunk := bytes.Repeat([]byte("X"), 16<<10)
			torrentFile, mode := v66TorrentMetadata(t, dir, chunk, multi)
			stage := filepath.Join(dir, "stage")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			sha := sha256.Sum256(chunk)
			spec := merge.SparseStageSpec{
				Version: 1, Offset: 0, Size: int64(len(chunk)),
				SHA256: hex.EncodeToString(sha[:]), BlockBytes: 4096,
			}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			pieceFile := filepath.Join(dir, "block.bin")
			for i, slot := range []int{2, 0, 3, 1} {
				data := chunk[slot*4096 : (slot+1)*4096]
				if err := os.WriteFile(pieceFile, data, 0600); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(bin, "-mode", mode, "-torrent-file", torrentFile,
					"-stage-dir", stage, "-torrent-piece-index", "0",
					"-block-index", fmt.Sprint(slot), "-fragment-file", pieceFile)
				out, err := cmd.CombinedOutput()
				if err != nil || !strings.Contains(string(out), "TORRENT_V1_STAGE_PROGRESS") {
					t.Fatalf("slot %d rejected: %v %s", slot, err, out)
				}
				if i == 3 && !strings.Contains(string(out), "ready=true") {
					t.Fatalf("last slot was not SHA1+SHA256 verified: %s", out)
				}
			}
			if err := os.WriteFile(pieceFile, chunk[4096:8192], 0600); err != nil {
				t.Fatal(err)
			}
			repeat := exec.Command(bin, "-mode", mode, "-torrent-file", torrentFile,
				"-stage-dir", stage, "-torrent-piece-index", "0",
				"-block-index", "1", "-fragment-file", pieceFile)
			if out, err := repeat.CombinedOutput(); err != nil || !strings.Contains(string(out), "ready=true") {
				t.Fatalf("idempotent replay not accepted: %v %s", err, out)
			}
		})
	}
}
