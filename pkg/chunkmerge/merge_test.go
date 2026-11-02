package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

type localStore struct{ dir string }

func (s *localStore) file(id string) string { return filepath.Join(s.dir, id) }
func (s *localStore) Open(_ context.Context, id string) (io.ReadCloser, error) {
	return os.Open(s.file(id))
}
func (s *localStore) Upload(ctx context.Context, id string, size int64, src io.Reader) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	f, e := os.OpenFile(s.file(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	defer f.Close()
	n, e := io.CopyBuffer(f, src, make([]byte, 64*1024))
	if e != nil {
		return "", e
	}
	if n != size {
		return "", ErrInvalid
	}
	return id, nil
}
func (s *localStore) Verify(ctx context.Context, id string, size int64, sha string) error {
	f, e := os.Open(s.file(id))
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.CopyBuffer(h, f, make([]byte, 64*1024))
	if e != nil {
		return e
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != sha {
		return ErrUnverified
	}
	return ctx.Err()
}
func (s *localStore) seed(t *testing.T, id string, size int64, fill byte) Part {
	t.Helper()
	f, e := os.OpenFile(s.file(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	buf := make([]byte, 32<<10)
	for i := range buf {
		buf[i] = fill
	}
	h := sha256.New()
	var n int64
	for n < size {
		amount := int64(len(buf))
		if amount > size-n {
			amount = size - n
		}
		if _, e = f.Write(buf[:int(amount)]); e != nil {
			t.Fatal(e)
		}
		_, _ = h.Write(buf[:int(amount)])
		n += amount
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	return Part{ID: id, Size: size, SHA256: hex.EncodeToString(h.Sum(nil)), Verified: true}
}
func TestFirstPassAndFinalTwoPassPlan(t *testing.T) {
	s := &localStore{dir: t.TempDir()}
	parts := make([]Part, 0, 100)
	var offset int64
	for i := 0; i < 100; i++ {
		part := s.seed(t, "part"+strconv.Itoa(i), 16<<10, byte(i))
		part.Offset = offset
		offset += part.Size
		parts = append(parts, part)
	}
	groups, e := PlanFirstPass(parts, Policy{MinParts: 24, MaxParts: 40, MaxBytes: 40 * (16 << 10)})
	if e != nil || len(groups) != 2 {
		t.Fatalf("expected two groups of 40 and tail 20 (not merged): %d %v", len(groups), e)
	}
	if groups[0].Size != 40*(16<<10) || groups[1].Size != 40*(16<<10) {
		t.Fatal("wrong aggregation")
	}
	ctx := context.Background()
	first, e := Merge(ctx, s, groups[0], "group1.tmp", 128<<10)
	if e != nil {
		t.Fatal(e)
	}
	second, e := Merge(ctx, s, groups[1], "group2.tmp", 128<<10)
	if e != nil {
		t.Fatal(e)
	}
	finalParts := []Part{first, second}
	finalParts = append(finalParts, parts[80:]...)
	full, e := PlanFinal(finalParts, offset)
	if e != nil {
		t.Fatal(e)
	}
	result, e := Merge(ctx, s, full, "film.bin", 128<<10)
	if e != nil {
		t.Fatal(e)
	}
	if !result.Verified || result.Size != offset || result.Level != 2 {
		t.Fatalf("invalid final %+v", result)
	}
	// Source files are NEVER deleted: they remain available for inspection.
	for _, p := range parts {
		if _, e = os.Stat(s.file(p.ID)); e != nil {
			t.Fatal("source unexpectedly removed", e)
		}
	}
	if _, e := os.Stat(s.file("film.bin")); e != nil {
		t.Fatal(e)
	}
}
func TestPolicyGapsAndNoRepeatedFirstPass(t *testing.T) {
	sha := hex.EncodeToString(make([]byte, 32))
	p := []Part{
		{ID: "a", Offset: 0, Size: 20, SHA256: sha, Verified: true},
		{ID: "b", Offset: 20, Size: 20, SHA256: sha, Verified: true},
		{ID: "c", Offset: 100, Size: 20, SHA256: sha, Verified: true},
		{ID: "d", Offset: 120, Size: 20, SHA256: sha, Verified: true},
		{ID: "already", Offset: 140, Size: 40, SHA256: sha, Verified: true, Level: 1},
	}
	groups, e := PlanFirstPass(p, Policy{MinParts: 2, MaxParts: 100, MaxBytes: 1000})
	if e != nil || len(groups) != 2 {
		t.Fatalf("gaps must split groups: %d %v", len(groups), e)
	}
	if _, e = PlanFinal(p, 180); !errors.Is(e, ErrInvalid) {
		t.Fatal("expected to reject missing bytes", e)
	}
	p[2].Offset = 30
	if _, e = PlanFirstPass(p, Policy{MinParts: 2, MaxParts: 100, MaxBytes: 1000}); !errors.Is(e, ErrInvalid) {
		t.Fatal("overlap not rejected", e)
	}
}
func TestCorruptionNeverPublishesVerifiedPart(t *testing.T) {
	s := &localStore{dir: t.TempDir()}
	first := s.seed(t, "in1", 8192, 'a')
	second := s.seed(t, "in2", 8192, 'b')
	second.Offset = 8192
	second.SHA256 = first.SHA256 // simulated trusted manifest lies about second part
	g, e := PlanFinal([]Part{first, second}, 16384)
	if e != nil {
		t.Fatal(e)
	}
	_, e = Merge(context.Background(), s, g, "bad-output.tmp", 128<<10)
	if !errors.Is(e, ErrCorrupt) {
		t.Fatalf("corruption not rejected: %v", e)
	}
	for _, p := range []Part{first, second} {
		if _, e = os.Stat(s.file(p.ID)); e != nil {
			t.Fatal("source deleted", e)
		}
	}
}
func TestLarge128MiBStreamingNoFullRAMBuffer(t *testing.T) {
	if testing.Short() {
		t.Skip("large local-only smoke")
	}
	s := &localStore{dir: t.TempDir()}
	const total int64 = 128 << 20
	const chunk int64 = 8 << 20
	parts := make([]Part, 16)
	for i := range parts {
		p := s.seed(t, "large"+strconv.Itoa(i), chunk, byte(i+1))
		p.Offset = int64(i) * chunk
		parts[i] = p
	}
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	g, e := PlanFinal(parts, total)
	if e != nil {
		t.Fatal(e)
	}
	result, e := Merge(context.Background(), s, g, "large128MiB.tmp", 128<<10)
	if e != nil {
		t.Fatal(e)
	}
	if result.Size != total || result.Level != 1 {
		t.Fatal("unexpected final aggregate")
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	if after.Alloc > before.Alloc+32<<20 {
		t.Fatalf("128MiB compaction increased retained RAM too much: before=%d after=%d", before.Alloc, after.Alloc)
	}
	if _, e = os.Stat(s.file("large128MiB.tmp")); e != nil {
		t.Fatal(e)
	}
}
