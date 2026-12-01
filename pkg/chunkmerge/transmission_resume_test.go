package chunkmerge

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

func TestTransmissionResumeUsesReceivedBlocksNotCheckedPieces(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		size int64
		want []bool
	}{
		{"d8:progressd6:blocks4:none6:pieces3:allee", 4 * TransmissionResumeBlockBytes, []bool{false, false, false, false}},
		{"d8:progressd6:blocks3:all6:pieces4:noneee", 3*TransmissionResumeBlockBytes + 5, []bool{true, true, true, true}},
		{"d8:progressd4:have3:allee", TransmissionResumeBlockBytes, []bool{true}},
		{"d8:progressd6:blocks1:\xa0ee", 4 * TransmissionResumeBlockBytes, []bool{true, false, true, false}},
		{"d8:progressd6:blocks0:ee", TransmissionResumeBlockBytes, []bool{false}},
	} {
		got, err := ParseTransmission4ResumeBlocks([]byte(tc.raw), tc.size)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatal("received bitmap differs", got, tc.want, err)
		}
	}
	got, err := ParseTransmission4ResumeBlocks([]byte("d8:progressd6:blocks1:\x80ee"), 16*TransmissionResumeBlockBytes)
	if err != nil || len(got) != 16 || !got[0] {
		t.Fatal("short bitmap rejected", err)
	}
	for _, have := range got[1:] {
		if have {
			t.Fatal("omitted trailing bits were treated as received")
		}
	}
}

func TestClearTransmissionResumeProgress(t *testing.T) {
	const prefix = "d11:destination4:/mnt4:name4:file8:progress"
	const suffix = "8:uploadedi1ee"
	for _, progress := range []string{
		"d6:blocks3:all6:mtimesli1700000000ee6:pieces3:alle",
		"d4:have3:all6:pieces3:alle",
		"d6:blocks1:\xa06:pieces3:alle",
		"d6:blocks4:none6:pieces4:nonee",
	} {
		raw := []byte(prefix + progress + suffix)
		original := bytes.Clone(raw)
		got, err := ClearTransmission4ResumeProgress(raw, 4*TransmissionResumeBlockBytes)
		want := prefix + "d6:blocks4:none6:pieces4:nonee" + suffix
		if err != nil || string(got) != want || !bytes.Equal(raw, original) {
			t.Fatal("progress or unrelated resume fields differ", err)
		}
		again, err := ClearTransmission4ResumeProgress(got, 4*TransmissionResumeBlockBytes)
		if err != nil || !bytes.Equal(again, got) {
			t.Fatal("clear not idempotent", err)
		}
		claims, err := ParseTransmission4ResumeBlocks(got, 4*TransmissionResumeBlockBytes)
		if err != nil || !reflect.DeepEqual(claims, []bool{false, false, false, false}) {
			t.Fatal("claims retained", err)
		}
		got[0] = 'x'
		if !bytes.Equal(raw, original) {
			t.Fatal("returned bytes alias original")
		}
	}
}

func TestTransmissionResumeRejectsAmbiguousOrUnboundedClaims(t *testing.T) {
	for _, raw := range []string{
		"", "de", "d8:progressde", "d8:progressd6:pieces3:allee",
		"d8:progressd6:blocks i1eee", "d8:progressd6:blocks1:\xffee",
		"d8:progressd6:blocks2:\x80\x00ee", "d8:progressd6:blocks3:all6:blocks4:noneee",
		"d8:progressd6:blocks3:alleex", "d8:progressd4:have4:noneee",
	} {
		if _, err := ParseTransmission4ResumeBlocks([]byte(raw), TransmissionResumeBlockBytes); err == nil {
			t.Fatal("invalid claim accepted", fmt.Sprintf("%q", raw))
		}
		if got, err := ClearTransmission4ResumeProgress([]byte(raw), TransmissionResumeBlockBytes); got != nil || err == nil {
			t.Fatal("invalid resume accepted for rewrite")
		}
	}
	for _, size := range []int64{0, -1, TransmissionResumeBlockBytes*(1<<20) + 1} {
		if _, err := ParseTransmission4ResumeBlocks([]byte("d8:progressd6:blocks3:allee"), size); err == nil {
			t.Fatal("unbounded size accepted", size)
		}
	}
}
