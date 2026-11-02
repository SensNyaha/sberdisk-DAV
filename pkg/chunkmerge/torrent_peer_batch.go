package chunkmerge

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const MaxTorrentPinnedBatchSessions = 32

type TorrentPinnedBatchConfig struct {
	PieceIndex           int
	RequestBytes         int64
	MaxNetworkBytes      int64
	MaxWireReceivedBytes int64 // 0: legacy unbounded Go API; CLI positive
	MaxWireWrittenBytes  int64 // 0: legacy unbounded Go API; CLI positive
	LocalPeerID          [20]byte
}
type TorrentPinnedBatchProgress struct {
	Sessions          int
	NetworkBytes      int64
	WireReceivedBytes int64
	WireWrittenBytes  int64
	SlotsCompleted    int
	SlotsRemaining    int
	Ready             bool
}

func validateTorrentPinnedBatch(ctx context.Context, root, stageDir, endpoint, allowIP string,
	approve bool, c TorrentPinnedBatchConfig) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.PieceIndex < 0 || c.RequestBytes < 1024 ||
		c.RequestBytes > DefaultTorrentPeerRequestBytes ||
		c.RequestBytes%1024 != 0 ||
		c.MaxNetworkBytes < 1 || c.MaxNetworkBytes > MaxAuthorizedTorrentPeerSessionBytes ||
		c.MaxWireReceivedBytes < 0 || c.MaxWireReceivedBytes > MaxTorrentWireReadLimit ||
		c.MaxWireWrittenBytes < 0 || c.MaxWireWrittenBytes > MaxTorrentWireWriteLimit {
		return ErrInvalid
	}
	if _, err := ValidateAuthorizedTorrentPeerAddress(endpoint, allowIP, approve); err != nil {
		return fmt.Errorf("pinned peer validation: %w", err)
	}
	if err := requirePrivateSubslotDir(root); err != nil {
		return fmt.Errorf("private batch root: %w", err)
	}
	if !filepath.IsAbs(stageDir) || filepath.Clean(stageDir) != stageDir {
		return ErrInvalid
	}
	if root == stageDir || strings.HasPrefix(root, stageDir+string(os.PathSeparator)) ||
		strings.HasPrefix(stageDir, root+string(os.PathSeparator)) {
		return fmt.Errorf("batch root overlaps stage: %w", ErrInvalid)
	}
	return nil
}
func batchSpoolDir(root string, index int) string {
	return filepath.Join(root, fmt.Sprintf("slot-%05d", index))
}
func inspectBatchRootLocked(root string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == "torrent-batch.guard" {
			if !entry.Type().IsRegular() {
				return ErrInvalid
			}
			continue
		}
		if len(name) != 10 || !strings.HasPrefix(name, "slot-") ||
			!entry.IsDir() {
			return ErrInvalid
		}
		var n int
		for j := 5; j < 10; j++ {
			if name[j] < '0' || name[j] > '9' {
				return ErrInvalid
			}
			n = n*10 + int(name[j]-'0')
		}
		if n >= int(MaxSparseBlocks) {
			return ErrInvalid
		}
		if err := requirePrivateSubslotDir(filepath.Join(root, name)); err != nil {
			return err
		}
	}
	return nil
}
func ensureBatchSpoolLocked(root string, index int) (string, error) {
	if index < 0 || index >= int(MaxSparseBlocks) {
		return "", ErrInvalid
	}
	dir := batchSpoolDir(root, index)
	err := os.Mkdir(dir, 0700)
	if err == nil {
		if err := syncDirectory(root); err != nil {
			return "", err
		}
	} else if !os.IsExist(err) {
		return "", err
	}
	if err := requirePrivateSubslotDir(dir); err != nil {
		return "", err
	}
	return dir, nil
}
func runTorrentPinnedBatch(ctx context.Context, endpoint, allowIP, stageDir, spoolRoot string,
	approve bool, c TorrentPinnedBatchConfig, ref torrentReceiptExpected, pieceCount int,
	plan func(context.Context) (TorrentPiecePlan, error),
	init func(context.Context, int, string) error,
	connect func(context.Context, string, int, int, int64, int64) (TorrentPeerSessionResult, error),
) (TorrentPinnedBatchProgress, error) {
	var report TorrentPinnedBatchProgress
	if pieceCount <= 0 || pieceCount > MaxTorrentV1Pieces {
		return report, ErrInvalid
	}
	if err := validateTorrentPinnedBatch(ctx, spoolRoot, stageDir, endpoint, allowIP, approve, c); err != nil {
		return report, fmt.Errorf("batch preflight: %w", err)
	}
	guard, err := AcquireManifestLock(filepath.Join(spoolRoot, "torrent-batch"))
	if err != nil {
		return report, err
	}
	defer guard.Close()
	if err := inspectBatchRootLocked(spoolRoot); err != nil {
		return report, fmt.Errorf("batch root entries: %w", err)
	}
	initial, err := plan(ctx)
	if err != nil {
		return report, fmt.Errorf("batch initial piece plan: %w", err)
	}
	if initial.Ready {
		report.Ready = true
		return report, nil
	}
	for _, slot := range initial.MissingBlocks {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		// Recheck the stage after each slot; an already verified stage is
		// never scheduled again, even under simultaneous cooperating writes.
		current, err := plan(ctx)
		if err != nil {
			return report, err
		}
		if current.Ready {
			report.Ready = true
			report.SlotsRemaining = 0
			return report, nil
		}
		stillMissing := false
		for _, missing := range current.MissingBlocks {
			if missing == slot {
				stillMissing = true
				break
			}
		}
		if !stillMissing {
			continue
		}
		dir, err := ensureBatchSpoolLocked(spoolRoot, slot)
		if err != nil {
			return report, fmt.Errorf("batch slot %d directory: %w", slot, err)
		}
		if err := init(ctx, slot, dir); err != nil {
			return report, fmt.Errorf("batch slot %d initialize: %w", slot, err)
		}
		for {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			remainingBudget := c.MaxNetworkBytes - report.NetworkBytes
			if remainingBudget < 0 {
				return report, ErrCorrupt
			}
			pending, _, err := planTorrentSubslotMissing(ctx, ref, stageDir, dir,
				TorrentPeerSessionConfig{PieceIndex: c.PieceIndex, SlotIndex: slot,
					RequestBytes: c.RequestBytes, MaxRequests: MaxTorrentPeerSessionBatch})
			if err != nil {
				return report, fmt.Errorf("batch slot %d pending: %w", slot, err)
			}
			requests := 0
			var plannedBytes int64
			var plannedWireResponses int64
			wireRemaining := int64(0)
			writeRemaining := int64(0)
			if c.MaxWireWrittenBytes > 0 {
				writeRemaining = c.MaxWireWrittenBytes - report.WireWrittenBytes
				if writeRemaining < 0 {
					return report, ErrCorrupt
				}
			}
			if c.MaxWireReceivedBytes > 0 {
				wireRemaining = c.MaxWireReceivedBytes - report.WireReceivedBytes
				if wireRemaining < 0 {
					return report, ErrCorrupt
				}
			}
			if len(pending) == 0 {
				requests = 1 // local-only promotion, no TCP dial
			} else {
				if report.Sessions >= MaxTorrentPinnedBatchSessions {
					break
				}
				// Lower bound: 68-byte handshake, 5-byte unchoke,
				// shortest HAVE/bitfield proof and 13-byte piece frame.
				// Extra peer controls still count against the v80 hard cap.
				minAvailability := int64(9)
				if bitfield := int64(5 + (pieceCount+7)/8); bitfield < minAvailability {
					minAvailability = bitfield
				}
				minControl := int64(68+5) + minAvailability
				for _, request := range pending {
					if request.Length > remainingBudget-plannedBytes {
						break
					}
					if c.MaxWireReceivedBytes > 0 && minControl+plannedWireResponses+13+request.Length > wireRemaining {
						break // cannot fit even the minimum complete wire exchange
					}
					if c.MaxWireWrittenBytes > 0 && 68+5+17*int64(requests+1) > writeRemaining {
						break // handshake + INTERESTED + each REQUEST
					}
					plannedBytes += request.Length
					plannedWireResponses += 13 + request.Length
					requests++
				}
			}
			if requests == 0 {
				break
			}
			response, err := connect(ctx, dir, slot, requests, wireRemaining, writeRemaining)
			report.WireReceivedBytes += response.WireReceivedBytes
			report.WireWrittenBytes += response.WireWrittenBytes
			if response.NetworkBytesExceeded(remainingBudget) {
				return report, ErrCorrupt
			}
			if response.Requested > 0 {
				report.Sessions++
			}
			report.NetworkBytes += response.ReceivedBytes
			if err != nil {
				// Even an interrupted peer session may have transferred
				// valid, durably recorded fragments before failure.
				return report, fmt.Errorf("batch slot %d peer session: %w", slot, err)
			}
			if response.SubslotComplete {
				report.SlotsCompleted++
				break
			}
			if response.Requested == 0 {
				return report, ErrInvalid
			}
		}
	}
	final, err := plan(ctx)
	if err != nil {
		return report, err
	}
	report.SlotsRemaining = len(final.MissingBlocks)
	report.Ready = final.Ready
	return report, nil
}
func (r TorrentPeerSessionResult) NetworkBytesExceeded(limit int64) bool {
	return r.ReceivedBytes < 0 || r.ReceivedBytes > limit
}
func RunTorrentV1SinglePinnedBatch(ctx context.Context, endpoint, allowIP, stageDir, spoolRoot string,
	approve bool, meta TorrentV1SingleFile, c TorrentPinnedBatchConfig) (TorrentPinnedBatchProgress, error) {
	ref, err := torrentSingleReceiptExpected(meta, c.PieceIndex)
	if err != nil {
		return TorrentPinnedBatchProgress{}, err
	}
	return runTorrentPinnedBatch(ctx, endpoint, allowIP, stageDir, spoolRoot, approve, c, ref, len(meta.PieceHashes),
		func(ctx context.Context) (TorrentPiecePlan, error) {
			return PlanTorrentV1SinglePiece(ctx, meta, c.PieceIndex, stageDir)
		},
		func(ctx context.Context, slot int, dir string) error {
			return InitializeTorrentV1SingleSubslot(ctx, meta, c.PieceIndex, stageDir, dir, slot, c.RequestBytes)
		},
		func(ctx context.Context, dir string, slot, maxRequests int, wireLimit, writeLimit int64) (TorrentPeerSessionResult, error) {
			return ConnectTorrentV1SinglePeer(ctx, endpoint, allowIP, approve, meta, stageDir, dir,
				TorrentPeerSessionConfig{PieceIndex: c.PieceIndex, SlotIndex: slot,
					RequestBytes: c.RequestBytes, MaxRequests: maxRequests, LocalPeerID: c.LocalPeerID,
					MaxWireReadBytes: wireLimit, MaxWireWriteBytes: writeLimit})
		})
}
func RunTorrentV1MultiPinnedBatch(ctx context.Context, endpoint, allowIP, stageDir, spoolRoot string,
	approve bool, meta TorrentV1MultiFile, c TorrentPinnedBatchConfig) (TorrentPinnedBatchProgress, error) {
	ref, err := torrentMultiReceiptExpected(meta, c.PieceIndex)
	if err != nil {
		return TorrentPinnedBatchProgress{}, err
	}
	return runTorrentPinnedBatch(ctx, endpoint, allowIP, stageDir, spoolRoot, approve, c, ref, len(meta.PieceHashes),
		func(ctx context.Context) (TorrentPiecePlan, error) {
			return PlanTorrentV1MultiPiece(ctx, meta, c.PieceIndex, stageDir)
		},
		func(ctx context.Context, slot int, dir string) error {
			return InitializeTorrentV1MultiSubslot(ctx, meta, c.PieceIndex, stageDir, dir, slot, c.RequestBytes)
		},
		func(ctx context.Context, dir string, slot, maxRequests int, wireLimit, writeLimit int64) (TorrentPeerSessionResult, error) {
			return ConnectTorrentV1MultiPeer(ctx, endpoint, allowIP, approve, meta, stageDir, dir,
				TorrentPeerSessionConfig{PieceIndex: c.PieceIndex, SlotIndex: slot,
					RequestBytes: c.RequestBytes, MaxRequests: maxRequests, LocalPeerID: c.LocalPeerID,
					MaxWireReadBytes: wireLimit, MaxWireWriteBytes: writeLimit})
		})
}
