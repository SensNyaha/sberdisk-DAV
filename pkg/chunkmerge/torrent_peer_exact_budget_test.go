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

func TestV77ShortTailActualBytesAllowed(t *testing.T) {
	all := append(bytes.Repeat([]byte("A"), 16<<10), bytes.Repeat([]byte("B"), 83)...)
	_, meta := torrentFixture(t, all)
	tail := all[16<<10:]
	stage := v69CustomStage(t, 16<<10, tail, 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	server := make(chan error, 1)
	go func() {
		peer, e := listener.Accept()
		if e != nil {
			server <- e
			return
		}
		defer peer.Close()
		var handshake [68]byte
		if _, e = io.ReadFull(peer, handshake[:]); e != nil {
			server <- e
			return
		}
		if e = WriteTorrentV1PeerHandshake(context.Background(), peer, meta.InfoHash, peerFixtureID()); e != nil {
			server <- e
			return
		}
		var interested [5]byte
		if _, e = io.ReadFull(peer, interested[:]); e != nil {
			server <- e
			return
		}
		if interested != [5]byte{0, 0, 0, 1, 2} {
			server <- ErrInvalid
			return
		}
		if _, e = peer.Write([]byte{0, 0, 0, 2, 5, 0x40, 0, 0, 0, 1, 1}); e != nil {
			server <- e
			return
		}
		var req [17]byte
		if _, e = io.ReadFull(peer, req[:]); e != nil {
			server <- e
			return
		}
		if req[4] != 6 || binary.BigEndian.Uint32(req[5:9]) != 1 ||
			binary.BigEndian.Uint32(req[9:13]) != 0 ||
			binary.BigEndian.Uint32(req[13:17]) != 83 {
			server <- ErrInvalid
			return
		}
		frame := make([]byte, 13+len(tail))
		binary.BigEndian.PutUint32(frame[:4], uint32(9+len(tail)))
		frame[4] = 7
		binary.BigEndian.PutUint32(frame[5:9], 1)
		copy(frame[13:], tail)
		_, e = peer.Write(frame)
		server <- e
	}()
	conf := TorrentPinnedBatchConfig{PieceIndex: 1, RequestBytes: 16 << 10,
		MaxNetworkBytes: 83, LocalPeerID: peerFixtureID()}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := RunTorrentV1SinglePinnedBatch(ctx, listener.Addr().String(),
		"127.0.0.1", stage, root, true, meta, conf)
	if err != nil || p.Sessions != 1 || p.NetworkBytes != 83 ||
		p.SlotsCompleted != 1 || !p.Ready {
		t.Fatalf("short final request failed: %+v %v", p, err)
	}
	if e := <-server; e != nil {
		t.Fatal(e)
	}
	if err := VerifyTorrentV1SparsePiece(ctx, meta, 1, stage); err != nil {
		t.Fatal(err)
	}
}

func TestV77BudgetCannotPartiallyRequestLargerFragment(t *testing.T) {
	data := bytes.Repeat([]byte("C"), 16<<10)
	_, meta := torrentFixture(t, data)
	stage := v69CustomStage(t, 0, data, 16<<10)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	conf := TorrentPinnedBatchConfig{PieceIndex: 0, RequestBytes: 16 << 10,
		MaxNetworkBytes: 1024, LocalPeerID: peerFixtureID()}
	p, err := RunTorrentV1SinglePinnedBatch(context.Background(),
		"127.0.0.1:1", "127.0.0.1", stage, root, true, meta, conf)
	if err != nil || p.Sessions != 0 || p.NetworkBytes != 0 ||
		p.SlotsRemaining != 1 || p.Ready {
		t.Fatalf("insufficient budget unexpectedly connected: %+v %v", p, err)
	}
}

func TestV77CompleteCrashSpoolNeedsNoNetworkBudget(t *testing.T) {
	data := bytes.Repeat([]byte("D"), 16<<10)
	_, meta := torrentFixture(t, data)
	stage := v69CustomStage(t, 0, data, 16<<10)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	spool := batchSpoolDir(root, 0)
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(context.Background(), meta, 0, stage, spool, 0, 16<<10); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(subslotFragmentPath(spool, 0), data, 0600); err != nil {
		t.Fatal(err)
	}
	conf := TorrentPinnedBatchConfig{PieceIndex: 0, RequestBytes: 16 << 10,
		MaxNetworkBytes: 1, LocalPeerID: peerFixtureID()}
	p, err := RunTorrentV1SinglePinnedBatch(context.Background(),
		"127.0.0.1:1", "127.0.0.1", stage, root, true, meta, conf)
	if err != nil || !p.Ready || p.NetworkBytes != 0 ||
		p.Sessions != 0 || p.SlotsCompleted != 1 {
		t.Fatalf("complete spool unexpectedly needed TCP: %+v %v", p, err)
	}
}

func TestV77CancellationBeforeNetwork(t *testing.T) {
	data := bytes.Repeat([]byte("E"), 16<<10)
	_, meta := torrentFixture(t, data)
	stage := v69CustomStage(t, 0, data, 16<<10)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	conf := TorrentPinnedBatchConfig{PieceIndex: 0, RequestBytes: 4096,
		MaxNetworkBytes: 83, LocalPeerID: peerFixtureID()}
	if _, err := RunTorrentV1SinglePinnedBatch(ctx,
		"127.0.0.1:1", "127.0.0.1", stage, root, true, meta, conf); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
}
