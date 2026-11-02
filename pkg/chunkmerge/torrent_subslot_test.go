package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func v70Setup(t *testing.T, body []byte, slotBytes, fragmentBytes int64) (TorrentV1SingleFile, string, string) {
	t.Helper()
	sha := sha1.Sum(body)
	meta := TorrentV1SingleFile{
		Name: "fixture.bin", Length: int64(len(body)), PieceLength: int64(len(body)),
		PieceHashes: [][20]byte{sha}, InfoHash: strings.Repeat("a", 40)}
	stage := v69CustomStage(t, 0, body, slotBytes)
	spool := filepath.Join(t.TempDir(), "spool")
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(context.Background(), meta, 0, stage, spool, 0, fragmentBytes); err != nil {
		t.Fatal(err)
	}
	return meta, stage, spool
}
func TestV70OutOfOrderFragmentsDurableStagePromotion(t *testing.T) {
	payload := bytes.Repeat([]byte("Z"), 64<<10)
	meta, stage, spool := v70Setup(t, payload, 64<<10, 16<<10)
	if err := InitializeTorrentV1SingleSubslot(context.Background(), meta, 0, stage, spool, 0, 16<<10); err != nil {
		t.Fatalf("idempotent init failed %v", err)
	}
	for n, index := range []int{2, 0, 3, 1} {
		at := int64(index) * (16 << 10)
		data := payload[at : at+(16<<10)]
		got, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 16<<10, at, data)
		if err != nil {
			t.Fatalf("fragment %d: %v", index, err)
		}
		if got.Complete != (n == 3) || got.Present != n+1 {
			t.Fatalf("wrong arrival progress %+v", got)
		}
		if n == 3 && !got.StageReady {
			t.Fatalf("complete SHA256+SHA1 stage not ready: %+v", got)
		}
	}
	state, err := InspectTorrentSubslot(context.Background(), spool)
	if err != nil || state.Present != 4 || !state.Complete {
		t.Fatalf("staged spool invalid %+v %v", state, err)
	}
	if err := VerifyTorrentV1SparsePiece(context.Background(), meta, 0, stage); err != nil {
		t.Fatal(err)
	}
	at := int64(2 * (16 << 10))
	same, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 16<<10, at, payload[at:at+(16<<10)])
	if err != nil || !same.StageReady {
		t.Fatalf("replay failed %+v %v", same, err)
	}
	if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 16<<10, at, bytes.Repeat([]byte("X"), 16<<10)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("conflicting replay accepted %v", err)
	}
}
func TestV70ShortFinalPieceAndInvalidPeerRanges(t *testing.T) {
	payload := bytes.Repeat([]byte("X"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 16<<10)
	for _, tc := range []struct {
		at   int64
		body []byte
	}{
		{-1, []byte("x")}, {100, bytes.Repeat([]byte("x"), 1024)},
		{0, []byte("x")}, {16384, []byte("x")},
	} {
		if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 16<<10, tc.at, tc.body); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid peer block at %d len %d accepted %v", tc.at, len(tc.body), err)
		}
	}
	p, err := InspectTorrentSubslot(context.Background(), spool)
	if err != nil || p.Present != 0 {
		t.Fatalf("invalid requests created files %+v %v", p, err)
	}
	if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 16<<10, 0, payload); err != nil {
		t.Fatal(err)
	}
	// Last torrent piece is only 83 bytes, but the peer request unit is 1024.
	tail := bytes.Repeat([]byte("Y"), 83)
	_, tailMeta := torrentFixture(t, append(bytes.Repeat([]byte("A"), 16<<10), tail...))
	tailStage := v69CustomStage(t, 16<<10, tail, 4096)
	tailDir := filepath.Join(t.TempDir(), "tail-spool")
	if err := os.Mkdir(tailDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(context.Background(), tailMeta, 1, tailStage, tailDir, 0, 1024); err != nil {
		t.Fatal(err)
	}
	got, err := PutTorrentV1SinglePeerFragment(context.Background(), tailMeta, 1, tailStage, tailDir, 0, 1024, 0, tail)
	if err != nil || !got.Complete || !got.StageReady {
		t.Fatalf("short final piece failed %+v %v", got, err)
	}
}
func TestV70DamagedFragmentBlocksStageCommit(t *testing.T) {
	payload := bytes.Repeat([]byte("T"), 64<<10)
	meta, stage, spool := v70Setup(t, payload, 64<<10, 16<<10)
	for i := 0; i < 3; i++ {
		at := int64(i) * (16 << 10)
		if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 16<<10, at, payload[at:at+(16<<10)]); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(subslotFragmentPath(spool, 0), bytes.Repeat([]byte("B"), 16<<10), 0600); err != nil {
		t.Fatal(err)
	}
	last := payload[3*(16<<10):]
	if _, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 16<<10, 3*(16<<10), last); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("bad fragment promoted to verified stage: %v", err)
	}
	if _, err := os.Stat(sparseBlockPath(stage, 0)); !os.IsNotExist(err) {
		t.Fatalf("damaged stage slot committed: %v", err)
	}
	status, err := InspectTorrentSubslot(context.Background(), spool)
	if err != nil || !status.Complete {
		t.Fatalf("untrusted complete spool should be inspectable: %+v %v", status, err)
	}
	if _, err := PromoteTorrentV1SingleSubslot(context.Background(), meta, 0, stage, spool, 0, 16<<10); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("explicit retry bypassed SHA256: %v", err)
	}
}
func TestV70CrashResumeBetweenSubslotFragments(t *testing.T) {
	const env = "V70_CHILD_SUBSLOT"
	if spool := os.Getenv(env); spool != "" {
		payload := bytes.Repeat([]byte("M"), 16<<10)
		hash := sha1.Sum(payload)
		meta := TorrentV1SingleFile{Name: "fixture.bin", Length: 16 << 10, PieceLength: 16 << 10,
			PieceHashes: [][20]byte{hash}, InfoHash: strings.Repeat("a", 40)}
		_, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0,
			os.Getenv("V70_CHILD_STAGE"), spool, 0, 4096, 8192, payload[8192:12288])
		if err != nil {
			os.Exit(71)
		}
		os.Exit(0)
	}
	payload := bytes.Repeat([]byte("M"), 16<<10)
	meta, stage, spool := v70Setup(t, payload, 16<<10, 4096)
	child := exec.Command(os.Args[0], "-test.run=^TestV70CrashResumeBetweenSubslotFragments$")
	child.Env = append(os.Environ(), env+"="+spool, "V70_CHILD_STAGE="+stage)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child died %v: %s", err, out)
	}
	initial, err := InspectTorrentSubslot(context.Background(), spool)
	if err != nil || initial.Present != 1 || initial.Bytes != 4096 {
		t.Fatalf("durable first fragment lost: %+v %v", initial, err)
	}
	for _, at := range []int64{12288, 0, 4096} {
		got, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096, at, payload[at:at+4096])
		if err != nil {
			t.Fatal(err)
		}
		if at == 4096 && !got.StageReady {
			t.Fatalf("restart completion not verified: %+v", got)
		}
	}
	done, err := PromoteTorrentV1SingleSubslot(context.Background(), meta, 0, stage, spool, 0, 4096)
	if err != nil || !done.StageReady {
		t.Fatalf("re-promotion not idempotent: %+v %v", done, err)
	}
}
func TestV70CrossFilePieceSubslotAndSafety(t *testing.T) {
	_, multi, all := multiTorrentFixture(t)
	piece := all[:16<<10]
	stage := v69CustomStage(t, 0, piece, 16<<10)
	spool := filepath.Join(t.TempDir(), "spool")
	if err := os.Mkdir(spool, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1MultiSubslot(context.Background(), multi, 0, stage, spool, 0, 4096); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1MultiSubslot(context.Background(), multi, 1, stage, spool, 0, 4096); !errors.Is(err, ErrInvalid) {
		t.Fatalf("different multi-file piece adopted existing spool: %v", err)
	}
	lock, err := AcquireManifestLock(subslotGuard(spool))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectTorrentSubslot(context.Background(), spool); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("spool guard ignored: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{1, 3, 0, 2} {
		at := int64(i) * 4096
		got, err := PutTorrentV1MultiPeerFragment(context.Background(), multi, 0, stage, spool, 0, 4096, at, piece[at:at+4096])
		if err != nil {
			t.Fatal(err)
		}
		if i == 2 && !got.StageReady {
			t.Fatal("multi-file crossing piece never verified")
		}
	}
	if err := os.WriteFile(filepath.Join(spool, "not-owned.txt"), []byte("unknown"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectTorrentSubslot(context.Background(), spool); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unexpected spool entry ignored: %v", err)
	}
}

func TestV70CrashTempIsNotCountedAndDiscardedBeforeReplay(t *testing.T) {
	body := bytes.Repeat([]byte("J"), 16<<10)
	meta, stage, spool := v70Setup(t, body, 16<<10, 4096)
	if err := os.WriteFile(subslotTempPath(spool), []byte("uncommitted tail"), 0600); err != nil {
		t.Fatal(err)
	}
	snap, err := InspectTorrentSubslot(context.Background(), spool)
	if err != nil || snap.Present != 0 || snap.Bytes != 0 {
		t.Fatalf("temporary crash artifact was counted as coverage: %+v %v", snap, err)
	}
	got, err := PutTorrentV1SinglePeerFragment(context.Background(), meta, 0, stage, spool, 0, 4096, 0, body[:4096])
	if err != nil || got.Present != 1 {
		t.Fatalf("could not recover temp safely: %+v %v", got, err)
	}
	if _, err := os.Lstat(subslotTempPath(spool)); !os.IsNotExist(err) {
		t.Fatalf("uncommitted tail not cleared: %v", err)
	}
}
func TestV70IncorrectTorrentHashCannotPromoteTrustedSHA256(t *testing.T) {
	body := bytes.Repeat([]byte("L"), 16<<10)
	meta, stage, spool := v70Setup(t, body, 16<<10, 4096)
	// This test intentionally gives a different torrent SHA1 while keeping
	// the trusted stage SHA256. An existing spool cannot adopt the new hash.
	mutated := meta
	mutated.PieceHashes = append([][20]byte(nil), meta.PieceHashes...)
	mutated.PieceHashes[0][0] ^= 1
	if _, err := PutTorrentV1SinglePeerFragment(context.Background(), mutated, 0, stage, spool, 0, 4096, 0, body[:4096]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("foreign torrent metadata adopted by immutable spool: %v", err)
	}
	// Initializing a fresh spool against intentionally wrong hash is legal
	// metadata, but publishing its final stage block must reject SHA1.
	fresh := filepath.Join(t.TempDir(), "wrong-hash-spool")
	if err := os.Mkdir(fresh, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeTorrentV1SingleSubslot(context.Background(), mutated, 0, stage, fresh, 0, 4096); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		at := int64(i) * 4096
		_, err := PutTorrentV1SinglePeerFragment(context.Background(), mutated, 0, stage, fresh, 0, 4096, at, body[at:at+4096])
		if i < 3 && err != nil {
			t.Fatal(err)
		}
		if i == 3 && !errors.Is(err, ErrUnverified) {
			t.Fatalf("bad torrent SHA1 completed trusted stage: %v", err)
		}
	}
	if _, err := os.Lstat(sparseBlockPath(stage, 0)); !os.IsNotExist(err) {
		t.Fatalf("bad SHA1 resulted in a committed stage slot: %v", err)
	}
}
