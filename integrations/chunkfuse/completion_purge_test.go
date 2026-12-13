//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type purgeFixture struct {
	n                         *namespace
	q                         *completionQueue
	client                    *sdk.Client
	budget                    *chunkfs.TransferBudget
	proof                     *chunkfs.NetworkStore
	cloud                     *v96Cloud
	server                    *httptest.Server
	root, state, journal, mnt string
	posts                     atomic.Int64
	failAt                    int64
	apply                     bool
	data                      map[string][]byte
	publication               bool
	maxFile                   int64
}

func newPurgeFixture(t *testing.T) *purgeFixture {
	return newPurgeFixtureWithHandler(t, nil)
}
func newPurgeFixtureWithHandler(t *testing.T, intercept func(http.ResponseWriter, *http.Request, *v96Cloud) bool) *purgeFixture {
	return newPurgeFixtureOptions(t, purgeFixtureOptions{interceptPurge: intercept})
}

type purgeFixtureOptions struct {
	retainSources                   bool
	publication                     bool
	interceptPurge, interceptDelete func(http.ResponseWriter, *http.Request, *v96Cloud) bool
	interceptTrashList              func(http.ResponseWriter, *http.Request) bool
	interceptQuote                  func(http.ResponseWriter, *http.Request) bool
	maxFile                         int64
}

func newPurgeFixtureOptions(t *testing.T, opts purgeFixtureOptions) *purgeFixture {
	t.Helper()
	f := newEmptyPurgeFixture(t, opts, 5_000_000)
	f.addJobWithGC(t, "one.bin", bytes.Repeat([]byte{37}, 7001), !opts.retainSources)
	f.addJobWithGC(t, "two.bin", bytes.Repeat([]byte{51}, 9001), !opts.retainSources)
	return f
}

func newEmptyPurgeFixture(t *testing.T, opts purgeFixtureOptions, limit int64) *purgeFixture {
	t.Helper()
	f := &purgeFixture{cloud: newV96Cloud(), root: "/_go_sberdisk_rwtest_v96mockonly", data: map[string][]byte{}}
	f.publication = opts.publication
	f.maxFile = max(1<<20, opts.maxFile)
	f.cloud.trash[900001] = sdk.Entry{ID: 900001, Name: "foreign.bin", FilePath: "/", Bytes: 8192}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/quote" && opts.interceptQuote != nil && opts.interceptQuote(w, r) {
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/files" && r.URL.Query().Get("filesGroups[]") == "Trash" &&
			opts.interceptTrashList != nil && opts.interceptTrashList(w, r) {
			return
		}
		if r.Method == "POST" && r.URL.Path == "/files/delete" && opts.interceptDelete != nil && opts.interceptDelete(w, r, f.cloud) {
			return
		}
		if r.Method == "POST" && r.URL.Path == "/trash/files/delete" {
			if opts.interceptPurge != nil && opts.interceptPurge(w, r, f.cloud) {
				f.posts.Add(1)
				return
			}
			if f.posts.Add(1) == f.failAt {
				if f.apply {
					f.cloud.ServeHTTP(httptest.NewRecorder(), r)
				}
				w.WriteHeader(503)
				return
			}
		}
		f.cloud.ServeHTTP(w, r)
	}))
	f.server = server
	t.Cleanup(server.Close)
	gate := &completionHTTPGate{held: make(chan struct{}), exited: make(chan struct{})}
	restore := gate.transport(server)
	t.Cleanup(restore)
	var err error
	f.client, err = sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	f.state = filepath.Join(base, "state")
	f.journal = filepath.Join(base, "journal")
	f.mnt = filepath.Join(base, "mnt")
	for _, p := range []string{f.journal, filepath.Join(base, "queue")} {
		if os.Mkdir(p, 0700) != nil {
			t.Fatal("private fixture")
		}
	}
	f.q, err = openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	f.reopenLimit(t, true, false, limit)
	t.Cleanup(func() { f.n.close(); _ = f.budget.Close() })
	return f
}
func (f *purgeFixture) reopen(t *testing.T, writer, review bool) {
	f.reopenLimit(t, writer, review, 5_000_000)
}

func (f *purgeFixture) reopenLimit(t *testing.T, writer, review bool, limit int64, network ...networkPolicy) {
	t.Helper()
	if f.n != nil {
		f.n.close()
		if err := f.budget.Close(); err != nil {
			t.Fatal(err)
		}
	}
	var w *sdk.SandboxWriter
	var err error
	if writer {
		w, err = sdk.NewSandboxWriterWithJournal(f.client, f.root, f.journal)
		if err != nil {
			t.Fatal(err)
		}
	}
	var a *chunkfs.SberDiskAdapter
	if f.publication {
		a, err = chunkfs.NewSberDiskPublicationAdapter(f.client, w, f.root, f.journal, 4096, f.maxFile)
	} else {
		a, err = chunkfs.NewSberDiskAdapter(f.client, w, f.root, 4096, f.maxFile)
	}
	if err != nil {
		t.Fatal(err)
	}
	f.budget, err = chunkfs.NewTransferBudget(a, f.state, f.root, limit, 4096, f.maxFile)
	if err != nil {
		t.Fatal(err)
	}
	if review {
		f.n, err = openNamespaceForReview(f.state, f.budget, 4096, 8192, 16384, f.maxFile, true, network...)
	} else {
		publicationQueue := ""
		if f.publication {
			publicationQueue = f.q.dir
		}
		f.n, err = openNamespaceWithLayout(f.state, f.budget, 4096, 8192, 16384, f.maxFile, namespaceMount, publicationQueue, network...)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = f.q.prepare(context.Background(), f.n, f.mnt); err != nil {
		t.Fatal(err)
	}
	f.proof, err = chunkfs.NewNetworkStore(f.budget, f.n.networkBudget, 4096)
	if err != nil {
		t.Fatal(err)
	}
}
func (f *purgeFixture) addJob(t *testing.T, name string, data []byte) {
	f.addJobWithGC(t, name, data, true)
}

func (f *purgeFixture) addJobWithGC(t *testing.T, name string, data []byte, collect bool) {
	t.Helper()
	ctx := context.Background()
	item, err := f.n.create(nsRoot, name, "file")
	if err != nil {
		t.Fatal(err)
	}
	for offset := 0; offset < len(data); offset += 8192 {
		if _, err = f.n.WriteAt(ctx, item.ID, data[offset:min(offset+8192, len(data))], int64(offset)); err != nil {
			t.Fatal(err)
		}
	}
	meta := completionMetainfo([]string{name}, [][]byte{data}, false)
	m, err := parseCompletionTorrent(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.q.register(ctx, meta); err != nil {
		t.Fatal(err)
	}
	if err = f.q.enqueue(ctx, m.InfoHash, "", false); err != nil {
		t.Fatal(err)
	}
	if err = f.q.process(ctx, f.n, m.InfoHash); err != nil {
		t.Fatal(err)
	}
	f.data[name] = append([]byte(nil), data...)
	if !collect {
		return
	}
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
	p, err := planCompletionGC(ctx, f.n, f.q, m.InfoHash, f.proof, check)
	if err != nil {
		t.Fatal(err)
	}
	sha, _ := gcPlanSHA(p)
	if err = executeCompletionGC(ctx, f.n, f.q, p, sha, f.journal, f.proof, check, false, false); err != nil {
		t.Fatal(err)
	}
}
func (f *purgeFixture) plan(t *testing.T) (completionPurgePlan, string) {
	t.Helper()
	p, err := planCompletionPurge(context.Background(), f.n, f.q, f.proof, f.journal)
	if err != nil {
		t.Fatal("purge review", err)
	}
	sha, err := purgePlanSHA(p)
	if err != nil {
		t.Fatal(err)
	}
	return p, sha
}
func (f *purgeFixture) verifyFinals(t *testing.T) {
	t.Helper()
	for name, want := range f.data {
		v, _, err := f.n.completionVolume(name)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len(want))
		nr, err := v.ReadAt(context.Background(), got, 0)
		if err != nil || nr != len(got) || !bytes.Equal(got, want) {
			t.Fatal("ordinary final-only bytes changed", err)
		}
	}
	f.cloud.mu.Lock()
	defer f.cloud.mu.Unlock()
	if _, ok := f.cloud.trash[900001]; !ok {
		t.Fatal("foreign trash deleted")
	}
}

func TestCompletionPurgePlanBatchesUntouchedProviderObservations(t *testing.T) {
	var trashReads atomic.Int32
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{publication: true, interceptTrashList: func(_ http.ResponseWriter, _ *http.Request) bool {
		trashReads.Add(1)
		return false
	}})
	trashReads.Store(0)
	p, _ := f.plan(t)
	if p.SourceObjects != 5 || trashReads.Load() != 1 || f.posts.Load() != 0 {
		t.Fatalf("plan used %d Trash reads for %d sources, purges=%d", trashReads.Load(), p.SourceObjects, f.posts.Load())
	}
}

func TestManualPurgeExecutionPreflightsFirstPassBudget(t *testing.T) {
	for _, tc := range []struct {
		name       string
		shortBytes int64
		shortOps   uint64
		passLimit  int
	}{
		{"one_byte_short", 1, 0, 0},
		{"one_operation_short", 0, 1, 0},
		{"exact", 0, 0, 0},
		{"bounded_exact", 0, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{publication: true})
			plan, planSHA := f.plan(t)
			path := privateGCOutput(t)
			if got, err := writePurgePlan(path, plan); err != nil || got != planSHA {
				t.Fatal("write exact purge plan", err)
			}
			wantCount, wantPhase, finalProofs := plan.SourceObjects, "complete", 2
			if tc.passLimit > 0 {
				wantCount, wantPhase, finalProofs = tc.passLimit, "paused", 1
			}
			minimumBytes := int64(finalProofs) * plan.FinalBytes
			// Two batch observations and two operations per source. Each
			// final round reads a quota and proves each of the two files.
			minimumOps := uint64(2 + 2*wantCount + finalProofs*(1+2*3))
			raw, err := os.ReadFile(filepath.Join(f.state, "transfer-budget.json"))
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(raw)
			maximum := f.budget.Stats().MaximumBytes
			if err := f.budget.CarryForwardSpend(ctx, hex.EncodeToString(digest[:]), maximum-minimumBytes+tc.shortBytes,
				chunkfs.MaxLiveTransferOps-minimumOps+tc.shortOps); err != nil {
				t.Fatal(err)
			}
			f.n.close()
			before := f.budget.Stats()
			err = runPurgeAction(ctx, "execute-completion-purge", f.state, f.q.dir, f.mnt, f.journal, "", path, planSHA,
				f.budget, 4096, 8192, 16384, 1<<20, defaultNetworkPolicy(), tc.passLimit)
			if tc.shortBytes != 0 || tc.shortOps != 0 {
				if !errors.Is(err, chunkfs.ErrBudget) || f.budget.Stats() != before || f.posts.Load() != 0 || f.q.gcFence(ctx) != nil {
					t.Fatal("infeasible first purge pass used budget, entered the fence or dispatched a purge", err, f.budget.Stats(), f.posts.Load())
				}
				if _, err = f.q.readPurgeTx(planSHA); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("infeasible first purge pass created a transaction", err)
				}
				return
			}
			tx, readErr := f.q.readPurgeTx(planSHA)
			if stats := f.budget.Stats(); err != nil || readErr != nil || tx.Phase != wantPhase || len(tx.Attempts) != wantCount ||
				f.posts.Load() != int64(wantCount) || stats.RemainingBytes != 0 || stats.AttemptedOps != chunkfs.MaxLiveTransferOps {
				t.Fatal("exact first-pass budget did not complete purge", err, readErr, stats)
			}
			if wantPhase == "complete" && (!tx.QuotaObserved || tx.QuotaAfter.AvailableBytes-tx.QuotaBefore.AvailableBytes != plan.SourceBytes) {
				t.Fatal("exact budget did not fund the quota result")
			}
		})
	}
}

func TestCompletionPurgeResumeBatchesConfirmedProviderObservations(t *testing.T) {
	var trashReads atomic.Int32
	var failConfirmed atomic.Bool
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{publication: true, interceptTrashList: func(w http.ResponseWriter, _ *http.Request) bool {
		if trashReads.Add(1) == 2 && failConfirmed.Load() {
			w.WriteHeader(http.StatusForbidden)
			return true
		}
		return false
	}})
	p, sha := f.plan(t)
	ctx := t.Context()
	if err := executeCompletionPurgeMode(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, false, nil, 2); err != nil {
		t.Fatal(err)
	}
	tx, err := f.q.readPurgeTx(sha)
	if err != nil || tx.Phase != "paused" || f.posts.Load() != 2 {
		t.Fatal("first pass did not confirm two targets", err)
	}
	f.reopen(t, false, true)
	trashReads.Store(0)
	states, err := collectPurgeStates(ctx, p, f.proof, f.journal, 4, tx.Attempts)
	if err != nil {
		t.Fatal(err)
	}
	if got := trashReads.Load(); got != 2 || f.posts.Load() != 2 {
		t.Fatalf("used %d Trash reads for confirmed and untouched groups, total POSTs=%d", got, f.posts.Load())
	}
	if err := validatePurgeStates(&tx, states, false); err != nil {
		t.Fatal("grouped observations did not prove the saved state", err)
	}
	trashReads.Store(0)
	failConfirmed.Store(true)
	states, err = collectPurgeStates(ctx, p, f.proof, f.journal, 4, tx.Attempts)
	if states != nil || !sdk.IsStatus(err, http.StatusForbidden) || trashReads.Load() != 2 || f.posts.Load() != 2 {
		t.Fatal("failed confirmed batch returned partial results or retried individual targets", err)
	}
}

func TestCompletionPurge106SourcesFiveBoundedSDKPasses(t *testing.T) {
	const block = 4096
	const passSize = 24
	const transferLimit = 30_000_000
	var trashReads atomic.Int32
	f := newEmptyPurgeFixture(t, purgeFixtureOptions{publication: true, interceptTrashList: func(_ http.ResponseWriter, _ *http.Request) bool {
		trashReads.Add(1)
		return false
	}}, transferLimit)
	f.addJob(t, "alpha.bin", bytes.Repeat([]byte{37}, 34*block-17))
	f.addJob(t, "beta.bin", bytes.Repeat([]byte{51}, 72*block-19))
	trashReads.Store(0)
	p, sha := f.plan(t)
	if p.SourceObjects != 106 || p.SourceBytes != 106*block || len(p.Contexts) != 2 || f.posts.Load() != 0 {
		t.Fatalf("unexpected plan: sources=%d bytes=%d contexts=%d POSTs=%d", p.SourceObjects, p.SourceBytes, len(p.Contexts), f.posts.Load())
	}
	// Both target batches (64 and 42) must exhaust both pages of the
	// same 107-entry Trash, including the unrelated entry.
	if got := trashReads.Load(); got != 4 {
		t.Fatalf("initial review made %d Trash GETs, want four", got)
	}
	ctx := t.Context()
	for step, count := range []int{24, 48, 72, 96, 106} {
		if step > 0 {
			f.reopenLimit(t, true, true, transferLimit)
		}
		if err := executeCompletionPurgeMode(ctx, f.n, f.q, p, sha, f.journal, f.proof, step > 0, false, nil, passSize); err != nil {
			t.Fatalf("purge pass %d: %v", step+1, err)
		}
		tx, err := f.q.readPurgeTx(sha)
		phase := "paused"
		if count == p.SourceObjects {
			phase = "complete"
		}
		if err != nil || tx.Phase != phase || tx.MaxSourcesPerPass != passSize || len(tx.Attempts) != count || f.posts.Load() != int64(count) {
			t.Fatalf("pass %d: phase=%s attempts=%d POSTs=%d err=%v", step+1, tx.Phase, len(tx.Attempts), f.posts.Load(), err)
		}
		for _, source := range p.Sources[:count] {
			if tx.Attempts[source.Key] != "confirmed" {
				t.Fatalf("pass %d omitted an expected confirmation", step+1)
			}
		}
		if phase == "complete" && (!tx.QuotaObserved || tx.QuotaAfter.AvailableBytes-tx.QuotaBefore.AvailableBytes != p.SourceBytes) {
			t.Fatal("complete purge quota delta differs from the owned source bytes")
		}
	}
	f.reopenLimit(t, false, true, transferLimit)
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true); err != nil || f.posts.Load() != 106 {
		t.Fatalf("completed GET-only review: POSTs=%d err=%v", f.posts.Load(), err)
	}
	f.verifyFinals(t)
}

func TestCompletionPurgeSDKWholeListAndRetainedHistory(t *testing.T) {
	var trashReads atomic.Int32
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{interceptTrashList: func(_ http.ResponseWriter, _ *http.Request) bool {
		trashReads.Add(1)
		return false
	}})
	ctx := context.Background()
	p, sha := f.plan(t)
	if len(p.Contexts) != 2 || p.SourceObjects != 5 || p.FinalBytes != 16002 || p.SourceBytes != 5*4096 || f.posts.Load() != 0 {
		t.Fatal("whole-list review scope")
	}
	file := privateGCOutput(t)
	written, err := writePurgePlan(file, p)
	if err != nil || written != sha {
		t.Fatal(err)
	}
	if _, err = readApprovedPurgePlan(file, sha); err != nil {
		t.Fatal(err)
	}
	trashReads.Store(0)
	if err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, false); err != nil {
		t.Fatal("purge execution", err)
	}
	if f.posts.Load() != int64(p.SourceObjects) {
		t.Fatal("wrong permanent POST count")
	}
	// There are two pre-execution whole-list checks. Each subsequent
	// acknowledged POST uses one exact presence and one absence check.
	if want, got := int32(2+2*p.SourceObjects), trashReads.Load(); got != want {
		t.Fatalf("Trash GETs after review: got %d, want %d", got, want)
	}
	f.verifyFinals(t)
	tx, err := f.q.readPurgeTx(sha)
	if err != nil || tx.Phase != "complete" || !tx.QuotaObserved || tx.QuotaAfter.AvailableBytes-tx.QuotaBefore.AvailableBytes != p.SourceBytes {
		t.Fatal("completion/quota receipt", err)
	}
	f.reopen(t, false, true)
	if err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true); err != nil || f.posts.Load() != int64(p.SourceObjects) {
		t.Fatal("completed GET-only idempotence", err)
	}
	f.verifyFinals(t)
	f.reopen(t, true, false)
	f.addJob(t, "later.bin", bytes.Repeat([]byte{91}, 5001))
	next, _ := f.plan(t)
	if next.SourceObjects != 2 || len(next.Contexts) != 1 || next.Contexts[0].Files[0].File != "later.bin" {
		t.Fatal("old purge targets reselected")
	}
}

func TestCompletionPurgeConfirmationRejectsForeignJournalBeforePOST(t *testing.T) {
	f := newPurgeFixture(t)
	p, _ := f.plan(t)
	source := p.Sources[0]
	err := chunkfs.PurgeAndConfirmOwned(t.Context(), f.proof, source.Key, source.Identity, t.TempDir())
	if !errors.Is(err, sdk.ErrSandboxUploadJournalRequired) || f.posts.Load() != 0 {
		t.Fatal("foreign confirmation journal reached POST", err, f.posts.Load())
	}
}

func TestCompletionPurgeDoesNotObserveIncompleteQuota(t *testing.T) {
	var purging atomic.Bool
	var postQuota atomic.Int64
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{
		interceptPurge: func(http.ResponseWriter, *http.Request, *v96Cloud) bool {
			purging.Store(true)
			return false
		},
		interceptQuote: func(w http.ResponseWriter, _ *http.Request) bool {
			if !purging.Load() {
				return false
			}
			postQuota.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"all":{"bytes":1073741824},"used":{}}`))
			return true
		},
	})
	p, sha := f.plan(t)
	if err := executeCompletionPurge(t.Context(), f.n, f.q, p, sha, f.journal, f.proof, false, false); err != nil {
		t.Fatal(err)
	}
	tx, err := f.q.readPurgeTx(sha)
	if err != nil || tx.Phase != "complete" || tx.QuotaObserved || tx.QuotaAfter != (chunkfs.QuotaSnapshot{}) ||
		postQuota.Load() != 1 || f.posts.Load() != int64(p.SourceObjects) {
		t.Fatalf("unexpected terminal proof: phase=%s quota=%t reads=%d posts=%d err=%v",
			tx.Phase, tx.QuotaObserved, postQuota.Load(), f.posts.Load(), err)
	}
	f.verifyFinals(t)
}

func TestCompletionPurgeLostResponseRecoveryNeverReposts(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "applied"}[applied], func(t *testing.T) {
			f := newPurgeFixture(t)
			ctx := context.Background()
			p, sha := f.plan(t)
			f.failAt, f.apply = 1, applied
			if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, false); !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
				t.Fatal("lost response not retained", err)
			}
			if f.posts.Load() != 1 || !errors.Is(f.q.gcFence(ctx), chunkfs.ErrBusy) {
				t.Fatal("missing durable fence")
			}
			if err := f.q.enqueue(ctx, p.Contexts[0].InfoHash, "", false); !errors.Is(err, chunkfs.ErrBusy) {
				t.Fatal("producer bypassed purge fence", err)
			}
			if err := os.Remove(filepath.Join(f.q.dir, "purge-active.json")); err != nil {
				t.Fatal(err)
			}
			if err := f.q.gcFence(ctx); !errors.Is(err, chunkfs.ErrBusy) {
				t.Fatal("missing marker hid unfinished purge receipt", err)
			}
			f.reopen(t, false, true)
			err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true)
			if applied && err != nil || !applied && !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
				t.Fatal("writer-free recovery result", err)
			}
			if f.posts.Load() != 1 {
				t.Fatal("recovery sent POST")
			}
			f.verifyFinals(t)
			if applied {
				f.reopen(t, true, true)
				if err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false); err != nil {
					t.Fatal("untouched-only resume", err)
				}
				if f.posts.Load() != int64(p.SourceObjects) {
					t.Fatal("uncertain request replayed")
				}
				if err = f.q.gcFence(ctx); err != nil {
					t.Fatal("completed fence not cleared", err)
				}
			}
		})
	}
}

func TestCompletionPurgeBoundedPassPersistsThroughRecovery(t *testing.T) {
	f := newPurgeFixture(t)
	ctx := t.Context()
	p, sha := f.plan(t)
	if err := executeCompletionPurgeMode(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, false, nil, 2); err != nil {
		t.Fatal(err)
	}
	check := func(phase string, count int) completionPurgeTx {
		t.Helper()
		tx, err := f.q.readPurgeTx(sha)
		if err != nil || tx.Phase != phase || tx.MaxSourcesPerPass != 2 || len(tx.Attempts) != count || f.posts.Load() != int64(count) {
			t.Fatalf("unexpected purge pass: phase=%q attempts=%d posts=%d err=%v", tx.Phase, len(tx.Attempts), f.posts.Load(), err)
		}
		return tx
	}
	check("paused", 2)
	if err := f.q.gcFence(ctx); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("partitioned purge released its fence", err)
	}
	f.reopen(t, true, true)
	if err := executeCompletionPurgeMode(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false, nil, 3); !errors.Is(err, errNSInvalid) {
		t.Fatal("resume accepted a larger purge limit", err)
	}
	check("paused", 2)
	f.failAt, f.apply = 3, true
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false); !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("unknown purge outcome did not block", err)
	}
	check("blocked", 3)
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false); err == nil {
		t.Fatal("resume bypassed independent GET-only recovery")
	}
	check("blocked", 3)
	f.reopen(t, false, true)
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true); err != nil {
		t.Fatal(err)
	}
	check("recovered", 3)
	f.reopen(t, true, true)
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false); err != nil {
		t.Fatal(err)
	}
	tx := check("complete", 5)
	if !tx.QuotaObserved || tx.QuotaAfter.AvailableBytes-tx.QuotaBefore.AvailableBytes != p.SourceBytes {
		t.Fatal("whole-cycle quota proof differs")
	}
	f.verifyFinals(t)
	if err := f.q.gcFence(ctx); err != nil {
		t.Fatal("completed purge fence retained", err)
	}
}

func TestCompletionPurgePlanSkipsSettledRetainedGCJob(t *testing.T) {
	var failDelete atomic.Bool
	failDelete.Store(true)
	f := newEmptyPurgeFixture(t, purgeFixtureOptions{publication: true, interceptDelete: func(w http.ResponseWriter, _ *http.Request, _ *v96Cloud) bool {
		if failDelete.CompareAndSwap(true, false) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return true
		}
		return false
	}}, 5_000_000)
	ctx := t.Context()
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }

	// Retain the single source of an old final after an uncertain delete.
	// Its manifest intentionally remains GCDone=false, but that terminal
	// history must not fence purge planning for a separate complete job.
	retainedData := bytes.Repeat([]byte{27}, 4096)
	retainedMeta, err := parseCompletionTorrent(completionMetainfo([]string{"retained.bin"}, [][]byte{retainedData}, false))
	if err != nil {
		t.Fatal(err)
	}
	f.addJobWithGC(t, "retained.bin", retainedData, false)
	retainedPlan, err := planCompletionGC(ctx, f.n, f.q, retainedMeta.InfoHash, f.proof, check)
	if err != nil || retainedPlan.SourceObjects != 1 {
		t.Fatal("retained GC fixture plan", err)
	}
	retainedSHA, err := gcPlanSHA(retainedPlan)
	if err != nil {
		t.Fatal(err)
	}
	if err = executeCompletionGC(ctx, f.n, f.q, retainedPlan, retainedSHA, f.journal, f.proof, check, false, false); !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("uncertain source deletion did not block", err)
	}
	if err = executeCompletionGC(ctx, f.n, f.q, retainedPlan, retainedSHA, f.journal, f.proof, check, false, true); err != nil {
		t.Fatal("GET-only recovery could not retain active source", err)
	}
	if err = executeCompletionGC(ctx, f.n, f.q, retainedPlan, retainedSHA, f.journal, f.proof, check, true, false); err != nil {
		t.Fatal("retained GC could not settle", err)
	}
	retainedTx, err := f.q.readGCTx(retainedSHA)
	if err != nil || retainedTx.Phase != "retained" || retainedTx.Attempts[retainedPlan.Files[0].Sources[0].Key] != "retained" {
		t.Fatal("old GC transaction is not terminal-retained", err)
	}
	retainedView, err := f.n.volume(retainedPlan.Files[0].ID).InspectReferences()
	if err != nil || retainedView.Final == nil || retainedView.Final.GCDone || len(retainedView.References) != 1 {
		t.Fatal("retained final/reference changed", err)
	}

	// A separate completed job is eligible. The resulting plan must contain
	// only this job's sources and final, leaving retained history out of scope.
	completeData := bytes.Repeat([]byte{73}, 4096)
	f.addJobWithGC(t, "beta.bin", completeData, true)
	plan, _ := f.plan(t)
	if len(plan.Contexts) != 1 || len(plan.Contexts[0].Files) != 1 || plan.Contexts[0].Files[0].File != "beta.bin" ||
		plan.SourceObjects != 1 || plan.SourceBytes != int64(len(completeData)) || len(plan.Sources) != 1 ||
		plan.Sources[0].Key == retainedPlan.Files[0].Sources[0].Key || f.posts.Load() != 0 {
		t.Fatalf("purge plan included retained history or changed provider state: contexts=%d sources=%d posts=%d", len(plan.Contexts), plan.SourceObjects, f.posts.Load())
	}
	retainedView, err = f.n.volume(retainedPlan.Files[0].ID).InspectReferences()
	if err != nil || retainedView.Final == nil || retainedView.Final.GCDone || len(retainedView.References) != 1 {
		t.Fatal("independent purge planning changed retained source protection", err)
	}
}

type individualPurgeHistoryStore struct{ *chunkfs.NetworkStore }

func (individualPurgeHistoryStore) SupportsConfirmedPurgeBatch() bool { return false }

func TestCompletionPurgeResumeCancelsConcurrentTrashChecksBeforePOST(t *testing.T) {
	var armed atomic.Bool
	var checks atomic.Int32
	firstCanceled := make(chan struct{})
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{publication: true, interceptTrashList: func(w http.ResponseWriter, r *http.Request) bool {
		if !armed.Load() {
			return false
		}
		if checks.Add(1) == 1 {
			<-r.Context().Done()
			close(firstCanceled)
			return true
		}
		w.WriteHeader(http.StatusForbidden)
		return true
	}})
	p, sha := f.plan(t)
	if err := executeCompletionPurgeMode(t.Context(), f.n, f.q, p, sha, f.journal, f.proof, false, false, nil, 2); err != nil {
		t.Fatal(err)
	}
	before, err := f.q.readPurgeTx(sha)
	if err != nil || before.Phase != "paused" || len(before.Attempts) != 2 || f.posts.Load() != 2 {
		t.Fatal("first pass did not pause after exactly two confirmed purges", err)
	}
	f.reopen(t, true, true)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	armed.Store(true)
	err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, individualPurgeHistoryStore{f.proof}, true, false)
	armed.Store(false)
	if !sdk.IsStatus(err, http.StatusForbidden) || ctx.Err() != nil || checks.Load() < 2 {
		t.Fatalf("expected overlapping trash checks before timeout, got %d: %v", checks.Load(), err)
	}
	select {
	case <-firstCanceled:
	case <-ctx.Done():
		t.Fatal("another trash check survived a failed recheck")
	}
	after, err := f.q.readPurgeTx(sha)
	if err != nil || after.Phase != "blocked" || after.MaxSourcesPerPass != before.MaxSourcesPerPass ||
		len(after.Attempts) != len(before.Attempts) || f.posts.Load() != 2 {
		t.Fatal("failed preflight changed the previous pass's attempts", err)
	}
	for key, state := range before.Attempts {
		if state != "confirmed" || after.Attempts[key] != state {
			t.Fatal("previous purge confirmation did not survive failure")
		}
	}
	f.verifyFinals(t)
}

func TestCompletionPurgeRecoveryPreservesUnrelatedSDKQuarantine(t *testing.T) {
	f := newPurgeFixture(t)
	ctx := context.Background()
	p, sha := f.plan(t)
	f.failAt, f.apply = 1, true
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, false); err == nil {
		t.Fatal("expected lost response")
	}
	markers, err := filepath.Glob(filepath.Join(f.journal, "*.pending"))
	if err != nil || len(markers) != 1 {
		t.Fatal("exact purge pending fixture")
	}
	before, err := os.ReadFile(markers[0])
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(f.journal, strings.Repeat("f", 64)+".pending")
	body := []byte(`{"version":2,"pathDigest":"` + strings.Repeat("f", 64) + `","expectedSize":8192}`)
	if os.WriteFile(foreign, body, 0600) != nil {
		t.Fatal("fixture")
	}
	f.reopen(t, false, true)
	if err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("foreign SDK quarantine ignored", err)
	}
	after, err := os.ReadFile(markers[0])
	other, otherErr := os.ReadFile(foreign)
	if err != nil || otherErr != nil || !bytes.Equal(before, after) || !bytes.Equal(body, other) || f.posts.Load() != 1 {
		t.Fatal("blocked recovery changed quarantine or sent POST")
	}
}

func TestCompletionPurgeRefusesStaleFinalAndDiskEvidenceBeforePOST(t *testing.T) {
	for _, mode := range []string{"final", "disk", "plan-bytes"} {
		t.Run(mode, func(t *testing.T) {
			f := newPurgeFixture(t)
			p, sha := f.plan(t)
			switch mode {
			case "final":
				f.cloud.mu.Lock()
				key := f.root + "/" + p.Contexts[0].Files[0].Final.Key
				f.cloud.files[key][0] ^= 1
				f.cloud.mu.Unlock()
			case "disk":
				file := filepath.Join(f.n.volumePath(p.Contexts[0].Files[0].ID), "manifest.json")
				b, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				b = bytes.Replace(b, []byte(`"GCDone":true`), []byte(`"GCDone":false`), 1)
				if os.WriteFile(file, b, 0600) != nil {
					t.Fatal("fixture")
				}
			case "plan-bytes":
				file := privateGCOutput(t)
				if _, err := writePurgePlan(file, p); err != nil {
					t.Fatal(err)
				}
				b, _ := os.ReadFile(file)
				if os.WriteFile(file, append(b, ' '), 0600) != nil {
					t.Fatal("fixture")
				}
				if _, err := readApprovedPurgePlan(file, sha); err == nil {
					t.Fatal("modified exact plan accepted")
				}
				return
			}
			if err := executeCompletionPurge(context.Background(), f.n, f.q, p, sha, f.journal, f.proof, false, false); err == nil || f.posts.Load() != 0 {
				t.Fatal("unsafe purge passed fresh preflight", err)
			}
			var binding completionBinding
			if completionRead(filepath.Join(f.q.dir, "binding.json"), &binding) != nil || binding.PurgeProtocol != 0 {
				t.Fatal("failed review upgraded protocol")
			}
		})
	}
}

func TestCompletionPurgeRolesAndCLIConsentBeforeSDK(t *testing.T) {
	c := testLiveConfig(t)
	c.ApproveWrites = false
	c.ApproveDeletes = true
	c.ApprovePurge = true
	c.Action = "execute-completion-purge"
	if validateLiveConfig(c) != nil || !c.needsWriter() || c.uploads() || c.deletes() {
		t.Fatal("purge role wrong")
	}
	for _, bad := range []liveConfig{func() liveConfig { x := c; x.ApprovePurge = false; return x }(), func() liveConfig { x := c; x.ApproveChunkDelete = true; return x }()} {
		if validateLiveConfig(bad) == nil {
			t.Fatal("purge consent bypass")
		}
	}
	c.Action = "recover-completion-purge"
	c.ApprovePurge = false
	c.ApproveDeletes = false
	if validateLiveConfig(c) != nil || c.needsWriter() {
		t.Fatal("recovery has writer")
	}
	cli := currentCompletionCLI(t, false)
	out, err := exec.Command(cli, "-backend", "sberdisk", "-action", "execute-completion-purge", "-multi", "-state", "/missing", "-completion-queue", "/queue", "-mountpoint", "/mnt", "-purge-plan-file", "/private/plan.json", "-purge-plan-sha256", strings.Repeat("a", 64), "-purge-max-source-deletes=1").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "irreversible purge requires separate") {
		t.Fatal("actual CLI reached SDK without distinct consent")
	}
	out, err = exec.Command(cli, "-action=recover-completion-purge", "-purge-max-source-deletes=1").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "-purge-max-source-deletes requires") {
		t.Fatal("actual CLI accepted a mutation limit for GET-only recovery")
	}
}

func TestCompletionPurgeUnsentIntentInTrashIsRetainedAndResumeSkipsIt(t *testing.T) {
	f := newPurgeFixture(t)
	ctx := context.Background()
	p, sha := f.plan(t)
	tx, err := f.q.beginPurgeTx(ctx, p, sha, p.Quota)
	if err != nil {
		t.Fatal(err)
	}
	// Model process loss after the queue intent, before SDK admission/evidence.
	tx.Attempts[p.Sources[0].Key] = "intent"
	if err = f.q.savePurgeTx(ctx, &tx); err != nil {
		t.Fatal(err)
	}
	f.reopen(t, false, true)
	if err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, true); err != nil {
		t.Fatal("GET-only recovery could not retain exact still-trashed ID", err)
	}
	tx, err = f.q.readPurgeTx(sha)
	if err != nil || tx.Phase != "recovered" || tx.Attempts[p.Sources[0].Key] != "retained" || f.posts.Load() != 0 || !errors.Is(f.q.gcFence(ctx), chunkfs.ErrBusy) {
		t.Fatal("exact still-trashed ID was not durably retained without POST", err)
	}
	if err = f.q.register(ctx, completionMetainfo([]string{"new.bin"}, [][]byte{[]byte("new")}, false)); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("registration ignored recovered purge fence", err)
	}
	f.verifyFinals(t)
	f.reopen(t, true, true)
	if err = executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, true, false); err != nil {
		t.Fatal("resume could not continue around retained ID", err)
	}
	tx, err = f.q.readPurgeTx(sha)
	if err != nil || tx.Phase != "complete" || tx.Attempts[p.Sources[0].Key] != "retained" || f.posts.Load() != int64(p.SourceObjects-1) || f.q.gcFence(ctx) != nil {
		t.Fatal("resume did not finish other owned IDs while preserving the held ID", err)
	}
	f.verifyFinals(t)
}

func TestCompletionPurgePendingFenceAllowsOnlyROKernelMount(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	f := newPurgeFixture(t)
	ctx := context.Background()
	p, sha := f.plan(t)
	f.failAt, f.apply = 1, true
	if err := executeCompletionPurge(ctx, f.n, f.q, p, sha, f.journal, f.proof, false, false); !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("expected unresolved purge", err)
	}
	markers, err := filepath.Glob(filepath.Join(f.journal, "*.pending"))
	if err != nil || len(markers) != 1 {
		t.Fatal("exact pending marker required")
	}
	before, err := os.ReadFile(markers[0])
	if err != nil {
		t.Fatal(err)
	}
	f.reopen(t, false, true)
	f.n.close()
	if err = runMultiMountWithCompletion(f.mnt, f.state, f.budget, 4096, 8192, 16384, 1<<20, false, f.q.dir); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("pending purge admitted RW owner", err)
	}
	completionBindingKernelRead(t, f.state, f.mnt, f.budget, f.q, "one.bin", f.data["one.bin"], true)
	after, err := os.ReadFile(markers[0])
	if err != nil || !bytes.Equal(before, after) || f.posts.Load() != 1 || !errors.Is(f.q.gcFence(ctx), chunkfs.ErrBusy) {
		t.Fatal("RO kernel mount changed unresolved purge or issued POST")
	}
}
