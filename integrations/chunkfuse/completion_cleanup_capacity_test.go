//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletionCleanupRetiredCapacityWarningOnceWithoutMutation(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
	ctx := context.Background()
	const name = "private-retired-capacity.bin"
	entry, e := f.n.create(nsRoot, name, "file")
	if e != nil {
		t.Fatal(e)
	}
	for _, value := range []byte{113, 197} {
		if _, e = f.n.WriteAt(ctx, entry.ID, bytes.Repeat([]byte{value}, 4096), 0); e != nil {
			t.Fatal(e)
		}
		if e = f.n.Sync(ctx, entry.ID); e != nil {
			t.Fatal(e)
		}
	}
	data := bytes.Repeat([]byte{197}, 4096)
	raw := completionMetainfo([]string{name}, [][]byte{data}, false)
	meta, e := parseCompletionTorrent(raw)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.q.register(ctx, raw); e != nil {
		t.Fatal(e)
	}
	if e = f.q.enqueue(ctx, meta.InfoHash, "", false); e != nil {
		t.Fatal(e)
	}
	if e = f.q.process(ctx, f.n, meta.InfoHash); e != nil {
		t.Fatal(e)
	}
	f.data[name] = data
	v, _, e := f.n.completionVolume(name)
	if e != nil {
		t.Fatal(e)
	}
	review, e := v.InspectReferences()
	if e != nil || len(review.References) != 2 {
		t.Fatal("retired fixture must retain two versions", e)
	}
	manifest := mustReadOwned(t, filepath.Join(f.n.volumePath(entry.ID), "manifest.json"))
	cfg := ownedConsumerConfig(t, f)
	cfg.Policy.Owned.MaxJobs = 3
	cfg.Policy.Owned.MaxSourceObjects = 6 // five old + two selected: reject seven
	cfg.Policy.Owned.MaxSourceBytes = 7 * 4096
	cfg = rehashOwnedConfig(t, cfg)
	w := &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	if e = w.ready(ctx, f.n, f.q); e != nil || w.stopped.Load() {
		t.Fatal("capacity must remain a safe deferral", e)
	}
	before := f.budget.Stats()
	for i := 0; i < 3; i++ {
		if e = w.ready(ctx, f.n, f.q); e != nil || w.stopped.Load() {
			t.Fatal("repeated capacity deferral", e)
		}
	}
	if f.budget.Stats() != before || f.cloud.deletes != 5 || f.cloud.purges != 0 || len(ownedLedger(t, f.q).Admissions) != 2 {
		t.Fatal("limit retry used traffic or admitted/deleted selected sources")
	}
	text := output.String()
	if strings.Count(text, "CHUNKFS_COMPLETION_CLEANUP_LIMIT_REACHED") != 1 || !strings.Contains(text, "required_jobs=3 max_jobs=3 required_source_objects=7 max_source_objects=6 required_source_bytes=28672 max_source_bytes=28672") {
		t.Fatal("missing/busy-loop capacity diagnostic")
	}
	for _, private := range []string{name, meta.InfoHash, f.state, f.root, cfg.SHA256} {
		if strings.Contains(text, private) {
			t.Fatal("capacity warning exposed private identifier")
		}
	}
	if !bytes.Equal(manifest, mustReadOwned(t, filepath.Join(f.n.volumePath(entry.ID), "manifest.json"))) {
		t.Fatal("capacity deferral changed current/retired manifest")
	}
	txs, e := f.q.gcReceiptsLocked()
	if e != nil {
		t.Fatal(e)
	}
	for _, tx := range txs {
		if tx.Plan.InfoHash == meta.InfoHash {
			t.Fatal("capacity deferral created selected tx")
		}
	}
	f.verifyFinals(t)
	// A fresh owner may emit its one warning again, without resetting limits.
	output.Reset()
	w = &completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
	if e = w.ready(ctx, f.n, f.q); e != nil || strings.Count(output.String(), "CHUNKFS_COMPLETION_CLEANUP_LIMIT_REACHED") != 1 || f.cloud.deletes != 5 {
		t.Fatal("fresh owner hid limit or replayed a deletion", e)
	}
}

func TestCompletionCleanupCapacityErrorPreservesAllLimitDimensions(t *testing.T) {
	for _, dimension := range []string{"jobs", "objects", "bytes"} {
		t.Run(dimension, func(t *testing.T) {
			o := &completionCleanupOwnedPolicy{MaxJobs: 2, MaxSourceObjects: 4, MaxSourceBytes: 8192}
			switch dimension {
			case "jobs":
				o.MaxJobs = 1
			case "objects":
				o.MaxSourceObjects = 3
			case "bytes":
				o.MaxSourceBytes = 8191
			}
			l := ownedCleanupLedger{Policy: completionCleanupPolicy{Owned: o}, Admissions: []ownedCleanupAdmission{{Plan: completionGCPlan{InfoHash: "old-private", SourceObjects: 2, SourceBytes: 4096}}}}
			e := l.capacity(completionGCPlan{InfoHash: "new-private", SourceObjects: 2, SourceBytes: 4096})
			var limit *cleanupOwnedCapacityError
			if !errors.Is(e, errCleanupOwnedLimit) || !errors.As(e, &limit) || limit.jobs != 2 || limit.objects != 4 || limit.bytes != 8192 || strings.Contains(e.Error(), "private") {
				t.Fatal("capacity counts/cause/privacy changed", e)
			}
		})
	}
}
