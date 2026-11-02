// Package chunkmerge compacts adjacent verified cloud chunks into ordinary
// cloud files using a bounded streaming buffer and no local spill file.
package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
)

var ErrInvalid = errors.New("invalid or incomplete chunk ranges")
var ErrCorrupt = errors.New("source content mismatch")
var ErrUnverified = errors.New("destination content not verified")

// Part is the durable manifest record for an independently verified object.
// Offset and Size refer to byte positions in the eventual regular file.
type Part struct {
	ID       string
	Offset   int64
	Size     int64
	SHA256   string
	Level    int
	Verified bool
}
type Group struct {
	Parts  []Part
	Offset int64
	Size   int64
}

// Store must stream input/output and reject overwrites. Upload must never
// silently retry an ambiguous cloud mutation. Verify must independently
// hash the uploaded object by a separate read before declaring success.
type Store interface {
	Open(context.Context, string) (io.ReadCloser, error)
	Upload(context.Context, string, int64, io.Reader) (string, error)
	Verify(context.Context, string, int64, string) error
}
type Policy struct {
	MinParts int
	MaxParts int
	MaxBytes int64
}

func ordered(parts []Part) ([]Part, error) {
	if len(parts) == 0 {
		return nil, ErrInvalid
	}
	a := append([]Part(nil), parts...)
	sort.Slice(a, func(i, j int) bool { return a[i].Offset < a[j].Offset })
	ids := make(map[string]struct{}, len(a))
	for i, p := range a {
		if p.ID == "" || p.Offset < 0 || p.Size <= 0 || p.Offset > math.MaxInt64-p.Size ||
			p.Level < 0 || !p.Verified || len(p.SHA256) != 64 || p.SHA256 != strings.ToLower(p.SHA256) {
			return nil, ErrInvalid
		}
		if _, e := hex.DecodeString(p.SHA256); e != nil {
			return nil, ErrInvalid
		}
		if strings.ContainsAny(p.ID, "\x00\r\n") {
			return nil, ErrInvalid
		}
		if _, exists := ids[p.ID]; exists {
			return nil, ErrInvalid
		}
		ids[p.ID] = struct{}{}
		if i > 0 && p.Offset < a[i-1].Offset+a[i-1].Size {
			return nil, ErrInvalid
		}
	}
	return a, nil
}
func group(a []Part) Group {
	var size int64
	for _, p := range a {
		size += p.Size
	}
	return Group{Parts: append([]Part(nil), a...), Offset: a[0].Offset, Size: size}
}

// PlanFirstPass groups only level-0 chunks that are physically adjacent.
// Already compacted data is never compacted again in the first pass.
func PlanFirstPass(parts []Part, p Policy) ([]Group, error) {
	if p.MinParts < 2 || p.MaxParts < p.MinParts || p.MaxBytes <= 0 {
		return nil, ErrInvalid
	}
	a, e := ordered(parts)
	if e != nil {
		return nil, e
	}
	var groups []Group
	// Never let an untrusted policy.MaxParts allocate an enormous slice
	// when the input contains only a few metadata records.
	capacity := p.MaxParts
	if capacity > len(a) {
		capacity = len(a)
	}
	pending := make([]Part, 0, capacity)
	var total int64
	flush := func() {
		if len(pending) >= p.MinParts {
			groups = append(groups, group(pending))
		}
		pending = pending[:0]
		total = 0
	}
	for _, c := range a {
		if c.Level != 0 || c.Size > p.MaxBytes {
			flush()
			continue
		}
		if len(pending) > 0 && (pending[len(pending)-1].Offset+pending[len(pending)-1].Size != c.Offset ||
			len(pending) >= p.MaxParts || total > p.MaxBytes-c.Size) {
			flush()
		}
		pending = append(pending, c)
		total += c.Size
	}
	flush()
	return groups, nil
}

// PlanFinalAt confirms complete consecutive coverage of an arbitrary range.
func PlanFinalAt(parts []Part, offset, size int64) (Group, error) {
	if offset < 0 || size <= 0 || offset > math.MaxInt64-size {
		return Group{}, ErrInvalid
	}
	a, e := ordered(parts)
	if e != nil {
		return Group{}, e
	}
	cursor := offset
	for _, p := range a {
		if p.Offset != cursor {
			return Group{}, ErrInvalid
		}
		cursor += p.Size
	}
	if cursor != offset+size {
		return Group{}, ErrInvalid
	}
	return group(a), nil
}

// PlanFinal accepts first-pass aggregates mixed with remaining raw chunks.
func PlanFinal(parts []Part, fullSize int64) (Group, error) {
	return PlanFinalAt(parts, 0, fullSize)
}

// Merge uses one bounded buffer, one source open at a time, and a pipe to
// the destination upload. Nothing is downloaded to a temporary SSD file.
// Uploaded output remains temporary/unpublished; sources are never deleted.
// Results are returned only after an independent Store.Verify.
func Merge(ctx context.Context, s Store, g Group, dest string, bufferBytes int) (Part, error) {
	if s == nil || dest == "" || bufferBytes < 4096 || bufferBytes > 1<<20 {
		return Part{}, ErrInvalid
	}
	verified, e := PlanFinalAt(g.Parts, g.Offset, g.Size)
	if e != nil {
		return Part{}, e
	}
	pr, pw := io.Pipe()
	type report struct {
		digest string
		bytes  int64
		err    error
	}
	done := make(chan report, 1)
	go func() {
		res := report{}
		defer func() { _ = pw.CloseWithError(res.err); done <- res }()
		h := sha256.New()
		buf := make([]byte, bufferBytes)
		for _, p := range verified.Parts {
			if e := ctx.Err(); e != nil {
				res.err = e
				return
			}
			reader, e := s.Open(ctx, p.ID)
			if e != nil {
				res.err = e
				return
			}
			partHash := sha256.New()
			n, e := io.CopyBuffer(io.MultiWriter(pw, h, partHash), io.LimitReader(reader, p.Size+1), buf)
			closeErr := reader.Close()
			if e != nil {
				res.err = e
				return
			}
			if closeErr != nil {
				res.err = closeErr
				return
			}
			if n != p.Size || hex.EncodeToString(partHash.Sum(nil)) != p.SHA256 {
				res.err = ErrCorrupt
				return
			}
			res.bytes += n
		}
		res.digest = hex.EncodeToString(h.Sum(nil))
	}()
	id, uploadErr := s.Upload(ctx, dest, g.Size, pr)
	_ = pr.CloseWithError(uploadErr)
	result := <-done
	if result.err != nil {
		return Part{}, fmt.Errorf("source stream failure: %w", result.err)
	}
	if uploadErr != nil {
		return Part{}, fmt.Errorf("ambiguous output upload (do not retry without reconciliation): %w", uploadErr)
	}
	if id == "" || result.bytes != g.Size {
		return Part{}, ErrUnverified
	}
	if e := s.Verify(ctx, id, g.Size, result.digest); e != nil {
		return Part{}, fmt.Errorf("%w: %v", ErrUnverified, e)
	}
	level := 0
	for _, p := range verified.Parts {
		if p.Level > level {
			level = p.Level
		}
	}
	return Part{ID: id, Offset: g.Offset, Size: g.Size, SHA256: result.digest, Level: level + 1, Verified: true}, nil
}
