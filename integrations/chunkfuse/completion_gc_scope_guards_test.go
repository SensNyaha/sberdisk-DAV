//go:build linux

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompletionGCScopedRecoveryRejectsChangedOwnershipAndSeals(t *testing.T) {
	for _, kind := range []string{"job", "queue-identity", "owner-binding", "memory-seal", "disk-seal", "disk-path", "disk-manifest", "orphan-volume", "volume-alias", "disk-alias"} {
		t.Run(kind, func(t *testing.T) {
			f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true})
			cfg := scopedConsumerConfig(t, f)
			w := completionCleanupWorker{cfg: cfg, proof: cleanupBeforeProofFailure{f.proof, f.q.dir}, done: map[string]bool{}}
			if e := w.ready(context.Background(), f.n, f.q); e == nil {
				t.Fatal("expected retained pre-dispatch proof failure")
			}
			tx := singleScopedTx(t, f.q)
			selected := tx.Plan.Files[0]
			switch kind {
			case "job":
				j, e := f.q.readJob(tx.Plan.InfoHash)
				if e != nil {
					t.Fatal(e)
				}
				j.NotBefore = time.Now().Add(time.Hour)
				if e = f.q.save(j.InfoHash+".job", j, false); e != nil {
					t.Fatal(e)
				}
			case "queue-identity":
				if e := f.q.save("identity.json", completionQueueIdentity{1, strings.Repeat("f", 32)}, false); e != nil {
					t.Fatal(e)
				}
			case "memory-seal":
				f.n.mu.Lock()
				delete(f.n.sealed, selected.ID)
				f.n.mu.Unlock()
			case "owner-binding":
				var b completionBinding
				if completionRead(filepath.Join(f.q.dir, "binding.json"), &b) != nil {
					t.Fatal("binding fixture unavailable")
				}
				b.Mountpoint += "-foreign"
				if e := f.q.save("binding.json", b, false); e != nil {
					t.Fatal(e)
				}
			case "disk-seal", "disk-path":
				var disk nsDisk
				if completionRead(f.n.statePath(), &disk) != nil {
					t.Fatal("namespace fixture unavailable")
				}
				if kind == "disk-seal" {
					disk.CompletionSeals = nil
				} else {
					for i, item := range disk.Items {
						if item.ID == selected.ID {
							disk.Items[i].Name = "relocated.bin"
						}
					}
				}
				data, e := json.Marshal(disk)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(f.n.statePath(), data, 0600); e != nil {
					t.Fatal(e)
				}
			case "orphan-volume":
				if e := os.Mkdir(filepath.Join(f.state, "volumes", strings.Repeat("f", 32)), 0700); e != nil {
					t.Fatal(e)
				}
			case "disk-manifest":
				file := filepath.Join(f.n.volumePath(selected.ID), "manifest.json")
				data, e := os.ReadFile(file)
				if e != nil {
					t.Fatal(e)
				}
				var m map[string]json.RawMessage
				if json.Unmarshal(data, &m) != nil {
					t.Fatal("manifest fixture malformed")
				}
				m["Seq"] = json.RawMessage("999999")
				data, e = json.Marshal(m)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(file, data, 0600); e != nil {
					t.Fatal(e)
				}
			case "volume-alias", "disk-alias":
				other, e := f.n.create(nsRoot, "alias.bin", "file")
				if e != nil {
					t.Fatal(e)
				}
				source, e := os.ReadFile(filepath.Join(f.n.volumePath(selected.ID), "manifest.json"))
				if e != nil {
					t.Fatal(e)
				}
				if kind == "volume-alias" {
					f.n.close()
				}
				if e = os.WriteFile(filepath.Join(f.n.volumePath(other.ID), "manifest.json"), source, 0600); e != nil {
					t.Fatal(e)
				}
				if kind == "volume-alias" {
					f.reopen(t, false, true)
				}
			}
			before := f.budget.Stats().ReservedBytes
			check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
			e := executeCompletionGC(context.Background(), f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, check, false, true)
			if e == nil || f.cloud.deletes != 0 || f.budget.Stats().ReservedBytes != before {
				t.Fatal("unproven scope reached cloud payload or mutation", e)
			}
		})
	}
}
