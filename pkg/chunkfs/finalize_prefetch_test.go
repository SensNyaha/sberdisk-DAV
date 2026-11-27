package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

type v105LatencySource struct {
	OfflineStore
	pause  time.Duration
	reads  atomic.Int64
	failAt int64
}

func (s *v105LatencySource) Get(ctx context.Context, key string) ([]byte, error) {
	k := s.reads.Add(1)
	if s.failAt > 0 && k >= s.failAt {
		return nil, errors.New("injected remote GET failure before final PUT")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(s.pause):
	}
	return s.OfflineStore.Get(ctx, key)
}

type v105SensitiveFinalStore struct {
	FinalStore
	initialLimit time.Duration
	uploads      atomic.Int64
	firstRead    time.Duration
}

func (s *v105SensitiveFinalStore) PutStreamOnce(ctx context.Context, key string, size int64, src io.Reader) error {
	s.uploads.Add(1)
	b := make([]byte, 1)
	start := time.Now()
	n, err := src.Read(b)
	s.firstRead = time.Since(start)
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("multipart body failed to yield first byte")
	}
	if s.firstRead > s.initialLimit {
		return fmt.Errorf("HTTP 502 simulated: delayed multipart body for %s", s.firstRead)
	}
	return s.FinalStore.PutStreamOnce(ctx, key, size, io.MultiReader(bytes.NewReader(b), src))
}
func TestV105FinalizePrimesCloudGETBeforeStartingMultipartPOST(t *testing.T) {
	v, offline, expected, _ := finalFixture(t)
	defer v.Close()
	delayed := &v105LatencySource{OfflineStore: offline, pause: 90 * time.Millisecond}
	v.store = delayed
	simulated := &v105SensitiveFinalStore{FinalStore: offline, initialLimit: 45 * time.Millisecond}
	v.finalStore = simulated
	key := fmt.Sprintf("final/%s/prefetch-v105.bin", v.m.VolumeID)
	started := time.Now()
	if err := v.Finalize(context.Background(), key, int64(len(expected)), digest(expected)); err != nil {
		t.Fatalf("remote-sensitive cloud multipart not warmed before PUT: %v", err)
	}
	if delayed.reads.Load() < 8 {
		t.Fatalf("first verification and prefetch did not each GET immutable chunks: %d", delayed.reads.Load())
	}
	if simulated.uploads.Load() != 1 || simulated.firstRead > 45*time.Millisecond {
		t.Fatalf("multipart was not immediately ready after prefetch: uploads=%d firstRead=%s", simulated.uploads.Load(), simulated.firstRead)
	}
	if time.Since(started) < 500*time.Millisecond {
		t.Fatal("GET latency was not actually exercised")
	}
	rec, ok := v.FinalState()
	if !ok || !rec.Verified {
		t.Fatal("prefetched final not marked independently verified")
	}
	// A streaming producer must leave zero chunk garbage only after
	// separately approved GC; here nothing has been deleted yet.
	got, err := offline.OpenFinal(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	buf, err := io.ReadAll(got)
	_ = got.Close()
	if err != nil || !bytes.Equal(buf, expected) {
		t.Fatal("unexpected ordinary final bytes")
	}
	t.Logf("V105_SLOW_CLOUD_GET_PREFETCH_FAST_MULTIPART_START_PASS get_calls=%d initial_read=%s", delayed.reads.Load(), simulated.firstRead)
}
func TestV105RemoteGETFailureBeforeFinalIntent(t *testing.T) {
	for _, tc := range []struct {
		name                string
		afterCompleteDigest bool
		phase               error
	}{
		{name: "verify", phase: ErrFinalSourceVerification},
		{name: "prepare_body", afterCompleteDigest: true, phase: ErrFinalBodyPreparation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, offline, expected, _ := finalFixture(t)
			defer v.Close()
			failAt := int64(1)
			if tc.afterCompleteDigest {
				failAt += int64(len(v.RemoteBlocks()))
			}
			delayed := &v105LatencySource{OfflineStore: offline, failAt: failAt}
			v.store = delayed
			simulated := &v105SensitiveFinalStore{FinalStore: offline, initialLimit: time.Second}
			v.finalStore = simulated
			key := fmt.Sprintf("final/%s/no-post-on-source-error.bin", v.m.VolumeID)
			err := v.Finalize(t.Context(), key, int64(len(expected)), digest(expected))
			if !errors.Is(err, tc.phase) || errors.Is(err, ErrPending) {
				t.Fatalf("failed remote GET lost its pre-intent phase: %v", err)
			}
			if _, exists := v.FinalState(); exists || simulated.uploads.Load() != 0 {
				t.Fatal("failed remote GET created a final intent or sent an upload")
			}
		})
	}
}
