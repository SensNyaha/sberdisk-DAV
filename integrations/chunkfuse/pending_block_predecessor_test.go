//go:build linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPendingRotationPredecessorFileRequiresExactPrivateBlock(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "predecessor.bin")
	const block = 4096
	want := bytes.Repeat([]byte{17}, block)
	if err := os.WriteFile(file, want, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := readRotationPredecessor(file, block); err != nil || !bytes.Equal(got, want) {
		t.Fatal("exact private proof rejected", err)
	}
	link := filepath.Join(dir, "proof-link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []string{link, dir, "relative-proof.bin", filepath.Join(dir, "missing")} {
		if _, err := readRotationPredecessor(candidate, block); err == nil {
			t.Fatal("unsafe proof file accepted", candidate)
		}
	}
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readRotationPredecessor(file, block); err == nil {
		t.Fatal("public proof file accepted")
	}
	if err := os.Chmod(file, 0600); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{0, block - 1, block + 1} {
		if err := os.WriteFile(file, make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readRotationPredecessor(file, block); err == nil {
			t.Fatal("wrong-size proof accepted", size)
		}
	}
}
