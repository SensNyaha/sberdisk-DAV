//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/go-sberdisk/pkg/chunkfs"
)

func TestLargeOwnedCleanupRequiresExplicitFormat(t *testing.T) {
	o := completionCleanupOwnedPolicy{State: "/state", Queue: "/queue", Scope: "/_go_sberdisk_rwtest_large_policy", QueueID: "0123456789abcdef0123456789abcdef", MaxJobs: 1, MaxSourceObjects: 507, MaxSourceBytes: 507 * (2 << 20)}
	for _, tc := range []struct {
		name    string
		version int
		mode    string
		limit   int64
		objects int
		valid   bool
	}{
		{"legacy-cap", 3, "owned-soft-delete-scoped", legacyOwnedCleanupSourceBytes, 507, true},
		{"legacy-large-refused", 3, "owned-soft-delete-scoped", o.MaxSourceBytes, 507, false},
		{"explicit-real-512-sources", 4, "owned-soft-delete-scoped-large", o.MaxSourceBytes, 507, true},
		{"technical-ceiling", 4, "owned-soft-delete-scoped-large", largeOwnedCleanupSourceBytes, chunkfs.MaxCleanupReviewReferences, true},
		{"bytes-over-ceiling", 4, "owned-soft-delete-scoped-large", largeOwnedCleanupSourceBytes + 1, 507, false},
		{"objects-over-ceiling", 4, "owned-soft-delete-scoped-large", o.MaxSourceBytes, chunkfs.MaxCleanupReviewReferences + 1, false},
		{"old-version-new-mode", 3, "owned-soft-delete-scoped-large", o.MaxSourceBytes, 507, false},
		{"new-version-old-mode", 4, "owned-soft-delete-scoped", 4096, 1, false},
		{"zero", 4, "owned-soft-delete-scoped-large", 0, 507, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := o
			copy.MaxSourceBytes, copy.MaxSourceObjects = tc.limit, tc.objects
			p := completionCleanupPolicy{Version: tc.version, Mode: tc.mode, Owned: &copy}
			if p.valid() != tc.valid {
				t.Fatalf("valid=%v, want %v", p.valid(), tc.valid)
			}
		})
	}
	if o.valid() {
		t.Fatal("legacy owned validation expanded")
	}
	if (completionCleanupPolicy{Version: 4, Mode: "owned-soft-delete-scoped-large"}).valid() {
		t.Fatal("nil authority accepted")
	}
	for _, tc := range []struct {
		version int
		mode    string
		valid   bool
	}{
		{1, "owned-scoped-purge", false}, {2, "owned-scoped-purge-large", true},
		{1, "owned-scoped-purge-large", false}, {2, "owned-scoped-purge", false},
	} {
		p := completionOwnerPurgePolicy{Version: tc.version, Mode: tc.mode, GCPolicySHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Owned: o}
		if p.valid() != tc.valid {
			t.Fatalf("purge version %d mode %s accepted incorrectly", tc.version, tc.mode)
		}
		p.GCPolicySHA256 = ""
		if p.valid() {
			t.Fatal("purge accepted without GC binding")
		}
	}
}

func TestLargeOwnedCleanupPassRemainsBounded(t *testing.T) {
	for _, tc := range []struct {
		name     string
		duration time.Duration
		want     time.Duration
	}{
		{"legacy-gc", (completionCleanupPolicy{}).attemptTimeout(), 10 * time.Minute},
		{"legacy-purge", (completionOwnerPurgePolicy{}).attemptTimeout(), 10 * time.Minute},
		{"large-gc", (completionCleanupPolicy{Version: 4, Mode: "owned-soft-delete-scoped-large", Owned: &completionCleanupOwnedPolicy{}}).attemptTimeout(), 2 * time.Hour},
		{"large-purge", (completionOwnerPurgePolicy{Version: 2, Mode: "owned-scoped-purge-large"}).attemptTimeout(), 2 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.duration != tc.want {
				t.Fatalf("timeout %v, want %v", tc.duration, tc.want)
			}
			parent, cancelParent := context.WithCancel(context.Background())
			child, cancelChild := context.WithTimeout(parent, tc.duration)
			defer cancelChild()
			cancelParent()
			if child.Err() != context.Canceled {
				t.Fatal("parent cancellation lost")
			}
		})
	}
}

func TestLargeOwnedCleanupAutomaticLifecycleAndRestart(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	gc := ownedConsumerConfig(t, f)
	gc.Policy.Version, gc.Policy.Mode = 4, "owned-soft-delete-scoped-large"
	gc.Policy.Owned.MaxSourceBytes = 507 * (2 << 20)
	gc = rehashOwnedConfig(t, gc)
	wgc := &completionCleanupWorker{cfg: gc, proof: f.proof, done: map[string]bool{}}
	if e := wgc.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	if f.cloud.deletes != 5 || wgc.completed.Load() != 2 {
		t.Fatal("large policy did not clean exact owned sources")
	}
	p := completionOwnerPurgePolicy{Version: 2, Mode: "owned-scoped-purge-large", GCPolicySHA256: gc.SHA256, Owned: *gc.Policy.Owned}
	b, e := ownerPurgePolicyBytes(p)
	if e != nil || !p.valid() {
		t.Fatal("invalid large purge policy", e)
	}
	h := sha256.Sum256(b)
	cfg := completionOwnerPurgeConfig{Policy: p, SHA256: hex.EncodeToString(h[:]), Journal: f.journal}
	w := &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e = w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	if f.posts.Load() != 5 || f.cloud.purges != 5 || w.completed.Load() != 2 || f.q.gcFence(context.Background()) != nil {
		t.Fatal("large policy escaped owned admission")
	}
	gcPath, purgePath := filepath.Join(f.q.dir, ownedCleanupLedgerName), filepath.Join(f.q.dir, ownerPurgeLedgerName)
	gcBefore, _ := os.ReadFile(gcPath)
	purgeBefore, _ := os.ReadFile(purgePath)
	f.reopen(t, false, true)
	wgc = &completionCleanupWorker{cfg: gc, proof: f.proof, done: map[string]bool{}}
	if e = wgc.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	w = &completionOwnerPurgeWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e = w.ready(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	gcAfter, _ := os.ReadFile(gcPath)
	purgeAfter, _ := os.ReadFile(purgePath)
	if !bytes.Equal(gcBefore, gcAfter) || !bytes.Equal(purgeBefore, purgeAfter) || f.posts.Load() != 5 || f.cloud.deletes != 5 {
		t.Fatal("nil-writer restart replayed or reset authority")
	}
	f.verifyFinals(t)
	if _, ok := f.cloud.trash[900001]; !ok {
		t.Fatal("foreign trash removed")
	}
}

func TestLargeOwnedCleanupCannotAdoptLegacyLedger(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	cfg := ownedConsumerConfig(t, f)
	w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.prepareOwned(context.Background(), f.n, f.q); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(f.q.dir, ownedCleanupLedgerName)
	before, _ := os.ReadFile(p)
	cfg.Policy.Version, cfg.Policy.Mode = 4, "owned-soft-delete-scoped-large"
	cfg.Policy.Owned.MaxSourceBytes = 507 * (2 << 20)
	cfg = rehashOwnedConfig(t, cfg)
	w = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e := w.prepareOwned(context.Background(), f.n, f.q); e == nil {
		t.Fatal("legacy ledger silently adopted")
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) || f.cloud.deletes != 0 || f.posts.Load() != 0 {
		t.Fatal("legacy authority changed")
	}
}
