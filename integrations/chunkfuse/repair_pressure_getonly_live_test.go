//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// One observation of the next pressure-flush predecessor from the stopped
// repair. No Volume, mount, SDK writer or completion worker is constructed.
func TestRepairPressureSourceGETOnly(t *testing.T) {
	if os.Getenv("SBERDISK_REPAIR_PRESSURE_GETONLY") != "1" {
		t.Skip("explicit exact stopped-repair source observer")
	}
	const (
		base    = "/var/lib/sberdav-v1-stock512-repair-aa6bd4c53b2b401e"
		root    = "/_go_sberdisk_rwtest_v145large_b1f19e6e099041e0"
		key     = "chunkfs/e8901d1acb13e82967d0b73ddb1f8657/block-000000000165-gen-00000000000000003305"
		wantSHA = "ce73aa0439dd89e82e517c7336b9169a67bc98a76bf1a5633a0b2a634e1ab53d"
		block   = int64(2 << 20)
	)
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "" || exec.Command("mountpoint", "-q", base+"/mnt").Run() == nil {
		t.Fatal("stopped actor and nil-writer environment required")
	}
	manifest := base + "/state/volumes/610c5cb550897ddaa13d5da524a9121f/manifest.json"
	const manifestSHA = "ba691e7b01fb7182d40a389b4ed54147fd4822b3b130c081a861a678feb524c9"
	if stockSHA256(t, manifest, 8<<20) != manifestSHA {
		t.Fatal("pinned failed checkpoint changed")
	}
	var old rotationBudgetDisk
	if completionRead(base+"/state/transfer-budget.json", &old) != nil || old.Scope != root || old.MaximumBytes != 12_000_000_000 || old.ReservedBytes != 4_638_900_224 || old.AttemptedOps != 2212 {
		t.Fatal("exact cumulative ledger required")
	}
	proof, err := sdk.ReadSandboxOwnedUpload(root, base+"/journal", root+"/"+key, 1512080472)
	if err != nil || proof.SourceSHA256 != wantSHA || proof.FileBytes != block {
		t.Fatal("exact source receipt required", err)
	}
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdav-credentials/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, nil, root, block, block)
	if err != nil {
		t.Fatal(err)
	}
	store := &exactPredecessorReadStore{client: client, adapter: adapter, full: root + "/" + key, key: key, id: proof.FileID, size: block}
	budget, err := chunkfs.NewTransferBudget(store, base+"/state", root, old.MaximumBytes, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	out := base + "/pressure-source-observer-e8f07ae3"
	if err = os.Mkdir(out, 0700); err != nil {
		t.Fatal("one-use observer already consumed", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	defer cancel()
	data, readErr := budget.Get(ctx, key)
	stats := budget.Stats()
	if stats.ReservedBytes != old.ReservedBytes+block || stats.AttemptedOps != old.AttemptedOps+1 || stats.MaximumBytes != old.MaximumBytes || stockSHA256(t, manifest, 8<<20) != manifestSHA {
		t.Fatal("observer changed checkpoint or lost conservative reservation")
	}
	result := map[string]any{"writer": false, "mutations": 0, "reserved_bytes": stats.ReservedBytes, "attempted_ops": stats.AttemptedOps, "read_phase": chunkfs.BlockReadFailurePhase(readErr), "cause": sdk.TransportFailureKind(readErr), "passed": readErr == nil}
	if readErr == nil {
		result["cause"] = "none"
		digest := sha256.Sum256(data)
		if int64(len(data)) != block || hex.EncodeToString(digest[:]) != wantSHA {
			t.Fatal("exact source full SHA differs")
		}
		result["full_sha256"], result["bytes"] = wantSHA, block
	}
	if err = completionCrashWrite(filepath.Join(out, "result.json"), result); err != nil {
		t.Fatal(err)
	}
	if err = budget.Close(); err != nil {
		t.Fatal(err)
	}
	if readErr != nil {
		t.Fatalf("REPAIR_PRESSURE_SOURCE_GETONLY_STOP read_phase=%s cause=%s writer=false mutations=0 reservation_retained=true", chunkfs.BlockReadFailurePhase(readErr), sdk.TransportFailureKind(readErr))
	}
	t.Logf("REPAIR_PRESSURE_SOURCE_GETONLY_PASS id=%d bytes=%d sha256=%s ledger=%d ops=%d writer=false mutations=0 checkpoint_unchanged=true", proof.FileID, block, wantSHA, stats.ReservedBytes, stats.AttemptedOps)
}
