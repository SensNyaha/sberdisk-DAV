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

func TestV76CLIRecoverCrashFinishedSpoolsWithoutNetworking(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "chunkmerge-v76")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		kind := "single"
		if multi {
			kind = "multi"
		}
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			data := bytes.Repeat([]byte("C"), 16<<10)
			torrent, _ := v66TorrentMetadata(t, dir, data, multi)
			stage := filepath.Join(dir, "stage")
			spoolRoot := filepath.Join(dir, "root")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(spoolRoot, 0700); err != nil {
				t.Fatal(err)
			}
			hash := sha256.Sum256(data)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
				BlockBytes: 8192, SHA256: hex.EncodeToString(hash[:])}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			for slot := 0; slot < 2; slot++ {
				spool := filepath.Join(spoolRoot, []string{"slot-00000", "slot-00001"}[slot])
				if err := os.Mkdir(spool, 0700); err != nil {
					t.Fatal(err)
				}
				if multi {
					meta, e := merge.ReadTorrentV1MultiFile(torrent)
					if e != nil {
						t.Fatal(e)
					}
					if e = merge.InitializeTorrentV1MultiSubslot(context.Background(), meta, 0, stage, spool, slot, 4096); e != nil {
						t.Fatal(e)
					}
				} else {
					meta, e := merge.ReadTorrentV1SingleFile(torrent)
					if e != nil {
						t.Fatal(e)
					}
					if e = merge.InitializeTorrentV1SingleSubslot(context.Background(), meta, 0, stage, spool, slot, 4096); e != nil {
						t.Fatal(e)
					}
				}
				for i := 0; i < 2; i++ {
					at := slot*8192 + i*4096
					name := filepath.Join(spool, []string{"fragment-0000", "fragment-0001"}[i])
					if err := os.WriteFile(name, data[at:at+4096], 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			mode := "torrent-peer-batch-recover"
			if multi {
				mode = "torrent-multi-peer-batch-recover"
			}
			run := func() (string, error) {
				c := exec.Command(binary, "-mode", mode, "-torrent-file", torrent,
					"-stage-dir", stage, "-peer-batch-root", spoolRoot,
					"-torrent-piece-index", "0", "-peer-request-bytes", "4096")
				out, err := c.CombinedOutput()
				return string(out), err
			}
			out, err := run()
			if err != nil || !strings.Contains(out, "promoted_slots=2") ||
				!strings.Contains(out, "remaining_slots=0") ||
				!strings.Contains(out, "ready=true") {
				t.Fatalf("CLI local recovery failed: %v %s", err, out)
			}
			out, err = run()
			if err != nil || !strings.Contains(out, "promoted_slots=0") ||
				!strings.Contains(out, "ready=true") {
				t.Fatalf("CLI idempotent recovery failed: %v %s", err, out)
			}
		})
	}
}
