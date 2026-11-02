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

func TestV80HandshakeReadStopsAtExactWireLimit(t *testing.T) {
	data := bytes.Repeat([]byte("H"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() {
		var received [68]byte
		if _, err := io.ReadFull(server, received[:]); err != nil {
			done <- err
			return
		}
		done <- WriteTorrentV1PeerHandshake(context.Background(), server, meta.InfoHash, peerFixtureID())
	}()
	cfg := v72Config(1)
	cfg.MaxWireReadBytes = 67
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := RunTorrentV1SinglePeerSession(ctx, client, meta, stage, spool, cfg)
	if !errors.Is(err, ErrTorrentWireReadLimit) || p.WireReceivedBytes != 67 ||
		p.WireWrittenBytes != 68 || p.Requested != 0 || p.ReceivedBytes != 0 {
		t.Fatalf("handshake exceeded 67-byte receive ceiling: %+v, %v", p, err)
	}
	_ = client.Close()
	<-done // writing the 68th byte can get closed by the client
	status, e := InspectTorrentSubslot(context.Background(), spool)
	if e != nil || status.Present != 0 {
		t.Fatalf("failed handshake saved fragments %+v %v", status, e)
	}
}
func TestV80InterruptedPieceFramePreservesPriorVerifiedFragment(t *testing.T) {
	data := bytes.Repeat([]byte("F"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() { done <- serveV72Peer(server, meta.InfoHash, data, 2, "bitfield") }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg := v72Config(2)
	const completeOne = 68 + 11 + 13 + 4096
	cfg.MaxWireReadBytes = completeOne
	p, err := RunTorrentV1SinglePeerSession(ctx, client, meta, stage, spool, cfg)
	if !errors.Is(err, ErrTorrentWireReadLimit) ||
		p.WireReceivedBytes != completeOne || p.WireWrittenBytes != 68+5+2*17 ||
		p.ReceivedBytes != 4096 || p.Requested != 1 || p.StageReady {
		t.Fatalf("read cap lost first durable payload or exceeded cap: %+v %v", p, err)
	}
	_ = client.Close()
	<-done
	status, e := InspectTorrentSubslot(ctx, spool)
	if e != nil || status.Bytes != 4096 || status.Present != 1 {
		t.Fatalf("first fragment not retained %+v %v", status, e)
	}
}
func TestV80BatchAggregateStopsAtTwoSessionWireBudget(t *testing.T) {
	body := bytes.Repeat([]byte("B"), 16<<10)
	meta, stage, _ := v70Setup(t, body, 4096, 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	endpoint, done, stop := v74Server(t, meta.InfoHash, body, 2)
	defer stop()
	cfg := v74Config(16 << 10)
	const perSession = 68 + 11 + 13 + 4096
	cfg.MaxWireReceivedBytes = 2 * perSession
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	result, err := RunTorrentV1SinglePinnedBatch(ctx, endpoint, "127.0.0.1", stage, root, true, meta, cfg)
	if err != nil || result.NetworkBytes != 8192 || result.WireReceivedBytes != 2*perSession ||
		result.WireWrittenBytes != 2*(68+5+17) || result.Sessions != 2 ||
		result.SlotsCompleted != 2 || result.SlotsRemaining != 2 || result.Ready {
		t.Fatalf("aggregate socket cap overran or prematurely finished: %+v %v", result, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
func TestV80UnderHandshakeWireBudgetSkipsDial(t *testing.T) {
	data := bytes.Repeat([]byte("X"), 16<<10)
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
	cfg.MaxWireReceivedBytes = 67
	result, err := RunTorrentV1SinglePinnedBatch(context.Background(),
		listener.Addr().String(), "127.0.0.1", stage, root, true, meta, cfg)
	if err != nil || result.Sessions != 0 || result.WireReceivedBytes != 0 ||
		result.NetworkBytes != 0 || result.Ready {
		t.Fatalf("67-byte cap opened peer session: %+v %v", result, err)
	}
	tcp := listener.(*net.TCPListener)
	if err := tcp.SetDeadline(time.Now().Add(80 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	conn, e := listener.Accept()
	if conn != nil {
		_ = conn.Close()
		t.Fatal("unexpected TCP dial under handshake allowance")
	}
	var timeout net.Error
	if !errors.As(e, &timeout) || !timeout.Timeout() {
		t.Fatalf("unexpected accept error %v", e)
	}
}
func TestV80RejectInvalidRXLimitsBeforePeerNetwork(t *testing.T) {
	data := bytes.Repeat([]byte("L"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	for _, bad := range []int64{-1, MaxTorrentWireReadLimit + 1} {
		cfg := v72Config(1)
		cfg.MaxWireReadBytes = bad
		if _, err := RunTorrentV1SinglePeerSession(context.Background(), nil, meta, stage, spool, cfg); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid session wire cap %d: %v", bad, err)
		}
	}
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int64{-1, MaxTorrentWireReadLimit + 1} {
		cfg := v74Config(8192)
		cfg.MaxWireReceivedBytes = bad
		if _, err := RunTorrentV1SinglePinnedBatch(context.Background(),
			"127.0.0.1:1", "127.0.0.1", stage, root, true, meta, cfg); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid batch wire cap %d: %v", bad, err)
		}
	}
}
