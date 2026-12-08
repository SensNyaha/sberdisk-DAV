//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type batchProbeStore struct {
	chunkfs.OfflineStore
	entered  chan struct{}
	release  <-chan struct{}
	failBeta bool
	calls    atomic.Int32
}

func (s *batchProbeStore) PutStreamOnce(ctx context.Context, key string, size int64, r io.Reader) error {
	s.calls.Add(1)
	if s.entered != nil {
		s.entered <- struct{}{}
	}
	if s.release != nil {
		select {
		case <-s.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if s.failBeta && strings.HasSuffix(key, "/beta.bin") {
		return errors.New("uncertain fixture POST")
	}
	return s.OfflineStore.PutStreamOnce(ctx, key, size, r)
}

func batchFixture(t *testing.T, store *batchProbeStore) (*namespace, []finalBatchEntry) {
	t.Helper()
	ns, err := openNamespaceWithConfig(filepath.Join(t.TempDir(), "state"), store.OfflineStore, 4096, 8192, 16384, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ns.close)
	cache, err := chunkfs.NewReadCache(store, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	ns.store, ns.readCache = cache, cache
	var entries []finalBatchEntry
	for i, name := range []string{"alpha.bin", "beta.bin"} {
		it, err := ns.create(nsRoot, name, "file")
		if err != nil {
			t.Fatal(err)
		}
		v := ns.volume(it.ID)
		p := bytes.Repeat([]byte{byte(i + 31)}, 4096)
		if n, err := v.WriteAt(context.Background(), p, 0); err != nil || n != len(p) {
			t.Fatal("fixture write")
		}
		if err := v.Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(p)
		entries = append(entries, finalBatchEntry{name, int64(len(p)), hex.EncodeToString(h[:])})
	}
	return ns, entries
}

func TestV121BatchRunsTwoFinalizersWithSharedReservation(t *testing.T) {
	release := make(chan struct{})
	store := &batchProbeStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(t.TempDir(), "cloud")}, entered: make(chan struct{}, 2), release: release}
	ns, entries := batchFixture(t, store)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- finalizeBatch(ctx, ns, entries) }()
	for i := 0; i < 2; i++ {
		select {
		case <-store.entered:
		case <-ctx.Done():
			t.Fatal("both finalizers did not start")
		}
	}
	used, limit, _, _ := ns.finalRAMBudget.Stats()
	if used != 24<<20 || used > limit || ns.finalRAMBudget.PeakBytes() != used {
		t.Fatalf("shared reservation=%d limit=%d", used, limit)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := finalizeBatch(ctx, ns, entries); err != nil {
		t.Fatal(err)
	}
	if store.calls.Load() != 2 {
		t.Fatal("verified finals were uploaded twice")
	}
	for _, e := range entries {
		it, _ := ns.child(nsRoot, e.File)
		f, ok := ns.volume(it.ID).FinalState()
		if !ok || !f.Verified {
			t.Fatal("missing verified final")
		}
	}
}

func TestV121BatchChecksAllPathsBeforeStartingAnyFinal(t *testing.T) {
	store := &batchProbeStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(t.TempDir(), "cloud")}}
	ns, entries := batchFixture(t, store)
	entries[1].File = "missing.bin"
	if finalizeBatch(context.Background(), ns, entries) == nil {
		t.Fatal("missing file accepted")
	}
	if store.calls.Load() != 0 {
		t.Fatal("preflight failure started a POST")
	}
	it, _ := ns.child(nsRoot, "alpha.bin")
	if _, ok := ns.volume(it.ID).FinalState(); ok {
		t.Fatal("preflight failure created a final intent")
	}
}

func TestV121BatchPreflightsFinalObjectKeyLength(t *testing.T) {
	store := &batchProbeStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(t.TempDir(), "cloud")}}
	ns, entries := batchFixture(t, store)
	name := strings.Repeat("x", 230)
	if err := ns.rename(nsRoot, "beta.bin", nsRoot, name, false); err != nil {
		t.Fatal(err)
	}
	entries[1].File = name
	if finalizeBatch(context.Background(), ns, entries) == nil || store.calls.Load() != 0 {
		t.Fatal("invalid final key started another item's publication")
	}
}

func TestV121BatchPartialFailureRetainsIntentAndNeverReposts(t *testing.T) {
	store := &batchProbeStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(t.TempDir(), "cloud")}, failBeta: true}
	ns, entries := batchFixture(t, store)
	if err := finalizeBatch(context.Background(), ns, entries); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("uncertainty not preserved", err)
	}
	a, _ := ns.child(nsRoot, "alpha.bin")
	b, _ := ns.child(nsRoot, "beta.bin")
	af, aok := ns.volume(a.ID).FinalState()
	bf, bok := ns.volume(b.ID).FinalState()
	if !aok || !af.Verified || !bok || bf.Verified {
		t.Fatal("per-file results not retained")
	}
	if finalizeBatch(context.Background(), ns, entries) == nil || store.calls.Load() != 2 {
		t.Fatal("uncertain final POST retried")
	}
}

func TestV121BatchManifestRejectsUnsafeOrAmbiguousInput(t *testing.T) {
	valid := finalBatchEntry{"dir/file.bin", 0, strings.Repeat("0", 64)}
	for _, entries := range [][]finalBatchEntry{nil, {valid, valid}, {{"../file", 0, valid.SHA256}}, {{"/file", 0, valid.SHA256}}, {{"file", -1, valid.SHA256}}, {{"file", 0, "bad"}}} {
		if validateFinalBatch(entries) == nil {
			t.Fatal("unsafe manifest accepted")
		}
	}
	for _, body := range []string{`[{"file":"a","size":0,"sha256":"` + valid.SHA256 + `","unknown":1}]`, `[] {}`, `null`} {
		file := filepath.Join(t.TempDir(), "manifest.json")
		if os.WriteFile(file, []byte(body), 0600) != nil {
			t.Fatal("fixture")
		}
		if _, err := readFinalBatch(file); err == nil {
			t.Fatal("ambiguous JSON accepted")
		}
	}
}

func TestV121BatchUploadApprovalAndWriterUseSameActionClassification(t *testing.T) {
	c := testLiveConfig(t)
	c.Action = "finalize-batch"
	if !c.needsWriter() || validateLiveConfig(c) != nil {
		t.Fatal("approved batch lacks SDK writer classification")
	}
	c.ApproveWrites = false
	if validateLiveConfig(c) == nil {
		t.Fatal("batch bypasses explicit write approval")
	}
	for _, action := range []string{"preflight", "recover-final", "recover-cleanup", "canary-check"} {
		c.Action = action
		if c.needsWriter() {
			t.Fatal("read-only action creates SDK writer")
		}
	}
	c.Action = "mount"
	c.ReadOnly = true
	if c.needsWriter() {
		t.Fatal("RO mount creates writer")
	}
}

func TestV121BatchSerializesFinalsWhoseReservationsCannotFitTogether(t *testing.T) {
	const size int64 = 33 << 20
	store := &batchProbeStore{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(t.TempDir(), "cloud")}}
	// An 8 MiB block uses the 40 MiB serial reservation. Two 4 MiB
	// read-ahead finalizers now fit under the shared budget.
	ns, err := openNamespaceWithConfig(filepath.Join(t.TempDir(), "state"), store.OfflineStore, 8<<20, 8<<20, 16<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	cache, err := chunkfs.NewReadCache(store, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	ns.store, ns.readCache = cache, cache
	h := sha256.New()
	zero := make([]byte, 64<<10)
	for off := int64(0); off < size; off += int64(len(zero)) {
		h.Write(zero)
	}
	var entries []finalBatchEntry
	for _, name := range []string{"alpha.bin", "beta.bin"} {
		item, err := ns.create(nsRoot, name, "file")
		if err != nil {
			t.Fatal(err)
		}
		if err := ns.volume(item.ID).Truncate(context.Background(), size); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, finalBatchEntry{name, size, hex.EncodeToString(h.Sum(nil))})
	}
	if err := finalizeBatch(context.Background(), ns, entries); err != nil {
		t.Fatal(err)
	}
	if store.calls.Load() != 2 || ns.finalRAMBudget.PeakBytes() != 40<<20 {
		t.Fatal("large-block finalizers were not serialized within the existing budget")
	}
}
