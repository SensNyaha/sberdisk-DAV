package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

func buildTorrentTestCLI(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "sberdisk-chunkmerge-cli")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("CLI compile failed: %v %s", err, out)
	}
	return bin
}

func TestV64OfflineCLINoManifestOrCloudToken(t *testing.T) {
	dir := t.TempDir()
	payload := bytes.Repeat([]byte("T"), 32771)
	dataFile := filepath.Join(dir, "test.bin")
	if err := os.WriteFile(dataFile, payload, 0600); err != nil {
		t.Fatal(err)
	}
	hashes := make([]byte, 0, 60)
	for start := 0; start < len(payload); start += 16384 {
		end := start + 16384
		if end > len(payload) {
			end = len(payload)
		}
		digest := sha1.Sum(payload[start:end])
		hashes = append(hashes, digest[:]...)
	}
	info := append([]byte(fmt.Sprintf("d6:lengthi%de4:name8:test.bin12:piece lengthi16384e6:pieces60:", len(payload))), hashes...)
	info = append(info, 'e')
	torrent := append([]byte("d4:info"), info...)
	torrent = append(torrent, 'e')
	metaFile := filepath.Join(dir, "fixture.torrent")
	if err := os.WriteFile(metaFile, torrent, 0600); err != nil {
		t.Fatal(err)
	}
	bin := buildTorrentTestCLI(t, dir)
	infoCmd := exec.Command(bin, "-mode", "torrent-info", "-torrent-file", metaFile)
	out, err := infoCmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TORRENT_V1_SINGLE") ||
		!strings.Contains(string(out), "pieces=3") {
		t.Fatalf("CLI info failed: %v %s", err, out)
	}
	verifyCmd := exec.Command(bin, "-mode", "torrent-verify", "-torrent-file", metaFile, "-torrent-data-file", dataFile)
	out, err = verifyCmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TORRENT_V1_PIECES_VERIFIED count=3") {
		t.Fatalf("CLI verify failed: %v %s", err, out)
	}
	t.Run("sparse stage", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("durable sparse staging requires directory sync")
		}
		verifyOfflineTorrentStage(t, dir, bin, metaFile, payload)
	})
	payload[16384] ^= 1
	if err := os.WriteFile(dataFile, payload, 0600); err != nil {
		t.Fatal(err)
	}
	bad := exec.Command(bin, "-mode", "torrent-verify", "-torrent-file", metaFile, "-torrent-data-file", dataFile)
	out, err = bad.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "torrent piece 1") {
		t.Fatalf("CLI failed to reject corrupted second piece: %v %s", err, out)
	}
}

func verifyOfflineTorrentStage(t *testing.T, dir, bin, metaFile string, payload []byte) {
	t.Helper()
	stageDir := filepath.Join(dir, "stage")
	if err := os.Mkdir(stageDir, 0700); err != nil {
		t.Fatal(err)
	}
	piece := payload[16384:32768]
	digest := sha256.Sum256(piece)
	spec := merge.SparseStageSpec{Version: 1, Offset: 16384, Size: int64(len(piece)),
		SHA256: hex.EncodeToString(digest[:]), BlockBytes: 4096}
	if err := merge.InitializeSparseStage(stageDir, spec, merge.DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	for i := 3; i >= 0; i-- {
		if _, err := merge.PutSparseBlock(context.Background(), stageDir, i, piece[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	stageVerify := exec.Command(bin, "-mode", "torrent-verify-stage", "-torrent-file", metaFile,
		"-torrent-piece-index", "1", "-stage-dir", stageDir)
	out, err := stageVerify.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TORRENT_V1_STAGE_VERIFIED piece=1") {
		t.Fatalf("CLI stage verify failed: %v %s", err, out)
	}
}
