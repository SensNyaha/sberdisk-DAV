package main

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const testRoot = "/_go_sberdisk_rwtest_v111_1234567890abcdef"

type resumeStore struct {
	data map[string][]byte
	puts int
}

func (s *resumeStore) Get(_ context.Context, k string) ([]byte, error) {
	if p, ok := s.data[k]; ok {
		return p, nil
	}
	return nil, &sdk.APIError{StatusCode: 404}
}
func (s *resumeStore) PutOnce(_ context.Context, k string, p []byte) error {
	if _, ok := s.data[k]; ok {
		return errors.New("duplicate immutable upload")
	}
	s.puts++
	s.data[k] = append([]byte(nil), p...)
	return nil
}

func TestV112ResumeOnlyWritesMissingAfterIndependentExistingReadback(t *testing.T) {
	s := &resumeStore{data: map[string][]byte{}}
	for i := 0; i < 9; i++ {
		s.data[key(i)] = sample(testRoot, i)
	}
	if err := prepareSource(context.Background(), s, testRoot, true); err != nil {
		t.Fatal(err)
	}
	if s.puts != 1 || len(s.data) != 10 {
		t.Fatal("existing immutable sources were uploaded again")
	}
	if err := prepareSource(context.Background(), s, testRoot, true); err != nil || s.puts != 1 {
		t.Fatal("complete resume repeated an upload")
	}
}

func TestV112CorruptExistingBlockPreventsEvenMissingBlockUpload(t *testing.T) {
	s := &resumeStore{data: map[string][]byte{}}
	for i := 1; i < 10; i++ {
		s.data[key(i)] = sample(testRoot, i)
	}
	s.data[key(9)][0] ^= 1
	if err := prepareSource(context.Background(), s, testRoot, true); !errors.Is(err, chunkfs.ErrCorrupt) || s.puts != 0 {
		t.Fatal("resume wrote before checking all existing content")
	}
}

func TestCanaryDiagnosticsRetainStatusWithoutLeakingTransportData(t *testing.T) {
	err := errors.Join(sdk.ErrSandboxUploadOutcomeUncertain, &sdk.APIError{StatusCode: 502}, errors.New("https://private.invalid/?token=secret"))
	if got := classify(err); got != "uncertain_upload_no_retry_http_502" {
		t.Fatal(got)
	}
	if got := classify(errors.Join(sdk.ErrSandboxUploadOutcomeUncertain, context.DeadlineExceeded)); got != "uncertain_upload_no_retry_deadline" {
		t.Fatal(got)
	}
	if got := classify(x509.UnknownAuthorityError{}); got != "operation_failed_state_retained_cause_tls_unknown_authority" {
		t.Fatal(got)
	}
}

type fakeCloud struct {
	chunkfs.OfflineStore
	gets, posts int
	corrupt     bool
	loseReply   bool
	started     bool
}

func (f *fakeCloud) Get(_ context.Context, _ string) ([]byte, error) {
	if f.started {
		return nil, errors.New("source GET after POST started")
	}
	p := sample(testRoot, f.gets)
	f.gets++
	if f.corrupt {
		p[0] ^= 1
	}
	return p, nil
}
func (f *fakeCloud) PutStreamOnce(ctx context.Context, key string, n int64, r io.Reader) error {
	f.started = true
	f.posts++
	if err := f.OfflineStore.PutStreamOnce(ctx, key, n, r); err != nil {
		return err
	}
	if f.loseReply {
		return errors.New("lost final response")
	}
	return nil
}

func setup(t *testing.T) (string, *fakeCloud) {
	t.Helper()
	dir := t.TempDir()
	if err := exclusiveFile(filepath.Join(dir, "receipt.json"), expected(testRoot)); err != nil {
		t.Fatal(err)
	}
	return dir, &fakeCloud{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(t.TempDir(), "cloud")}}
}

func TestSpoolCanaryLostFinalReplyNeverRepeatsPostAndReadOnlyVerifyWorks(t *testing.T) {
	dir, c := setup(t)
	c.loseReply = true
	if err := publish(context.Background(), c, dir, testRoot); err == nil {
		t.Fatal("lost response reported as success")
	}
	if c.gets != 10 || c.posts != 1 {
		t.Fatalf("unexpected source/POST counts: %d %d", c.gets, c.posts)
	}
	if err := publish(context.Background(), c, dir, testRoot); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("retry accepted: %v", err)
	}
	if c.gets != 10 || c.posts != 1 {
		t.Fatal("uncertain upload replayed")
	}
	if err := verify(context.Background(), c, testRoot); err != nil {
		t.Fatal(err)
	}
	if c.posts != 1 {
		t.Fatal("verification mutated cloud")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "receipt.json" && e.Name() != "final-intent.json" {
			t.Fatalf("scratch leaked: %s", e.Name())
		}
	}
}

func TestSpoolCanaryCorruptSourceDoesNotCreateIntentOrPost(t *testing.T) {
	dir, c := setup(t)
	c.corrupt = true
	if err := publish(context.Background(), c, dir, testRoot); !errors.Is(err, chunkfs.ErrCorrupt) {
		t.Fatalf("corruption accepted: %v", err)
	}
	if c.posts != 0 {
		t.Fatal("POST before source verification")
	}
	if _, err := os.Stat(filepath.Join(dir, "final-intent.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("source failure created intent")
	}
}

func TestSpoolCanaryReceiptCannotBeReboundOrReset(t *testing.T) {
	dir, c := setup(t)
	if _, err := readReceipt(dir, "/_go_sberdisk_rwtest_v111_aaaaaaaaaaaaaaaa"); err == nil {
		t.Fatal("receipt rebound to another root")
	}
	if err := exclusiveFile(filepath.Join(dir, "receipt.json"), expected(testRoot)); !errors.Is(err, os.ErrExist) {
		t.Fatal("receipt overwritten")
	}
	if err := os.WriteFile(filepath.Join(dir, "receipt.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publish(context.Background(), c, dir, testRoot); err == nil || c.gets != 0 || c.posts != 0 {
		t.Fatal("bad receipt caused cloud I/O")
	}
}
