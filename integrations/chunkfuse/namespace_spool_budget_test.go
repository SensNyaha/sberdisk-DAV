//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type v107HoldingFinalStore struct {
	chunkfs.OfflineStore
	reached chan struct{}
	release chan struct{}
	one     sync.Once
}

func (s *v107HoldingFinalStore) PutStreamOnce(ctx context.Context, key string, size int64, source io.Reader) error {
	blocked := false
	s.one.Do(func() { blocked = true; close(s.reached) })
	if blocked {
		select {
		case <-s.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return s.OfflineStore.PutStreamOnce(ctx, key, size, source)
}

func TestV107NamespaceSharesSpoolAdmissionAcrossIndependentFiles(t *testing.T) {
	const block int64 = 1 << 20
	const logical int64 = 18 << 20
	base := t.TempDir()
	store := &v107HoldingFinalStore{
		OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")},
		reached:      make(chan struct{}), release: make(chan struct{}),
	}
	ns, err := openNamespaceWithConfig(filepath.Join(base, "state"), store.OfflineStore, block, 2<<20, 4<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	// The namespace remains bound to its original offline root. Wrap its
	// store only for this test to hold a final POST while another file
	// tries to reserve the same shared SSD capacity.
	cache, err := chunkfs.NewReadCache(store, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	ns.store = cache
	ns.readCache = cache
	// Lower ONLY the test budget. Production namespaces use 64 MiB.
	budget, err := chunkfs.NewSpoolBudget(32<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	ns.spoolBudget = budget
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	type item struct {
		id      string
		payload []byte
		key     string
		sha     string
	}
	makeFile := func(label string, seed byte) item {
		t.Helper()
		meta, err := ns.create(nsRoot, label, "file")
		if err != nil {
			t.Fatal(err)
		}
		buf := bytes.Repeat([]byte{seed}, int(logical))
		v := ns.volume(meta.ID)
		for off := int64(0); off < logical; off += block {
			n, err := v.WriteAt(ctx, buf[int(off):int(off+block)], off)
			if err != nil || int64(n) != block {
				t.Fatalf("write %s offset=%d n=%d: %v", label, off, n, err)
			}
		}
		if err := v.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(buf)
		return item{id: meta.ID, payload: buf, key: fmt.Sprintf("final/%s/v107-complete.bin", v.VolumeID()),
			sha: hex.EncodeToString(hash[:])}
	}
	a := makeFile("alpha.bin", 0x56)
	b := makeFile("beta.bin", 0x9c)
	first := make(chan error, 1)
	go func() { first <- ns.volume(a.id).Finalize(ctx, a.key, logical, a.sha) }()
	select {
	case <-store.reached:
	case <-ctx.Done():
		t.Fatal("first multipart did not reach SDK final gate")
	}
	used, limit := budget.Stats()
	if used != logical || limit != 32<<20 {
		t.Fatalf("first finalization did not reserve shared capacity: used=%d cap=%d", used, limit)
	}
	// Second file is independently verified but its 18-MiB spool would
	// overcommit the same 32-MiB namespace budget. It MUST refuse before
	// persisting a final upload intent.
	err = ns.volume(b.id).Finalize(ctx, b.key, logical, b.sha)
	if !errors.Is(err, chunkfs.ErrBudget) {
		t.Fatalf("second simultaneous finalization not blocked: %v", err)
	}
	if _, pending := ns.volume(b.id).FinalState(); pending {
		t.Fatal("denied second upload accidentally committed final intent")
	}
	used, _ = budget.Stats()
	if used != logical {
		t.Fatalf("rejected spool changed shared used bytes: %d", used)
	}
	close(store.release)
	if err = <-first; err != nil {
		t.Fatalf("first final not published: %v", err)
	}
	used, _ = budget.Stats()
	if used != 0 {
		t.Fatalf("completed first spool retained quota: %d", used)
	}
	if err := ns.volume(b.id).Finalize(ctx, b.key, logical, b.sha); err != nil {
		t.Fatalf("second file could not safely finalize after release: %v", err)
	}
	for _, file := range []item{a, b} {
		rec, ok := ns.volume(file.id).FinalState()
		if !ok || !rec.Verified {
			t.Fatalf("file %s not verified", file.id)
		}
		reader, err := store.OpenFinal(ctx, file.key)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil || !bytes.Equal(got, file.payload) {
			t.Fatalf("bad independent final bytes: %s: %v", file.id, err)
		}
	}
	used, _ = budget.Stats()
	if used != 0 {
		t.Fatal("second successful final retained SSD budget")
	}
	t.Log("V107_TWO_INDEPENDENT_NAMESPACE_FILES_SHARE_LIMIT_AND_RESUME_PASS")
}
