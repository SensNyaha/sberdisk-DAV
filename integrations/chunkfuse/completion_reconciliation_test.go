//go:build linux

package main

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type reconcileFaultStore struct {
	chunkfs.OfflineStore
	applied bool
	posts   int
}

func (s *reconcileFaultStore) PutPublishedOnce(ctx context.Context, p chunkfs.Publication, src io.Reader) error {
	s.posts++
	if s.applied {
		if err := s.OfflineStore.PutPublishedOnce(ctx, p, src); err != nil {
			return err
		}
	}
	return io.ErrUnexpectedEOF
}

func TestOrdinaryWorkerAutomaticallyReconcilesWithoutReposting(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(fmt.Sprint(applied), func(t *testing.T) {
			n, q, meta, _, cloud := ordinaryCompletionFixture(t)
			n.autoReconcilePublication = true
			ctx := t.Context()
			step := func() error { return q.processTracked(ctx, n, meta.InfoHash, nil, true) }
			var j completionJob
			var err error
			for i := 0; i < 16; i++ {
				if err = step(); err != nil {
					t.Fatal(err)
				}
				j, err = q.readJob(meta.InfoHash)
				if err != nil || j.State != "pending" {
					break
				}
			}
			if err != nil || j.State != "verified" {
				t.Fatalf("expected seal: %s %v", j.State, err)
			}
			file := j.Entries[0]
			fault := &reconcileFaultStore{OfflineStore: cloud, applied: applied}
			old := n.volume(file.ID)
			if err := old.Close(); err != nil {
				t.Fatal(err)
			}
			v, err := chunkfs.Open(chunkfs.Options{Dir: n.volumePath(file.ID), Store: fault, BlockBytes: 4096, MaxStageBytes: 8192, SpoolBudget: n.spoolBudget, FinalRAMBudget: n.finalRAMBudget})
			if err != nil {
				t.Fatal(err)
			}
			n.volumes[file.ID] = v
			if err := step(); err != nil {
				t.Fatal(err)
			}
			// Reopen the durable queue, not merely the in-memory completion job.
			q, err = openCompletionQueue(q.dir)
			if err != nil {
				t.Fatal(err)
			}
			j, err = q.readJob(meta.InfoHash)
			if err != nil || j.State != "reconciling" || j.Attempts != 0 || fault.posts != 1 || !j.NotBefore.After(time.Now()) {
				t.Fatalf("unexpected first dispatch: state=%s attempts=%d posts=%d err=%v", j.State, j.Attempts, fault.posts, err)
			}
			if err := step(); err != nil {
				t.Fatal(err)
			}
			j, err = q.readJob(meta.InfoHash)
			if err != nil || j.Attempts != 0 || fault.posts != 1 {
				t.Fatal("backoff was ignored", err)
			}
			expedite := func() {
				t.Helper()
				before, err := q.readJob(meta.InfoHash)
				if err != nil {
					t.Fatal(err)
				}
				after := before
				after.NotBefore = time.Now().Add(-time.Second)
				if err = q.saveJobIfCurrent(ctx, before, after); err != nil {
					t.Fatal(err)
				}
			}
			if applied {
				expedite()
				if err := step(); err != nil {
					t.Fatal(err)
				}
				j, _ = q.readJob(meta.InfoHash)
				if j.State != "verified" || fault.posts != 1 {
					t.Fatal("GET-only recovery was not isolated from publication", j.State, fault.posts)
				}
				if err := step(); err != nil {
					t.Fatal(err)
				}
				j, _ = q.readJob(meta.InfoHash)
				if j.State != "complete" || fault.posts != 1 {
					t.Fatal("recovered POST was replayed", j.State, fault.posts)
				}
			} else {
				for k := 1; k <= completionMaxFailedAttempts; k++ {
					expedite()
					err := step()
					j, _ = q.readJob(meta.InfoHash)
					expected := "reconciling"
					if k == completionMaxFailedAttempts {
						expected = "blocked"
					}
					if j.State != expected || j.Attempts != k || fault.posts != 1 || lookupErrMismatch(k, err) {
						t.Fatalf("unknown result was replayed or lost: state=%s attempts=%d posts=%d err=%v", j.State, j.Attempts, fault.posts, err)
					}
				}
			}
		})
	}
}

func lookupErrMismatch(attempt int, err error) bool {
	if attempt == completionMaxFailedAttempts {
		return err == nil
	}
	return err != nil
}

func TestOrdinaryReconciliationWithoutIntentCannotPublish(t *testing.T) {
	n, q, meta, _, _ := ordinaryCompletionFixture(t)
	n.autoReconcilePublication = true
	ctx := t.Context()
	var job completionJob
	for i := 0; i < 16; i++ {
		if err := q.processTracked(ctx, n, meta.InfoHash, nil, true); err != nil {
			t.Fatal(err)
		}
		var err error
		job, err = q.readJob(meta.InfoHash)
		if err != nil {
			t.Fatal(err)
		}
		if job.State != "pending" {
			break
		}
	}
	if job.State != "verified" {
		t.Fatal("expected seal", job.State)
	}
	for _, entry := range job.Entries {
		if _, ok := n.volume(entry.ID).FinalState(); ok {
			t.Fatal("test setup unexpectedly dispatched a final")
		}
	}
	missing := job
	missing.State = "reconciling"
	if err := q.saveJobIfCurrent(ctx, job, missing); err != nil {
		t.Fatal(err)
	}
	if err := q.processTracked(ctx, n, meta.InfoHash, nil, true); err == nil {
		t.Fatal("missing intent accepted")
	}
	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "blocked" {
		t.Fatalf("lost intent not quarantined: %s %v", job.State, err)
	}
	for _, entry := range job.Entries {
		if _, ok := n.volume(entry.ID).FinalState(); ok {
			t.Fatal("reconciliation created a new final intent")
		}
	}
}
