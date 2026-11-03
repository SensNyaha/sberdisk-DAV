package chunkfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// FinalStore accepts a full file as a STREAM with a known exact length,
// never a whole-object byte slice. It can independently read back the final
// object and serve POSIX ranges after old chunks have been collected.
type FinalStore interface {
	PutStreamOnce(context.Context, string, int64, io.Reader) error
	OpenFinal(context.Context, string) (io.ReadCloser, error)
	ReadFinalAt(context.Context, string, []byte, int64) (int, error)
}

// GCStore is separately gated and only used after independently verified
// publication. Production cloud deletion remains unimplemented.
type GCStore interface {
	DeleteChunk(context.Context, string) error
	ChunkExists(context.Context, string) (bool, error)
}
type FinalRecord struct {
	Key      string
	SHA256   string
	Size     int64
	Verified bool
	Pruning  bool
	GCDone   bool
	GCKey    string
}

func (v *Volume) FinalState() (FinalRecord, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.m.Final == nil {
		return FinalRecord{}, false
	}
	return *v.m.Final, true
}
func (v *Volume) verifyFinal(ctx context.Context, rec FinalRecord) error {
	if v.finalStore == nil {
		return ErrInvalid
	}
	reader, err := v.finalStore.OpenFinal(ctx, rec.Key)
	if err != nil {
		return fmt.Errorf("%w: final read unavailable: %v", ErrPending, err)
	}
	defer reader.Close()
	h := sha256.New()
	count, err := io.CopyBuffer(h, reader, make([]byte, 256<<10))
	if err != nil {
		return fmt.Errorf("%w: final read failed: %v", ErrPending, err)
	}
	if count != rec.Size || hex.EncodeToString(h.Sum(nil)) != rec.SHA256 {
		return ErrCorrupt
	}
	return reader.Close()
}
func digestStream(ctx context.Context, r io.Reader) (int64, string, error) {
	h := sha256.New()
	n, err := io.CopyBuffer(h, &contextReader{ctx: ctx, reader: r}, make([]byte, 256<<10))
	return n, hex.EncodeToString(h.Sum(nil)), err
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
func validFinalKey(key, id string) bool {
	return strings.HasPrefix(key, "final/"+id+"/") && len(key) < 256 &&
		!strings.Contains(key, "..") && !strings.ContainsAny(key, "\\\x00\r\n")
}

// Finalize requires an explicit trusted final byte count and SHA256 obtained
// independently of the cloud. It creates one durable intent before Put.
// A lost server response is NEVER automatically retried.
func (v *Volume) Finalize(ctx context.Context, key string, size int64, expectedSHA string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return io.ErrClosedPipe
	}
	if v.poisoned || v.m.Pending != nil {
		return ErrPending
	}
	if v.m.Final != nil {
		f := v.m.Final
		if f.Key == key && f.Size == size && f.SHA256 == expectedSHA && f.Verified {
			return nil
		}
		return ErrPending
	}
	if v.finalStore == nil || !validFinalKey(key, v.m.VolumeID) || size != v.m.Size ||
		!validDigest(expectedSHA) || len(v.m.Records) != 0 {
		return ErrInvalid
	}
	// Check cloud-backed source exactly against independent caller supplied
	// digest BEFORE publishing an object and committing the final intent.
	source := v.snapshotStreamLocked(ctx)
	count, sha, err := digestStream(ctx, source)
	source.Close()
	if err != nil {
		return err
	}
	if count != size || sha != expectedSHA {
		return ErrCorrupt
	}
	intent := FinalRecord{Key: key, Size: size, SHA256: expectedSHA}
	prefetchCtx, prefetchCancel := context.WithCancel(ctx)
	defer prefetchCancel()
	source = v.snapshotStreamLocked(prefetchCtx)
	// Prime a fixed 8-MiB window from immutable cloud chunks BEFORE
	// persisting a new final upload intent and starting multipart POST.
	// The previous v104 live provider test returned HTTP 502 when the
	// POST body stalled behind sequential GETs. This prefetch never holds
	// a whole large torrent in memory, and does not retry uncertain POST.
	prefetched, prefetchErr := NewPrefetchedReader(prefetchCtx, source, size, FinalPrefetchBytes)
	if prefetchErr != nil {
		source.Close()
		return prefetchErr
	}
	if prefetchErr = prefetched.Warm(ctx); prefetchErr != nil {
		prefetchCancel()
		prefetched.Close()
		return prefetchErr
	}
	// Only after a complete initial window is available is it safe
	// to create the durable final intent. From this point onward any
	// failed upload remains quarantined and cannot be blindly retried.
	m := v.m
	m.Final = &intent
	if err = v.save(m); err != nil {
		prefetchCancel()
		prefetched.Close()
		return err
	}
	uploadHash := sha256.New()
	reader := io.TeeReader(prefetched, uploadHash)
	err = v.finalStore.PutStreamOnce(ctx, key, size, reader)
	prefetchCancel()
	prefetched.Close()
	if err != nil {
		return fmt.Errorf("%w: final upload uncertain: %v", ErrPending, err)
	}
	if source.pos != size || hex.EncodeToString(uploadHash.Sum(nil)) != expectedSHA {
		return fmt.Errorf("%w: final stream does not match trusted source", ErrPending)
	}
	if err = v.verifyFinal(ctx, intent); err != nil {
		return err
	}
	intent.Verified = true
	m = v.m
	m.Final = &intent
	return v.save(m)
}

// RecoverFinal ONLY independently reads the exact final object; it will not
// retry a POST even if the remote object is missing.
func (v *Volume) RecoverFinal(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return io.ErrClosedPipe
	}
	if v.poisoned || v.m.Pending != nil {
		return ErrPending
	}
	if v.m.Final == nil {
		return ErrInvalid
	}
	if v.m.Final.Verified {
		return nil
	}
	intent := *v.m.Final
	if err := v.verifyFinal(ctx, intent); err != nil {
		return err
	}
	intent.Verified = true
	m := v.m
	m.Final = &intent
	return v.save(m)
}
func (v *Volume) gcCandidates() []string {
	out := make([]string, 0, len(v.m.Blocks)+len(v.m.Retired))
	seen := make(map[string]bool, len(v.m.Blocks)+len(v.m.Retired))
	for _, r := range v.m.Blocks {
		if !seen[r.Key] {
			out = append(out, r.Key)
			seen[r.Key] = true
		}
	}
	for _, r := range v.m.Retired {
		if !seen[r.Key] {
			out = append(out, r.Key)
			seen[r.Key] = true
		}
	}
	return out
}
func (v *Volume) commitDeleted(key string) error {
	m := v.m
	m.Blocks = make(map[string]BlockRef, len(v.m.Blocks))
	for k, ref := range v.m.Blocks {
		if ref.Key != key {
			m.Blocks[k] = ref
		}
	}
	m.Retired = nil
	for _, ref := range v.m.Retired {
		if ref.Key != key {
			m.Retired = append(m.Retired, ref)
		}
	}
	current := *v.m.Final
	if current.GCKey != key {
		return ErrPending
	}
	current.GCKey = ""
	m.Final = &current
	return v.save(m)
}

// GarbageCollect is EXPLICIT and only permitted after the final object has
// been independently checked again. Each irreversible deletion gets its
// own durable intent; a lost DELETE response is never automatically retried.
func (v *Volume) GarbageCollect(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return io.ErrClosedPipe
	}
	if v.poisoned || v.m.Pending != nil || v.m.Final == nil || !v.m.Final.Verified {
		return ErrPending
	}
	gc, ok := v.store.(GCStore)
	if !ok || v.finalStore == nil {
		return ErrInvalid
	}
	if v.m.Final.GCDone {
		return nil
	}
	if v.m.Final.GCKey != "" {
		return ErrPending
	}
	if err := v.verifyFinal(ctx, *v.m.Final); err != nil {
		return err
	}
	if !v.m.Final.Pruning {
		m := v.m
		current := *v.m.Final
		current.Pruning = true
		m.Final = &current
		if err := v.save(m); err != nil {
			return err
		}
	}
	for _, key := range v.gcCandidates() {
		if err := ctx.Err(); err != nil {
			return err
		}
		current := *v.m.Final
		current.GCKey = key
		m := v.m
		m.Final = &current
		if err := v.save(m); err != nil {
			return err
		}
		if err := gc.DeleteChunk(ctx, key); err != nil {
			return fmt.Errorf("%w: cloud chunk delete uncertain: %v", ErrPending, err)
		}
		exists, err := gc.ChunkExists(ctx, key)
		if err != nil || exists {
			return fmt.Errorf("%w: cloud chunk removal not independently confirmed", ErrPending)
		}
		if err := v.commitDeleted(key); err != nil {
			return err
		}
	}
	current := *v.m.Final
	current.GCDone = true
	m := v.m
	m.Final = &current
	return v.save(m)
}

// RecoverGC is a read-only reconciliation of a single uncertain deletion.
// It cannot be called before publication is confirmed.
func (v *Volume) RecoverGC(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return io.ErrClosedPipe
	}
	if v.poisoned || v.m.Final == nil || !v.m.Final.Verified || !v.m.Final.Pruning ||
		v.m.Final.GCKey == "" {
		return ErrInvalid
	}
	gc, ok := v.store.(GCStore)
	if !ok {
		return ErrInvalid
	}
	if err := v.verifyFinal(ctx, *v.m.Final); err != nil {
		return err
	}
	key := v.m.Final.GCKey
	exists, err := gc.ChunkExists(ctx, key)
	if err != nil {
		return err
	}
	if exists {
		return ErrPending
	}
	return v.commitDeleted(key)
}
