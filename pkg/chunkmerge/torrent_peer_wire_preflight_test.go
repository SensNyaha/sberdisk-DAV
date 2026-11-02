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

func TestV81MinimumOneResponseWireBudgetAvoidsUnnecessaryDial(t *testing.T) {
	body := bytes.Repeat([]byte("V"), 16<<10)
	meta, stage, _ := v70Setup(t, body, 4096, 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	listen, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := v74Config(16 << 10)
	const minimum = int64(68 + 11 + 13 + 4096)
	cfg.MaxWireReceivedBytes = minimum - 1
	plan, err := RunTorrentV1SinglePinnedBatch(context.Background(), listen.Addr().String(),
		"127.0.0.1", stage, root, true, meta, cfg)
	if err != nil || plan.Sessions != 0 || plan.NetworkBytes != 0 ||
		plan.WireReceivedBytes != 0 || plan.Ready {
		t.Fatalf("under minimum peer cost still dialed: %+v %v", plan, err)
	}
	l := listen.(*net.TCPListener)
	if err := l.SetDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	conn, err := listen.Accept()
	if conn != nil {
		_ = conn.Close()
		t.Fatal("preflight did not suppress network dial")
	}
	var neterr net.Error
	if !errors.As(err, &neterr) || !neterr.Timeout() {
		t.Fatalf("accept: %v", err)
	}
	_ = listen.Close()
	endpoint, done, closePeer := v74Server(t, meta.InfoHash, body, 1)
	defer closePeer()
	cfg.MaxWireReceivedBytes = minimum
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := RunTorrentV1SinglePinnedBatch(ctx, endpoint, "127.0.0.1", stage, root, true, meta, cfg)
	if err != nil || got.Sessions != 1 || got.NetworkBytes != 4096 ||
		got.WireReceivedBytes != minimum || got.SlotsCompleted != 1 ||
		got.SlotsRemaining != 3 || got.Ready {
		t.Fatalf("minimum exact full peer exchange failed %+v %v", got, err)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
func TestV81ShortFinal83ByteRequiresOnlyFullMinimumWireFrame(t *testing.T) {
	all := append(bytes.Repeat([]byte("A"), 16<<10), bytes.Repeat([]byte("Z"), 83)...)
	_, meta := torrentFixture(t, all)
	stage := v69CustomStage(t, 16<<10, all[16<<10:], 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	listen, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	const need = int64(68 + 11 + 13 + 83)
	cfg := TorrentPinnedBatchConfig{
		PieceIndex: 1, RequestBytes: 16 << 10,
		MaxNetworkBytes: 83, MaxWireReceivedBytes: need - 1,
		LocalPeerID: peerFixtureID(),
	}
	stop, err := RunTorrentV1SinglePinnedBatch(context.Background(), listen.Addr().String(),
		"127.0.0.1", stage, root, true, meta, cfg)
	if err != nil || stop.Sessions != 0 || stop.NetworkBytes != 0 || stop.Ready {
		t.Fatalf("cap under 83-byte piece wire floor was used %+v %v", stop, err)
	}
	tcp := listen.(*net.TCPListener)
	if err := tcp.SetDeadline(time.Now().Add(80 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	conn, err := listen.Accept()
	if conn != nil {
		_ = conn.Close()
		t.Fatal("short-piece underfloor dialed")
	}
	var neterr net.Error
	if !errors.As(err, &neterr) || !neterr.Timeout() {
		t.Fatalf("accept %v", err)
	}
	_ = listen.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		peer, e := listener.Accept()
		if e != nil {
			done <- e
			return
		}
		defer peer.Close()
		var handshake [68]byte
		if _, e = io.ReadFull(peer, handshake[:]); e != nil {
			done <- e
			return
		}
		if e = WriteTorrentV1PeerHandshake(context.Background(), peer, meta.InfoHash, peerFixtureID()); e != nil {
			done <- e
			return
		}
		var interested [5]byte
		if _, e = io.ReadFull(peer, interested[:]); e != nil {
			done <- e
			return
		}
		if interested != [5]byte{0, 0, 0, 1, 2} {
			done <- ErrInvalid
			return
		}
		if _, e = peer.Write([]byte{0, 0, 0, 2, 5, 0x40, 0, 0, 0, 1, 1}); e != nil {
			done <- e
			return
		}
		var request [17]byte
		if _, e = io.ReadFull(peer, request[:]); e != nil {
			done <- e
			return
		}
		if request[4] != 6 || binary.BigEndian.Uint32(request[5:9]) != 1 ||
			binary.BigEndian.Uint32(request[9:13]) != 0 ||
			binary.BigEndian.Uint32(request[13:17]) != 83 {
			done <- ErrInvalid
			return
		}
		frame := make([]byte, 13+83)
		binary.BigEndian.PutUint32(frame[:4], 9+83)
		frame[4] = 7
		binary.BigEndian.PutUint32(frame[5:9], 1)
		copy(frame[13:], all[16<<10:])
		_, e = peer.Write(frame)
		done <- e
	}()
	cfg.MaxWireReceivedBytes = need
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := RunTorrentV1SinglePinnedBatch(ctx, listener.Addr().String(), "127.0.0.1",
		stage, root, true, meta, cfg)
	if err != nil || !got.Ready || got.Sessions != 1 ||
		got.NetworkBytes != 83 || got.WireReceivedBytes != need {
		t.Fatalf("short piece with exact minimum wire cap failed %+v %v", got, err)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
