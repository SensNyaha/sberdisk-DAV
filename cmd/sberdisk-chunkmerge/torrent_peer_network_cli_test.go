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

func serveV73CLIPeer(c net.Conn, infohash string, expected []byte) error {
	defer c.Close()
	var hello [68]byte
	if _, err := io.ReadFull(c, hello[:]); err != nil {
		return err
	}
	var id [20]byte
	copy(id[:], "-V73-LOCAL-TEST-PEER")
	if err := merge.WriteTorrentV1PeerHandshake(context.Background(), c, infohash, id); err != nil {
		return err
	}
	var interested [5]byte
	if _, err := io.ReadFull(c, interested[:]); err != nil {
		return err
	}
	if interested != [5]byte{0, 0, 0, 1, 2} {
		return merge.ErrInvalid
	}
	if _, err := c.Write([]byte{0, 0, 0, 2, 5, 0x80, 0, 0, 0, 1, 1}); err != nil {
		return err
	}
	for i := 0; i < 4; i++ {
		var req [17]byte
		if _, err := io.ReadFull(c, req[:]); err != nil {
			return err
		}
		if req[4] != 6 || binary.BigEndian.Uint32(req[:4]) != 13 {
			return merge.ErrInvalid
		}
		begin := int(binary.BigEndian.Uint32(req[9:13]))
		count := int(binary.BigEndian.Uint32(req[13:17]))
		if begin < 0 || count != 4096 || begin+count > len(expected) {
			return merge.ErrInvalid
		}
		pieceFrame := make([]byte, 13+count)
		binary.BigEndian.PutUint32(pieceFrame[:4], uint32(9+count))
		pieceFrame[4] = 7
		binary.BigEndian.PutUint32(pieceFrame[9:13], uint32(begin))
		copy(pieceFrame[13:], expected[begin:begin+count])
		if _, err := c.Write(pieceFrame); err != nil {
			return err
		}
	}
	return nil
}
func TestV73CLIPinnedLocalTCPPeerAndApproval(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "chunkmerge-v73")
	b := exec.Command("go", "build", "-o", bin, ".")
	if out, err := b.CombinedOutput(); err != nil {
		t.Fatalf("build failed %v %s", err, out)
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
			if multi {
				m, e := merge.ReadTorrentV1MultiFile(torrent)
				if e != nil {
					t.Fatal(e)
				}
				if e = merge.InitializeTorrentV1MultiSubslot(context.Background(), m, 0, stage, spool, 0, 4096); e != nil {
					t.Fatal(e)
				}
			} else {
				m, e := merge.ReadTorrentV1SingleFile(torrent)
				if e != nil {
					t.Fatal(e)
				}
				if e = merge.InitializeTorrentV1SingleSubslot(context.Background(), m, 0, stage, spool, 0, 4096); e != nil {
					t.Fatal(e)
				}
			}
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			mode := "torrent-peer-run"
			if multi {
				mode = "torrent-multi-peer-run"
			}
			args := []string{"-mode", mode, "-torrent-file", torrent,
				"-stage-dir", stage, "-subslot-dir", spool,
				"-torrent-piece-index", "0", "-block-index", "0",
				"-peer-request-bytes", "4096", "-peer-request-limit", "4",
				"-peer-address", listener.Addr().String(), "-peer-allow-ip", "127.0.0.1"}
			unapproved := exec.Command(bin, args...)
			if out, err := unapproved.CombinedOutput(); err == nil || !strings.Contains(string(out), "approve-peer-network") {
				t.Fatalf("CLI dial without explicit approval accepted: %v %s", err, out)
			}
			peerErrors := make(chan error, 1)
			go func() {
				c, e := listener.Accept()
				if e != nil {
					peerErrors <- e
					return
				}
				peerErrors <- serveV73CLIPeer(c, func() string {
					if multi {
						m, _ := merge.ReadTorrentV1MultiFile(torrent)
						return m.InfoHash
					}
					m, _ := merge.ReadTorrentV1SingleFile(torrent)
					return m.InfoHash
				}(), payload)
			}()
			authorized := exec.Command(bin, append(args, "-approve-peer-network")...)
			out, err := authorized.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "stage_ready=true") ||
				!strings.Contains(string(out), "bytes=16384") ||
				!strings.Contains(string(out), "wire_rx_bytes=16515") ||
				!strings.Contains(string(out), "wire_tx_bytes=141") {
				t.Fatalf("CLI authorized localhost peer failed: %v %s", err, out)
			}
			if err := <-peerErrors; err != nil {
				t.Fatal(err)
			}
			if p, e := merge.InspectSparseStage(context.Background(), stage); e != nil || !p.Ready {
				t.Fatalf("stage was not verified after peer dial: %+v %v", p, e)
			}
		})
	}
}
