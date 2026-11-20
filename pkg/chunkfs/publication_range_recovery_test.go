package chunkfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

type recoveryZeroReader struct{}

func (recoveryZeroReader) ReadAt(out []byte, _ int64) (int, error) {
	clear(out)
	return len(out), nil
}

type rangeRecoveryFixture struct {
	OfflineStore
	opened            [][2]int64
	truncated         bool
	oversizedAt       int64
	revisionChanged   bool
	verified, settled int
}

func (s *rangeRecoveryFixture) preparePublishedRangeRecovery(context.Context, Publication) (publishedRangeRecovery, error) {
	return publishedRangeRecovery{
		openAt: func(offset, length int64) (io.ReadCloser, error) {
			s.opened = append(s.opened, [2]int64{offset, length})
			if s.truncated && offset == publishedRecoveryRangeBytes {
				length--
			}
			if s.oversizedAt == offset {
				length++
			}
			return io.NopCloser(io.NewSectionReader(recoveryZeroReader{}, offset, length)), nil
		},
		close: func() error {
			s.verified++
			if s.revisionChanged {
				return ErrCorrupt
			}
			return nil
		},
		settle: func() error { s.settled++; return nil },
	}, nil
}

func TestBudgetedPublicationRecoveryStreamsPinnedRanges(t *testing.T) {
	const size = publishedRangeRecoveryThreshold + 37
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(recoveryZeroReader{}, 0, size)); err != nil {
		t.Fatal(err)
	}
	digest := hex.EncodeToString(h.Sum(nil))
	p := Publication{strings.Repeat("a", 32), "files/ordinary.bin", size, digest}
	expected := FinalRecord{Key: p.Key, Size: p.Size, SHA256: p.SHA256}
	for _, mode := range []string{"verified", "publication", "truncated", "extra-first-range", "extra-tail", "revision-changed", "budget-denied"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			oversizedAt := int64(-1)
			switch mode {
			case "extra-first-range":
				oversizedAt = 0
			case "extra-tail":
				oversizedAt = size - 37
			}
			store := &rangeRecoveryFixture{OfflineStore: OfflineStore{Root: t.TempDir()}, truncated: mode == "truncated",
				oversizedAt: oversizedAt, revisionChanged: mode == "revision-changed"}
			limit := size
			if mode == "budget-denied" {
				limit--
			}
			budget, err := NewTransferBudget(store, t.TempDir(), "offline-range-recovery", limit, 4096, DefaultLiveObjectMax)
			if err != nil {
				t.Fatal(err)
			}
			defer budget.Close()
			// The offline provider stands in for the larger ordinary SberDisk tier.
			budget.maxFinal = size
			var read io.ReadCloser
			var settle func() error
			if mode == "publication" {
				read, err = budget.OpenPublished(ctx, p)
			} else {
				read, settle, err = budget.OpenPublishedRecovery(ctx, p)
			}
			if mode == "budget-denied" {
				if !errors.Is(err, ErrBudget) || budget.Stats().AttemptedOps != 0 {
					t.Fatal("insufficient total payload was admitted", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			err = verifyFinalStream(expected, read)
			var want error
			switch mode {
			case "truncated":
				want = io.ErrUnexpectedEOF
			case "extra-first-range", "extra-tail", "revision-changed":
				want = ErrCorrupt
			}
			if !errors.Is(err, want) || store.settled != 0 || store.verified != 1 {
				t.Fatalf("range proof err=%v close=%d settlement=%d", err, store.verified, store.settled)
			}
			var ranges [][2]int64
			var bytes int64
			for offset := int64(0); offset < size; offset += publishedRecoveryRangeBytes {
				length := min(publishedRecoveryRangeBytes, size-offset)
				ranges = append(ranges, [2]int64{offset, length})
				bytes += length
				if offset == oversizedAt || (mode == "truncated" && len(ranges) == 2) {
					break
				}
			}
			stats := budget.Stats()
			if !reflect.DeepEqual(store.opened, ranges) || stats.ReservedBytes != bytes || stats.AttemptedOps != uint64(len(ranges)+2) {
				t.Fatalf("range accounting differs: ranges=%v stats=%+v", store.opened, stats)
			}
			if err == nil && mode != "publication" {
				if err = settle(); err != nil || store.settled != 1 {
					t.Fatal("local settlement after verified proof failed", err)
				}
			}
		})
	}
}
