//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type postConfirmedFinalFailure struct {
	*chunkfs.NetworkStore
	confirmed atomic.Bool
	failed    atomic.Bool
}

func (p *postConfirmedFinalFailure) PurgeOwned(ctx context.Context, key string, id chunkfs.ObjectIdentity) error {
	if e := p.NetworkStore.PurgeOwned(ctx, key, id); e != nil {
		return e
	}
	p.confirmed.Store(true)
	return nil
}
func (p *postConfirmedFinalFailure) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	if p.confirmed.Load() && strings.HasPrefix(key, "final/") && p.failed.CompareAndSwap(false, true) {
		return chunkfs.ObjectIdentity{}, fmt.Errorf("secret-provider-path-cookie: %w", io.ErrUnexpectedEOF)
	}
	return p.NetworkStore.InspectObject(ctx, key)
}

func TestOwnerPurgeLoopLogsPostConfirmedFinalFailureAndRecoversWithoutPost(t *testing.T) {
	f, cfg := ownerPurgeFixture(t)
	proof := &postConfirmedFinalFailure{NetworkStore: f.proof}
	w := &completionOwnerPurgeWorker{cfg: cfg, proof: proof, done: map[string]bool{}}
	f.q.ownerPurge = w
	file := filepath.Join(t.TempDir(), "owner.log")
	out, e := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	previous := log.Writer()
	log.SetOutput(out)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	done := make(chan struct{})
	go func() { defer close(done); f.q.run(ctx, f.n) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("same owner loop terminal unconfirmed")
		}
		log.SetOutput(previous)
		out.Close()
	}()
	var text string
	for {
		data, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		text = string(data)
		if strings.Contains(text, "CHUNKFS_OWNER_PURGE_STOPPED_RETAIN_POLICY_INTENT") {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("controlled failure never reached owner loop")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	<-done
	if !w.stopped.Load() || !proof.failed.Load() || !strings.Contains(text, "CHUNKFS_CLEANUP_FAILURE stage=result cause=unexpected_eof object=final step=metadata_before") || strings.Contains(text, "secret") {
		t.Fatal("purge owner hid cause/stage or leaked private error text")
	}
	tx := singleOwnerPurgeTx(t, f.q)
	if tx.Phase != "blocked" || len(tx.Attempts) != tx.Plan.SourceObjects || tx.QuotaObserved {
		t.Fatal("post-confirmed failure lost exact pending terminal state")
	}
	for _, state := range tx.Attempts {
		if state != "confirmed" {
			t.Fatal("confirmed POST was downgraded")
		}
	}
	posts := f.posts.Load()
	if posts != int64(tx.Plan.SourceObjects) {
		t.Fatal("unexpected mutation count before GET recovery")
	}
	if e = checkGCReviewJournal(context.Background(), f.root, f.journal); e != nil {
		t.Fatal("confirmed purge left unknown SDK intent", e)
	}
	fresh := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e = fresh.ready(context.Background(), f.n, f.q); !errors.Is(e, chunkfs.ErrPending) || f.posts.Load() != posts {
		t.Fatal("fresh owner replayed blocked completed effects", e)
	}
	f.reopen(t, false, true)
	if e = executeCompletionPurge(context.Background(), f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, false, true); e != nil {
		t.Fatal("separate nil-writer final recovery", e)
	}
	after, e := f.q.readPurgeTx(tx.PlanSHA256)
	if e != nil || after.Phase != "complete" || len(after.Attempts) != len(tx.Attempts) || f.posts.Load() != posts {
		t.Fatal("GET-only recovery replayed confirmed effects", e)
	}
	f.verifyFinals(t)
}
