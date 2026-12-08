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

func TestV75CLIReadOnlyBatchStatusAcrossSeparateProcesses(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "chunkmerge-v75")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		name := "single"
		if multi {
			name = "multi"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			data := bytes.Repeat([]byte("B"), 16<<10)
			metadata, _ := v66TorrentMetadata(t, dir, data, multi)
			stage := filepath.Join(dir, "stage")
			batchRoot := filepath.Join(dir, "batch")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(batchRoot, 0700); err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(data)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
				BlockBytes: 16 << 10, SHA256: hex.EncodeToString(digest[:])}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			mode := "torrent-peer-batch-status"
			if multi {
				mode = "torrent-multi-peer-batch-status"
			}
			call := func() (string, error) {
				command := exec.Command(bin, "-mode", mode,
					"-torrent-file", metadata, "-stage-dir", stage,
					"-peer-batch-root", batchRoot, "-torrent-piece-index", "0",
					"-peer-request-bytes", "4096")
				out, err := command.CombinedOutput()
				return string(out), err
			}
			out, err := call()
			if err != nil || !strings.Contains(out, "remaining_network_bytes=16384") ||
				!strings.Contains(out, "remaining_network_requests=4") ||
				!strings.Contains(out, "ready=false") {
				t.Fatalf("empty batch snapshot %v %s", err, out)
			}
			spool := filepath.Join(batchRoot, "slot-00000")
			if err := os.Mkdir(spool, 0700); err != nil {
				t.Fatal(err)
			}
			if multi {
				meta, e := merge.ReadTorrentV1MultiFile(metadata)
				if e != nil {
					t.Fatal(e)
				}
				if e = merge.InitializeTorrentV1MultiSubslot(context.Background(), meta, 0, stage, spool, 0, 4096); e != nil {
					t.Fatal(e)
				}
				if _, e = merge.PutTorrentV1MultiPeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096, 0, data[:4096]); e != nil {
					t.Fatal(e)
				}
			} else {
				meta, e := merge.ReadTorrentV1SingleFile(metadata)
				if e != nil {
					t.Fatal(e)
				}
				if e = merge.InitializeTorrentV1SingleSubslot(context.Background(), meta, 0, stage, spool, 0, 4096); e != nil {
					t.Fatal(e)
				}
				if _, e = merge.PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096, 0, data[:4096]); e != nil {
					t.Fatal(e)
				}
			}
			out, err = call()
			if err != nil || !strings.Contains(out, "spools_started=1") ||
				!strings.Contains(out, "spool_bytes=4096") ||
				!strings.Contains(out, "remaining_network_bytes=12288") ||
				!strings.Contains(out, "remaining_network_requests=3") ||
				!strings.Contains(out, "ready=false") {
				t.Fatalf("partial batch snapshot %v %s", err, out)
			}
		})
	}
}
