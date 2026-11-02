package chunkmerge

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

type TorrentSubslotSpec struct {
	Version      int    `json:"version"`
	InfoHash     string `json:"infohash"`
	PieceIndex   int    `json:"piece_index"`
	PieceOffset  int64  `json:"piece_offset"`
	PieceSize    int64  `json:"piece_size"`
	PieceSHA1    string `json:"piece_sha1"`
	StageSHA256  string `json:"stage_sha256"`
	SlotIndex    int    `json:"slot_index"`
	SlotBegin    int64  `json:"slot_begin"`
	SlotSize     int64  `json:"slot_size"`
	RequestBytes int64  `json:"request_bytes"`
}
type TorrentSubslotProgress struct {
	Present    int
	Total      int
	Bytes      int64
	Complete   bool
	StageReady bool
}

const MaxTorrentSubslotFragments = 1024
const MaxTorrentSubslotSpecBytes int64 = 4096

func subslotGuard(dir string) string    { return filepath.Join(dir, "subslot") }
func subslotSpecPath(dir string) string { return filepath.Join(dir, "subslot.json") }
func subslotTempPath(dir string) string { return filepath.Join(dir, ".subslot-writing") }
func subslotFragmentPath(dir string, index int) string {
	return filepath.Join(dir, fmt.Sprintf("fragment-%04d", index))
}
func subslotFragments(s TorrentSubslotSpec) int {
	return int(1 + (s.SlotSize-1)/s.RequestBytes)
}
func subslotFragmentLength(s TorrentSubslotSpec, index int) int64 {
	at := int64(index) * s.RequestBytes
	return min(s.RequestBytes, s.SlotSize-at)
}
func validateSubslotSpec(s TorrentSubslotSpec) error {
	if s.Version != 1 || !validTorrentDigest(s.InfoHash, 20) ||
		!validTorrentDigest(s.PieceSHA1, 20) || !validTorrentDigest(s.StageSHA256, 32) ||
		s.PieceIndex < 0 || s.SlotIndex < 0 || s.PieceOffset < 0 ||
		s.PieceSize <= 0 || s.PieceSize > 64<<20 ||
		s.SlotSize <= 0 || s.SlotSize > MaxFragmentBytes ||
		s.SlotBegin < 0 || s.SlotBegin >= s.PieceSize ||
		s.SlotSize > s.PieceSize-s.SlotBegin ||
		s.RequestBytes < 1024 || s.RequestBytes > DefaultTorrentPeerRequestBytes ||
		s.RequestBytes%1024 != 0 || subslotFragments(s) > MaxTorrentSubslotFragments {
		return ErrInvalid
	}
	return nil
}
func requirePrivateSubslotDir(dir string) error {
	if runtime.GOOS != "linux" || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return ErrInvalid
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 ||
		st.Mode().Perm()&0077 != 0 {
		return ErrInvalid
	}
	return nil
}
func checkSubslotAgainstStage(dir string, ref torrentReceiptExpected,
	stageDir string, slotIndex int, requestBytes int64) (TorrentSubslotSpec, error) {
	var result TorrentSubslotSpec
	if err := requirePrivateSubslotDir(dir); err != nil {
		return result, err
	}
	if requestBytes < 1024 || requestBytes > DefaultTorrentPeerRequestBytes ||
		requestBytes%1024 != 0 || slotIndex < 0 {
		return result, ErrInvalid
	}
	// The stage descriptor was written create-only in v56. Never hold its
	// guard while acquiring the separate spool guard (avoids lock inversion).
	lock, err := AcquireManifestLock(sparseGuard(stageDir))
	if err != nil {
		return result, err
	}
	spec, readErr := loadSparseSpec(stageDir)
	closeErr := lock.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return result, err
	}
	if spec.Offset != ref.piece.offset || spec.Size != ref.piece.size ||
		slotIndex >= sparseBlockCount(spec) {
		return result, ErrInvalid
	}
	result = TorrentSubslotSpec{Version: 1, InfoHash: ref.infoHash,
		PieceIndex: ref.index, PieceOffset: ref.piece.offset,
		PieceSize: ref.piece.size, PieceSHA1: hex.EncodeToString(ref.piece.sha1[:]),
		StageSHA256: spec.SHA256, SlotIndex: slotIndex,
		SlotBegin:    int64(slotIndex) * spec.BlockBytes,
		SlotSize:     sparseBlockLength(spec, slotIndex),
		RequestBytes: requestBytes}
	return result, validateSubslotSpec(result)
}

func writeSubslotSpecOnce(dir string, s TorrentSubslotSpec) error {
	if err := validateSubslotSpec(s); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if int64(len(raw)+1) > MaxTorrentSubslotSpecBytes {
		return ErrInvalid
	}
	f, err := os.CreateTemp(dir, ".subslot-init-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0600); err != nil {
		_ = f.Close()
		return err
	}
	n, werr := f.Write(append(raw, '\n'))
	if werr == nil && n != len(raw)+1 {
		werr = io.ErrShortWrite
	}
	if werr == nil {
		werr = f.Sync()
	}
	if err := errors.Join(werr, f.Close()); err != nil {
		return err
	}
	if err := os.Link(f.Name(), subslotSpecPath(dir)); err != nil {
		return err
	}
	if err := syncDirectory(dir); err != nil {
		return err
	}
	if err := os.Remove(f.Name()); err != nil {
		return err
	}
	return syncDirectory(dir)
}
func readSubslotSpec(dir string) (TorrentSubslotSpec, error) {
	var spec TorrentSubslotSpec
	st, err := os.Lstat(subslotSpecPath(dir))
	if err != nil {
		return spec, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 ||
		st.Size() <= 0 || st.Size() > MaxTorrentSubslotSpecBytes {
		return spec, ErrInvalid
	}
	f, err := os.Open(subslotSpecPath(dir))
	if err != nil {
		return spec, err
	}
	now, err := f.Stat()
	if err != nil || !os.SameFile(st, now) {
		_ = f.Close()
		return spec, ErrInvalid
	}
	decoder := json.NewDecoder(io.LimitReader(f, MaxTorrentSubslotSpecBytes+1))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&spec)
	var extra any
	if err == nil {
		if e := decoder.Decode(&extra); e != io.EOF {
			err = ErrInvalid
		}
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return TorrentSubslotSpec{}, err
	}
	if err := validateSubslotSpec(spec); err != nil {
		return TorrentSubslotSpec{}, err
	}
	return spec, nil
}

func initTorrentSubslot(ctx context.Context, dir, stageDir string,
	ref torrentReceiptExpected, slot int, requestBytes int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	proposed, err := checkSubslotAgainstStage(dir, ref, stageDir, slot, requestBytes)
	if err != nil {
		return err
	}
	guard, err := AcquireManifestLock(subslotGuard(dir))
	if err != nil {
		return err
	}
	defer guard.Close()
	existing, err := readSubslotSpec(dir)
	if err == nil {
		if existing != proposed {
			return ErrInvalid
		}
		_, err = inspectSubslotLocked(ctx, dir, existing)
		return err
	}
	if !os.IsNotExist(err) {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != "subslot.guard" ||
		!entries[0].Type().IsRegular() {
		return ErrInvalid
	}
	return writeSubslotSpecOnce(dir, proposed)
}
func InitializeTorrentV1SingleSubslot(ctx context.Context, meta TorrentV1SingleFile,
	piece int, stageDir, subslotDir string, slot int, requestBytes int64) error {
	ref, err := torrentSingleReceiptExpected(meta, piece)
	if err != nil {
		return err
	}
	return initTorrentSubslot(ctx, subslotDir, stageDir, ref, slot, requestBytes)
}
func InitializeTorrentV1MultiSubslot(ctx context.Context, meta TorrentV1MultiFile,
	piece int, stageDir, subslotDir string, slot int, requestBytes int64) error {
	ref, err := torrentMultiReceiptExpected(meta, piece)
	if err != nil {
		return err
	}
	return initTorrentSubslot(ctx, subslotDir, stageDir, ref, slot, requestBytes)
}

// inspectSubslotLocked scans each exact fixed fragment and refuses foreign
// files. A speculative temp left by a crash is NOT committed coverage.
func inspectSubslotLocked(ctx context.Context, dir string, s TorrentSubslotSpec) (TorrentSubslotProgress, error) {
	var result TorrentSubslotProgress
	result.Total = subslotFragments(s)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return result, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == "subslot.guard" || name == "subslot.json" {
			if !entry.Type().IsRegular() {
				return TorrentSubslotProgress{}, ErrInvalid
			}
			continue
		}
		if name == ".subslot-writing" {
			if !entry.Type().IsRegular() {
				return TorrentSubslotProgress{}, ErrInvalid
			}
			st, e := entry.Info()
			if e != nil || st.Mode().Perm()&0077 != 0 ||
				st.Size() > DefaultTorrentPeerRequestBytes {
				return TorrentSubslotProgress{}, ErrInvalid
			}
			continue
		}
		var idx int
		if len(name) != 13 || name[:9] != "fragment-" {
			return TorrentSubslotProgress{}, ErrInvalid
		}
		for j := 9; j < 13; j++ {
			if name[j] < '0' || name[j] > '9' {
				return TorrentSubslotProgress{}, ErrInvalid
			}
			idx = idx*10 + int(name[j]-'0')
		}
		if idx >= result.Total || !entry.Type().IsRegular() {
			return TorrentSubslotProgress{}, ErrInvalid
		}
	}
	for i := 0; i < result.Total; i++ {
		if err := ctx.Err(); err != nil {
			return TorrentSubslotProgress{}, err
		}
		st, err := os.Lstat(subslotFragmentPath(dir, i))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return TorrentSubslotProgress{}, err
		}
		if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 ||
			st.Size() != subslotFragmentLength(s, i) {
			return TorrentSubslotProgress{}, ErrCorrupt
		}
		result.Bytes += st.Size()
		result.Present++
	}
	result.Complete = result.Present == result.Total
	return result, nil
}
func InspectTorrentSubslot(ctx context.Context, dir string) (TorrentSubslotProgress, error) {
	if err := requirePrivateSubslotDir(dir); err != nil {
		return TorrentSubslotProgress{}, err
	}
	guard, err := AcquireManifestLock(subslotGuard(dir))
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	defer guard.Close()
	spec, err := readSubslotSpec(dir)
	if err != nil {
		return TorrentSubslotProgress{}, err
	}
	return inspectSubslotLocked(ctx, dir, spec)
}
