package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The provider has not documented whether any non-200 session response
// (even HTTP 409) proves there is no previously accepted upload session.
// Retain a durable marker for ALL non-200 responses. Never infer an
// expired/cancelled session from an absent file, elapsed time or 409.
func TestV20SessionStatusMatrixFailClosedAcrossRestart(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404, 408, 409, 412, 422, 425, 429, 500, 502, 503, 504} {
		t.Run(fmt.Sprintf("HTTP_%d", status), func(t *testing.T) {
			var gets, posts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/files":
					gets.Add(1)
					emptyRemoteList(w)
				case "/upload/multisessions":
					posts.Add(1)
					w.WriteHeader(status)
					fmt.Fprint(w, "sensitive server details MUST NOT be forwarded")
				default:
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			dir := t.TempDir()
			full := safeConcurrentTestRoot + "/v20-session.bin"
			first := persistentMockWriter(t, srv.URL, dir)
			_, err := first.Upload(context.Background(), full, "application/octet-stream", 4, strings.NewReader("DATA"))
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !IsStatus(err, status) {
				t.Fatalf("%d did not quarantine: %v", status, err)
			}
			if strings.Contains(err.Error(), "sensitive server details") {
				t.Fatal("server body leaked")
			}
			record, err := ReadSandboxPendingUpload(safeConcurrentTestRoot, dir, full)
			if err != nil || record.Version != 2 || record.ExpectedSize != 4 {
				t.Fatalf("missing v2 marker after HTTP %d: %+v %v", status, record, err)
			}
			priorGets := gets.Load()
			for i := 0; i < 3; i++ {
				next := persistentMockWriter(t, srv.URL, dir)
				_, err = next.Upload(context.Background(), full, "application/octet-stream", 4, forbiddenInputReader{})
				if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
					t.Fatalf("HTTP %d, restart %d bypassed journal: %v", status, i, err)
				}
			}
			if gets.Load() != priorGets || posts.Load() != 1 {
				t.Fatalf("HTTP %d duplicate GET/POST: %d/%d", status, gets.Load(), posts.Load())
			}
		})
	}
}

func TestV20OldJournalMarkerDoesNotMeanSessionExpired(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	dir := t.TempDir()
	full := safeConcurrentTestRoot + "/old-uncertain.bin"
	writer := persistentMockWriter(t, srv.URL, dir)
	if err := writer.journal.acquire(full, 4); err != nil {
		t.Fatal(err)
	}
	before, err := writer.journal.info(full)
	if err != nil {
		t.Fatal(err)
	}
	before.CreatedAt = time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)
	body, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(writer.journal.marker(full), append(body, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	newer := persistentMockWriter(t, srv.URL, dir)
	_, err = newer.Upload(context.Background(), full, "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 0 {
		t.Fatalf("age implied unsafe session expiry: %v requests=%d", err, posts.Load())
	}
	after, err := newer.journal.info(full)
	if err != nil || !after.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("old marker changed: %+v %v", after, err)
	}
}
