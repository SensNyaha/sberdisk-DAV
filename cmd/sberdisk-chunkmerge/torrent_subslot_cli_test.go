package main

import (
	"bytes"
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

func TestV70SubslotCLIRecoveryAndPromotion(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "chunkmerge")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		label := "single"
		if multi {
			label = "multi"
		}
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			payload := bytes.Repeat([]byte("N"), 16<<10)
			torrent, _ := v66TorrentMetadata(t, dir, payload, multi)
			stage := filepath.Join(dir, "stage")
			spool := filepath.Join(dir, "spool")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(spool, 0700); err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(payload)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
				SHA256: hex.EncodeToString(digest[:]), BlockBytes: 16 << 10}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			prefix := "torrent-subslot-"
			if multi {
				prefix = "torrent-multi-subslot-"
			}
			call := func(action string, at int64, file string) (string, error) {
				args := []string{"-mode", prefix + action, "-torrent-file", torrent,
					"-stage-dir", stage, "-subslot-dir", spool, "-torrent-piece-index", "0",
					"-block-index", "0", "-peer-request-bytes", "4096"}
				if action == "put" {
					args = append(args, "-peer-begin", fmt.Sprint(at), "-fragment-file", file)
				}
				cmd := exec.Command(bin, args...)
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			if out, err := call("init", 0, ""); err != nil || !strings.Contains(out, "TORRENT_SUBSLOT_INITIALIZED") {
				t.Fatalf("init failed: %v %s", err, out)
			}
			source := filepath.Join(dir, "incoming.part")
			for i, at := range []int64{8192, 0, 12288, 4096} {
				if err := os.WriteFile(source, payload[at:at+4096], 0600); err != nil {
					t.Fatal(err)
				}
				out, err := call("put", at, source)
				if err != nil || !strings.Contains(out, "TORRENT_SUBSLOT_PROGRESS") {
					t.Fatalf("fragment %d rejected: %v %s", i, err, out)
				}
				if i == 3 && !strings.Contains(out, "stage_ready=true") {
					t.Fatalf("final fragment not verified %s", out)
				}
			}
			if out, err := call("promote", 0, ""); err != nil || !strings.Contains(out, "stage_ready=true") {
				t.Fatalf("recovery promotion failed: %v %s", err, out)
			}
			statusCmd := exec.Command(bin, "-mode", "torrent-subslot-status", "-subslot-dir", spool)
			status, err := statusCmd.CombinedOutput()
			if err != nil || !strings.Contains(string(status), "fragments=4/4") ||
				!strings.Contains(string(status), "complete=true") {
				t.Fatalf("read-only status invalid: %v %s", err, status)
			}
			if err := os.WriteFile(source, bytes.Repeat([]byte("Z"), 4096), 0600); err != nil {
				t.Fatal(err)
			}
			if out, err := call("put", 8192, source); err == nil {
				t.Fatalf("conflicting fragment replay accepted: %s", out)
			}
		})
	}
}
