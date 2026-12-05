//go:build linux

package sberdisk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type ownerContextReadOnlyGuard struct {
	next     http.RoundTripper
	verified bool
	gets     int
}

func (g *ownerContextReadOnlyGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || g.gets >= 32 {
		return nil, errors.New("owner review requires bounded HTTPS GET")
	}
	g.gets++
	response, err := g.next.RoundTrip(r)
	if err == nil && response != nil && response.TLS != nil && len(response.TLS.VerifiedChains) > 0 {
		g.verified = true
	}
	return response, err
}

// A separately invoked reader can finish content proof after the original
// caller has already confirmed the upload. It never retries the writer.
func TestOwnedUploadRealConfirmedGETOnlyReview(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_UPLOAD_OWNER_CONFIRMED_REVIEW") != "1" {
		t.Skip("separate retained confirmed canary; GET only")
	}
	root := os.Getenv("SBERDISK_UPLOAD_OWNER_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v133owner_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact retained scope required")
	}
	full := root + "/files/owner-bound.bin"
	journal := "/data/upload-owner-canary/journal"
	data := bytes.Repeat([]byte{173}, 4096)
	h := sha256.Sum256(data)
	sha := hex.EncodeToString(h[:])
	oh := sha256.Sum256([]byte("chunkfs-publication-owner-canary-v1\x00" + root + "\x00" + sha))
	owner := hex.EncodeToString(oh[:])
	client, err := New(v115TokenSource{file: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	guard := &ownerContextReadOnlyGuard{next: client.httpClient.Transport}
	client.httpClient.Transport, client.uploadHTTPClient.Transport = guard, guard
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	entry, err := client.Find(ctx, full)
	if err != nil || entry.ID <= 0 || entry.IsFolder || entry.Bytes != 4096 {
		t.Fatal("confirmed identity", err)
	}
	receipt, err := ReadSandboxOwnedUploadFor(root, journal, full, entry.ID, owner)
	if err != nil || receipt.SourceSHA256 != sha || receipt.FileBytes != 4096 {
		t.Fatal("confirmed owner receipt", err)
	}
	j, err := openSandboxUploadJournal(root, journal)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(j.ownedUploadPath(full, entry.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ReadSandboxOwnedUploadFor(root, journal, full, entry.ID, strings.Repeat("b", 64)); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("foreign owner adopted", err)
	}
	var response DownloadResponse
	if entry.DownloadURL != "" {
		response, err = client.DownloadURL(ctx, entry.DownloadURL, 0)
	} else {
		response, err = client.Download(ctx, entry.ID, 0)
	}
	if err != nil {
		t.Fatal("ordinary download", err)
	}
	got, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	response.Body.Close()
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("ordinary whole bytes", err)
	}
	after, err := os.ReadFile(j.ownedUploadPath(full, entry.ID))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("receipt changed", err)
	}
	if pending, err := ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatal("unexpected pending", err)
	}
	if !guard.verified {
		t.Fatal("verified TLS missing")
	}
	result := map[string]any{"root": root, "entry": entry.ID, "size": 4096, "sha256": sha, "owner_receipt_version": 2, "owner_context_match": true, "foreign_owner_rejected": true, "receipt_unchanged": true, "pending": 0, "sdk_writer": false, "mutation_requests": 0, "gets": guard.gets, "tls_verified": true}
	blob, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	out := os.Getenv("SBERDISK_LIVE_UPLOAD_OWNER_REVIEW_OUT")
	if out == "" {
		out = "/run/sberdisk/owner-review.json"
	}
	if err = os.WriteFile(out, append(blob, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("SDK_REAL_UPLOAD_OWNER_CONFIRMED_GET_REVIEW_PASS bytes=4096 receipt_version=2 foreign_owner_rejected=true mutations=0 tls_verified=true")
}

func TestOwnedUploadRealRejectedCanaryGETOnlyReview(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_UPLOAD_OWNER_REVIEW") != "1" {
		t.Skip("exact retained failed-guard scope; writer-free GET only")
	}
	root := os.Getenv("SBERDISK_UPLOAD_OWNER_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v133owner_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact retained scope required")
	}
	state := "/data/upload-owner-canary"
	journal := filepath.Join(state, "journal")
	full := root + "/files/owner-bound.bin"
	j, e := openSandboxUploadJournal(root, journal)
	if e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(j.marker(full))
	if e != nil {
		t.Fatal(e)
	}
	pending, e := ReadSandboxPendingUpload(root, journal, full)
	if e != nil || pending.Version != 3 || !validPendingDigest(pending.OwnerSHA256) || pending.ExpectedSize != 4096 || pending.SourceSHA256 != "" {
		t.Fatal("original unresolved caller intent changed", e)
	}
	c, e := New(v115TokenSource{file: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	guard := &metadataEOFLiveTransport{next: c.httpClient.Transport}
	guard.cut.Store(true) // GET-only pin, no synthetic cut
	c.httpClient.Transport = guard
	c.uploadHTTPClient.Transport = guard
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, folder := range []string{root, root + "/files"} {
		entry, e := c.Find(ctx, folder)
		if e != nil || !entry.IsFolder || entry.ID <= 0 {
			t.Fatal("retained own folder missing", e)
		}
	}
	if _, e = c.Find(ctx, full); !IsStatus(e, 404) {
		t.Fatal("failed-guard upload unexpectedly visible", e)
	}
	after, e := os.ReadFile(j.marker(full))
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("GET-only inspection changed caller quarantine", e)
	}
	result := map[string]any{"root": root, "pending_version": 3, "caller_context_retained": true, "source_sha_missing": true, "file_not_visible": true, "folders_present": true, "pending_bytes_identical": true, "sdk_writer": false, "mutation_requests": 0, "metadata_gets": guard.delegated.Load(), "tls_verified": guard.verified.Load()}
	raw, e := json.MarshalIndent(result, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile("/run/sberdisk/owner-review.json", append(raw, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
	t.Log("SDK_REAL_UPLOAD_OWNER_FAILED_GUARD_GET_REVIEW_PASS pending_version=3 marker_unchanged=true file_not_visible=true mutations=0")
}
