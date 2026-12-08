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
	"time"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

func TestV83CLITXCapRequiredAndUnderFloorBatchHasNoDial(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "chunkmerge-v83")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("CLI build failed %v %s", err, out)
	}
	for _, mode := range []string{"torrent-peer-run", "torrent-multi-peer-run",
		"torrent-peer-batch", "torrent-multi-peer-batch"} {
		for _, limit := range []string{"0", "-1", "16777217"} {
			out, err := exec.Command(bin, "-mode", mode, "-peer-wire-tx-limit", limit).CombinedOutput()
			if err == nil || !strings.Contains(string(out), "-peer-wire-tx-limit") {
				t.Fatalf("%s accepted unsafe TX limit %s: %v %s", mode, limit, err, out)
			}
		}
	}
	root := t.TempDir()
	body := bytes.Repeat([]byte("T"), 16<<10)
	torrent, _ := v66TorrentMetadata(t, root, body, false)
	stage := filepath.Join(root, "stage")
	batch := filepath.Join(root, "batch")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(batch, 0700); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(body)
	spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
		BlockBytes: 4096, SHA256: hex.EncodeToString(digest[:])}
	if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	// Endpoint is not listening. The 89-byte TX limit must prevent any
	// outgoing connection at the admission check, yet return success.
	args := []string{
		"-mode", "torrent-peer-batch", "-torrent-file", torrent,
		"-torrent-piece-index", "0", "-stage-dir", stage, "-peer-batch-root", batch,
		"-peer-request-bytes", "4096", "-peer-batch-bytes", "8192",
		"-peer-address", "127.0.0.1:1", "-peer-allow-ip", "127.0.0.1",
		"-approve-peer-network", "-peer-wire-tx-limit", "89",
	}
	command := exec.Command(bin, args...)
	command.WaitDelay = 2 * time.Second
	out, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "sessions=0") ||
		!strings.Contains(string(out), "wire_tx_bytes=0") {
		t.Fatalf("CLI sent unbudgeted peer socket data: %v %s", err, out)
	}
}
