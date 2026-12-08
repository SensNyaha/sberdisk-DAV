//go:build sberdisk_offline_lab

// Evidence-only test against the ACTUAL retained v18 FUSE cache/journal
// in Docker read-only mounts. Mock HTTP GET is 127.0.0.1 only.
// No mutation, credentials, kernel mount, or SberDisk network.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const (
	root      = "/_go_sberdisk_rwtest_v18fuseoffline2026"
	filename  = "v18-fuse-pending-1mib.bin"
	journal   = "/journal"
	cacheFile = "/cache/vfs/v17-sberdisk-rwtest/_go_sberdisk_rwtest_v18fuseoffline2026/v18-fuse-pending-1mib.bin"
	size      = 1 << 20
)

func fail(err error) {
	fmt.Fprintln(os.Stderr, "V19_READONLY_LAB_FAIL", err)
	os.Exit(1)
}
func must(err error) {
	if err != nil {
		fail(err)
	}
}
func main() {
	if os.Getenv("SBERDISK_V19_READONLY_LAB") != "1" || os.Getenv("SBERDISK_V17_OFFLINE_LAB") != "1" {
		fail(errors.New("explicit offline read-only gates required"))
	}
	st, err := os.Lstat(cacheFile)
	must(err)
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() != size {
		fail(errors.New("v18 cache candidate is not a private regular 1 MiB file"))
	}
	full := root + "/" + filename
	pending, err := sdk.ReadSandboxPendingUpload(root, journal, full)
	must(err)
	if pending.Version != 2 || pending.ExpectedSize != size {
		fail(errors.New("genuine v18 pending marker not present"))
	}
	marker := filepath.Join(journal, pending.PathDigest+".pending")
	markerBefore, err := os.ReadFile(marker)
	must(err)
	eventsBefore, err := os.ReadFile(filepath.Join(journal, "v18-events.log"))
	must(err)
	if bytes.Count(eventsBefore, []byte("SESSION\n")) != 1 {
		fail(errors.New("actual v18 event log must have exactly one original session"))
	}
	original, err := os.Open(cacheFile)
	must(err)
	digest := sha256.New()
	n, err := io.Copy(digest, original)
	must(errors.Join(err, original.Close()))
	if n != size {
		fail(errors.New("cache length not 1 MiB"))
	}
	expected := hex.EncodeToString(digest.Sum(nil))
	if expected != "30e14955ebf1352266dc2ff8067e68104607e750abb9d3b36582b8af909fcb58" {
		fail(errors.New("actual v18 cache SHA-256 changed"))
	}
	for _, scenario := range []struct {
		name   string
		status sdk.UploadVerificationStatus
	}{
		{"matching_candidate", sdk.UploadVerificationMatch},
		{"remote_not_visible", sdk.UploadVerificationNotVisible},
		{"remote_content_mismatch", sdk.UploadVerificationMismatch},
		{"remote_changed_during_read", sdk.UploadVerificationChangedDuringRead},
	} {
		var gets, posts atomic.Int32
		var downloaded atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				posts.Add(1)
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			gets.Add(1)
			switch r.URL.Path {
			case "/files":
				if scenario.name == "remote_not_visible" {
					_, _ = io.WriteString(w, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
					return
				}
				id := 77
				if scenario.name == "remote_changed_during_read" && downloaded.Load() {
					id = 78
				}
				fmt.Fprintf(w, `{"data":[{"id":%d,"name":%q,"filePath":%q,"bytes":%d,"isFolder":false,"lastChangeAt":"rev1"}],"meta":{"current_page":1,"last_page":1,"total":1}}`, id, filename, full, size)
			case "/download/file/77":
				downloaded.Store(true)
				if scenario.name == "remote_content_mismatch" {
					_, _ = w.Write(bytes.Repeat([]byte{1}, size))
				} else {
					_, _ = w.Write(bytes.Repeat([]byte{0}, size))
				}
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		writer, err := sdk.NewOfflineLabWriter(root, journal, server.URL)
		must(err)
		f, err := os.Open(cacheFile)
		must(err)
		review, reviewErr := writer.InspectUncertainUploadWithCandidate(context.Background(), full, f)
		closeErr := f.Close()
		server.Close()
		must(errors.Join(reviewErr, closeErr))
		if review.Cloud == nil || review.Cloud.Status != scenario.status || !review.QuarantineRetained ||
			!review.ManualReviewRequired || review.CandidateSHA256 != expected {
			fail(fmt.Errorf("wrong evidence scenario %s: %+v", scenario.name, review))
		}
		if posts.Load() != 0 {
			fail(errors.New("read-only review caused a mutation"))
		}
		fmt.Printf("V19_REVIEW_%s_PASS cloud=%s candidate=%s gets=%d posts=%d quarantine=true\n",
			scenario.name, review.Cloud.Status, review.CandidateStatus, gets.Load(), posts.Load())
	}
	markerAfter, err := os.ReadFile(marker)
	must(err)
	eventsAfter, err := os.ReadFile(filepath.Join(journal, "v18-events.log"))
	must(err)
	if !bytes.Equal(markerBefore, markerAfter) || !bytes.Equal(eventsBefore, eventsAfter) {
		fail(errors.New("read-only evidence review changed journal or event log"))
	}
	fmt.Println("V19_ACTUAL_V18_FUSE_CACHE_REVIEW_READONLY_PASS")
}
