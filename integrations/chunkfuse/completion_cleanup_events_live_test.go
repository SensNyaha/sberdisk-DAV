//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// The actual production producer is local-only. Real provider observations
// below use a nil-writer SDK adapter: metadata GETs, no payload or mutations.
func TestCompletionCleanupEventsRealRetainedQueue(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_CLEANUP_EVENTS_AUDIT") != "1" {
		t.Skip("explicit retained queue local-outbox/provider-GET audit")
	}
	const base = "/data/completion-gc-prepare"
	p, err := readApprovedPurgePlan(filepath.Join(base, "purge-plans", "initial.json"), os.Getenv("SBERDISK_APPROVED_PURGE_PLAN_SHA256"))
	if err != nil || !regexp.MustCompile(`^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`).MatchString(p.Scope) || p.SourceObjects != 4 || p.FinalBytes != 184021 {
		t.Fatal("exact retained completed-purge scope required", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	q, err := openCompletionQueue(p.Queue)
	if err != nil {
		t.Fatal(err)
	}
	_, beforeQueue, err := q.reviewJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cli := os.Getenv("SBERDISK_COMPLETION_CLI")
	if !filepath.IsAbs(cli) {
		t.Fatal("immutable current CLI required")
	}
	args := []string{"-action", "reconcile-cleanup-events", "-completion-queue", p.Queue}
	if out, err := exec.CommandContext(ctx, cli, args...).CombinedOutput(); err != nil {
		t.Fatalf("actual local-only reconciliation failed: %v %s", err, out)
	}
	var first map[string]string
	err = q.locked(ctx, func() error {
		jobs, _, err := q.reviewJobsLocked()
		if err != nil || len(jobs) != 2 {
			return errNSInvalid
		}
		first = map[string]string{}
		for _, j := range jobs {
			e, err := readCleanupEvent(filepath.Join(q.dir, cleanupEventName(j.InfoHash)))
			want, er := q.cleanupEventLocked(j)
			if err != nil || er != nil || e != want {
				return errNSInvalid
			}
			raw, err := os.ReadFile(filepath.Join(q.dir, cleanupEventName(j.InfoHash)))
			if err != nil {
				return err
			}
			h := sha256.Sum256(raw)
			first[j.InfoHash] = hex.EncodeToString(h[:])
		}
		return nil
	})
	if err != nil {
		t.Fatal("exact completed-job event proof unavailable", err)
	}
	if out, err := exec.CommandContext(ctx, cli, args...).CombinedOutput(); err != nil {
		t.Fatalf("actual idempotent producer failed: %v %s", err, out)
	}
	for hash, digest := range first {
		raw, err := os.ReadFile(filepath.Join(q.dir, cleanupEventName(hash)))
		h := sha256.Sum256(raw)
		if err != nil || hex.EncodeToString(h[:]) != digest {
			t.Fatal("duplicate producer rewrote immutable event")
		}
	}
	_, afterQueue, err := q.reviewJobs(ctx)
	if err != nil || beforeQueue != afterQueue {
		t.Fatal("local producer changed original binding/jobs", err)
	}
	out, err := exec.CommandContext(ctx, cli, "-action", "completion-status", "-completion-queue", p.Queue).CombinedOutput()
	var counts map[string]int
	if err != nil || json.Unmarshal(out, &counts) != nil || counts["cleanup_review_events"] != 2 || counts["complete"] != 2 || strings.Contains(string(out), p.Scope) || strings.Contains(string(out), p.QueueID) {
		t.Fatal("safe aggregate outbox status unavailable", err)
	}
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, nil, p.Scope, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := chunkfs.NewTransferBudget(adapter, p.State, p.Scope, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	initial := budget.Stats().ReservedBytes
	if initial != 4902294 {
		t.Fatal("original unreset payload ledger required")
	}
	for _, c := range p.Contexts {
		for _, f := range c.Files {
			id, err := budget.InspectObject(ctx, f.Final.Key)
			if err != nil || id != f.Final.Identity {
				t.Fatal("ordinary final provider identity changed", err)
			}
		}
	}
	for _, s := range p.Sources {
		obs, err := budget.InspectOwnedPurge(ctx, s.Key, s.Identity, filepath.Join(base, "journal"))
		if err != nil || !obs.ExpectedAbsent || !obs.CompletionRecorded || obs.PendingRecorded {
			t.Fatal("retained completed purge proof changed", err)
		}
	}
	if budget.Stats().ReservedBytes != initial {
		t.Fatal("metadata audit consumed payload or reset ledger")
	}
	if err = completionCrashWrite(filepath.Join(base, "cleanup-events-audit-result.json"), map[string]any{"local_events": 2, "completed_jobs_unchanged": true, "duplicate_events_unchanged": true, "final_identities": 3, "owned_purged_ids_observed_absent": 4, "writer": false, "cloud_mutations": 0, "payload_bytes": 0, "ledger_reserved": initial, "deletion_authorized_by_event": false}); err != nil {
		t.Fatal(err)
	}
	t.Log("ACTUAL_LOCAL_OUTBOX_REPLAY_REAL_METADATA_GET_ONLY_NO_PAYLOAD_NO_MUTATION_PASS events=2")
}
