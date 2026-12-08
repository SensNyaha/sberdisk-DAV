//go:build linux

package main

import (
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type writeProgressReport struct {
	phase    chunkfs.WritePhase
	returned bool
}

func TestSlowWriteProgressQuietFastReturn(t *testing.T) {
	reports := make(chan writeProgressReport, 4)
	_, finish := watchTreeWrite(t.Context(), time.Hour, time.Hour, func(p chunkfs.WritePhase, _ time.Duration, returned bool) {
		reports <- writeProgressReport{p, returned}
	})
	finish()
	finish()
	select {
	case r := <-reports:
		t.Fatalf("unexpected report %+v", r)
	default:
	}
}

func TestSlowWriteProgressReportsBoundedPhases(t *testing.T) {
	reports := make(chan writeProgressReport, 8)
	ctx, finish := watchTreeWrite(t.Context(), 20*time.Millisecond, 50*time.Millisecond, func(p chunkfs.WritePhase, _ time.Duration, returned bool) {
		reports <- writeProgressReport{p, returned}
	})
	defer finish()
	chunkfs.MarkWritePhase(ctx, chunkfs.WriteVolumeLock)
	next := func() writeProgressReport {
		t.Helper()
		select {
		case report := <-reports:
			return report
		case <-time.After(5 * time.Second):
			t.Fatal("missing diagnostic")
			return writeProgressReport{}
		}
	}
	if got := next(); got != (writeProgressReport{chunkfs.WriteVolumeLock, false}) {
		t.Fatalf("first phase %+v", got)
	}
	chunkfs.MarkWritePhase(ctx, chunkfs.WritePressureUpload)
	for i := 0; i < 2; i++ {
		if got := next(); got.returned {
			t.Fatalf("unexpected return %+v", got)
		}
	}
	chunkfs.MarkWritePhase(ctx, chunkfs.WritePressureVerify)
	finish()
	if got := next(); got != (writeProgressReport{chunkfs.WritePressureVerify, true}) {
		t.Fatalf("return phase %+v", got)
	}
	finish()
	select {
	case extra := <-reports:
		t.Fatalf("extra report %+v", extra)
	case <-time.After(120 * time.Millisecond):
	}
}
