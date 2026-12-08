//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func TestCompletionSealExclusionRequiresCleanSource(t *testing.T) {
	n, _, m, data := completionFixture(t, false)
	v, id, err := n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if v.StageBytes() == 0 {
		t.Fatal("dirty source fixture required")
	}
	h := sha256.Sum256(data[0])
	seal := completionEntry{File: m.Files[0].File, ID: id, Size: int64(len(data[0])), SHA256: hex.EncodeToString(h[:])}
	before, err := os.ReadFile(n.statePath())
	if err != nil {
		t.Fatal(err)
	}
	if err = n.addCompletionSeals([]completionEntry{seal}); !errors.Is(err, errNSInvalid) {
		t.Fatal("dirty source admitted to zero-stage seal set", err)
	}
	after, err := os.ReadFile(n.statePath())
	if err != nil || !bytes.Equal(before, after) || n.sealed[id] {
		t.Fatal("invalid seal changed durable state")
	}
	// Corrupt only this disposable local metadata to test cold fail-closed
	// admission BEFORE the stage-budget scan can omit a sealed volume.
	n.mu.Lock()
	n.completionSeals[id] = namespaceCompletionSeal{id, seal.SHA256, seal.Size}
	n.sealed[id] = true
	err = n.save(n.nodes, n.tomb)
	n.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	state, cloud := n.dir, n.scope
	n.close()
	if reopened, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0); err == nil {
		reopened.close()
		t.Fatal("dirty sealed state bypassed cold stage accounting")
	}
}

func completedBindingFixture(t *testing.T) (*completionQueue, completionTorrent, string, string) {
	t.Helper()
	n, q, m, _ := completionFixture(t, false)
	if err := q.process(context.Background(), n, m.InfoHash); err != nil {
		t.Fatal(err)
	}
	if err := q.archive(context.Background(), m.InfoHash); err != nil {
		t.Fatal(err)
	}
	state, cloud := n.dir, n.scope
	n.close()
	return q, m, state, cloud
}

func TestCompletionBindingOmissionBlocksNamespaceAndMount(t *testing.T) {
	q, m, state, cloud := completedBindingFixture(t)
	ctx := context.Background()
	store := chunkfs.OfflineStore{Root: cloud}
	before, err := os.ReadFile(filepath.Join(state, "tree.json"))
	if err != nil {
		t.Fatal(err)
	}
	n, err := openNamespaceWithConfig(state, store, 4096, 8192, 16384, 0)
	if err != nil {
		t.Fatal(err)
	}
	v, id, err := n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.completionSeals) != 1 || !n.sealed[id] || n.completionReady {
		t.Fatal("durable seals or closed admission lost")
	}
	checks := []error{}
	_, err = n.create(nsRoot, "bypass.bin", "file")
	checks = append(checks, err)
	_, err = n.WriteAt(ctx, id, []byte{1}, 0)
	checks = append(checks, err, n.Truncate(ctx, id, 0), n.Sync(ctx, id), n.rename(nsRoot, m.Files[0].File, nsRoot, "renamed.bin", false), n.unlink(nsRoot, m.Files[0].File, false))
	j, err := q.readJob(m.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	checks = append(checks, finalizeBatch(ctx, n, []finalBatchEntry{{m.Files[0].File, v.Size(), j.Entries[0].SHA256}}))
	for _, err := range checks {
		if !errors.Is(err, errNSCompletionRequired) {
			t.Fatal("bound state admitted unprepared mutation", err)
		}
	}
	n.close()
	mnt := filepath.Join(filepath.Dir(state), "mnt")
	for _, ro := range []bool{false, true} {
		if err = runMultiMountWithCompletion(mnt, state, store, 4096, 8192, 16384, 0, ro, ""); !errors.Is(err, errNSCompletionRequired) {
			t.Fatal("queue omission exposed mount", ro, err)
		}
	}
	if err = runStoreAction("finalize", state, store, m.Files[0].File, j.Entries[0].SHA256, v.Size(), 4096, 8192, 16384, 0, true, false); !errors.Is(err, errNSCompletionRequired) {
		t.Fatal("manual finalizer bypassed queue", err)
	}
	after, err := os.ReadFile(filepath.Join(state, "tree.json"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("denied operations changed namespace")
	}
}

func TestCompletionBindingRejectsMissingChangedIdentityAndLostHistory(t *testing.T) {
	for _, kind := range []string{"missing-id", "empty-id", "changed-id", "lost-history", "other-queue"} {
		t.Run(kind, func(t *testing.T) {
			q, m, state, cloud := completedBindingFixture(t)
			before, err := os.ReadFile(filepath.Join(state, "tree.json"))
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "missing-id":
				err = os.Remove(filepath.Join(q.dir, "identity.json"))
			case "empty-id", "changed-id":
				id := ""
				if kind == "changed-id" {
					id = strings.Repeat("a", 32)
				}
				err = q.save("identity.json", completionQueueIdentity{1, id}, false)
			case "lost-history":
				err = os.Remove(filepath.Join(q.dir, "history", m.InfoHash+".job"))
			case "other-queue":
				dir := filepath.Join(filepath.Dir(state), "other-queue")
				err = os.Mkdir(dir, 0700)
				if err == nil {
					q, err = openCompletionQueue(dir)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			n, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer n.close()
			if err = q.prepare(context.Background(), n, filepath.Join(filepath.Dir(state), "mnt")); !errors.Is(err, errNSCompletionRequired) {
				t.Fatal("queue replacement/loss admitted", kind, err)
			}
			if err = n.completionGuard(); !errors.Is(err, errNSCompletionRequired) {
				t.Fatal("failed attestation opened admission")
			}
			after, err := os.ReadFile(filepath.Join(state, "tree.json"))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("failed attestation rewrote namespace")
			}
		})
	}
}

func TestCompletionBindingMigrationAndSealPersistence(t *testing.T) {
	q, m, state, cloud := completedBindingFixture(t)
	var disk nsDisk
	data, err := os.ReadFile(filepath.Join(state, "tree.json"))
	if err != nil || json.Unmarshal(data, &disk) != nil {
		t.Fatal("namespace unavailable")
	}
	if disk.Version != 2 || disk.CompletionQueue != q.dir || len(disk.CompletionQueueID) != 32 || len(disk.CompletionSeals) != 1 {
		t.Fatal("guard was not durably persisted")
	}
	// Simulate a legacy pre-guard namespace while retaining its full queue proof.
	disk.Version, disk.CompletionQueue, disk.CompletionQueueID, disk.CompletionSeals = 1, "", "", nil
	data, err = json.Marshal(disk)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(state, "tree.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	n, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if err = q.prepare(context.Background(), n, filepath.Join(filepath.Dir(state), "mnt")); err != nil {
		t.Fatal(err)
	}
	_, id, err := n.completionVolume(m.Files[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = n.WriteAt(context.Background(), id, []byte{2}, 0); !errors.Is(err, errNSSealed) {
		t.Fatal("migration lost archived seal")
	}
	data, err = os.ReadFile(filepath.Join(state, "tree.json"))
	if err != nil || json.Unmarshal(data, &disk) != nil || disk.Version != 2 || len(disk.CompletionSeals) != 1 {
		t.Fatal("migration not durable")
	}
}

func TestCompletionBindingRejectsMalformedNamespaceGuard(t *testing.T) {
	for _, kind := range []string{"downgraded", "missing-id", "bad-seal", "duplicate-seal"} {
		t.Run(kind, func(t *testing.T) {
			_, _, state, cloud := completedBindingFixture(t)
			var d nsDisk
			data, err := os.ReadFile(filepath.Join(state, "tree.json"))
			if err != nil || json.Unmarshal(data, &d) != nil {
				t.Fatal("guard unavailable")
			}
			switch kind {
			case "downgraded":
				d.Version = 1
			case "missing-id":
				d.CompletionQueueID = ""
			case "bad-seal":
				d.CompletionSeals[0].SHA256 = "bad"
			case "duplicate-seal":
				d.CompletionSeals = append(d.CompletionSeals, d.CompletionSeals[0])
			}
			data, err = json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(state, "tree.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			if n, err := openNamespaceWithConfig(state, chunkfs.OfflineStore{Root: cloud}, 4096, 8192, 16384, 0); err == nil {
				n.close()
				t.Fatal("malformed guard accepted")
			}
		})
	}
}
