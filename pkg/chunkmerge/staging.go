package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// StageSpec is a trusted external description of one complete logical chunk.
// No provider-supplied checksum is trusted as the expected digest.
type StageSpec struct {
	Offset int64
	Size   int64
	SHA256 string
}

// StageStatus is crash-durable metadata for ONE bounded local staging chunk.
// Written bytes are committed only after data fsync and an atomic metadata
// rename. Bytes beyond Written are uncommitted and discarded on next append.
type StageStatus struct {
	Version      int
	Offset       int64
	Size         int64
	SHA256       string
	Written      int64
	PrefixSHA256 string
	Ready        bool
}
type StageProgress struct {
	StageStatus
	UncommittedBytes int64
}

const MaxFragmentBytes = 1 << 20
const DefaultStageLimit = 64 << 20

func stageMetadata(dir string) string { return filepath.Join(dir, "chunk.json") }
func stageData(dir string) string     { return filepath.Join(dir, "chunk.data") }
func stageGuard(dir string) string    { return filepath.Join(dir, "chunk") }

func validateStageSpec(s StageSpec, limit int64) error {
	if limit <= 0 || s.Size <= 0 || s.Size > limit || s.Offset < 0 {
		return ErrInvalid
	}
	p := Part{ID: "stage", Offset: s.Offset, Size: s.Size, SHA256: s.SHA256, Level: 0, Verified: true}
	_, err := ordered([]Part{p})
	return err
}
func validateStageStatus(st StageStatus) error {
	if st.Version != 1 || st.Written < 0 || st.Written > st.Size || (st.Ready != (st.Written == st.Size)) {
		return ErrInvalid
	}
	if err := validateStageSpec(StageSpec{Offset: st.Offset, Size: st.Size, SHA256: st.SHA256}, math.MaxInt64); err != nil {
		return err
	}
	if len(st.PrefixSHA256) != 64 {
		return ErrInvalid
	}
	if _, err := hex.DecodeString(st.PrefixSHA256); err != nil {
		return ErrInvalid
	}
	if st.PrefixSHA256 != strings.ToLower(st.PrefixSHA256) {
		return ErrInvalid
	}
	return nil
}
func loadStage(dir string) (StageStatus, error) {
	var st StageStatus
	file := stageMetadata(dir)
	info, err := os.Lstat(file)
	if err != nil {
		return st, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 8192 {
		return st, ErrInvalid
	}
	f, err := os.Open(file)
	if err != nil {
		return st, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return st, err
	}
	if !os.SameFile(info, opened) {
		return st, ErrInvalid
	}
	dec := json.NewDecoder(io.LimitReader(f, 8193))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&st); err != nil {
		return StageStatus{}, ErrInvalid
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return StageStatus{}, ErrInvalid
	}
	if err := validateStageStatus(st); err != nil {
		return StageStatus{}, err
	}
	return st, nil
}

func saveStage(dir string, st StageStatus) error {
	if err := validateStageStatus(st); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".stage-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	_, writeErr := tmp.Write(append(data, '\n'))
	if writeErr == nil {
		writeErr = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), stageMetadata(dir)); err != nil {
		return err
	}
	return syncDirectory(dir)
}
func openStageData(dir string) (*os.File, os.FileInfo, error) {
	file := stageData(dir)
	info, err := os.Lstat(file)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, nil, ErrInvalid
	}
	f, err := os.OpenFile(file, os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, nil, ErrInvalid
	}
	return f, opened, nil
}
func inspectStageLocked(dir string) (StageProgress, error) {
	st, err := loadStage(dir)
	if err != nil {
		return StageProgress{}, err
	}
	f, info, err := openStageData(dir)
	if err != nil {
		return StageProgress{}, err
	}
	defer f.Close()
	if info.Size() < st.Written || info.Size() > st.Size {
		return StageProgress{}, ErrCorrupt
	}
	h := sha256.New()
	if _, err := io.CopyN(h, f, st.Written); err != nil {
		return StageProgress{}, err
	}
	if hex.EncodeToString(h.Sum(nil)) != st.PrefixSHA256 {
		return StageProgress{}, ErrCorrupt
	}
	return StageProgress{StageStatus: st, UncommittedBytes: info.Size() - st.Written}, nil
}

// InitializeStage creates ONE chunk spool in a pre-existing 0700 directory.
// Do not start a second chunk until the previous stage has been processed.
// The directory and .guard persist through process crashes.
func InitializeStage(dir string, s StageSpec, maxBytes int64) error {
	if err := validateStageSpec(s, maxBytes); err != nil {
		return err
	}
	lock, err := AcquireManifestLock(stageGuard(dir))
	if err != nil {
		return err
	}
	defer lock.Close()
	for _, p := range []string{stageMetadata(dir), stageData(dir)} {
		if _, err := os.Lstat(p); err == nil {
			return fmt.Errorf("%w: stage already exists", ErrInvalid)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	f, err := os.OpenFile(stageData(dir), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = errors.Join(f.Sync(), f.Close())
	if err != nil {
		return err
	}
	if err := syncDirectory(dir); err != nil {
		return err
	}
	empty := sha256.Sum256(nil)
	return saveStage(dir, StageStatus{Version: 1, Offset: s.Offset, Size: s.Size, SHA256: s.SHA256, PrefixSHA256: hex.EncodeToString(empty[:])})
}

// InspectStage validates the entire committed prefix. Uncommitted tail bytes
// after a crash are reported, never considered verified, and not truncated by
// this read-only operation.
func InspectStage(dir string) (StageProgress, error) {
	lock, err := AcquireManifestLock(stageGuard(dir))
	if err != nil {
		return StageProgress{}, err
	}
	defer lock.Close()
	return inspectStageLocked(dir)
}

// AppendStageFragment writes one <=1 MiB fragment at an EXACT sequential
// offset. The existing committed prefix is rehashed every time. First the
// content is fsynced, then the new prefix digest/length is atomically saved.
// A process crash between these writes leaves only a removable speculative
// tail; it never advances the durable metadata.
func AppendStageFragment(ctx context.Context, dir string, at int64, data []byte) (StageProgress, error) {
	if len(data) == 0 || len(data) > MaxFragmentBytes || at < 0 {
		return StageProgress{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return StageProgress{}, err
	}
	lock, err := AcquireManifestLock(stageGuard(dir))
	if err != nil {
		return StageProgress{}, err
	}
	defer lock.Close()
	p, err := inspectStageLocked(dir)
	if err != nil {
		return StageProgress{}, err
	}
	st := p.StageStatus
	if st.Ready || at != st.Written || int64(len(data)) > st.Size-st.Written {
		return StageProgress{}, ErrInvalid
	}
	f, _, err := openStageData(dir)
	if err != nil {
		return StageProgress{}, err
	}
	defer f.Close()
	// Hash the known committed prefix and new bytes BEFORE modifying disk.
	h := sha256.New()
	if _, err := io.CopyN(h, f, st.Written); err != nil {
		return StageProgress{}, err
	}
	_, _ = h.Write(data)
	nextHash := hex.EncodeToString(h.Sum(nil))
	nextWritten := st.Written + int64(len(data))
	if nextWritten == st.Size && nextHash != st.SHA256 {
		return StageProgress{}, ErrCorrupt
	}
	if p.UncommittedBytes > 0 {
		if err := f.Truncate(st.Written); err != nil {
			return StageProgress{}, err
		}
		if err := f.Sync(); err != nil {
			return StageProgress{}, err
		}
	}
	if _, err := f.Seek(st.Written, io.SeekStart); err != nil {
		return StageProgress{}, err
	}
	n, err := f.Write(data)
	if err != nil {
		return StageProgress{}, err
	}
	if n != len(data) {
		return StageProgress{}, io.ErrShortWrite
	}
	if err := f.Sync(); err != nil {
		return StageProgress{}, err
	}
	st.Written = nextWritten
	st.PrefixSHA256 = nextHash
	st.Ready = (st.Written == st.Size)
	if err := ctx.Err(); err != nil {
		return StageProgress{}, err
	}
	if err := saveStage(dir, st); err != nil {
		return StageProgress{}, err
	}
	return StageProgress{StageStatus: st}, nil
}

// RegisterStagedChunk revalidates immutable local ready bytes then calls the
// v54 cloud readback registrar. It has NO capability to upload or delete.
// The stage guard prevents a cooperating append/replace during verification.
// The stage and its data are retained even after successful registration.
func RegisterStagedChunk(ctx context.Context, manifestPath, dir, cloudID string, s ReadOnlyStore, maxBytes int64) (Part, error) {
	if s == nil || maxBytes <= 0 {
		return Part{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	lock, err := AcquireManifestLock(stageGuard(dir))
	if err != nil {
		return Part{}, err
	}
	defer lock.Close()
	p, err := inspectStageLocked(dir)
	if err != nil {
		return Part{}, err
	}
	if !p.Ready || p.UncommittedBytes != 0 || p.Size > maxBytes {
		return Part{}, ErrInvalid
	}
	return IngestVerifiedChunk(ctx, manifestPath, s, ChunkCandidate{
		ID: cloudID, Offset: p.Offset, Size: p.Size, ExpectedSHA256: p.SHA256,
	}, maxBytes)
}
