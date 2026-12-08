//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestCompletionBindingRealProviderReadOnlyCopy(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_BINDING_RO_COPY") != "1" {
		t.Skip("explicit independent-copy/provider-GET guard acceptance")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v128_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact retained provider scope required")
	}
	var proof struct {
		Version              int
		Root                 string
		IndependentLocalCopy bool
	}
	if err := completionRead("/data/binding-copy-proof.json", &proof); err != nil || proof.Version != 1 || proof.Root != root || !proof.IndependentLocalCopy {
		t.Fatal("new local evidence copy required")
	}
	base := "/data/completion-shutdown"
	state, mnt := filepath.Join(base, "state"), filepath.Join(base, "mnt")
	q, err := openCompletionQueue(filepath.Join(base, "queue"))
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := q.hashes()
	if err != nil || len(hashes) != 1 {
		t.Fatal("one original active completed job required")
	}
	hash := hashes[0]
	jobBefore, err := os.ReadFile(filepath.Join(q.dir, hash+".job"))
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(base, "original.bin"))
	if err != nil || len(original) != completionCrashBytes {
		t.Fatal("independent original unavailable")
	}
	var legacy nsDisk
	data, err := os.ReadFile(filepath.Join(state, "tree.json"))
	if err != nil || json.Unmarshal(data, &legacy) != nil || legacy.Version != 1 {
		t.Fatal("unmigrated v128 evidence copy required")
	}
	markers, err := filepath.Glob(filepath.Join(base, "journal", "*.pending"))
	if err != nil || len(markers) != 1 {
		t.Fatal("SDK quarantine required")
	}
	markerBefore, err := os.ReadFile(markers[0])
	if err != nil {
		t.Fatal(err)
	}
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	if c.ProfileReachable(context.Background()) != nil {
		t.Fatal("verified TLS authorization unavailable")
	}
	a, err := chunkfs.NewSberDiskAdapter(c, nil, root, 4096, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	store, err := chunkfs.NewTransferBudget(a, state, root, completionCrashCap, 4096, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	initialLedger := store.Stats().ReservedBytes
	completionBindingKernelRead(t, state, mnt, store, q, "payload.bin", original, true)
	jobAfter, err := os.ReadFile(filepath.Join(q.dir, hash+".job"))
	if err != nil || !bytes.Equal(jobBefore, jobAfter) {
		t.Fatal("RO mount ran completion/archive worker")
	}
	var guarded nsDisk
	guardBefore, err := os.ReadFile(filepath.Join(state, "tree.json"))
	if err != nil || json.Unmarshal(guardBefore, &guarded) != nil || guarded.Version != 2 || len(guarded.CompletionSeals) != 1 || len(guarded.CompletionQueueID) != 32 {
		t.Fatal("guard migration not durable")
	}
	ledgerBeforeDeny := store.Stats().ReservedBytes
	for _, ro := range []bool{false, true} {
		if err = runMultiMountWithCompletion(mnt, state, store, 4096, 8192, 16384, 1<<20, ro, ""); !errors.Is(err, errNSCompletionRequired) {
			t.Fatal("omitted queue did not fail before mount")
		}
	}
	identityPath := filepath.Join(q.dir, "identity.json")
	identityBefore, err := os.ReadFile(identityPath)
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(q.dir, "identity.probe-backup")
	if err = os.Rename(identityPath, backup); err != nil {
		t.Fatal(err)
	}
	restored := false
	defer func() {
		if !restored {
			_ = os.Rename(backup, identityPath)
		}
	}()
	if err = runMultiMountWithCompletion(mnt, state, store, 4096, 8192, 16384, 1<<20, true, q.dir); !errors.Is(err, errNSCompletionRequired) {
		t.Fatal("lost identity admitted a replacement queue")
	}
	if _, err = os.Lstat(identityPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("lost bound identity was silently regenerated")
	}
	if err = os.Rename(backup, identityPath); err != nil {
		t.Fatal(err)
	}
	restored = true
	if store.Stats().ReservedBytes != ledgerBeforeDeny {
		t.Fatal("denied mounts contacted source payload")
	}
	if err = q.archive(context.Background(), hash); err != nil {
		t.Fatal(err)
	}
	completionBindingKernelRead(t, state, mnt, store, q, "payload.bin", original, false)
	guardAfter, err := os.ReadFile(filepath.Join(state, "tree.json"))
	if err != nil || !bytes.Equal(guardBefore, guardAfter) {
		t.Fatal("valid remount changed immutable namespace guard")
	}
	identityAfter, err := os.ReadFile(identityPath)
	if err != nil || !bytes.Equal(identityBefore, identityAfter) {
		t.Fatal("identity changed on remount")
	}
	markerAfter, err := os.ReadFile(markers[0])
	if err != nil || !bytes.Equal(markerBefore, markerAfter) {
		t.Fatal("guard recovery changed SDK quarantine")
	}
	archived, err := os.ReadFile(filepath.Join(q.dir, "history", hash+".job"))
	if err != nil || !bytes.Equal(jobBefore, archived) {
		t.Fatal("full completion proof changed")
	}
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	if err = completionCrashWrite("/data/binding-readonly-result.json", map[string]any{"independent_local_copy": true, "cloud_mutations": 0, "sdk_writer_present": false, "namespace_version": guarded.Version, "durable_seals": len(guarded.CompletionSeals), "ro_without_worker": true, "omitted_queue_ro_rw_refused": true, "missing_identity_refused_without_recreation": true, "denied_source_payload": 0, "cold_ro_bytes": len(original), "cold_rw_seal_erofs": true, "sdk_quarantine_unchanged": true, "full_job_proof_unchanged": true, "namespace_guard_unchanged_on_remount": true, "initial_ledger": initialLedger, "final_ledger": store.Stats().ReservedBytes, "memory_peak_bytes": strings.TrimSpace(string(peak))}); err != nil {
		t.Fatal(err)
	}
	t.Log("NAMESPACE_QUEUE_GUARD_REAL_GET_ONLY_RO_RW_REMOUNT_PASS")
}
