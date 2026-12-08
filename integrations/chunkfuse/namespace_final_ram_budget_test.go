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
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// Uses the ordinary persistent namespace and its real per-file volumes.
// A blocked POST for file A holds the shared RAM budget. File B MUST
// fail before a cloud upload intent, then succeed after file A finishes.
func TestV109NamespaceRAMAdmissionSharedAcrossIndependentFiles(t *testing.T) {
	const block int64 = 1 << 20
	const size int64 = 18 << 20
	base := t.TempDir()
	store := &v107HoldingFinalStore{
		OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")},
		reached:      make(chan struct{}),
		release:      make(chan struct{}),
	}
	ns, err := openNamespaceWithConfig(filepath.Join(base, "state"), store.OfflineStore, block, 2<<20, 4<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	cache, err := chunkfs.NewReadCache(store, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	ns.store = cache
	ns.readCache = cache
	budget, err := chunkfs.NewFinalRAMBudget(8<<20, 2)
	if err != nil {
		t.Fatal(err)
	}
	ns.finalRAMBudget = budget
	ctx, cancel := context.WithTimeout(context.Background(), 85*time.Second)
	defer cancel()
	type fixture struct {
		id, key, sha string
		data         []byte
	}
	makeFile := func(name string, pattern byte) fixture {
		t.Helper()
		item, err := ns.create(nsRoot, name, "file")
		if err != nil {
			t.Fatal(err)
		}
		v := ns.volume(item.ID)
		buf := bytes.Repeat([]byte{pattern}, int(size))
		for off := int64(0); off < size; off += block {
			n, err := v.WriteAt(ctx, buf[int(off):int(off+block)], off)
			if err != nil || int64(n) != block {
				t.Fatalf("stage %s at %d: n=%d err=%v", name, off, n, err)
			}
		}
		if err := v.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(buf)
		return fixture{id: item.ID, data: buf, key: fmt.Sprintf("final/%s/v109.bin", v.VolumeID()), sha: hex.EncodeToString(h[:])}
	}
	a := makeFile("alpha.bin", 0x55)
	b := makeFile("beta.bin", 0x91)
	done := make(chan error, 1)
	go func() { done <- ns.volume(a.id).Finalize(ctx, a.key, size, a.sha) }()
	select {
	case <-store.reached:
	case <-ctx.Done():
		t.Fatal("first upload never began")
	}
	used, limit, _, _ := budget.Stats()
	if used != 8<<20 || limit != 8<<20 {
		t.Fatalf("first finalizer did not reserve budget: used=%d limit=%d", used, limit)
	}
	if err := ns.volume(b.id).Finalize(ctx, b.key, size, b.sha); !errors.Is(err, chunkfs.ErrBudget) {
		t.Fatalf("second independent file was incorrectly admitted: %v", err)
	}
	if _, pending := ns.volume(b.id).FinalState(); pending {
		t.Fatal("rejected upload created durable final POST intent")
	}
	close(store.release)
	if err := <-done; err != nil {
		t.Fatalf("first final failed: %v", err)
	}
	used, _, _, _ = budget.Stats()
	if used != 0 {
		t.Fatal("first final failed to release shared RAM")
	}
	if err := ns.volume(b.id).Finalize(ctx, b.key, size, b.sha); err != nil {
		t.Fatalf("safe retry of second final after admission release failed: %v", err)
	}
	for _, f := range []fixture{a, b} {
		state, verified := ns.volume(f.id).FinalState()
		if !verified || !state.Verified {
			t.Fatalf("final not verified for %s", f.id)
		}
		reader, err := store.OpenFinal(ctx, f.key)
		if err != nil {
			t.Fatal(err)
		}
		actual, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil || !bytes.Equal(actual, f.data) {
			t.Fatalf("final readback differs for %s: %v", f.id, err)
		}
	}
	used, _, active, _ := budget.Stats()
	if used != 0 || active != 0 {
		t.Fatalf("shared budget leaks after both finals: used=%d activeGETs=%d", used, active)
	}
	t.Log("V109_TWO_INDEPENDENT_FUSE_FILES_SHARE_RAM_BUDGET_AND_SAFE_RETRY_PASS")
}
