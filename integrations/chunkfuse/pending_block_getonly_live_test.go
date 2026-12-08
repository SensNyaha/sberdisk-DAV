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
	"regexp"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// TestFresh512PendingBlockGETOnlyAudit inspects the one immutable object whose
// upload outcome was uncertain. It has no SDK writer and never opens the
// completion queue for mutation or retries the upload.
func TestFresh512PendingBlockGETOnlyAudit(t *testing.T) {
	if os.Getenv("SBERDISK_FRESH512_PENDING_GETONLY_AUDIT") != "1" {
		t.Skip("explicit one-use GET-only pending block audit")
	}
	const (
		root        = "/_go_sberdisk_rwtest_v145large_ee9a0999fa1747f1"
		parent      = "/var/lib/sberdav-v1-large-fresh512-ee9a0999fa1747f1"
		key         = "chunkfs/0c33a487e788a9c7914e7ba1383a04b4/block-000000000060-gen-00000000000000002942"
		wantSHA     = "bcdb28e132582ed94ca166c89557293a1fc53b14a0eb8dc98756bd6073467580"
		manifestSHA = "6fa5f8e87e3c294aab7d9c66a8f0f94e8ff2e5a590a4afd80869b6c6f990b324"
		pendingSHA  = "1b4e2a08a5ff4de2655878a034c3eedfdcacda44c49179b81795ca96c1cf4584"
		blockBytes  = int64(2 << 20)
		ledgerCap   = int64(12_000_000_000)
		maxFinal    = int64(512 << 20)
	)
	if os.Getenv("SBERDISK_LIVE_TEST_ROOT") != root || os.Getenv("SBERDISK_LARGE_STOCK_PARENT") != parent ||
		os.Getenv("SBERDISK_LARGE_STOCK_TOKEN") != "/run/sberdav-credentials/token.json" ||
		os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "" {
		t.Fatal("exact read-only audit environment required")
	}
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v145large_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact disposable scope required")
	}
	base := filepath.Join(parent, "large-ordinary")
	state, journal := filepath.Join(base, "state"), filepath.Join(base, "journal")
	manifestPath := filepath.Join(base, "state", "volumes", "d51f5f53323755144a61c46a9b48a4ec", "manifest.json")
	pendingPath := filepath.Join(journal, "2223c6fd2efcd1725f91d0828c046ec7f65148e88ed3c0a582710a6d62e830a5.pending")
	auditDir := filepath.Join(base, "pending-getonly-audit-v2")
	if _, err := os.Lstat(auditDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("one-use audit directory must be absent; no replay", err)
	}
	if exec.Command("mountpoint", "-q", filepath.Join(base, "mnt")).Run() == nil {
		t.Fatal("failed actor mount must remain absent")
	}
	if stockSHA256(t, manifestPath, 8<<20) != manifestSHA || stockSHA256(t, pendingPath, 4096) != pendingSHA {
		t.Fatal("manifest or pending marker differs from the pinned checkpoint")
	}
	marker, err := sdk.ReadSandboxPendingUpload(root, journal, root+"/"+key)
	if err != nil || marker.Version != 2 || marker.ExpectedSize != blockBytes || marker.SourceSHA256 != wantSHA ||
		marker.PathDigest != "2223c6fd2efcd1725f91d0828c046ec7f65148e88ed3c0a582710a6d62e830a5" {
		t.Fatal("exact pending marker proof unavailable", err)
	}
	var before struct {
		Version       int
		Scope         string
		MaximumBytes  int64
		ReservedBytes int64
		AttemptedOps  uint64
	}
	ledgerPath := filepath.Join(state, "transfer-budget.json")
	if completionRead(ledgerPath, &before) != nil || before.Version != 1 || before.Scope != root ||
		before.MaximumBytes != ledgerCap || before.ReservedBytes != 1_038_090_240 || before.AttemptedOps != 495 {
		t.Fatal("cumulative transfer ledger differs from pinned pre-audit state")
	}
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdav-credentials/token.json"})
	if err != nil {
		t.Fatal("create read-only SDK client", err)
	}
	store, err := chunkfs.NewSberDiskPublicationAdapter(client, nil, root, journal, blockBytes, maxFinal)
	if err != nil {
		t.Fatal("create nil-writer scoped adapter", err)
	}
	budget, err := chunkfs.NewTransferBudget(store, state, root, ledgerCap, blockBytes, maxFinal)
	if err != nil {
		t.Fatal("open existing cumulative ledger", err)
	}
	if err := os.Mkdir(auditDir, 0700); err != nil {
		budget.Close()
		t.Fatal("one-use audit directory must be absent; no replay", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	data, getErr := budget.Get(ctx, key)
	closeErr := budget.Close()
	if sdk.IsStatus(getErr, 404) && closeErr == nil {
		var after struct {
			Version       int
			Scope         string
			MaximumBytes  int64
			ReservedBytes int64
			AttemptedOps  uint64
		}
		if completionRead(ledgerPath, &after) != nil || after.Scope != root || after.ReservedBytes != before.ReservedBytes+blockBytes ||
			after.AttemptedOps != before.AttemptedOps+1 || stockSHA256(t, manifestPath, 8<<20) != manifestSHA ||
			stockSHA256(t, pendingPath, 4096) != pendingSHA {
			t.Fatal("404 observation changed checkpoint or did not persist its exact conservative reservation")
		}
		t.Logf("FRESH512_PENDING_GETONLY_AUDIT_PASS outcome=not_found size=%d expected_sha256=%s ledger=%d/%d ops=%d->%d writer=false mutations=0 pending_preserved=true payload_received=0", blockBytes, wantSHA, after.ReservedBytes, after.MaximumBytes, before.AttemptedOps, after.AttemptedOps)
		return
	}
	if getErr != nil || closeErr != nil {
		t.Fatal("exact GET-only object read failed", errors.Join(getErr, closeErr))
	}
	digest := sha256.Sum256(data)
	gotSHA := hex.EncodeToString(digest[:])
	if int64(len(data)) != blockBytes || gotSHA != wantSHA {
		t.Fatalf("pending object differs from immutable source proof: size=%d sha256=%s", len(data), gotSHA)
	}
	var after struct {
		Version       int
		Scope         string
		MaximumBytes  int64
		ReservedBytes int64
		AttemptedOps  uint64
	}
	if completionRead(ledgerPath, &after) != nil || after.ReservedBytes != before.ReservedBytes+blockBytes ||
		after.AttemptedOps != before.AttemptedOps+1 || stockSHA256(t, manifestPath, 8<<20) != manifestSHA ||
		stockSHA256(t, pendingPath, 4096) != pendingSHA {
		t.Fatal("audit did not preserve checkpoint or advance only its exact read reservation")
	}
	t.Logf("FRESH512_PENDING_GETONLY_AUDIT_PASS size=%d sha256=%s ledger=%d/%d ops=%d->%d writer=false mutations=0 pending_preserved=true", len(data), gotSHA, after.ReservedBytes, after.MaximumBytes, before.AttemptedOps, after.AttemptedOps)
}
