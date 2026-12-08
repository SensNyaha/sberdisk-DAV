//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Read an existing cloud source on an independent local copy. The original
// volume is /source read-only; no writer, final recovery or GC is invoked.
func TestCompletionReaderPinsRealProviderReadOnlyCopy(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_READER_PINS") != "1" {
		t.Skip("explicit retained-source GET-only canary")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v129fairness_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact retained scope required")
	}
	const original = "/source/completion-fairness"
	const copyBase = "/audit/copy"
	before, err := gcEvidenceDigest(original)
	if err != nil {
		t.Fatal("original evidence unavailable")
	}
	if _, err = os.Lstat(copyBase); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("one-use copy already exists; preserve")
	}
	if err = exec.Command("cp", "-a", original, copyBase).Run(); err != nil {
		t.Fatal("independent evidence copy failed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal("read-only client unavailable")
	}
	a, err := chunkfs.NewSberDiskAdapter(c, nil, root, 65536, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := chunkfs.NewTransferBudget(a, filepath.Join(copyBase, "state"), root, 5_000_000, 65536, 1<<20)
	if err != nil {
		t.Fatal("preserved ledger required", err)
	}
	defer budget.Close()
	initial := budget.Stats()
	files, err := filepath.Glob(filepath.Join(copyBase, "state/volumes/*/manifest.json"))
	if err != nil || len(files) != 1 {
		t.Fatal("one retained source volume required")
	}
	options := chunkfs.Options{Dir: filepath.Dir(files[0]), Store: budget, BlockBytes: 65536, MaxStageBytes: 131072, MaxSizeBytes: 1 << 20}
	v, err := chunkfs.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if v.Size() != 32771 || len(v.RemoteBlocks()) != 1 || v.HasPending() {
		t.Fatal("unexpected retained source layout")
	}
	s, err := v.OpenStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = v.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := chunkfs.Open(options); !errors.Is(err, chunkfs.ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatal("source ownership escaped before stream close", err)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(s, 32772))
	seed, seedErr := os.ReadFile(filepath.Join(copyBase, "seed/alpha.bin"))
	want := sha256.Sum256(seed)
	if err != nil || seedErr != nil || n != 32771 || len(seed) != 32771 || hex.EncodeToString(h.Sum(nil)) != hex.EncodeToString(want[:]) {
		t.Fatal("retained cloud-source snapshot did not match independent original")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	other, err := chunkfs.Open(options)
	if err != nil {
		t.Fatal("last stream did not release ownership", err)
	}
	if err = other.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := gcEvidenceDigest(original)
	copyDigest, copyErr := gcEvidenceDigest(copyBase)
	stats := budget.Stats()
	if err != nil || copyErr != nil || before != after || before != copyDigest || stats.ReservedBytes-initial.ReservedBytes != 65536 {
		t.Fatal("evidence changed or ledger/read bound disagreed")
	}
	if err = completionCrashWrite("/audit/reader-pins-result.json", map[string]any{"snapshot_bytes": n, "source_sha_verified": true, "owner_lock_retained": true, "original_evidence_unchanged": true, "copy_evidence_unchanged": true, "ledger_before": initial.ReservedBytes, "ledger_after": stats.ReservedBytes, "mutations": 0, "writer": false}); err != nil {
		t.Fatal(err)
	}
	t.Logf("REAL_SOURCE_SNAPSHOT_OWNER_CLOSE_SHA_AND_LOCK_PASS bytes=%d ledger=%d->%d no_mutations=true", n, initial.ReservedBytes, stats.ReservedBytes)
}
