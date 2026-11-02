package chunkmerge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"
)

func readySparseReaderFixture(t *testing.T) (string, []byte, SparseStageSpec) {
	t.Helper()
	raw := bytes.Repeat([]byte("out-of-order-stream"), 2400)
	dir, spec := sparseFixture(t, raw, 8192)
	for i := sparseBlockCount(spec) - 1; i >= 0; i-- {
		if _, err := PutSparseBlock(context.Background(), dir, i, sparseBlock(raw, i, spec.BlockBytes)); err != nil {
			t.Fatal(err)
		}
	}
	return dir, raw, spec
}
func TestV57OpenStreamsVerifiedWithoutConcatenatingFile(t *testing.T) {
	dir, raw, spec := readySparseReaderFixture(t)
	r, gotSpec, err := OpenSparseVerifiedReader(context.Background(), dir)
	if err != nil || gotSpec != spec {
		t.Fatalf("open failed %+v %v", gotSpec, err)
	}
	if _, err := InspectSparseStage(context.Background(), dir); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("stream did not guard staging directory: %v", err)
	}
	var dst bytes.Buffer
	n, err := io.CopyBuffer(&dst, r, make([]byte, 17<<10))
	if err != nil || n != int64(len(raw)) || !bytes.Equal(dst.Bytes(), raw) {
		t.Fatalf("full bounded stream failed %d bytes %v", n, err)
	}
	if _, err := r.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("missing EOF: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("verified close failed: %v", err)
	}
	if _, err := InspectSparseStage(context.Background(), dir); err != nil {
		t.Fatalf("lock not released: %v", err)
	}
}
func TestV57EarlyCloseSignalsUnverifiedAndReleasesGuard(t *testing.T) {
	dir, _, _ := readySparseReaderFixture(t)
	r, _, err := OpenSparseVerifiedReader(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(make([]byte, 100)); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); !errors.Is(err, ErrUnverified) {
		t.Fatalf("early close accepted: %v", err)
	}
	if _, err := r.Read(make([]byte, 5)); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("read after close: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("idempotent close failed: %v", err)
	}
	if _, err := InspectSparseStage(context.Background(), dir); err != nil {
		t.Fatalf("guard leaked: %v", err)
	}
}
func TestV57UncooperativeTamperingAfterOpenFailsFinalHash(t *testing.T) {
	dir, raw, _ := readySparseReaderFixture(t)
	r, _, err := OpenSparseVerifiedReader(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	// Malicious/uncooperative owner mutates bytes after the preflight SHA256.
	if err := os.WriteFile(sparseBlockPath(dir, 0), bytes.Repeat([]byte("Z"), 8192), 0600); err != nil {
		t.Fatal(err)
	}
	n, copyErr := io.Copy(io.Discard, r)
	if !errors.Is(copyErr, ErrCorrupt) {
		t.Fatalf("streamed corrupt bytes without final error: %v", copyErr)
	}
	if n != int64(len(raw)) {
		t.Logf("stream detected tampering before EOF at %d bytes", n)
	}
	if err := r.Close(); !errors.Is(err, ErrUnverified) {
		t.Fatalf("corrupt stream marked successful: %v", err)
	}
}
func TestV57CancellationAndInvalidReadyState(t *testing.T) {
	raw := bytes.Repeat([]byte("a"), 9000)
	dir, spec := sparseFixture(t, raw, 4096)
	if _, _, err := OpenSparseVerifiedReader(context.Background(), dir); !errors.Is(err, ErrInvalid) {
		t.Fatalf("incomplete spool allowed to stream: %v", err)
	}
	for i := 0; i < sparseBlockCount(spec); i++ {
		if _, err := PutSparseBlock(context.Background(), dir, i, sparseBlock(raw, i, spec.BlockBytes)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r, _, err := OpenSparseVerifiedReader(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := r.Read(make([]byte, 300)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	if err := r.Close(); !errors.Is(err, ErrUnverified) {
		t.Fatalf("canceled reader claimed success: %v", err)
	}
}
func TestV57ReaderHoldsGuardAgainstConcurrentChanges(t *testing.T) {
	dir, raw, spec := readySparseReaderFixture(t)
	r, _, err := OpenSparseVerifiedReader(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 0, sparseBlock(raw, 0, spec.BlockBytes)); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("stage writer bypassed active reader lock: %v", err)
	}
	if err := r.Close(); !errors.Is(err, ErrUnverified) {
		t.Fatalf("incomplete stream close: %v", err)
	}
	if _, err := PutSparseBlock(context.Background(), dir, 0, sparseBlock(raw, 0, spec.BlockBytes)); err != nil {
		t.Fatalf("lock not released after Close: %v", err)
	}
}
