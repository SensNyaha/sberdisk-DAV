package chunkmerge

import (
	"context"
	"errors"
)

// TorrentDirectPeerPreview is an offline minimum-cost admission snapshot.
// It does not identify a peer, open sockets or verify peer availability.
type TorrentDirectPeerPreview struct {
	PendingFragments      int
	PlannedRequests       int
	RemainingAfterPlanned int
	PlannedUsefulBytes    int64
	MinimumWireReadBytes  int64
	MinimumWireWriteBytes int64
	ReadBudget            int64
	WriteBudget           int64
	UnusedReadAtMinimum   int64
	UnusedWriteAtMinimum  int64
	OfflinePromotable     bool
}

// PreviewTorrentV1SingleDirect and MultiDirect apply the same
// per-request v87 minimum RX/TX accounting as the network adapter,
// but perform no network dial and do not promote spool fragments.
func PreviewTorrentV1SingleDirect(ctx context.Context, meta TorrentV1SingleFile,
	stageDir, spool string, conf TorrentPeerSessionConfig) (TorrentDirectPeerPreview, error) {
	ref, err := torrentSingleReceiptExpected(meta, conf.PieceIndex)
	if err != nil {
		return TorrentDirectPeerPreview{}, err
	}
	return previewTorrentDirect(ctx, ref, len(meta.PieceHashes), stageDir, spool, conf)
}
func PreviewTorrentV1MultiDirect(ctx context.Context, meta TorrentV1MultiFile,
	stageDir, spool string, conf TorrentPeerSessionConfig) (TorrentDirectPeerPreview, error) {
	ref, err := torrentMultiReceiptExpected(meta, conf.PieceIndex)
	if err != nil {
		return TorrentDirectPeerPreview{}, err
	}
	return previewTorrentDirect(ctx, ref, len(meta.PieceHashes), stageDir, spool, conf)
}
func previewTorrentDirect(ctx context.Context, ref torrentReceiptExpected,
	pieceCount int, stageDir, spool string, conf TorrentPeerSessionConfig) (
	TorrentDirectPeerPreview, error) {
	var result TorrentDirectPeerPreview
	if conf.MaxWireReadBytes <= 0 || conf.MaxWireWriteBytes <= 0 {
		return result, ErrInvalid
	}
	if err := validateAuthorizedTorrentSessionBytes(conf); err != nil {
		return result, err
	}
	pending, total, err := planTorrentSubslotMissing(ctx, ref, stageDir, spool, conf)
	if err != nil {
		return result, err
	}
	result = TorrentDirectPeerPreview{
		PendingFragments: total, RemainingAfterPlanned: total,
		ReadBudget: conf.MaxWireReadBytes, WriteBudget: conf.MaxWireWriteBytes,
		UnusedReadAtMinimum:  conf.MaxWireReadBytes,
		UnusedWriteAtMinimum: conf.MaxWireWriteBytes,
		OfflinePromotable:    total == 0,
	}
	if total == 0 {
		return result, nil
	}
	count, e := preflightTorrentV1DirectRequests(conf, pieceCount, pending)
	if e != nil && !errors.Is(e, ErrTorrentPeerWirePreflight) {
		return TorrentDirectPeerPreview{}, e
	}
	if errors.Is(e, ErrTorrentPeerWirePreflight) {
		return result, nil
	}
	result.PlannedRequests = count
	result.RemainingAfterPlanned = total - count
	proof := int64(9)
	if b := int64(5 + (pieceCount+7)/8); b < proof {
		proof = b
	}
	result.MinimumWireReadBytes = 68 + 5 + proof
	result.MinimumWireWriteBytes = 68 + 5
	for _, request := range pending[:count] {
		result.PlannedUsefulBytes += request.Length
		result.MinimumWireReadBytes += 13 + request.Length
		result.MinimumWireWriteBytes += 17
	}
	result.UnusedReadAtMinimum -= result.MinimumWireReadBytes
	result.UnusedWriteAtMinimum -= result.MinimumWireWriteBytes
	return result, nil
}
