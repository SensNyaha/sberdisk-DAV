package chunkfs

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

type batchMethodOnlyStore struct {
	OfflineStore
	calls int
	err   error
}

func (s *batchMethodOnlyStore) InspectChunkRemovalBatch(ctx context.Context, targets []GCRemovalTarget, journal string) ([]bool, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return []bool{true, false}, nil
}

type batchCapabilityStore struct {
	*batchMethodOnlyStore
	enabled bool
}

type wrappedGCNetworkStore struct {
	*NetworkStore
	removeErr error
}

func (s wrappedGCNetworkStore) DeleteChunkExpected(context.Context, string, ObjectIdentity) error {
	return s.removeErr
}

func TestGCRemovalConfirmationPreservesDecoratorOverride(t *testing.T) {
	netBudget, err := NewNetworkBudget(1, DefaultNetworkBytesPerSecond)
	if err != nil {
		t.Fatal(err)
	}
	network, err := NewNetworkStore(OfflineStore{Root: t.TempDir()}, netBudget, 4096)
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("decorator rejected removal")
	wrapped := wrappedGCNetworkStore{NetworkStore: network, removeErr: want}
	if err := DeleteAndConfirmChunk(t.Context(), wrapped, "chunkfs/object", ObjectIdentity{Size: 4096}, ""); !errors.Is(err, want) {
		t.Fatal("combined removal bypassed the store override", err)
	}
}

func (s *batchCapabilityStore) SupportsGCRemovalBatch() bool {
	return s != nil && s.enabled
}

func TestGCRemovalConfirmationAdmitsBothOperationsBeforeMutation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	remote := OfflineStore{Root: filepath.Join(root, "remote")}
	key := "chunkfs/test/chunk"
	data := make([]byte, 4096)
	if err := remote.PutOnce(ctx, key, data); err != nil {
		t.Fatal(err)
	}
	id, err := remote.InspectObject(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := NewTransferBudget(remote, filepath.Join(root, "ledger"), "/_go_sberdisk_rwtest_confirmed", 16384, 4096, 8192)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	if err := ledger.reserveOperations(ctx, 0, MaxLiveTransferOps-1); err != nil {
		t.Fatal(err)
	}
	if err := DeleteAndConfirmChunk(ctx, ledger, key, id, ""); !errors.Is(err, ErrBudget) {
		t.Fatal("mutation without confirmation budget", err)
	}
	if got, err := remote.InspectObject(ctx, key); err != nil || got != id {
		t.Fatal("budget refusal changed source", got, err)
	}
	if got := ledger.Stats().AttemptedOps; got != MaxLiveTransferOps-1 {
		t.Fatal("partial reservation after refusal", got)
	}
}

func TestGCRemovalBatchCapabilityThroughWrappers(t *testing.T) {
	for _, mode := range []string{"offline", "method_only", "disabled", "enabled", "backend_error"} {
		for _, order := range []string{"network_outer", "transfer_outer"} {
			t.Run(mode+"/"+order, func(t *testing.T) {
				root := t.TempDir()
				offline := OfflineStore{Root: filepath.Join(root, "remote")}
				method := &batchMethodOnlyStore{OfflineStore: offline}
				backendFailure := errors.New("synthetic provider proof failure")
				var underlying Store = offline
				switch mode {
				case "method_only":
					underlying = method
				case "disabled", "enabled", "backend_error":
					underlying = &batchCapabilityStore{batchMethodOnlyStore: method, enabled: mode != "disabled"}
					if mode == "backend_error" {
						method.err = backendFailure
					}
				}
				netBudget, err := NewNetworkBudget(1, DefaultNetworkBytesPerSecond)
				if err != nil {
					t.Fatal(err)
				}
				var ledger *TransferBudget
				wrapLedger := func(s Store) Store {
					t.Helper()
					ledger, err = NewTransferBudget(s, filepath.Join(root, "ledger"), "/_go_sberdisk_rwtest_batch", 16384, 4096, 8192)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { ledger.Close() })
					return ledger
				}
				wrapNetwork := func(s Store) Store {
					t.Helper()
					n, err := NewNetworkStore(s, netBudget, 4096)
					if err != nil {
						t.Fatal(err)
					}
					return n
				}
				var wrapped Store
				if order == "network_outer" {
					wrapped = wrapNetwork(wrapLedger(underlying))
				} else {
					wrapped = wrapLedger(wrapNetwork(underlying))
				}
				batch := wrapped.(gcRemovalBatchCapability)
				wantSupport := mode == "enabled" || mode == "backend_error"
				if batch.SupportsGCRemovalBatch() != wantSupport {
					t.Fatalf("capability mismatch for %s", mode)
				}
				targets := []GCRemovalTarget{
					{Key: "chunkfs/a", Identity: ObjectIdentity{ID: 1, Size: 4096}},
					{Key: "chunkfs/b", Identity: ObjectIdentity{ID: 2, Size: 4096}},
				}
				got, err := batch.InspectChunkRemovalBatch(t.Context(), targets, "journal")
				if !wantSupport {
					if !errors.Is(err, ErrInvalid) || got != nil || method.calls != 0 || ledger.Stats().AttemptedOps != 0 || netBudget.Stats().Peak != 0 {
						t.Fatalf("unsupported batch dispatched or charged: result=%v err=%v calls=%d ledger=%+v network=%+v", got, err, method.calls, ledger.Stats(), netBudget.Stats())
					}
					return
				}
				if mode == "backend_error" {
					if !errors.Is(err, backendFailure) || got != nil {
						t.Fatalf("backend failure masked: %v %v", got, err)
					}
				} else if err != nil || !reflect.DeepEqual(got, []bool{true, false}) {
					t.Fatalf("unexpected batch result: %v %v", got, err)
				}
				if method.calls != 1 || ledger.Stats().AttemptedOps != 1 || ledger.Stats().ReservedBytes != 0 ||
					netBudget.Stats().Peak != 1 || netBudget.Stats().Active != 0 {
					t.Fatalf("incorrect batch accounting: calls=%d ledger=%+v network=%+v", method.calls, ledger.Stats(), netBudget.Stats())
				}
			})
		}
	}
}

func TestGCRemovalBatchNilWrappersFailClosed(t *testing.T) {
	for _, s := range []gcRemovalBatchCapability{(*NetworkStore)(nil), (*TransferBudget)(nil)} {
		if s.SupportsGCRemovalBatch() {
			t.Fatal("nil wrapper advertises support")
		}
		if _, err := s.InspectChunkRemovalBatch(t.Context(), nil, ""); !errors.Is(err, ErrInvalid) {
			t.Fatal("nil wrapper did not fail closed", err)
		}
	}
}
