package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenCandidateRestrictedToRealVFSDataFile(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	data := filepath.Join(cache, "vfs", "remote")
	meta := filepath.Join(cache, "vfsMeta")
	outside := filepath.Join(root, "outside.bin")
	for _, dir := range []string{data, meta} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	legitimate := filepath.Join(data, "pending.bin")
	for _, f := range []string{legitimate, outside, filepath.Join(meta, "meta.bin")} {
		if err := os.WriteFile(f, []byte("mock"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ok, err := openCandidate(cache, legitimate)
	if err != nil {
		t.Fatalf("valid VFS cache file rejected: %v", err)
	}
	ok.Close()
	for _, bad := range []string{outside, filepath.Join(meta, "meta.bin"), data, cache} {
		f, err := openCandidate(cache, bad)
		if f != nil {
			f.Close()
		}
		if err == nil {
			t.Errorf("invalid candidate path accepted")
		}
	}
	link := filepath.Join(data, "symlink")
	if err := os.Symlink(legitimate, link); err != nil {
		t.Fatal(err)
	}
	f, err := openCandidate(cache, link)
	if f != nil {
		f.Close()
	}
	if err == nil {
		t.Fatal("candidate symlink accepted")
	}
	pathEscape := filepath.Join(data, "..", "..", "..", "outside.bin")
	f, err = openCandidate(cache, pathEscape)
	if f != nil {
		f.Close()
	}
	if err == nil {
		t.Fatal("cache prefix escape accepted")
	}
}
