package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV88CLIReadOnlyDirectSessionPreview(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "chunkmerge-v88")
	if out, e := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); e != nil {
		t.Fatalf("build %v %s", e, out)
	}
	for _, multi := range []bool{false, true} {
		label := "single"
		if multi {
			label = "multi"
		}
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			data := bytes.Repeat([]byte("R"), 16<<10)
			torrent, _ := v66TorrentMetadata(t, dir, data, multi)
			stage := filepath.Join(dir, "stage")
			spool := filepath.Join(dir, "spool")
			if e := os.Mkdir(stage, 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.Mkdir(spool, 0700); e != nil {
				t.Fatal(e)
			}
			sum := sha256.Sum256(data)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10, BlockBytes: 16 << 10,
				SHA256: hex.EncodeToString(sum[:])}
			if e := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); e != nil {
				t.Fatal(e)
			}
			if multi {
				m, e := merge.ReadTorrentV1MultiFile(torrent)
				if e != nil {
					t.Fatal(e)
				}
				if e := merge.InitializeTorrentV1MultiSubslot(context.Background(), m, 0, stage, spool, 0, 4096); e != nil {
					t.Fatal(e)
				}
			} else {
				m, e := merge.ReadTorrentV1SingleFile(torrent)
				if e != nil {
					t.Fatal(e)
				}
				if e := merge.InitializeTorrentV1SingleSubslot(context.Background(), m, 0, stage, spool, 0, 4096); e != nil {
					t.Fatal(e)
				}
			}
			mode := "torrent-peer-preview"
			if multi {
				mode = "torrent-multi-peer-preview"
			}
			execPreview := func(rx, tx string) (string, error) {
				out, e := exec.Command(bin, "-mode", mode, "-torrent-file", torrent,
					"-torrent-piece-index", "0", "-stage-dir", stage, "-subslot-dir", spool,
					"-block-index", "0", "-peer-request-bytes", "4096",
					"-peer-request-limit", "4", "-peer-wire-rx-limit", rx,
					"-peer-wire-tx-limit", tx).CombinedOutput()
				return string(out), e
			}
			out, e := execPreview("4188", "90")
			if e != nil || !strings.Contains(out, "planned_requests=1") ||
				!strings.Contains(out, "planned_bytes=4096") ||
				!strings.Contains(out, "remaining=3") ||
				!strings.Contains(out, "min_wire_rx_bytes=4188") ||
				!strings.Contains(out, "min_wire_tx_bytes=90") ||
				!strings.Contains(out, "LOCAL ONLY NO PEER/CLOUD") {
				t.Fatalf("direct CLI preview incorrect %v %s", e, out)
			}
			out, e = execPreview("4187", "90")
			if e != nil || !strings.Contains(out, "planned_requests=0") ||
				!strings.Contains(out, "remaining=4") {
				t.Fatalf("underbudget CLI preview incorrect %v %s", e, out)
			}
			status, e := merge.InspectTorrentSubslot(context.Background(), spool)
			if e != nil || status.Present != 0 {
				t.Fatalf("preview wrote peer fragment %+v %v", status, e)
			}
		})
	}
}
