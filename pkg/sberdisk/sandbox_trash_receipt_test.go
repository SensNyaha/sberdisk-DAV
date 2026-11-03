package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type trashTestCredentials struct{}

func (trashTestCredentials) Credentials(context.Context) (Credentials, error) {
	return Credentials{Authorization: "offline-test-only"}, nil
}

type trashTestRoundTrip func(*http.Request) (*http.Response, error)

func (f trashTestRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func trashReply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(body))}, nil
}
func TestV104SoftDeleteReceiptStrictOriginalIDAndDurability(t *testing.T) {
	root := "/_go_sberdisk_rwtest_receipt1234"
	full := root + "/chunkfs/v104livefixture/part-00.bin"
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	j, err := openSandboxUploadJournal(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := j.recordSoftDelete(full, 4242, 131072); err != nil {
		t.Fatal(err)
	}
	j2, err := openSandboxUploadJournal(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := j2.readSoftDelete(full)
	if err != nil || receipt.FileID != 4242 || receipt.FileBytes != 131072 || receipt.PathDigest != j2.digest(full) {
		t.Fatalf("incorrect crash-persistent receipt: %+v %v", receipt, err)
	}
	if err := j2.recordSoftDelete(full, 4242, 131072); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("duplicate delete intent must be quarantined: %v", err)
	}
	if _, err := j2.readSoftDelete(root + "/chunkfs/other/file.bin"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trash receipt crossed namespace boundary: %v", err)
	}
	if !strings.HasSuffix(j2.softDeletePath(full), ".trash-owned") {
		t.Fatal("wrong privacy marker suffix")
	}
}
func TestV104SDKSelectiveTrashPurgeRequiresOriginalRecordedID(t *testing.T) {
	root := "/_go_sberdisk_rwtest_receipt1234"
	full := root + "/chunkfs/v104livefixture/part-00.bin"
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	j, err := openSandboxUploadJournal(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	client := &Client{endpoint: APIEndpoint, uploadEndpoint: UploadAPIEndpoint, source: trashTestCredentials{}}
	writer := &SandboxWriter{c: client, root: root, journal: j}
	// Refuse BEFORE any remote GET, even with an operator approval.
	if err := writer.PurgeTrashedOwned(context.Background(), full, 42, 128, true); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatalf("permanent delete without trusted original ID allowed: %v", err)
	}
	if err := j.recordSoftDelete(full, 42, 128); err != nil {
		t.Fatal(err)
	}
	if err := writer.PurgeTrashedOwned(context.Background(), full, 99, 128, true); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatalf("wrong original ID accepted: %v", err)
	}
	if err := writer.PurgeTrashedOwned(context.Background(), full, 42, 129, true); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatalf("wrong original byte count accepted: %v", err)
	}
	if err := writer.PurgeTrashedOwned(context.Background(), full, 42, 128, false); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatalf("purge without approval allowed: %v", err)
	}
}
func TestV104SoftDeleteAndPermanentPurgeExactIDHTTPContract(t *testing.T) {
	root := "/_go_sberdisk_rwtest_receipt1234"
	full := root + "/chunkfs/v104livefixture/part-00.bin"
	const targetID int64 = 601
	const targetBytes int64 = 131072
	var mu sync.Mutex
	inActive := true
	inTrash := false
	softPOSTs := 0
	permanentPOSTs := 0
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	client := &Client{endpoint: APIEndpoint, uploadEndpoint: UploadAPIEndpoint, source: trashTestCredentials{}}
	client.httpClient = &http.Client{Transport: trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Host != "apigw.sberdisk.ru" {
			t.Fatalf("unapproved destination %s", r.URL.Host)
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/files" && r.URL.Query().Get("filesGroups[]") == "Trash":
			entries := []Entry{}
			if inTrash {
				entries = append(entries, Entry{ID: targetID, Name: "part-00.bin", FilePath: "/", Bytes: targetBytes})
			}
			b, _ := json.Marshal(map[string]any{"data": entries, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(entries)}})
			return trashReply(200, string(b))
		case r.Method == "GET" && r.URL.Path == "/files":
			entries := []Entry{}
			if inActive {
				entries = append(entries, Entry{ID: targetID, Name: "part-00.bin", FilePath: root + "/chunkfs/v104livefixture", Bytes: targetBytes})
			}
			b, _ := json.Marshal(map[string]any{"data": entries, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(entries)}})
			return trashReply(200, string(b))
		case r.Method == "POST" && r.URL.Path == "/files/delete":
			j, err := openSandboxUploadJournal(root, dir)
			if err != nil {
				t.Fatal(err)
			}
			rec, err := j.readSoftDelete(full)
			if err != nil || rec.FileID != targetID || rec.FileBytes != targetBytes {
				t.Fatalf("soft delete sent BEFORE durable original-ID record: %+v %v", rec, err)
			}
			var req struct {
				IDs []string `json:"fileIds"`
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.IDs) != 1 || req.IDs[0] != "601" {
				t.Fatal("wrong soft delete target")
			}
			softPOSTs++
			inActive = false
			inTrash = true
			return trashReply(200, `{"operationId":"mock-soft","payload":{"message":"ok"}}`)
		case r.Method == "POST" && r.URL.Path == "/trash/files/delete":
			var req struct {
				IDs []string `json:"fileIds"`
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.IDs) != 1 || req.IDs[0] != "601" {
				t.Fatal("wrong permanent delete target")
			}
			permanentPOSTs++
			inTrash = false
			return trashReply(200, `{"operationId":"mock-permanent","payload":{"message":"ok"}}`)
		default:
			t.Fatalf("unexpected backend call %s %s", r.Method, r.URL.Path)
		}
		return trashReply(500, `{}`)
	})}
	writer, err := NewSandboxWriterWithJournal(client, root, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Remove(context.Background(), full); err != nil {
		t.Fatal(err)
	}
	if err := writer.PurgeTrashedOwned(context.Background(), full, targetID, targetBytes, true); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	s, p := softPOSTs, permanentPOSTs
	mu.Unlock()
	if s != 1 || p != 1 {
		t.Fatalf("expected one POST per operation, got %d %d", s, p)
	}
	if _, err := os.Stat(filepath.Join(dir, writer.journal.digest(full)+".trash-owned")); err != nil {
		t.Fatalf("trusted soft-delete receipt lost after permanent purge: %v", err)
	}
	pending, err := ListSandboxPendingUploads(root, dir)
	if err != nil || len(pending) != 0 {
		t.Fatalf("unknown mutation still pending %d %v", len(pending), err)
	}
	t.Log("V104_SOFT_DELETE_DURABLE_ID_AND_SELECTIVE_TRASH_PURGE_MOCK_PASS")
}
