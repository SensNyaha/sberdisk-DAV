package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"reflect"
	"testing"
)

func TestTorrentPieceAuditCompleteMismatchMap(t *testing.T) {
	const span = 16 << 10
	seed := bytes.Repeat([]byte{0x73}, 3*span+37)
	_, meta := torrentFixture(t, seed)
	actual := bytes.Clone(seed)
	clear(actual[span : 2*span])
	actual[2*span+2] ^= 1
	h := sha256.Sum256(actual)
	got, err := AuditTorrentV1Stream(t.Context(), meta, bytes.NewReader(actual))
	if err != nil || !reflect.DeepEqual(got.Verified, []bool{true, false, false, true}) || got.VerifiedPieces != 2 || got.VerifiedBytes != span+37 || got.SnapshotSHA256 != hex.EncodeToString(h[:]) {
		t.Fatal("complete audit differs", got, err)
	}
	all, err := AuditTorrentV1Stream(t.Context(), meta, bytes.NewReader(seed))
	if err != nil || all.VerifiedPieces != 4 || all.VerifiedBytes != int64(len(seed)) {
		t.Fatal("complete file not verified", err)
	}
}

type auditReaderFunc func([]byte) (int, error)

func (f auditReaderFunc) Read(p []byte) (int, error) { return f(p) }

func TestTorrentPieceAuditRejectsIncompleteEvidence(t *testing.T) {
	seed := bytes.Repeat([]byte{0x43}, (16<<10)+37)
	_, meta := torrentFixture(t, seed)
	failure := errors.New("source failure")
	fullErr := bytes.NewReader(seed)
	tailErr := bytes.NewReader(seed)
	for _, tc := range []struct {
		name string
		src  io.Reader
		want error
	}{
		{"short", bytes.NewReader(seed[:len(seed)-1]), io.ErrUnexpectedEOF},
		{"trailing", bytes.NewReader(append(bytes.Clone(seed), 1)), ErrCorrupt},
		{"no_progress", auditReaderFunc(func([]byte) (int, error) { return 0, nil }), io.ErrNoProgress},
		{"invalid_count", auditReaderFunc(func(p []byte) (int, error) { return len(p) + 1, nil }), ErrCorrupt},
		{"full_read_with_error", auditReaderFunc(func(p []byte) (int, error) {
			n, e := fullErr.Read(p)
			if fullErr.Len() == 0 {
				return n, failure
			}
			return n, e
		}), failure},
		{"tail_error", auditReaderFunc(func(p []byte) (int, error) {
			if tailErr.Len() == 0 {
				return 0, failure
			}
			return tailErr.Read(p)
		}), failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := AuditTorrentV1Stream(t.Context(), meta, tc.src)
			if !errors.Is(err, tc.want) || got.Verified != nil || got.VerifiedPieces != 0 || got.VerifiedBytes != 0 || got.SnapshotSHA256 != "" {
				t.Fatal("partial result escaped", got, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := AuditTorrentV1Stream(ctx, meta, bytes.NewReader(seed)); !errors.Is(err, context.Canceled) || got.Verified != nil {
		t.Fatal("canceled audit admitted", err)
	}
	bad := meta
	bad.PieceHashes = bad.PieceHashes[:1]
	if got, err := AuditTorrentV1Stream(t.Context(), bad, bytes.NewReader(seed)); !errors.Is(err, ErrInvalid) || got.Verified != nil {
		t.Fatal("bad metadata admitted", err)
	}
}

func TestTorrentPieceAuditHandlesFragmentedReads(t *testing.T) {
	seed := bytes.Repeat([]byte{0x55}, (16<<10)+37)
	_, meta := torrentFixture(t, seed)
	source := bytes.NewReader(seed)
	got, err := AuditTorrentV1Stream(t.Context(), meta, auditReaderFunc(func(p []byte) (int, error) {
		n, e := source.Read(p[:min(13, len(p))])
		if source.Len() == 0 {
			return n, io.EOF
		}
		return n, e
	}))
	if err != nil || got.VerifiedPieces != 2 || got.VerifiedBytes != int64(len(seed)) {
		t.Fatal(got, err)
	}
}
