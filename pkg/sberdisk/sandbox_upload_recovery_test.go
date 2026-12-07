package sberdisk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSandboxRecoveryJournalV11CompatibilityAndPrivacy(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	j, err := openSandboxUploadJournal(safeConcurrentTestRoot, dir)
	if err != nil {
		t.Fatal(err)
	}
	old := safeConcurrentTestRoot + "/old-secret-name.bin"
	if err := os.WriteFile(j.marker(old), []byte("sberdisk-sandbox-pending-v1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := ReadSandboxPendingUpload(safeConcurrentTestRoot, dir, old)
	if err != nil || info.Version != 1 || info.ExpectedSize != -1 || info.SourceSHA256 != "" {
		t.Fatalf("v11 marker not recognized: %+v %v", info, err)
	}
	next := safeConcurrentTestRoot + "/new-private-name.bin"
	if err := j.acquire(next, 4); err != nil {
		t.Fatal(err)
	}
	records, err := ListSandboxPendingUploads(safeConcurrentTestRoot, dir)
	if err != nil || len(records) != 2 {
		t.Fatalf("list: %+v %v", records, err)
	}
	body, err := os.ReadFile(j.marker(next))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte("private-name")) || bytes.Contains(body, []byte(safeConcurrentTestRoot)) {
		t.Fatal("raw cloud pathname leaked into journal")
	}
	if err := j.setSourceChecksum(next, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	newInfo, err := j.info(next)
	if err != nil || newInfo.SourceSHA256 != strings.Repeat("a", 64) || newInfo.ExpectedSize != 4 {
		t.Fatalf("checksum wasn't persisted: %+v %v", newInfo, err)
	}
	if stat, err := os.Stat(j.marker(next)); err != nil || runtime.GOOS != "windows" && stat.Mode().Perm() != 0600 {
		t.Fatalf("journal permissions: %v %v", stat, err)
	}
	if _, err := ReadSandboxPendingUpload(safeConcurrentTestRoot, dir, "/outside.bin"); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatalf("out-of-scope path was accepted: %v", err)
	}
}

func TestSandboxRecoveryRejectsAliasedOrPublicMarkerBeforeGET(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX marker permissions and symlinks")
	}
	const full = safeConcurrentTestRoot + "/pending.bin"
	var requests atomic.Int32
	client := newMock(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		emptyRemoteList(w)
	})
	for _, kind := range []string{"symlink", "public"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			j, err := openSandboxUploadJournal(safeConcurrentTestRoot, dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := j.acquire(full, 4); err != nil {
				t.Fatal(err)
			}
			marker := j.marker(full)
			if kind == "symlink" {
				other := filepath.Join(t.TempDir(), "marker")
				if err := os.Rename(marker, other); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(other, marker); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Chmod(marker, 0644); err != nil {
				t.Fatal(err)
			}
			_, _, err = client.InspectSandboxPendingUploadVerified(t.Context(), j.root, dir, full, 4)
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatal("invalid marker passed read-only admission", err)
			}
			if _, err := os.Lstat(marker); err != nil {
				t.Fatal("invalid marker was changed or removed", err)
			}
		})
	}
	if requests.Load() != 0 {
		t.Fatal("invalid marker caused provider requests", requests.Load())
	}
}

func TestSandboxRecoveryReadOnlyVerifiedAndMismatch(t *testing.T) {
	file := safeConcurrentTestRoot + "/case.bin"
	data := []byte("DATA")
	sum := sha256.Sum256(data)
	var visible atomic.Bool
	var wrongSize atomic.Bool
	var badBody atomic.Bool
	var shortened atomic.Bool
	var posts, downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			posts.Add(1)
			w.WriteHeader(500)
			return
		}
		switch r.URL.Path {
		case "/files":
			if !visible.Load() {
				emptyRemoteList(w)
				return
			}
			n := 4
			if wrongSize.Load() {
				n = 5
			}
			fmt.Fprintf(w, "{\"data\":[{\"id\":77,\"name\":\"case.bin\",\"filePath\":%q,\"isFolder\":false,\"bytes\":%d}],\"meta\":{\"current_page\":1,\"last_page\":1,\"total\":1}}", file, n)
		case "/download/file/77":
			downloads.Add(1)
			if shortened.Load() {
				fmt.Fprint(w, "DA")
				return
			}
			if badBody.Load() {
				fmt.Fprint(w, "EVIL")
				return
			}
			w.Write(data)
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	writer := persistentMockWriter(t, server.URL, dir)
	if err := writer.journal.acquire(file, 4); err != nil {
		t.Fatal(err)
	}
	inspect := func(want UploadVerificationStatus) UploadVerification {
		t.Helper()
		w := persistentMockWriter(t, server.URL, dir) // simulated restart
		v, err := w.InspectUncertainUploadVerified(context.Background(), file)
		if err != nil || v.Status != want {
			t.Fatalf("want %s, got %+v err=%v", want, v, err)
		}
		return v
	}
	inspect(UploadVerificationNotVisible)
	visible.Store(true)
	inspect(UploadVerificationNoLocalDigest)
	if downloads.Load() != 0 {
		t.Fatal("download started without a checksum")
	}
	if err := writer.journal.setSourceChecksum(file, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	wrongSize.Store(true)
	inspect(UploadVerificationWrongMetadata)
	wrongSize.Store(false)
	verified := inspect(UploadVerificationMatch)
	if verified.DownloadedSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatal("unexpected readback digest")
	}
	badBody.Store(true)
	inspect(UploadVerificationMismatch)
	badBody.Store(false)
	shortened.Store(true)
	inspect(UploadVerificationMismatch)
	if posts.Load() != 0 {
		t.Fatalf("verification caused POST: %d", posts.Load())
	}
	has, err := writer.journal.contains(file)
	if err != nil || !has {
		t.Fatal("read-only inspection cleared quarantine")
	}
}

func TestWriterFreePreparedUploadReviewBindsLimitAndMarker(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	journal, err := openSandboxUploadJournal(safeConcurrentTestRoot, dir)
	if err != nil {
		t.Fatal(err)
	}
	full := safeConcurrentTestRoot + "/prepared.bin"
	sum := sha256.Sum256([]byte("DATA"))
	digest := hex.EncodeToString(sum[:])
	if err := journal.acquireUpload(full, 4, "", digest); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(journal.marker(full))
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	var replaceMarker atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet {
			t.Error("review sent a non-GET request", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/files":
			fmt.Fprintf(w, `{"data":[{"id":91,"name":"prepared.bin","filePath":%q,"bytes":4,"lastChangeAt":"rev1"}],"meta":{"current_page":1,"last_page":1,"total":1}}`, full)
		case "/download/file/91":
			if replaceMarker.Load() {
				err := journal.release(full)
				if err == nil {
					err = journal.acquireUpload(full, 8, "", digest)
				}
				if err != nil {
					t.Error("replace test marker", err)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
			}
			_, _ = fmt.Fprint(w, "DATA")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client, err := NewReadOnly(fakeSource{Credentials{Authorization: "loopback-proof"}})
	if err != nil {
		t.Fatal(err)
	}
	client.endpoint = server.URL
	inspect := func(limit int64) (PendingUploadInfo, UploadVerification, error) {
		return client.InspectSandboxPendingUploadVerified(t.Context(), safeConcurrentTestRoot, dir, full, limit)
	}
	if _, _, err := inspect(3); err == nil || requests.Load() != 0 {
		t.Fatal("over-limit marker reached the network", err)
	}
	marker, proof, err := inspect(4)
	if err != nil || marker.Version != PendingUploadPrehashedVersion || marker.ExpectedSize != 4 ||
		proof.Status != UploadVerificationMatch || proof.DownloadedSHA256 != digest || requests.Load() != 3 {
		t.Fatal("writer-free prepared proof differs", marker, proof, err, requests.Load())
	}
	after, err := os.ReadFile(journal.marker(full))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("review changed the original marker", err)
	}
	replaceMarker.Store(true)
	marker, proof, err = inspect(4)
	if err == nil || marker.Version != 0 || proof.Status != "" || requests.Load() != 6 {
		t.Fatal("review accepted cloud proof after the marker changed", marker, proof, err)
	}
	latest, err := journal.info(full)
	if err != nil || latest.ExpectedSize != 8 {
		t.Fatal("review altered the replacement marker", latest, err)
	}
}

func TestSandboxRecovery503PersistsSourceDigest(t *testing.T) {
	file := safeConcurrentTestRoot + "/failed-transfer.bin"
	data := []byte("abcdefgh")
	sum := sha256.Sum256(data)
	var sessions, multipartPosts, listingGets atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			listingGets.Add(1)
			emptyRemoteList(w)
		case "/upload/multisessions":
			sessions.Add(1)
			var payload struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Files) != 1 {
				t.Errorf("bad session request: %v", err)
				w.WriteHeader(400)
				return
			}
			item := payload.Files[0]
			fmt.Fprintf(w, "{\"sessions\":[{\"id\":%d,\"sessionId\":\"session-v12\",\"size\":%d,\"filePath\":%q,\"fileId\":\"77\"}]}", item.ID, item.Size, item.FilePath)
		case "/upload/file/session-v12":
			multipartPosts.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	first := persistentMockWriter(t, server.URL, dir)
	_, err := first.Upload(context.Background(), file, "application/octet-stream", int64(len(data)), bytes.NewReader(data))
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !IsStatus(err, 503) {
		t.Fatalf("expected 503/uncertain: %v", err)
	}
	info, err := ReadSandboxPendingUpload(safeConcurrentTestRoot, dir, file)
	if err != nil || info.ExpectedSize != int64(len(data)) || info.SourceSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("checksum unavailable after completed stream: %+v %v", info, err)
	}
	afterRestart := persistentMockWriter(t, server.URL, dir)
	_, err = afterRestart.Upload(context.Background(), file, "application/octet-stream", int64(len(data)), forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || sessions.Load() != 1 || multipartPosts.Load() != 1 || listingGets.Load() != 1 {
		t.Fatalf("restarted writer bypassed marker: %v", err)
	}
}

func TestSandboxRecoveryMalformedMetadataFailsClosed(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	j, err := openSandboxUploadJournal(safeConcurrentTestRoot, dir)
	if err != nil {
		t.Fatal(err)
	}
	full := safeConcurrentTestRoot + "/corrupt.bin"
	if err := os.WriteFile(j.marker(full), []byte("{invalid-json"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListSandboxPendingUploads(safeConcurrentTestRoot, dir); err == nil {
		t.Fatal("corrupt journal listed as valid")
	}
	if _, err := j.info(full); err == nil {
		t.Fatal("corrupt marker accepted")
	}
	if exists, err := j.contains(full); err != nil || !exists {
		t.Fatalf("corrupt marker shouldn't disappear: %v %v", exists, err)
	}
	if err := j.acquire(full, 4); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("corrupt marker bypassed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "does-not-exist")); !os.IsNotExist(err) {
		t.Fatal("unexpected file")
	}
}
