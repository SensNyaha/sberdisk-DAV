package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReadOnlyCandidateReviewScenarios(t *testing.T) {
	cases := []struct {
		name          string
		local         string
		remote        string
		exists        bool
		changed       bool
		journalDigest bool
		wantCandidate CandidateReviewStatus
		wantCloud     UploadVerificationStatus
		wantGets      int32
	}{
		{"matching_unproven_source", "DATA", "DATA", true, false, false, CandidateUnprovenOrigin, UploadVerificationMatch, 3},
		{"remote_not_visible", "DATA", "DATA", false, false, false, CandidateUnprovenOrigin, UploadVerificationNotVisible, 1},
		{"remote_content_mismatch", "DATA", "EVIL", true, false, false, CandidateUnprovenOrigin, UploadVerificationMismatch, 2},
		{"remote_changes_after_read", "DATA", "DATA", true, true, false, CandidateUnprovenOrigin, UploadVerificationChangedDuringRead, 3},
		{"candidate_too_short", "DAT", "DATA", true, false, false, CandidateSizeMismatch, "", 0},
		{"candidate_too_long", "DATA!", "DATA", true, false, false, CandidateSizeMismatch, "", 0},
		{"digest_conflicts_with_journal", "EVIL", "DATA", true, false, true, CandidateDigestMismatch, "", 0},
		{"matching_journal_digest", "DATA", "DATA", true, false, true, CandidateMatchesJournal, UploadVerificationMatch, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			full := safeConcurrentTestRoot + "/v19-candidate.bin"
			var gets, posts atomic.Int32
			var downloaded atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					posts.Add(1)
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				gets.Add(1)
				switch r.URL.Path {
				case "/files":
					if !tc.exists {
						emptyRemoteList(w)
						return
					}
					id := 77
					if downloaded.Load() && tc.changed {
						id = 78
					}
					fmt.Fprintf(w, `{"data":[{"id":%d,"name":"v19-candidate.bin","filePath":%q,"bytes":4,"isFolder":false,"lastChangeAt":"rev1"}],"meta":{"current_page":1,"last_page":1,"total":1}}`, id, full)
				case "/download/file/77":
					downloaded.Store(true)
					fmt.Fprint(w, tc.remote)
				default:
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			journal := t.TempDir()
			if err := os.Chmod(journal, 0700); err != nil {
				t.Fatal(err)
			}
			writer := persistentMockWriter(t, srv.URL, journal)
			if err := writer.journal.acquire(full, 4); err != nil {
				t.Fatal(err)
			}
			if tc.journalDigest {
				sum := sha256.Sum256([]byte("DATA"))
				if err := writer.journal.setSourceChecksum(full, hex.EncodeToString(sum[:])); err != nil {
					t.Fatal(err)
				}
			}
			before, err := writer.journal.info(full)
			if err != nil {
				t.Fatal(err)
			}
			client, err := NewReadOnly(fakeSource{Credentials{Authorization: "loopback-proof"}})
			if err != nil {
				t.Fatal(err)
			}
			client.endpoint = srv.URL
			if _, err := client.InspectSandboxPendingUploadWithCandidate(t.Context(), safeConcurrentTestRoot, journal, full, forbiddenInputReader{}, 3); err == nil || gets.Load() != 0 {
				t.Fatal("over-limit candidate review reached the input or network", err)
			}
			result, err := client.InspectSandboxPendingUploadWithCandidate(t.Context(), safeConcurrentTestRoot, journal, full, strings.NewReader(tc.local), 4)
			if err != nil {
				t.Fatal(err)
			}
			if result.CandidateStatus != tc.wantCandidate {
				t.Fatalf("candidate status %s != %s", result.CandidateStatus, tc.wantCandidate)
			}
			if tc.wantCloud == "" {
				if result.Cloud != nil {
					t.Fatalf("unexpected cloud verification: %+v", result.Cloud)
				}
			} else if result.Cloud == nil || result.Cloud.Status != tc.wantCloud {
				t.Fatalf("cloud status not %s: %+v", tc.wantCloud, result.Cloud)
			}
			if !result.QuarantineRetained || !result.ManualReviewRequired {
				t.Fatalf("reconciliation must remain blocked: %+v", result)
			}
			if gets.Load() != tc.wantGets || posts.Load() != 0 {
				t.Fatalf("unexpected GET/POST: %d/%d want %d/0", gets.Load(), posts.Load(), tc.wantGets)
			}
			after, err := writer.journal.info(full)
			if err != nil || before != after {
				t.Fatalf("journal was mutated: %+v => %+v, %v", before, after, err)
			}
			// Even a fully matching candidate does not authorize a new session.
			afterRestart := persistentMockWriter(t, srv.URL, journal)
			_, err = afterRestart.Upload(context.Background(), full, "application/octet-stream", 4, forbiddenInputReader{})
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatalf("quarantine bypassed after reconciliation: %v", err)
			}
			if gets.Load() != tc.wantGets || posts.Load() != 0 {
				t.Fatalf("upload after review touched network GET/POST: %d/%d", gets.Load(), posts.Load())
			}
		})
	}
}

func TestCandidateReviewRejectsUnboundedLegacyMarkerWithoutHTTP(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	writer := persistentMockWriter(t, srv.URL, dir)
	full := safeConcurrentTestRoot + "/legacy.bin"
	if err := os.WriteFile(writer.journal.marker(full), []byte("sberdisk-sandbox-pending-v1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := writer.InspectUncertainUploadWithCandidate(context.Background(), full, strings.NewReader("DATA"))
	if err == nil {
		t.Fatal("v1 record accepted without trusted expected size")
	}
	if calls.Load() != 0 {
		t.Fatal("legacy review contacted network")
	}
}
