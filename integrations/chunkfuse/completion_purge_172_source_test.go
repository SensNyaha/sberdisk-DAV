//go:build linux

package main

import (
	"bytes"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Exercise the 512 MiB inventory shape through the real SDK against the
// local TLS emulator. No real provider calls. One deliberately lost
// response after 144 confirmed purges must be resolved without replay.
func TestCompletionPurge172SourcesBoundedSDKRecovery(t *testing.T) {
	const block = 4096
	const limit = 100_000_000
	const pass = 24
	var trashReads atomic.Int32
	f := newEmptyPurgeFixture(t, purgeFixtureOptions{
		publication: true,
		interceptTrashList: func(_ http.ResponseWriter, _ *http.Request) bool {
			trashReads.Add(1)
			return false
		},
	}, limit)
	f.addJob(t, "large512.bin", bytes.Repeat([]byte{73}, 172*block-37))
	trashReads.Store(0)
	p, sha := f.plan(t)
	if p.SourceObjects != 172 || p.SourceBytes != 172*block || len(p.Contexts) != 1 || f.posts.Load() != 0 {
		t.Fatalf("incorrect purge plan: sources=%d bytes=%d contexts=%d POSTs=%d", p.SourceObjects, p.SourceBytes, len(p.Contexts), f.posts.Load())
	}
	// Three batches (64,64,44), each exhausts both pages of 173 Trash entries.
	if got := trashReads.Load(); got != 6 {
		t.Fatalf("initial exact-ID plan: got %d Trash GETs, want 6", got)
	}
	ctx := t.Context()
	check := func(phase string, count int, unknown bool) completionPurgeTx {
		t.Helper()
		tx, err := f.q.readPurgeTx(sha)
		if err != nil || tx.Phase != phase || tx.MaxSourcesPerPass != pass ||
			len(tx.Attempts) != count || f.posts.Load() != int64(count) {
			t.Fatalf("phase=%s want=%s attempts=%d posts=%d want=%d err=%v", tx.Phase, phase, len(tx.Attempts), f.posts.Load(), count, err)
		}
		for i, obj := range p.Sources {
			want := ""
			if i < count {
				want = "confirmed"
				if unknown && i == count-1 {
					want = "intent"
				}
			}
			if tx.Attempts[obj.Key] != want {
				t.Fatalf("source %d status=%q want=%q", i, tx.Attempts[obj.Key], want)
			}
		}
		if phase != "complete" && !errors.Is(f.q.gcFence(ctx), chunkfs.ErrBusy) {
			t.Fatal("unfinished transaction lost its fence")
		}
		return tx
	}
	for step, count := range []int{24, 48, 72, 96, 120, 144} {
		if step > 0 {
			f.reopenLimit(t, true, true, limit)
		}
		if err := executeCompletionPurgeMode(ctx, f.n, f.q, p, sha, f.journal, f.proof, step > 0, false, nil, pass); err != nil {
			t.Fatalf("pass %d: %v", step+1, err)
		}
		check("paused", count, false)
	}
	f.reopenLimit(t, true, true, limit)
	f.failAt, f.apply = 145, true
	if err := executeCompletionPurgeMode(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false, nil, pass); !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("lost response was not quarantined: %v", err)
	}
	check("blocked", 145, true)
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false); err == nil {
		t.Fatal("resume accepted unresolved original intent")
	}
	check("blocked", 145, true)
	f.reopenLimit(t, false, true, limit)
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true); err != nil {
		t.Fatalf("GET-only recovery: %v", err)
	}
	check("recovered", 145, false)
	for _, count := range []int{169, 172} {
		f.reopenLimit(t, true, true, limit)
		if err := executeCompletionPurgeMode(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false, nil, pass); err != nil {
			t.Fatalf("resume at %d: %v", count, err)
		}
		phase := "paused"
		if count == 172 {
			phase = "complete"
		}
		check(phase, count, false)
	}
	tx := check("complete", 172, false)
	if !tx.QuotaObserved || tx.QuotaAfter.AvailableBytes-tx.QuotaBefore.AvailableBytes != p.SourceBytes {
		t.Fatal("exact quota delta mismatch")
	}
	f.reopenLimit(t, false, true, limit)
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true); err != nil || f.posts.Load() != 172 {
		t.Fatalf("terminal GET-only review: POSTs=%d err=%v", f.posts.Load(), err)
	}
	if err := f.q.gcFence(ctx); err != nil {
		t.Fatalf("terminal fence retained: %v", err)
	}
	f.verifyFinals(t)
	t.Log("PURGE_172_SDK_RECOVERY_PASS posts=172 lost_response_at=145 no_replay=true exact_quota=true cold_final=true")
}
