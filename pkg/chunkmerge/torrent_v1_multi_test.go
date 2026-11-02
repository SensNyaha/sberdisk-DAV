package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func b64List(values ...[]byte) []byte {
	out := []byte{'l'}
	for _, v := range values {
		out = append(out, v...)
	}
	return append(out, 'e')
}
func b64MultiEntry(length int64, path ...string) []byte {
	var components [][]byte
	for _, name := range path {
		components = append(components, b64Str([]byte(name)))
	}
	return b64Dict(map[string][]byte{"length": b64Int(length), "path": b64List(components...)})
}
func multiTorrentFixture(t *testing.T) ([]byte, TorrentV1MultiFile, []byte) {
	t.Helper()
	a := bytes.Repeat([]byte("a"), 9000)
	b := bytes.Repeat([]byte("b"), 13000)
	c := bytes.Repeat([]byte("c"), 20000)
	combined := append(append(append([]byte(nil), a...), b...), c...)
	root := t.TempDir()
	folder := filepath.Join(root, "myfiles", "folder")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		filepath.Join(folder, "a.bin"):              a,
		filepath.Join(folder, "b.bin"):              b,
		filepath.Join(root, "myfiles", "c.bin"):     c,
		filepath.Join(root, "myfiles", "empty.dat"): {},
	} {
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var hashes []byte
	for start := 0; start < len(combined); start += 16 << 10 {
		end := start + 16<<10
		if end > len(combined) {
			end = len(combined)
		}
		h := sha1.Sum(combined[start:end])
		hashes = append(hashes, h[:]...)
	}
	info := b64Dict(map[string][]byte{
		"name":         b64Str([]byte("myfiles")),
		"piece length": b64Int(16 << 10),
		"pieces":       b64Str(hashes),
		"files": b64List(
			b64MultiEntry(int64(len(a)), "folder", "a.bin"),
			b64MultiEntry(int64(len(b)), "folder", "b.bin"),
			b64MultiEntry(int64(len(c)), "c.bin"),
			b64MultiEntry(0, "empty.dat"),
		),
	})
	torrent := b64Dict(map[string][]byte{"info": info})
	metadata, err := ParseTorrentV1MultiFile(torrent)
	if err != nil {
		t.Fatal(err)
	}
	return []byte(root), metadata, combined
}
func TestV65MultiFilePiecesCrossBoundariesWithoutConcatenatedSpool(t *testing.T) {
	rootBytes, metadata, combined := multiTorrentFixture(t)
	root := string(rootBytes)
	if metadata.Name != "myfiles" || metadata.TotalLength != int64(len(combined)) ||
		len(metadata.PieceHashes) != 3 || len(metadata.Files) != 4 {
		t.Fatalf("bad multi metadata %+v", metadata)
	}
	reader, err := openTorrentV1MultiReader(metadata, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct{ off, n int }{{0, 500}, {8900, 500}, {21900, 500}, {32700, 400}} {
		buf := make([]byte, pair.n)
		got, err := reader.ReadAt(buf, int64(pair.off))
		if err != nil || got != pair.n || !bytes.Equal(buf, combined[pair.off:pair.off+pair.n]) {
			t.Fatalf("global ReadAt %d failed %d %v", pair.off, got, err)
		}
	}
	count, err := VerifyTorrentV1MultiFiles(context.Background(), metadata, root)
	if err != nil || count != 3 {
		t.Fatalf("multi pieces not verified: count=%d %v", count, err)
	}
	// No concatenated movie file was created.
	if _, err := os.Stat(filepath.Join(root, "myfiles", "full-concatenated.bin")); !os.IsNotExist(err) {
		t.Fatal("unexpected full data spool")
	}
	short := make([]byte, 20)
	n, err := reader.ReadAt(short, int64(len(combined)-8))
	if n != 8 || !errors.Is(err, io.EOF) || !bytes.Equal(short[:8], combined[len(combined)-8:]) {
		t.Fatalf("EOF across logical boundary incorrect n=%d err=%v", n, err)
	}
}
func TestV65RejectDamagedAndMissingUnderlyingFiles(t *testing.T) {
	rootBytes, metadata, _ := multiTorrentFixture(t)
	root := string(rootBytes)
	path := filepath.Join(root, "myfiles", "folder", "b.bin")
	f, err := os.OpenFile(path, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("X"), 0); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	count, err := VerifyTorrentV1MultiFiles(context.Background(), metadata, root)
	if !errors.Is(err, ErrUnverified) || count != 0 {
		t.Fatalf("changed first-crossing piece accepted: %d %v", count, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyTorrentV1MultiFiles(context.Background(), metadata, root); err == nil {
		t.Fatal("missing listed file silently ignored")
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(root, "myfiles", "c.bin"), path); err != nil {
			t.Fatal(err)
		}
		if _, err := VerifyTorrentV1MultiFiles(context.Background(), metadata, root); !errors.Is(err, ErrInvalid) {
			t.Fatalf("symlink file accepted: %v", err)
		}
	}
}
func TestV65RejectUnsafeHybridAndConflictingMultiPaths(t *testing.T) {
	_, meta, combined := multiTorrentFixture(t)
	hashes := make([]byte, 0, 60)
	for off := 0; off < len(combined); off += 16 << 10 {
		end := off + 16<<10
		if end > len(combined) {
			end = len(combined)
		}
		h := sha1.Sum(combined[off:end])
		hashes = append(hashes, h[:]...)
	}
	base := map[string][]byte{
		"name":         b64Str([]byte("myfiles")),
		"pieces":       b64Str(hashes),
		"piece length": b64Int(16 << 10),
		"files":        b64List(b64MultiEntry(9000, "a"), b64MultiEntry(33000, "b")),
	}
	cases := []struct {
		desc string
		edit func(map[string][]byte)
	}{
		{"hybrid", func(m map[string][]byte) { m["meta version"] = b64Int(2) }},
		{"both length and files", func(m map[string][]byte) { m["length"] = b64Int(42000) }},
		{"file tree", func(m map[string][]byte) { m["file tree"] = []byte("de") }},
		{"duplicate path", func(m map[string][]byte) { m["files"] = b64List(b64MultiEntry(9, "a"), b64MultiEntry(41991, "a")) }},
		{"ancestor conflict", func(m map[string][]byte) { m["files"] = b64List(b64MultiEntry(9, "a"), b64MultiEntry(41991, "a", "b")) }},
		{"traversal", func(m map[string][]byte) { m["files"] = b64List(b64MultiEntry(42000, "..", "x")) }},
		{"backslash", func(m map[string][]byte) { m["files"] = b64List(b64MultiEntry(42000, "x\\y")) }},
		{"absolute", func(m map[string][]byte) { m["files"] = b64List(b64MultiEntry(42000, "/tmp")) }},
		{"empty list", func(m map[string][]byte) { m["files"] = []byte("le") }},
		{"all zero length", func(m map[string][]byte) { m["files"] = b64List(b64MultiEntry(0, "empty")) }},
		{"negative", func(m map[string][]byte) { m["files"] = b64List(b64MultiEntry(-1, "a")) }},
		{"wrong aggregate piece count", func(m map[string][]byte) { m["files"] = b64List(b64MultiEntry(16384, "a")) }},
	}
	for i, tc := range cases {
		fields := map[string][]byte{}
		for k, v := range base {
			fields[k] = v
		}
		tc.edit(fields)
		torrent := b64Dict(map[string][]byte{"info": b64Dict(fields)})
		if _, err := ParseTorrentV1MultiFile(torrent); !errors.Is(err, ErrInvalid) {
			t.Fatalf("unsafe multi %d %s accepted: %v", i, tc.desc, err)
		}
	}
	if meta.TotalLength != 42000 {
		t.Fatal(fmt.Sprintf("fixture size changed %d", meta.TotalLength))
	}
}
func TestV65CancelAndDirectorySymlinkRefused(t *testing.T) {
	rootBytes, metadata, _ := multiTorrentFixture(t)
	root := string(rootBytes)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := VerifyTorrentV1MultiFiles(ctx, metadata, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	if runtime.GOOS != "windows" {
		original := filepath.Join(root, "myfiles", "folder")
		moved := original + "-real"
		if err := os.Rename(original, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, original); err != nil {
			t.Fatal(err)
		}
		if _, err := VerifyTorrentV1MultiFiles(context.Background(), metadata, root); !errors.Is(err, ErrInvalid) {
			t.Fatalf("symlinked intermediate directory accepted: %v", err)
		}
	}
}
