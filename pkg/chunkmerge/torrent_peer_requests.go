package chunkmerge

import (
	"context"
	"encoding/binary"
)

// TorrentPeerRequest describes one standard BEP3 peer-wire REQUEST message.
// Begin is relative to the torrent piece, not to the overall file.
// SparseBlockIndex and BlockOffset identify where the response must later
// be assembled; a peer response MUST be independently checked by the caller.
type TorrentPeerRequest struct {
	PieceIndex       int
	Begin            int64
	Length           int64
	SparseBlockIndex int
	BlockOffset      int64
}

type TorrentPeerRequestPlan struct {
	PieceIndex    int
	Offset        int64
	Size          int64
	BlockBytes    int64
	Requests      []TorrentPeerRequest
	PendingCount  int64
	MissingBlocks int
	Ready         bool
	Truncated     bool
}

const DefaultTorrentPeerRequestBytes int64 = 16 << 10
const MaxTorrentPeerRequestBatch = 1024

// PlanTorrentV1SinglePeerRequests/PlanTorrentV1MultiPeerRequests are strictly
// read-only. v68 validates the torrent, stage, committed slots and hashes;
// only MISSING sparse slots are split into <=16KiB peer-wire requests.
func PlanTorrentV1SinglePeerRequests(ctx context.Context, meta TorrentV1SingleFile,
	index int, dir string, maxRequestBytes int64, maxRequests int) (TorrentPeerRequestPlan, error) {
	plan, err := PlanTorrentV1SinglePiece(ctx, meta, index, dir)
	if err != nil {
		return TorrentPeerRequestPlan{}, err
	}
	return makeTorrentPeerRequestPlan(ctx, plan, maxRequestBytes, maxRequests)
}
func PlanTorrentV1MultiPeerRequests(ctx context.Context, meta TorrentV1MultiFile,
	index int, dir string, maxRequestBytes int64, maxRequests int) (TorrentPeerRequestPlan, error) {
	plan, err := PlanTorrentV1MultiPiece(ctx, meta, index, dir)
	if err != nil {
		return TorrentPeerRequestPlan{}, err
	}
	return makeTorrentPeerRequestPlan(ctx, plan, maxRequestBytes, maxRequests)
}
func makeTorrentPeerRequestPlan(ctx context.Context, plan TorrentPiecePlan,
	maxRequestBytes int64, maxRequests int) (TorrentPeerRequestPlan, error) {
	var out TorrentPeerRequestPlan
	if maxRequestBytes < 1024 || maxRequestBytes > DefaultTorrentPeerRequestBytes ||
		maxRequestBytes%1024 != 0 || maxRequests <= 0 ||
		maxRequests > MaxTorrentPeerRequestBatch ||
		plan.Size <= 0 || plan.Size > 64<<20 || plan.BlockBytes < 4096 ||
		plan.BlockBytes > MaxFragmentBytes ||
		plan.BlockBytes&(plan.BlockBytes-1) != 0 ||
		plan.PieceIndex < 0 || plan.TotalBlocks <= 0 ||
		plan.TotalBlocks > int(MaxSparseBlocks) ||
		(plan.Ready && len(plan.MissingBlocks) != 0) ||
		(!plan.Ready && len(plan.MissingBlocks) == 0) {
		return out, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	out = TorrentPeerRequestPlan{
		PieceIndex: plan.PieceIndex, Offset: plan.Offset,
		Size: plan.Size, BlockBytes: plan.BlockBytes,
		MissingBlocks: len(plan.MissingBlocks), Ready: plan.Ready,
		Requests: make([]TorrentPeerRequest, 0, min(maxRequests, len(plan.MissingBlocks))),
	}
	last := -1
	var pendingBytes int64
	for _, slot := range plan.MissingBlocks {
		if err := ctx.Err(); err != nil {
			return TorrentPeerRequestPlan{}, err
		}
		if slot <= last || slot < 0 || slot >= plan.TotalBlocks {
			return TorrentPeerRequestPlan{}, ErrInvalid
		}
		last = slot
		begin := int64(slot) * plan.BlockBytes
		if begin < 0 || begin >= plan.Size {
			return TorrentPeerRequestPlan{}, ErrInvalid
		}
		blockSize := min(plan.BlockBytes, plan.Size-begin)
		pendingBytes += blockSize
		for local := int64(0); local < blockSize; {
			n := min(maxRequestBytes, blockSize-local)
			out.PendingCount++
			if len(out.Requests) < maxRequests {
				out.Requests = append(out.Requests, TorrentPeerRequest{
					PieceIndex: plan.PieceIndex, Begin: begin + local,
					Length: n, SparseBlockIndex: slot, BlockOffset: local,
				})
			}
			local += n
		}
	}
	if pendingBytes != plan.RemainingBytes || (plan.Ready && pendingBytes != 0) {
		return TorrentPeerRequestPlan{}, ErrCorrupt
	}
	out.Truncated = out.PendingCount > int64(len(out.Requests))
	return out, nil
}

// EncodeTorrentPeerRequest returns exactly the 17-byte BEP3 request
// frame (4-byte length=13, ID=6, uint32 piece/begin/length).
// It does not send bytes or authorize reading untrusted peer responses.
func EncodeTorrentPeerRequest(r TorrentPeerRequest) ([17]byte, error) {
	var wire [17]byte
	if r.PieceIndex < 0 || int64(r.PieceIndex) > int64(^uint32(0)) ||
		r.Begin < 0 || r.Begin > 64<<20 || r.Length <= 0 ||
		r.Length > DefaultTorrentPeerRequestBytes ||
		r.Begin+r.Length > 64<<20 {
		return wire, ErrInvalid
	}
	binary.BigEndian.PutUint32(wire[0:4], 13)
	wire[4] = 6
	binary.BigEndian.PutUint32(wire[5:9], uint32(r.PieceIndex))
	binary.BigEndian.PutUint32(wire[9:13], uint32(r.Begin))
	binary.BigEndian.PutUint32(wire[13:17], uint32(r.Length))
	return wire, nil
}
