//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkmerge"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type retainedAuditReader struct {
	io.ReaderAt
	offsets []int64
}

func TestRetainedReceivedAuditKernelSparsePartialFile(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE required")
	}
	const block = chunkmerge.TransmissionResumeBlockBytes
	const piece = 4 * block
	const size = 2*piece + 5
	base, mount := t.TempDir(), t.TempDir()
	n, err := openNamespaceWithConfig(filepath.Join(base, "state"), chunkfs.OfflineStore{Root: filepath.Join(base, "cloud")}, block, 2*block, 3*block, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	entry, err := n.create(nsRoot, "partial.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	seed := largeStockSeed{size: size}
	data := make([]byte, size)
	if _, err := seed.ReadAt(data, 0); err != nil {
		t.Fatal(err)
	}
	if err := n.Truncate(t.Context(), entry.ID, size); err != nil {
		t.Fatal(err)
	}
	for _, span := range [][2]int64{{block, 2 * block}, {2 * piece, size}} {
		if got, err := n.WriteAt(t.Context(), entry.ID, data[span[0]:span[1]], span[0]); err != nil || int64(got) != span[1]-span[0] {
			t.Fatal("stage received bytes", got, err)
		}
	}
	if err := n.Sync(t.Context(), entry.ID); err != nil {
		t.Fatal(err)
	}
	server, err := fs.Mount(mount, &treeDir{ns: n, id: nsRoot}, &fs.Options{MountOptions: fuse.MountOptions{Options: []string{"ro"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Unmount(); err != nil {
			t.Error(err)
		}
		server.Wait()
	}()
	fd, err := os.Open(filepath.Join(mount, "partial.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	meta := completionTorrent{PieceLength: piece, Files: []completionFile{{"partial.bin", size}}}
	for at := int64(0); at < size; at += piece {
		meta.Hashes = append(meta.Hashes, sha1.Sum(data[at:min(at+piece, size)]))
	}
	claims := make([]bool, 9)
	claims[1], claims[8] = true, true
	got, err := auditRetainedReceivedBlocks(t.Context(), fd, seed, meta, claims)
	if err != nil || got.ReceivedBlocks != 2 || got.MissingBlocks != 7 || got.VerifiedBytes != block+5 {
		t.Fatal("kernel partial audit failed", got, err)
	}
	write, err := os.OpenFile(filepath.Join(mount, "partial.bin"), os.O_WRONLY, 0)
	if write != nil {
		write.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatal("audit mount accepted writes", err)
	}
}

func TestOriginalRetainedResumePiece57ClaimsReadOnly(t *testing.T) {
	if os.Getenv("SBERDISK_ORIGINAL_RESUME_CLAIM_AUDIT") != "1" {
		t.Skip("explicit original local resume audit")
	}
	const file = "/var/lib/sberdav-v1-large-a18a432/sberdav-v1-stock512-b1f19e6e099041e0-live/large-ordinary/stock/client/resume/1b81c81a87d2b4c806749ecf98309280c0e30d2a.resume"
	const expected = "8704deead47a2bc9be31ec6a1c2fe3ed40b59bf5b18920a9c757f3282fb3fa95"
	if stockSHA256(t, file, 1<<20) != expected {
		t.Fatal("original saved resume changed")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := chunkmerge.ParseTransmission4ResumeBlocks(raw, (512<<20)-37)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, have := range claims {
		if have {
			count++
		}
	}
	if count != 28175 || len(claims) != 32768 {
		t.Fatal("unexpected original block claims", count, len(claims))
	}
	for _, have := range claims[57*16 : 58*16] {
		if have {
			t.Fatal("piece57 unexpectedly claimed received")
		}
	}
	if stockSHA256(t, file, 1<<20) != expected {
		t.Fatal("local read changed resume")
	}
	t.Logf("ORIGINAL_RESUME_CLAIM_AUDIT_PASS received_blocks=%d missing_blocks=%d piece57_received=0 corruption_from_piece57_unproven=true source_sha256=%s", count, len(claims)-count, expected)
}

func (r *retainedAuditReader) ReadAt(p []byte, at int64) (int, error) {
	r.offsets = append(r.offsets, at)
	return r.ReaderAt.ReadAt(p, at)
}

func TestRetainedReceivedAuditAllowsMissingButRejectsClaimedCorruption(t *testing.T) {
	const block = chunkmerge.TransmissionResumeBlockBytes
	const piece = 4 * block
	size := 2*piece + 5
	seed := largeStockSeed{size: size}
	want := make([]byte, size)
	if n, err := seed.ReadAt(want, 0); err != nil || int64(n) != size {
		t.Fatal(err)
	}
	meta := completionTorrent{PieceLength: piece, Files: []completionFile{{"fixture", size}}}
	for at := int64(0); at < size; at += piece {
		meta.Hashes = append(meta.Hashes, sha1.Sum(want[at:min(at+piece, size)]))
	}
	claims := make([]bool, 9)
	claims[1], claims[8] = true, true
	actual := bytes.Repeat([]byte{9}, int(size)) // Missing bytes need not equal seed.
	copy(actual[block:2*block], want[block:2*block])
	copy(actual[2*piece:], want[2*piece:])
	reader := &retainedAuditReader{ReaderAt: bytes.NewReader(actual)}
	got, err := auditRetainedReceivedBlocks(t.Context(), reader, seed, meta, claims)
	if err != nil || got.ReceivedBlocks != 2 || got.MissingBlocks != 7 || got.VerifiedBytes != block+5 || len(reader.offsets) != 2 || reader.offsets[0] != 0 || reader.offsets[1] != 2*piece {
		t.Fatal("partial source incorrectly audited", got, reader.offsets, err)
	}
	actual[block+1] ^= 1
	if _, err := auditRetainedReceivedBlocks(t.Context(), bytes.NewReader(actual), seed, meta, claims); err == nil || !strings.Contains(err.Error(), "received block mismatch index=1") {
		t.Fatal("claimed corrupt bytes accepted", err)
	}
	for i := range claims {
		claims[i] = false
	}
	reader = &retainedAuditReader{ReaderAt: bytes.NewReader(nil)}
	if got, err := auditRetainedReceivedBlocks(t.Context(), reader, seed, meta, claims); err != nil || len(reader.offsets) != 0 || got.MissingBlocks != 9 {
		t.Fatal("missing source was read or classified as corrupt", got, err)
	}
	meta.Hashes[1][0] ^= 1
	if _, err := auditRetainedReceivedBlocks(t.Context(), reader, seed, meta, claims); err == nil || !strings.Contains(err.Error(), "original seed differs from torrent") {
		t.Fatal("untrusted seed was accepted", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := auditRetainedReceivedBlocks(ctx, reader, seed, meta, claims); err != context.Canceled {
		t.Fatal("cancelled audit continued", err)
	}
}
