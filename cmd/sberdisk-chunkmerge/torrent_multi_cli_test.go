package main

import (
	"bytes"
	"crypto/sha1"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV65OfflineMultiFileCLINoCloudOrManifest(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bundle")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	a := bytes.Repeat([]byte("a"), 9000)
	b := bytes.Repeat([]byte("b"), 30000)
	for name, body := range map[string][]byte{"a.bin": a, "b.bin": b} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	all := append(append([]byte(nil), a...), b...)
	hashes := make([]byte, 0, 60)
	for off := 0; off < len(all); off += 16 << 10 {
		end := off + 16<<10
		if end > len(all) {
			end = len(all)
		}
		h := sha1.Sum(all[off:end])
		hashes = append(hashes, h[:]...)
	}
	first := []byte(fmt.Sprintf("d6:lengthi%de4:pathl5:a.binee", len(a)))
	second := []byte(fmt.Sprintf("d6:lengthi%de4:pathl5:b.binee", len(b)))
	info := append([]byte("d5:filesl"), first...)
	info = append(info, second...)
	info = append(info, []byte("e4:name6:bundle12:piece lengthi16384e6:pieces60:")...)
	info = append(info, hashes...)
	info = append(info, 'e')
	torrent := append([]byte("d4:info"), info...)
	torrent = append(torrent, 'e')
	meta := filepath.Join(root, "multi.torrent")
	if err := os.WriteFile(meta, torrent, 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "sberdisk-chunkmerge-cli")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compile failed: %v %s", err, out)
	}
	infoCmd := exec.Command(bin, "-mode", "torrent-multi-info", "-torrent-file", meta)
	out, err := infoCmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TORRENT_V1_MULTI") ||
		!strings.Contains(string(out), "file_count=2") ||
		!strings.Contains(string(out), "pieces=3") {
		t.Fatalf("multi info failed: %v %s", err, out)
	}
	verify := exec.Command(bin, "-mode", "torrent-multi-verify", "-torrent-file", meta, "-torrent-root", root)
	out, err = verify.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "TORRENT_V1_MULTI_PIECES_VERIFIED count=3") {
		t.Fatalf("multi verify failed: %v %s", err, out)
	}
	b[0] ^= 1
	if err := os.WriteFile(filepath.Join(dir, "b.bin"), b, 0600); err != nil {
		t.Fatal(err)
	}
	bad := exec.Command(bin, "-mode", "torrent-multi-verify", "-torrent-file", meta, "-torrent-root", root)
	out, err = bad.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "torrent multi piece 0") {
		t.Fatalf("cross-file piece corruption accepted: %v %s", err, out)
	}
}
