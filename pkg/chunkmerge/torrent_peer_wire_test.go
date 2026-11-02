package chunkmerge

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func peerFixtureID() [20]byte {
	var id [20]byte
	copy(id[:], "-GO-SBERDISK-LAB-001")
	return id
}
func writeLoopbackPiece(conn net.Conn, r TorrentPeerRequest, data []byte) error {
	if len(data) != int(r.Length) {
		return ErrInvalid
	}
	frame := make([]byte, 4+9+len(data))
	binary.BigEndian.PutUint32(frame[:4], uint32(9+len(data)))
	frame[4] = 7
	binary.BigEndian.PutUint32(frame[5:9], uint32(r.PieceIndex))
	binary.BigEndian.PutUint32(frame[9:13], uint32(r.Begin))
	copy(frame[13:], data)
	_, err := conn.Write(frame)
	return err
}
func TestV71ActualNetPipeSinglePieceEndToEnd(t *testing.T) {
	payload := bytes.Repeat([]byte("W"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 4096)
	plan, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage, 4096, 16)
	if err != nil || len(plan.Requests) != 4 {
		t.Fatalf("bad queue %+v %v", plan, err)
	}
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	serverErrors := make(chan error, 1)
	go func() {
		if e := WriteTorrentV1PeerHandshake(context.Background(), server, meta.InfoHash, peerFixtureID()); e != nil {
			serverErrors <- e
			return
		}
		for i, req := range plan.Requests {
			var wire [17]byte
			if _, e := io.ReadFull(server, wire[:]); e != nil {
				serverErrors <- e
				return
			}
			if wire[4] != 6 || binary.BigEndian.Uint32(wire[5:9]) != uint32(req.PieceIndex) ||
				binary.BigEndian.Uint32(wire[9:13]) != uint32(req.Begin) ||
				binary.BigEndian.Uint32(wire[13:17]) != uint32(req.Length) {
				serverErrors <- fmt.Errorf("outbound request differs from plan")
				return
			}
			if i == 0 {
				var unchoke [5]byte
				binary.BigEndian.PutUint32(unchoke[:4], 1)
				unchoke[4] = 1
				if _, e := server.Write(unchoke[:]); e != nil {
					serverErrors <- e
					return
				}
			}
			at := int(req.Begin)
			if e := writeLoopbackPiece(server, req, payload[at:at+int(req.Length)]); e != nil {
				serverErrors <- e
				return
			}
		}
		serverErrors <- nil
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	id, err := ReadTorrentV1PeerHandshake(ctx, client, meta.InfoHash)
	if err != nil || id != peerFixtureID() {
		t.Fatalf("handshake failed %v %x", err, id)
	}
	for i, req := range plan.Requests {
		if err := WriteTorrentV1PeerRequest(ctx, client, req); err != nil {
			t.Fatal(err)
		}
		state, err := ReceiveTorrentV1SinglePeerPiece(ctx, client, meta, 0, stage, spool, 0, 4096, req)
		if err != nil {
			t.Fatalf("peer frame %d: %v", i, err)
		}
		if i == 3 && !state.StageReady {
			t.Fatalf("all peer pieces received but not doubly verified: %+v", state)
		}
	}
	if err := <-serverErrors; err != nil {
		t.Fatal(err)
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 0, stage); err != nil {
		t.Fatal(err)
	}
	done, err := PlanTorrentV1SinglePeerRequests(context.Background(), meta, 0, stage, 4096, 4)
	if err != nil || !done.Ready || done.PendingCount != 0 {
		t.Fatalf("completed stage scheduled again %+v %v", done, err)
	}
}
func TestV71NetPipeMultiFileCrossBoundary(t *testing.T) {
	_, meta, global := multiTorrentFixture(t)
	payload := global[:16<<10]
	stage := v69CustomStage(t, 0, payload, 16<<10)
	spool := filepath.Join(t.TempDir(), "peer-spool")
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1MultiSubslot(context.Background(), meta, 0, stage, spool, 0, 4096); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanTorrentV1MultiPeerRequests(context.Background(), meta, 0, stage, 4096, 16)
	if err != nil {
		t.Fatal(err)
	}
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	serverErr := make(chan error, 1)
	go func() {
		for _, req := range plan.Requests {
			var requestWire [17]byte
			if _, e := io.ReadFull(server, requestWire[:]); e != nil {
				serverErr <- e
				return
			}
			at := int(req.Begin)
			if e := writeLoopbackPiece(server, req, payload[at:at+int(req.Length)]); e != nil {
				serverErr <- e
				return
			}
		}
		serverErr <- nil
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, req := range plan.Requests {
		if err := WriteTorrentV1PeerRequest(ctx, client, req); err != nil {
			t.Fatal(err)
		}
		if _, err := ReceiveTorrentV1MultiPeerPiece(ctx, client, meta, 0, stage, spool, 0, 4096, req); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
	if p, err := InspectSparseStage(context.Background(), stage); err != nil || !p.Ready {
		t.Fatalf("global crossing piece not ready %+v %v", p, err)
	}
}
func TestV71RejectSpoofedPeerFramesWithoutWritingStage(t *testing.T) {
	payload := bytes.Repeat([]byte("F"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 4096)
	req := TorrentPeerRequest{PieceIndex: 0, Begin: 0, Length: 4096, SparseBlockIndex: 0, BlockOffset: 0}
	cases := []struct {
		name  string
		frame []byte
		want  error
	}{
		{"wrong piece index", func() []byte {
			b := make([]byte, 4+9+4096)
			binary.BigEndian.PutUint32(b[:4], 9+4096)
			b[4] = 7
			binary.BigEndian.PutUint32(b[5:9], 1)
			copy(b[13:], payload[:4096])
			return b
		}(), ErrUnverified},
		{"wrong piece offset", func() []byte {
			b := make([]byte, 4+9+4096)
			binary.BigEndian.PutUint32(b[:4], 9+4096)
			b[4] = 7
			binary.BigEndian.PutUint32(b[9:13], 4096)
			copy(b[13:], payload[:4096])
			return b
		}(), ErrUnverified},
		{"oversized prefix", []byte{0xff, 0xff, 0xff, 0xff}, ErrInvalid},
		{"unrelated request", []byte{0, 0, 0, 1, 6}, ErrInvalid},
		{"choke", []byte{0, 0, 0, 1, 0}, ErrInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, server := net.Pipe()
			writer := make(chan error, 1)
			go func() {
				_, err := server.Write(tc.frame)
				writer <- err
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_, err := ReceiveTorrentV1SinglePeerPiece(ctx, client, meta, 0, stage, spool, 0, 4096, req)
			cancel()
			_ = client.Close()
			_ = server.Close()
			if !errors.Is(err, tc.want) {
				t.Fatalf("spoofed frame accepted: %v", err)
			}
			<-writer
			state, e := InspectTorrentSubslot(context.Background(), spool)
			if e != nil || state.Present != 0 {
				t.Fatalf("spoofed peer data committed %+v %v", state, e)
			}
		})
	}
}
func TestV71HandshakeWrongInfohashAndCancelledRead(t *testing.T) {
	client, server := net.Pipe()
	done := make(chan error, 1)
	var id = peerFixtureID()
	go func() {
		done <- WriteTorrentV1PeerHandshake(context.Background(), server,
			"1111111111111111111111111111111111111111", id)
	}()
	_, err := ReadTorrentV1PeerHandshake(context.Background(), client,
		"2222222222222222222222222222222222222222")
	if !errors.Is(err, ErrUnverified) {
		t.Fatalf("foreign infohash accepted %v", err)
	}
	_ = client.Close()
	_ = server.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c, s := net.Pipe()
	defer c.Close()
	defer s.Close()
	if _, err := ReadTorrentV1PeerHandshake(ctx, c, "1111111111111111111111111111111111111111"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel ignored %v", err)
	}
}
