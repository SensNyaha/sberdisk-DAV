//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type gcProofStore struct {
	chunkfs.OfflineStore
	reads, mutations  int
	onRead            func()
	identityChange    bool
	identityCollision bool
}

func (s *gcProofStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.reads++
	return s.OfflineStore.Get(ctx, key)
}
func (s *gcProofStore) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	s.reads++
	if s.onRead != nil {
		f := s.onRead
		s.onRead = nil
		f()
	}
	return s.OfflineStore.OpenFinal(ctx, key)
}
func (s *gcProofStore) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	x, err := s.OfflineStore.InspectObject(ctx, key)
	if s.identityChange && s.reads > 0 {
		x.ID = 1
	}
	if s.identityCollision {
		x.ID = 1
	}
	return x, err
}
func (s *gcProofStore) PutOnce(context.Context, string, []byte) error {
	s.mutations++
	return errors.New("forbidden mutation")
}
func (s *gcProofStore) PutStreamOnce(context.Context, string, int64, io.Reader) error {
	s.mutations++
	return errors.New("forbidden mutation")
}
func (s *gcProofStore) DeleteChunk(context.Context, string) error {
	s.mutations++
	return errors.New("forbidden mutation")
}

func completedGCFixture(t *testing.T, multi bool) (*namespace, *completionQueue, completionTorrent, *gcProofStore) {
	t.Helper()
	n, q, m, _ := completionFixture(t, multi)
	if err := q.process(context.Background(), n, m.InfoHash); err != nil {
		t.Fatal(err)
	}
	return n, q, m, &gcProofStore{OfflineStore: chunkfs.OfflineStore{Root: n.scope}}
}

type gcSingleSourceReviewStore struct {
	gcProofStore
	identity              chunkfs.ObjectIdentity
	data                  []byte
	timeouts, boundReads  int
	replaceDuringFirstGET bool
}

func (s *gcSingleSourceReviewStore) SupportsChunkMetadataBatch() bool { return true }
func (s *gcSingleSourceReviewStore) SupportsChunkReview() bool        { return true }

func (s *gcSingleSourceReviewStore) InspectChunkMetadataBatch(context.Context, []string) ([]chunkfs.ObjectIdentity, error) {
	return nil, errors.New("unexpected batch")
}

func (s *gcSingleSourceReviewStore) InspectObject(context.Context, string) (chunkfs.ObjectIdentity, error) {
	return s.identity, nil
}

func (s *gcSingleSourceReviewStore) Get(context.Context, string) ([]byte, error) {
	s.reads++
	return nil, chunkfs.ErrSignedBlockReadTimeout
}

func (s *gcSingleSourceReviewStore) GetChunkForReview(_ context.Context, _ string, expected chunkfs.ObjectIdentity) ([]byte, error) {
	s.boundReads++
	if expected != s.identity {
		return nil, chunkfs.ErrBusy
	}
	if s.boundReads <= s.timeouts {
		if s.replaceDuringFirstGET && s.boundReads == 1 {
			s.identity.ID++
		}
		return nil, chunkfs.ErrSignedBlockReadTimeout
	}
	return s.data, nil
}

func TestGCSingleSourceUsesBoundedIdentityProof(t *testing.T) {
	const bytesPerBlock = 4096
	const key = "chunkfs/0123456789abcdef0123456789abcdef/block-000000000000-gen-00000000000000000001"
	plan := completionGCPlan{Scope: "/_go_sberdisk_rwtest_single_source", Backend: "sberdisk"}
	data := bytes.Repeat([]byte{7}, bytesPerBlock)
	digest := sha256.Sum256(data)
	identity := chunkfs.ObjectIdentity{ID: 42, Size: bytesPerBlock}
	for _, tc := range []struct {
		name                string
		timeouts, capBlocks int
		changeDuringGET     bool
		approvedChanged     bool
		wantErr             error
		wantReads           int
		wantOps             uint64
	}{
		{"healthy", 0, 2, false, false, nil, 1, 3},
		{"one timeout", 1, 2, false, false, nil, 2, 4},
		{"repeated timeout", 2, 2, false, false, chunkfs.ErrSignedBlockReadTimeout, 2, 3},
		{"retry denied by ledger", 1, 1, false, false, chunkfs.ErrBudget, 1, 2},
		{"different ID on retry", 1, 2, true, false, chunkfs.ErrBusy, 2, 3},
		{"different ID before an approved review", 0, 2, false, true, chunkfs.ErrCorrupt, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &gcSingleSourceReviewStore{identity: identity, data: data, timeouts: tc.timeouts,
				replaceDuringFirstGET: tc.changeDuringGET}
			expected := reviewedGCObject(plan.Scope, key, hex.EncodeToString(digest[:]), identity)
			before := completionGCObject{Key: key, SHA256: expected.SHA256,
				Identity: chunkfs.ObjectIdentity{Size: bytesPerBlock}}
			if tc.approvedChanged {
				before = expected
				store.identity.ID++
			}
			sources := []completionGCObject{before}
			budget, err := chunkfs.NewTransferBudget(store, t.TempDir(), plan.Scope,
				int64(tc.capBlocks)*bytesPerBlock, bytesPerBlock, bytesPerBlock)
			if err != nil {
				t.Fatal(err)
			}
			defer budget.Close()
			err = proveCompletionGCSources(t.Context(), plan, sources, budget, budget, 1, tc.approvedChanged)
			stats := budget.Stats()
			if !errors.Is(err, tc.wantErr) || store.boundReads != tc.wantReads || store.reads != 0 ||
				store.mutations != 0 || stats.AttemptedOps != tc.wantOps ||
				stats.ReservedBytes != int64(tc.wantReads)*bytesPerBlock {
				t.Fatalf("unexpected source review: error=%v bound=%d unbound=%d mutations=%d budget=%+v",
					err, store.boundReads, store.reads, store.mutations, stats)
			}
			want := before
			if tc.wantErr == nil {
				want = expected
			}
			if sources[0] != want {
				t.Fatal("source proof changed unexpectedly")
			}
		})
	}
}

func privateGCOutput(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "plans")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "review.json")
}

func TestCompletionGCPlanFreshProofAndPrivateOutput(t *testing.T) {
	n, q, m, store := completedGCFixture(t, true)
	before, err := os.ReadFile(n.statePath())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planCompletionGC(context.Background(), n, q, m.InfoHash, store, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if !plan.DryRun || plan.MutationAuthorized || !plan.RequiresFreshReview || len(plan.Files) != 3 || plan.SourceObjects != 12 || plan.FinalBytes != 44020 || plan.SourceBytes != 12*4096 || store.mutations != 0 {
		t.Fatal("incorrect review", plan.SourceObjects, plan.SourceBytes, plan.FinalBytes, store.mutations)
	}
	after, _ := os.ReadFile(n.statePath())
	if !bytes.Equal(before, after) {
		t.Fatal("review changed namespace")
	}
	output := privateGCOutput(t)
	digest, err := writeGCPlan(output, plan)
	if err != nil || len(digest) != 64 {
		t.Fatal(err)
	}
	st, _ := os.Lstat(output)
	if st.Mode().Perm() != 0600 {
		t.Fatal("plan must be private")
	}
	content, _ := os.ReadFile(output)
	if _, err = writeGCPlan(output, plan); err == nil {
		t.Fatal("immutable plan overwritten")
	}
	unchanged, _ := os.ReadFile(output)
	if !bytes.Equal(content, unchanged) {
		t.Fatal("existing plan changed")
	}
	for _, f := range plan.Files {
		v := n.volume(f.ID)
		state, _ := v.FinalState()
		if state.Pruning || state.GCDone || state.GCKey != "" {
			t.Fatal("review advanced cleanup")
		}
	}
}

func TestGCReviewChecksMinimumTransferBudgetBeforeProof(t *testing.T) {
	const block = 4096
	const finalBytes = 19003
	const sourceObjects = 5
	const minimum = finalBytes + sourceObjects*block
	for _, tc := range []struct {
		name       string
		maximum    int64
		operations uint64
		rejected   bool
	}{
		{"one_byte_short", minimum - 1, 0, true},
		{"one_operation_short", minimum, chunkfs.MaxLiveTransferOps - 3*(sourceObjects+1) + 1, true},
		{"exact_minimum", minimum, chunkfs.MaxLiveTransferOps - 3*(sourceObjects+1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			n, q, meta, proof := completedGCFixture(t, false)
			state, scope := n.dir, n.scope
			n.close()
			ledgerDir := t.TempDir()
			ledgerPath := filepath.Join(ledgerDir, "transfer-budget.json")
			initial, err := json.Marshal(map[string]any{
				"Version": 1, "Scope": scope, "MaximumBytes": tc.maximum,
				"ReservedBytes": 0, "AttemptedOps": tc.operations,
			})
			if err != nil || os.WriteFile(ledgerPath, initial, 0600) != nil {
				t.Fatal("ledger fixture", err)
			}
			metered, err := chunkfs.NewTransferBudget(proof.OfflineStore, ledgerDir, scope, tc.maximum, block, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			defer metered.Close()
			before := metered.Stats()
			output := privateGCOutput(t)
			err = runGCPlanAction(ctx, state, q.dir, filepath.Join(filepath.Dir(state), "mnt"), meta.InfoHash,
				"", output, metered, block, 2*block, 4*block, 0, defaultNetworkPolicy(), true)
			if tc.rejected {
				if !errors.Is(err, chunkfs.ErrBudget) {
					t.Fatal("insufficient complete-read budget", err)
				}
				if current := metered.Stats(); current != before {
					t.Fatalf("infeasible review spent payload or operations: before=%+v after=%+v", before, current)
				}
				if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("infeasible review saved a partial plan", err)
				}
				return
			}
			if err != nil {
				t.Fatal("exact minimum must admit proof", err)
			}
			var report completionGCPlan
			if err := completionRead(output, &report); err != nil || report.SourceObjects != sourceObjects || report.FinalBytes != finalBytes || report.MutationAuthorized {
				t.Fatal("complete read-only proof differs", err)
			}
			if stats := metered.Stats(); stats.RemainingBytes != 0 || stats.AttemptedOps != chunkfs.MaxLiveTransferOps {
				t.Fatal("proof did not consume exactly the remaining budget", stats)
			}
		})
	}
}

type gcFinalProofBody struct {
	io.Reader
	closeErr error
}

func (r gcFinalProofBody) Close() error { return r.closeErr }

type gcFinalProofStore struct {
	chunkfs.OfflineStore
	identity chunkfs.ObjectIdentity
	bodies   []gcFinalProofBody
	opened   int
}

func (s *gcFinalProofStore) OpenPublished(context.Context, chunkfs.Publication) (io.ReadCloser, error) {
	if s.opened == len(s.bodies) {
		return nil, errors.New("unexpected final GET")
	}
	body := s.bodies[s.opened]
	s.opened++
	return body, nil
}

func (s *gcFinalProofStore) InspectObject(context.Context, string) (chunkfs.ObjectIdentity, error) {
	return s.identity, nil
}

func TestCompletionGCPlanRetriesOwnedFinalReadFailure(t *testing.T) {
	const size = 4096
	payload := bytes.Repeat([]byte("a"), size)
	sum := sha256.Sum256(payload)
	identity := chunkfs.ObjectIdentity{ID: 11, Size: size}
	file := completionGCFile{
		File: "alpha.bin", VolumeID: strings.Repeat("a", 32),
		Final: completionGCObject{Key: "files/alpha.bin", SHA256: hex.EncodeToString(sum[:]), Identity: identity},
	}
	var err error
	file.PublicationOwnerSHA256, err = publicationForGCFile(file).OwnerSHA256()
	if err != nil {
		t.Fatal(err)
	}
	plan := completionGCPlan{Scope: "/test", Backend: "sberdisk", PublicationProtocol: 1, PublicationPrefix: "files"}
	short := func(closeErr error) gcFinalProofBody {
		return gcFinalProofBody{io.MultiReader(bytes.NewReader(payload[:23]), iotest.ErrReader(io.ErrUnexpectedEOF)), closeErr}
	}
	transient := func() gcFinalProofBody {
		return gcFinalProofBody{Reader: io.MultiReader(bytes.NewReader(payload[:23]), iotest.ErrReader(errors.New("transient response body failure")))}
	}
	complete := func() gcFinalProofBody { return gcFinalProofBody{Reader: bytes.NewReader(payload)} }
	for _, tc := range []struct {
		name     string
		bodies   []gcFinalProofBody
		maximum  int64
		wantGETs int
		wantErr  error
		wantStep string
	}{
		{"whole proof restarts", []gcFinalProofBody{short(nil), complete()}, 2 * size, 2, nil, ""},
		{"transport body error restarts", []gcFinalProofBody{transient(), complete()}, 2 * size, 2, nil, ""},
		{"persistent truncation", []gcFinalProofBody{short(nil), short(nil)}, 3 * size, 2, io.ErrUnexpectedEOF, "payload_read"},
		{"identity proof failed on close", []gcFinalProofBody{short(chunkfs.ErrCorrupt), complete()}, 2 * size, 1, chunkfs.ErrCorrupt, "payload_close"},
		{"ledger refuses another final", []gcFinalProofBody{short(nil), complete()}, size, 1, chunkfs.ErrBudget, "payload_open"},
		{"full body with wrong hash", []gcFinalProofBody{{Reader: strings.NewReader(strings.Repeat("b", size))}, complete()}, 2 * size, 1, chunkfs.ErrCorrupt, "integrity"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &gcFinalProofStore{
				OfflineStore: chunkfs.OfflineStore{Root: t.TempDir()},
				identity:     identity, bodies: tc.bodies,
			}
			ledger, err := chunkfs.NewTransferBudget(store, t.TempDir(), plan.Scope, tc.maximum, size, size)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			proof, err := proveCompletionGCFinal(t.Context(), plan, file, ledger, ledger)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("proof error %v, want %v", err, tc.wantErr)
			}
			if err != nil {
				var review *gcObjectReviewError
				if !errors.As(err, &review) || review.kind != "final" || review.step != tc.wantStep {
					t.Fatalf("final proof failed without the expected %s stage", tc.wantStep)
				}
			}
			if err == nil && (proof.Key != file.Final.Key || proof.SHA256 != file.Final.SHA256 || proof.Identity != identity) {
				t.Fatalf("unexpected final proof: %+v", proof)
			}
			if stats := ledger.Stats(); store.opened != tc.wantGETs || stats.ReservedBytes != int64(tc.wantGETs)*size {
				t.Fatalf("GETs %d, ledger %+v", store.opened, stats)
			}
		})
	}
}

func TestCompletionGCPlanRejectsUnprovenDependencies(t *testing.T) {
	for _, kind := range []string{"active-job", "orphan-volume", "journal-before", "journal-after", "identity-change", "identity-collision", "queue-change", "queue-identity-change", "corrupt-source", "corrupt-final"} {
		t.Run(kind, func(t *testing.T) {
			n, q, m, store := completedGCFixture(t, false)
			v, _, _ := n.completionVolume("one.bin")
			f, _ := v.FinalState()
			checkCalls := 0
			check := func(context.Context) error {
				checkCalls++
				if kind == "journal-before" || kind == "journal-after" && checkCalls > 1 {
					return chunkfs.ErrPending
				}
				return nil
			}
			switch kind {
			case "active-job":
				if err := q.register(context.Background(), completionMetainfo([]string{"one.bin"}, [][]byte{bytes.Repeat([]byte{2}, 19003)}, false)); err != nil {
					t.Fatal(err)
				}
			case "orphan-volume":
				if err := os.Mkdir(filepath.Join(n.dir, "volumes", strings.Repeat("f", 32)), 0700); err != nil {
					t.Fatal(err)
				}
			case "identity-change":
				store.identityChange = true
			case "identity-collision":
				store.identityCollision = true
			case "queue-change":
				store.onRead = func() {
					if err := q.register(context.Background(), completionMetainfo([]string{"new.bin"}, [][]byte{{2}}, false)); err != nil {
						t.Error(err)
					}
				}
			case "queue-identity-change":
				store.onRead = func() {
					if err := q.save("identity.json", completionQueueIdentity{1, strings.Repeat("a", 32)}, false); err != nil {
						t.Error(err)
					}
				}
			case "corrupt-source":
				key := v.RemoteBlocks()[0]
				// Prime the namespace cache; proof MUST independently reread.
				if _, err := n.store.Get(context.Background(), key); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(n.scope, filepath.FromSlash(key)), bytes.Repeat([]byte{99}, 4096), 0600); err != nil {
					t.Fatal(err)
				}
			case "corrupt-final":
				if err := os.WriteFile(filepath.Join(n.scope, filepath.FromSlash(f.Key)), bytes.Repeat([]byte{99}, int(f.Size)), 0600); err != nil {
					t.Fatal(err)
				}
			}
			want := error(chunkfs.ErrBusy)
			switch kind {
			case "orphan-volume":
				want = errNSInvalid
			case "journal-before", "journal-after":
				want = chunkfs.ErrPending
			case "corrupt-source", "corrupt-final", "identity-collision":
				want = chunkfs.ErrCorrupt
			}
			if _, err := planCompletionGC(context.Background(), n, q, m.InfoHash, store, check); !errors.Is(err, want) {
				t.Fatal("wrong refusal boundary", kind, err)
			}
			if store.mutations != 0 {
				t.Fatal("mutation during review")
			}
			if (kind == "active-job" || kind == "orphan-volume" || kind == "journal-before") && store.reads != 0 {
				t.Fatal("failed local preflight performed body GET")
			}
			state, _ := v.FinalState()
			if state.Pruning || state.GCDone {
				t.Fatal("failed plan advanced pruning")
			}
		})
	}
}

func TestGCReviewRequiresNoWriterAndPreservesQuarantine(t *testing.T) {
	c := testLiveConfig(t)
	c.Action = "plan-completion-gc"
	c.ApproveWrites = false
	if err := validateLiveConfig(c); err != nil || c.needsWriter() {
		t.Fatal("read-only review created writer", err)
	}
	for i := 0; i < 3; i++ {
		bad := c
		switch i {
		case 0:
			bad.ApproveWrites = true
		case 1:
			bad.ApproveDeletes = true
		case 2:
			bad.ApproveChunkDelete = true
		}
		if validateLiveConfig(bad) == nil {
			t.Fatal("review accepted mutation flags")
		}
	}
	if err := checkGCReviewJournal(context.Background(), c.SandboxRoot, c.JournalDir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unrecognized.pending", "unresolved.replacement"} {
		p := filepath.Join(c.JournalDir, name)
		content := []byte("uncertain-evidence")
		if os.WriteFile(p, content, 0600) != nil {
			t.Fatal("marker fixture")
		}
		if checkGCReviewJournal(context.Background(), c.SandboxRoot, c.JournalDir) == nil {
			t.Fatal("quarantine admitted")
		}
		after, _ := os.ReadFile(p)
		if !bytes.Equal(content, after) {
			t.Fatal("review changed quarantine")
		}
		if os.Remove(p) != nil {
			t.Fatal("local fixture removal")
		}
	}
}

func TestCompletionGCPlanIncludesLiveAndTombstonedAliases(t *testing.T) {
	for _, tomb := range []bool{false, true} {
		t.Run(map[bool]string{false: "live", true: "tombstone"}[tomb], func(t *testing.T) {
			n, q, m, store := completedGCFixture(t, false)
			_, id, _ := n.completionVolume("one.bin")
			other, err := n.create(nsRoot, "alias.bin", "file")
			if err != nil {
				t.Fatal(err)
			}
			source, err := os.ReadFile(filepath.Join(n.volumePath(id), "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			state, scope := n.dir, n.scope
			n.close()
			// Simulate a locally cloned manifest with the same remote VolumeID.
			if err = os.WriteFile(filepath.Join(state, "volumes", other.ID, "manifest.json"), source, 0600); err != nil {
				t.Fatal(err)
			}
			n, err = openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer n.close()
			if err = q.prepare(context.Background(), n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
				t.Fatal(err)
			}
			if tomb {
				if err = n.unlink(nsRoot, "alias.bin", false); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = planCompletionGC(context.Background(), n, q, m.InfoHash, store, func(context.Context) error { return nil }); err == nil {
				t.Fatal("shared live/tombstoned ownership accepted")
			}
			if store.reads != 0 || store.mutations != 0 {
				t.Fatal("alias preflight reached network")
			}
		})
	}
}

func TestCompletionGCPlanActionAttestsQueueAndDoesNotMutate(t *testing.T) {
	n, q, m, store := completedGCFixture(t, false)
	state, scope := n.dir, n.scope
	n.close()
	output := privateGCOutput(t)
	if err := runGCPlanAction(context.Background(), state, q.dir, filepath.Join(filepath.Dir(state), "mnt"), m.InfoHash, "", output, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, defaultNetworkPolicy(), false); err != nil {
		t.Fatal(err)
	}
	var p completionGCPlan
	if err := completionRead(output, &p); err != nil || p.SourceObjects != 5 || p.MutationAuthorized {
		t.Fatal("CLI action proof differs", err)
	}
	if store.mutations != 0 {
		t.Fatal("mutation")
	}
	if err := runGCPlanAction(context.Background(), state, q.dir, filepath.Join(filepath.Dir(state), "mnt"), m.InfoHash, "", output, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, defaultNetworkPolicy(), false); err == nil {
		t.Fatal("existing output accepted")
	}
	var binding completionBinding
	if err := completionRead(filepath.Join(q.dir, "binding.json"), &binding); err != nil {
		t.Fatal(err)
	}
	if binding.Version != completionBindingVersion {
		t.Fatal("binding changed")
	}
}

func TestCompletionGCPlanActionWithReadOnlyQueue(t *testing.T) {
	n, q, m, _ := completedGCFixture(t, false)
	state, scope := n.dir, n.scope
	n.close()
	base := filepath.Dir(state)
	if err := os.Mkdir(filepath.Join(base, "journal"), 0700); err != nil {
		t.Fatal(err)
	}
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = syscall.Mount(q.dir, q.dir, "", syscall.MS_BIND, ""); err != nil {
		if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			t.Skip("read-only bind mount requires CAP_SYS_ADMIN")
		}
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Unmount(q.dir, 0); err != nil {
			t.Error(err)
		}
	})
	if err = syscall.Mount("", q.dir, "", syscall.MS_BIND|syscall.MS_REMOUNT|syscall.MS_RDONLY, ""); err != nil {
		t.Fatal(err)
	}
	if f, err := os.OpenFile(filepath.Join(q.dir, ".completion-lock"), os.O_RDWR, 0); !errors.Is(err, syscall.EROFS) {
		if f != nil {
			f.Close()
		}
		t.Fatal("negative control did not expose a kernel read-only queue", err)
	}
	output := privateGCOutput(t)
	mountpoint := filepath.Join(base, "mnt")
	store := chunkfs.OfflineStore{Root: scope}
	if err = runGCPlanAction(t.Context(), state, q.dir, mountpoint, m.InfoHash, "", output,
		store, 4096, 8192, 16384, 0, defaultNetworkPolicy(), false); err != nil {
		t.Fatal("GET-only planner could not lock the sealed queue", err)
	}
	var plan completionGCPlan
	if err = completionRead(output, &plan); err != nil || plan.SourceObjects != 5 || plan.MutationAuthorized {
		t.Fatal("read-only queue proof differs", err)
	}
	if after, err := gcEvidenceDigest(base); err != nil || after != before {
		t.Fatal("GET-only planner changed retained evidence", err)
	}
}

func TestCompletionGCExtendedReportCannotAuthorizeExecution(t *testing.T) {
	n, q, m, store := completedGCFixture(t, false)
	ctx := t.Context()
	report, err := planCompletionGCReview(ctx, n, q, m.InfoHash, store, noGCQuarantine, q.gcFence, 1, true, nil)
	if err != nil || report.Version != extendedGCReviewVersion || !report.DryRun || report.MutationAuthorized || report.SourceObjects != 5 {
		t.Fatal("extended report must independently prove the complete source set", err)
	}
	file := privateGCOutput(t)
	sum, err := writeGCPlan(file, report)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readApprovedGCPlan(file, sum); !errors.Is(err, errNSInvalid) {
		t.Fatal("matching SHA must not make an extended report executable", err)
	}
	reads := store.reads
	if err := executeCompletionGC(ctx, n, q, report, sum, "", store, noGCQuarantine, false, false); !errors.Is(err, errNSInvalid) ||
		store.reads != reads || store.mutations != 0 {
		t.Fatal("extended report admitted provider operations in execution", err)
	}
}

type pairedGCReviewStore struct {
	chunkfs.OfflineStore
	ready     chan struct{}
	started   atomic.Int32
	active    atomic.Int32
	peak      atomic.Int32
	corrupt   bool
	interrupt bool
}

func (s *pairedGCReviewStore) Get(ctx context.Context, key string) ([]byte, error) {
	active := s.active.Add(1)
	defer s.active.Add(-1)
	for peak := s.peak.Load(); active > peak; peak = s.peak.Load() {
		if s.peak.CompareAndSwap(peak, active) {
			break
		}
	}
	read := s.started.Add(1)
	if read == 2 {
		close(s.ready)
	}
	select {
	case <-s.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if s.corrupt && read == 2 {
		// This peer must finish before the failed observer returns.
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if s.interrupt && read == 1 {
		return nil, errors.Join(chunkfs.ErrBlockReadInterrupted, io.ErrUnexpectedEOF)
	}
	data, err := s.OfflineStore.Get(ctx, key)
	if err == nil && s.corrupt && read == 1 {
		data[0] ^= 1
	}
	return data, err
}

func TestCompletionGCPlanReviewsSourcesConcurrently(t *testing.T) {
	for _, mode := range []string{"complete", "corrupt", "interrupted once"} {
		t.Run(mode, func(t *testing.T) {
			n, q, m, _ := completedGCFixture(t, false)
			store := &pairedGCReviewStore{
				OfflineStore: chunkfs.OfflineStore{Root: n.scope},
				ready:        make(chan struct{}),
				corrupt:      mode == "corrupt",
				interrupt:    mode == "interrupted once",
			}
			budget, err := chunkfs.NewNetworkBudget(2, chunkfs.DefaultNetworkBytesPerSecond)
			if err != nil {
				t.Fatal(err)
			}
			proof, err := chunkfs.NewNetworkStore(store, budget, n.blocks)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			plan, err := planCompletionGCReview(ctx, n, q, m.InfoHash, proof, noGCQuarantine, q.gcFence, 2, false, nil)
			if store.peak.Load() != 2 || store.active.Load() != 0 {
				t.Fatal("review did not use and release its two GET permits", err)
			}
			if store.corrupt {
				if !errors.Is(err, chunkfs.ErrCorrupt) || ctx.Err() != nil {
					t.Fatal("corrupt source did not cancel the peer before the deadline", err)
				}
				if plan.Version != 0 || len(plan.Files) != 0 {
					t.Fatal("failed source proof returned a partial plan")
				}
				return
			}
			wantReads := int32(5)
			if store.interrupt {
				wantReads++
			}
			if err != nil || store.started.Load() != wantReads {
				t.Fatal("concurrent review missed full source proof", err)
			}
			if plan.SourceObjects != 5 || !plan.DryRun || plan.MutationAuthorized {
				t.Fatal("concurrent review output differs")
			}
		})
	}
}

func TestGCReviewOpenDoesNotRepairMissingOrUncertainManifest(t *testing.T) {
	for _, kind := range []string{"missing", "pending"} {
		t.Run(kind, func(t *testing.T) {
			n, _, _, _ := completionFixture(t, false)
			v, id, err := n.completionVolume("one.bin")
			if err != nil {
				t.Fatal(err)
			}
			if err = v.Sync(context.Background()); err != nil {
				t.Fatal(err)
			}
			r, err := v.InspectReferences()
			if err != nil {
				t.Fatal(err)
			}
			manifest := filepath.Join(n.volumePath(id), "manifest.json")
			data, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			state, scope := n.dir, n.scope
			n.close()
			if kind == "missing" {
				if os.Remove(manifest) != nil {
					t.Fatal("local fixture")
				}
			} else {
				var fields map[string]json.RawMessage
				if json.Unmarshal(data, &fields) != nil {
					t.Fatal("manifest fixture")
				}
				fields["Pending"], err = json.Marshal(chunkfs.Intent{Block: 0, Key: r.References[0].Key, SHA256: r.References[0].SHA256})
				if err != nil {
					t.Fatal(err)
				}
				data, err = json.Marshal(fields)
				if err != nil || os.WriteFile(manifest, data, 0600) != nil {
					t.Fatal("pending fixture")
				}
			}
			opened, err := openNamespaceForReview(state, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, true)
			if err == nil {
				opened.close()
				t.Fatal("review repaired uncertain/lost state")
			}
			if kind == "missing" {
				if _, err = os.Lstat(manifest); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("lost manifest recreated")
				}
			} else {
				after, _ := os.ReadFile(manifest)
				if !bytes.Equal(data, after) {
					t.Fatal("pending evidence changed")
				}
			}
		})
	}
}

func TestGCReviewMetadataBoundBeforeOpeningVolumes(t *testing.T) {
	n, _, _, _ := completionFixture(t, false)
	for i := 0; i < 4; i++ {
		if _, err := n.create(nsRoot, string(rune('a'+i))+".bin", "file"); err != nil {
			t.Fatal(err)
		}
	}
	var manifests []string
	for id := range n.volumes {
		manifests = append(manifests, filepath.Join(n.volumePath(id), "manifest.json"))
	}
	state, scope := n.dir, n.scope
	n.close()
	for _, p := range manifests {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, bytes.Repeat([]byte{' '}, (4<<20)-len(data))...)
		if os.WriteFile(p, data, 0600) != nil {
			t.Fatal("bounded metadata fixture")
		}
	}
	if opened, err := openNamespaceForReview(state, chunkfs.OfflineStore{Root: scope}, 4096, 8192, 16384, 0, true); !errors.Is(err, chunkfs.ErrBudget) {
		if opened != nil {
			opened.close()
		}
		t.Fatal("metadata ceiling not enforced before Volume opens", err)
	}
}
