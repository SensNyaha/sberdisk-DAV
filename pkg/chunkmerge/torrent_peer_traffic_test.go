package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestV79ExactWireTrafficOnSuccessfulPeerSession(t *testing.T) {
	payload := bytes.Repeat([]byte("Z"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 4096)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	completed := make(chan error, 1)
	go func() { completed <- serveV72Peer(server, meta.InfoHash, payload, 4, "bitfield") }()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	result, err := RunTorrentV1SinglePeerSession(ctx, client, meta, stage, spool, v72Config(4))
	if err != nil {
		t.Fatal(err)
	}
	if err := <-completed; err != nil {
		t.Fatal(err)
	}
	const recv = 68 + 11 + 4*(4+9+4096) // handshake, controls, 4 piece frames
	const sent = 68 + 5 + 4*17          // handshake, interested, requests
	if result.WireReceivedBytes != recv || result.WireWrittenBytes != sent ||
		result.ReceivedBytes != 16<<10 || result.Requested != 4 || !result.StageReady {
		t.Fatalf("wire bytes missed handshakes/headers: %+v expected RX=%d TX=%d", result, recv, sent)
	}
}
func TestV79HandshakeFailureStillCountsTraffic(t *testing.T) {
	payload := bytes.Repeat([]byte("W"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 4096)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	errorsFromPeer := make(chan error, 1)
	go func() {
		var original [68]byte
		if _, err := io.ReadFull(server, original[:]); err != nil {
			errorsFromPeer <- err
			return
		}
		errorsFromPeer <- WriteTorrentV1PeerHandshake(context.Background(), server,
			strings.Repeat("f", 40), peerFixtureID())
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := RunTorrentV1SinglePeerSession(ctx, client, meta, stage, spool, v72Config(4))
	if !errors.Is(err, ErrUnverified) {
		t.Fatalf("wrong infohash handshake unexpectedly accepted %v", err)
	}
	if result.WireReceivedBytes != 68 || result.WireWrittenBytes != 68 ||
		result.ReceivedBytes != 0 || result.Requested != 0 {
		t.Fatalf("failed handshake traffic not reported %+v", result)
	}
	if e := <-errorsFromPeer; e != nil {
		t.Fatal(e)
	}
}
func TestV79PinnedBatchAggregatesFullTCPFraming(t *testing.T) {
	payload := bytes.Repeat([]byte("A"), 16<<10)
	meta, stage, _ := v70Setup(t, payload, 4096, 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	peer, finished, stop := v74Server(t, meta.InfoHash, payload, 4)
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	p, err := RunTorrentV1SinglePinnedBatch(ctx, peer, "127.0.0.1", stage, root,
		true, meta, v74Config(16<<10))
	if err != nil || !p.Ready || p.Sessions != 4 || p.NetworkBytes != 16<<10 {
		t.Fatalf("batch not completed %+v %v", p, err)
	}
	if e := <-finished; e != nil {
		t.Fatal(e)
	}
	const receivedPerSession = 68 + 11 + (4 + 9 + 4096)
	const writtenPerSession = 68 + 5 + 17
	if p.WireReceivedBytes != 4*receivedPerSession ||
		p.WireWrittenBytes != 4*writtenPerSession {
		t.Fatalf("wire batch totals wrong: %+v", p)
	}
}
func TestV79OfflinePromotionHasZeroWireTraffic(t *testing.T) {
	data := bytes.Repeat([]byte("B"), 16<<10)
	meta, stage, spool := v70Setup(t, data, 16<<10, 4096)
	for _, at := range []int64{0, 4096, 8192, 12288} {
		if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096,
			at, data[at:at+4096]); err != nil {
			t.Fatal(err)
		}
	}
	got, err := RunTorrentV1SinglePeerSession(context.Background(), nil, meta, stage, spool, v72Config(4))
	if err != nil || !got.StageReady || got.WireReceivedBytes != 0 ||
		got.WireWrittenBytes != 0 {
		t.Fatalf("offline path counted network %+v %v", got, err)
	}
}

func TestV79InterruptedBatchPreservesTrafficMetricsAndStageFragments(t *testing.T) {
	payload := bytes.Repeat([]byte("I"), 16<<10)
	meta, stage, _ := v70Setup(t, payload, 16<<10, 4096)
	root := filepath.Join(t.TempDir(), "private-batch")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	peer, done, stop := v74Server(t, meta.InfoHash, payload, 1)
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	report, err := RunTorrentV1SinglePinnedBatch(ctx, peer, "127.0.0.1", stage, root,
		true, meta, v74Config(16<<10))
	if err == nil {
		t.Fatalf("peer stopped early without session error: %+v", report)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if report.NetworkBytes != 4096 || report.Sessions != 1 ||
		report.WireReceivedBytes != 68+11+4+9+4096 ||
		report.WireWrittenBytes < 68+5+17 || report.Ready {
		t.Fatalf("partial session traffic lost: %+v err=%v", report, err)
	}
	status, e := InspectTorrentSubslot(ctx, batchSpoolDir(root, 0))
	if e != nil || status.Present != 1 || status.Bytes != 4096 {
		t.Fatalf("successfully received fragment not durable %+v %v", status, e)
	}
}
