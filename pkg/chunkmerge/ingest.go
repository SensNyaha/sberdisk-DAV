package chunkmerge

import (
	"context"
	"fmt"
	"math"
	"os"
	"sort"
)

// ChunkCandidate describes a cloud object that was already uploaded by an
// independent, sandbox-scoped writer. ExpectedSHA256 is the authoritative
// digest from a trusted ingestion source, NOT a value learned from the cloud.
type ChunkCandidate struct {
	ID             string
	Offset         int64
	Size           int64
	ExpectedSHA256 string
}

// ChunkProgress is purely local metadata. It does not claim that cloud
// objects remain immutable or that a torrent piece passed torrent hashing.
type ChunkProgress struct {
	Parts          int
	VerifiedBytes  int64
	RemainingBytes int64
	Complete       bool
}

// Progress counts verified, nonoverlapping ranges, including already
// compacted parts. Missing ranges are allowed until final assembly.
func (m Manifest) Progress() (ChunkProgress, error) {
	if err := m.Validate(); err != nil {
		return ChunkProgress{}, err
	}
	p := ChunkProgress{Parts: len(m.Parts)}
	for _, part := range m.Parts {
		p.VerifiedBytes += part.Size // Validate guarantees the sum <= m.Size.
	}
	p.RemainingBytes = m.Size - p.VerifiedBytes
	p.Complete = p.RemainingBytes == 0
	return p, nil
}

// InitializeManifest creates a new empty job without a cloud operation.
// It never overwrites an existing job or bypasses a pending compaction.
// The persistent OS guard is intentionally retained after the call.
func InitializeManifest(file, name string, size int64) error {
	m := Manifest{Version: 1, Name: name, Size: size}
	if err := m.Validate(); err != nil {
		return err
	}
	lock, err := AcquireManifestLock(file)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := refusePending(file); err != nil {
		return err
	}
	if _, err := os.Lstat(file); err == nil {
		return fmt.Errorf("%w: manifest already exists", ErrInvalid)
	} else if !os.IsNotExist(err) {
		return err
	}
	return SaveAtomic(file, m)
}

func refusePending(manifestPath string) error {
	_, err := os.Lstat(intentPath(manifestPath))
	if err == nil {
		return ErrPendingOperation
	}
	if !os.IsNotExist(err) {
		return err
	}
	return nil
}

// IngestVerifiedChunk adds a fully verified existing cloud object to the
// local manifest. NO upload, mutation, deletion, or cloud retry is possible
// through this read-only interface.
//
// The same existing part is idempotent and requires no additional network.
// Changing an already recorded byte range or reusing an ID fails closed.
// The lock covers cloud readback and local commit, so cooperating processes
// cannot overwrite each other's manifest updates.
func IngestVerifiedChunk(ctx context.Context, manifestPath string, s ReadOnlyStore, candidate ChunkCandidate, maxBytes int64) (Part, error) {
	if s == nil || maxBytes <= 0 || candidate.Size <= 0 || candidate.Size > maxBytes ||
		candidate.Offset < 0 || candidate.Offset > math.MaxInt64-candidate.Size {
		return Part{}, ErrInvalid
	}
	proposed := Part{ID: candidate.ID, Offset: candidate.Offset, Size: candidate.Size,
		SHA256: candidate.ExpectedSHA256, Level: 0, Verified: true}
	if _, err := ordered([]Part{proposed}); err != nil {
		return Part{}, err
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	lock, err := AcquireManifestLock(manifestPath)
	if err != nil {
		return Part{}, err
	}
	defer lock.Close()
	if err := refusePending(manifestPath); err != nil {
		return Part{}, err
	}
	m, err := Load(manifestPath)
	if err != nil {
		return Part{}, err
	}
	if proposed.Offset > m.Size || proposed.Size > m.Size-proposed.Offset {
		return Part{}, ErrInvalid
	}
	for _, current := range m.Parts {
		if current.ID == proposed.ID {
			if current == proposed {
				return current, nil
			}
			return Part{}, fmt.Errorf("%w: cloud object ID already recorded differently", ErrInvalid)
		}
		if proposed.Offset < current.Offset+current.Size && current.Offset < proposed.Offset+proposed.Size {
			return Part{}, fmt.Errorf("%w: verified ranges overlap", ErrInvalid)
		}
	}
	// Input is already in the cloud: this operation performs a separate
	// bounded-memory readback and checks both length and digest.
	if err := s.Verify(ctx, proposed.ID, proposed.Size, proposed.SHA256); err != nil {
		return Part{}, fmt.Errorf("%w: cloud chunk readback mismatch: %w", ErrUnverified, err)
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	// Recheck before committing to catch unexpected manual modifications.
	// Cooperative processes are serialized by .guard throughout.
	latest, err := Load(manifestPath)
	if err != nil {
		return Part{}, err
	}
	oldDigest, err := ManifestDigest(m)
	if err != nil {
		return Part{}, err
	}
	newDigest, err := ManifestDigest(latest)
	if err != nil {
		return Part{}, err
	}
	if oldDigest != newDigest {
		return Part{}, ErrPendingOperation
	}
	if err := refusePending(manifestPath); err != nil {
		return Part{}, err
	}
	m.Parts = append(m.Parts, proposed)
	sort.Slice(m.Parts, func(i, j int) bool { return m.Parts[i].Offset < m.Parts[j].Offset })
	if err := SaveAtomic(manifestPath, m); err != nil {
		return Part{}, err
	}
	return proposed, nil
}
