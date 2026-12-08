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
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type exactPredecessorReadStore struct {
	client    *sdk.Client
	adapter   *chunkfs.SberDiskAdapter
	full, key string
	id, size  int64
}

func (s *exactPredecessorReadStore) PutOnce(context.Context, string, []byte) error {
	return errors.New("predecessor observer forbids mutations")
}

func (s *exactPredecessorReadStore) Get(ctx context.Context, key string) ([]byte, error) {
	if key != s.key {
		return nil, chunkfs.ErrInvalid
	}
	before, err := s.client.Find(ctx, s.full)
	if err != nil {
		return nil, err
	}
	if before.IsFolder || before.ID != s.id || before.Bytes != s.size {
		return nil, chunkfs.ErrCorrupt
	}
	data, err := s.adapter.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	after, err := s.client.Find(ctx, s.full)
	if err != nil {
		return nil, err
	}
	if after.IsFolder || after.ID != before.ID || after.Bytes != before.Bytes {
		return nil, chunkfs.ErrCorrupt
	}
	return data, nil
}

func TestFresh512ExactPredecessorGETOnlyProof(t *testing.T) {
	if os.Getenv("SBERDISK_FRESH512_PREDECESSOR_GETONLY") != "1" {
		t.Skip("explicit one-use exact predecessor GET")
	}
	const (
		root    = "/_go_sberdisk_rwtest_v145large_ee9a0999fa1747f1"
		parent  = "/var/lib/sberdav-v1-large-fresh512-ee9a0999fa1747f1"
		key     = "chunkfs/0c33a487e788a9c7914e7ba1383a04b4/block-000000000060-gen-00000000000000001957"
		wantSHA = "5249394f612471bb8a19bbe62c3779b724161c9ee8c4548e9822ed80f5b7c615"
		block   = int64(2 << 20)
		cap     = int64(12_000_000_000)
	)
	if os.Getenv("SBERDISK_LIVE_TEST_ROOT") != root || os.Getenv("SBERDISK_LARGE_STOCK_PARENT") != parent ||
		os.Getenv("SBERDISK_LARGE_STOCK_TOKEN") != "/run/sberdav-credentials/token.json" || os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "" {
		t.Fatal("exact nil-writer audit environment required")
	}
	base := filepath.Join(parent, "large-ordinary")
	if exec.Command("mountpoint", "-q", filepath.Join(base, "mnt")).Run() == nil {
		t.Fatal("failed actor mount must be absent")
	}
	state, journal := filepath.Join(base, "state"), filepath.Join(base, "journal")
	files := map[string]string{
		filepath.Join(state, "volumes/d51f5f53323755144a61c46a9b48a4ec/manifest.json"):                     "6fa5f8e87e3c294aab7d9c66a8f0f94e8ff2e5a590a4afd80869b6c6f990b324",
		filepath.Join(state, "tree.json"):                                                                  "c2b6a8fc5751efed841d5aa3ce61e8a2b1526b8b178fb2b7e127cc4430447bce",
		filepath.Join(base, "queue/binding.json"):                                                          "609b29a8bd517e4525db5f56f6672008278aeff483693ed532ec75ac2758c22a",
		filepath.Join(base, "queue/1b81c81a87d2b4c806749ecf98309280c0e30d2a.job"):                          "1b3d5b89ca59088ba58f56a259848e4404a0f8b2ff654082459ab25f90d5c647",
		filepath.Join(journal, "2223c6fd2efcd1725f91d0828c046ec7f65148e88ed3c0a582710a6d62e830a5.pending"): "1b4e2a08a5ff4de2655878a034c3eedfdcacda44c49179b81795ca96c1cf4584",
	}
	for file, sha := range files {
		if stockSHA256(t, file, 8<<20) != sha {
			t.Fatal("pinned checkpoint changed before GET")
		}
	}
	full := root + "/" + key
	digest := sha256.Sum256([]byte("sberdisk-sandbox-upload-v1\x00" + root + "\x00" + full))
	paths, err := filepath.Glob(filepath.Join(journal, hex.EncodeToString(digest[:])+"-*.upload-owned"))
	if err != nil || len(paths) != 1 {
		t.Fatal("exact original ownership receipt required", err)
	}
	var local sdk.OwnedUploadInfo
	if completionRead(paths[0], &local) != nil {
		t.Fatal("local receipt unavailable")
	}
	receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, full, local.FileID)
	if err != nil || receipt.FileBytes != block || receipt.SourceSHA256 != wantSHA {
		t.Fatal("original source receipt differs", err)
	}
	files[paths[0]] = stockSHA256(t, paths[0], 4096)
	var ledger struct {
		Version                     int
		Scope                       string
		MaximumBytes, ReservedBytes int64
		AttemptedOps                uint64
	}
	if completionRead(filepath.Join(state, "transfer-budget.json"), &ledger) != nil || ledger.Version != 1 || ledger.Scope != root || ledger.MaximumBytes != cap || ledger.ReservedBytes != 1_040_187_392 || ledger.AttemptedOps != 496 {
		t.Fatal("exact cumulative ledger required")
	}
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdav-credentials/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, nil, root, block, block)
	if err != nil {
		t.Fatal(err)
	}
	store := &exactPredecessorReadStore{client: client, adapter: adapter, full: full, key: key, id: receipt.FileID, size: block}
	budget, err := chunkfs.NewTransferBudget(store, state, root, cap, block, block)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	out := filepath.Join(base, "predecessor-proof-b83cf30")
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal("one-use observer already consumed", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	data, err := budget.Get(ctx, key)
	if err != nil {
		t.Fatal("exact predecessor read failed; retain reservation and do not replay actor", err)
	}
	got := sha256.Sum256(data)
	if int64(len(data)) != block || hex.EncodeToString(got[:]) != wantSHA {
		t.Fatal("predecessor full SHA differs")
	}
	if err := os.WriteFile(filepath.Join(out, "predecessor.bin"), data, 0600); err != nil {
		t.Fatal(err)
	}
	proof, err := os.OpenFile(filepath.Join(out, "predecessor.bin"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(proof.Sync(), proof.Close()); err != nil {
		t.Fatal(err)
	}
	for file, sha := range files {
		if stockSHA256(t, file, 8<<20) != sha {
			t.Fatal("GET changed original checkpoint or receipt")
		}
	}
	stats := budget.Stats()
	if stats.ReservedBytes != ledger.ReservedBytes+block || stats.AttemptedOps != 497 {
		t.Fatal("ledger did not retain one exact reservation")
	}
	if err := budget.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("EXACT_PREDECESSOR_GETONLY_PASS id=%d size=%d sha256=%s ledger=%d/%d ops=%d writer=false mutations=0 checkpoint_unchanged=true", receipt.FileID, block, wantSHA, stats.ReservedBytes, stats.MaximumBytes, stats.AttemptedOps)
}
