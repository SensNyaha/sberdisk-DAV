//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type ownerPurgeLiveReview struct {
	Version             int
	GCPlanSHA256        string
	Source, Final       completionGCObject
	OldFinals, OldTrash []completionGCObject
}

func ownerPurgeLiveReader(t *testing.T, c *sdk.Client, p completionOwnerPurgePolicy) (*namespace, *chunkfs.TransferBudget, *completionQueue, *chunkfs.NetworkStore) {
	t.Helper()
	a, e := chunkfs.NewSberDiskAdapter(c, nil, p.Owned.Scope, 65536, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	b, e := chunkfs.NewTransferBudget(a, p.Owned.State, p.Owned.Scope, 5_000_000, 65536, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	n, e := openNamespaceForReview(p.Owned.State, b, 65536, 131072, 262144, 1<<20, true, completionCrashPolicy())
	if e != nil {
		b.Close()
		t.Fatal(e)
	}
	q, e := openCompletionQueue(p.Owned.Queue)
	if e != nil {
		n.close()
		b.Close()
		t.Fatal(e)
	}
	if e = q.prepare(context.Background(), n, "/data/completion-gc-prepare/mnt"); e != nil {
		n.close()
		b.Close()
		t.Fatal(e)
	}
	proof, e := chunkfs.NewNetworkStore(b, n.networkBudget, 65536)
	if e != nil {
		n.close()
		b.Close()
		t.Fatal(e)
	}
	return n, b, q, proof
}

func TestOwnerPurgeRealProductionCLIAndColdQuota(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_OWNER_PURGE") != "1" {
		t.Skip("explicit bounded permanent owned purge")
	}
	if os.Getenv("SBERDISK_APPROVE_TRASH_PURGE") != "1" || os.Getenv("SBERDISK_APPROVE_LIVE_CLEANUP") != "1" {
		t.Fatal("independent irreversible purge authority required")
	}
	file, sha := os.Getenv("SBERDISK_OWNER_PURGE_POLICY"), os.Getenv("SBERDISK_OWNER_PURGE_POLICY_SHA256")
	p, e := readOwnerPurgePolicy(file, sha)
	if e != nil {
		t.Fatal("private purge policy", e)
	}
	const base = "/data/completion-gc-prepare"
	if p.Owned.State != base+"/state" || p.Owned.Queue != base+"/queue" || p.Owned.MaxJobs != 1 || p.Owned.MaxSourceObjects != 1 || p.Owned.MaxSourceBytes != 65536 {
		t.Fatal("exact one-source fixture cap required")
	}
	var review ownerPurgeLiveReview
	if e = completionRead(os.Getenv("SBERDISK_OWNER_PURGE_REVIEW"), &review); e != nil || review.Version != 1 || len(review.OldFinals) != 4 || len(review.OldTrash) != 4 || review.Source.Identity.Size != 65536 || review.Final.Identity.Size != 4096 {
		t.Fatal("exact retained ID review required", e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	c, e := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	if e = c.ProfileReachable(ctx); e != nil {
		t.Fatal("verified-TLS auth before writer", e)
	}
	n, b, q, proof := ownerPurgeLiveReader(t, c, p)
	open := true
	t.Cleanup(func() {
		if open {
			n.close()
			b.Close()
		}
	})
	if b.Stats().ReservedBytes != 4_743_676 {
		t.Fatal("original ledger changed; no replay")
	}
	if _, e = os.Lstat(filepath.Join(q.dir, ownerPurgeLedgerName)); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("one-use purge policy already installed; inspect without replay")
	}
	var gc completionGCTx
	if e = q.locked(ctx, func() error {
		var e error
		gc, e = q.ownerPurgeGCInputLocked(review.GCPlanSHA256, p.GCPolicySHA256)
		return e
	}); e != nil || gc.Plan.SourceObjects != 1 || len(gc.Plan.Files) != 1 || gc.sources()[review.Source.Key] != review.Source || gc.Plan.Files[0].Final != review.Final {
		t.Fatal("review differs from durable owned GC", e)
	}
	if e = verifyOwnedGCOrigins(gc, base+"/journal"); e != nil {
		t.Fatal(e)
	}
	if e = verifyGCExecutionObjects(ctx, n, &gc, proof, false); e != nil {
		t.Fatal("independent selected final ID/SHA before purge", e)
	}
	checkTrash := func(objects []completionGCObject) {
		for _, s := range objects {
			obs, e := proof.InspectOwnedPurge(ctx, s.Key, s.Identity, base+"/journal")
			if e != nil || !obs.ExpectedInTrash || obs.ExpectedStillActive || obs.AttemptRecorded || obs.PendingRecorded || obs.CompletionRecorded {
				t.Fatal("exact owned Trash changed; no replay", e)
			}
		}
	}
	checkTrash(append([]completionGCObject{review.Source}, review.OldTrash...))
	for _, f := range review.OldFinals {
		id, e := proof.InspectObject(ctx, f.Key)
		if e != nil || id != f.Identity {
			t.Fatal("original final ID before purge", e)
		}
	}
	preserved := map[string]completionGCObject{}
	for _, name := range []string{"during-gc.bin", "owned-source-canary.bin"} {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 {
			t.Fatal("unrelated source references", e)
		}
		s := r.References[0]
		id, e := proof.InspectObject(ctx, s.Key)
		if e != nil || id.ID <= 0 || id.Size != 65536 {
			t.Fatal(e)
		}
		preserved[name] = completionGCObject{Key: s.Key, SHA256: s.SHA256, Identity: id}
	}
	quotaBefore, e := proof.ReadQuota(ctx)
	if e != nil {
		t.Fatal(e)
	}
	n.close()
	if e = b.Close(); e != nil {
		t.Fatal(e)
	}
	open = false
	cli := currentCompletionCLI(t, true)
	args := []string{"-backend", "sberdisk", "-action", "mount", "-multi", "-state", p.Owned.State, "-completion-queue", p.Owned.Queue, "-mountpoint", base + "/mnt", "-sandbox-root", p.Owned.Scope, "-sdk-journal-dir", base + "/journal", "-token-file", "/run/sberdisk/token.json", "-block-bytes", "65536", "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", "1048576", "-max-live-transfer-bytes", "5000000", "-completion-purge-policy", file, "-completion-purge-policy-sha256", sha, "-approve-trash-purge", "-approve-live-cleanup", "-approve-live-writes"}
	logFile, e := os.OpenFile(base+"/owner-purge-cli.log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal("one-use CLI log exists", e)
	}
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if e = cmd.Start(); e != nil {
		logFile.Close()
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	terminal := false
	var fd *os.File
	t.Cleanup(func() {
		if fd != nil {
			fd.Close()
		}
		if !terminal {
			_ = exec.Command("fusermount3", "-u", base+"/mnt").Run()
			select {
			case <-done:
				terminal = true
			case <-time.After(20 * time.Second):
				t.Error("same CLI terminal unconfirmed")
			}
		}
		_ = logFile.Close()
	})
	mountDeadline := time.Now().Add(time.Minute)
	for exec.Command("mountpoint", "-q", base+"/mnt").Run() != nil {
		select {
		case e = <-done:
			terminal = true
			t.Fatal("same production CLI ended before mount; inspect private log", e)
		case <-ctx.Done():
			t.Fatal("same CLI deadline; no replacement")
		case <-time.After(100 * time.Millisecond):
		}
		if time.Now().After(mountDeadline) {
			t.Fatal("same CLI mount observation deadline; no replacement")
		}
	}
	fd, e = os.Open(filepath.Join(base, "mnt", gc.Plan.Files[0].File))
	if e != nil {
		t.Fatal(e)
	}
	readFD := func() {
		data := make([]byte, 4096)
		nr, e := fd.ReadAt(data, 0)
		h := sha256.Sum256(data)
		if e != nil || nr != 4096 || hex.EncodeToString(h[:]) != review.Final.SHA256 {
			t.Fatal("open descriptor final bytes", e)
		}
	}
	readFD()
	var tx completionPurgeTx
	for {
		e = q.locked(ctx, func() error {
			all, e := q.purgeReceiptsLocked()
			if e != nil {
				return e
			}
			if len(all) == 0 {
				return errNSBusy
			}
			if len(all) != 1 {
				return errNSInvalid
			}
			tx = all[0]
			return nil
		})
		if e == nil && tx.Phase == "complete" && q.gcFence(ctx) == nil {
			break
		}
		content, _ := os.ReadFile(base + "/owner-purge-cli.log")
		if strings.Contains(string(content), "CHUNKFS_OWNER_PURGE_STOPPED") {
			t.Fatal("same owner stopped; retain policy/intent and inspect private log")
		}
		select {
		case e = <-done:
			terminal = true
			t.Fatal("same CLI ended before purge", e)
		case <-ctx.Done():
			t.Fatal("same CLI deadline; no replay")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if tx.Scoped == nil || tx.Scoped.PolicySHA256 != sha || tx.Scoped.GCPlanSHA256 != review.GCPlanSHA256 || tx.Plan.SourceObjects != 1 || len(tx.Attempts) != 1 || tx.Plan.Sources[0] != review.Source {
		t.Fatal("unexpected permanent purge scope")
	}
	readFD()
	fd.Close()
	fd = nil
	rw, e := os.OpenFile(filepath.Join(base, "mnt", gc.Plan.Files[0].File), os.O_RDWR, 0)
	if e != nil {
		t.Fatal(e)
	}
	_, e = rw.WriteAt([]byte{0}, 0)
	rw.Close()
	if !errors.Is(e, syscall.EROFS) {
		t.Fatal("selected final lost seal", e)
	}
	if e = exec.Command("fusermount3", "-u", base+"/mnt").Run(); e != nil {
		t.Fatal(e)
	}
	select {
	case e = <-done:
		terminal = true
		if e != nil {
			t.Fatal("same CLI exit", e)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("same CLI terminal unconfirmed")
	}
	logFile.Close()
	n, b, q, proof = ownerPurgeLiveReader(t, c, p)
	open = true
	if e = q.gcFence(ctx); e != nil {
		t.Fatal(e)
	}
	if e = verifyGCExecutionObjects(ctx, n, &gc, proof, false); e != nil {
		t.Fatal("fresh nil-writer final ID/SHA", e)
	}
	obs, e := proof.InspectOwnedPurge(ctx, review.Source.Key, review.Source.Identity, base+"/journal")
	if e != nil || !obs.ExpectedAbsent || !obs.CompletionRecorded || obs.PendingRecorded || obs.ExpectedInTrash || obs.ExpectedStillActive {
		t.Fatal("exact purge absence/receipt proof", e)
	}
	checkTrash(review.OldTrash)
	for _, f := range review.OldFinals {
		id, e := proof.InspectObject(ctx, f.Key)
		if e != nil || id != f.Identity {
			t.Fatal("original final ID after purge", e)
		}
	}
	for name, s := range preserved {
		v, _, e := n.completionVolume(name)
		if e != nil {
			t.Fatal(e)
		}
		r, e := v.InspectReferences()
		if e != nil || len(r.References) != 1 || r.References[0].Key != s.Key || r.References[0].SHA256 != s.SHA256 {
			t.Fatal("unrelated reference changed", e)
		}
		id, e := proof.InspectObject(ctx, s.Key)
		if e != nil || id != s.Identity {
			t.Fatal("unrelated ID changed", e)
		}
		data, e := proof.Get(ctx, s.Key)
		h := sha256.Sum256(data)
		if e != nil || hex.EncodeToString(h[:]) != s.SHA256 {
			t.Fatal("unrelated source whole SHA", e)
		}
	}
	quotaAfter, e := proof.ReadQuota(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 12 && quotaAfter.AvailableBytes-quotaBefore.AvailableBytes != 65536; i++ {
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
	if quotaAfter.AvailableBytes-quotaBefore.AvailableBytes != 65536 {
		t.Fatal("quota delta not independently observed; never repeat purge")
	}
	before, e := gcEvidenceDigest(base)
	if e != nil {
		t.Fatal(e)
	}
	w := &completionOwnerPurgeWorker{cfg: completionOwnerPurgeConfig{Policy: p, SHA256: sha, Journal: base + "/journal"}, proof: proof, done: map[string]bool{}}
	if e = w.ready(ctx, n, q); e != nil || w.completed.Load() != 1 {
		t.Fatal("nil-writer completed consumer", e)
	}
	after, e := gcEvidenceDigest(base)
	if e != nil || after != before {
		t.Fatal("completed consumer rewrote evidence", e)
	}
	ro, e := fs.Mount(base+"/mnt", &treeDir{ns: n, id: nsRoot}, &fs.Options{MountOptions: fuse.MountOptions{Options: []string{"ro"}}})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := ro.Unmount(); e != nil {
			t.Error(e)
		}
		ro.Wait()
	}()
	data, e := os.ReadFile(filepath.Join(base, "mnt", gc.Plan.Files[0].File))
	h := sha256.Sum256(data)
	if e != nil || hex.EncodeToString(h[:]) != review.Final.SHA256 {
		t.Fatal("cold kernel whole final SHA", e)
	}
	wr, e := os.OpenFile(filepath.Join(base, "mnt", gc.Plan.Files[0].File), os.O_WRONLY, 0)
	if wr != nil {
		wr.Close()
	}
	if !errors.Is(e, syscall.EROFS) {
		t.Fatal("cold kernel not RO", e)
	}
	if e = completionCrashWrite(base+"/owner-purge-live-result.json", map[string]any{"policy_sha256": sha, "source": review.Source, "final": review.Final, "phase": tx.Phase, "confirmed_attempts": len(tx.Attempts), "actual_production_cli": true, "same_cli_terminal": terminal, "old_trash_preserved": 4, "old_final_ids_preserved": 4, "unrelated_source_id_sha_preserved": 2, "observed_available_delta": quotaAfter.AvailableBytes - quotaBefore.AvailableBytes, "completed_evidence_unchanged": true, "cold_writer": false, "ledger_after": b.Stats().ReservedBytes}); e != nil {
		t.Fatal(e)
	}
	t.Logf("OWNER_PURGE_REAL_CLI_QUOTA_COLD_PASS sources=1 bytes=65536 quota_delta=65536 old_trash=4 old_finals=4 unrelated_sources=2 ledger=%d", b.Stats().ReservedBytes)
}
