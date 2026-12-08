//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func TestTransferLimitIncreaseThroughLocalCLI(t *testing.T) {
	const scope = "/_go_sberdisk_rwtest_local_transfer_limit"
	const queueID = "0123456789abcdef0123456789abcdef"
	const next = 80_000_000_000
	root := t.TempDir()
	state, queue := filepath.Join(root, "state"), filepath.Join(root, "queue")
	for _, path := range []string{state, queue} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{filepath.Join(state, ".tree-lock"), filepath.Join(state, ".transfer-budget.lock"), filepath.Join(queue, ".completion-lock")} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	opening := rotationBudgetDisk{Version: 1, Scope: scope, MaximumBytes: chunkfs.MaxLiveTransferBudget,
		ReservedBytes: 33_500_004_204, AttemptedOps: 8790}
	tree := nsDisk{Version: 3, Items: []entryMeta{{ID: nsRoot, Kind: "dir"}}, Backend: "sberdisk", Scope: scope,
		CompletionQueue: queue, CompletionQueueID: queueID, PublicationPrefix: ordinaryPublicationPrefix}
	binding := completionBinding{Version: completionBindingVersion, State: state, Backend: "sberdisk", Scope: scope,
		Mountpoint: filepath.Join(root, "mnt"), PublicationProtocol: 1, PublicationPrefix: ordinaryPublicationPrefix}
	ledgerPath := filepath.Join(state, "transfer-budget.json")
	paths := map[string]any{
		ledgerPath: opening, filepath.Join(state, "tree.json"): tree,
		filepath.Join(queue, "identity.json"): completionQueueIdentity{Version: 1, ID: queueID},
		filepath.Join(queue, "binding.json"):  binding,
	}
	writeFixture := func(path string, value any) {
		t.Helper()
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, encoded, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for path, value := range paths {
		writeFixture(path, value)
	}
	oldSHA := stockSHA256(t, ledgerPath, 4096)
	cli := currentCompletionCLI(t, false)
	base := []string{"-action=increase-transfer-limit", "-backend=sberdisk", "-multi", "-state=" + state,
		"-completion-queue=" + queue, "-sandbox-root=" + scope, "-max-live-file-bytes=3221225472",
		"-new-transfer-limit-bytes=80000000000"}
	execute := func(additional ...string) ([]byte, error) {
		t.Helper()
		return exec.CommandContext(t.Context(), cli, append(append([]string{}, base...), additional...)...).CombinedOutput()
	}
	requireUnchanged := func() {
		t.Helper()
		if got := stockSHA256(t, ledgerPath, 4096); got != oldSHA {
			t.Fatal("refused operation changed the budget")
		}
	}
	if out, err := execute("-transfer-ledger-sha256=" + oldSHA); err == nil || !strings.Contains(string(out), "requires exact approval") {
		t.Fatalf("missing approval was not refused: %v %s", err, out)
	}
	if out, err := execute("-approve-transfer-limit-increase", "-transfer-ledger-sha256="+oldSHA, "-token-file=/private-token"); err == nil || !strings.Contains(string(out), "forbids credentials") {
		t.Fatalf("credential flag was not refused: %v %s", err, out)
	}
	if _, _, err := increaseTransferLimit(t.Context(), state, queue, scope, strings.Repeat("0", 64), next, chunkfs.MaxLivePublicationBytes); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("stale ledger hash was not refused", err)
	}
	if _, _, err := increaseTransferLimit(t.Context(), state, queue, scope, oldSHA, next, 1<<30); !errors.Is(err, errNSInvalid) {
		t.Fatal("1 GiB ceiling admitted a large ledger", err)
	}
	lock, err := os.OpenFile(filepath.Join(state, ".tree-lock"), os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, _, err := increaseTransferLimit(t.Context(), state, queue, scope, oldSHA, next, chunkfs.MaxLivePublicationBytes); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("maintenance acquired an owned namespace", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	rotationFence := filepath.Join(queue, rotationActiveName)
	if err := completionCrashWrite(rotationFence, completionGCFence{Version: 1, PlanSHA256: oldSHA}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := increaseTransferLimit(t.Context(), state, queue, scope, oldSHA, next, chunkfs.MaxLivePublicationBytes); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("an in-progress policy rotation permitted a separate increase", err)
	}
	if err := os.Remove(rotationFence); err != nil {
		t.Fatal(err)
	}
	identity := filepath.Join(queue, "identity.json")
	writeFixture(identity, completionQueueIdentity{Version: 1, ID: strings.Repeat("e", 32)})
	if _, _, err := increaseTransferLimit(t.Context(), state, queue, scope, oldSHA, next, chunkfs.MaxLivePublicationBytes); !errors.Is(err, errNSCompletionRequired) {
		t.Fatal("a replacement queue identity permitted a separate increase", err)
	}
	writeFixture(identity, completionQueueIdentity{Version: 1, ID: queueID})
	requireUnchanged()
	protected := map[string]string{}
	for path := range paths {
		if path != ledgerPath {
			protected[path] = stockSHA256(t, path, 4096)
		}
	}
	success, err := execute("-approve-transfer-limit-increase", "-transfer-ledger-sha256="+oldSHA)
	if err != nil || !strings.Contains(string(success), "previous_bytes=64000000000 maximum_bytes=80000000000 reserved_bytes=33500004204 attempted_ops=8790 no_cloud=true") {
		t.Fatalf("local increase refused: %v %s", err, success)
	}
	opening.MaximumBytes = next
	var after rotationBudgetDisk
	if err := completionRead(ledgerPath, &after); err != nil || after != opening {
		t.Fatal("local increase changed spend or scope", err, after)
	}
	for path, sha := range protected {
		if stockSHA256(t, path, 4096) != sha {
			t.Fatal("local increase changed protected state", filepath.Base(path))
		}
	}
	if _, _, err := increaseTransferLimit(t.Context(), state, queue, scope, oldSHA, next+1, chunkfs.MaxLivePublicationBytes); !errors.Is(err, chunkfs.ErrBusy) {
		t.Fatal("the old ledger hash authorized a second increase", err)
	}

	t.Run("independent readback reservation", func(t *testing.T) {
		const fileBytes = int64(3221225435)
		currentSHA := stockSHA256(t, ledgerPath, 4096)
		reserve := []string{"-action=reserve-readback-budget", "-backend=sberdisk", "-multi",
			"-state=" + state, "-completion-queue=" + queue, "-sandbox-root=" + scope,
			"-max-live-file-bytes=3221225472", "-readback-bytes=3221225435",
			"-transfer-ledger-sha256=" + currentSHA}
		run := func(extra ...string) ([]byte, error) {
			return exec.CommandContext(t.Context(), cli, append(append([]string{}, reserve...), extra...)...).CombinedOutput()
		}
		for _, extra := range [][]string{
			nil,
			{"-approve-readback-budget-reservation", "-token-file=/private-token"},
			{"-approve-readback-budget-reservation", "-approve-trash-purge"},
			{"-approve-readback-budget-reservation", "-mountpoint=/mnt"},
			{"-approve-readback-budget-reservation", "-new-transfer-limit-bytes=96000000000"},
		} {
			if out, err := run(extra...); err == nil || !strings.Contains(string(out), "requires exact approval") {
				t.Fatalf("readback CLI admitted unrelated flags: %v %s", err, out)
			}
		}
		for _, n := range []int64{0, -1, chunkfs.MaxLivePublicationBytes + 1} {
			if _, _, err := reserveReadbackBudget(t.Context(), state, queue, scope, currentSHA, n, chunkfs.MaxLivePublicationBytes); !errors.Is(err, errNSInvalid) {
				t.Fatal("invalid size admitted", n, err)
			}
		}
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			t.Fatal(err)
		}
		if _, _, err := reserveReadbackBudget(t.Context(), state, queue, scope, currentSHA, fileBytes, chunkfs.MaxLivePublicationBytes); !errors.Is(err, chunkfs.ErrBusy) {
			t.Fatal("readback reservation acquired live namespace", err)
		}
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"gc-active.json", "purge-active.json"} {
			fence := filepath.Join(queue, name)
			if err := completionCrashWrite(fence, completionGCFence{Version: 1, PlanSHA256: currentSHA}); err != nil {
				t.Fatal(err)
			}
			if _, _, err := reserveReadbackBudget(t.Context(), state, queue, scope, currentSHA, fileBytes, chunkfs.MaxLivePublicationBytes); err == nil {
				t.Fatal("readback reservation crossed active cleanup", name)
			}
			if err := os.Remove(fence); err != nil {
				t.Fatal(err)
			}
		}
		if stockSHA256(t, ledgerPath, 4096) != currentSHA {
			t.Fatal("refusal changed ledger")
		}
		out, err := run("-approve-readback-budget-reservation")
		if err != nil || !strings.Contains(string(out), "payload_delta=3221225436 operation_delta=3 no_cloud=true") {
			t.Fatalf("readback reservation refused: %v %s", err, out)
		}
		want := opening
		want.ReservedBytes += fileBytes + 1
		want.AttemptedOps += 3
		if err := completionRead(ledgerPath, &after); err != nil || after != want {
			t.Fatal("readback reservation changed scope or ceiling", err, after)
		}
		reservedSHA := stockSHA256(t, ledgerPath, 4096)
		if _, _, err := reserveReadbackBudget(t.Context(), state, queue, scope, currentSHA, fileBytes, chunkfs.MaxLivePublicationBytes); !errors.Is(err, chunkfs.ErrBusy) {
			t.Fatal("stale hash allowed another reservation", err)
		}
		if stockSHA256(t, ledgerPath, 4096) != reservedSHA {
			t.Fatal("stale request changed ledger")
		}
		for path, sha := range protected {
			if stockSHA256(t, path, 4096) != sha {
				t.Fatal("readback reservation changed protected state", filepath.Base(path))
			}
		}
		for _, exhausted := range []rotationBudgetDisk{
			{Version: 1, Scope: scope, MaximumBytes: next, ReservedBytes: next - 1, AttemptedOps: 8790},
			{Version: 1, Scope: scope, MaximumBytes: next, ReservedBytes: 33500004204, AttemptedOps: chunkfs.MaxLiveTransferOps - 2},
		} {
			writeFixture(ledgerPath, exhausted)
			digest := stockSHA256(t, ledgerPath, 4096)
			if _, _, err := reserveReadbackBudget(t.Context(), state, queue, scope, digest, fileBytes, chunkfs.MaxLivePublicationBytes); !errors.Is(err, chunkfs.ErrBudget) {
				t.Fatal("exhausted readback budget admitted", err)
			}
			if stockSHA256(t, ledgerPath, 4096) != digest {
				t.Fatal("exhausted reservation changed ledger")
			}
		}
	})
}
