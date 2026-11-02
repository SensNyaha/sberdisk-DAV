package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func v66Stage(t *testing.T, at int64, data []byte) (string, SparseStageSpec) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "stage")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	spec := SparseStageSpec{
		Version: 1, Offset: at, Size: int64(len(data)),
		SHA256: hex.EncodeToString(digest[:]), BlockBytes: 4096,
	}
	if err := InitializeSparseStage(root, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	return root, spec
}
func TestV66OutOfOrderSinglePieceCompletionAndIdempotentRetry(t *testing.T) {
	body := bytes.Repeat([]byte("D"), (16<<10)*2+133)
	_, meta := torrentFixture(t, body)
	good := body[16<<10 : 2*(16<<10)]
	stage, spec := v66Stage(t, 16<<10, good)
	order := []int{2, 0, 3, 1}
	for k, index := range order {
		block := good[index*4096 : (index+1)*4096]
		p, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 1, stage, index, block)
		if err != nil {
			t.Fatalf("slot %d: %v", index, err)
		}
		if p.Ready != (k == len(order)-1) {
			t.Fatalf("unexpected ready after slot %d: %+v", index, p)
		}
		if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 1, stage, index, block); err != nil {
			t.Fatalf("idempotent replay rejected at %d: %v", index, err)
		}
	}
	p, err := InspectSparseStage(context.Background(), stage)
	if err != nil || !p.Ready || p.ReceivedBytes != spec.Size {
		t.Fatalf("not complete %+v %v", p, err)
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 1, stage); err != nil {
		t.Fatal(err)
	}
	altered := bytes.Repeat([]byte("z"), 4096)
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 1, stage, 2, altered); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("conflicting replay was accepted: %v", err)
	}
}
func TestV66FinalBadTorrentHashNeverPublishesBlock(t *testing.T) {
	body := bytes.Repeat([]byte("E"), 16<<10)
	_, meta := torrentFixture(t, body)
	stage, _ := v66Stage(t, 0, body)
	bad := meta
	bad.PieceHashes = append([][20]byte(nil), meta.PieceHashes...)
	bad.PieceHashes[0][0] ^= 0x80
	for i := 0; i < 3; i++ {
		if _, err := PutTorrentV1SinglePieceBlock(context.Background(), bad, 0, stage, i, body[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), bad, 0, stage, 3, body[3*4096:]); !errors.Is(err, ErrUnverified) {
		t.Fatalf("bad torrent SHA1 should block final commit: %v", err)
	}
	if _, err := os.Stat(sparseBlockPath(stage, 3)); !os.IsNotExist(err) {
		t.Fatalf("invalid last block persisted: %v", err)
	}
	status, err := InspectSparseStage(context.Background(), stage)
	if err != nil || status.Ready || status.Present != 3 {
		t.Fatalf("untrusted stage declared ready: %+v %v", status, err)
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, 3, body[3*4096:]); err != nil {
		t.Fatalf("valid piece could not be completed after wrong hash: %v", err)
	}
}
func TestV66IndependentSHA256AlsoRequiredBeforeFinalCommit(t *testing.T) {
	body := bytes.Repeat([]byte("G"), 16<<10)
	_, meta := torrentFixture(t, body)
	corrupt := append([]byte(nil), body...)
	corrupt[500] ^= 1
	stage, _ := v66Stage(t, 0, corrupt) // intentionally trusted wrong source bytes
	for i := 0; i < 3; i++ {
		if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, i, body[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, 3, body[3*4096:]); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("incorrect trusted SHA256 accepted: %v", err)
	}
	if _, err := os.Stat(sparseBlockPath(stage, 3)); !os.IsNotExist(err) {
		t.Fatal("wrong SHA256 committed last block")
	}
}
func TestV66RejectWrongPieceRangeAndPrematureFinalSource(t *testing.T) {
	body := bytes.Repeat([]byte("H"), (16<<10)*2+53)
	_, meta := torrentFixture(t, body)
	first := body[:16<<10]
	stage, _ := v66Stage(t, 0, first)
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 1, stage, 0, first[:4096]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("piece offset ignored: %v", err)
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, -1, first[:4096]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negative slot accepted: %v", err)
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, len(meta.PieceHashes), stage, 0, first[:4096]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad torrent index accepted: %v", err)
	}
	bad := meta
	bad.PieceLength = 0
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), bad, 0, stage, 0, first[:4096]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("malformed torrent metadata accepted: %v", err)
	}
	progress, err := InspectSparseStage(context.Background(), stage)
	if err != nil || progress.Present != 0 {
		t.Fatalf("wrong piece modified stage: %+v %v", progress, err)
	}
}
func TestV66MultiFileCrossingPieceReception(t *testing.T) {
	_, meta, all := multiTorrentFixture(t)
	piece := all[:16<<10] // crosses the first two local files at offset 9000
	stage, _ := v66Stage(t, 0, piece)
	for _, i := range []int{3, 1, 0, 2} {
		p, err := PutTorrentV1MultiPieceBlock(context.Background(), meta, 0, stage, i, piece[i*4096:(i+1)*4096])
		if err != nil {
			t.Fatal(err)
		}
		if i == 2 && !p.Ready {
			t.Fatal("cross-file piece was not verified")
		}
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), TorrentV1SingleFile{
		Length: meta.TotalLength, PieceLength: meta.PieceLength, PieceHashes: meta.PieceHashes,
	}, 0, stage); err != nil {
		t.Fatalf("double hash invalid: %v", err)
	}
	if _, err := PutTorrentV1MultiPieceBlock(context.Background(), meta, 1, stage, 0, piece[:4096]); !errors.Is(err, ErrInvalid) {
		t.Fatal("wrong multi piece index accepted")
	}
}
func TestV66LastShortPieceAndProcessRestart(t *testing.T) {
	body := bytes.Repeat([]byte("I"), (16<<10)+83)
	_, meta := torrentFixture(t, body)
	short := body[16<<10:]
	stage, _ := v66Stage(t, 16<<10, short)
	// Test-only hard child exit is analogous to v62 crash tests:
	// no in-memory state from the process remains on the next invocation.
	if env := os.Getenv("V66_CHILD_STAGE"); env != "" {
		_, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 1, env, 0, short)
		if err != nil {
			os.Exit(71)
		}
		os.Exit(0)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestV66LastShortPieceAndProcessRestart$")
	child.Env = append(os.Environ(), "V66_CHILD_STAGE="+stage)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("hard exit child failed: %v %s", err, out)
	}
	p, err := InspectSparseStage(context.Background(), stage)
	if err != nil || !p.Ready || p.Size != int64(len(short)) {
		t.Fatalf("lost complete short piece after exit: %+v %v", p, err)
	}
	if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 1, stage, 0, short); err != nil {
		t.Fatalf("retry after restart not idempotent: %v", err)
	}
}
