//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

func TestRetainedRetiredSourceOwnerCleanupAfterCapacityRotation(t *testing.T) {
	if _, e := os.Stat("/dev/fuse"); e != nil {
		t.Skip("kernel FUSE unavailable")
	}
	f, old := rotationFixture(t)
	h, _ := rotationPlanSHA(old)
	if e := applyLifecycleRotation(context.Background(), old, h, true, true, false, nil); e != nil {
		t.Fatal(e)
	}
	f.reopenLimit(t, true, false, 6_000_000)
	ctx := context.Background()
	const name = "retained-retired.bin"
	entry, e := f.n.create(nsRoot, name, "file")
	if e != nil {
		t.Fatal(e)
	}
	for _, value := range []byte{101, 203} {
		if _, e = f.n.WriteAt(ctx, entry.ID, bytes.Repeat([]byte{value}, 4096), 0); e != nil {
			t.Fatal(e)
		}
		if e = f.n.Sync(ctx, entry.ID); e != nil {
			t.Fatal(e)
		}
	}
	data := bytes.Repeat([]byte{203}, 4096)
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
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
	observed, e := planCompletionGC(ctx, f.n, f.q, meta.InfoHash, f.proof, check)
	if e != nil || observed.SourceObjects != 2 {
		t.Fatal("retired proof fixture", e)
	}
	w := &completionCleanupWorker{cfg: completionCleanupConfig{Policy: old.NextGC, SHA256: policySHA(old.NextGC), Journal: f.journal}, proof: f.proof, done: map[string]bool{}}
	if e = w.ready(ctx, f.n, f.q); e != nil || len(ownedLedger(t, f.q).Admissions) != 2 || f.cloud.deletes != 5 {
		t.Fatal("initial exact capacity must refuse retained job", e)
	}
	f.n.close()
	f.budget.Close()
	next := old.NextGC
	o := *next.Owned
	next.Owned = &o
	o.MaxSourceObjects++
	o.MaxSourceBytes += 4096
	pg := old.NextPurge
	pg.GCPolicySHA256 = policySHA(next)
	pg.Owned = o
	rotation, e := planLifecycleRotation(ctx, f.state, f.q.dir, f.journal, next, pg, 6_000_000)
	if e != nil {
		t.Fatal(e)
	}
	h, _ = rotationPlanSHA(rotation)
	if e = applyLifecycleRotation(ctx, rotation, h, true, false, false, nil); e != nil {
		t.Fatal(e)
	}
	s := rotatedStockSpec{client: f.client, gc: completionCleanupConfig{Policy: next, SHA256: policySHA(next), Journal: f.journal}, purge: completionOwnerPurgeConfig{Policy: pg, SHA256: ownerPolicySHA(pg), Journal: f.journal}, base: filepath.Join(filepath.Dir(f.state), "retained-cleanup"), mount: f.mnt, block: 4096, maximum: 6_000_000, priorJobs: 2}
	for _, a := range rotation.GCBefore.Admissions {
		s.finals = append(s.finals, a.Plan.Files...)
	}
	s.finals = append(s.finals, observed.Files...)
	s.launch = func(ctx context.Context, _ *os.File) <-chan error {
		done := make(chan error, 1)
		go func() {
			writer, e := sdk.NewSandboxWriterWithJournal(f.client, f.root, f.journal)
			if e != nil {
				done <- e
				return
			}
			a, e := chunkfs.NewSberDiskAdapter(f.client, writer, f.root, s.block, 1<<20)
			if e != nil {
				done <- e
				return
			}
			b, e := chunkfs.NewTransferBudget(a, f.state, f.root, s.maximum, s.block, 1<<20)
			if e != nil {
				done <- e
				return
			}
			e = runMultiMountWithLifecycle(s.mount, f.state, b, s.block, 131072, 262144, 1<<20, false, f.q.dir, &s.gc, &s.purge, completionCrashPolicy())
			done <- errors.Join(e, b.Close())
		}()
		return done
	}
	retainedStockCleanup(t, s, observed)
	if f.cloud.deletes != 7 || f.posts.Load() != 7 || f.cloud.purges != 7 {
		t.Fatal("retained cleanup replayed/expanded mutations")
	}
}

// Continue one already completed job. No torrent registration, callback,
// download or upload is repeated. The observation binds every selected ID/SHA.
func retainedStockCleanup(t *testing.T, s rotatedStockSpec, observed completionGCPlan) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Minute)
	defer cancel()
	if exec.Command("mountpoint", "-q", s.mount).Run() == nil {
		t.Fatal("pre-existing mount; no replacement")
	}
	if e := os.Mkdir(s.base, 0700); e != nil {
		t.Fatal("one-use retained work directory", e)
	}
	n, b, q, proof := rotatedStockReader(t, s)
	opened := true
	defer func() {
		if opened {
			n.close()
			b.Close()
		}
	}()
	if e := q.gcFence(ctx); e != nil {
		t.Fatal(e)
	}
	oldGC := ownedLedger(t, q)
	oldPG, e := q.readOwnerPurgeLedgerLocked()
	if e != nil || len(oldGC.Admissions) != s.priorJobs || len(oldPG.Admissions) != s.priorJobs {
		t.Fatal("original cumulative admissions changed", e)
	}
	quotaBefore, e := proof.ReadQuota(ctx)
	if e != nil {
		t.Fatal(e)
	}
	protected := map[string]completionGCObject{}
	expected := map[string]string{}
	for _, f := range s.finals {
		expected[f.File] = f.Final.SHA256
	}
	for _, name := range s.sourceNames {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 {
			t.Fatal("protected source snapshot", e)
		}
		ref := r.References[0]
		id, e := proof.InspectObject(ctx, ref.Key)
		if e != nil {
			t.Fatal(e)
		}
		protected[name] = completionGCObject{Key: ref.Key, SHA256: ref.SHA256, Identity: id}
		data := make([]byte, v.Size())
		nr, e := v.ReadAt(ctx, data, 0)
		if e != nil || nr != len(data) {
			t.Fatal(e)
		}
		h := sha256.Sum256(data)
		logicalSHA := hex.EncodeToString(h[:])
		if original, exists := expected[name]; exists && original != logicalSHA {
			t.Fatal("protected logical bytes differ from original final review")
		}
		expected[name] = logicalSHA
	}
	checkPreserved := func() {
		for _, f := range s.finals {
			id, e := proof.InspectObject(ctx, f.Final.Key)
			if e != nil || id != f.Final.Identity {
				t.Fatal("preserved final ID", e)
			}
		}
		for _, source := range s.trash {
			o, e := proof.InspectOwnedPurge(ctx, source.Key, source.Identity, s.gc.Journal)
			if e != nil || !o.ExpectedInTrash || o.AttemptRecorded || o.PendingRecorded || o.CompletionRecorded {
				t.Fatal("old Trash changed", e)
			}
		}
	}
	checkPreserved()
	n.close()
	if e = b.Close(); e != nil {
		t.Fatal(e)
	}
	opened = false
	logfile, e := os.OpenFile(filepath.Join(s.base, "owner.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	done := s.launch(ctx, logfile)
	terminal, mounted := false, false
	var fd *os.File
	// Run before cancel(), including t.Fatal: close held FDs, unmount, then
	// observe this same owner terminal. No context-kill-before-unmount race.
	defer func() {
		if fd != nil {
			fd.Close()
		}
		if !terminal {
			if exec.Command("mountpoint", "-q", s.mount).Run() == nil {
				if e := exec.Command("fusermount3", "-u", s.mount).Run(); e != nil {
					t.Error("same owner unmount failed", e)
				}
			}
			select {
			case <-done:
				terminal = true
			case <-time.After(20 * time.Second):
				t.Error("same retained owner terminal unconfirmed")
			}
		}
		logfile.Close()
	}()
	deadline := time.Now().Add(time.Minute)
	for exec.Command("mountpoint", "-q", s.mount).Run() != nil {
		select {
		case e = <-done:
			terminal = true
			t.Fatal("same owner ended before mount", e)
		case <-ctx.Done():
			t.Fatal("mount deadline; no replacement")
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("mount observation deadline; no restart")
		}
	}
	mounted = true
	fd, e = os.Open(filepath.Join(s.mount, observed.Files[0].File))
	if e != nil {
		t.Fatal(e)
	}
	readFD := func() {
		data := make([]byte, observed.FinalBytes)
		nr, e := fd.ReadAt(data, 0)
		h := sha256.Sum256(data)
		if e != nil || nr != len(data) || hex.EncodeToString(h[:]) != observed.Files[0].Final.SHA256 {
			t.Fatal("retained final descriptor SHA", e)
		}
	}
	readFD()
	var gc completionGCTx
	var pt completionPurgeTx
	for {
		e = q.locked(ctx, func() error {
			gcs, e := q.gcReceiptsLocked()
			if e != nil {
				return e
			}
			pts, e := q.purgeReceiptsLocked()
			if e != nil {
				return e
			}
			for _, g := range gcs {
				if g.Plan.InfoHash == observed.InfoHash {
					gc = g
				}
			}
			for _, p := range pts {
				if p.Scoped != nil && p.Scoped.GCPlanSHA256 == gc.PlanSHA256 {
					pt = p
				}
			}
			return nil
		})
		if e != nil {
			t.Fatal("retained receipts invalid", e)
		}
		if gc.Phase == "blocked" || pt.Phase == "blocked" {
			t.Fatal("retained worker blocked; preserve evidence, no replay")
		}
		if gc.Phase == "complete" && pt.Phase == "complete" && q.gcFence(ctx) == nil {
			break
		}
		log, _ := os.ReadFile(filepath.Join(s.base, "owner.log"))
		if strings.Contains(string(log), "CHUNKFS_COMPLETION_CLEANUP_STOPPED") || strings.Contains(string(log), "CHUNKFS_OWNER_PURGE_STOPPED") {
			t.Fatal("same owner stopped; inspect private log")
		}
		select {
		case e = <-done:
			terminal = true
			t.Fatal("same owner ended during cleanup", e)
		case <-ctx.Done():
			t.Fatal("retained cleanup deadline; no replay")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !cleanupSameTargets(gc.Plan, observed) || gc.OwnedPolicySHA256 != s.gc.SHA256 || pt.Scoped == nil || pt.Scoped.PolicySHA256 != s.purge.SHA256 || !reflect.DeepEqual(pt.Plan.Sources, observed.Files[0].Sources) || len(gc.Attempts) != observed.SourceObjects || len(pt.Attempts) != observed.SourceObjects {
		t.Fatal("retained cleanup exceeded exact observed targets")
	}
	for _, attempts := range []map[string]string{gc.Attempts, pt.Attempts} {
		for _, state := range attempts {
			if state != "confirmed" {
				t.Fatal("retained attempt unconfirmed")
			}
		}
	}
	if !pt.QuotaObserved || pt.QuotaAfter.AvailableBytes-pt.QuotaBefore.AvailableBytes != observed.SourceBytes {
		t.Fatal("retained purge quota missing; never replay POST")
	}
	current := ownedLedger(t, q)
	pg, e := q.readOwnerPurgeLedgerLocked()
	if e != nil || len(current.Admissions) != s.priorJobs+1 || len(pg.Admissions) != s.priorJobs+1 || !reflect.DeepEqual(current.Admissions[:s.priorJobs], oldGC.Admissions) || !reflect.DeepEqual(pg.Admissions[:s.priorJobs], oldPG.Admissions) || !reflect.DeepEqual(current.History, oldGC.History) || !reflect.DeepEqual(pg.History, oldPG.History) {
		t.Fatal("old cumulative authority changed", e)
	}
	readFD()
	fd.Close()
	fd = nil
	if e = exec.Command("fusermount3", "-u", s.mount).Run(); e != nil {
		t.Fatal(e)
	}
	mounted = false
	select {
	case e = <-done:
		terminal = true
		if e != nil {
			t.Fatal("same owner exit", e)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("same owner terminal unconfirmed")
	}
	logfile.Close()
	if mounted {
		t.Fatal("retained owner mount remained")
	}
	n, b, q, proof = rotatedStockReader(t, s)
	opened = true
	if e = checkGCReviewJournal(ctx, n.scope, s.gc.Journal); e != nil {
		t.Fatal(e)
	}
	if e = verifyGCExecutionObjects(ctx, n, &gc, proof, false); e != nil {
		t.Fatal("independent retained final SHA", e)
	}
	for _, source := range observed.Files[0].Sources {
		o, e := proof.InspectOwnedPurge(ctx, source.Key, source.Identity, s.gc.Journal)
		if e != nil || !o.ExpectedAbsent || !o.CompletionRecorded || o.PendingRecorded {
			t.Fatal("exact retained source absence", e)
		}
	}
	checkPreserved()
	for name, source := range protected {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 || r.References[0].Key != source.Key || r.References[0].SHA256 != source.SHA256 {
			t.Fatal("protected refs changed", e)
		}
		id, e := proof.InspectObject(ctx, source.Key)
		if e != nil || id != source.Identity {
			t.Fatal(e)
		}
		data, e := proof.Get(ctx, source.Key)
		h := sha256.Sum256(data)
		if e != nil || hex.EncodeToString(h[:]) != source.SHA256 {
			t.Fatal("protected whole-source SHA", e)
		}
	}
	quotaAfter, e := proof.ReadQuota(ctx)
	if e != nil || quotaAfter.AvailableBytes-quotaBefore.AvailableBytes != observed.SourceBytes {
		t.Fatal("independent retained quota delta", e)
	}
	before, e := gcEvidenceDigest(filepath.Dir(n.dir))
	if e != nil {
		t.Fatal(e)
	}
	wg := &completionCleanupWorker{cfg: s.gc, proof: proof, done: map[string]bool{}}
	wp := &completionOwnerPurgeWorker{cfg: s.purge, proof: proof, done: map[string]bool{}}
	if e = wg.ready(ctx, n, q); e != nil {
		t.Fatal(e)
	}
	if e = wp.ready(ctx, n, q); e != nil {
		t.Fatal(e)
	}
	after, e := gcEvidenceDigest(filepath.Dir(n.dir))
	if e != nil || before != after {
		t.Fatal("completed consumer repeat changed evidence", e)
	}
	ro, e := fs.Mount(s.mount, &treeDir{ns: n, id: nsRoot}, &fs.Options{MountOptions: fuse.MountOptions{Options: []string{"ro"}}})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := ro.Unmount(); e != nil {
			t.Error(e)
		}
		ro.Wait()
	}()
	for name, want := range expected {
		data, e := os.ReadFile(filepath.Join(s.mount, name))
		h := sha256.Sum256(data)
		if e != nil || hex.EncodeToString(h[:]) != want {
			t.Fatal("cold kernel retained SHA", e)
		}
		f, e := os.OpenFile(filepath.Join(s.mount, name), os.O_WRONLY, 0)
		if f != nil {
			f.Close()
		}
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("cold kernel not RO", e)
		}
	}
	if e = completionCrashWrite(filepath.Join(s.base, "result.json"), map[string]any{"gc": gc, "purge": pt, "selected_sources": observed.SourceObjects, "selected_source_bytes": observed.SourceBytes, "preserved_finals": len(s.finals), "preserved_trash": len(s.trash), "protected_refs": len(protected), "cold_files": len(expected), "net_quota_delta": quotaAfter.AvailableBytes - quotaBefore.AvailableBytes, "same_owner_terminal": terminal, "actual_cli": s.live, "cold_writer": false, "completed_evidence_unchanged": true, "ledger": b.Stats()}); e != nil {
		t.Fatal(e)
	}
	t.Logf("RETAINED_MULTICHUNK_OWNER_GC_PURGE_COLD_PASS source_objects=%d source_bytes=%d cold_files=%d ledger=%d attempts=%d", observed.SourceObjects, observed.SourceBytes, len(expected), b.Stats().ReservedBytes, b.Stats().AttemptedOps)
}
