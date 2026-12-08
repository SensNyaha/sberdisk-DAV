//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func ordinaryMetainfo(names []string, data [][]byte) []byte {
	str := func(p []byte) string { return fmt.Sprintf("%d:", len(p)) + string(p) }
	layout := "5:filesl"
	for i, name := range names {
		layout += fmt.Sprintf("d6:lengthi%de4:pathl", len(data[i]))
		for _, part := range strings.Split(name, "/") {
			layout += str([]byte(part))
		}
		layout += "ee"
	}
	layout += "e4:name7:Release"
	all := bytes.Join(data, nil)
	var hashes []byte
	for at := 0; at < len(all); at += 16384 {
		h := sha1.Sum(all[at:min(at+16384, len(all))])
		hashes = append(hashes, h[:]...)
	}
	return []byte("d4:infod" + layout + "12:piece lengthi16384e6:pieces" + str(hashes) + "ee")
}

func ordinaryCompletionFixture(t *testing.T) (*namespace, *completionQueue, completionTorrent, [][]byte, chunkfs.OfflineStore) {
	t.Helper()
	base := t.TempDir()
	queue := filepath.Join(base, "queue")
	if err := os.Mkdir(queue, 0700); err != nil {
		t.Fatal(err)
	}
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}
	n, err := openNamespaceWithLayout(filepath.Join(base, "state"), store, 4096, 8192, 32768, 0, namespaceMount, queue)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.close)
	q, err := openCompletionQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.prepare(context.Background(), n, filepath.Join(base, "mnt")); err != nil {
		t.Fatal("initial ordinary queue attach", err)
	}
	names := []string{"alpha/same.bin", "beta/same.bin", "empty.bin"}
	data := [][]byte{bytes.Repeat([]byte{37}, 4103), bytes.Repeat([]byte{41}, 8077), {}}
	for i, name := range names {
		parent := nsRoot
		parts := strings.Split("Release/"+name, "/")
		for _, part := range parts[:len(parts)-1] {
			entry, ok := n.child(parent, part)
			if !ok {
				entry, err = n.create(parent, part, "dir")
				if err != nil {
					t.Fatal(err)
				}
			}
			parent = entry.ID
		}
		entry, err := n.create(parent, parts[len(parts)-1], "file")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = n.WriteAt(context.Background(), entry.ID, data[i], 0); err != nil {
			t.Fatal(err)
		}
	}
	raw := ordinaryMetainfo(names, data)
	meta, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.register(context.Background(), raw); err != nil {
		t.Fatal("ordinary register", err)
	}
	if err = q.enqueue(context.Background(), meta.InfoHash, "", false); err != nil {
		t.Fatal("ordinary enqueue", err)
	}
	return n, q, meta, data, store
}

func TestOrdinarySealedFinalRecoveryThroughCLI(t *testing.T) {
	n, q, meta, data, store := ordinaryCompletionFixture(t)
	ctx := t.Context()
	if err := q.process(ctx, n, meta.InfoHash); err != nil {
		t.Fatal(err)
	}
	job, err := q.readJob(meta.InfoHash)
	if err != nil || job.State != "complete" || len(job.Entries) < 2 {
		t.Fatal("ordinary queue did not retain its original seal", err)
	}
	job.State = "blocked"
	if err := q.locked(ctx, func() error { return q.save(job.InfoHash+".job", job, false) }); err != nil {
		t.Fatal(err)
	}
	file := job.Entries[0]
	manifestPath := filepath.Join(n.dir, "volumes", file.ID, "manifest.json")
	beforeManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]json.RawMessage
	var final chunkfs.FinalRecord
	if err := json.Unmarshal(beforeManifest, &manifest); err != nil || json.Unmarshal(manifest["Final"], &final) != nil || !final.Verified {
		t.Fatal("original verified final is unavailable")
	}
	n.close()
	jobPath := filepath.Join(q.dir, job.InfoHash+".job")
	beforeJob, err := os.ReadFile(jobPath)
	if err != nil {
		t.Fatal(err)
	}
	writeIntent := func(sum string) {
		t.Helper()
		final.Verified = false
		final.SHA256 = sum
		manifest["Final"], err = json.Marshal(final)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(manifest)
		if err != nil || os.WriteFile(manifestPath, raw, 0600) != nil {
			t.Fatal("write exact offline retained-intent fixture", err)
		}
	}
	cli := currentCompletionCLI(t, false)
	args := []string{"-action=recover-final", "-multi", "-backend=offline", "-state=" + n.dir, "-completion-queue=" + q.dir,
		"-mountpoint=" + filepath.Join(filepath.Dir(n.dir), "mnt"), "-offline-cloud=" + store.Root, "-file=" + file.File,
		"-block-bytes=4096", "-stage-max-bytes=8192", "-total-stage-max-bytes=32768"}
	writeIntent(strings.Repeat("a", 64))
	if err := exec.CommandContext(ctx, cli, args...).Run(); err == nil {
		t.Fatal("the recovery command accepted an intent outside the queue seal")
	}
	writeIntent(file.SHA256)
	if err := exec.CommandContext(ctx, cli, append(args, "-approve-live-writes")...).Run(); err == nil {
		t.Fatal("the writer-free role accepted mutation approvals")
	}
	out, err := exec.CommandContext(ctx, cli, args...).CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("CHUNKFS_SEALED_FINAL_GET_ONLY_RECOVERY_PASS")) {
		t.Fatalf("sealed GET-only recovery failed: %v %s", err, out)
	}
	afterManifest, err := os.ReadFile(manifestPath)
	if err != nil || !bytes.Equal(beforeManifest, afterManifest) {
		t.Fatal("recovery did not restore the original verified final manifest", err)
	}
	afterJob, err := os.ReadFile(jobPath)
	if err != nil || !bytes.Equal(beforeJob, afterJob) {
		t.Fatal("GET-only recovery rewrote the blocked job", err)
	}
	published, err := os.ReadFile(filepath.Join(store.Root, "files", filepath.FromSlash(file.File)))
	if err != nil || !bytes.Equal(published, data[0]) {
		t.Fatal("GET-only recovery changed the published bytes", err)
	}
}

func TestOrdinaryNamespaceCompletionGCKeepsOriginalPathsCold(t *testing.T) {
	n, q, meta, data, store := ordinaryCompletionFixture(t)
	ctx := context.Background()
	if err := q.process(ctx, n, meta.InfoHash); err != nil {
		t.Fatal("ordinary automatic completion", err)
	}
	for i, file := range meta.Files {
		v, _, err := n.completionVolume(file.File)
		if err != nil {
			t.Fatal(err)
		}
		if v.PublicationKey() != "files/"+file.File {
			t.Fatal("original nested path lost")
		}
		got, err := os.ReadFile(filepath.Join(store.Root, "files", filepath.FromSlash(file.File)))
		if err != nil || !bytes.Equal(got, data[i]) {
			t.Fatal("ordinary bytes", err)
		}
	}
	plan, err := planCompletionGC(ctx, n, q, meta.InfoHash, store, noGCQuarantine)
	if err != nil || plan.PublicationProtocol != 1 || !validPublicationPlan(plan) {
		t.Fatal("ordinary final/source plan", err)
	}
	sha, err := gcPlanSHA(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err = executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, false); err != nil {
		t.Fatal("ordinary reviewed GC", err)
	}
	n.close()
	n, err = openNamespaceWithConfig(n.dir, store, 4096, 8192, 32768, 0)
	if err != nil {
		t.Fatal("cold ordinary namespace", err)
	}
	defer n.close()
	if err = q.prepare(ctx, n, filepath.Join(filepath.Dir(n.dir), "mnt")); err != nil {
		t.Fatal(err)
	}
	for i, file := range meta.Files {
		v, _, err := n.completionVolume(file.File)
		if err != nil {
			t.Fatal(err)
		}
		refs, err := v.InspectReferences()
		if err != nil || len(refs.References) != 0 || refs.Final == nil || !refs.Final.GCDone {
			t.Fatal("sources remain", err)
		}
		if len(data[i]) == 0 {
			continue
		}
		got := make([]byte, len(data[i]))
		nr, err := v.ReadAt(ctx, got, 0)
		if err != nil || nr != len(got) || !bytes.Equal(got, data[i]) {
			t.Fatal("cold final-only bytes", err)
		}
	}
}

func TestOrdinaryNamespaceWholeListForeignCollisionHasNoFinalIntent(t *testing.T) {
	n, q, meta, _, store := ordinaryCompletionFixture(t)
	ctx := context.Background()
	foreign := filepath.Join(store.Root, "files", filepath.FromSlash(meta.Files[1].File))
	if err := os.MkdirAll(filepath.Dir(foreign), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(foreign, []byte("foreign retained"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := q.process(ctx, n, meta.InfoHash); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("whole-list collision ignored", err)
	}
	for _, file := range meta.Files {
		v, _, err := n.completionVolume(file.File)
		if err != nil {
			t.Fatal(err)
		}
		if _, exists := v.FinalState(); exists {
			t.Fatal("collision created a final intent")
		}
	}
	if _, err := os.Stat(filepath.Join(store.Root, "files", filepath.FromSlash(meta.Files[0].File))); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("first final uploaded before second target preflight")
	}
	if got, err := os.ReadFile(foreign); err != nil || string(got) != "foreign retained" {
		t.Fatal("foreign file changed", err)
	}
}

func TestOrdinaryNamespaceProducerRefusesLostLayoutBinding(t *testing.T) {
	for _, kind := range []string{"lost-capability", "wrong-prefix", "lost-identity"} {
		t.Run(kind, func(t *testing.T) {
			n, q, _, _, _ := ordinaryCompletionFixture(t)
			var b completionBinding
			if err := completionRead(filepath.Join(q.dir, "binding.json"), &b); err != nil {
				t.Fatal(err)
			}
			if kind == "lost-identity" {
				if err := os.Remove(filepath.Join(q.dir, "identity.json")); err != nil {
					t.Fatal(err)
				}
			} else {
				if kind == "lost-capability" {
					b.PublicationProtocol, b.PublicationPrefix = 0, ""
				} else {
					b.PublicationPrefix = "other"
				}
				if err := q.save("binding.json", b, false); err != nil {
					t.Fatal(err)
				}
			}
			raw := completionMetainfo([]string{"new.bin"}, [][]byte{{1}}, false)
			if err := q.register(context.Background(), raw); err == nil {
				t.Fatal("producer ignored lost original layout proof")
			}
			n.close()
		})
	}
}

func TestOrdinaryNamespaceOldProducerAndOwnerRefuseWithoutMutation(t *testing.T) {
	cli := os.Getenv("SBERDISK_PRE_PUBLICATION_CLI")
	if cli == "" {
		t.Skip("explicit prior production CLI")
	}
	n, q, _, _, _ := ordinaryCompletionFixture(t)
	raw := completionMetainfo([]string{"new.bin"}, [][]byte{{3}}, false)
	torrent := filepath.Join(t.TempDir(), "new.torrent")
	if err := os.WriteFile(torrent, raw, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := gcEvidenceDigest(filepath.Dir(n.dir))
	if err != nil {
		// This fixture has no SDK journal; create the empty observation folder.
		if err = os.Mkdir(filepath.Join(filepath.Dir(n.dir), "journal"), 0700); err != nil {
			t.Fatal(err)
		}
		before, err = gcEvidenceDigest(filepath.Dir(n.dir))
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, legacyQueue, _, _ := completionFixture(t, false)
	if out, err := exec.CommandContext(ctx, cli, "-action=register-completion", "-completion-queue="+legacyQueue.dir, "-completion-torrent="+torrent).CombinedOutput(); err != nil {
		t.Fatal("old producer positive control", err, string(out))
	}
	registered, err := parseCompletionTorrent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if job, err := legacyQueue.readJob(registered.InfoHash); err != nil || job.State != "registered" {
		t.Fatal("old producer control did not register", err)
	}
	out, err := exec.CommandContext(ctx, cli, "-action=register-completion", "-completion-queue="+q.dir, "-completion-torrent="+torrent).CombinedOutput()
	if ctx.Err() != nil || err == nil || !bytes.Contains(out, []byte("local completion action failed; queue retained")) {
		t.Fatal("old producer accepted new binding", err, string(out))
	}
	n.close()
	out, err = exec.CommandContext(ctx, cli, "-multi", "-backend=offline", "-state="+n.dir, "-offline-cloud="+n.scope, "-block-bytes=4096", "-stage-max-bytes=8192", "-total-stage-max-bytes=32768", "-action=recover-final", "-file=Release/alpha/same.bin").CombinedOutput()
	if ctx.Err() != nil || err == nil || !bytes.Contains(out, []byte("invalid namespace")) {
		t.Fatal("old owner accepted namespace3", err, string(out))
	}
	after, err := gcEvidenceDigest(filepath.Dir(n.dir))
	if err != nil || after != before {
		t.Fatal("old binary mutated evidence", err)
	}
}

func TestOrdinaryNamespaceFormatAndDefaultSelection(t *testing.T) {
	n, q, _, _, store := ordinaryCompletionFixture(t)
	n.close()
	var original nsDisk
	if err := completionRead(n.statePath(), &original); err != nil {
		t.Fatal(err)
	}
	if yes, err := selectNamespacePublication(n.dir, q.dir, true, false); err != nil || !yes {
		t.Fatal("ordinary selection", err)
	}
	if _, err := selectNamespacePublication(n.dir, "", true, false); err == nil {
		t.Fatal("omitted queue accepted")
	}
	if _, err := selectNamespacePublication(n.dir, q.dir, true, true); err == nil {
		t.Fatal("legacy flag downgraded ordinary namespace")
	}
	for _, kind := range []string{"missing-prefix", "downgraded-version", "lost-id"} {
		d := original
		switch kind {
		case "missing-prefix":
			d.PublicationPrefix = ""
		case "downgraded-version":
			d.Version = 2
		case "lost-id":
			d.CompletionQueueID = ""
		}
		body, _ := json.Marshal(d)
		if err := os.WriteFile(n.statePath(), body, 0600); err != nil {
			t.Fatal(err)
		}
		if owner, err := openNamespaceWithConfig(n.dir, store, 4096, 8192, 32768, 0); err == nil {
			owner.close()
			t.Fatal("mixed/lost namespace format accepted", kind)
		}
	}
	body, _ := json.Marshal(original)
	if err := os.WriteFile(n.statePath(), body, 0600); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	dir := filepath.Join(base, "queue")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if yes, err := selectNamespacePublication(filepath.Join(base, "fresh"), dir, true, false); err != nil || !yes {
		t.Fatal("new ordinary default", err)
	}
	if yes, err := selectNamespacePublication(filepath.Join(base, "fresh"), "", true, true); err != nil || yes {
		t.Fatal("explicit experimental legacy new layout", err)
	}
}

func TestOrdinaryNamespaceSDKOwnedGCPurgeColdAndRepeat(t *testing.T) {
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true, publication: true})
	ctx := context.Background()
	gc := ownedConsumerConfig(t, f)
	w := &completionCleanupWorker{cfg: gc, proof: f.proof, done: map[string]bool{}}
	if err := w.ready(ctx, f.n, f.q); err != nil {
		t.Fatal("ordinary owned GC", err)
	}
	if f.cloud.deletes != 5 || w.completed.Load() != 2 {
		t.Fatal("ordinary source retire counts")
	}
	for _, admission := range ownedLedger(t, f.q).Admissions {
		if admission.Plan.PublicationProtocol != 1 || !validPublicationPlan(admission.Plan) {
			t.Fatal("owned ledger lost ordinary provenance")
		}
	}
	pg := ownerPurgeConfig(t, f, gc)
	pw := &completionOwnerPurgeWorker{cfg: pg, proof: f.proof, done: map[string]bool{}}
	if err := pw.ready(ctx, f.n, f.q); err != nil {
		t.Fatal("ordinary owned purge", err)
	}
	if f.cloud.purges != 5 || pw.completed.Load() != 2 {
		t.Fatal("ordinary source purge counts")
	}
	f.reopen(t, false, true)
	f.verifyFinals(t)
	w = &completionCleanupWorker{cfg: gc, proof: f.proof, done: map[string]bool{}}
	pw = &completionOwnerPurgeWorker{cfg: pg, proof: f.proof, done: map[string]bool{}}
	before, err := gcEvidenceDigest(filepath.Dir(f.state))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.ready(ctx, f.n, f.q); err != nil {
		t.Fatal("completed nil-writer ordinary GC", err)
	}
	if err = pw.ready(ctx, f.n, f.q); err != nil {
		t.Fatal("completed nil-writer ordinary purge", err)
	}
	after, err := gcEvidenceDigest(filepath.Dir(f.state))
	if err != nil || after != before || f.cloud.deletes != 5 || f.cloud.purges != 5 {
		t.Fatal("completed replay changed evidence/effects", err)
	}
}

func TestOrdinaryNamespaceGCRefusesDowngradedOrForeignOwner(t *testing.T) {
	for _, kind := range []string{"lost-layout", "foreign-owner", "changed-route"} {
		t.Run(kind, func(t *testing.T) {
			n, q, meta, _, store := ordinaryCompletionFixture(t)
			ctx := context.Background()
			if err := q.process(ctx, n, meta.InfoHash); err != nil {
				t.Fatal(err)
			}
			plan, err := planCompletionGC(ctx, n, q, meta.InfoHash, store, noGCQuarantine)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "lost-layout":
				plan.PublicationProtocol, plan.PublicationPrefix = 0, ""
				for i := range plan.Files {
					plan.Files[i].PublicationOwnerSHA256 = ""
				}
			case "foreign-owner":
				plan.Files[0].PublicationOwnerSHA256 = strings.Repeat("b", 64)
			case "changed-route":
				plan.Files[0].Final.Key = "files/foreign.bin"
			}
			sha, err := gcPlanSHA(plan)
			if err != nil {
				t.Fatal(err)
			}
			before := map[string]string{}
			for _, file := range plan.Files {
				v := n.volume(file.ID)
				h, e := v.PersistedManifestSHA256()
				if e != nil {
					t.Fatal(e)
				}
				before[file.ID] = h
			}
			if err = executeCompletionGC(ctx, n, q, plan, sha, "", store, noGCQuarantine, false, false); err == nil {
				t.Fatal("ordinary GC adopted altered owner/layout")
			}
			if _, err = os.Stat(filepath.Join(q.dir, gcTxName(sha))); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("altered proof created delete transaction", err)
			}
			for id, h := range before {
				current, e := n.volume(id).PersistedManifestSHA256()
				if e != nil || current != h {
					t.Fatal("refused GC changed manifest/source authority", e)
				}
			}
		})
	}
}
