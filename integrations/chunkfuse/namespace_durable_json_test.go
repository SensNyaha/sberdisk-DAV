//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

func TestNamespaceOversizedTreeFailsClosedPreservingFiles(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	state := filepath.Join(root, "state")
	store := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	open := func() (*namespace, error) {
		return openNamespaceWithConfig(state, store, 4096, 8192, 16384, 0)
	}
	n, err := open()
	if err != nil {
		t.Fatal(err)
	}
	entry, err := n.create(nsRoot, "retained.bin", "file")
	if err != nil {
		n.close()
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x65}, 4096)
	if got, err := n.WriteAt(ctx, entry.ID, payload, 0); got != len(payload) || err != nil {
		n.close()
		t.Fatalf("staged write: %d %v", got, err)
	}
	tree := filepath.Join(state, "tree.json")
	original, err := os.ReadFile(tree)
	if err != nil {
		n.close()
		t.Fatal(err)
	}
	n.close()

	if err := os.Truncate(tree, maxNamespaceTreeBytes+1); err != nil {
		t.Fatal(err)
	}
	rejected, err := open()
	if rejected != nil {
		rejected.close()
		t.Fatal("oversized namespace tree accepted")
	}
	if !errors.Is(err, errNSInvalid) {
		t.Fatalf("oversized namespace classification: %v", err)
	}
	if info, err := os.Stat(tree); err != nil || info.Size() != maxNamespaceTreeBytes+1 {
		t.Fatalf("failed reopen changed oversized evidence: %v", err)
	}

	if err := os.WriteFile(tree, original, 0600); err != nil {
		t.Fatal(err)
	}
	recovered, err := open()
	if err != nil {
		t.Fatalf("restored tree could not reopen: %v", err)
	}
	defer recovered.close()
	v := recovered.volume(entry.ID)
	if v == nil || v.StageBytes() != int64(len(payload)) {
		t.Fatal("failed tree reopen lost acknowledged source records")
	}
	got := make([]byte, len(payload))
	if n, err := v.ReadAt(ctx, got, 0); n != len(payload) || err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("reopened source bytes: n=%d err=%v", n, err)
	}
}

func TestNamespaceQueueBoundWriterPreservesTreeReadableByProducers(t *testing.T) {
	n := &namespace{dir: t.TempDir(), backend: "offline", scope: "local", completionQueue: t.TempDir()}
	nodes := map[string]entryMeta{nsRoot: {ID: nsRoot, Kind: "dir"}}
	if err := n.save(nodes, nil); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(n.statePath())
	if err != nil {
		t.Fatal(err)
	}
	for i := range 16000 {
		id := fmt.Sprintf("%032x", i+1)
		nodes[id] = entryMeta{ID: id, Parent: nsRoot, Name: id + strings.Repeat("x", 190), Kind: "file"}
	}
	if err := n.save(nodes, nil); !errors.Is(err, chunkfs.ErrBudget) {
		t.Fatalf("writer accepted metadata larger than the producer can read: %v", err)
	}
	var disk nsDisk
	if err := completionRead(n.statePath(), &disk); err != nil || len(disk.Items) != 1 {
		t.Fatalf("producer cannot reload the previous tree: %v", err)
	}
	if current, err := os.ReadFile(n.statePath()); err != nil || !bytes.Equal(current, original) {
		t.Fatalf("refused tree change modified durable data: %v", err)
	}
}
