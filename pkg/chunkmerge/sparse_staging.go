package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// SparseStageSpec is a trusted description of one logical cloud chunk.
// Blocks can arrive out of order, but each occupies one fixed non-overlapping
// slot; the last slot can be shorter. No torrent hash is inferred.
type SparseStageSpec struct {
	Version    int    `json:"version"`
	Offset     int64  `json:"offset"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	BlockBytes int64  `json:"block_bytes"`
}

// SparseStageProgress counts locally committed bytes, not independently
// provider-verified bytes. Ready requires whole-file SHA256 to match the
// trusted expected digest.
type SparseStageProgress struct {
	Offset        int64
	Size          int64
	ReceivedBytes int64
	Blocks        int
	Present       int
	Missing       []int
	Ready         bool
}

const DefaultSparseBlockBytes int64 = 256 << 10
const MaxSparseBlocks int64 = 16384

func sparseGuard(dir string) string    { return filepath.Join(dir, "sparse") }
func sparseSpecPath(dir string) string { return filepath.Join(dir, "sparse.json") }
func sparseTempPath(dir string) string { return filepath.Join(dir, ".sparse-writing") }
func sparseBlockPath(dir string, index int) string {
	return filepath.Join(dir, fmt.Sprintf("block-%05d", index))
}
func sparseBlockCount(spec SparseStageSpec) int {
	return int(1 + (spec.Size-1)/spec.BlockBytes)
}
func sparseBlockLength(spec SparseStageSpec, index int) int64 {
	at := int64(index) * spec.BlockBytes
	if spec.Size-at < spec.BlockBytes {
		return spec.Size - at
	}
	return spec.BlockBytes
}
func validateSparseSpec(spec SparseStageSpec, maxBytes int64) error {
	if spec.Version != 1 || spec.BlockBytes < 4096 ||
		spec.BlockBytes > MaxFragmentBytes ||
		spec.BlockBytes&(spec.BlockBytes-1) != 0 ||
		maxBytes <= 0 ||
		spec.Size <= 0 || spec.Size > maxBytes || spec.Size > 256<<20 ||
		1+(spec.Size-1)/spec.BlockBytes > MaxSparseBlocks {
		return ErrInvalid
	}
	if err := validateStageSpec(StageSpec{Offset: spec.Offset, Size: spec.Size, SHA256: spec.SHA256}, maxBytes); err != nil {
		return err
	}

	return nil
}
func loadSparseSpec(dir string) (SparseStageSpec, error) {
	var spec SparseStageSpec
	info, err := os.Lstat(sparseSpecPath(dir))
	if err != nil {
		return spec, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
		info.Size() <= 0 || info.Size() > 8192 {
		return spec, ErrInvalid
	}
	f, err := os.Open(sparseSpecPath(dir))
	if err != nil {
		return spec, err
	}
	defer f.Close()
	openInfo, err := f.Stat()
	if err != nil || !os.SameFile(info, openInfo) {
		return spec, ErrInvalid
	}
	dec := json.NewDecoder(io.LimitReader(f, 8193))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return SparseStageSpec{}, ErrInvalid
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return SparseStageSpec{}, ErrInvalid
	}
	if err := validateSparseSpec(spec, 256<<20); err != nil {
		return SparseStageSpec{}, err
	}
	return spec, nil
}
func persistSparseSpec(dir string, spec SparseStageSpec) error {
	data, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".sparse-meta-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		return err
	}
	_, writeErr := file.Write(append(data, '\n'))
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	// Recheck: the OS guard protects cooperating processes and the
	// manifest is create-only. A malformed existing spec fails closed.
	if _, err := os.Lstat(sparseSpecPath(dir)); err == nil {
		return ErrInvalid
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(file.Name(), sparseSpecPath(dir)); err != nil {
		return err
	}
	return syncDirectory(dir)
}

// InitializeSparseStage creates a new bounded sparse spool in an existing
// private local directory. It is create-only, never replaces stage contents.
func InitializeSparseStage(dir string, spec SparseStageSpec, maxBytes int64) error {
	if err := validateSparseSpec(spec, maxBytes); err != nil {
		return err
	}
	lock, err := AcquireManifestLock(sparseGuard(dir))
	if err != nil {
		return err
	}
	defer lock.Close()
	// A preexisting block or speculative temporary is not safe to adopt.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == "sparse.json" || name == ".sparse-writing" ||
			len(name) >= 6 && name[:6] == "block-" {
			return ErrInvalid
		}
	}
	return persistSparseSpec(dir, spec)
}

func inspectSparseLocked(ctx context.Context, dir string, spec SparseStageSpec, verifyFinal bool) (SparseStageProgress, error) {
	progress := SparseStageProgress{Offset: spec.Offset, Size: spec.Size, Blocks: sparseBlockCount(spec)}
	missing := make([]int, 0, progress.Blocks)
	for i := 0; i < progress.Blocks; i++ {
		if err := ctx.Err(); err != nil {
			return SparseStageProgress{}, err
		}
		p := sparseBlockPath(dir, i)
		info, err := os.Lstat(p)
		if os.IsNotExist(err) {
			missing = append(missing, i)
			continue
		}
		if err != nil {
			return SparseStageProgress{}, err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
			info.Size() != sparseBlockLength(spec, i) {
			return SparseStageProgress{}, ErrCorrupt
		}
		progress.Present++
		progress.ReceivedBytes += info.Size()
	}
	progress.Missing = missing
	if len(missing) > 0 || !verifyFinal {
		return progress, nil
	}
	if err := verifySparseBlocks(ctx, dir, spec, -1, nil); err != nil {
		return SparseStageProgress{}, err
	}
	progress.Ready = true
	return progress, nil
}

// verifySparseBlocks hashes all block files in logical order with bounded
// memory. substituteIndex is used BEFORE publishing the final proposed
// fragment, ensuring a wrong final digest never gets committed as a block.
func verifySparseBlocks(ctx context.Context, dir string, spec SparseStageSpec, substituteIndex int, substitute []byte) error {
	h := sha256.New()
	buf := make([]byte, 128<<10)
	for i := 0; i < sparseBlockCount(spec); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i == substituteIndex {
			if int64(len(substitute)) != sparseBlockLength(spec, i) {
				return ErrInvalid
			}
			_, _ = h.Write(substitute)
			continue
		}
		file := sparseBlockPath(dir, i)
		info, err := os.Lstat(file)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
			info.Size() != sparseBlockLength(spec, i) {
			return ErrCorrupt
		}
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		fdInfo, err := f.Stat()
		if err != nil || !os.SameFile(info, fdInfo) {
			_ = f.Close()
			return ErrCorrupt
		}
		n, err := io.CopyBuffer(h, io.LimitReader(f, info.Size()+1), buf)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
		if n != info.Size() {
			return ErrCorrupt
		}
		// Lstat confirms a stable exact-size file in the cooperative model;
		// an opened file may be modified by an uncooperative actor.
	}
	if hex.EncodeToString(h.Sum(nil)) != spec.SHA256 {
		return ErrCorrupt
	}
	return nil
}

// InspectSparseStage checks every expected block slot and independently
// hashes all bytes when complete. The Missing list identifies the precise
// next indexes a piece scheduler may send; it is not a torrent piece map.
func InspectSparseStage(ctx context.Context, dir string) (SparseStageProgress, error) {
	if err := ctx.Err(); err != nil {
		return SparseStageProgress{}, err
	}
	lock, err := AcquireManifestLock(sparseGuard(dir))
	if err != nil {
		return SparseStageProgress{}, err
	}
	defer lock.Close()
	spec, err := loadSparseSpec(dir)
	if err != nil {
		return SparseStageProgress{}, err
	}
	return inspectSparseLocked(ctx, dir, spec, true)
}

func discardSparseUncommittedTemp(dir string) error {
	tmp := sparseTempPath(dir)
	info, err := os.Lstat(tmp)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
		info.Size() > MaxFragmentBytes {
		return ErrInvalid
	}
	if err := os.Remove(tmp); err != nil {
		return err
	}
	return syncDirectory(dir)
}

// PutSparseBlock commits exactly one aligned block using data fsync,
// atomic rename, then directory fsync. Idempotent identical retry requires
// no rewrite; a different retry is rejected. An uncommitted temporary
// produced by a crashed process is discarded under the same OS guard.
func PutSparseBlock(ctx context.Context, dir string, index int, data []byte) (SparseStageProgress, error) {
	return putSparseBlockChecked(ctx, dir, index, data, nil)
}

// putSparseBlockChecked optionally requires a matching torrent-piece
// range and SHA1 before publishing the final staged block. The existing
// OS guard is held across both the precommit checks and atomic rename.
func putSparseBlockChecked(ctx context.Context, dir string, index int, data []byte, piece *torrentPieceReference) (SparseStageProgress, error) {
	if err := ctx.Err(); err != nil {
		return SparseStageProgress{}, err
	}
	if index < 0 || len(data) == 0 || len(data) > MaxFragmentBytes {
		return SparseStageProgress{}, ErrInvalid
	}
	lock, err := AcquireManifestLock(sparseGuard(dir))
	if err != nil {
		return SparseStageProgress{}, err
	}
	defer lock.Close()
	spec, err := loadSparseSpec(dir)
	if err != nil {
		return SparseStageProgress{}, err
	}
	if piece != nil && (spec.Offset != piece.offset || spec.Size != piece.size) {
		return SparseStageProgress{}, ErrInvalid
	}
	if index >= sparseBlockCount(spec) || int64(len(data)) != sparseBlockLength(spec, index) {
		return SparseStageProgress{}, ErrInvalid
	}
	if err := discardSparseUncommittedTemp(dir); err != nil {
		return SparseStageProgress{}, err
	}
	target := sparseBlockPath(dir, index)
	if st, err := os.Lstat(target); err == nil {
		if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() != int64(len(data)) {
			return SparseStageProgress{}, ErrCorrupt
		}
		got, err := os.ReadFile(target)
		if err != nil {
			return SparseStageProgress{}, err
		}
		if !bytes.Equal(got, data) {
			return SparseStageProgress{}, ErrCorrupt
		}
		progress, err := inspectSparseLocked(ctx, dir, spec, true)
		if err != nil {
			return SparseStageProgress{}, err
		}
		if piece != nil && progress.Ready {
			if err := verifySparseTorrentSHA1(ctx, dir, spec, -1, nil, piece.sha1); err != nil {
				return SparseStageProgress{}, err
			}
		}
		return progress, nil
	} else if !os.IsNotExist(err) {
		return SparseStageProgress{}, err
	}
	current, err := inspectSparseLocked(ctx, dir, spec, false)
	if err != nil {
		return SparseStageProgress{}, err
	}
	if current.Present == current.Blocks-1 {
		// All other fragments are persisted. A wrong final digest must
		// not make the stage ready or overwrite any valid block.
		if err := verifySparseBlocks(ctx, dir, spec, index, data); err != nil {
			return SparseStageProgress{}, err
		}
		if piece != nil {
			if err := verifySparseTorrentSHA1(ctx, dir, spec, index, data, piece.sha1); err != nil {
				return SparseStageProgress{}, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return SparseStageProgress{}, err
	}
	tmp, err := os.OpenFile(sparseTempPath(dir), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return SparseStageProgress{}, err
	}
	n, writeErr := tmp.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	if writeErr == nil {
		writeErr = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return SparseStageProgress{}, err
	}
	if err := ctx.Err(); err != nil {
		return SparseStageProgress{}, err
	}
	if _, err := os.Lstat(target); err == nil {
		return SparseStageProgress{}, ErrInvalid
	} else if !os.IsNotExist(err) {
		return SparseStageProgress{}, err
	}
	if err := os.Rename(sparseTempPath(dir), target); err != nil {
		return SparseStageProgress{}, err
	}
	if err := syncDirectory(dir); err != nil {
		return SparseStageProgress{}, err
	}
	return inspectSparseLocked(ctx, dir, spec, true)
}

// RegisterSparseStage uses the existing v54 read-only cloud verification
// and manifest commit, only after all local out-of-order blocks pass
// the complete expected SHA256. It never uploads or deletes cloud objects.
func RegisterSparseStage(ctx context.Context, manifestPath, dir, cloudID string, s ReadOnlyStore, maxBytes int64) (Part, error) {
	if s == nil || maxBytes <= 0 {
		return Part{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	lock, err := AcquireManifestLock(sparseGuard(dir))
	if err != nil {
		return Part{}, err
	}
	defer lock.Close()
	spec, err := loadSparseSpec(dir)
	if err != nil {
		return Part{}, err
	}
	if spec.Size > maxBytes {
		return Part{}, ErrInvalid
	}
	p, err := inspectSparseLocked(ctx, dir, spec, true)
	if err != nil {
		return Part{}, err
	}
	if !p.Ready {
		return Part{}, ErrInvalid
	}
	return IngestVerifiedChunk(ctx, manifestPath, s, ChunkCandidate{
		ID: cloudID, Offset: spec.Offset, Size: spec.Size, ExpectedSHA256: spec.SHA256,
	}, maxBytes)
}
