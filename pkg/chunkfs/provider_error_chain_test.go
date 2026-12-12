package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type gcConfirmationFault struct {
	OfflineStore
	cause     error
	deleteErr error
	deleted   []string
}

func (s *gcConfirmationFault) DeleteChunk(ctx context.Context, key string) error {
	s.deleted = append(s.deleted, key)
	if s.deleteErr != nil {
		return s.deleteErr
	}
	return s.OfflineStore.DeleteChunk(ctx, key)
}

func (s *gcConfirmationFault) ChunkExists(ctx context.Context, key string) (bool, error) {
	if s.cause != nil {
		return false, s.cause
	}
	return s.OfflineStore.ChunkExists(ctx, key)
}

func TestGCConfirmationFailurePreservesCauseWithoutRepeatingDelete(t *testing.T) {
	ctx := t.Context()
	v, store, expected, _ := finalFixture(t)
	defer v.Close()
	key := fmt.Sprintf("final/%s/complete.bin", v.m.VolumeID)
	if err := v.Finalize(ctx, key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatal(err)
	}
	fault := &gcConfirmationFault{
		OfflineStore: store,
		cause:        &sdk.APIError{Operation: "/files", StatusCode: http.StatusBadGateway},
	}
	v.store = fault
	err := v.GarbageCollect(ctx)
	if !errors.Is(err, ErrPending) || !sdk.IsStatus(err, http.StatusBadGateway) || len(fault.deleted) != 1 {
		t.Fatalf("uncertain delete lost its confirmation failure: %v, attempts %d", err, len(fault.deleted))
	}
	pending, ok := v.FinalState()
	if !ok || pending.GCKey != fault.deleted[0] || pending.GCDone {
		t.Fatal("failed confirmation did not preserve the exact pending source")
	}
	if err := v.GarbageCollect(ctx); !errors.Is(err, ErrPending) || len(fault.deleted) != 1 {
		t.Fatal("uncertain delete was replayed", err)
	}
	fault.cause = nil
	if err := v.RecoverGC(ctx); err != nil || len(fault.deleted) != 1 {
		t.Fatal("confirmation was not recovered with a read-only check", err)
	}
	recovered, _ := v.FinalState()
	if recovered.GCKey != "" {
		t.Fatal("confirmation recovery left a pending source")
	}
}

func TestRecoverGCLabelsReadOnlyFailurePhase(t *testing.T) {
	for _, phase := range []string{"final", "source", "source_removal_unconfirmed"} {
		t.Run(phase, func(t *testing.T) {
			v, store, expected, _ := finalFixture(t)
			defer v.Close()
			key := fmt.Sprintf("final/%s/recover-phase.bin", v.VolumeID())
			if err := v.Finalize(t.Context(), key, int64(len(expected)), digest(expected)); err != nil {
				t.Fatal(err)
			}
			fault := &gcConfirmationFault{
				OfflineStore: store,
			}
			if phase == "source_removal_unconfirmed" {
				fault.deleteErr = errors.New("synthetic response lost before removal")
			} else {
				fault.cause = &sdk.APIError{Operation: "/files", StatusCode: http.StatusBadGateway}
			}
			v.store = fault
			if err := v.GarbageCollect(t.Context()); !errors.Is(err, ErrPending) || len(fault.deleted) != 1 {
				t.Fatalf("failed to create one retained uncertain intent: %v, deletes=%d", err, len(fault.deleted))
			}
			fault.cause = &sdk.APIError{Operation: "/files", StatusCode: http.StatusServiceUnavailable}
			var want error
			if phase == "final" {
				v.finalStore = &failedFinalStore{FinalStore: store, readError: fault.cause}
				want = ErrGCFinalVerification
			} else if phase == "source" {
				want = ErrGCSourceReconciliation
			} else {
				fault.cause = nil
				if exists, err := store.ChunkExists(t.Context(), fault.deleted[0]); err != nil || !exists {
					t.Fatalf("uncertain delete fixture did not leave its exact source present: exists=%t err=%v", exists, err)
				}
				want = ErrGCSourceRemovalUnconfirmed
			}
			err := v.RecoverGCWithStore(t.Context(), fault)
			if !errors.Is(err, want) || phase != "source_removal_unconfirmed" && !sdk.IsStatus(err, http.StatusServiceUnavailable) || phase == "source_removal_unconfirmed" && !errors.Is(err, ErrPending) {
				t.Fatalf("recovery error lost its safe phase or provider cause: %v", err)
			}
			if len(fault.deleted) != 1 {
				t.Fatal("read-only recovery replayed source deletion")
			}
		})
	}
}

type failedImmutableStore struct {
	OfflineStore
	puts  int
	cause error
}

func (s *failedImmutableStore) PutOnce(context.Context, string, []byte) error {
	s.puts++
	return s.cause
}

func TestV114ImmutableFailurePreservesCauseAndDoesNotRepeatPut(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := &failedImmutableStore{OfflineStore: OfflineStore{Root: filepath.Join(dir, "cloud")}, cause: errors.Join(sdk.ErrSandboxUploadOutcomeUncertain, &sdk.APIError{Operation: "/upload/multisessions", StatusCode: 429})}
	v, err := Open(Options{Dir: filepath.Join(dir, "volume"), BlockBytes: 4096, MaxStageBytes: 8192, Store: s})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if _, err = v.WriteAt(ctx, make([]byte, 4096), 0); err != nil {
		t.Fatal(err)
	}
	err = v.Sync(ctx)
	if !errors.Is(err, ErrPending) || !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) || !sdk.IsStatus(err, 429) {
		t.Fatalf("immutable cause lost: %v", err)
	}
	if err = v.Sync(ctx); !errors.Is(err, ErrPending) || s.puts != 1 || v.StageBytes() != 4096 {
		t.Fatal("uncertain immutable PUT was replayed or journal lost")
	}
}

func TestPendingBlockRepeatedCallsRetainOriginalCauseWithoutReplay(t *testing.T) {
	for _, verification := range []bool{false, true} {
		t.Run(fmt.Sprintf("verification=%t", verification), func(t *testing.T) {
			base := t.TempDir()
			cause := errors.Join(sdk.ErrSandboxUploadOutcomeUncertain, &sdk.APIError{Operation: "/upload/file/{sessionId}", StatusCode: 500})
			failed := &failedImmutableStore{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}, cause: cause}
			verified := &immutableVerificationFault{OfflineStore: failed.OfflineStore, response: &sdk.APIError{Operation: "/files", StatusCode: 500}, failGETs: 1}
			var store Store = failed
			if verification {
				store = verified
			}
			v := createVolume(t, filepath.Join(base, "volume"), store, 4096, 4096)
			defer v.Close()
			if _, err := v.WriteAt(t.Context(), make([]byte, 4096), 0); err != nil {
				t.Fatal(err)
			}
			if err := v.Sync(t.Context()); !errors.Is(err, ErrPending) || !sdk.IsStatus(err, 500) {
				t.Fatal("initial cause lost", err)
			}
			manifestBefore, err := os.ReadFile(filepath.Join(base, "volume", "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			for range 3 {
				_, writeErr := v.WriteAt(t.Context(), []byte{1}, 4096)
				for _, err := range []error{writeErr, v.Sync(t.Context()), v.FlushStaged(t.Context(), 0), v.SyncSealed(t.Context())} {
					if !errors.Is(err, ErrPending) || !sdk.IsStatus(err, 500) {
						t.Fatal("rejected operation lost original HTTP cause", err)
					}
				}
			}
			manifestAfter, err := os.ReadFile(filepath.Join(base, "volume", "manifest.json"))
			wantGETs := 0
			if verification {
				wantGETs = 1
			}
			if err != nil || !bytes.Equal(manifestBefore, manifestAfter) || failed.puts+verified.puts != 1 || verified.gets != wantGETs {
				t.Fatal("rejected calls changed manifest or replayed network IO", err)
			}
			if verification {
				if err := v.Recover(t.Context()); err != nil || v.pendingCause != nil || v.HasPending() {
					t.Fatal("GET recovery did not clear process-local cause", err)
				}
				if err := v.Sync(t.Context()); err != nil || verified.puts != 1 || verified.gets != 2 {
					t.Fatal("recovered sync replayed upload", err)
				}
			} else {
				if err := v.Close(); err != nil {
					t.Fatal(err)
				}
				reopened := createVolume(t, filepath.Join(base, "volume"), store, 4096, 4096)
				defer reopened.Close()
				if err := reopened.Sync(t.Context()); !errors.Is(err, ErrPending) || sdk.IsStatus(err, 500) || failed.puts != 1 {
					t.Fatal("reopen invented a historical cause or replayed upload", err)
				}
			}
		})
	}
}

type immutableVerificationFault struct {
	OfflineStore
	response error
	failGETs int
	puts     int
	gets     int
}

func (s *immutableVerificationFault) PutOnce(ctx context.Context, key string, data []byte) error {
	s.puts++
	return s.OfflineStore.PutOnce(ctx, key, data)
}

func (s *immutableVerificationFault) Get(ctx context.Context, key string) ([]byte, error) {
	s.gets++
	if s.gets <= s.failGETs {
		return nil, fmt.Errorf("verify block: %w", s.response)
	}
	return s.OfflineStore.Get(ctx, key)
}

func TestImmutableAdmissionRefusalRetainsWritesWithoutQuarantine(t *testing.T) {
	const block = 4096
	ctx := context.Background()
	base := t.TempDir()
	remote := &immutableVerificationFault{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}}
	budget, err := NewTransferBudget(remote, filepath.Join(base, "budget"), "immutable-admission", block, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	// Spend the initial allowance on a distinct object before touching the
	// volume. The volume's first PUT must be refused before dispatch.
	if err := budget.PutOnce(ctx, "chunkfs/prior-test-object", make([]byte, block)); err != nil {
		t.Fatal(err)
	}
	before := budget.Stats()
	dir := filepath.Join(base, "volume")
	v := createVolume(t, dir, budget, block, block)
	t.Cleanup(func() { v.Close() })
	payload := make([]byte, block)
	copy(payload, "acknowledged before upload admission")
	if n, err := v.WriteAt(ctx, payload, 0); n != len(payload) || err != nil {
		t.Fatalf("stage write: %d %v", n, err)
	}
	if err := v.Sync(ctx); !errors.Is(err, ErrBudget) || errors.Is(err, ErrPending) || v.HasPending() {
		t.Fatalf("known local admission failure left an uncertain intent: %v", err)
	}
	if budget.Stats() != before || remote.puts != 1 || remote.gets != 0 {
		t.Fatal("denied immutable write reached the backend or changed accounting")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v = createVolume(t, dir, budget, block, block)
	if v.HasPending() || v.StageBytes() != block || !bytes.Equal(readAll(t, v, block), payload) {
		t.Fatal("cold reopen lost accepted staging or retained a false fence")
	}
	if err := budget.IncreaseLimit(ctx, budgetReviewSHA(t, budget), 3*block); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil || v.HasPending() || v.StageBytes() != 0 || len(v.RemoteBlocks()) != 1 {
		t.Fatalf("first admitted immutable PUT did not commit: %v", err)
	}
	if stats := budget.Stats(); stats.ReservedBytes != 3*block || stats.AttemptedOps != 3 || remote.puts != 2 || remote.gets != 1 {
		t.Fatalf("admitted puts=%d gets=%d ledger=%+v", remote.puts, remote.gets, stats)
	}
}

func TestImmutableVerificationRetriesSigned502WithinTransferBudget(t *testing.T) {
	const block = 4096
	for _, tc := range []struct {
		name       string
		operation  string
		status     int
		failGETs   int
		budget     int64
		wantGETs   int
		wantCommit bool
	}{
		{"signed transient", "signed download", http.StatusBadGateway, 1, 3 * block, 2, true},
		{"signed persistent", "signed download", http.StatusBadGateway, 2, 3 * block, 2, false},
		{"signed budget exhausted", "signed download", http.StatusBadGateway, 1, 2 * block, 1, false},
		{"metadata 502", "/files", http.StatusBadGateway, 1, 3 * block, 1, false},
		{"signed unauthorized", "signed download", http.StatusUnauthorized, 1, 3 * block, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			base := t.TempDir()
			store := &immutableVerificationFault{
				OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")},
				response:     &sdk.APIError{Operation: tc.operation, StatusCode: tc.status},
				failGETs:     tc.failGETs,
			}
			ledger, err := NewTransferBudget(store, filepath.Join(base, "budget"), "verification", tc.budget, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			v := createVolume(t, filepath.Join(base, "volume"), ledger, block, block)
			defer v.Close()
			if n, err := v.WriteAt(ctx, make([]byte, block), 0); n != block || err != nil {
				t.Fatalf("stage write: %d %v", n, err)
			}
			err = v.Sync(ctx)
			if tc.wantCommit {
				if err != nil || v.HasPending() || v.StageBytes() != 0 || len(v.RemoteBlocks()) != 1 {
					t.Fatalf("verified block not committed: %v", err)
				}
			} else {
				if !errors.Is(err, ErrPending) || !sdk.IsStatus(err, tc.status) || !v.HasPending() || v.StageBytes() != block {
					t.Fatalf("failed verification did not retain pending block and cause: %v", err)
				}
				if tc.budget == 2*block && !errors.Is(err, ErrBudget) {
					t.Fatalf("retry ledger refusal lost: %v", err)
				}
				if err = v.Sync(ctx); !errors.Is(err, ErrPending) {
					t.Fatalf("second fsync admitted pending mutation: %v", err)
				}
			}
			stats := ledger.Stats()
			wantOps := 1 + tc.wantGETs
			if store.puts != 1 || store.gets != tc.wantGETs || stats.AttemptedOps != uint64(wantOps) || stats.ReservedBytes != int64(wantOps*block) {
				t.Fatalf("puts=%d gets=%d ledger=%+v", store.puts, store.gets, stats)
			}
		})
	}
}

func TestBlockVerificationTimeoutRetryRequiresSignedGETAndLiveContext(t *testing.T) {
	ctx := t.Context()
	expired, cancel := context.WithDeadline(ctx, time.Time{})
	defer cancel()
	for _, tc := range []struct {
		name   string
		ctx    context.Context
		signed bool
	}{
		{"unsigned GET", ctx, false},
		{"expired signed GET", expired, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := providerBlockReadError(tc.ctx, tc.signed, context.DeadlineExceeded)
			if errors.Is(err, ErrSignedBlockReadTimeout) {
				t.Fatal("ineligible timeout was marked retryable")
			}
			store := &immutableVerificationFault{response: err, failGETs: 2}
			if _, err := readImmutableBlockWithRetry(ctx, store, "block", blockReadWithSignedTimeout); !errors.Is(err, context.DeadlineExceeded) || store.gets != 1 {
				t.Fatal("ineligible timeout repeated a GET", err, store.gets)
			}
		})
	}
	timeout := providerBlockReadError(ctx, true, context.DeadlineExceeded)
	for _, tc := range []struct {
		ctx   context.Context
		retry blockReadRetry
	}{{expired, blockReadWithSignedTimeout}, {ctx, blockReadStandard}} {
		store := &immutableVerificationFault{response: timeout, failGETs: 2}
		if _, err := readImmutableBlockWithRetry(tc.ctx, store, "block", tc.retry); !errors.Is(err, context.DeadlineExceeded) || store.gets != 1 {
			t.Fatal("non-verification or expired retry started another GET", err, store.gets)
		}
	}
}

func TestStandardBlockTimeoutRetryRequiresSignedHeaderPhaseAndLiveContext(t *testing.T) {
	expired, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		name, phase string
		signed      bool
		ctx         context.Context
	}{
		{"unsigned headers", "download_headers", false, t.Context()},
		{"signed body", "download_body", true, t.Context()},
		{"metadata", "metadata", true, t.Context()},
		{"cancelled headers", "download_headers", true, expired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			failure := &blockReadPhaseError{tc.phase, providerBlockReadError(t.Context(), tc.signed, context.DeadlineExceeded)}
			store := &immutableVerificationFault{response: failure, failGETs: 2}
			if _, err := ReadImmutableBlock(tc.ctx, store, "block"); !errors.Is(err, context.DeadlineExceeded) || store.gets != 1 {
				t.Fatal("ineligible normal source timeout repeated GET", store.gets, err)
			}
		})
	}
}

func TestImmutableRewriteRetriesSigned502BeforePut(t *testing.T) {
	immutableRewriteRetryBeforePut(t, &sdk.APIError{Operation: "signed download", StatusCode: http.StatusBadGateway})
}

func TestImmutableRewriteRetriesSignedHeaderTimeoutBeforePut(t *testing.T) {
	immutableRewriteRetryBeforePut(t, &blockReadPhaseError{"download_headers", providerBlockReadError(t.Context(), true, context.DeadlineExceeded)})
}

func TestImmutableRewriteRetriesSignedBodyTimeoutBeforePut(t *testing.T) {
	immutableRewriteRetryBeforePut(t, &blockReadPhaseError{"download_body", providerBlockReadError(t.Context(), true, context.DeadlineExceeded)})
}

func immutableRewriteRetryBeforePut(t *testing.T, response error) {
	t.Helper()
	const block = 4096
	for _, tc := range []struct {
		name       string
		fail       int
		limit      int64
		wantGETs   int
		wantCommit bool
	}{
		{"transient", 1, 6 * block, 4, true},
		{"persistent", 2, 4 * block, 3, false},
		{"retry admission denied", 1, 3 * block, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			base := t.TempDir()
			store := &immutableVerificationFault{
				OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")},
				response:     response,
			}
			ledger, err := NewTransferBudget(store, filepath.Join(base, "budget"), "rewrite", tc.limit, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			v := createVolume(t, filepath.Join(base, "volume"), ledger, block, block)
			defer v.Close()
			original := bytes.Repeat([]byte{0xa3}, block)
			if _, err = v.WriteAt(ctx, original, 0); err != nil {
				t.Fatal(err)
			}
			if err = v.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			oldKey := v.RemoteBlocks()[0]
			const offset = 71
			patch := []byte("acknowledged partial overwrite")
			if n, err := v.WriteAt(ctx, patch, offset); err != nil || n != len(patch) {
				t.Fatalf("stage rewrite: %d %v", n, err)
			}
			store.failGETs = store.gets + tc.fail
			err = v.Sync(ctx)
			wantPUTs := 1
			if tc.wantCommit {
				wantPUTs++
				if err != nil || v.HasPending() || v.StageBytes() != 0 || v.RemoteBlocks()[0] == oldKey {
					t.Fatalf("rewrite did not commit a new verified block: %v", err)
				}
				want := bytes.Clone(original)
				copy(want[offset:], patch)
				got, getErr := store.OfflineStore.Get(ctx, v.RemoteBlocks()[0])
				if getErr != nil || !bytes.Equal(got, want) {
					t.Fatalf("committed bytes differ: %v", getErr)
				}
			} else {
				if !errors.Is(err, response) || v.HasPending() || v.StageBytes() != int64(len(patch)) || v.RemoteBlocks()[0] != oldKey {
					t.Fatalf("source read failure changed rewrite state: %v", err)
				}
				if tc.limit == 3*block && !errors.Is(err, ErrBudget) {
					t.Fatalf("retry admission error lost: %v", err)
				}
			}
			stats := ledger.Stats()
			wantOps := wantPUTs + tc.wantGETs
			if store.puts != wantPUTs || store.gets != tc.wantGETs || stats.AttemptedOps != uint64(wantOps) || stats.ReservedBytes != int64(wantOps*block) {
				t.Fatalf("puts=%d gets=%d ledger=%+v", store.puts, store.gets, stats)
			}
		})
	}
}

func TestImmutableStreamsRetrySigned502(t *testing.T) {
	const block = 4096
	for _, parallel := range []bool{false, true} {
		t.Run(fmt.Sprintf("parallel=%t", parallel), func(t *testing.T) {
			ctx := t.Context()
			base := t.TempDir()
			store := &immutableVerificationFault{
				OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")},
				response:     &sdk.APIError{Operation: "signed download", StatusCode: http.StatusBadGateway},
			}
			ledger, err := NewTransferBudget(store, filepath.Join(base, "budget"), "stream", 4*block, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			v := createVolume(t, filepath.Join(base, "volume"), ledger, block, block)
			defer v.Close()
			want := bytes.Repeat([]byte{0x31}, block)
			if _, err = v.WriteAt(ctx, want, 0); err != nil {
				t.Fatal(err)
			}
			if err = v.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			store.failGETs = store.gets + 1
			var reader io.ReadCloser
			if parallel {
				reader, err = newParallelFinalSource(ctx, ledger, v.m.Blocks, block, block)
			} else {
				reader, err = v.OpenStream(ctx)
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(reader)
			if closeErr := reader.Close(); err != nil || closeErr != nil || !bytes.Equal(got, want) {
				t.Fatalf("stream did not return the verified block: read=%v close=%v", err, closeErr)
			}
			if stats := ledger.Stats(); stats.AttemptedOps != 4 || stats.ReservedBytes != 4*block || store.puts != 1 || store.gets != 3 {
				t.Fatalf("puts=%d gets=%d ledger=%+v", store.puts, store.gets, stats)
			}
		})
	}
}

func TestFinalizationSourceRetriesOneSignedTimeout(t *testing.T) {
	const block = 4096
	for _, tc := range []struct {
		name    string
		fail    int
		budget  int64
		gets    int
		ops     uint64
		wantErr error
	}{
		{"transient", 1, 7 * block, 4, 7, nil},
		{"persistent", 2, 7 * block, 3, 4, ErrSignedBlockReadTimeout},
		{"budget refuses retry", 1, 3 * block, 2, 3, ErrBudget},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			base := t.TempDir()
			store := &immutableVerificationFault{OfflineStore: OfflineStore{Root: filepath.Join(base, "cloud")}}
			ledger, err := NewTransferBudget(store, filepath.Join(base, "budget"), "finalize-source", tc.budget, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			v := createVolume(t, filepath.Join(base, "volume"), ledger, block, block)
			defer v.Close()
			payload := bytes.Repeat([]byte{0x71}, block)
			if n, err := v.WriteAt(ctx, payload, 0); n != block || err != nil {
				t.Fatalf("stage source: %d %v", n, err)
			}
			if err := v.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			store.response = providerBlockReadError(ctx, true, context.DeadlineExceeded)
			store.failGETs = store.gets + tc.fail
			finals := &failedFinalStore{FinalStore: ledger}
			v.finalStore = finals
			err = v.Finalize(ctx, "final/"+v.VolumeID()+"/timeout.bin", block, digest(payload))
			final, ok := v.FinalState()
			if tc.wantErr == nil {
				if err != nil || !ok || !final.Verified || finals.puts != 1 {
					t.Fatal("did not verify the original bytes with a single upload", err)
				}
			} else if !errors.Is(err, tc.wantErr) || ok || finals.puts != 0 {
				t.Fatal("source timeout admitted an upload or lost its cause", err)
			}
			stats := ledger.Stats()
			if store.puts != 1 || store.gets != tc.gets || stats.AttemptedOps != tc.ops || stats.ReservedBytes != int64(tc.ops)*block {
				t.Fatalf("source puts=%d gets=%d ledger=%+v", store.puts, store.gets, stats)
			}
		})
	}
}

type failedFinalStore struct {
	FinalStore
	putError  error
	readError error
	puts      int
}

func (s *failedFinalStore) PutStreamOnce(ctx context.Context, k string, n int64, r io.Reader) error {
	s.puts++
	if s.putError != nil {
		return s.putError
	}
	return s.FinalStore.PutStreamOnce(ctx, k, n, r)
}
func (s *failedFinalStore) OpenFinal(ctx context.Context, k string) (io.ReadCloser, error) {
	if s.readError != nil {
		return nil, s.readError
	}
	return s.FinalStore.OpenFinal(ctx, k)
}

func TestV114FinalFailurePreservesProviderCauseWithoutRepeatingPost(t *testing.T) {
	v, store, p, _ := finalFixture(t)
	defer v.Close()
	diagnostic := &sdk.UploadTransportError{Stage: "multipart", Kind: "timeout"}
	fault := &failedFinalStore{FinalStore: store, putError: errors.Join(sdk.ErrSandboxUploadOutcomeUncertain, &sdk.APIError{Operation: "/upload/file/{sessionId}", StatusCode: 503}, diagnostic)}
	v.finalStore = fault
	k := fmt.Sprintf("final/%s/v114-error.bin", v.VolumeID())
	err := v.Finalize(context.Background(), k, int64(len(p)), digest(p))
	var got *sdk.UploadTransportError
	if !errors.Is(err, ErrPending) || !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) || !sdk.IsStatus(err, 503) || !errors.As(err, &got) || got != diagnostic {
		t.Fatalf("provider cause lost: %v", err)
	}
	if err = v.Finalize(context.Background(), k, int64(len(p)), digest(p)); !errors.Is(err, ErrPending) || fault.puts != 1 {
		t.Fatal("typed cause allowed repeat final POST")
	}
}

func TestV114VerificationAuthFailureRecoversByReadOnlyAfterOnePost(t *testing.T) {
	v, store, p, _ := finalFixture(t)
	defer v.Close()
	fault := &failedFinalStore{FinalStore: store, readError: &sdk.APIError{Operation: "/download/file/{id}", StatusCode: 401}}
	v.finalStore = fault
	k := fmt.Sprintf("final/%s/v114-read-auth.bin", v.VolumeID())
	err := v.Finalize(context.Background(), k, int64(len(p)), digest(p))
	if !errors.Is(err, ErrPending) || !sdk.IsStatus(err, 401) || fault.puts != 1 {
		t.Fatalf("verification status lost: %v", err)
	}
	fault.readError = nil
	if err = v.RecoverFinal(context.Background()); err != nil || fault.puts != 1 {
		t.Fatalf("read-only recovery failed/repeated POST: %v", err)
	}
	r, ok := v.FinalState()
	if !ok || !r.Verified {
		t.Fatal("independently read final not verified")
	}
}
