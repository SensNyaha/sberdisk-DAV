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
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

// Test-only scheduling barrier. A prepared scoped purge reaches final proof
// only after admission releases ioMu, and before the first durable POST intent.
// It changes neither HTTP routing nor TLS and never intercepts a response.
type ownerPurgeAdmissionProof struct {
	*chunkfs.NetworkStore
	q       *completionQueue
	policy  string
	held    chan completionPurgeTx
	release chan struct{}
	once    sync.Once
	passed  atomic.Bool
}

func (p *ownerPurgeAdmissionProof) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	if !p.passed.Load() {
		var active *completionPurgeTx
		e := p.q.locked(ctx, func() error {
			txs, e := p.q.purgeReceiptsLocked()
			if e != nil {
				return e
			}
			for _, tx := range txs {
				if tx.Scoped != nil && tx.Scoped.PolicySHA256 == p.policy && tx.Phase == "prepared" && len(tx.Attempts) == 0 {
					v := tx
					active = &v
					break
				}
			}
			return nil
		})
		if e != nil {
			return chunkfs.ObjectIdentity{}, e
		}
		paused := false
		if active != nil {
			p.once.Do(func() { paused = true; p.held <- *active })
		}
		if paused {
			select {
			case <-ctx.Done():
				return chunkfs.ObjectIdentity{}, ctx.Err()
			case <-p.release:
			}
			p.passed.Store(true)
		}
	}
	return p.NetworkStore.InspectObject(ctx, key)
}

func TestOwnerPurgeStockDisjointProgressDuringAdmittedCleanup(t *testing.T) {
	t.Run("original-names", func(t *testing.T) { ownerPurgeStockProgressFixture(t, [2]string{}) })
	t.Run("fresh-names", func(t *testing.T) {
		ownerPurgeStockProgressFixture(t, [2]string{"purge-progress-fresh-a.bin", "purge-progress-fresh-b.bin"})
	})
}

func ownerPurgeStockProgressFixture(t *testing.T, names [2]string) {
	t.Helper()
	for _, bin := range []string{"transmission-cli", "transmission-create", "fusermount3"} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skip("stock/kernel dependency unavailable")
		}
	}
	if _, e := os.Stat("/dev/fuse"); e != nil {
		t.Skip("kernel FUSE unavailable")
	}
	f, p := rotationFixture(t)
	// Two old jobs stay consumed; allow exactly the two future stock jobs.
	p.NextGC.Owned.MaxJobs = 4
	p.NextGC.Owned.MaxSourceObjects = 7
	p.NextGC.Owned.MaxSourceBytes = 7 * 4096
	p.NextPurge.GCPolicySHA256 = policySHA(p.NextGC)
	p.NextPurge.Owned = *p.NextGC.Owned
	p.NextTransferMaximum = 10_000_000
	sha, _ := rotationPlanSHA(p)
	if e := applyLifecycleRotation(context.Background(), p, sha, true, true, false, nil); e != nil {
		t.Fatal(e)
	}
	s := rotatedStockSpec{client: f.client, gc: completionCleanupConfig{Policy: p.NextGC, SHA256: policySHA(p.NextGC), Journal: f.journal}, purge: completionOwnerPurgeConfig{Policy: p.NextPurge, SHA256: ownerPolicySHA(p.NextPurge), Journal: f.journal}, base: filepath.Join(filepath.Dir(f.state), "purge-progress"), mount: f.mnt, block: 4096, maximum: 10_000_000, priorJobs: 2}
	s.progressNames = names
	for _, a := range p.GCBefore.Admissions {
		s.finals = append(s.finals, a.Plan.Files...)
	}
	ownerPurgeStockProgress(t, s)
	if f.cloud.deletes != 7 || f.posts.Load() != 7 || f.cloud.purges != 7 {
		t.Fatal("old operation replay or expanded new scope")
	}
	f.cloud.mu.Lock()
	defer f.cloud.mu.Unlock()
	if _, ok := f.cloud.trash[900001]; !ok {
		t.Fatal("foreign Trash removed")
	}
}

func ownerPurgeStockProgress(t *testing.T, s rotatedStockSpec) {
	t.Helper()
	names := s.progressNames
	if names == [2]string{} {
		names = [2]string{"purge-progress-a.bin", "purge-progress-b.bin"}
	}
	for _, name := range names {
		if !validName(name) {
			t.Fatal("invalid disposable progress filename")
		}
	}
	if names[0] == names[1] {
		t.Fatal("distinct stock routes required")
	}
	cli := currentCompletionCLI(t, s.live)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	if exec.Command("mountpoint", "-q", s.mount).Run() == nil {
		t.Fatal("preexisting mount; no replacement")
	}
	if e := os.Mkdir(s.base, 0700); e != nil {
		t.Fatal("one-use progress fixture exists", e)
	}
	w, e := sdk.NewSandboxWriterWithJournal(s.client, s.gc.Policy.Owned.Scope, s.gc.Journal)
	if e != nil {
		t.Fatal(e)
	}
	a, e := chunkfs.NewSberDiskAdapter(s.client, w, s.gc.Policy.Owned.Scope, s.block, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	b, e := chunkfs.NewTransferBudget(a, s.gc.Policy.Owned.State, s.gc.Policy.Owned.Scope, s.maximum, s.block, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	n, e := openNamespaceWithConfig(s.gc.Policy.Owned.State, b, s.block, 131072, 262144, 1<<20, completionCrashPolicy())
	if e != nil {
		b.Close()
		t.Fatal(e)
	}
	opened := true
	t.Cleanup(func() {
		if opened {
			n.close()
			b.Close()
		}
	})
	q, e := openCompletionQueue(s.gc.Policy.Owned.Queue)
	if e != nil {
		t.Fatal(e)
	}
	if e = q.prepare(ctx, n, s.mount); e != nil {
		t.Fatal(e)
	}
	if e = q.gcFence(ctx); e != nil {
		t.Fatal(e)
	}
	for _, name := range names {
		if _, _, e := n.completionVolume(name); !errors.Is(e, errNSMissing) {
			t.Fatal("fresh future route required; do not replay", e)
		}
	}
	proof, e := chunkfs.NewNetworkStore(b, n.networkBudget, s.block)
	if e != nil {
		t.Fatal(e)
	}
	oldGC := ownedLedger(t, q)
	oldPG, e := q.readOwnerPurgeLedgerLocked()
	if e != nil || len(oldGC.Admissions) != s.priorJobs || len(oldPG.Admissions) != s.priorJobs {
		t.Fatal("original admissions differ", e)
	}
	quotaBefore, e := proof.ReadQuota(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range s.finals {
		id, e := proof.InspectObject(ctx, f.Final.Key)
		if e != nil || id != f.Final.Identity {
			t.Fatal("original final identity", e)
		}
	}
	protectedSources := map[string]completionGCObject{}
	for _, name := range s.sourceNames {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 {
			t.Fatal("protected references", e)
		}
		ref := r.References[0]
		id, e := proof.InspectObject(ctx, ref.Key)
		if e != nil || id.ID <= 0 || id.Size != s.block {
			t.Fatal("protected source identity", e)
		}
		protectedSources[name] = completionGCObject{Key: ref.Key, SHA256: ref.SHA256, Identity: id}
	}
	barrier := &ownerPurgeAdmissionProof{NetworkStore: proof, q: q, policy: s.purge.SHA256, held: make(chan completionPurgeTx, 1), release: make(chan struct{})}
	var release sync.Once
	wg := &completionCleanupWorker{cfg: s.gc, proof: proof, done: map[string]bool{}}
	wp := &completionOwnerPurgeWorker{cfg: s.purge, proof: barrier, done: map[string]bool{}}
	if e = wg.prepareOwned(ctx, n, q); e != nil {
		t.Fatal(e)
	}
	if e = wp.prepare(ctx, n, q); e != nil {
		t.Fatal(e)
	}
	q.cleanup, q.ownerPurge = wg, wp
	if e = os.MkdirAll(s.mount, 0700); e != nil {
		t.Fatal(e)
	}
	server, e := fs.Mount(s.mount, &treeDir{ns: n, id: nsRoot}, &fs.Options{})
	if e != nil {
		t.Fatal(e)
	}
	mounted := true
	done := make(chan struct{})
	go func() { defer close(done); q.run(ctx, n) }()
	var clients []*fairnessClient
	t.Cleanup(func() {
		cancel()
		release.Do(func() { close(barrier.release) })
		for _, c := range clients {
			c.stop(t)
		}
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Error("same owner terminal unconfirmed")
		}
		if mounted {
			if e := server.Unmount(); e != nil {
				t.Error(e)
			}
			server.Wait()
		}
	})
	wait := func(stage string, condition func() bool) {
		t.Helper()
		for !condition() {
			if wg.stopped.Load() || wp.stopped.Load() {
				t.Fatal("same worker stopped at " + stage)
			}
			select {
			case <-ctx.Done():
				t.Fatal("same owner deadline at " + stage + "; preserve evidence")
			case <-done:
				t.Fatal("same owner ended at " + stage)
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	start := func(label, name string, value byte, port string) (string, completionTorrent) {
		base := filepath.Join(s.base, label)
		if e := os.Mkdir(base, 0700); e != nil {
			t.Fatal(e)
		}
		c, hook, meta := startOwnedStockAtPort(t, ctx, scopedProgressFixture{q: q, base: base, mnt: s.mount}, cli, name, bytes.Repeat([]byte{value}, 4096), port)
		clients = append(clients, c)
		return hook, meta
	}
	hookA, metaA := start("stock-a", names[0], 149, "53559")
	var admitted completionPurgeTx
	select {
	case admitted = <-barrier.held:
	case <-ctx.Done():
		t.Fatal("no admitted purge barrier")
	case <-done:
		t.Fatal("same owner ended before admission")
	}
	if admitted.Phase != "prepared" || admitted.Scoped == nil || admitted.Scoped.PolicySHA256 != s.purge.SHA256 || len(admitted.Attempts) != 0 || admitted.Plan.SourceObjects != 1 || admitted.Plan.Contexts[0].InfoHash != metaA.InfoHash {
		t.Fatal("wrong admitted primary purge")
	}
	if _, e = os.Stat(hookA); e != nil {
		t.Fatal("primary stock callback missing", e)
	}
	// The selected immutable route remains sealed while a disjoint producer
	// can register/download/fsync/callback and confirm cloud bytes below.
	fd, e := os.OpenFile(filepath.Join(s.mount, names[0]), os.O_RDWR, 0)
	if e == nil {
		_, e = fd.WriteAt([]byte{0}, 0)
		fd.Close()
	}
	if !errors.Is(e, syscall.EROFS) {
		t.Fatal("selected final lost seal", e)
	}
	hookB, metaB := start("stock-b", names[1], 211, "53560")
	wait("secondary stock callback while purge held", func() bool {
		if _, e := os.Stat(hookB); e != nil {
			return false
		}
		return q.locked(ctx, func() error {
			j, e := q.readJob(metaB.InfoHash)
			if e != nil {
				return e
			}
			if j.State != "pending" {
				return errNSBusy
			}
			return nil
		}) == nil
	})
	fd, e = os.OpenFile(filepath.Join(s.mount, names[1]), os.O_RDWR, 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = fd.Sync(); e != nil {
		fd.Close()
		t.Fatal("secondary kernel fsync during admitted purge", e)
	}
	data := make([]byte, 4096)
	nr, e := fd.ReadAt(data, 0)
	fd.Close()
	if e != nil || nr != 4096 || !bytes.Equal(data, bytes.Repeat([]byte{211}, 4096)) {
		t.Fatal("secondary kernel bytes before release", e)
	}
	v, _, e := n.completionVolume(names[1])
	if e != nil {
		t.Fatal(e)
	}
	refs, e := v.InspectReferences()
	if e != nil || len(refs.References) != 1 || refs.Final != nil || refs.Pending != nil || refs.DirtyBytes != 0 {
		t.Fatal("secondary durable source before release", e)
	}
	ref := refs.References[0]
	id, e := proof.InspectObject(ctx, ref.Key)
	if e != nil || id.ID <= 0 || id.Size != s.block {
		t.Fatal("secondary cloud source identity", e)
	}
	cloud, e := proof.Get(ctx, ref.Key)
	hash := sha256.Sum256(cloud)
	if e != nil || len(cloud) != int(s.block) || hex.EncodeToString(hash[:]) != ref.SHA256 || !bytes.Equal(cloud[:4096], data) {
		t.Fatal("secondary independent cloud whole SHA before release", e)
	}
	if _, e = sdk.ReadSandboxOwnedUpload(n.scope, s.gc.Journal, n.scope+"/"+ref.Key, id.ID); e != nil {
		t.Fatal("secondary durable upload origin", e)
	}
	var held completionPurgeTx
	if e = q.locked(ctx, func() error { var e error; held, e = q.readPurgeTx(admitted.PlanSHA256); return e }); e != nil || held.Phase != "prepared" || len(held.Attempts) != 0 || barrier.passed.Load() {
		t.Fatal("permanent attempt advanced before secondary progress", e)
	}
	src := held.Plan.Sources[0]
	po, e := proof.InspectOwnedPurge(ctx, src.Key, src.Identity, s.gc.Journal)
	if e != nil || !po.ExpectedInTrash || po.AttemptRecorded || po.PendingRecorded || po.CompletionRecorded {
		t.Fatal("SDK purge advanced before release", e)
	}
	quotaHeld, e := proof.ReadQuota(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if held.QuotaBefore.AvailableBytes-quotaHeld.AvailableBytes != s.block {
		t.Fatal("secondary source quota growth before purge release")
	}
	if e = completionCrashWrite(filepath.Join(s.base, "barrier.json"), map[string]any{"admitted_purge": held.PlanSHA256, "source": src, "secondary_infohash": metaB.InfoHash, "secondary_source": completionGCObject{Key: ref.Key, SHA256: ref.SHA256, Identity: id}, "attempts": len(held.Attempts), "sdk_attempt": po.AttemptRecorded, "secondary_fsync_cloud_sha": true, "quota_growth": s.block, "ledger": b.Stats()}); e != nil {
		t.Fatal(e)
	}
	t.Log("PURGE_ADMITTED_SECOND_STOCK_DOWNLOAD_FSYNC_CLOUD_SHA_CALLBACK_BEFORE_POST_PASS")
	release.Do(func() { close(barrier.release) })
	var gcs []completionGCTx
	var pts []completionPurgeTx
	wait("both automatic finals/GC/purge", func() bool {
		return q.locked(ctx, func() error {
			all, e := q.gcReceiptsLocked()
			if e != nil {
				return e
			}
			allp, e := q.purgeReceiptsLocked()
			if e != nil {
				return e
			}
			gcs = nil
			pts = nil
			for _, g := range all {
				if g.Plan.InfoHash == metaA.InfoHash || g.Plan.InfoHash == metaB.InfoHash {
					if g.Phase != "complete" {
						return errNSBusy
					}
					gcs = append(gcs, g)
					for _, p := range allp {
						if p.Scoped != nil && p.Scoped.GCPlanSHA256 == g.PlanSHA256 {
							if p.Phase != "complete" {
								return errNSBusy
							}
							pts = append(pts, p)
						}
					}
				}
			}
			if len(gcs) != 2 || len(pts) != 2 {
				return errNSBusy
			}
			return nil
		}) == nil && q.gcFence(ctx) == nil
	})
	for _, g := range gcs {
		if g.OwnedPolicySHA256 != s.gc.SHA256 || g.Plan.SourceObjects != 1 || g.Plan.SourceBytes != s.block || len(g.Attempts) != 1 {
			t.Fatal("wrong new GC scope")
		}
	}
	for _, p := range pts {
		if p.Scoped.PolicySHA256 != s.purge.SHA256 || p.Plan.SourceObjects != 1 || len(p.Attempts) != 1 || !p.QuotaObserved {
			t.Fatal("wrong new purge scope/quota")
		}
		want := s.block
		if p.PlanSHA256 == held.PlanSHA256 {
			want = 0
		}
		if p.QuotaAfter.AvailableBytes-p.QuotaBefore.AvailableBytes != want {
			t.Fatal("quota ignored disjoint source upload")
		}
	}
	l := ownedLedger(t, q)
	pl, e := q.readOwnerPurgeLedgerLocked()
	if e != nil || len(l.Admissions) != s.priorJobs+2 || len(pl.Admissions) != s.priorJobs+2 || !reflect.DeepEqual(l.Admissions[:s.priorJobs], oldGC.Admissions) || !reflect.DeepEqual(pl.Admissions[:s.priorJobs], oldPG.Admissions) || !reflect.DeepEqual(l.History, oldGC.History) || !reflect.DeepEqual(pl.History, oldPG.History) {
		t.Fatal("old authority changed or cumulative reservations reset", e)
	}
	for _, c := range clients {
		c.stop(t)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("same worker terminal unconfirmed")
	}
	if e = server.Unmount(); e != nil {
		t.Fatal(e)
	}
	server.Wait()
	mounted = false
	n.close()
	if e = b.Close(); e != nil {
		t.Fatal(e)
	}
	opened = false
	coldCtx, coldCancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer coldCancel()
	n, b, q, proof = rotatedStockReader(t, s)
	opened = true
	if e = checkGCReviewJournal(coldCtx, n.scope, s.gc.Journal); e != nil {
		t.Fatal(e)
	}
	for _, g := range gcs {
		if e = verifyGCExecutionObjects(coldCtx, n, &g, proof, false); e != nil {
			t.Fatal("fresh final ID/SHA", e)
		}
		for _, f := range g.Plan.Files {
			for _, src := range f.Sources {
				o, e := proof.InspectOwnedPurge(coldCtx, src.Key, src.Identity, s.gc.Journal)
				if e != nil || !o.ExpectedAbsent || !o.CompletionRecorded || o.PendingRecorded {
					t.Fatal("exact new source permanent absence", e)
				}
			}
		}
	}
	for _, f := range s.finals {
		id, e := proof.InspectObject(coldCtx, f.Final.Key)
		if e != nil || id != f.Final.Identity {
			t.Fatal("old final identity after progress", e)
		}
	}
	for _, src := range s.trash {
		o, e := proof.InspectOwnedPurge(coldCtx, src.Key, src.Identity, s.gc.Journal)
		if e != nil || !o.ExpectedInTrash || o.AttemptRecorded || o.PendingRecorded || o.CompletionRecorded {
			t.Fatal("old Trash changed", e)
		}
	}
	for name, src := range protectedSources {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 || r.References[0].Key != src.Key || r.References[0].SHA256 != src.SHA256 {
			t.Fatal("protected source refs changed", e)
		}
		id, e := proof.InspectObject(coldCtx, src.Key)
		if e != nil || id != src.Identity {
			t.Fatal("protected source ID changed", e)
		}
		data, e := proof.Get(coldCtx, src.Key)
		h := sha256.Sum256(data)
		if e != nil || hex.EncodeToString(h[:]) != src.SHA256 {
			t.Fatal("protected source whole SHA", e)
		}
	}
	quotaAfter, e := proof.ReadQuota(coldCtx)
	if e != nil || quotaBefore.AvailableBytes-quotaAfter.AvailableBytes != 8192 {
		t.Fatal("net two-final quota delta missing", e)
	}
	before, e := gcEvidenceDigest(filepath.Dir(n.dir))
	if e != nil {
		t.Fatal(e)
	}
	wg = &completionCleanupWorker{cfg: s.gc, proof: proof, done: map[string]bool{}}
	wp = &completionOwnerPurgeWorker{cfg: s.purge, proof: proof, done: map[string]bool{}}
	if e = wg.ready(coldCtx, n, q); e != nil {
		t.Fatal(e)
	}
	if e = wp.ready(coldCtx, n, q); e != nil {
		t.Fatal(e)
	}
	after, e := gcEvidenceDigest(filepath.Dir(n.dir))
	if e != nil || before != after {
		t.Fatal("completed repeat rewrote evidence", e)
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
	expected := map[string]string{}
	for _, f := range s.finals {
		expected[f.File] = f.Final.SHA256
	}
	for _, g := range gcs {
		for _, f := range g.Plan.Files {
			value := byte(149)
			if g.Plan.InfoHash == metaB.InfoHash {
				value = 211
			}
			h := sha256.Sum256(bytes.Repeat([]byte{value}, 4096))
			expected[f.File] = hex.EncodeToString(h[:])
		}
	}
	for _, name := range s.sourceNames {
		value := byte(91)
		if name == "during-gc.bin" {
			value = 73
		}
		h := sha256.Sum256(bytes.Repeat([]byte{value}, 4096))
		expected[name] = hex.EncodeToString(h[:])
	}
	for name, want := range expected {
		data, e := os.ReadFile(filepath.Join(s.mount, name))
		h := sha256.Sum256(data)
		if e != nil || hex.EncodeToString(h[:]) != want {
			t.Fatal("cold kernel whole SHA", e)
		}
		fd, e := os.OpenFile(filepath.Join(s.mount, name), os.O_WRONLY, 0)
		if fd != nil {
			fd.Close()
		}
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("cold mount not RO", e)
		}
	}
	if e = completionCrashWrite(filepath.Join(s.base, "result.json"), map[string]any{"admitted_purge": held.PlanSHA256, "primary_infohash": metaA.InfoHash, "secondary_infohash": metaB.InfoHash, "new_gc": gcs, "new_purge": pts, "secondary_progress_before_post": true, "new_jobs": 2, "new_source_objects": 2, "source_bytes": 2 * s.block, "old_finals": len(s.finals), "old_trash": len(s.trash), "protected_sources": len(protectedSources), "cold_files": len(expected), "cold_writer": false, "net_quota_delta": quotaAfter.AvailableBytes - quotaBefore.AvailableBytes, "completed_evidence_unchanged": true, "ledger": b.Stats()}); e != nil {
		t.Fatal(e)
	}
	t.Logf("OWNER_PURGE_SECOND_STOCK_PROGRESS_FINAL_GC_PURGE_COLD_PASS new_jobs=2 source_bytes=%d cold_files=%d ledger=%d", 2*s.block, len(expected), b.Stats().ReservedBytes)
}
