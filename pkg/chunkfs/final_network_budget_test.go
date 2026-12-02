package chunkfs

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func finalNetworkCache(t *testing.T, store Store, budget *NetworkBudget) *ReadCache {
	t.Helper()
	limited, err := NewNetworkStore(store, budget, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := NewReadCache(limited, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return cache
}

func TestStreamingFinalNetworkBudgetOneRequest(t *testing.T) {
	v, store, want := v108VolumeFixture(t)
	t.Cleanup(func() { v.Close() })
	budget, err := NewNetworkBudget(1, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	cache := finalNetworkCache(t, store, budget)
	v.store, v.finalStore = cache, cache
	size, sha := int64(len(want)), digest(want)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	refuse := func(key string) {
		t.Helper()
		before := budget.Stats()
		if err := v.Finalize(ctx, key, size, sha); !errors.Is(err, ErrBudget) {
			t.Fatalf("single-permit streaming final: %v", err)
		}
		if _, exists := v.FinalState(); exists || budget.Stats() != before {
			t.Fatal("refusal used the network or wrote a final intent")
		}
	}
	refuse(fmt.Sprintf("final/%s/stream.bin", v.VolumeID()))
	const key = "files/stream.bin"
	if err := v.BindPublication(ctx, key); err != nil {
		t.Fatal(err)
	}
	refuse(key)
}

func TestStreamingFinalNetworkBudgetSharedByTwoVolumes(t *testing.T) {
	budget, err := NewNetworkBudget(2, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	type fixture struct {
		volume *Volume
		size   int64
		sha    string
		key    string
	}
	fixtures := make([]fixture, 0, 2)
	for _, key := range []string{"files/alpha.bin", "files/beta.bin"} {
		v, store, want := v108VolumeFixture(t)
		t.Cleanup(func() { v.Close() })
		cache := finalNetworkCache(t, store, budget)
		v.store, v.finalStore = cache, cache
		if err := v.BindPublication(ctx, key); err != nil {
			t.Fatal(err)
		}
		fixtures = append(fixtures, fixture{v, int64(len(want)), digest(want), key})
	}
	// Hold the only streaming reservation and cancel a queued final.
	// Its cancellation must leave no intent and release no other owner's slot.
	release, err := budget.reserveStreamingFinal(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wait, cancelWait := context.WithTimeout(ctx, 50*time.Millisecond)
	first := fixtures[0]
	before := budget.Stats()
	err = first.volume.Finalize(wait, first.key, first.size, first.sha)
	cancelWait()
	if !errors.Is(err, context.DeadlineExceeded) || budget.Stats() != before {
		t.Fatalf("queued final did not cancel before using the network: %v", err)
	}
	if _, exists := first.volume.FinalState(); exists || len(budget.streaming) != 1 {
		t.Fatal("queued final wrote an intent or released the active reservation")
	}
	release()

	done := make(chan error, len(fixtures))
	for _, f := range fixtures {
		go func() { done <- f.volume.Finalize(ctx, f.key, f.size, f.sha) }()
	}
	for range fixtures {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	for _, f := range fixtures {
		if final, exists := f.volume.FinalState(); !exists || !final.Verified || final.SHA256 != f.sha {
			t.Errorf("%s final was not verified", f.key)
		}
	}
	if stats := budget.Stats(); stats.Active != 0 || stats.Peak != 2 || len(budget.streaming) != 0 {
		t.Fatalf("network accounting after both uploads: %+v", stats)
	}
}

func TestSpooledFinalNetworkBudgetOneRequest(t *testing.T) {
	v, store, want := v108VolumeFixture(t)
	t.Cleanup(func() { v.Close() })
	budget, err := NewNetworkBudget(1, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	cache := finalNetworkCache(t, store, budget)
	v.store, v.finalStore = cache, cache
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	size := FinalPrefetchBytes + 1
	if err := v.Truncate(ctx, size); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	const key = "files/spooled.bin"
	if err := v.BindPublication(ctx, key); err != nil {
		t.Fatal(err)
	}
	if err := v.Finalize(ctx, key, size, digest(want[:size])); err != nil {
		t.Fatal(err)
	}
	if final, exists := v.FinalState(); !exists || !final.Verified {
		t.Fatal("spooled final was not verified")
	}
}
