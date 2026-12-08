//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Simulate a transient provider metadata HTTP 502 in the *read-only*
// preflight of a bounded GC continuation. No new source intent/POST may be
// dispatched. A later independently verified resume may proceed only from
// previously unattempted keys; both finals must remain intact throughout.
type gcMetadata502ProofStore struct {
	*gcExecutionStore
	failKey     string
	unavailable atomic.Bool
	rejected    atomic.Int32
}

func (s *gcMetadata502ProofStore) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	if key == s.failKey && s.unavailable.Load() {
		s.rejected.Add(1)
		return chunkfs.ObjectIdentity{}, &sdk.APIError{Operation: "metadata", StatusCode: http.StatusBadGateway}
	}
	return s.gcExecutionStore.InspectObject(ctx, key)
}

func TestGCExecutionResumeHTTP502MetadataCannotReplayConfirmedDeletes(t *testing.T) {
	ctx := t.Context()
	n, q, p, sha, store := makeGCExecutionPlan(t, true)
	if p.SourceObjects != 12 || len(p.Files) < 2 {
		t.Fatalf("fixture unexpectedly changed: sources=%d files=%d", p.SourceObjects, len(p.Files))
	}
	proof := &gcMetadata502ProofStore{gcExecutionStore: store, failKey: p.Files[0].Final.Key}
	for step := 0; step < 2; step++ {
		if err := executeCompletionGCBounded(ctx, n, q, p, sha, "", proof, noGCQuarantine, step > 0, false, 5); err != nil {
			t.Fatalf("bounded pass %d: %v", step+1, err)
		}
	}
	before, err := os.ReadFile(filepath.Join(q.dir, gcTxName(sha)))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := q.readGCTx(sha)
	if err != nil || tx.Phase != "paused" || len(tx.Attempts) != 10 || len(store.deletes) != 10 {
		t.Fatalf("expected ten confirmed source deletions: phase=%q attempts=%d deletes=%d err=%v", tx.Phase, len(tx.Attempts), len(store.deletes), err)
	}
	proof.unavailable.Store(true)
	err = executeCompletionGCBounded(ctx, n, q, p, sha, "", proof, noGCQuarantine, true, false, 5)
	if !sdk.IsStatus(err, http.StatusBadGateway) || proof.rejected.Load() == 0 {
		t.Fatalf("injected 502 was not preserved: rejected=%d err=%v", proof.rejected.Load(), err)
	}
	after, e := os.ReadFile(filepath.Join(q.dir, gcTxName(sha)))
	if e != nil || !bytes.Equal(before, after) || len(store.deletes) != 10 {
		t.Fatalf("502 mutated confirmed receipt or attempted a deletion: deletes=%d readErr=%v", len(store.deletes), e)
	}
	if e = q.gcFence(ctx); !errors.Is(e, chunkfs.ErrBusy) {
		t.Fatalf("GC fence released by metadata 502: %v", e)
	}
	for _, f := range p.Files {
		r, readErr := n.volume(f.ID).InspectReferences()
		if readErr != nil || r.Final == nil || !r.Final.Verified || r.Final.GCKey != "" {
			t.Fatalf("protected final changed after 502: %s %v", f.File, readErr)
		}
	}
	proof.unavailable.Store(false)
	if err = executeCompletionGCBounded(ctx, n, q, p, sha, "", proof, noGCQuarantine, true, false, 5); err != nil {
		t.Fatalf("controlled resume from unchanged receipts failed: %v", err)
	}
	tx, err = q.readGCTx(sha)
	if err != nil || tx.Phase != "complete" || len(tx.Attempts) != 12 || len(store.deletes) != 12 {
		t.Fatalf("controlled last pass failed: attempts=%d deletes=%d phase=%s err=%v", len(tx.Attempts), len(store.deletes), tx.Phase, err)
	}
	seen := map[string]bool{}
	for _, key := range store.deletes {
		if seen[key] {
			t.Fatal("duplicate delete dispatched", key)
		}
		seen[key] = true
	}
	if err = q.gcFence(ctx); err != nil {
		t.Fatalf("completed GC fence retained: %v", err)
	}
	if err = executeCompletionGC(ctx, n, q, p, sha, "", proof, noGCQuarantine, false, false); err != nil || len(store.deletes) != 12 {
		t.Fatalf("complete replay performed a delete: %v", err)
	}
}
