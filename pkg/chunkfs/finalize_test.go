package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func finalFixture(t *testing.T) (*Volume, OfflineStore, []byte, string) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	store := OfflineStore{Root: filepath.Join(root, "cloud")}
	v, err := Open(Options{Dir: filepath.Join(root, "volume"), Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	expected := make([]byte, 4*4096+53)
	if err := v.Truncate(ctx, int64(len(expected))); err != nil {
		t.Fatal(err)
	}
	for i := 3; i >= 0; i-- {
		part := bytes.Repeat([]byte{byte(25 + i)}, 4096)
		_, err := v.WriteAt(ctx, part, int64(i*4096))
		if err != nil {
			t.Fatal(err)
		}
		copy(expected[i*4096:], part)
	}
	copy(expected[len(expected)-3:], []byte("END"))
	if _, err := v.WriteAt(ctx, []byte("END"), int64(len(expected)-3)); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	return v, store, expected, filepath.Join(root, "volume")
}
func TestFinalStreamingVerificationAndCleanup(t *testing.T) {
	ctx := context.Background()
	v, store, expected, path := finalFixture(t)
	key := fmt.Sprintf("final/%s/complete.bin", v.m.VolumeID)
	oldKeys := v.RemoteBlocks()
	if len(oldKeys) == 0 {
		t.Fatal("no source chunks")
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest([]byte("wrong"))); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("bad trusted SHA accepted: %v", err)
	}
	if _, ok := v.FinalState(); ok {
		t.Fatal("bad digest created remote mutation intent")
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	rec, ok := v.FinalState()
	if !ok || !rec.Verified || rec.Pruning {
		t.Fatalf("final unverified: %+v", rec)
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal("repeated exact final receipt must be idempotent:", err)
	}
	actual, err := os.ReadFile(filepath.Join(store.Root, filepath.FromSlash(key)))
	if err != nil || !bytes.Equal(actual, expected) {
		t.Fatalf("final file wrong: %v", err)
	}
	if _, err := v.WriteAt(ctx, []byte("no"), 0); !errors.Is(err, ErrPending) {
		t.Fatal("finalized source not sealed")
	}
	if err := v.GarbageCollect(ctx); err != nil {
		t.Fatal(err)
	}
	rec, ok = v.FinalState()
	if !ok || !rec.Verified || !rec.Pruning || !rec.GCDone {
		t.Fatalf("GC status %+v", rec)
	}
	if len(v.RemoteBlocks()) != 0 || len(v.RetiredBlocks()) != 0 {
		t.Fatal("source chunks remain referenced")
	}
	for _, old := range oldKeys {
		exists, err := store.ChunkExists(ctx, old)
		if err != nil || exists {
			t.Fatalf("source not deleted %v %v", old, err)
		}
	}
	got := make([]byte, len(expected))
	n, err := v.ReadAt(ctx, got, 0)
	if err != nil || n != len(got) || !bytes.Equal(got, expected) {
		t.Fatalf("readback from final %d %v", n, err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = Open(Options{Dir: path, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.GarbageCollect(ctx); err != nil {
		t.Fatal("idempotent GC:", err)
	}
	n, err = v.ReadAt(ctx, got, 0)
	if err != nil || n != len(got) || !bytes.Equal(got, expected) {
		t.Fatal("final object lost after restart")
	}
}

type interruptedGCFinalReader struct {
	io.ReadCloser
	closeErr error
	readErr  error
	complete bool
}

func (r *interruptedGCFinalReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p[:min(len(p), 128)])
	if err != nil {
		return n, err
	}
	if r.readErr != nil {
		return n, r.readErr
	}
	if r.complete {
		return n, nil
	}
	return n, io.ErrUnexpectedEOF
}

func (r *interruptedGCFinalReader) Close() error {
	return errors.Join(r.ReadCloser.Close(), r.closeErr)
}

type interruptedGCFinalStore struct {
	OfflineStore
	cuts, opened, deleted int
	closeErr              error
	readErr               error
	closeFailures         int
	completeRead          bool
	deleteAfter           bool
}

func (s *interruptedGCFinalStore) OpenPublished(ctx context.Context, p Publication) (io.ReadCloser, error) {
	r, err := s.OfflineStore.OpenPublished(ctx, p)
	s.opened++
	if err == nil && s.opened <= s.cuts {
		closeErr := s.closeErr
		if s.closeFailures > 0 {
			s.closeFailures--
		} else {
			closeErr = nil
		}
		return &interruptedGCFinalReader{ReadCloser: r, closeErr: closeErr, readErr: s.readErr, complete: s.completeRead}, nil
	}
	return r, err
}

func (s *interruptedGCFinalStore) DeleteChunk(ctx context.Context, key string) error {
	s.deleted++
	err := s.OfflineStore.DeleteChunk(ctx, key)
	if err == nil && s.deleteAfter {
		s.deleteAfter = false
		return errors.New("private uncertain delete response")
	}
	return err
}

func TestRecoverGCReopensOneOpaqueTransportFailure(t *testing.T) {
	ctx := t.Context()
	v, store, expected, path := finalFixture(t)
	const key = "files/recover.bin"
	sourceCount := len(v.RemoteBlocks())
	if sourceCount == 0 {
		t.Fatal("fixture has no source references")
	}
	if err := v.BindPublication(ctx, key); err != nil {
		t.Fatal(err)
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	remote := &interruptedGCFinalStore{OfflineStore: store, deleteAfter: true}
	v, err := Open(Options{Dir: path, Store: remote, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if err = v.GarbageCollect(ctx); !errors.Is(err, ErrPending) {
		t.Fatal("lost delete response did not retain an uncertain GC intent", err)
	}
	if remote.deleted != 1 {
		t.Fatal("initial uncertain delete was not sent exactly once", remote.deleted)
	}
	if err = v.Close(); err != nil {
		t.Fatal(err)
	}
	remote.opened, remote.cuts = 0, 1
	remote.readErr = errors.New("private transport detail")
	remote.closeErr = nil
	v, err = Open(Options{Dir: path, Store: remote, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err = v.RecoverGCWithStore(ctx, remote); err != nil {
		t.Fatal("GET-only recovery did not retry one transport read", err)
	}
	state, ok := v.FinalState()
	if !ok || !state.Pruning || state.GCDone || len(v.RemoteBlocks()) != sourceCount-1 || remote.opened != 2 || remote.deleted != 1 {
		t.Fatal("GET retry weakened exact GC recovery or replayed deletion", state, remote.opened, remote.deleted)
	}
}

func TestRecoverGCRetriesTransportFailureOnFinalClose(t *testing.T) {
	ctx := t.Context()
	v, store, expected, path := finalFixture(t)
	const key = "files/recover-close.bin"
	sourceCount := len(v.RemoteBlocks())
	if err := v.BindPublication(ctx, key); err != nil {
		t.Fatal(err)
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	remote := &interruptedGCFinalStore{OfflineStore: store, deleteAfter: true}
	v, err := Open(Options{Dir: path, Store: remote, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if err = v.GarbageCollect(ctx); !errors.Is(err, ErrPending) || remote.deleted != 1 {
		t.Fatal("lost delete response did not retain one uncertain intent", err, remote.deleted)
	}
	if err = v.Close(); err != nil {
		t.Fatal(err)
	}
	remote.opened, remote.cuts = 0, 1
	remote.completeRead = true
	remote.closeErr = errors.Join(errPublishedIdentityRead, errors.New("private transport detail"))
	remote.closeFailures = 1
	v, err = Open(Options{Dir: path, Store: remote, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err = v.RecoverGCWithStore(ctx, remote); err != nil {
		t.Fatal("GET-only recovery did not reopen after final-close transport error", err)
	}
	state, ok := v.FinalState()
	if !ok || !state.Pruning || state.GCDone || len(v.RemoteBlocks()) != sourceCount-1 || remote.opened != 2 || remote.deleted != 1 {
		t.Fatal("close retry changed GC evidence or replayed deletion", state, remote.opened, remote.deleted)
	}
}

func TestGCReopensInterruptedFinalWithinCumulativeBudget(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		cuts, reserved          int
		maxReads                int64
		completeRead            bool
		closeErr, readErr, want error
	}{
		{name: "complete reread", cuts: 1, reserved: 2, maxReads: 2},
		{name: "opaque transport reread", cuts: 1, reserved: 2, maxReads: 2, readErr: errors.New("private transport detail")},
		{name: "transport error on complete read close", cuts: 1, reserved: 2, maxReads: 2, closeErr: errors.Join(errPublishedIdentityRead, errors.New("private transport detail")), completeRead: true},
		{name: "both interrupted", cuts: 2, reserved: 2, maxReads: 3, want: io.ErrUnexpectedEOF},
		{name: "retry denied by ledger", cuts: 1, reserved: 1, maxReads: 1, want: ErrBudget},
		{name: "interrupted with changed identity", cuts: 1, reserved: 1, maxReads: 2, closeErr: ErrCorrupt, want: ErrCorrupt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			v, store, expected, path := finalFixture(t)
			const key = "files/complete.bin"
			size := int64(len(expected))
			if err := v.BindPublication(ctx, key); err != nil {
				t.Fatal(err)
			}
			if err := v.Finalize(ctx, key, size, digest(expected)); err != nil {
				t.Fatal(err)
			}
			old, err := v.InspectReferences()
			if err != nil {
				t.Fatal(err)
			}
			if err = v.Close(); err != nil {
				t.Fatal(err)
			}
			remote := &interruptedGCFinalStore{OfflineStore: store, cuts: tc.cuts, closeErr: tc.closeErr, readErr: tc.readErr, completeRead: tc.completeRead, closeFailures: 1}
			ledger, err := NewTransferBudget(remote, t.TempDir(), "cleanup-final-eof", tc.maxReads*size, 4096, size)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			v, err = Open(Options{Dir: path, Store: ledger, BlockBytes: 4096, MaxStageBytes: 4096})
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			err = v.GarbageCollect(ctx)
			if !errors.Is(err, tc.want) {
				t.Fatalf("cleanup returned %v, want %v", err, tc.want)
			}
			stats := ledger.Stats()
			if remote.opened != tc.reserved || stats.ReservedBytes != int64(tc.reserved)*size {
				t.Fatalf("final GET accounting differs, opens=%d reserved=%d", remote.opened, stats.ReservedBytes)
			}
			fresh, err := v.InspectReferences()
			if err != nil {
				t.Fatal(err)
			}
			if tc.want != nil {
				if remote.deleted != 0 || old.ManifestSHA256 != fresh.ManifestSHA256 {
					t.Fatal("failed final proof changed the manifest or issued delete calls")
				}
				return
			}
			if remote.deleted != len(old.References) || len(fresh.References) != 0 || !fresh.Final.GCDone {
				t.Fatal("verified reread did not retire the exact original source set")
			}
		})
	}
}

func TestFinalVerificationStopsAfterOneExcessByte(t *testing.T) {
	data := bytes.Repeat([]byte("oversized response"), 1<<16)
	const size = 4096
	body := bytes.NewReader(data)
	err := verifyFinalStream(FinalRecord{Size: size, SHA256: digest(data[:size])}, io.NopCloser(body))
	if !errors.Is(err, ErrCorrupt) || body.Len() != len(data)-size-1 {
		t.Fatalf("oversized final verification consumed %d bytes, err=%v", len(data)-body.Len(), err)
	}
}

func TestFinalizedSyncPreservesPoisonCloseAndCancellation(t *testing.T) {
	v, _, expected, _ := finalFixture(t)
	defer v.Close()
	key := fmt.Sprintf("final/%s/fsync.bin", v.VolumeID())
	ctx := context.Background()
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal("healthy verified final fsync", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := v.Sync(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled finalized fsync accepted", err)
	}
	v.mu.Lock()
	v.poisoned = true
	v.mu.Unlock()
	if err := v.Sync(ctx); !errors.Is(err, ErrPending) {
		t.Fatal("finalized fsync hid poisoned state", err)
	}
	v.mu.Lock()
	v.poisoned = false
	v.mu.Unlock()
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); !errors.Is(err, os.ErrClosed) {
		t.Fatal("finalized fsync hid closed state", err)
	}
}

type uncertainFinalStore struct {
	FinalStore
	count int
}

func (s *uncertainFinalStore) PutStreamOnce(ctx context.Context, k string, n int64, r io.Reader) error {
	s.count++
	if err := s.FinalStore.PutStreamOnce(ctx, k, n, r); err != nil {
		return err
	}
	return errors.New("transport lost response after publish")
}
func TestFinalUploadUncertainNeverRetries(t *testing.T) {
	ctx := context.Background()
	v, store, expected, path := finalFixture(t)
	key := fmt.Sprintf("final/%s/complete.bin", v.m.VolumeID)
	// The uploader simulates successful publication followed by a lost reply.
	f := &uncertainFinalStore{FinalStore: store}
	v.finalStore = f
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); !errors.Is(err, ErrPending) {
		t.Fatalf("uncertain upload: %v", err)
	}
	if f.count != 1 {
		t.Fatal("unexpected final POST count")
	}
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); !errors.Is(err, ErrPending) {
		t.Fatal("retried an uncertain final upload")
	}
	if f.count != 1 {
		t.Fatal("repeated final POST")
	}
	v.Close()
	v, err := Open(Options{Dir: path, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.RecoverFinal(ctx); err != nil {
		t.Fatal("read-only final recovery:", err)
	}
	rec, ok := v.FinalState()
	if !ok || !rec.Verified {
		t.Fatal("verified final not committed")
	}
}

type ambiguousDeleteStore struct {
	OfflineStore
	count int
}

func (s *ambiguousDeleteStore) DeleteChunk(ctx context.Context, key string) error {
	s.count++
	if err := s.OfflineStore.DeleteChunk(ctx, key); err != nil {
		return err
	}
	if s.count == 1 {
		return errors.New("simulated lost delete reply")
	}
	return nil
}
func TestDeleteQuarantineAndReadOnlyReconciliation(t *testing.T) {
	ctx := context.Background()
	v, store, expected, path := finalFixture(t)
	key := fmt.Sprintf("final/%s/complete.bin", v.m.VolumeID)
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	amb := &ambiguousDeleteStore{OfflineStore: store}
	v.store = amb
	if err := v.GarbageCollect(ctx); !errors.Is(err, ErrPending) {
		t.Fatalf("delete should be uncertain: %v", err)
	}
	if amb.count != 1 {
		t.Fatal("unexpected delete call count")
	}
	if err := v.GarbageCollect(ctx); !errors.Is(err, ErrPending) || amb.count != 1 {
		t.Fatal("uncertain delete retried")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err := Open(Options{Dir: path, Store: amb, FinalStore: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := v.RecoverGC(ctx); err != nil {
		t.Fatal("read-only GC reconciliation:", err)
	}
	if err := v.GarbageCollect(ctx); err != nil {
		t.Fatal("resume other objects:", err)
	}
	rec, _ := v.FinalState()
	if !rec.GCDone {
		t.Fatal("delete quarantine stalled cleanup")
	}
	got := make([]byte, len(expected))
	if n, e := v.ReadAt(ctx, got, 0); e != nil || n != len(got) || !bytes.Equal(got, expected) {
		t.Fatal("GC damaged readable final")
	}
}
