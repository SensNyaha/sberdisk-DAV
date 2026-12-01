package chunkmerge

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"reflect"
	"testing"
)

func TestTorrentPieceRangeAuditJoin(t *testing.T) {
	const span = 16 << 10
	seed := bytes.Repeat([]byte{0x73}, 3*span+37)
	_, meta := torrentFixture(t, seed)
	actual := bytes.Clone(seed)
	clear(actual[span : 2*span])
	var ranges []TorrentPieceRangeAudit
	for _, bounds := range [][2]int{{0, 1}, {1, 3}, {3, 4}} {
		first, end := bounds[0], bounds[1]
		data := actual[first*span : min(end*span, len(actual))]
		r, e := AuditTorrentV1RangeStream(t.Context(), meta, first, end, bytes.NewReader(data))
		h := sha256.Sum256(data)
		if e != nil || r.Offset != int64(first*span) || r.Length != int64(len(data)) || r.Audit.SnapshotSHA256 != hex.EncodeToString(h[:]) {
			t.Fatal(r, e)
		}
		ranges = append(ranges, r)
	}
	got, e := JoinTorrentPieceRangeAudits(meta, ranges)
	if e != nil || !reflect.DeepEqual(got.Verified, []bool{true, false, true, true}) || got.VerifiedPieces != 3 || got.VerifiedBytes != 2*span+37 {
		t.Fatal(got, e)
	}
	got.Verified[0] = false
	if !ranges[0].Audit.Verified[0] {
		t.Fatal("joined map aliases report")
	}
	for _, tc := range []struct {
		name   string
		change func([]TorrentPieceRangeAudit) []TorrentPieceRangeAudit
	}{
		{"gap", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { return r[1:] }},
		{"truncated", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { return r[:2] }},
		{"overlap", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { r[1].FirstPiece = 0; return r }},
		{"reordered", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { r[0], r[1] = r[1], r[0]; return r }},
		{"length", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { r[2].Length++; return r }},
		{"offset", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { r[1].Offset++; return r }},
		{"digest", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit {
			r[0].Audit.SnapshotSHA256 = "fake"
			return r
		}},
		{"count", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { r[1].Audit.VerifiedPieces++; return r }},
		{"bytes", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { r[2].Audit.VerifiedBytes++; return r }},
		{"map", func(r []TorrentPieceRangeAudit) []TorrentPieceRangeAudit { r[0].Audit.Verified = nil; return r }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := tc.change(append([]TorrentPieceRangeAudit(nil), ranges...))
			got, e := JoinTorrentPieceRangeAudits(meta, bad)
			if !errors.Is(e, ErrInvalid) || got.Verified != nil || got.VerifiedPieces != 0 || got.VerifiedBytes != 0 {
				t.Fatal("partial coverage admitted", got, e)
			}
		})
	}
}

func TestTorrentPieceRangeAuditRejectsInvalidOrIncompleteInterval(t *testing.T) {
	seed := bytes.Repeat([]byte{0x61}, (16<<10)+37)
	_, meta := torrentFixture(t, seed)
	for _, bounds := range [][2]int{{-1, 1}, {0, 0}, {1, 3}, {2, 1}} {
		got, e := AuditTorrentV1RangeStream(t.Context(), meta, bounds[0], bounds[1], bytes.NewReader(seed))
		if !errors.Is(e, ErrInvalid) || got.Audit.Verified != nil {
			t.Fatal(got, e)
		}
	}
	for _, tc := range []struct {
		data []byte
		want error
	}{{seed[len(seed)-36:], io.ErrUnexpectedEOF}, {seed[len(seed)-38:], ErrCorrupt}} {
		got, e := AuditTorrentV1RangeStream(t.Context(), meta, 1, 2, bytes.NewReader(tc.data))
		if !errors.Is(e, tc.want) || got.Audit.Verified != nil || got.Length != 0 {
			t.Fatal(got, e)
		}
	}
}
