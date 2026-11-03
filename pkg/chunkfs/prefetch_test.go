package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

type countingPrefetchReader struct {
	src   *bytes.Reader
	total atomic.Int64
}

func (r *countingPrefetchReader) Read(b []byte) (int, error) {
	n, err := r.src.Read(b)
	r.total.Add(int64(n))
	return n, err
}
func (r *countingPrefetchReader) Close() error { return nil }
func TestV105FixedWindowPrimeAndExactStreamingLargerThanWindow(t *testing.T) {
	const window int64 = 4 * prefetchPartBytes
	const size int64 = 9*prefetchPartBytes + 123
	original := bytes.Repeat([]byte("cloud-prefetch-fixed-window"), int(size/27)+1)
	original = original[:size]
	source := &countingPrefetchReader{src: bytes.NewReader(original)}
	p, err := NewPrefetchedReader(context.Background(), source, size, window)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Warm(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Producer may have one in-flight part while its bounded channel is
	// full; it may never read ahead by the full logical file size.
	if got := source.total.Load(); got < window || got > window+prefetchPartBytes {
		t.Fatalf("warmup broke fixed-window memory admission read=%d cap=%d", got, window)
	}
	// Read with arbitrary consumers, not aligned to chunk boundaries.
	var got bytes.Buffer
	dst := make([]byte, 713)
	for {
		n, e := p.Read(dst)
		if n > 0 {
			_, _ = got.Write(dst[:n])
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if n == 0 {
			t.Fatal("no-progress read")
		}
	}
	if !bytes.Equal(got.Bytes(), original) {
		t.Fatal("prefetched content differs")
	}
	if got.Len() != len(original) {
		t.Fatalf("bytes lost: %d", got.Len())
	}
	t.Log("V105_PREFETCH_FIXED_WINDOW_OVER_NINE_BLOCKS_BYTE_EXACT_PASS")
}
func TestV105TruncatedCloudSourceRefusedBeforeMultipartIntent(t *testing.T) {
	original := bytes.Repeat([]byte{0x7e}, int(prefetchPartBytes))
	p, err := NewPrefetchedReader(context.Background(), io.NopCloser(bytes.NewReader(original)),
		2*prefetchPartBytes, 4*prefetchPartBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Warm(context.Background()); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated remote GET incorrectly primed: %v", err)
	}
	t.Log("V105_TRUNCATED_SOURCE_BEFORE_INTENT_FAILS_CLOSED")
}
func TestV105RejectedWindowAndCancellation(t *testing.T) {
	for _, window := range []int64{0, prefetchPartBytes - 1, 2*prefetchPartBytes + 1, 17 << 20} {
		_, err := NewPrefetchedReader(context.Background(),
			io.NopCloser(bytes.NewReader(nil)), 0, window)
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad window %d accepted: %v", window, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r, err := NewPrefetchedReader(ctx, io.NopCloser(bytes.NewReader(make([]byte, 20<<20))),
		20<<20, FinalPrefetchBytes)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Warm(ctx); err != nil {
		t.Fatal(err)
	}
	cancel()
	done := make(chan struct{})
	go func() { r.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled prefetch goroutine did not stop")
	}
	t.Log("V105_PREFETCH_CANCEL_RELEASES_BOUNDED_WORKER")
}
