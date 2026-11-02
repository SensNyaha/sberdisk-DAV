package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestV86DirectPeerAvoidsDialBelowMinimumRXAndTX(t *testing.T) {
	data := bytes.Repeat([]byte("J"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	for _, limit := range []struct{ rx, tx int64 }{
		{4187, 90}, {4188, 89}, {67, 10000},
	} {
		cfg := v72Config(1)
		cfg.MaxWireReadBytes = limit.rx
		cfg.MaxWireWriteBytes = limit.tx
		if _, err := ConnectTorrentV1SinglePeer(context.Background(), listener.Addr().String(),
			"127.0.0.1", true, meta, stage, spool, cfg); !errors.Is(err, ErrTorrentPeerWirePreflight) {
			t.Fatalf("underfloor RX=%d TX=%d not refused: %v", limit.rx, limit.tx, err)
		}
	}
	tcp := listener.(*net.TCPListener)
	if e := tcp.SetDeadline(time.Now().Add(75 * time.Millisecond)); e != nil {
		t.Fatal(e)
	}
	conn, e := listener.Accept()
	if conn != nil {
		_ = conn.Close()
		t.Fatal("preflight failed to suppress dial")
	}
	var timeout net.Error
	if !errors.As(e, &timeout) || !timeout.Timeout() {
		t.Fatalf("accept: %v", e)
	}
	stat, e := InspectTorrentSubslot(context.Background(), spool)
	if e != nil || stat.Present != 0 {
		t.Fatalf("failed preflight mutated spool %+v %v", stat, e)
	}
}
func TestV86DirectPeerOneExactMinimumExchange(t *testing.T) {
	data := bytes.Repeat([]byte("K"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			done <- e
			return
		}
		done <- serveV72Peer(conn, meta.InfoHash, data, 1, "bitfield")
	}()
	cfg := v72Config(1)
	cfg.MaxWireReadBytes = 4188
	cfg.MaxWireWriteBytes = 90
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	got, err := ConnectTorrentV1SinglePeer(ctx, listener.Addr().String(),
		"127.0.0.1", true, meta, stage, spool, cfg)
	if err != nil || got.Requested != 1 || got.ReceivedBytes != 4096 ||
		got.WireReceivedBytes != 4188 || got.WireWrittenBytes != 90 {
		t.Fatalf("exact RX/TX direct exchange failed %+v %v", got, err)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
func TestV86MultiDirectRejectsBeforeNetwork(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	stage := v69CustomStage(t, 0, all[:16<<10], 4096)
	spool := filepath.Join(t.TempDir(), "private-subslot")
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1MultiSubslot(context.Background(), meta, 0, stage, spool, 0, 4096); err != nil {
		t.Fatal(err)
	}
	cfg := v72Config(1)
	cfg.MaxWireReadBytes = 4187
	cfg.MaxWireWriteBytes = 90
	// An endpoint without a listener would produce connection-refused
	// unless preflight correctly short circuits first.
	_, err := ConnectTorrentV1MultiPeer(context.Background(), "127.0.0.1:1",
		"127.0.0.1", true, meta, stage, spool, cfg)
	if !errors.Is(err, ErrTorrentPeerWirePreflight) {
		t.Fatalf("multi direct preflight not enforced: %v", err)
	}
}
