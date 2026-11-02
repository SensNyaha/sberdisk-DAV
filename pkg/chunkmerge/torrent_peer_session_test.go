package chunkmerge

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A loopback-only mock peer reads the real handshake/interested/request
// frames on a TCP socket. There are no tracker requests or public peers.
func serveV72Peer(conn net.Conn, infohash string, body []byte, expected int, kind string) error {
	defer conn.Close()
	var handshake [68]byte
	if _, err := io.ReadFull(conn, handshake[:]); err != nil {
		return err
	}
	if handshake[0] != 19 || string(handshake[1:20]) != "BitTorrent protocol" {
		return ErrInvalid
	}
	if err := WriteTorrentV1PeerHandshake(context.Background(), conn, infohash, peerFixtureID()); err != nil {
		return err
	}
	var interested [5]byte
	if _, err := io.ReadFull(conn, interested[:]); err != nil {
		return err
	}
	if interested != [5]byte{0, 0, 0, 1, 2} {
		return ErrInvalid
	}
	var controls []byte
	switch kind {
	case "unavailable":
		controls = []byte{0, 0, 0, 2, 5, 0, 0, 0, 0, 1, 1}
	case "badbitfield":
		controls = []byte{0, 0, 0, 2, 5, 0x81, 0, 0, 0, 1, 1}
	case "have":
		controls = []byte{0, 0, 0, 5, 4, 0, 0, 0, 0, 0, 0, 0, 1, 1}
	default:
		controls = []byte{0, 0, 0, 2, 5, 0x80, 0, 0, 0, 1, 1}
	}
	if _, err := conn.Write(controls); err != nil {
		return err
	}
	if kind == "unavailable" || kind == "badbitfield" {
		// Keep socket open until test cancellation so no false positive
		// from EOF before the peer availability decision.
		time.Sleep(400 * time.Millisecond)
		return nil
	}
	for i := 0; i < expected; i++ {
		var wire [17]byte
		if _, err := io.ReadFull(conn, wire[:]); err != nil {
			return err
		}
		if binary.BigEndian.Uint32(wire[:4]) != 13 || wire[4] != 6 ||
			binary.BigEndian.Uint32(wire[5:9]) != 0 {
			return ErrInvalid
		}
		begin := int(binary.BigEndian.Uint32(wire[9:13]))
		size := int(binary.BigEndian.Uint32(wire[13:17]))
		if size <= 0 || begin < 0 || begin+size > len(body) {
			return ErrInvalid
		}
		req := TorrentPeerRequest{PieceIndex: 0, Begin: int64(begin), Length: int64(size)}
		if err := writeLoopbackPiece(conn, req, body[begin:begin+size]); err != nil {
			return err
		}
	}
	return nil
}
func dialV72Local(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	client, err := net.DialTimeout("tcp", listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	server, err := listener.Accept()
	if err != nil {
		_ = client.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	return client, server
}
func v72Config(limit int) TorrentPeerSessionConfig {
	return TorrentPeerSessionConfig{PieceIndex: 0, SlotIndex: 0,
		RequestBytes: 4096, MaxRequests: limit, LocalPeerID: peerFixtureID()}
}
func TestV72LocalTCPResumesOnlyMissingFragmentsAcrossSessions(t *testing.T) {
	data := bytes.Repeat([]byte("Z"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	// First fragment was already durably persisted by a previous process.
	if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096, 0, data[:4096]); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	client, server := dialV72Local(t)
	peerErr := make(chan error, 1)
	go func() { peerErr <- serveV72Peer(server, meta.InfoHash, data, 2, "bitfield") }()
	first, err := RunTorrentV1SinglePeerSession(ctx, client, meta, stage, spool, v72Config(2))
	if err != nil || first.Requested != 2 || first.RemainingFragments != 1 ||
		first.ReceivedBytes != 8192 || first.StageReady {
		t.Fatalf("first bounded peer session incorrect: %+v %v", first, err)
	}
	if e := <-peerErr; e != nil {
		t.Fatal(e)
	}
	_ = client.Close()
	client2, server2 := dialV72Local(t)
	go func() { peerErr <- serveV72Peer(server2, meta.InfoHash, data, 1, "have") }()
	second, err := RunTorrentV1SinglePeerSession(ctx, client2, meta, stage, spool, v72Config(2))
	if err != nil || second.Requested != 1 || second.RemainingFragments != 0 ||
		!second.SubslotComplete || !second.StageReady {
		t.Fatalf("resumed session didn't complete trusted piece: %+v %v", second, err)
	}
	if e := <-peerErr; e != nil {
		t.Fatal(e)
	}
	if err := VerifyTorrentV1SparsePiece(ctx, meta, 0, stage); err != nil {
		t.Fatal(err)
	}
	// With no missing bytes, promotion is idempotent and no socket needed.
	recovered, err := RunTorrentV1SinglePeerSession(ctx, nil, meta, stage, spool, v72Config(2))
	if err != nil || recovered.Requested != 0 || !recovered.StageReady {
		t.Fatalf("verified stage needs no peer: %+v %v", recovered, err)
	}
}
func TestV72MultiFilePeerSessionLoopback(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	piece := all[:16<<10]
	stage := v69CustomStage(t, 0, piece, 16<<10)
	spool := filepath.Join(t.TempDir(), "private-multi-subslot")
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1MultiSubslot(context.Background(), meta, 0, stage, spool, 0, 4096); err != nil {
		t.Fatal(err)
	}
	// Multi-file torrent has 3 pieces; bitfield length is 1 byte.
	client, server := dialV72Local(t)
	peerErr := make(chan error, 1)
	go func() { peerErr <- serveV72Peer(server, meta.InfoHash, piece, 4, "bitfield") }()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	state, err := RunTorrentV1MultiPeerSession(ctx, client, meta, stage, spool, v72Config(4))
	if err != nil || !state.StageReady || state.ReceivedBytes != 16<<10 {
		t.Fatalf("cross-file network test failed: %+v %v", state, err)
	}
	if e := <-peerErr; e != nil {
		t.Fatal(e)
	}
}
func TestV72RejectUnavailablePeerAndInvalidBitfieldWithoutStageWrites(t *testing.T) {
	data := bytes.Repeat([]byte("P"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	for _, kind := range []string{"unavailable", "badbitfield"} {
		t.Run(kind, func(t *testing.T) {
			client, server := dialV72Local(t)
			peerErr := make(chan error, 1)
			go func() { peerErr <- serveV72Peer(server, meta.InfoHash, data, 0, kind) }()
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
			result, err := RunTorrentV1SinglePeerSession(ctx, client, meta, stage, spool, v72Config(4))
			cancel()
			if err == nil || result.Requested != 0 {
				t.Fatalf("unsafe peer considered available: %+v %v", result, err)
			}
			if kind == "badbitfield" && !errors.Is(err, ErrInvalid) {
				t.Fatalf("invalid bitfield padding accepted: %v", err)
			}
			_ = client.Close() // unblock a peer still writing rejected control frames
			if e := <-peerErr; e != nil && !errors.Is(e, net.ErrClosed) {
				t.Fatal(e)
			}
			status, e := InspectTorrentSubslot(context.Background(), spool)
			if e != nil || status.Present != 0 {
				t.Fatalf("unsafe peer wrote local fragments %+v %v", status, e)
			}
		})
	}
}
func TestV72RejectInvalidConfigAndCancellationBeforeIO(t *testing.T) {
	data := bytes.Repeat([]byte("K"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	for _, c := range []TorrentPeerSessionConfig{
		{PieceIndex: 0, SlotIndex: 0, RequestBytes: 4096, MaxRequests: 0},
		{PieceIndex: 0, SlotIndex: 0, RequestBytes: 4096, MaxRequests: 65},
		{PieceIndex: 0, SlotIndex: 0, RequestBytes: 7000, MaxRequests: 1},
		{PieceIndex: 0, SlotIndex: 1, RequestBytes: 4096, MaxRequests: 1},
	} {
		if _, err := RunTorrentV1SinglePeerSession(context.Background(), nil, meta, stage, spool, c); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad config accepted: %+v %v", c, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RunTorrentV1SinglePeerSession(ctx, nil, meta, stage, spool, v72Config(2)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored: %v", err)
	}
}
