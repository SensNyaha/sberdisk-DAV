package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	merge "github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
)

func serveV74OneFragment(conn net.Conn, infohash string, content []byte) error {
	defer conn.Close()
	var hello [68]byte
	if _, err := io.ReadFull(conn, hello[:]); err != nil {
		return err
	}
	var id [20]byte
	copy(id[:], "-V74-LOOPBACK-PEER-")
	if err := merge.WriteTorrentV1PeerHandshake(context.Background(), conn, infohash, id); err != nil {
		return err
	}
	var interested [5]byte
	if _, err := io.ReadFull(conn, interested[:]); err != nil {
		return err
	}
	if interested != [5]byte{0, 0, 0, 1, 2} {
		return merge.ErrInvalid
	}
	if _, err := conn.Write([]byte{0, 0, 0, 2, 5, 0x80, 0, 0, 0, 1, 1}); err != nil {
		return err
	}
	var req [17]byte
	if _, err := io.ReadFull(conn, req[:]); err != nil {
		return err
	}
	begin := int(binary.BigEndian.Uint32(req[9:13]))
	length := int(binary.BigEndian.Uint32(req[13:17]))
	if req[4] != 6 || length != 4096 || begin < 0 || begin+length > len(content) {
		return merge.ErrInvalid
	}
	resp := make([]byte, 13+length)
	binary.BigEndian.PutUint32(resp[:4], uint32(9+length))
	resp[4] = 7
	binary.BigEndian.PutUint32(resp[9:13], uint32(begin))
	copy(resp[13:], content[begin:begin+length])
	_, err := conn.Write(resp)
	return err
}
func TestV74CLIBudgetAndRestart(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "batch-cli")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build %v %s", err, out)
	}
	for _, multi := range []bool{false, true} {
		label := "single"
		if multi {
			label = "multi"
		}
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			payload := bytes.Repeat([]byte("A"), 16<<10)
			torrent, _ := v66TorrentMetadata(t, dir, payload, multi)
			stage := filepath.Join(dir, "stage")
			root := filepath.Join(dir, "private-batch")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			hash := sha256.Sum256(payload)
			spec := merge.SparseStageSpec{Version: 1, Offset: 0, Size: 16 << 10,
				BlockBytes: 4096, SHA256: hex.EncodeToString(hash[:])}
			if err := merge.InitializeSparseStage(stage, spec, merge.DefaultStageLimit); err != nil {
				t.Fatal(err)
			}
			infohash := ""
			mode := "torrent-peer-batch"
			if multi {
				meta, e := merge.ReadTorrentV1MultiFile(torrent)
				if e != nil {
					t.Fatal(e)
				}
				infohash = meta.InfoHash
				mode = "torrent-multi-peer-batch"
			} else {
				meta, e := merge.ReadTorrentV1SingleFile(torrent)
				if e != nil {
					t.Fatal(e)
				}
				infohash = meta.InfoHash
			}
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			srv := make(chan error, 1)
			go func() {
				for i := 0; i < 4; i++ {
					conn, e := listener.Accept()
					if e != nil {
						srv <- e
						return
					}
					if e = serveV74OneFragment(conn, infohash, payload); e != nil {
						srv <- e
						return
					}
				}
				srv <- nil
			}()
			args := []string{"-mode", mode, "-torrent-file", torrent,
				"-torrent-piece-index", "0", "-stage-dir", stage,
				"-peer-batch-root", root, "-peer-request-bytes", "4096",
				"-peer-batch-bytes", "8192", "-peer-address", listener.Addr().String(),
				"-peer-allow-ip", "127.0.0.1"}
			if out, err := exec.Command(bin, args...).CombinedOutput(); err == nil || !strings.Contains(string(out), "approve-peer-network") {
				t.Fatalf("unapproved batch accepted %v %s", err, out)
			}
			for i := 0; i < 2; i++ {
				out, err := exec.Command(bin, append(args, "-approve-peer-network")...).CombinedOutput()
				if err != nil || !strings.Contains(string(out), "network_bytes=8192") ||
					!strings.Contains(string(out), "sessions=2") ||
					!strings.Contains(string(out), "wire_rx_bytes=8376") ||
					!strings.Contains(string(out), "wire_tx_bytes=180") ||
					!strings.Contains(string(out), "slots_completed=2") {
					t.Fatalf("batch #%d failed %v %s", i, err, out)
				}
				if i == 1 && !strings.Contains(string(out), "ready=true") {
					t.Fatalf("completed piece not verified %s", out)
				}
			}
			if err := <-srv; err != nil {
				t.Fatal(err)
			}
			status, err := merge.InspectSparseStage(context.Background(), stage)
			if err != nil || !status.Ready {
				t.Fatalf("CLI piece not verified %+v %v", status, err)
			}
		})
	}
}
