package chunkmerge

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestV87DirectPeerGracefullySelectsCompleteResponsesUnderBudgets(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rx, tx int64
		want   int
	}{
		{"only-RX-one", 4188, 2097152, 1},
		{"only-TX-one", 2097152, 90, 1},
		{"both-exact-two", 8297, 107, 2},
		{"RX-two-TX-one", 8297, 90, 1},
		{"RX-one-TX-two", 4188, 107, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := bytes.Repeat([]byte("V"), 16<<10)
			meta, stage, spool := v70Setup(t, body, 16<<10, 4096)
			server, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			peerDone := make(chan error, 1)
			go func() {
				c, err := server.Accept()
				if err != nil {
					peerDone <- err
					return
				}
				peerDone <- serveV72Peer(c, meta.InfoHash, body, tc.want, "bitfield")
			}()
			cfg := v72Config(4) // desired four; v87 must trim safely
			cfg.MaxWireReadBytes = tc.rx
			cfg.MaxWireWriteBytes = tc.tx
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			out, err := ConnectTorrentV1SinglePeer(ctx, server.Addr().String(),
				"127.0.0.1", true, meta, stage, spool, cfg)
			if err != nil || out.Requested != tc.want ||
				out.ReceivedBytes != int64(tc.want*4096) ||
				out.RemainingFragments != 4-tc.want || out.StageReady ||
				out.WireWrittenBytes != 68+5+int64(tc.want)*17 ||
				out.WireReceivedBytes != 68+11+int64(tc.want)*(13+4096) {
				t.Fatalf("partial direct response should succeed %+v %v", out, err)
			}
			if err := <-peerDone; err != nil {
				t.Fatal(err)
			}
			check, err := InspectTorrentSubslot(ctx, spool)
			if err != nil || check.Present != tc.want || check.Bytes != int64(tc.want*4096) {
				t.Fatalf("saved fragments differ %+v %v", check, err)
			}
		})
	}
}
func TestV87MultiFileDirectBudgetTrimsRequestsWithoutOverrun(t *testing.T) {
	_, meta, global := multiTorrentFixture(t)
	stage := v69CustomStage(t, 0, global[:16<<10], 16<<10)
	spool := filepath.Join(t.TempDir(), "subslot")
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1MultiSubslot(context.Background(), meta, 0, stage, spool, 0, 4096); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	served := make(chan error, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			served <- e
			return
		}
		served <- serveV72Peer(conn, meta.InfoHash, global[:16<<10], 1, "bitfield")
	}()
	cfg := v72Config(4)
	cfg.MaxWireReadBytes = 4188
	cfg.MaxWireWriteBytes = 90
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, e := ConnectTorrentV1MultiPeer(ctx, listener.Addr().String(), "127.0.0.1",
		true, meta, stage, spool, cfg)
	if e != nil || p.Requested != 1 || p.ReceivedBytes != 4096 ||
		p.RemainingFragments != 3 || p.StageReady {
		t.Fatalf("multi-file budget trimmed incorrectly %+v %v", p, e)
	}
	if e := <-served; e != nil {
		t.Fatal(e)
	}
}
