package chunkmerge

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"time"
)

const TorrentPeerMaxFrameBytes = int64(9 + DefaultTorrentPeerRequestBytes)
const TorrentPeerMaxControlFrames = 16
const torrentHandshakeBytes = 68
const torrentPeerProtocol = "BitTorrent protocol"
const torrentIOOverallTimeout = 30 * time.Second

func torrentIODeadline(ctx context.Context, limit time.Time) time.Time {
	next := time.Now().Add(250 * time.Millisecond)
	if limit.Before(next) {
		next = limit
	}
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(next) {
		next = deadline
	}
	return next
}
func peerReadFull(ctx context.Context, conn net.Conn, buf []byte) error {
	if conn == nil {
		return ErrInvalid
	}
	stop := time.Now().Add(torrentIOOverallTimeout)
	defer conn.SetReadDeadline(time.Time{})
	for len(buf) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !time.Now().Before(stop) {
			return ErrInvalid
		}
		if err := conn.SetReadDeadline(torrentIODeadline(ctx, stop)); err != nil {
			return err
		}
		n, err := conn.Read(buf)
		if n > 0 {
			buf = buf[n:]
		}
		if err != nil {
			var networkError net.Error
			if errors.As(err, &networkError) && networkError.Timeout() {
				if e := ctx.Err(); e != nil {
					return e
				}
				continue
			}
			return err
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
	return nil
}
func peerWriteFull(ctx context.Context, conn net.Conn, buf []byte) error {
	if conn == nil {
		return ErrInvalid
	}
	stop := time.Now().Add(torrentIOOverallTimeout)
	defer conn.SetWriteDeadline(time.Time{})
	for len(buf) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !time.Now().Before(stop) {
			return ErrInvalid
		}
		if err := conn.SetWriteDeadline(torrentIODeadline(ctx, stop)); err != nil {
			return err
		}
		n, err := conn.Write(buf)
		if n > 0 {
			buf = buf[n:]
		}
		if err != nil {
			var networkError net.Error
			if errors.As(err, &networkError) && networkError.Timeout() {
				if e := ctx.Err(); e != nil {
					return e
				}
				continue
			}
			return err
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
	return nil
}
func makeTorrentV1Handshake(infohash string, peerID [20]byte) ([torrentHandshakeBytes]byte, error) {
	var frame [torrentHandshakeBytes]byte
	if !validTorrentDigest(infohash, 20) {
		return frame, ErrInvalid
	}
	raw, err := hex.DecodeString(infohash)
	if err != nil {
		return frame, ErrInvalid
	}
	frame[0] = byte(len(torrentPeerProtocol))
	copy(frame[1:20], torrentPeerProtocol)
	// reserved capability bits remain zero in this minimal v1 adapter
	copy(frame[28:48], raw)
	copy(frame[48:68], peerID[:])
	return frame, nil
}

// WriteTorrentV1PeerHandshake only sends the standard fixed 68-byte
// handshake on an ALREADY AUTHORIZED net.Conn. It never dials peers.
func WriteTorrentV1PeerHandshake(ctx context.Context, conn net.Conn,
	infohash string, peerID [20]byte) error {
	frame, err := makeTorrentV1Handshake(infohash, peerID)
	if err != nil {
		return err
	}
	return peerWriteFull(ctx, conn, frame[:])
}

// ReadTorrentV1PeerHandshake checks exact v1 protocol header and infohash.
// Unknown optional reserved bits are not interpreted as extensions.
func ReadTorrentV1PeerHandshake(ctx context.Context, conn net.Conn,
	infohash string) ([20]byte, error) {
	var id [20]byte
	if !validTorrentDigest(infohash, 20) {
		return id, ErrInvalid
	}
	raw, err := hex.DecodeString(infohash)
	if err != nil {
		return id, ErrInvalid
	}
	var data [torrentHandshakeBytes]byte
	if err := peerReadFull(ctx, conn, data[:]); err != nil {
		return id, err
	}
	if data[0] != byte(len(torrentPeerProtocol)) ||
		string(data[1:20]) != torrentPeerProtocol ||
		subtle.ConstantTimeCompare(data[28:48], raw) != 1 {
		return id, ErrUnverified
	}
	copy(id[:], data[48:68])
	return id, nil
}
func WriteTorrentV1PeerRequest(ctx context.Context, conn net.Conn, r TorrentPeerRequest) error {
	frame, err := EncodeTorrentPeerRequest(r)
	if err != nil {
		return err
	}
	return peerWriteFull(ctx, conn, frame[:])
}

// ReadTorrentV1PeerPieceResponse reads at most sixteen bounded control
// frames and ONE piece response. Only a precisely matching outstanding
// request is accepted; unsolicited/wrong or oversized piece data is
// rejected BEFORE it can reach the stage writer.
func ReadTorrentV1PeerPieceResponse(ctx context.Context, conn net.Conn,
	expected TorrentPeerRequest) ([]byte, error) {
	if _, err := EncodeTorrentPeerRequest(expected); err != nil {
		return nil, err
	}
	for i := 0; i < TorrentPeerMaxControlFrames; i++ {
		var header [4]byte
		if err := peerReadFull(ctx, conn, header[:]); err != nil {
			return nil, err
		}
		length := int64(binary.BigEndian.Uint32(header[:]))
		if length == 0 {
			continue
		} // BitTorrent keepalive
		if length < 1 || length > TorrentPeerMaxFrameBytes {
			return nil, ErrInvalid
		}
		frame := make([]byte, int(length)) // hard cap 16393 bytes
		if err := peerReadFull(ctx, conn, frame); err != nil {
			return nil, err
		}
		switch frame[0] {
		case 1: // unchoke
			if length != 1 {
				return nil, ErrInvalid
			}
			continue
		case 4: // have
			if length != 5 {
				return nil, ErrInvalid
			}
			continue
		case 5: // bitfield (bounded, even if peer sends truncated)
			continue
		case 7: // piece
			if length < 10 {
				return nil, ErrInvalid
			}
			piece := int64(binary.BigEndian.Uint32(frame[1:5]))
			begin := int64(binary.BigEndian.Uint32(frame[5:9]))
			body := frame[9:]
			if piece != int64(expected.PieceIndex) || begin != expected.Begin ||
				int64(len(body)) != expected.Length {
				return nil, ErrUnverified
			}
			return body, nil
		default:
			// Choke, unsolicited requests and extensions are not silently
			// skipped: the caller must manage peer state explicitly.
			return nil, ErrInvalid
		}
	}
	return nil, ErrInvalid
}

func ReceiveTorrentV1SinglePeerPiece(ctx context.Context, conn net.Conn,
	meta TorrentV1SingleFile, piece int, stageDir, subslotDir string,
	slot int, requestBytes int64, req TorrentPeerRequest) (TorrentSubslotProgress, error) {
	if req.PieceIndex != piece || req.SparseBlockIndex != slot {
		return TorrentSubslotProgress{}, ErrInvalid
	}
	body, err := ReadTorrentV1PeerPieceResponse(ctx, conn, req)
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	return PutTorrentV1SinglePeerFragment(ctx, meta, piece, stageDir, subslotDir,
		slot, requestBytes, req.Begin, body)
}
func ReceiveTorrentV1MultiPeerPiece(ctx context.Context, conn net.Conn,
	meta TorrentV1MultiFile, piece int, stageDir, subslotDir string,
	slot int, requestBytes int64, req TorrentPeerRequest) (TorrentSubslotProgress, error) {
	if req.PieceIndex != piece || req.SparseBlockIndex != slot {
		return TorrentSubslotProgress{}, ErrInvalid
	}
	body, err := ReadTorrentV1PeerPieceResponse(ctx, conn, req)
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	return PutTorrentV1MultiPeerFragment(ctx, meta, piece, stageDir, subslotDir,
		slot, requestBytes, req.Begin, body)
}
