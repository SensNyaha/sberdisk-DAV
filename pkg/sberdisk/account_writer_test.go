package sberdisk

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccountWriterRequiresExplicitOptInAndRWClient(t *testing.T) {
	credentials := fakeSource{c: Credentials{Authorization: "unit-test-only"}}
	writable, err := New(credentials)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewSandboxWriterWithJournal(writable, "/", t.TempDir()); err == nil {
		t.Fatal("sandbox constructor accepted account root")
	}
	if _, err := NewAccountWriterWithJournal(writable, false, t.TempDir()); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatalf("missing explicit opt-in: %v", err)
	}
	readonly, err := NewReadOnly(credentials)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewAccountWriterWithJournal(readonly, true, t.TempDir()); !errors.Is(err, ErrReadOnlyClient) {
		t.Fatalf("readonly transport not rejected: %v", err)
	}
	journal := privateAccountTestJournal(t)
	writer, err := NewAccountWriterWithJournal(writable, true, journal)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/", "/existing/file.txt", "/test.txt"} {
		if !writer.scope(p) {
			t.Errorf("valid account path denied: %q", p)
		}
	}
	for _, p := range []string{"", "relative", "/a/../b", "/a//b", "/a\\b"} {
		if writer.scope(p) {
			t.Errorf("invalid account path accepted: %q", p)
		}
	}
	if err := writer.CheckUploadJournalBinding("/", journal); err != nil {
		t.Fatal(err)
	}
}

func TestAccountWriterPendingSurvivesReopen(t *testing.T) {
	c, err := New(fakeSource{c: Credentials{Authorization: "unit-test-only"}})
	if err != nil {
		t.Fatal(err)
	}
	dir := privateAccountTestJournal(t)
	first, err := NewAccountWriterWithJournal(c, true, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.journal.acquire("/possibly-uploaded.txt", 1); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewAccountWriterWithJournal(c, true, dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = reopened.Upload(t.Context(), "/possibly-uploaded.txt", "text/plain", 1, strings.NewReader("a"))
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("durable journal did not block a duplicate attempt: %v", err)
	}
	list, err := ListAccountPendingUploads(dir)
	if err != nil || len(list) != 1 {
		t.Fatalf("pending marker lost: %v, %v", list, err)
	}
}

func privateAccountTestJournal(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}
