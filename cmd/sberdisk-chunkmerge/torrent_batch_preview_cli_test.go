package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

func TestV78CLIReadOnlyBudgetPreview(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "preview-v78")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		label := "single"
		if multi {
			label = "multi"
		}
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			body := bytes.Repeat([]byte("T"), 16<<10)
			torrent, _ := v66TorrentMetadata(t, dir, body, multi)
			stage := filepath.Join(dir, "stage")
			root := filepath.Join(dir, "batch")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			h := sha256.Sum256(body)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
				BlockBytes: 16 << 10, SHA256: hex.EncodeToString(h[:])}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			mode := "torrent-peer-batch-preview"
			if multi {
				mode = "torrent-multi-peer-batch-preview"
			}
			out, err := exec.Command(bin, "-mode", mode,
				"-torrent-file", torrent, "-torrent-piece-index", "0",
				"-stage-dir", stage, "-peer-batch-root", root,
				"-peer-request-bytes", "4096", "-peer-batch-bytes", "8192").CombinedOutput()
			if err != nil || !strings.Contains(string(out), "planned_bytes=8192") ||
				!strings.Contains(string(out), "planned_requests=2") ||
				!strings.Contains(string(out), "planned_sessions=1") ||
				!strings.Contains(string(out), "wire_rx_budget=2097152") ||
				!strings.Contains(string(out), "min_wire_rx_bytes=8297") ||
				!strings.Contains(string(out), "wire_tx_budget=2097152") ||
				!strings.Contains(string(out), "min_wire_tx_bytes=107") ||
				!strings.Contains(string(out), "LOCAL ONLY NO PEER/CLOUD") {
				t.Fatalf("CLI preview failed %v %s", err, out)
			}
			for _, tc := range []struct {
				cap     string
				planned string
				minimum string
			}{
				{"4187", "planned_requests=0", "min_wire_rx_bytes=0"},
				{"4188", "planned_requests=1", "min_wire_rx_bytes=4188"},
			} {
				bounded, err := exec.Command(bin, "-mode", mode,
					"-torrent-file", torrent, "-torrent-piece-index", "0",
					"-stage-dir", stage, "-peer-batch-root", root,
					"-peer-request-bytes", "4096", "-peer-batch-bytes", "8192",
					"-peer-wire-rx-limit", tc.cap).CombinedOutput()
				if err != nil || !strings.Contains(string(bounded), tc.planned) ||
					!strings.Contains(string(bounded), tc.minimum) {
					t.Fatalf("v82 CLI cap %s wrong: %v %s", tc.cap, err, bounded)
				}
			}
			for _, tc := range []struct{ cap, planned, minimum string }{
				{"89", "planned_requests=0", "min_wire_tx_bytes=0"},
				{"90", "planned_requests=1", "min_wire_tx_bytes=90"},
				{"107", "planned_requests=2", "min_wire_tx_bytes=107"},
			} {
				out, err := exec.Command(bin, "-mode", mode,
					"-torrent-file", torrent, "-torrent-piece-index", "0",
					"-stage-dir", stage, "-peer-batch-root", root,
					"-peer-request-bytes", "4096", "-peer-batch-bytes", "8192",
					"-peer-wire-tx-limit", tc.cap).CombinedOutput()
				if err != nil || !strings.Contains(string(out), tc.planned) ||
					!strings.Contains(string(out), tc.minimum) {
					t.Fatalf("v84 CLI TX cap %s wrong: %v %s", tc.cap, err, out)
				}
			}
			if _, err := os.Stat(filepath.Join(root, "slot-00000")); !os.IsNotExist(err) {
				t.Fatalf("read-only preview wrote spool %v", err)
			}
		})
	}
}
