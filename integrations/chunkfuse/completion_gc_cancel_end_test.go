//go:build linux

package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// On the very last successful GET, a cancellation may arrive before
// the proof collector returns to GC or purge admission. It MUST NOT
// return success, even with no sources or one worker.
func TestRunCleanupChecksRejectsCancellationAfterLastSuccessfulRead(t *testing.T) {
	for _, tc := range []struct {
		name           string
		count, workers int
	}{
		{"empty", 0, 0},
		{"single", 1, 1},
		{"serial_four", 4, 1},
		{"four_parallel", 4, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var seen atomic.Int32
			barrier := make(chan struct{})
			if tc.count == 0 {
				cancel()
			}
			err := runCleanupChecks(ctx, tc.count, tc.workers, func(ctx context.Context, i int) error {
				if seen.Add(1) == int32(tc.count) {
					cancel()
					close(barrier)
				}
				// Serial checks cannot use a barrier: only parallel
				// workers need to rendezvous at the last read.
				if tc.workers > 1 {
					<-barrier
				}
				return nil
			})
			if !errors.Is(err, context.Canceled) || int(seen.Load()) != tc.count {
				t.Fatalf("canceled proof falsely succeeded: observed=%d/%d err=%v", seen.Load(), tc.count, err)
			}
		})
	}
}

func TestRunCleanupChecksDoesNotMisclassifyCompleteProofOrOriginalError(t *testing.T) {
	for _, tc := range []struct {
		name           string
		count, workers int
	}{
		{"empty", 0, 0},
		{"serial", 5, 1},
		{"parallel", 8, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var seen atomic.Int32
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			err := runCleanupChecks(ctx, tc.count, tc.workers, func(context.Context, int) error {
				seen.Add(1)
				return nil
			})
			if err != nil || int(seen.Load()) != tc.count {
				t.Fatalf("valid proof rejected: got=%d/%d err=%v", seen.Load(), tc.count, err)
			}
		})
	}
	original := errors.New("checksum failed")
	err := runCleanupChecks(t.Context(), 4, 4, func(context.Context, int) error {
		return original
	})
	if !errors.Is(err, original) {
		t.Fatalf("original integrity failure lost to cancellation: %v", err)
	}
}
