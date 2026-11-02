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

func TestV73RejectUnapprovedAndAmbiguousPeerTargets(t *testing.T) {
	cases := []struct {
		name, endpoint, allow string
		approve               bool
	}{
		{"no approval", "127.0.0.1:12345", "127.0.0.1", false},
		{"hostname forbidden", "localhost:12345", "127.0.0.1", true},
		{"DNS name forbidden", "example.org:80", "127.0.0.1", true},
		{"IP mismatch", "127.0.0.1:12345", "127.0.0.2", true},
		{"wildcard allow forbidden", "127.0.0.1:12345", "0.0.0.0/0", true},
		{"port zero", "127.0.0.1:0", "127.0.0.1", true},
		{"wildcard bind", "0.0.0.0:12345", "0.0.0.0", true},
		{"broadcast", "255.255.255.255:12345", "255.255.255.255", true},
		{"multicast", "224.0.0.1:12345", "224.0.0.1", true},
		{"mapped IPv6", "[::ffff:127.0.0.1]:12345", "::ffff:127.0.0.1", true},
		{"IPv6 zone", "[fe80::1%eth0]:12345", "fe80::1%eth0", true},
		{"IPv6 link local", "[fe80::1]:12345", "fe80::1", true},
		{"empty address", "", "127.0.0.1", true},
		{"missing permission pin", "127.0.0.1:12345", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if address, err := ValidateAuthorizedTorrentPeerAddress(tc.endpoint, tc.allow, tc.approve); !errors.Is(err, ErrInvalid) {
				t.Fatalf("unsafe endpoint accepted: %q %v", address, err)
			}
		})
	}
	for _, tc := range []struct{ a, allowed string }{
		{"127.0.0.1:7777", "127.0.0.1"},
		{"[::1]:7777", "::1"},
		{"192.168.1.12:4000", "192.168.1.12"},
	} {
		if got, err := ValidateAuthorizedTorrentPeerAddress(tc.a, tc.allowed, true); err != nil || got != tc.a {
			t.Fatalf("explicitly pinned peer rejected %q %v", got, err)
		}
	}
}

func TestV73AuthorizedLocalTCPDialAndVerifiedStage(t *testing.T) {
	payload := bytes.Repeat([]byte("V"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 4096)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	peerErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			peerErr <- err
			return
		}
		peerErr <- serveV72Peer(conn, meta.InfoHash, payload, 4, "bitfield")
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := ConnectTorrentV1SinglePeer(ctx, listener.Addr().String(), "127.0.0.1",
		true, meta, stage, spool, v72Config(4))
	if err != nil || !got.StageReady || got.Requested != 4 || got.ReceivedBytes != 16<<10 {
		t.Fatalf("local TCP outbound download failed: %+v %v", got, err)
	}
	if err := <-peerErr; err != nil {
		t.Fatal(err)
	}
	if err := VerifyTorrentV1SparsePiece(ctx, meta, 0, stage); err != nil {
		t.Fatal(err)
	}
}
func TestV73AuthorizedLocalTCPDialMultiFile(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	piece := all[:16<<10]
	stage := v69CustomStage(t, 0, piece, 16<<10)
	spool := filepath.Join(t.TempDir(), "private-multi-spool")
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
	peerErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			peerErr <- err
			return
		}
		peerErr <- serveV72Peer(conn, meta.InfoHash, piece, 4, "bitfield")
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := ConnectTorrentV1MultiPeer(ctx, listener.Addr().String(), "127.0.0.1",
		true, meta, stage, spool, v72Config(4))
	if err != nil || !got.StageReady || got.Requested != 4 || got.ReceivedBytes != 16<<10 {
		t.Fatalf("local multifile TCP download failed: %+v %v", got, err)
	}
	if err := <-peerErr; err != nil {
		t.Fatal(err)
	}
}
func TestV73NoNetworkWithoutPermissionAndCancelledDial(t *testing.T) {
	payload := bytes.Repeat([]byte("G"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 4096)
	if _, err := ConnectTorrentV1SinglePeer(context.Background(), "127.0.0.1:1", "127.0.0.1",
		false, meta, stage, spool, v72Config(4)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unapproved dial did not fail closed: %v", err)
	}
	if _, err := ConnectTorrentV1SinglePeer(context.Background(), "localhost:9999", "127.0.0.1",
		true, meta, stage, spool, v72Config(4)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("DNS endpoint bypassed literal-IP pin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DialAuthorizedTorrentPeer(ctx, "127.0.0.1:12345", "127.0.0.1", true); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled dial was not rejected before network: %v", err)
	}
	p, err := InspectTorrentSubslot(context.Background(), spool)
	if err != nil || p.Present != 0 {
		t.Fatalf("failed requests changed local stage: %+v %v", p, err)
	}
}

func TestV73CompletedSpoolSkipsEvenAuthorizedNetworkDial(t *testing.T) {
	payload := bytes.Repeat([]byte("S"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 4096)
	for i := 0; i < 4; i++ {
		at := int64(i) * 4096
		_, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0,
			stage, spool, 0, 4096, at, payload[at:at+4096])
		if err != nil {
			t.Fatal(err)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := ConnectTorrentV1SinglePeer(ctx, listener.Addr().String(), "127.0.0.1",
		true, meta, stage, spool, v72Config(4))
	if err != nil || result.Requested != 0 || !result.StageReady {
		t.Fatalf("complete spool should reverify without dial: %+v %v", result, err)
	}
	tcp := listener.(*net.TCPListener)
	if err := tcp.SetDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	conn, err := listener.Accept()
	if conn != nil {
		_ = conn.Close()
		t.Fatal("unnecessary dial occurred after verified completion")
	}
	var timeout net.Error
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("unexpected accept result: %v", err)
	}
}
