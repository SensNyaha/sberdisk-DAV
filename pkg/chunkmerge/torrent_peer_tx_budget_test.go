package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestV83WriteCapRejectsWholeFrameWithoutTransmittingPrefix(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	meter := &torrentTrafficConn{Conn: client, maxWrite: 67}
	n, err := meter.Write(bytes.Repeat([]byte("H"), 68))
	if n != 0 || !errors.Is(err, ErrTorrentWireWriteLimit) {
		t.Fatalf("over-budget frame partially written: %d %v", n, err)
	}
	if rx, tx := meter.totals(); rx != 0 || tx != 0 {
		t.Fatalf("unexpected traffic rx=%d tx=%d", rx, tx)
	}
	if err := server.SetReadDeadline(time.Now().Add(75 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var one [1]byte
	n, err = server.Read(one[:])
	var networkErr net.Error
	if n != 0 || !errors.As(err, &networkErr) || !networkErr.Timeout() {
		t.Fatalf("peer received rejected handshake bytes %d %v", n, err)
	}
}
func TestV83PeerTXCapExactlyHandshakeRejectsInterested(t *testing.T) {
	data := bytes.Repeat([]byte("H"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() {
		var hs [68]byte
		if _, err := io.ReadFull(server, hs[:]); err != nil {
			done <- err
			return
		}
		done <- WriteTorrentV1PeerHandshake(context.Background(), server, meta.InfoHash, peerFixtureID())
	}()
	conf := v72Config(1)
	conf.MaxWireWriteBytes = 68
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := RunTorrentV1SinglePeerSession(ctx, client, meta, stage, spool, conf)
	if !errors.Is(err, ErrTorrentWireWriteLimit) ||
		res.WireWrittenBytes != 68 || res.WireReceivedBytes != 68 ||
		res.Requested != 0 || res.ReceivedBytes != 0 {
		t.Fatalf("interested over TX cap not rejected exactly: %+v %v", res, err)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	state, e := InspectTorrentSubslot(ctx, spool)
	if e != nil || state.Present != 0 {
		t.Fatalf("invalid session wrote fragments %+v %v", state, e)
	}
}
func TestV83PinnedBatchOutboundHardCapAcrossSockets(t *testing.T) {
	data := bytes.Repeat([]byte("T"), 16<<10)
	meta, stage, _ := v70Setup(t, data, 4096, 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	const per = 68 + 5 + 17
	peer, done, closePeer := v74Server(t, meta.InfoHash, data, 2)
	defer closePeer()
	cfg := v74Config(16 << 10)
	cfg.MaxWireWrittenBytes = 2 * per
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	res, err := RunTorrentV1SinglePinnedBatch(ctx, peer, "127.0.0.1", stage, root, true, meta, cfg)
	if err != nil || res.Sessions != 2 || res.WireWrittenBytes != 2*per ||
		res.NetworkBytes != 8192 || res.SlotsCompleted != 2 || res.Ready {
		t.Fatalf("aggregate TX cap violated: %+v %v", res, err)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
func TestV83UnderOutboundFloorPreventsDial(t *testing.T) {
	data := bytes.Repeat([]byte("F"), 16<<10)
	meta, stage, _ := v70Setup(t, data, 4096, 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	cfg := v74Config(8192)
	cfg.MaxWireWrittenBytes = 89 // handshake (68), interested (5), request (17) => 90
	res, err := RunTorrentV1SinglePinnedBatch(context.Background(), listener.Addr().String(),
		"127.0.0.1", stage, root, true, meta, cfg)
	if err != nil || res.Sessions != 0 || res.NetworkBytes != 0 || res.WireWrittenBytes != 0 {
		t.Fatalf("insufficient TX allowance initiated peer: %+v %v", res, err)
	}
	tcp := listener.(*net.TCPListener)
	if e := tcp.SetDeadline(time.Now().Add(100 * time.Millisecond)); e != nil {
		t.Fatal(e)
	}
	conn, e := listener.Accept()
	if conn != nil {
		_ = conn.Close()
		t.Fatal("insufficient outbound budget dialed network")
	}
	var timeout net.Error
	if !errors.As(e, &timeout) || !timeout.Timeout() {
		t.Fatalf("accept %v", e)
	}
}
func TestV83BadTXLimitsAndOfflinePromotion(t *testing.T) {
	data := bytes.Repeat([]byte("I"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	for _, bad := range []int64{-1, MaxTorrentWireWriteLimit + 1} {
		cfg := v72Config(1)
		cfg.MaxWireWriteBytes = bad
		if _, err := RunTorrentV1SinglePeerSession(context.Background(), nil, meta, stage, spool, cfg); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad session TX cap %d accepted %v", bad, err)
		}
	}
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int64{-1, MaxTorrentWireWriteLimit + 1} {
		cfg := v74Config(8192)
		cfg.MaxWireWrittenBytes = bad
		if _, err := RunTorrentV1SinglePinnedBatch(context.Background(), "127.0.0.1:1", "127.0.0.1", stage, root, true, meta, cfg); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad batch TX cap %d accepted %v", bad, err)
		}
	}
	for i := 0; i < 4; i++ {
		at := int64(i * 4096)
		if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096, at, data[at:at+4096]); err != nil {
			t.Fatal(err)
		}
	}
	cfg := v72Config(2)
	cfg.MaxWireWriteBytes = 1
	ready, err := RunTorrentV1SinglePeerSession(context.Background(), nil, meta, stage, spool, cfg)
	if err != nil || ready.Requested != 0 || ready.WireWrittenBytes != 0 || !ready.StageReady {
		t.Fatalf("offline verified spool required TX bytes: %+v %v", ready, err)
	}
}
