package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func b64Int(n int64) []byte  { return []byte(fmt.Sprintf("i%de", n)) }
func b64Str(v []byte) []byte { return []byte(fmt.Sprintf("%d:%s", len(v), v)) }
func b64Dict(fields map[string][]byte) []byte {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b bytes.Buffer
	b.WriteByte('d')
	for _, k := range keys {
		b.Write(b64Str([]byte(k)))
		b.Write(fields[k])
	}
	b.WriteByte('e')
	return b.Bytes()
}
func torrentFixture(t *testing.T, body []byte) ([]byte, TorrentV1SingleFile) {
	t.Helper()
	var hashes []byte
	const span = 16 << 10
	for off := 0; off < len(body); off += span {
		end := off + span
		if end > len(body) {
			end = len(body)
		}
		h := sha1.Sum(body[off:end])
		hashes = append(hashes, h[:]...)
	}
	info := b64Dict(map[string][]byte{
		"name":         b64Str([]byte("fixture.dat")),
		"length":       b64Int(int64(len(body))),
		"piece length": b64Int(span),
		"pieces":       b64Str(hashes),
	})
	torrent := b64Dict(map[string][]byte{"announce": b64Str([]byte("http://localhost/announce")), "info": info})
	parsed, err := ParseTorrentV1SingleFile(torrent)
	if err != nil {
		t.Fatal(err)
	}
	return torrent, parsed
}
func TestV64ValidSingleFilePieceHashesAndRawInfoHash(t *testing.T) {
	raw := bytes.Repeat([]byte("Torrent v1 piece bytes "), 2500)
	torrent, m := torrentFixture(t, raw)
	if m.Name != "fixture.dat" || m.Length != int64(len(raw)) || m.PieceLength != 16<<10 || len(m.PieceHashes) < 2 {
		t.Fatalf("invalid decoded fields: %+v", m)
	}
	prefix := []byte("4:info")
	start := bytes.Index(torrent, prefix)
	if start < 0 {
		t.Fatal("info missing")
	}
	// Raw info hash excludes the enclosing top-level dictionary.
	info := torrent[start+len(prefix) : len(torrent)-1]
	expected := sha1.Sum(info)
	if m.InfoHash != hex.EncodeToString(expected[:]) {
		t.Fatalf("raw info digest mismatch %s", m.InfoHash)
	}
	for i := range m.PieceHashes {
		if err := VerifyTorrentV1Piece(context.Background(), m, i, bytes.NewReader(raw)); err != nil {
			t.Fatalf("piece %d failed: %v", i, err)
		}
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "fixture.dat")
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	count, err := VerifyTorrentV1LocalFile(context.Background(), m, file)
	if err != nil || count != len(m.PieceHashes) {
		t.Fatalf("local file verification failed: %d %v", count, err)
	}
}
func TestV64DetectCorruptedPieceTruncationAndWrongFileSize(t *testing.T) {
	raw := bytes.Repeat([]byte("z"), 16<<10*2+71)
	_, m := torrentFixture(t, raw)
	corrupted := append([]byte(nil), raw...)
	corrupted[16<<10+50] ^= 1
	if err := VerifyTorrentV1Piece(context.Background(), m, 1, bytes.NewReader(corrupted)); !errors.Is(err, ErrUnverified) {
		t.Fatalf("tampered piece accepted: %v", err)
	}
	if err := VerifyTorrentV1Piece(context.Background(), m, 2, bytes.NewReader(raw[:len(raw)-4])); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("truncated tail accepted: %v", err)
	}
	if err := VerifyTorrentV1Piece(context.Background(), m, -1, bytes.NewReader(raw)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if err := VerifyTorrentV1Piece(context.Background(), m, len(m.PieceHashes), bytes.NewReader(raw)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	dir := t.TempDir()
	wrong := filepath.Join(dir, "data")
	if err := os.WriteFile(wrong, raw[:len(raw)-1], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyTorrentV1LocalFile(context.Background(), m, wrong); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong size accepted: %v", err)
	}
	if err := os.Remove(wrong); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", wrong); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyTorrentV1LocalFile(context.Background(), m, wrong); !errors.Is(err, ErrInvalid) {
		t.Fatalf("symlink accepted: %v", err)
	}
}
func TestV64ParseRejectsAmbiguousMalformedAndNoncanonicalMetadata(t *testing.T) {
	raw := bytes.Repeat([]byte("A"), 16<<10)
	torrent, parsed := torrentFixture(t, raw)
	pieceBytes := parsed.PieceHashes[0][:]
	good := map[string][]byte{
		"name": b64Str([]byte("file.dat")), "length": b64Int(int64(len(raw))),
		"piece length": b64Int(16 << 10), "pieces": b64Str(pieceBytes),
	}
	cases := [][]byte{
		[]byte(""), []byte("d4:infoi1ee"),
		append(append([]byte(nil), torrent...), []byte("garbage")...),
		append([]byte(nil), torrent[:len(torrent)-1]...),
		[]byte("d4:infoi0e4:infoi1ee"),            // duplicate top-level keys
		[]byte("d4:infoi01ee"),                    // noncanonical integer
		[]byte("d4:infoi-0ee"),                    // noncanonical negative zero
		[]byte("d4:info999999999999999999999:xe"), // length overflow
		[]byte("d4:info3:abce"),                   // info not dictionary
	}
	with := func(key string, value []byte) []byte {
		fields := map[string][]byte{}
		for k, v := range good {
			fields[k] = v
		}
		fields[key] = value
		return b64Dict(map[string][]byte{"info": b64Dict(fields)})
	}
	cases = append(cases,
		with("name", b64Str([]byte("../escape"))),
		with("name", b64Str([]byte("a/b"))),
		with("name", b64Str([]byte("bad\\name"))),
		with("name", b64Str([]byte(".."))),
		with("name", b64Str([]byte("trailing."))),
		with("name", b64Str([]byte{0xff})),
		with("length", b64Int(0)),
		with("length", b64Int(1<<41)),
		with("piece length", b64Int(3<<10)),
		with("piece length", b64Int(8<<10)),
		with("piece length", b64Int(128<<20)),
		with("pieces", b64Str([]byte("not-a-hash"))),
		with("pieces", b64Str(append(pieceBytes, pieceBytes...))),
		with("meta version", b64Int(2)),
		with("files", []byte("le")),
		with("file tree", []byte("de")),
	)
	for i, data := range cases {
		if _, err := ParseTorrentV1SingleFile(data); !errors.Is(err, ErrInvalid) {
			t.Fatalf("malformed torrent case %d accepted: %v", i, err)
		}
	}
	if _, err := ParseTorrentV1SingleFile(bytes.Repeat([]byte("X"), int(MaxTorrentMetadataBytes)+1)); !errors.Is(err, ErrInvalid) {
		t.Fatal("oversized torrent accepted")
	}
}
func TestV64LocalMetadataFileAndCanceledVerification(t *testing.T) {
	raw := bytes.Repeat([]byte("c"), 16<<10)
	torrent, m := torrentFixture(t, raw)
	dir := t.TempDir()
	path := filepath.Join(dir, "file.torrent")
	if err := os.WriteFile(path, torrent, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadTorrentV1SingleFile(path)
	if err != nil || got.InfoHash != m.InfoHash {
		t.Fatalf("read metadata mismatch %+v %v", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := VerifyTorrentV1Piece(ctx, m, 0, bytes.NewReader(raw)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", path); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadTorrentV1SingleFile(path); !errors.Is(err, ErrInvalid) {
		t.Fatalf("metadata symlink accepted: %v", err)
	}
	if _, err := ParseTorrentV1SingleFile([]byte(strings.Repeat("l", 100) + "e")); !errors.Is(err, ErrInvalid) {
		t.Fatal("recursive bencode bomb accepted")
	}
}

func TestV64TorrentPieceMatchesBoundedSparseStageWithSeparateSHA256(t *testing.T) {
	raw := bytes.Repeat([]byte("P"), (16<<10)*2+83)
	_, meta := torrentFixture(t, raw)
	piece := raw[16<<10 : 2*(16<<10)]
	digest := sha256.Sum256(piece)
	root := t.TempDir()
	dir := filepath.Join(root, "stage")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	spec := SparseStageSpec{Version: 1, Offset: 16 << 10, Size: int64(len(piece)),
		SHA256: hex.EncodeToString(digest[:]), BlockBytes: 4096}
	if err := InitializeSparseStage(dir, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 1, dir); !errors.Is(err, ErrInvalid) {
		t.Fatalf("incomplete sparse stage passed torrent check: %v", err)
	}
	for i := 3; i >= 0; i-- {
		if _, err := PutSparseBlock(context.Background(), dir, i, piece[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 1, dir); err != nil {
		t.Fatalf("verified SHA256+SHA1 failed: %v", err)
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 0, dir); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong torrent piece offset accepted: %v", err)
	}
	meta.PieceHashes[1][0] ^= 1
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 1, dir); !errors.Is(err, ErrUnverified) {
		t.Fatalf("torrent SHA1 mismatch accepted despite matching local SHA256: %v", err)
	}
	if err := os.WriteFile(sparseBlockPath(dir, 0), bytes.Repeat([]byte("X"), 4096), 0600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 1, dir); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt local SHA256 ignored: %v", err)
	}
}
func TestV64FinalShortTorrentPieceCanBeStagedWithoutPadding(t *testing.T) {
	raw := bytes.Repeat([]byte("F"), (16<<10)*2+83)
	_, meta := torrentFixture(t, raw)
	tail := raw[2*(16<<10):]
	digest := sha256.Sum256(tail)
	dir := filepath.Join(t.TempDir(), "last")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	spec := SparseStageSpec{Version: 1, Offset: int64(2 * (16 << 10)), Size: int64(len(tail)),
		SHA256: hex.EncodeToString(digest[:]), BlockBytes: 4096}
	if err := InitializeSparseStage(dir, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 0, tail); err != nil {
		t.Fatal(err)
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 2, dir); err != nil {
		t.Fatalf("valid final short piece rejected: %v", err)
	}
}
