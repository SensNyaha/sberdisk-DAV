//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type purgeBatchBoundaryProof struct {
	chunkfs.OwnedPurgeStore // no mutation or fallback methods may be called
	calls                   []string
	seen                    []chunkfs.GCRemovalTarget
	cancel                  context.CancelFunc
	cancelAt                int
	failAt                  int
	shortAt                 int
}

func (*purgeBatchBoundaryProof) SupportsUntouchedPurgeBatch() bool { return true }
func (*purgeBatchBoundaryProof) SupportsConfirmedPurgeBatch() bool { return true }

func (s *purgeBatchBoundaryProof) InspectUntouchedPurgeBatch(ctx context.Context, targets []chunkfs.GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	return s.batch(ctx, "untouched", targets)
}
func (s *purgeBatchBoundaryProof) InspectConfirmedPurgeBatch(ctx context.Context, targets []chunkfs.GCRemovalTarget, journal string) ([]sdk.PurgeObservation, error) {
	return s.batch(ctx, "confirmed", targets)
}
func (s *purgeBatchBoundaryProof) batch(ctx context.Context, kind string, targets []chunkfs.GCRemovalTarget) ([]sdk.PurgeObservation, error) {
	if len(targets) == 0 || len(targets) > 64 {
		return nil, chunkfs.ErrInvalid
	}
	s.calls = append(s.calls, fmt.Sprintf("%s:%d", kind, len(targets)))
	s.seen = append(s.seen, targets...)
	if len(s.calls) == s.failAt {
		return nil, &sdk.APIError{Operation: "batch-trash-list", StatusCode: 502}
	}
	out := make([]sdk.PurgeObservation, len(targets))
	for i := range out {
		out[i] = sdk.PurgeObservation{ExpectedInTrash: kind == "untouched", ExpectedAbsent: kind == "confirmed", AttemptRecorded: kind == "confirmed", CompletionRecorded: kind == "confirmed"}
	}
	if len(s.calls) == s.cancelAt {
		s.cancel()
	}
	if len(s.calls) == s.shortAt {
		out = out[:len(out)-1]
	}
	return out, nil
}

// The batch collector must preserve target order/identity and reject the
// whole proof if any page fails, is truncated, or returns after cancellation.
func TestCompletionPurgeBatch172RejectsPartialOrCanceledProof(t *testing.T) {
	var p completionPurgePlan
	attempts := map[string]string{}
	for i := 0; i < 172; i++ {
		key := fmt.Sprintf("chunkfs/block-%03d", i)
		p.Sources = append(p.Sources, completionGCObject{Key: key, Identity: chunkfs.ObjectIdentity{ID: int64(1000 + i), Size: 4096}})
		if i < 144 {
			attempts[key] = "confirmed"
		}
	}
	for _, tc := range []struct {
		name                                 string
		cancelAt, failAt, shortAt, wantCalls int
	}{
		{"success", 0, 0, 0, 4},
		{"cancel-before-confirmed", 1, 0, 0, 1},
		{"cancel-in-confirmed", 0 + 3, 0, 0, 3},
		{"cancel-last-page", 4, 0, 0, 4},
		{"http502-second-confirmed", 0, 3, 0, 3},
		{"short-final-page", 0, 0, 4, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			proof := &purgeBatchBoundaryProof{cancel: cancel, cancelAt: tc.cancelAt, failAt: tc.failAt, shortAt: tc.shortAt}
			states, err := collectPurgeStates(ctx, p, proof, "mock-journal", 4, attempts)
			want := []string{"untouched:28", "confirmed:64", "confirmed:64", "confirmed:16"}
			if !reflect.DeepEqual(proof.calls, want[:tc.wantCalls]) {
				t.Fatalf("incorrect requests: %v", proof.calls)
			}
			order := append(append([]completionGCObject{}, p.Sources[144:]...), p.Sources[:144]...)
			for i, got := range proof.seen {
				if got.Key != order[i].Key || got.Identity != order[i].Identity {
					t.Fatalf("changed original ID at %d", i)
				}
			}
			switch {
			case tc.cancelAt != 0:
				if states != nil || !errors.Is(err, context.Canceled) {
					t.Fatalf("canceled proof accepted: states=%d err=%v", len(states), err)
				}
			case tc.failAt != 0:
				if states != nil || !sdk.IsStatus(err, 502) {
					t.Fatalf("partial failure accepted: states=%d err=%v", len(states), err)
				}
			case tc.shortAt != 0:
				if states != nil || !errors.Is(err, chunkfs.ErrCorrupt) {
					t.Fatalf("short proof accepted: states=%d err=%v", len(states), err)
				}
			default:
				if err != nil || len(states) != 172 {
					t.Fatalf("valid proof refused: states=%d err=%v", len(states), err)
				}
				for _, target := range p.Sources {
					got := states[target.Key]
					confirmed := attempts[target.Key] == "confirmed"
					if got.ExpectedAbsent != confirmed || got.CompletionRecorded != confirmed || got.ExpectedInTrash == confirmed {
						t.Fatalf("wrong proof assigned to %s", target.Key)
					}
				}
			}
		})
	}
}
