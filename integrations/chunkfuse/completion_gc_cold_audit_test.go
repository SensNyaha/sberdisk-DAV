//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Independent post-cleanup verifier. It cannot create an SDK writer, delete,
// purge or replay a request. The approved private review is mounted read-only.
func TestGCApprovedCleanupRealColdAudit(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_GC_COLD_AUDIT") != "1" {
		t.Skip("explicit retained GC result GET-only audit")
	}
	auditApprovedCleanupCold(t, false)
}

func TestPurgeApprovedCleanupRealColdAudit(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_PURGE_COLD_AUDIT") != "1" {
		t.Skip("explicit approved purge result GET-only audit")
	}
	auditApprovedCleanupCold(t, true)
}

func auditApprovedCleanupCold(t *testing.T, purged bool) {
	t.Helper()
	// Establish test logging/timezone before any FUSE callback can log. The
	// retained first audit hung with logger time.Local initialization on the
	// handler stack; do not confuse that failed bootstrap with a GC replay.
	log.Print("CHUNKFS_GC_COLD_READONLY_AUDIT_START")
	raw, err := os.ReadFile("/approval/review.json")
	sha := sha256.Sum256(raw)
	if err != nil || !validGCSHA(os.Getenv("SBERDISK_APPROVED_GC_REVIEW_SHA256")) || hex.EncodeToString(sha[:]) != os.Getenv("SBERDISK_APPROVED_GC_REVIEW_SHA256") {
		t.Fatal("exact approved private review required")
	}
	var approved struct {
		Root  string `json:"root"`
		Plans []struct {
			SHA  string `json:"plan_sha256"`
			File string `json:"container_plan_file"`
		} `json:"plans"`
	}
	if json.Unmarshal(raw, &approved) != nil || len(approved.Plans) != 2 || !regexp.MustCompile(`^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`).MatchString(approved.Root) {
		t.Fatal("bounded approved scope required")
	}
	const base = "/data/completion-gc-prepare"
	state, queue, mnt, journal := filepath.Join(base, "state"), filepath.Join(base, "queue"), filepath.Join(base, "mnt"), filepath.Join(base, "journal")
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal("read-only client unavailable")
	}
	a, err := chunkfs.NewSberDiskAdapter(c, nil, approved.Root, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := chunkfs.NewTransferBudget(a, state, approved.Root, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	initial := budget.Stats()
	before, err := gcEvidenceDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	n, err := openNamespaceForReview(state, budget, 65536, 131072, 262144, 1<<20, true, completionCrashPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if len(n.volumes) != 3 {
		t.Fatal("approved three-file volume inventory changed")
	}
	q, err := openCompletionQueue(queue)
	if err != nil || q.prepare(ctx, n, mnt) != nil || q.gcFence(ctx) != nil {
		t.Fatal("completed queue binding/fence unavailable")
	}
	if err = checkGCReviewJournal(ctx, approved.Root, journal); err != nil {
		t.Fatal("SDK quarantine remains")
	}
	purgedSources := map[string]completionGCObject{}
	if purged {
		p, e := readApprovedPurgePlan(filepath.Join(base, "purge-plans", "initial.json"), os.Getenv("SBERDISK_APPROVED_PURGE_PLAN_SHA256"))
		if e != nil || p.Scope != approved.Root || p.SourceObjects != 4 || p.SourceBytes != 262144 || p.FinalBytes != 184021 {
			t.Fatal("exact four-ID purge review unavailable", e)
		}
		tx, e := q.readPurgeTx(os.Getenv("SBERDISK_APPROVED_PURGE_PLAN_SHA256"))
		if e != nil || tx.Phase != "complete" || len(tx.Attempts) != 4 {
			t.Fatal("complete purge transaction unavailable", e)
		}
		purgedSources = p.sourceMap()
	}
	if err = q.locked(ctx, func() error {
		txs, err := q.gcReceiptsLocked()
		if err != nil || len(txs) != 2 {
			return errNSInvalid
		}
		for _, tx := range txs {
			if tx.Phase != "complete" {
				return errNSInvalid
			}
		}
		return nil
	}); err != nil {
		t.Fatal("two complete transactions required")
	}
	proof, err := chunkfs.NewNetworkStore(budget, n.networkBudget, 65536)
	if err != nil {
		t.Fatal(err)
	}
	originals := map[string][]byte{}
	seen := map[int64]bool{}
	var finalBytes int64
	for _, reviewed := range approved.Plans {
		if !containedPath(reviewed.File, filepath.Join(base, "gc-plans")) {
			t.Fatal("original plan outside private review directory")
		}
		p, err := readApprovedGCPlan(reviewed.File, reviewed.SHA)
		if err != nil || p.Scope != approved.Root || p.SourceObjects != 2 {
			t.Fatal("original approved plan unavailable")
		}
		for _, f := range p.Files {
			v, id, err := n.completionVolume(f.File)
			if err != nil || id != f.ID {
				t.Fatal("approved final path changed")
			}
			r, err := v.InspectReferences()
			if err != nil || r.Pending != nil || r.DirtyBytes != 0 || len(r.References) != 0 || r.Final == nil || !r.Final.Verified || !r.Final.Pruning || !r.Final.GCDone {
				t.Fatal("final-only volume state not complete")
			}
			seed, err := os.ReadFile(filepath.Join(base, "seed", f.File))
			h := sha256.Sum256(seed)
			if err != nil || int64(len(seed)) != f.Final.Identity.Size || hex.EncodeToString(h[:]) != f.Final.SHA256 || len(seed) > 1<<20 {
				t.Fatal("independent original disagrees with approved final")
			}
			actual, err := reviewGCObject(ctx, proof, approved.Root, "sberdisk", f.Final.Key, f.Final.Identity.Size, f.Final.SHA256, func(_ chunkfs.ObjectIdentity) (int64, string, error) {
				stream, err := proof.OpenFinal(ctx, f.Final.Key)
				if err != nil {
					return 0, "", err
				}
				h := sha256.New()
				n, err := io.Copy(h, io.LimitReader(stream, f.Final.Identity.Size+1))
				return n, hex.EncodeToString(h.Sum(nil)), errors.Join(err, stream.Close())
			})
			if err != nil || actual != f.Final {
				t.Fatal("ordinary final ID/bytes/SHA changed")
			}
			originals[f.File] = seed
			finalBytes += int64(len(seed))
			for _, source := range f.Sources {
				if source.Identity.Size != 65536 || source.Identity.ID <= 0 || seen[source.Identity.ID] {
					t.Fatal("approved source inventory changed")
				}
				seen[source.Identity.ID] = true
				if purged {
					if purgedSources[source.Key] != source {
						t.Fatal("purge plan changed originally approved source identity")
					}
					obs, e := c.InspectOwnedTrashPurge(ctx, approved.Root, journal, approved.Root+"/"+source.Key, source.Identity.ID, source.Identity.Size)
					if e != nil || !obs.ExpectedAbsent || !obs.AttemptRecorded || !obs.CompletionRecorded || obs.PendingRecorded || obs.ExpectedStillActive || obs.ExpectedInTrash || obs.PathReused {
						t.Fatal("exact owned purged source absence/receipt not independently proven", e)
					}
				} else {
					obs, err := c.InspectOwnedSoftDelete(ctx, approved.Root, journal, approved.Root+"/"+source.Key, source.Identity.ID, source.Identity.Size)
					if err != nil || !obs.ExpectedInTrash || obs.ExpectedStillActive || obs.PathReused {
						t.Fatal("exact owned source not independently proven in trash")
					}
				}
			}
		}
	}
	if len(seen) != 4 || len(originals) != 3 || finalBytes != 184021 {
		t.Fatal("full approved source/final scope not verified")
	}
	t.Logf("ORDINARY_FINAL_IDS_SHA_AND_FOUR_EXACT_OWNED_SOURCES_VERIFIED purged=%t", purged)
	n.close()
	done := make(chan error, 1)
	go func() {
		done <- runMultiMountWithCompletion(mnt, state, budget, 65536, 131072, 262144, 1<<20, true, queue, completionCrashPolicy())
	}()
	ready := false
	for i := 0; i < 200; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			ready = true
			break
		}
		select {
		case <-done:
			t.Fatal("cold RO mount ended before readiness")
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		t.Fatal("same cold RO mount unavailable; no replacement")
	}
	unmount := func() {
		if !ready {
			return
		}
		if exec.Command("fusermount3", "-u", mnt).Run() != nil {
			t.Fatal("cold RO unmount failed")
		}
		select {
		case err := <-done:
			ready = false
			if err != nil {
				t.Fatal("cold RO owner failed")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("cold RO owner terminal state unknown")
		}
	}
	defer unmount()
	for file, want := range originals {
		got, err := os.ReadFile(filepath.Join(mnt, file))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("cold kernel final-only bytes differ")
		}
		fd, err := os.OpenFile(filepath.Join(mnt, file), os.O_RDWR, 0)
		if fd != nil {
			fd.Close()
		}
		if !errors.Is(err, syscall.EROFS) {
			t.Fatal("kernel read-only guard failed")
		}
	}
	unmount()
	after, err := gcEvidenceDigest(base)
	if err != nil || after != before {
		t.Fatal("GET-only audit changed durable evidence")
	}
	quota, err := a.ReadQuota(ctx)
	if err != nil {
		t.Fatal("post-cleanup quota GET failed")
	}
	stats := budget.Stats()
	output, trash, absent := "gc-cold-audit-result.json", len(seen), 0
	if purged {
		output, trash, absent = "purge-cold-audit-result.json", 0, len(seen)
	}
	if err = completionCrashWrite(filepath.Join(base, output), map[string]any{"files": 3, "final_bytes": finalBytes, "owned_trash_objects": trash, "owned_purged_objects": absent, "source_refs": 0, "kernel_final_only_cold_read": true, "kernel_erofs": true, "ordinary_id_sha_verified": true, "evidence_unchanged": true, "writer": false, "mutations": 0, "purge": false, "ledger_before": initial.ReservedBytes, "ledger_after": stats.ReservedBytes, "quota_available": quota.AvailableBytes}); err != nil {
		t.Fatal(err)
	}
	t.Logf("APPROVED_CLEANUP_COLD_RO_FINALS_AND_EXACT_OWNED_SOURCES_PASS files=3 final_bytes=%d trash_objects=%d purged_objects=%d source_refs=0 ledger=%d->%d", finalBytes, trash, absent, initial.ReservedBytes, stats.ReservedBytes)
}
