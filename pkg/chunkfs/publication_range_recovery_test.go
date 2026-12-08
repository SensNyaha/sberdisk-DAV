package chunkfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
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
		openAt: func(_ context.Context, offset, length int64) (io.ReadCloser, error) {
			s.opened = append(s.opened, [2]int64{offset, length})
			if s.truncated && offset >= publishedRecoveryRangeBytes && offset < 2*publishedRecoveryRangeBytes {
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
	for _, mode := range []string{"verified", "publication", "truncated", "extra-first-range", "extra-tail", "revision-changed", "budget-denied", "operations-exact"} {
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
			const neededOps = 19 // 16 full ranges, one tail, opening and closing pins
			if budget.MinimumPublishedReadOps(size) != neededOps ||
				budget.MinimumPublishedReadOps(publishedRangeRecoveryThreshold) != 1 {
				t.Fatal("published read route cost differs")
			}
			if mode == "operations-exact" {
				raw, err := os.ReadFile(filepath.Join(budget.dir, "transfer-budget.json"))
				if err != nil {
					t.Fatal(err)
				}
				digest := sha256.Sum256(raw)
				if err := budget.CarryForwardSpend(ctx, hex.EncodeToString(digest[:]), 0, MaxLiveTransferOps-neededOps); err != nil {
					t.Fatal(err)
				}
			}
			before := budget.Stats()
			var read io.ReadCloser
			var settle func() error
			if mode == "publication" {
				read, err = budget.OpenPublished(ctx, p)
			} else {
				read, settle, err = budget.OpenPublishedRecovery(ctx, p)
			}
			if mode == "budget-denied" {
				if !errors.Is(err, ErrBudget) || budget.Stats() != before || len(store.opened) != 0 {
					t.Fatal("insufficient complete-read budget was admitted", err)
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
				if mode == "truncated" && offset == publishedRecoveryRangeBytes {
					ranges = append(ranges, [2]int64{offset + length - 1, 1})
					bytes++
					break
				}
				if offset == oversizedAt {
					break
				}
			}
			stats := budget.Stats()
			if !reflect.DeepEqual(store.opened, ranges) || stats.ReservedBytes != bytes || stats.AttemptedOps-before.AttemptedOps != uint64(len(ranges)+2) {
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

type interruptedPublicationRange struct {
	prefix   []byte
	closeErr error
}

func (r interruptedPublicationRange) Read(p []byte) (int, error) {
	return copy(p, r.prefix), io.ErrUnexpectedEOF
}

func (r interruptedPublicationRange) Close() error { return r.closeErr }

func TestPublishedRangeRetriesExactRemainderOnce(t *testing.T) {
	payload := strings.Repeat("original signed bytes\n", 256)
	size := int64(len(payload))
	const prefix = 3
	for _, mode := range []string{"open 502", "open signed 422", "persistent signed 422", "metadata 422", "partial response", "persistent", "retry budget exhausted", "identity changes"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			limit := 2 * size
			if mode == "retry budget exhausted" {
				limit = size
			}
			store := OfflineStore{Root: t.TempDir()}
			b, err := NewTransferBudget(store, t.TempDir(), "range-remainder", limit, 4096, DefaultLiveObjectMax)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			var opened [][2]int64
			var proofClosed int
			proof := publishedRangeRecovery{
				openAt: func(_ context.Context, off, length int64) (io.ReadCloser, error) {
					opened = append(opened, [2]int64{off, length})
					if mode == "persistent signed 422" || mode == "open signed 422" && len(opened) == 1 {
						return nil, &sdk.APIError{Operation: "signed download", StatusCode: http.StatusUnprocessableEntity}
					}
					if mode == "metadata 422" {
						return nil, &sdk.APIError{Operation: "list files", StatusCode: http.StatusUnprocessableEntity}
					}
					if mode == "persistent" || mode == "open 502" && len(opened) == 1 {
						return nil, &sdk.APIError{Operation: "signed download", StatusCode: http.StatusBadGateway}
					}
					if len(opened) == 1 {
						var closeErr error
						if mode == "identity changes" {
							closeErr = ErrCorrupt
						}
						return interruptedPublicationRange{prefix: []byte(payload[:prefix]), closeErr: closeErr}, nil
					}
					return io.NopCloser(strings.NewReader(payload[off : off+length])), nil
				},
				close: func() error { proofClosed++; return nil },
			}
			r := &publishedRangeReader{ctx: ctx, budget: b, proof: proof, size: size}
			got, err := io.ReadAll(r)
			want := [][2]int64{{0, size}}
			var wantErr error
			switch mode {
			case "open 502", "persistent", "open signed 422", "persistent signed 422":
				want = append(want, [2]int64{0, size})
			case "partial response":
				want = append(want, [2]int64{prefix, size - prefix})
			case "retry budget exhausted":
				wantErr = ErrBudget
			case "identity changes":
				wantErr = ErrCorrupt
			}
			if mode == "persistent" {
				if !sdk.IsSignedDownloadStatus(err, http.StatusBadGateway) {
					t.Fatal("persistent failure lost signed status", err)
				}
			} else if mode == "persistent signed 422" || mode == "metadata 422" {
				var response *sdk.APIError
				if !errors.As(err, &response) || response.StatusCode != http.StatusUnprocessableEntity ||
					sdk.IsSignedDownloadStatus(err, http.StatusUnprocessableEntity) != (mode == "persistent signed 422") {
					t.Fatal("terminal 422 lost its origin", err)
				}
			} else if !errors.Is(err, wantErr) || wantErr == nil && string(got) != payload {
				t.Fatal("range result differs", err)
			}
			if err != nil {
				if n, repeated := r.Read(make([]byte, 1)); n != 0 || repeated == nil {
					t.Fatal("terminal range error did not stop further reads")
				}
			}
			if closeErr := r.Close(); closeErr != nil || proofClosed != 1 || !reflect.DeepEqual(opened, want) {
				t.Fatalf("identity pin or exact ranges differ: %v %v", opened, closeErr)
			}
			var reserved int64
			for _, window := range want {
				reserved += window[1]
			}
			if stats := b.Stats(); stats.ReservedBytes != reserved || stats.AttemptedOps != uint64(len(want)+1) {
				t.Fatalf("retry was not separately metered: %+v", stats)
			}
		})
	}
}
