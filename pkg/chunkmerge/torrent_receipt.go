package chunkmerge

import (
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// TorrentPieceReceipt is a private local evidence record. It is NOT a
// signature or an immutable cloud assertion. It must be reverified against
// the trusted torrent metadata and current local stage bytes before use.
type TorrentPieceReceipt struct {
	Version    int    `json:"version"`
	InfoHash   string `json:"info_hash"`
	PieceIndex int    `json:"piece_index"`
	Offset     int64  `json:"offset"`
	Size       int64  `json:"size"`
	SHA1       string `json:"sha1"`
	SHA256     string `json:"sha256"`
}

type torrentReceiptExpected struct {
	infoHash string
	index    int
	piece    torrentPieceReference
}

const MaxTorrentReceiptBytes int64 = 4096

func validTorrentDigest(s string, numberOfBytes int) bool {
	if len(s) != numberOfBytes*2 {
		return false
	}
	for _, c := range s {
		if c >= '0' && c <= '9' {
			continue
		}
		if c >= 'a' && c <= 'f' {
			continue
		}
		return false
	}
	return true
}
func torrentSingleReceiptExpected(meta TorrentV1SingleFile, index int) (torrentReceiptExpected, error) {
	piece, err := torrentPieceReferenceAt(meta.Length, meta.PieceLength, meta.PieceHashes, index)
	if err != nil || !validTorrentDigest(meta.InfoHash, sha1.Size) {
		return torrentReceiptExpected{}, ErrInvalid
	}
	return torrentReceiptExpected{infoHash: meta.InfoHash, index: index, piece: piece}, nil
}
func torrentMultiReceiptExpected(meta TorrentV1MultiFile, index int) (torrentReceiptExpected, error) {
	piece, err := torrentPieceReferenceAt(meta.TotalLength, meta.PieceLength, meta.PieceHashes, index)
	if err != nil || !validTorrentDigest(meta.InfoHash, sha1.Size) {
		return torrentReceiptExpected{}, ErrInvalid
	}
	return torrentReceiptExpected{infoHash: meta.InfoHash, index: index, piece: piece}, nil
}
func privateReceiptParent(file string) error {
	if runtime.GOOS != "linux" || !filepath.IsAbs(file) ||
		filepath.Clean(file) != file || filepath.Base(file) == "." ||
		filepath.Base(file) == ".." || strings.HasSuffix(file, string(filepath.Separator)) {
		return ErrInvalid
	}
	parent := filepath.Dir(file)
	info, err := os.Lstat(parent)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 ||
		info.Mode().Perm()&0077 != 0 {
		return ErrInvalid
	}
	return nil
}
func validateTorrentReceipt(r TorrentPieceReceipt) error {
	if r.Version != 1 || r.PieceIndex < 0 || r.Offset < 0 || r.Size <= 0 ||
		r.Size > MaxTorrentV1FileBytes ||
		!validTorrentDigest(r.InfoHash, sha1.Size) ||
		!validTorrentDigest(r.SHA1, sha1.Size) ||
		!validTorrentDigest(r.SHA256, 32) {
		return ErrInvalid
	}
	return nil
}
func loadTorrentReceiptLocked(file string) (TorrentPieceReceipt, error) {
	var record TorrentPieceReceipt
	st, err := os.Lstat(file)
	if err != nil {
		return record, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 ||
		st.Size() <= 0 || st.Size() > MaxTorrentReceiptBytes {
		return record, ErrInvalid
	}
	f, err := os.Open(file)
	if err != nil {
		return record, err
	}
	current, err := f.Stat()
	if err != nil || !os.SameFile(st, current) {
		_ = f.Close()
		return record, ErrInvalid
	}
	dec := json.NewDecoder(io.LimitReader(f, MaxTorrentReceiptBytes+1))
	dec.DisallowUnknownFields()
	decodeErr := dec.Decode(&record)
	var extra any
	if decodeErr == nil {
		if e := dec.Decode(&extra); e != io.EOF {
			decodeErr = ErrInvalid
		}
	}
	closeErr := f.Close()
	if err := errors.Join(decodeErr, closeErr); err != nil {
		return TorrentPieceReceipt{}, err
	}
	if err := validateTorrentReceipt(record); err != nil {
		return TorrentPieceReceipt{}, err
	}
	return record, nil
}
func writeTorrentReceiptOnceLocked(file string, record TorrentPieceReceipt) error {
	if err := validateTorrentReceipt(record); err != nil {
		return err
	}
	previous, err := loadTorrentReceiptLocked(file)
	if err == nil {
		if previous == record {
			return nil
		}
		return ErrInvalid // never silently replace a different attestation
	}
	if !os.IsNotExist(err) {
		return err
	}
	parent := filepath.Dir(file)
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > int(MaxTorrentReceiptBytes) {
		return ErrInvalid
	}
	temp, err := os.CreateTemp(parent, ".torrent-proof-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := temp.Chmod(0600); err != nil {
		_ = temp.Close()
		return err
	}
	n, writeErr := temp.Write(append(data, '\n'))
	if writeErr == nil && n != len(data)+1 {
		writeErr = io.ErrShortWrite
	}
	if writeErr == nil {
		writeErr = temp.Sync()
	}
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return err
	}
	// Atomic create-only hard link: unlike Rename, an existing receipt
	// is NEVER replaced even by non-cooperating processes.
	if err := os.Link(temp.Name(), file); err != nil {
		return err
	}
	if err := syncDirectory(parent); err != nil {
		return err
	}
	if err := os.Remove(temp.Name()); err != nil {
		return err
	}
	return syncDirectory(parent)
}

func verifyTorrentReceiptStage(ctx context.Context, dir string,
	expected torrentReceiptExpected) (TorrentPieceReceipt, *SparseVerifiedReader, error) {
	var receipt TorrentPieceReceipt
	reader, spec, err := OpenSparseVerifiedReader(ctx, dir)
	if err != nil {
		return receipt, nil, err
	}
	if spec.Offset != expected.piece.offset || spec.Size != expected.piece.size {
		_ = reader.Close()
		return TorrentPieceReceipt{}, nil, ErrInvalid
	}
	h := sha1.New()
	n, err := io.CopyBuffer(h, reader, make([]byte, 128<<10))
	if err != nil || n != expected.piece.size {
		_ = reader.Close()
		if err != nil {
			return TorrentPieceReceipt{}, nil, err
		}
		return TorrentPieceReceipt{}, nil, ErrCorrupt
	}
	if subtle.ConstantTimeCompare(h.Sum(nil), expected.piece.sha1[:]) != 1 {
		_ = reader.Close()
		return TorrentPieceReceipt{}, nil, ErrUnverified
	}
	receipt = TorrentPieceReceipt{
		Version: 1, InfoHash: expected.infoHash, PieceIndex: expected.index,
		Offset: spec.Offset, Size: spec.Size,
		SHA1: hex.EncodeToString(expected.piece.sha1[:]), SHA256: spec.SHA256,
	}
	return receipt, reader, nil // stage OS lock stays held until caller Close
}

// AttestTorrentV1SingleSparsePiece writes an immutable, private receipt
// only after fresh full SHA256+SHA1 readback under the stage OS guard.
func AttestTorrentV1SingleSparsePiece(ctx context.Context, meta TorrentV1SingleFile,
	index int, stageDir, receiptFile string) (TorrentPieceReceipt, error) {
	ref, err := torrentSingleReceiptExpected(meta, index)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	return attestTorrentPiece(ctx, ref, stageDir, receiptFile)
}
func AttestTorrentV1MultiSparsePiece(ctx context.Context, meta TorrentV1MultiFile,
	index int, stageDir, receiptFile string) (TorrentPieceReceipt, error) {
	ref, err := torrentMultiReceiptExpected(meta, index)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	return attestTorrentPiece(ctx, ref, stageDir, receiptFile)
}
func attestTorrentPiece(ctx context.Context, ref torrentReceiptExpected,
	stageDir, receiptFile string) (TorrentPieceReceipt, error) {
	if err := privateReceiptParent(receiptFile); err != nil {
		return TorrentPieceReceipt{}, err
	}
	guard, err := AcquireManifestLock(receiptFile)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	defer guard.Close()
	receipt, reader, err := verifyTorrentReceiptStage(ctx, stageDir, ref)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	defer reader.Close()
	writeErr := writeTorrentReceiptOnceLocked(receiptFile, receipt)
	closeErr := reader.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return TorrentPieceReceipt{}, err
	}
	return receipt, nil
}

// VerifyTorrentV1SingleSparseReceipt rechecks a durable receipt against
// both torrent metadata and current stage contents. It is read-only.
func VerifyTorrentV1SingleSparseReceipt(ctx context.Context, meta TorrentV1SingleFile,
	index int, stageDir, receiptFile string) (TorrentPieceReceipt, error) {
	ref, err := torrentSingleReceiptExpected(meta, index)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	return verifyTorrentPieceReceipt(ctx, ref, stageDir, receiptFile)
}
func VerifyTorrentV1MultiSparseReceipt(ctx context.Context, meta TorrentV1MultiFile,
	index int, stageDir, receiptFile string) (TorrentPieceReceipt, error) {
	ref, err := torrentMultiReceiptExpected(meta, index)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	return verifyTorrentPieceReceipt(ctx, ref, stageDir, receiptFile)
}
func verifyTorrentPieceReceipt(ctx context.Context, ref torrentReceiptExpected,
	stageDir, receiptFile string) (TorrentPieceReceipt, error) {
	if err := privateReceiptParent(receiptFile); err != nil {
		return TorrentPieceReceipt{}, err
	}
	guard, err := AcquireManifestLock(receiptFile)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	defer guard.Close()
	old, err := loadTorrentReceiptLocked(receiptFile)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	current, reader, err := verifyTorrentReceiptStage(ctx, stageDir, ref)
	if err != nil {
		return TorrentPieceReceipt{}, err
	}
	defer reader.Close()
	if old != current {
		_ = reader.Close()
		return TorrentPieceReceipt{}, ErrUnverified
	}
	if err := reader.Close(); err != nil {
		return TorrentPieceReceipt{}, err
	}
	return old, nil
}
