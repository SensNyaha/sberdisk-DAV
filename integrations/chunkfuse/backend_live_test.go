//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type fixtureCredentials struct{}

func (fixtureCredentials) Credentials(context.Context) (sdk.Credentials, error) {
	return sdk.Credentials{Authorization: "offline-placeholder-no-real-token"}, nil
}
func testLiveConfig(t *testing.T) liveConfig {
	t.Helper()
	base := t.TempDir()
	state := filepath.Join(base, "state")
	journal := filepath.Join(base, "journal")
	tok := filepath.Join(base, "token.json")
	for _, p := range []string{state, journal} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(tok, []byte(`{"authorization":"offline-placeholder"}`), 0600); err != nil {
		t.Fatal(err)
	}
	return liveConfig{State: state, JournalDir: journal, TokenFile: tok,
		SandboxRoot: "/_go_sberdisk_rwtest_v94strictsandbox", MaxFinalBytes: 100_000_000,
		Action: "mount", Mountpoint: filepath.Join(base, "mnt"), ApproveWrites: true}
}
func TestV94LiveGuardRejectsMissingApprovalAndInvalidInputsWithoutNetwork(t *testing.T) {
	good := testLiveConfig(t)
	if err := validateLiveConfig(good); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		mutate func(*liveConfig)
	}{
		{"no-write-permission", func(c *liveConfig) { c.ApproveWrites = false }},
		{"root-escape", func(c *liveConfig) { c.SandboxRoot = "/personal" }},
		{"root-nested", func(c *liveConfig) { c.SandboxRoot = "/_go_sberdisk_rwtest_v94strictsandbox/child" }},
		{"root-dotdot", func(c *liveConfig) { c.SandboxRoot = "/_go_sberdisk_rwtest_v94strictsandbox/../x" }},
		{"bad-file-cap", func(c *liveConfig) { c.MaxFinalBytes = 100_000_001 }},
		{"bad-network-budget", func(c *liveConfig) { c.MaxTransferBytes = chunkfs.MaxLiveTransferBudget + 1 }},
		{"bad-cloud-block", func(c *liveConfig) { c.BlockBytes = 12345 }},
		{"unsafe-token-path", func(c *liveConfig) { c.TokenFile = "/nonexistent/private.json" }},
		{"unsafe-action", func(c *liveConfig) { c.Action = "purge" }},
		{"cleanup-no-approval", func(c *liveConfig) { c.Action = "cleanup"; c.ApproveDeletes = false }},
		{"cleanup-no-second-approval", func(c *liveConfig) { c.Action = "cleanup"; c.ApproveDeletes = true; c.ApproveChunkDelete = false }},
		{"mounted-inside-state", func(c *liveConfig) { c.Mountpoint = filepath.Join(c.State, "mnt") }},
		{"journal-inside-state", func(c *liveConfig) { c.JournalDir = filepath.Join(c.State, "journal") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := good
			tc.mutate(&c)
			if err := validateLiveConfig(c); err == nil {
				t.Fatal("unsafe live invocation accepted")
			}
		})
	}
	c := good
	c.Action = "recover-final"
	c.ApproveWrites = false
	if err := validateLiveConfig(c); err != nil {
		t.Fatal("read-only recovery incorrectly requires live writes:", err)
	}
	c = good
	c.Action = "cleanup"
	c.ApproveDeletes = true
	c.ApproveChunkDelete = true
	c.ApproveWrites = false
	if err := validateLiveConfig(c); err != nil {
		t.Fatal("explicit cleanup gate:", err)
	}
	if _, err := (privateJSONCredentials{path: good.TokenFile}).Credentials(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(good.TokenFile, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := (privateJSONCredentials{path: good.TokenFile}).Credentials(context.Background()); err == nil {
		t.Fatal("credential loader accepted permissive token file")
	}
}
func TestOrdinaryLiveFileTierRequiresPublicationAndExplicitSize(t *testing.T) {
	cfg := testLiveConfig(t)
	cfg.MaxFinalBytes = 512 << 20
	cfg.MaxTransferBytes = 12_000_000_000
	if err := validateLiveConfig(cfg); err == nil {
		t.Fatal("legacy layout admitted extended file limit")
	}
	cfg.Publication = true
	if err := validateLiveConfig(cfg); err != nil {
		t.Fatal("ordinary layout refused explicit 512 MiB tier", err)
	}
	cfg.MaxFinalBytes = 1 << 30
	cfg.MaxTransferBytes = 24_000_000_000
	if err := validateLiveConfig(cfg); err != nil {
		t.Fatal("ordinary layout refused explicit 1 GiB tier", err)
	}
	cfg.Publication = false
	if err := validateLiveConfig(cfg); err == nil {
		t.Fatal("legacy layout admitted 1 GiB tier")
	}
	cfg.Publication = true
	cfg.MaxFinalBytes = 3 << 30
	cfg.MaxTransferBytes = 64_000_000_000
	for _, block := range []int64{0, 1 << 20} {
		cfg.BlockBytes = block
		if err := validateLiveConfig(cfg); err == nil {
			t.Fatalf("ordinary layout admitted 3 GiB with block=%d", block)
		}
	}
	cfg.BlockBytes = 2 << 20
	if err := validateLiveConfig(cfg); err != nil {
		t.Fatal("ordinary layout refused explicit 3 GiB tier", err)
	}
	cfg.MaxTransferBytes = chunkfs.MaxLargeLiveTransferBudget
	if err := validateLiveConfig(cfg); err != nil {
		t.Fatal("ordinary layout refused the large-file budget", err)
	}
	cfg.MaxTransferBytes++
	if err := validateLiveConfig(cfg); err == nil {
		t.Fatal("ordinary layout admitted payload above its limit")
	}
	cfg.MaxTransferBytes = chunkfs.MaxLiveTransferBudget + 1
	cfg.MaxFinalBytes = 1 << 30
	if err := validateLiveConfig(cfg); err == nil {
		t.Fatal("ordinary 1 GiB layout admitted the larger budget")
	}
	cfg.MaxTransferBytes = chunkfs.MaxLiveTransferBudget
	cfg.MaxFinalBytes = 4 << 30
	cfg.MaxTransferBytes = chunkfs.MaxLargeLiveTransferBudget
	if err := validateLiveConfig(cfg); err != nil {
		t.Fatal("ordinary layout refused explicit 4 GiB tier", err)
	}
	cfg.MaxFinalBytes = chunkfs.MaxLivePublicationBytes + 1
	if err := validateLiveConfig(cfg); err == nil {
		t.Fatal("ordinary layout admitted file above its limit")
	}
}

func TestReadOnlyLegacyMountMayOpenLargeExistingFiles(t *testing.T) {
	cfg := testLiveConfig(t)
	cfg.ReadOnly = true
	cfg.ApproveWrites = false
	cfg.MaxFinalBytes = 3 << 30
	cfg.BlockBytes = 2 << 20
	cfg.MaxTransferBytes = chunkfs.MaxLargeLiveTransferBudget
	if err := validateLiveConfig(cfg); err != nil {
		t.Fatal("GET-only legacy mount refused a large existing file read bound", err)
	}

	cfg.ReadOnly = false
	cfg.ApproveWrites = true
	if err := validateLiveConfig(cfg); err == nil {
		t.Fatal("writable legacy namespace admitted the read-only large-file exception")
	}

	cfg.ReadOnly = true
	cfg.ApproveWrites = false
	cfg.MaxFinalBytes = chunkfs.MaxLivePublicationBytes + 1
	if err := validateLiveConfig(cfg); err == nil {
		t.Fatal("read-only legacy mount admitted a bound above the explicit large-file ceiling")
	}
}

func TestV94PersistentNamespaceBoundToBackendAndSandbox(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "state")
	offlineA := chunkfs.OfflineStore{Root: filepath.Join(base, "remoteA")}
	n, err := openNamespaceWithConfig(state, offlineA, 4096, 4096, 8192, 0)
	if err != nil {
		t.Fatal(err)
	}
	n.close()
	offlineB := chunkfs.OfflineStore{Root: filepath.Join(base, "remoteB")}
	if _, err := openNamespaceWithConfig(state, offlineB, 4096, 4096, 8192, 0); !errors.Is(err, errNSInvalid) {
		t.Fatalf("offline state rebound to another storage: %v", err)
	}
	client, err := sdk.New(fixtureCredentials{})
	if err != nil {
		t.Fatal(err)
	}
	cloudA, err := chunkfs.NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_v94sandboxA", 4096, 100000000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openNamespaceWithConfig(state, cloudA, 4096, 4096, 8192, 100000000); !errors.Is(err, errNSInvalid) {
		t.Fatalf("offline state reused as cloud state: %v", err)
	}
	liveState := filepath.Join(base, "live-state")
	n, err = openNamespaceWithConfig(liveState, cloudA, 4096, 4096, 8192, 100000000)
	if err != nil {
		t.Fatal(err)
	}
	n.close()
	cloudB, err := chunkfs.NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_v94sandboxB", 4096, 100000000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openNamespaceWithConfig(liveState, cloudB, 4096, 4096, 8192, 100000000); !errors.Is(err, errNSInvalid) {
		t.Fatalf("cross-account cloud root rebind accepted: %v", err)
	}
}
func TestV94LiveLogicalFileLimitBeforeCloudMutation(t *testing.T) {
	root := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud-emulator")}
	ns, err := openNamespaceWithConfig(filepath.Join(root, "volume"), store, 4096, 8192, 8192, 10000)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	file, err := ns.create(nsRoot, "limited.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	if err := ns.Truncate(context.Background(), file.ID, 10001); !errors.Is(err, chunkfs.ErrInvalid) {
		t.Fatalf("file-size truncate cap failed: %v", err)
	}
	if _, err := ns.WriteAt(context.Background(), file.ID, make([]byte, 4096), 9000); !errors.Is(err, chunkfs.ErrInvalid) {
		t.Fatalf("file-size WriteAt cap failed: %v", err)
	}
	if got := ns.volume(file.ID).Size(); got != 0 {
		t.Fatalf("rejected file write changed size %d", got)
	}
}

func TestV94PhysicalStagingFreeSpaceGuardFailsBeforeAcknowledgement(t *testing.T) {
	base := t.TempDir()
	store := chunkfs.OfflineStore{Root: filepath.Join(base, "remote")}
	ns, err := openNamespaceWithConfig(filepath.Join(base, "state"), store, 4096, 8192, 8192, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.close()
	file, err := ns.create(nsRoot, "physical-budget.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	originalBudget := ns.spoolBudget
	ns.spoolBudget, err = chunkfs.NewSpoolBudget(64<<20, 1<<62)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := ns.WriteAt(context.Background(), file.ID, []byte("TEST"), 0); !errors.Is(err, chunkfs.ErrBudget) || n != 0 {
		t.Fatalf("physical reserve failed closed: %d %v", n, err)
	}
	if ns.volume(file.ID).Size() != 0 || ns.volume(file.ID).StageBytes() != 0 {
		t.Fatal("physical reserve rejection admitted dirty writes")
	}
	ns.spoolBudget = originalBudget
	if n, err := ns.WriteAt(context.Background(), file.ID, []byte("TEST"), 0); err != nil || n != 4 {
		t.Fatalf("normal write after restoration: %d %v", n, err)
	}
}

func TestV101CanaryLiveApprovalsAreIndependent(t *testing.T) {
	good := testLiveConfig(t)
	good.Action = "canary-write"
	good.ApproveWrites = false
	if err := validateLiveConfig(good); err == nil {
		t.Fatal("canary-write was allowed without explicit live write approval")
	}
	good.ApproveWrites = true
	if err := validateLiveConfig(good); err != nil {
		t.Fatal(err)
	}
	good.Action = "canary-cleanup"
	good.ApproveDeletes = false
	good.ApproveChunkDelete = false
	if err := validateLiveConfig(good); err == nil {
		t.Fatal("canary-cleanup was allowed without independent delete approval")
	}
	good.ApproveDeletes = true
	if err := validateLiveConfig(good); err == nil {
		t.Fatal("canary-cleanup was allowed without chunk-specific deletion approval")
	}
	good.ApproveChunkDelete = true
	good.ApproveWrites = false
	if err := validateLiveConfig(good); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"canary-check", "canary-recover-final", "canary-recover-cleanup"} {
		good.Action = action
		good.ApproveDeletes = false
		good.ApproveChunkDelete = false
		if err := validateLiveConfig(good); err != nil {
			t.Fatalf("read-only canary action %s incorrectly required mutation approval: %v", action, err)
		}
	}
}

func TestV102CanaryResumeRequiresWriteApprovalButBlockRecoveryIsReadOnly(t *testing.T) {
	cfg := testLiveConfig(t)
	cfg.Action = "canary-resume"
	cfg.ApproveWrites = false
	if err := validateLiveConfig(cfg); err == nil {
		t.Fatal("canary-resume without cloud write approval was accepted")
	}
	cfg.ApproveWrites = true
	if err := validateLiveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Action = "canary-recover-block"
	cfg.ApproveWrites = false
	cfg.ApproveDeletes = false
	cfg.ApproveChunkDelete = false
	if err := validateLiveConfig(cfg); err != nil {
		t.Fatalf("read-only immutable chunk reconciliation incorrectly requires mutation approval: %v", err)
	}
}
