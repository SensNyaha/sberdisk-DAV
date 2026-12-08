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

type rotatedStockSpec struct {
	client              *sdk.Client
	gc                  completionCleanupConfig
	purge               completionOwnerPurgeConfig
	base, mount         string
	block, maximum      int64
	priorJobs           int
	progressNames       [2]string
	lifecycleName       string
	lifecycleData       []byte
	lifecycleMaxSources int64 // 0 keeps the original exact logical-block count
	lifecycleTimeout    time.Duration
	finals              []completionGCFile
	trash               []completionGCObject
	sourceNames         []string
	live                bool
	launch              func(context.Context, *os.File) <-chan error
}

func rotatedStockReader(t *testing.T, s rotatedStockSpec) (*namespace, *chunkfs.TransferBudget, *completionQueue, *chunkfs.NetworkStore) {
	t.Helper()
	o := s.gc.Policy.Owned
	a, e := chunkfs.NewSberDiskAdapter(s.client, nil, o.Scope, s.block, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	b, e := chunkfs.NewTransferBudget(a, o.State, o.Scope, s.maximum, s.block, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	n, e := openNamespaceForReview(o.State, b, s.block, 131072, 262144, 1<<20, true, completionCrashPolicy())
	if e != nil {
		b.Close()
		t.Fatal(e)
	}
	q, e := openCompletionQueue(o.Queue)
	if e != nil {
		n.close()
		b.Close()
		t.Fatal(e)
	}
	if e = q.prepare(context.Background(), n, s.mount); e != nil {
		n.close()
		b.Close()
		t.Fatal(e)
	}
	proof, e := chunkfs.NewNetworkStore(b, n.networkBudget, s.block)
	if e != nil {
		n.close()
		b.Close()
		t.Fatal(e)
	}
	return n, b, q, proof
}

func TestRotatedStockFutureUninterruptedLifecycle(t *testing.T) {
	rotatedStockFixture(t, "", nil)
}

func TestRotatedStockMultiChunkUninterruptedLifecycle(t *testing.T) {
	rotatedStockFixture(t, "multichunk-future.bin", deterministicStockPayload(8*4096+17))
}

func TestRotatedStockRetiredAllowanceUninterruptedLifecycle(t *testing.T) {
	rotatedStockFixtureBounded(t, "retired-aware-future.bin", deterministicStockPayload(8*4096+17), 36)
}

// Deterministic varied payload across block/piece boundaries and a short tail.
func deterministicStockPayload(size int) []byte {
	data := make([]byte, size)
	var x uint32 = 0x6d2b79f5
	for i := range data {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		data[i] = byte(x)
	}
	return data
}

func rotatedStockFixture(t *testing.T, name string, data []byte) {
	rotatedStockFixtureBounded(t, name, data, 0)
}

func rotatedStockFixtureBounded(t *testing.T, name string, data []byte, maximumSources int64) {
	t.Helper()
	for _, name := range []string{"transmission-cli", "transmission-create", "mountpoint", "fusermount3"} {
		if _, e := exec.LookPath(name); e != nil {
			t.Skip("stock/kernel dependency unavailable")
		}
	}
	if _, e := os.Stat("/dev/fuse"); e != nil {
		t.Skip("kernel FUSE unavailable")
	}
	f, p := rotationFixture(t)
	sourceObjects := 1
	if data != nil {
		sourceObjects = (len(data) + 4095) / 4096
		ceiling := sourceObjects
		if maximumSources > 0 {
			ceiling = int(maximumSources)
		}
		p.NextGC.Owned.MaxSourceObjects += ceiling - 1
		p.NextGC.Owned.MaxSourceBytes += int64(ceiling-1) * 4096
		p.NextPurge.GCPolicySHA256 = policySHA(p.NextGC)
		p.NextPurge.Owned = *p.NextGC.Owned
	}
	sha, _ := rotationPlanSHA(p)
	if e := applyLifecycleRotation(context.Background(), p, sha, true, true, false, nil); e != nil {
		t.Fatal(e)
	}
	f.reopenLimit(t, true, false, 6_000_000)
	item, e := f.n.create(nsRoot, "retained-source.bin", "file")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.n.WriteAt(context.Background(), item.ID, bytes.Repeat([]byte{91}, 4096), 0); e != nil {
		t.Fatal(e)
	}
	if e = f.n.Sync(context.Background(), item.ID); e != nil {
		t.Fatal(e)
	}
	f.n.close()
	f.budget.Close()
	s := rotatedStockSpec{client: f.client, gc: completionCleanupConfig{Policy: p.NextGC, SHA256: policySHA(p.NextGC), Journal: f.journal}, purge: completionOwnerPurgeConfig{Policy: p.NextPurge, SHA256: ownerPolicySHA(p.NextPurge), Journal: f.journal}, base: filepath.Join(filepath.Dir(f.state), "rotated-stock"), mount: f.mnt, block: 4096, maximum: 6_000_000, priorJobs: 2, sourceNames: []string{"retained-source.bin"}}
	s.lifecycleName, s.lifecycleData = name, data
	s.lifecycleMaxSources = maximumSources
	for _, a := range p.GCBefore.Admissions {
		s.finals = append(s.finals, a.Plan.Files...)
	}
	s.launch = func(ctx context.Context, _ *os.File) <-chan error {
		done := make(chan error, 1)
		go func() {
			w, e := sdk.NewSandboxWriterWithJournal(f.client, f.root, f.journal)
			if e != nil {
				done <- e
				return
			}
			a, e := chunkfs.NewSberDiskAdapter(f.client, w, f.root, s.block, 1<<20)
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
			// Terminal means every owner lock is released. Publishing to a
			// buffered channel before deferred Close raced the cold reader.
			done <- errors.Join(e, b.Close())
		}()
		return done
	}
	rotatedStockLifecycle(t, s)
	var result map[string]json.RawMessage
	if e := completionRead(filepath.Join(s.base, "result.json"), &result); e != nil {
		t.Fatal(e)
	}
	var actualSources int
	if e := json.Unmarshal(result["source_objects"], &actualSources); e != nil {
		t.Fatal(e)
	}
	if actualSources < sourceObjects || maximumSources == 0 && actualSources != sourceObjects || maximumSources > 0 && int64(actualSources) > maximumSources || f.cloud.deletes != 5+actualSources || f.posts.Load() != int64(5+actualSources) || f.cloud.purges != 5+actualSources {
		t.Fatal("old effects replayed or new scope expanded")
	}
	f.cloud.mu.Lock()
	defer f.cloud.mu.Unlock()
	if _, ok := f.cloud.trash[900001]; !ok {
		t.Fatal("foreign Trash removed")
	}
}

// The same assertions run against the real actual CLI in the separately
// resource-approved live entry point. The offline launcher uses the production
// mount entry point and verified loopback TLS; no production DNS bypass exists.
func rotatedStockLifecycle(t *testing.T, s rotatedStockSpec) {
	t.Helper()
	cli := currentCompletionCLI(t, s.live)
	name, data := s.lifecycleName, s.lifecycleData
	if name == "" {
		name = "rotated-future.bin"
	}
	if data == nil {
		data = bytes.Repeat([]byte{137}, 4096)
	}
	if name != filepath.Base(name) || len(data) == 0 || len(data) > 1<<20 {
		t.Fatal("bounded single-file stock scope required")
	}
	sourceObjects := (int64(len(data)) + s.block - 1) / s.block
	maximumSources := s.lifecycleMaxSources
	if maximumSources == 0 {
		maximumSources = sourceObjects
	}
	if maximumSources < sourceObjects || maximumSources > chunkfs.MaxCleanupReviewReferences {
		t.Fatal("invalid reviewed source ceiling")
	}
	sourceBytes := sourceObjects * s.block
	timeout := s.lifecycleTimeout
	if timeout == 0 {
		timeout = 8 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if exec.Command("mountpoint", "-q", s.mount).Run() == nil {
		t.Fatal("pre-existing mount; no replacement")
	}
	if e := os.Mkdir(s.base, 0700); e != nil {
		t.Fatal("one-use lifecycle work directory exists", e)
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
	originalGC := ownedLedger(t, q)
	if len(originalGC.Admissions) != s.priorJobs {
		t.Fatal("unexpected source admission count")
	}
	pl, e := q.readOwnerPurgeLedgerLocked()
	if e != nil || len(pl.Admissions) != s.priorJobs {
		t.Fatal("unexpected purge admission count", e)
	}
	originalPurge := pl
	if _, _, e = n.completionVolume(name); !errors.Is(e, errNSMissing) {
		t.Fatal("future file absence required; no replay", e)
	}
	quotaBefore, e := proof.ReadQuota(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range s.finals {
		id, e := proof.InspectObject(ctx, f.Final.Key)
		if e != nil || id != f.Final.Identity {
			t.Fatal("original final ID before lifecycle", e)
		}
	}
	checkTrash := func() {
		for _, obj := range s.trash {
			obs, e := proof.InspectOwnedPurge(ctx, obj.Key, obj.Identity, s.gc.Journal)
			if e != nil || !obs.ExpectedInTrash || obs.ExpectedStillActive || obs.PendingRecorded || obs.AttemptRecorded || obs.CompletionRecorded {
				t.Fatal("original owned Trash changed", e)
			}
		}
	}
	checkTrash()
	sources := map[string]completionGCObject{}
	for _, name := range s.sourceNames {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 {
			t.Fatal("original source reference count", e)
		}
		ref := r.References[0]
		id, e := proof.InspectObject(ctx, ref.Key)
		if e != nil || id.ID <= 0 || id.Size != s.block {
			t.Fatal("original source identity", e)
		}
		sources[name] = completionGCObject{Key: ref.Key, SHA256: ref.SHA256, Identity: id}
	}
	n.close()
	if e = b.Close(); e != nil {
		t.Fatal(e)
	}
	opened = false
	originalRecords := map[string]string{}
	for _, dir := range []string{q.dir, s.gc.Journal, s.gc.Policy.Owned.State} {
		e := filepath.WalkDir(dir, func(file string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.Type()&os.ModeSymlink != 0 {
				return errNSInvalid
			}
			if d.IsDir() {
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") || file == filepath.Join(q.dir, ownedCleanupLedgerName) || file == filepath.Join(q.dir, ownerPurgeLedgerName) {
				return nil
			}
			if dir == s.gc.Policy.Owned.State && d.Name() != "manifest.json" {
				return nil
			}
			h, e := rotationFileSHA(file)
			if e != nil {
				return e
			}
			originalRecords[file] = h
			if len(originalRecords) > 20000 {
				return chunkfs.ErrBudget
			}
			return nil
		})
		if e != nil {
			t.Fatal("original metadata snapshot", e)
		}
	}
	logFile, e := os.OpenFile(filepath.Join(s.base, "owner.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	done := s.launch(ctx, logFile)
	terminal, mounted := false, false
	var stock *fairnessClient
	var fd *os.File
	defer func() {
		if stock != nil {
			stock.stop(t)
		}
		if fd != nil {
			fd.Close()
		}
		if !terminal {
			if exec.Command("mountpoint", "-q", s.mount).Run() == nil {
				_ = exec.Command("fusermount3", "-u", s.mount).Run()
			}
			select {
			case <-done:
				terminal = true
			case <-time.After(20 * time.Second):
				t.Error("same lifecycle owner terminal unconfirmed")
			}
		}
		logFile.Close()
	}()
	deadline := time.Now().Add(time.Minute)
	for exec.Command("mountpoint", "-q", s.mount).Run() != nil {
		select {
		case e = <-done:
			terminal = true
			t.Fatal("same owner ended before mount", e)
		case <-ctx.Done():
			t.Fatal("same owner deadline; no replacement")
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("mount observation deadline; no replacement")
		}
	}
	mounted = true
	if len(s.finals) == 0 {
		t.Fatal("retained final proof required")
	}
	old := s.finals[0]
	fd, e = os.Open(filepath.Join(s.mount, old.File))
	if e != nil {
		t.Fatal(e)
	}
	readFD := func() {
		p := make([]byte, old.Final.Identity.Size)
		nr, e := fd.ReadAt(p, 0)
		h := sha256.Sum256(p)
		if e != nil || nr != len(p) || hex.EncodeToString(h[:]) != old.Final.SHA256 {
			t.Fatal("existing final descriptor bytes", e)
		}
	}
	readFD()
	stock, hook, meta := startOwnedStock(t, ctx, scopedProgressFixture{q: q, base: s.base, mnt: s.mount}, cli, name, data)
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
			for _, x := range gcs {
				if x.Plan.InfoHash == meta.InfoHash {
					gc = x
				}
			}
			for _, x := range pts {
				if x.Scoped != nil && x.Scoped.GCPlanSHA256 == gc.PlanSHA256 {
					pt = x
				}
			}
			return nil
		})
		if e != nil {
			t.Fatal("owner evidence invalid; no replay", e)
		}
		if gc.Phase == "blocked" || pt.Phase == "blocked" {
			t.Fatal("owner blocked; preserve unknown evidence")
		}
		if _, e = os.Stat(hook); e == nil && gc.Phase == "complete" && pt.Phase == "complete" && q.gcFence(ctx) == nil {
			break
		}
		log, _ := os.ReadFile(filepath.Join(s.base, "owner.log"))
		if strings.Contains(string(log), "CHUNKFS_OWNER_PURGE_STOPPED") || strings.Contains(string(log), "CHUNKFS_COMPLETION_CLEANUP_STOPPED") {
			t.Fatal("same worker stopped; inspect private log")
		}
		select {
		case e = <-done:
			terminal = true
			t.Fatal("same owner ended during lifecycle", e)
		case <-stock.done:
			t.Fatal("same stock client ended before lifecycle")
		case <-ctx.Done():
			t.Fatal("same lifecycle deadline; no replay")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if int64(gc.Plan.SourceObjects) < sourceObjects || int64(gc.Plan.SourceObjects) > maximumSources {
		t.Fatal("current+retired sources exceed reviewed bounds")
	}
	sourceObjects = int64(gc.Plan.SourceObjects)
	sourceBytes = sourceObjects * s.block
	if gc.OwnedPolicySHA256 != s.gc.SHA256 || gc.Plan.SourceBytes != sourceBytes || len(gc.Plan.Files) != 1 || int64(len(gc.Attempts)) != sourceObjects || pt.Scoped == nil || pt.Scoped.PolicySHA256 != s.purge.SHA256 || int64(pt.Plan.SourceObjects) != sourceObjects || int64(len(pt.Attempts)) != sourceObjects || !reflect.DeepEqual(pt.Plan.Sources, gc.Plan.Files[0].Sources) {
		t.Fatal("future lifecycle exceeded exact source scope")
	}
	for _, attempts := range []map[string]string{gc.Attempts, pt.Attempts} {
		for _, state := range attempts {
			if state != "confirmed" {
				t.Fatal("source attempt not confirmed; never replay")
			}
		}
	}
	if !pt.QuotaObserved || pt.QuotaAfter.AvailableBytes-pt.QuotaBefore.AvailableBytes != sourceBytes {
		t.Fatal("purge quota delta missing; never repeat POST")
	}
	currentGC := ownedLedger(t, q)
	if len(currentGC.Admissions) != s.priorJobs+1 {
		t.Fatal("cumulative GC admissions reset")
	}
	pl, e = q.readOwnerPurgeLedgerLocked()
	if e != nil || len(pl.Admissions) != s.priorJobs+1 {
		t.Fatal("cumulative purge admissions reset", e)
	}
	if !reflect.DeepEqual(currentGC.Admissions[:s.priorJobs], originalGC.Admissions) || !reflect.DeepEqual(pl.Admissions[:s.priorJobs], originalPurge.Admissions) || !reflect.DeepEqual(currentGC.History, originalGC.History) || !reflect.DeepEqual(pl.History, originalPurge.History) || currentGC.PolicySHA256 != originalGC.PolicySHA256 || pl.PolicySHA256 != originalPurge.PolicySHA256 {
		t.Fatal("future job rewrote original cumulative authority")
	}
	readFD()
	fd.Close()
	fd = nil
	assertSealed := func(name string) {
		f, e := os.OpenFile(filepath.Join(s.mount, name), os.O_RDWR, 0)
		if e == nil {
			_, e = f.WriteAt([]byte{0}, 0)
			f.Close()
		}
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("completed final not sealed", e)
		}
	}
	assertSealed(old.File)
	assertSealed(name)
	stock.stop(t)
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
	logFile.Close()
	if mounted {
		t.Fatal("owner mount remained")
	}
	n, b, q, proof = rotatedStockReader(t, s)
	opened = true
	if e = checkGCReviewJournal(ctx, s.gc.Policy.Owned.Scope, s.gc.Journal); e != nil {
		t.Fatal("pending SDK evidence after lifecycle; recover separately", e)
	}
	if e = verifyGCExecutionObjects(ctx, n, &gc, proof, false); e != nil {
		t.Fatal("fresh nil-writer final ID/SHA", e)
	}
	obj := gc.Plan.Files[0].Sources[0]
	for _, source := range gc.Plan.Files[0].Sources {
		obs, e := proof.InspectOwnedPurge(ctx, source.Key, source.Identity, s.gc.Journal)
		if e != nil || !obs.ExpectedAbsent || !obs.CompletionRecorded || obs.PendingRecorded || obs.ExpectedStillActive || obs.ExpectedInTrash {
			t.Fatal("owned exact source permanently absent", e)
		}
	}
	checkTrash()
	for _, f := range s.finals {
		id, e := proof.InspectObject(ctx, f.Final.Key)
		if e != nil || id != f.Final.Identity {
			t.Fatal("original final identity after lifecycle", e)
		}
	}
	for name, source := range sources {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 || r.References[0].Key != source.Key || r.References[0].SHA256 != source.SHA256 {
			t.Fatal("unrelated source refs changed", e)
		}
		id, e := proof.InspectObject(ctx, source.Key)
		if e != nil || id != source.Identity {
			t.Fatal("unrelated source ID changed", e)
		}
		p, e := proof.Get(ctx, source.Key)
		h := sha256.Sum256(p)
		if e != nil || hex.EncodeToString(h[:]) != source.SHA256 {
			t.Fatal("unrelated source whole SHA", e)
		}
	}
	quotaAfter, e := proof.ReadQuota(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 12 && quotaBefore.AvailableBytes-quotaAfter.AvailableBytes != int64(len(data)); i++ {
		select {
		case <-ctx.Done():
			t.Fatal("quota GET deadline")
		case <-time.After(time.Second):
		}
		quotaAfter, e = proof.ReadQuota(ctx)
		if e != nil {
			t.Fatal(e)
		}
	}
	if quotaBefore.AvailableBytes-quotaAfter.AvailableBytes != int64(len(data)) {
		t.Fatal("full cycle net final quota not observed; no POST repeat")
	}
	before, e := gcEvidenceDigest(filepath.Dir(s.gc.Policy.Owned.State))
	if e != nil {
		t.Fatal(e)
	}
	wg := &completionCleanupWorker{cfg: s.gc, proof: proof, done: map[string]bool{}}
	wp := &completionOwnerPurgeWorker{cfg: s.purge, proof: proof, done: map[string]bool{}}
	if e = wg.ready(ctx, n, q); e != nil {
		t.Fatal("completed source consumer without writer", e)
	}
	if e = wp.ready(ctx, n, q); e != nil {
		t.Fatal("completed purge consumer without writer", e)
	}
	after, e := gcEvidenceDigest(filepath.Dir(s.gc.Policy.Owned.State))
	if e != nil || after != before {
		t.Fatal("completed repeat rewrote evidence", e)
	}
	for file, want := range originalRecords {
		got, e := rotationFileSHA(file)
		if errors.Is(e, os.ErrNotExist) && filepath.Dir(file) == q.dir && filepath.Ext(file) == ".job" {
			got, e = rotationFileSHA(filepath.Join(q.dir, "history", filepath.Base(file)))
		}
		if e != nil || got != want {
			t.Fatal("original receipt/manifest bytes changed", e)
		}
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
	h := sha256.Sum256(data)
	expected[name] = hex.EncodeToString(h[:])
	for _, name := range s.sourceNames {
		h := sha256.Sum256(bytes.Repeat([]byte{91}, 4096))
		if name == "during-gc.bin" {
			h = sha256.Sum256(bytes.Repeat([]byte{73}, 4096))
		}
		logicalSHA := hex.EncodeToString(h[:])
		if original, exists := expected[name]; exists && original != logicalSHA {
			t.Fatal("protected fixture SHA differs from original final review")
		}
		expected[name] = logicalSHA
	}
	for name, want := range expected {
		p, e := os.ReadFile(filepath.Join(s.mount, name))
		h := sha256.Sum256(p)
		if e != nil || hex.EncodeToString(h[:]) != want {
			t.Fatal("cold kernel whole-file SHA", e)
		}
		f, e := os.OpenFile(filepath.Join(s.mount, name), os.O_WRONLY, 0)
		if f != nil {
			f.Close()
		}
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("cold kernel not RO", e)
		}
	}
	if e = completionCrashWrite(filepath.Join(s.base, "result.json"), map[string]any{"future_infohash": meta.InfoHash, "source": obj, "sources": gc.Plan.Files[0].Sources, "source_objects": sourceObjects, "source_bytes": sourceBytes, "file_bytes": len(data), "gc": gc, "purge": pt, "final": gc.Plan.Files[0].Final, "gc_phase": gc.Phase, "purge_phase": pt.Phase, "same_owner_terminal": terminal, "actual_cli": s.live, "ordinary_finals_preserved": len(s.finals), "owned_old_trash_preserved": len(s.trash), "active_source_refs_preserved": len(sources), "cold_files": len(expected), "cold_writer": false, "completed_evidence_unchanged": true, "purge_quota_delta": pt.QuotaAfter.AvailableBytes - pt.QuotaBefore.AvailableBytes, "net_available_delta": quotaAfter.AvailableBytes - quotaBefore.AvailableBytes, "ledger": b.Stats()}); e != nil {
		t.Fatal(e)
	}
	t.Logf("ROTATED_STOCK_UNINTERRUPTED_FINAL_GC_PURGE_COLD_PASS source_objects=%d source_bytes=%d cold_files=%d prior_jobs=%d ledger=%d", sourceObjects, sourceBytes, len(expected), s.priorJobs, b.Stats().ReservedBytes)
}
