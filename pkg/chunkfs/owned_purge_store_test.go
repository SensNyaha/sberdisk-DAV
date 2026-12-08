package chunkfs

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type purgeProofStore struct {
	OfflineStore
	enabled           bool
	obs               sdk.PurgeObservation
	err               error
	inspected, purged int
}

func (s *purgeProofStore) SupportsUntouchedPurgeBatch() bool { return s != nil && s.enabled }
func (s *purgeProofStore) SupportsConfirmedPurgeBatch() bool { return s != nil && s.enabled }
func (s *purgeProofStore) InspectUntouchedPurgeBatch(context.Context, []GCRemovalTarget, string) ([]sdk.PurgeObservation, error) {
	s.inspected++
	if s.err != nil {
		return nil, s.err
	}
	return []sdk.PurgeObservation{s.obs}, nil
}
func (s *purgeProofStore) InspectConfirmedPurgeBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	return s.InspectUntouchedPurgeBatch(ctx, targets, journal)
}
func (s *purgeProofStore) InspectOwnedPurge(context.Context, string, ObjectIdentity, string) (sdk.PurgeObservation, error) {
	s.inspected++
	return s.obs, s.err
}
func (s *purgeProofStore) PurgeOwned(context.Context, string, ObjectIdentity) error {
	s.purged++
	return nil
}
func (s *purgeProofStore) RecoverOwnedPurge(context.Context, string, ObjectIdentity, string) (sdk.PurgeObservation, error) {
	panic("unexpected recovery")
}
func (s *purgeProofStore) ReadQuota(context.Context) (QuotaSnapshot, error) {
	panic("unexpected quota")
}

type purgeBatchProof interface {
	UntouchedPurgeBatchInspector
	ConfirmedPurgeBatchInspector
}

func TestOwnedPurgeNilStoresFailClosed(t *testing.T) {
	targets := []GCRemovalTarget{{Key: "chunkfs/source", Identity: ObjectIdentity{ID: 1, Size: 4096}}}
	for _, s := range []purgeBatchProof{(*TransferBudget)(nil), (*NetworkStore)(nil), (*SberDiskAdapter)(nil), &SberDiskAdapter{}} {
		if s.SupportsUntouchedPurgeBatch() || s.SupportsConfirmedPurgeBatch() {
			t.Fatal("uninitialized store advertises capability")
		}
		if rows, err := s.InspectUntouchedPurgeBatch(t.Context(), targets, "journal"); rows != nil || !errors.Is(err, ErrInvalid) {
			t.Fatal(rows, err)
		}
		if rows, err := s.InspectConfirmedPurgeBatch(t.Context(), targets, "journal"); rows != nil || !errors.Is(err, ErrInvalid) {
			t.Fatal(rows, err)
		}
	}
	for _, s := range []OwnedPurgeStore{nil, (*TransferBudget)(nil), (*NetworkStore)(nil), (*SberDiskAdapter)(nil)} {
		if err := PurgeAndConfirmOwned(t.Context(), s, targets[0].Key, targets[0].Identity, "journal"); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
		if s == nil {
			continue
		}
		if _, err := s.InspectOwnedPurge(t.Context(), targets[0].Key, targets[0].Identity, "journal"); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
		if _, err := s.RecoverOwnedPurge(t.Context(), targets[0].Key, targets[0].Identity, "journal"); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
}

func TestOwnedPurgeBatchWrapperAdmission(t *testing.T) {
	for _, order := range []string{"network_outer", "transfer_outer"} {
		for _, confirmed := range []bool{false, true} {
			for _, mode := range []string{"disabled", "empty", "oversize", "nil_context", "canceled", "enabled", "backend_error"} {
				name := order + "/" + mode
				if confirmed {
					name += "/confirmed"
				} else {
					name += "/untouched"
				}
				t.Run(name, func(t *testing.T) {
					failure := errors.New("backend proof failure")
					root := t.TempDir()
					backend := &purgeProofStore{OfflineStore: OfflineStore{Root: filepath.Join(root, "remote")}, enabled: mode != "disabled", obs: sdk.PurgeObservation{ExpectedInTrash: !confirmed, ExpectedAbsent: confirmed, AttemptRecorded: confirmed, CompletionRecorded: confirmed}}
					if mode == "backend_error" {
						backend.err = failure
					}
					nb, err := NewNetworkBudget(1, DefaultNetworkBytesPerSecond)
					if err != nil {
						t.Fatal(err)
					}
					var ledger *TransferBudget
					wrapLedger := func(s Store) Store {
						ledger, err = NewTransferBudget(s, filepath.Join(root, "ledger"), "/_go_sberdisk_rwtest_purgebatch", 16384, 4096, 8192)
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(func() { ledger.Close() })
						return ledger
					}
					wrapNetwork := func(s Store) Store {
						n, e := NewNetworkStore(s, nb, 4096)
						if e != nil {
							t.Fatal(e)
						}
						return n
					}
					var wrapped Store
					if order == "network_outer" {
						wrapped = wrapNetwork(wrapLedger(backend))
					} else {
						wrapped = wrapLedger(wrapNetwork(backend))
					}
					batch := wrapped.(purgeBatchProof)
					if batch.SupportsUntouchedPurgeBatch() != backend.enabled || batch.SupportsConfirmedPurgeBatch() != backend.enabled {
						t.Fatal("capability differs")
					}
					targets := []GCRemovalTarget{{Key: "chunkfs/source", Identity: ObjectIdentity{ID: 1, Size: 4096}}}
					ctx := t.Context()
					wantErr := error(nil)
					wantCalls := 0
					switch mode {
					case "disabled":
						wantErr = ErrInvalid
					case "empty":
						targets = nil
						wantErr = ErrInvalid
					case "oversize":
						targets = make([]GCRemovalTarget, 65)
						wantErr = ErrInvalid
					case "nil_context":
						ctx = nil
						wantErr = ErrInvalid
					case "canceled":
						c, cancel := context.WithCancel(ctx)
						cancel()
						ctx = c
						wantErr = context.Canceled
					case "backend_error":
						wantErr = failure
						wantCalls = 1
					case "enabled":
						wantCalls = 1
					}
					inspect := batch.InspectUntouchedPurgeBatch
					if confirmed {
						inspect = batch.InspectConfirmedPurgeBatch
					}
					got, err := inspect(ctx, targets, "journal")
					if !errors.Is(err, wantErr) {
						t.Fatalf("err=%v want=%v", err, wantErr)
					}
					if wantErr != nil && got != nil {
						t.Fatal("partial observations on error")
					}
					if wantErr == nil && (len(got) != 1 || got[0] != backend.obs) {
						t.Fatal("proof differs")
					}
					stats, net := ledger.Stats(), nb.Stats()
					if backend.inspected != wantCalls || backend.purged != 0 || stats.AttemptedOps != uint64(wantCalls) || stats.ReservedBytes != 0 || net.Active != 0 || net.Peak != int64(wantCalls) {
						t.Fatalf("admission mismatch calls=%d ledger=%+v network=%+v", backend.inspected, stats, net)
					}
				})
			}
		}
	}
}

func TestOwnedPurgeFallbackRequiresConsistentProof(t *testing.T) {
	valid := sdk.PurgeObservation{AttemptRecorded: true, CompletionRecorded: true, ExpectedAbsent: true}
	for _, tc := range []struct {
		name   string
		change func(*sdk.PurgeObservation)
		ok     bool
	}{
		{"valid", func(*sdk.PurgeObservation) {}, true},
		{"reused_path", func(o *sdk.PurgeObservation) { o.PathReused = true }, true},
		{"no_attempt", func(o *sdk.PurgeObservation) { o.AttemptRecorded = false }, false},
		{"no_completion", func(o *sdk.PurgeObservation) { o.CompletionRecorded = false }, false},
		{"not_absent", func(o *sdk.PurgeObservation) { o.ExpectedAbsent = false }, false},
		{"active", func(o *sdk.PurgeObservation) { o.ExpectedStillActive = true }, false},
		{"trash", func(o *sdk.PurgeObservation) { o.ExpectedInTrash = true }, false},
		{"pending", func(o *sdk.PurgeObservation) { o.PendingRecorded = true }, false},
		{"pending_digest", func(o *sdk.PurgeObservation) { o.PendingPathDigest = "unresolved" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := valid
			tc.change(&obs)
			s := &purgeProofStore{obs: obs}
			err := PurgeAndConfirmOwned(t.Context(), s, "chunkfs/source", ObjectIdentity{ID: 1, Size: 4096}, "journal")
			if (tc.ok && err != nil) || (!tc.ok && !errors.Is(err, ErrPending)) || s.purged != 1 || s.inspected != 1 {
				t.Fatal(err, s.purged, s.inspected)
			}
		})
	}
}

func TestOwnedPurgeConfirmationReservesBothBeforeMutation(t *testing.T) {
	backend := &purgeProofStore{obs: sdk.PurgeObservation{AttemptRecorded: true, CompletionRecorded: true, ExpectedAbsent: true}}
	b, err := NewTransferBudget(backend, t.TempDir(), "/_go_sberdisk_rwtest_purgepair", 16384, 4096, 8192)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.reserveOperations(t.Context(), 0, MaxLiveTransferOps-1); err != nil {
		t.Fatal(err)
	}
	if err = PurgeAndConfirmOwned(t.Context(), b, "chunkfs/source", ObjectIdentity{ID: 1, Size: 4096}, "journal"); !errors.Is(err, ErrBudget) {
		t.Fatal(err)
	}
	if backend.purged != 0 || backend.inspected != 0 || b.Stats().AttemptedOps != MaxLiveTransferOps-1 {
		t.Fatal("partial reservation or side effect")
	}
}
