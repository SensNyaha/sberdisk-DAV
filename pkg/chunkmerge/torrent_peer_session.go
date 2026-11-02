package chunkmerge

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
)

// TorrentPeerSessionConfig limits one peer session to at most 64
// sequential requests against one already initialized local subslot.
// It NEVER creates a TCP connection or chooses a public peer.
type TorrentPeerSessionConfig struct {
	PieceIndex        int
	SlotIndex         int
	RequestBytes      int64
	MaxRequests       int
	MaxWireReadBytes  int64 // 0: legacy unbounded Go API; CLI always positive
	MaxWireWriteBytes int64 // 0: legacy unbounded Go API; CLI always positive
	LocalPeerID       [20]byte
}

type TorrentPeerSessionResult struct {
	RemotePeerID       [20]byte
	Requested          int
	ReceivedBytes      int64
	WireReceivedBytes  int64
	WireWrittenBytes   int64
	RemainingFragments int
	SubslotComplete    bool
	StageReady         bool
}

const MaxTorrentPeerSessionBatch = 64
const MaxTorrentPeerSessionControlFrames = 32

func validateTorrentPeerSessionConfig(c TorrentPeerSessionConfig) error {
	if c.PieceIndex < 0 || c.SlotIndex < 0 || c.MaxRequests <= 0 ||
		c.MaxRequests > MaxTorrentPeerSessionBatch ||
		c.RequestBytes < 1024 || c.RequestBytes > DefaultTorrentPeerRequestBytes ||
		c.RequestBytes%1024 != 0 || c.MaxWireReadBytes < 0 ||
		c.MaxWireReadBytes > MaxTorrentWireReadLimit ||
		c.MaxWireWriteBytes < 0 || c.MaxWireWriteBytes > MaxTorrentWireWriteLimit {
		return ErrInvalid
	}
	return nil
}

// planTorrentSubslotMissing takes a lock-protected local snapshot and
// refuses changed stage/torrent metadata. Completed local fragments are
// NEVER requested again. It is not a multi-process reservation.
func planTorrentSubslotMissing(ctx context.Context, ref torrentReceiptExpected,
	stageDir, subslotDir string, conf TorrentPeerSessionConfig) ([]TorrentPeerRequest, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if err := requirePrivateSubslotDir(subslotDir); err != nil {
		return nil, 0, err
	}
	guard, err := AcquireManifestLock(subslotGuard(subslotDir))
	if err != nil {
		return nil, 0, err
	}
	defer guard.Close()
	spec, err := verifySubslotSpec(ctx, subslotDir, stageDir, ref, conf.SlotIndex, conf.RequestBytes)
	if err != nil {
		return nil, 0, err
	}
	progress, err := inspectSubslotLocked(ctx, subslotDir, spec)
	if err != nil {
		return nil, 0, err
	}
	var pending []TorrentPeerRequest
	for i := 0; i < progress.Total; i++ {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		path := subslotFragmentPath(subslotDir, i)
		// inspectSubslotLocked already checks all existing file types and
		// lengths while this same OS guard remains held.
		_, err := safeReadSubslotFragment(path, subslotFragmentLength(spec, i))
		if err == nil {
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, 0, err
		}
		pending = append(pending, TorrentPeerRequest{
			PieceIndex: conf.PieceIndex, Begin: spec.SlotBegin + int64(i)*spec.RequestBytes,
			Length: subslotFragmentLength(spec, i), SparseBlockIndex: conf.SlotIndex,
			BlockOffset: int64(i) * spec.RequestBytes,
		})
	}
	remaining := len(pending)
	if len(pending) > conf.MaxRequests {
		pending = pending[:conf.MaxRequests]
	}
	return pending, remaining, nil
}

// BEP3 control-message gate. Positive bitfield or HAVE for requested
// piece AND explicit UNCHOKE are required before sending a REQUEST.
func awaitTorrentV1PeerAvailable(ctx context.Context, conn net.Conn, pieceIndex, pieceCount int) error {
	if conn == nil || pieceIndex < 0 || pieceCount <= 0 || pieceIndex >= pieceCount ||
		pieceCount > MaxTorrentV1Pieces {
		return ErrInvalid
	}
	var unchoked, available, seenBitfield bool
	for i := 0; i < MaxTorrentPeerSessionControlFrames; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		var size [4]byte
		if err := peerReadFull(ctx, conn, size[:]); err != nil {
			return err
		}
		length := int64(binary.BigEndian.Uint32(size[:]))
		if length == 0 {
			continue
		}
		if length < 1 || length > TorrentPeerMaxFrameBytes {
			return ErrInvalid
		}
		var frame []byte = make([]byte, int(length))
		if err := peerReadFull(ctx, conn, frame); err != nil {
			return err
		}
		switch frame[0] {
		case 0: // CHOKE
			if length != 1 {
				return ErrInvalid
			}
			unchoked = false
		case 1: // UNCHOKE
			if length != 1 {
				return ErrInvalid
			}
			unchoked = true
		case 4: // HAVE
			if length != 5 {
				return ErrInvalid
			}
			n := int(binary.BigEndian.Uint32(frame[1:5]))
			if n >= pieceCount {
				return ErrInvalid
			}
			if n == pieceIndex {
				available = true
			}
		case 5: // BITFIELD
			expect := 1 + (pieceCount-1)/8
			if seenBitfield || len(frame) != 1+expect {
				return ErrInvalid
			}
			seenBitfield = true
			if rem := pieceCount % 8; rem != 0 {
				padMask := byte((1 << uint(8-rem)) - 1)
				if frame[len(frame)-1]&padMask != 0 {
					return ErrInvalid
				}
			}
			if frame[1+pieceIndex/8]&(1<<uint(7-pieceIndex%8)) != 0 {
				available = true
			}
		default:
			// Other control and unsolicited data are not accepted here.
			return ErrInvalid
		}
		if unchoked && available {
			return nil
		}
	}
	return ErrUnverified
}
func writeTorrentInterested(ctx context.Context, conn net.Conn) error {
	return peerWriteFull(ctx, conn, []byte{0, 0, 0, 1, 2})
}
func runTorrentV1PeerSession(ctx context.Context, conn net.Conn, ref torrentReceiptExpected,
	stageDir, subslotDir string, conf TorrentPeerSessionConfig, pieceCount int,
	promote func(context.Context) (TorrentSubslotProgress, error),
	ingest func(context.Context, TorrentPeerRequest, []byte) (TorrentSubslotProgress, error),
	infohash string) (result TorrentPeerSessionResult, retErr error) {
	if err := validateTorrentPeerSessionConfig(conf); err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	requests, total, err := planTorrentSubslotMissing(ctx, ref, stageDir, subslotDir, conf)
	if err != nil {
		return result, err
	}
	result.RemainingFragments = total
	if total == 0 {
		status, err := promote(ctx)
		if err != nil {
			return TorrentPeerSessionResult{}, err
		}
		result.SubslotComplete = status.Complete
		result.StageReady = status.StageReady
		return result, nil
	}
	if conn == nil {
		return result, ErrInvalid
	}
	// Record ALL bytes crossing the supplied connection during this
	// session, including control/wire bytes even on a failed read.
	meter := &torrentTrafficConn{Conn: conn, maxRead: conf.MaxWireReadBytes, maxWrite: conf.MaxWireWriteBytes}
	conn = meter
	defer func() {
		result.WireReceivedBytes, result.WireWrittenBytes = meter.totals()
	}()
	// Caller supplies an authorized, already connected socket.
	if err := WriteTorrentV1PeerHandshake(ctx, conn, infohash, conf.LocalPeerID); err != nil {
		return result, err
	}
	id, err := ReadTorrentV1PeerHandshake(ctx, conn, infohash)
	if err != nil {
		return result, err
	}
	result.RemotePeerID = id
	if err := writeTorrentInterested(ctx, conn); err != nil {
		return result, err
	}
	if err := awaitTorrentV1PeerAvailable(ctx, conn, conf.PieceIndex, pieceCount); err != nil {
		return result, err
	}
	for _, req := range requests {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := WriteTorrentV1PeerRequest(ctx, conn, req); err != nil {
			return result, err
		}
		body, err := ReadTorrentV1PeerPieceResponse(ctx, conn, req)
		if err != nil {
			return result, err
		}
		status, err := ingest(ctx, req, body)
		if err != nil {
			return result, err
		}
		result.Requested++
		result.ReceivedBytes += int64(len(body))
		result.RemainingFragments--
		result.SubslotComplete = status.Complete
		result.StageReady = status.StageReady
	}
	return result, nil
}

// RunTorrentV1SinglePeerSession and the multifile variant operate on one
// existing spool and one EXTERNALLY supplied net.Conn. No Dial or tracker.
func RunTorrentV1SinglePeerSession(ctx context.Context, conn net.Conn,
	meta TorrentV1SingleFile, stageDir, subslotDir string,
	conf TorrentPeerSessionConfig) (TorrentPeerSessionResult, error) {
	ref, err := torrentSingleReceiptExpected(meta, conf.PieceIndex)
	if err != nil {
		return TorrentPeerSessionResult{}, err
	}
	return runTorrentV1PeerSession(ctx, conn, ref, stageDir, subslotDir, conf, len(meta.PieceHashes),
		func(c context.Context) (TorrentSubslotProgress, error) {
			return PromoteTorrentV1SingleSubslot(c, meta, conf.PieceIndex, stageDir, subslotDir, conf.SlotIndex, conf.RequestBytes)
		},
		func(c context.Context, req TorrentPeerRequest, body []byte) (TorrentSubslotProgress, error) {
			return PutTorrentV1SinglePeerFragment(c, meta, conf.PieceIndex, stageDir, subslotDir,
				conf.SlotIndex, conf.RequestBytes, req.Begin, body)
		}, meta.InfoHash)
}
func RunTorrentV1MultiPeerSession(ctx context.Context, conn net.Conn,
	meta TorrentV1MultiFile, stageDir, subslotDir string,
	conf TorrentPeerSessionConfig) (TorrentPeerSessionResult, error) {
	ref, err := torrentMultiReceiptExpected(meta, conf.PieceIndex)
	if err != nil {
		return TorrentPeerSessionResult{}, err
	}
	return runTorrentV1PeerSession(ctx, conn, ref, stageDir, subslotDir, conf, len(meta.PieceHashes),
		func(c context.Context) (TorrentSubslotProgress, error) {
			return PromoteTorrentV1MultiSubslot(c, meta, conf.PieceIndex, stageDir, subslotDir, conf.SlotIndex, conf.RequestBytes)
		},
		func(c context.Context, req TorrentPeerRequest, body []byte) (TorrentSubslotProgress, error) {
			return PutTorrentV1MultiPeerFragment(c, meta, conf.PieceIndex, stageDir, subslotDir,
				conf.SlotIndex, conf.RequestBytes, req.Begin, body)
		}, meta.InfoHash)
}
