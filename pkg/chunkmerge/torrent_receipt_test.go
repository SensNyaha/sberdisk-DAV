package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func v67Fixture(t *testing.T) (TorrentV1SingleFile, string, string) {
	t.Helper()
	data := bytes.Repeat([]byte("verified piece evidence"), 1024)
	_, meta := torrentFixture(t, data)
	piece := data[:16<<10]
	stage, _ := v66Stage(t, 0, piece)
	for _, i := range []int{2, 0, 3, 1} {
		if _, err := PutTorrentV1SinglePieceBlock(context.Background(), meta, 0, stage, i, piece[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(t.TempDir(), "private-proofs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return meta, stage, filepath.Join(dir, "torrent-piece-0.json")
}
func TestV67PersistedReceiptIdempotentAndIndependentlyVerified(t *testing.T) {
	meta, stage, file := v67Fixture(t)
	record, err := AttestTorrentV1SingleSparsePiece(context.Background(), meta, 0, stage, file)
	if err != nil || record.Version != 1 || record.PieceIndex != 0 ||
		record.InfoHash != meta.InfoHash || record.Offset != 0 || record.Size != 16<<10 {
		t.Fatalf("incorrect receipt: %+v %v", record, err)
	}
	stat, err := os.Lstat(file)
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm()&0077 != 0 {
		t.Fatalf("receipt is not private: %+v %v", stat, err)
	}
	verified, err := VerifyTorrentV1SingleSparseReceipt(context.Background(), meta, 0, stage, file)
	if err != nil || verified != record {
		t.Fatalf("reverify: %+v %v", verified, err)
	}
	if _, err := AttestTorrentV1SingleSparsePiece(context.Background(), meta, 0, stage, file); err != nil {
		t.Fatal(err)
	}
	again, err := os.Lstat(file)
	if err != nil || !os.SameFile(stat, again) {
		t.Fatal("idempotent receipt was replaced")
	}
}
func TestV67RejectTamperedReceiptAndForeignInfoHash(t *testing.T) {
	meta, stage, file := v67Fixture(t)
	original, err := AttestTorrentV1SingleSparsePiece(context.Background(), meta, 0, stage, file)
	if err != nil {
		t.Fatal(err)
	}
	wrong := meta
	wrong.InfoHash = "0000000000000000000000000000000000000000"
	if _, err := VerifyTorrentV1SingleSparseReceipt(context.Background(), wrong, 0, stage, file); !errors.Is(err, ErrUnverified) {
		t.Fatalf("wrong torrent metadata accepted: %v", err)
	}
	if _, err := AttestTorrentV1SingleSparsePiece(context.Background(), wrong, 0, stage, file); !errors.Is(err, ErrInvalid) {
		t.Fatalf("receipt was overwritten by foreign torrent: %v", err)
	}
	still, err := loadTorrentReceiptLocked(file)
	if err != nil || still != original {
		t.Fatalf("original proof not retained: %+v %v", still, err)
	}
	if err := os.WriteFile(file, []byte("{\"version\":1,\"bad_field\":1}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyTorrentV1SingleSparseReceipt(context.Background(), meta, 0, stage, file); err == nil {
		t.Fatal("corrupt receipt accepted")
	}
}
func TestV67RejectUnsafeReceiptPathsAndChangedLocalStage(t *testing.T) {
	meta, stage, file := v67Fixture(t)
	if _, err := AttestTorrentV1SingleSparsePiece(context.Background(), meta, 0, stage, file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sparseBlockPath(stage, 2), bytes.Repeat([]byte("Q"), 4096), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyTorrentV1SingleSparseReceipt(context.Background(), meta, 0, stage, file); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("tampered stage was accepted: %v", err)
	}
	unrelated := filepath.Join(t.TempDir(), "unsafe-root")
	if err := os.Mkdir(unrelated, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unrelated, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := AttestTorrentV1SingleSparsePiece(context.Background(), meta, 0, stage, filepath.Join(unrelated, "r.json")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("world-readable parent admitted: %v", err)
	}
	symlink := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Dir(file), symlink); err != nil {
		t.Fatal(err)
	}
	if _, err := AttestTorrentV1SingleSparsePiece(context.Background(), meta, 0, stage, filepath.Join(symlink, "r.json")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("symlink receipt directory accepted: %v", err)
	}
}
func TestV67MultiFilePieceReceiptAfterRestart(t *testing.T) {
	_, multi, all := multiTorrentFixture(t)
	piece := all[:16<<10]
	stage, _ := v66Stage(t, 0, piece)
	for i := 0; i < 4; i++ {
		if _, err := PutTorrentV1MultiPieceBlock(context.Background(), multi, 0, stage, i, piece[i*4096:(i+1)*4096]); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(t.TempDir(), "private-receipts")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	receipt := filepath.Join(dir, "piece0.json")
	if _, err := AttestTorrentV1MultiSparsePiece(context.Background(), multi, 0, stage, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyTorrentV1MultiSparseReceipt(context.Background(), multi, 0, stage, receipt); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("V67_VERIFY_CHILD") == "1" {
		if _, err := VerifyTorrentV1MultiSparseReceipt(context.Background(), multi, 0, os.Getenv("V67_CHILD_STAGE"), os.Getenv("V67_CHILD_RECEIPT")); err != nil {
			os.Exit(71)
		}
		os.Exit(0)
	}
	// Hard exit verifies that the receipt was committed to disk.
	child := exec.Command(os.Args[0], "-test.run=^TestV67MultiFilePieceReceiptAfterRestart$")
	child.Env = append(os.Environ(),
		"V67_VERIFY_CHILD=1",
		"V67_CHILD_STAGE="+stage,
		"V67_CHILD_RECEIPT="+receipt)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("subprocess verification: %v %s", err, out)
	}
}
func TestV67IncompleteOrMismatchedStageNeverCreatesReceipt(t *testing.T) {
	data := bytes.Repeat([]byte("V"), 16<<10)
	_, meta := torrentFixture(t, data)
	stage, _ := v66Stage(t, 0, data)
	dir := filepath.Join(t.TempDir(), "proofs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "receipt.json")
	if _, err := AttestTorrentV1SingleSparsePiece(context.Background(), meta, 0, stage, file); !errors.Is(err, ErrInvalid) {
		t.Fatalf("incomplete stage attested: %v", err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("unsafe receipt created: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AttestTorrentV1SingleSparsePiece(ctx, meta, 0, stage, file); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("canceled operation wrote receipt: %v", err)
	}
}
