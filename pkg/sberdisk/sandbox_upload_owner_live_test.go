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
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type ownerContextLiveGuard struct {
	next                                                http.RoundTripper
	root, journal, full, owner                          string
	requests, posts                                     atomic.Int64
	preflightRefusalArmed, preflightRefusalInjected     atomic.Bool
	preflightGETs                                       atomic.Int64
	pendingBeforePost, verifiedTLS                      atomic.Bool
	rejectedRoute, delegatedSession, delegatedMultipart atomic.Bool
}

func (g *ownerContextLiveGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || g.requests.Add(1) > 64 {
		return nil, errors.New("owner canary requires bounded verified HTTPS")
	}
	if r.Method == http.MethodGet && r.URL.Host == "apigw.sberdisk.ru" && r.URL.Path == "/files" && g.preflightRefusalArmed.Load() {
		g.preflightGETs.Add(1)
		if g.preflightRefusalInjected.CompareAndSwap(false, true) {
			return nil, syscall.ECONNREFUSED
		}
	}
	if r.Method != http.MethodGet {
		create := r.URL.Host == "apigw.sberdisk.ru" && r.URL.Path == "/files/create"
		upload := r.URL.Host == "upload.sberdisk.ru" && (r.URL.Path == "/upload/multisessions" || strings.HasPrefix(r.URL.Path, "/upload/file/"))
		if r.Method != http.MethodPost || !(create || upload) || g.posts.Add(1) > 4 {
			g.rejectedRoute.Store(true)
			return nil, errors.New("owner canary mutation refused")
		}
		if strings.HasPrefix(r.URL.Path, "/upload/") {
			pending, e := ReadSandboxPendingUpload(g.root, g.journal, g.full)
			if e != nil || pending.Version != 3 || pending.OwnerSHA256 != g.owner {
				return nil, errors.New("caller intent missing before real POST")
			}
			g.pendingBeforePost.Store(true)
			if r.URL.Path == "/upload/multisessions" {
				g.delegatedSession.Store(true)
			} else {
				g.delegatedMultipart.Store(true)
			}
		}
	}
	res, e := g.next.RoundTrip(r)
	if e == nil && res != nil && res.TLS != nil && len(res.TLS.VerifiedChains) > 0 {
		g.verifiedTLS.Store(true)
	}
	return res, e
}

func TestOwnedUploadRealCallerContextAndIndependentRead(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_UPLOAD_OWNER") != "1" {
		t.Skip("new exact owner-context disposable canary")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("explicit owned canary write authority required")
	}
	root := os.Getenv("SBERDISK_UPLOAD_OWNER_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v133owner_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("fresh exact disposable root required")
	}
	state := "/data/upload-owner-canary"
	if e := os.Mkdir(state, 0700); e != nil {
		t.Fatal("one-use state required", e)
	}
	journal := filepath.Join(state, "journal")
	if e := os.Mkdir(journal, 0700); e != nil {
		t.Fatal(e)
	}
	data := bytes.Repeat([]byte{173}, 4096)
	dataSHA := sha256.Sum256(data)
	ownerHash := sha256.Sum256([]byte("chunkfs-publication-owner-canary-v1\x00" + root + "\x00" + hex.EncodeToString(dataSHA[:])))
	owner := hex.EncodeToString(ownerHash[:])
	full := root + "/files/owner-bound.bin"
	c, e := New(v115TokenSource{file: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	guard := &ownerContextLiveGuard{next: c.httpClient.Transport, root: root, journal: journal, full: full, owner: owner}
	defer func() {
		diagnostic := map[string]any{"requests": guard.requests.Load(), "posts": guard.posts.Load(), "preflight_gets": guard.preflightGETs.Load(), "preflight_refusal_injected": guard.preflightRefusalInjected.Load(), "rejected_route": guard.rejectedRoute.Load(), "session_passed_to_transport": guard.delegatedSession.Load(), "multipart_passed_to_transport": guard.delegatedMultipart.Load(), "pending_before_post": guard.pendingBeforePost.Load(), "tls_verified": guard.verifiedTLS.Load()}
		blob, e := json.Marshal(diagnostic)
		if e != nil {
			t.Error(e)
			return
		}
		if e = os.WriteFile(filepath.Join(state, "guard-status.json"), append(blob, '\n'), 0600); e != nil {
			t.Error(e)
		}
	}()
	c.httpClient.Transport = guard
	c.uploadHTTPClient.Transport = guard
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if e = c.ProfileReachable(ctx); e != nil {
		t.Fatal("normal-TLS server authority", e)
	}
	w, e := NewSandboxWriterWithJournal(c, root, journal)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.CreateSandboxRoot(ctx); e != nil {
		t.Fatal("one-use create scope; never replay", e)
	}
	if _, e = w.Mkdir(ctx, root+"/files"); e != nil {
		t.Fatal("scoped output parent; never replay", e)
	}
	guard.preflightRefusalArmed.Store(true)
	entry, e := w.UploadOwnedFor(ctx, full, "application/octet-stream", owner, int64(len(data)), bytes.NewReader(data))
	if e != nil || entry.ID <= 0 || entry.Bytes != 4096 {
		t.Fatal("real context upload; retain uncertainty, no replay", e)
	}
	r, e := ReadSandboxOwnedUploadFor(root, journal, full, entry.ID, owner)
	if e != nil || r.Version != 2 || r.OwnerSHA256 != owner || r.SourceSHA256 != hex.EncodeToString(dataSHA[:]) || r.FileBytes != 4096 {
		t.Fatal("real owner receipt", e)
	}
	before, e := os.ReadFile(w.journal.ownedUploadPath(full, entry.ID))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ReadSandboxOwnedUploadFor(root, journal, full, entry.ID, strings.Repeat("b", 64)); !errors.Is(e, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("foreign caller adopted real object", e)
	}
	after, e := os.ReadFile(w.journal.ownedUploadPath(full, entry.ID))
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("writer-free context read changed receipt", e)
	}
	if pending, e := ListSandboxPendingUploads(root, journal); e != nil || len(pending) != 0 {
		t.Fatal("healthy canary pending", e)
	}
	if !guard.pendingBeforePost.Load() || !guard.verifiedTLS.Load() || !guard.preflightRefusalInjected.Load() || guard.preflightGETs.Load() < 2 || guard.posts.Load() != 4 {
		t.Fatal("real pre-POST context/TLS/request bounds missing")
	}
	// Independent ordinary SDK view; no SDK writer or namespace adapter.
	reader, e := New(v115TokenSource{file: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	fresh, e := reader.Find(ctx, full)
	if e != nil || fresh.ID != entry.ID || fresh.Bytes != 4096 || fresh.IsFolder {
		t.Fatal("independent ordinary file identity", e)
	}
	var response DownloadResponse
	if fresh.DownloadURL != "" {
		response, e = reader.DownloadURL(ctx, fresh.DownloadURL, 0)
	} else {
		response, e = reader.Download(ctx, fresh.ID, 0)
	}
	if e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(io.LimitReader(response.Body, 4097))
	response.Body.Close()
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal("independent ordinary bytes", e)
	}
	result := map[string]any{"root": root, "path": full, "owner": owner, "entry": entry.ID, "size": 4096, "sha256": hex.EncodeToString(dataSHA[:]), "owner_receipt_version": 2, "pending_before_post_version": 3, "pending_before_post": true, "preflight_connection_refused_injected": true, "preflight_gets": guard.preflightGETs.Load(), "posts": guard.posts.Load(), "api_requests": guard.requests.Load(), "independent_writer": false, "foreign_owner_rejected": true, "receipt_unchanged": true, "pending": 0, "tls_verified": true, "payload_uploaded": 4096, "payload_downloaded": 4096, "delete_purge": false}
	raw, e := json.MarshalIndent(result, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(state, "result.json"), append(raw, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
	t.Logf("SDK_REAL_UPLOAD_OWNER_CONTEXT_PASS bytes=4096 pending_version=3 receipt_version=2 preflight_refusal=ECONNREFUSED retry_GETs=%d posts=%d writer_free_read=true foreign_owner_rejected=true tls_verified=true", guard.preflightGETs.Load(), guard.posts.Load())
}
