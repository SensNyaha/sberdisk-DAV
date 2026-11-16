package chunkfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"testing"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

type failedImmutableStore struct {
	OfflineStore
	puts  int
	cause error
}

func (s *failedImmutableStore) PutOnce(context.Context, string, []byte) error {
	s.puts++
	return s.cause
}

func TestV114ImmutableFailurePreservesCauseAndDoesNotRepeatPut(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := &failedImmutableStore{OfflineStore: OfflineStore{Root: filepath.Join(dir, "cloud")}, cause: errors.Join(sdk.ErrSandboxUploadOutcomeUncertain, &sdk.APIError{Operation: "/upload/multisessions", StatusCode: 429})}
	v, err := Open(Options{Dir: filepath.Join(dir, "volume"), BlockBytes: 4096, MaxStageBytes: 8192, Store: s})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if _, err = v.WriteAt(ctx, make([]byte, 4096), 0); err != nil {
		t.Fatal(err)
	}
	err = v.Sync(ctx)
	if !errors.Is(err, ErrPending) || !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) || !sdk.IsStatus(err, 429) {
		t.Fatalf("immutable cause lost: %v", err)
	}
	if err = v.Sync(ctx); !errors.Is(err, ErrPending) || s.puts != 1 || v.StageBytes() != 4096 {
		t.Fatal("uncertain immutable PUT was replayed or journal lost")
	}
}

type failedFinalStore struct {
	FinalStore
	putError  error
	readError error
	puts      int
}

func (s *failedFinalStore) PutStreamOnce(ctx context.Context, k string, n int64, r io.Reader) error {
	s.puts++
	if s.putError != nil {
		return s.putError
	}
	return s.FinalStore.PutStreamOnce(ctx, k, n, r)
}
func (s *failedFinalStore) OpenFinal(ctx context.Context, k string) (io.ReadCloser, error) {
	if s.readError != nil {
		return nil, s.readError
	}
	return s.FinalStore.OpenFinal(ctx, k)
}

func TestV114FinalFailurePreservesProviderCauseWithoutRepeatingPost(t *testing.T) {
	v, store, p, _ := finalFixture(t)
	defer v.Close()
	diagnostic := &sdk.UploadTransportError{Stage: "multipart", Kind: "timeout"}
	fault := &failedFinalStore{FinalStore: store, putError: errors.Join(sdk.ErrSandboxUploadOutcomeUncertain, &sdk.APIError{Operation: "/upload/file/{sessionId}", StatusCode: 503}, diagnostic)}
	v.finalStore = fault
	k := fmt.Sprintf("final/%s/v114-error.bin", v.VolumeID())
	err := v.Finalize(context.Background(), k, int64(len(p)), digest(p))
	var got *sdk.UploadTransportError
	if !errors.Is(err, ErrPending) || !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) || !sdk.IsStatus(err, 503) || !errors.As(err, &got) || got != diagnostic {
		t.Fatalf("provider cause lost: %v", err)
	}
	if err = v.Finalize(context.Background(), k, int64(len(p)), digest(p)); !errors.Is(err, ErrPending) || fault.puts != 1 {
		t.Fatal("typed cause allowed repeat final POST")
	}
}

func TestV114VerificationAuthFailureRecoversByReadOnlyAfterOnePost(t *testing.T) {
	v, store, p, _ := finalFixture(t)
	defer v.Close()
	fault := &failedFinalStore{FinalStore: store, readError: &sdk.APIError{Operation: "/download/file/{id}", StatusCode: 401}}
	v.finalStore = fault
	k := fmt.Sprintf("final/%s/v114-read-auth.bin", v.VolumeID())
	err := v.Finalize(context.Background(), k, int64(len(p)), digest(p))
	if !errors.Is(err, ErrPending) || !sdk.IsStatus(err, 401) || fault.puts != 1 {
		t.Fatalf("verification status lost: %v", err)
	}
	fault.readError = nil
	if err = v.RecoverFinal(context.Background()); err != nil || fault.puts != 1 {
		t.Fatalf("read-only recovery failed/repeated POST: %v", err)
	}
	r, ok := v.FinalState()
	if !ok || !r.Verified {
		t.Fatal("independently read final not verified")
	}
}
