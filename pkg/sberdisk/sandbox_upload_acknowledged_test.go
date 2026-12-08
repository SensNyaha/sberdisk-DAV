package sberdisk

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/internal/testtemp"
)

func TestRecoverAcknowledgedSandboxUpload(t *testing.T) {
	const full = safeConcurrentTestRoot + "/prepared.bin"
	const id int64 = 91
	data := bytes.Repeat([]byte("DATA"), 1024)
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	for _, tc := range []struct {
		name        string
		downloads   int32
		metadata    int32
		wantSuccess bool
	}{
		{name: "complete", downloads: 1, metadata: 2, wantSuccess: true},
		{name: "receipt before crash", downloads: 1, metadata: 2, wantSuccess: true},
		{name: "unacknowledged"},
		{name: "wrong marker"},
		{name: "other receipt"},
		{name: "bad receipt"},
		{name: "wrong ID", metadata: 1},
		{name: "wrong body", downloads: 1, metadata: 1},
		{name: "changed revision", downloads: 1, metadata: 2},
		{name: "replaced marker", downloads: 1, metadata: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testtemp.Dir(t)
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			journal, err := openSandboxUploadJournal(safeConcurrentTestRoot, dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := journal.acquireUpload(full, int64(len(data)), "", digest); err != nil {
				t.Fatal(err)
			}
			if tc.name != "unacknowledged" {
				if err := journal.recordMultipartAcknowledgment(full); err != nil {
					t.Fatal(err)
				}
			}
			receiptPath := journal.ownedUploadPath(full, id)
			switch tc.name {
			case "receipt before crash":
				if err := journal.recordOwnedUpload(full, id, int64(len(data))); err != nil {
					t.Fatal(err)
				}
			case "other receipt":
				if err := journal.recordOwnedUpload(full, id+1, int64(len(data))); err != nil {
					t.Fatal(err)
				}
			case "bad receipt":
				if err := os.WriteFile(receiptPath, []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			originalReceipt, _ := os.ReadFile(receiptPath)
			pending, err := journal.info(full)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "wrong marker" {
				pending.ExpectedSize++
			}
			var downloads, metadata atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Error("receipt recovery sent a mutation", r.Method)
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				switch r.URL.Path {
				case "/files":
					count := metadata.Add(1)
					revision, objectID := "rev1", id
					if tc.name == "changed revision" && count == 2 {
						revision = "rev2"
					}
					if tc.name == "wrong ID" {
						objectID++
					}
					fmt.Fprintf(w, `{"data":[{"id":%d,"name":"prepared.bin","filePath":%q,"bytes":%d,"lastChangeAt":%q}],"meta":{"current_page":1,"last_page":1,"total":1}}`, objectID, full, len(data), revision)
				case "/download/file/91":
					downloads.Add(1)
					if tc.name == "replaced marker" {
						if err := journal.replacePendingRecord(full, pending); err != nil {
							t.Error("replace marker with same fields", err)
							w.WriteHeader(http.StatusInternalServerError)
							return
						}
					}
					if tc.name == "wrong body" {
						w.Write(bytes.Repeat([]byte{0}, len(data)))
						return
					}
					w.Write(data)
				default:
					t.Error("unexpected request", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			client, err := NewReadOnly(fakeSource{Credentials{Authorization: "loopback-proof"}})
			if err != nil {
				t.Fatal(err)
			}
			client.endpoint = server.URL
			receipt, err := client.RecoverAcknowledgedSandboxUpload(t.Context(), journal.root, dir, full, pending, id)
			if (err == nil) != tc.wantSuccess || downloads.Load() != tc.downloads || metadata.Load() != tc.metadata {
				t.Fatalf("recovery error=%v downloads=%d metadata=%d", err, downloads.Load(), metadata.Load())
			}
			_, markerErr := os.Stat(journal.marker(full))
			if tc.wantSuccess {
				if !errors.Is(markerErr, os.ErrNotExist) || receipt.FileID != id || receipt.SourceSHA256 != digest ||
					receipt.FileBytes != int64(len(data)) || !receipt.CreatedAt.Equal(pending.CreatedAt) {
					t.Fatal("complete recovery lacks the exact receipt or marker retirement", receipt, markerErr)
				}
			} else if markerErr != nil {
				t.Fatal("refusal lost the original reservation", markerErr)
			}
			if !tc.wantSuccess || originalReceipt != nil {
				current, _ := os.ReadFile(receiptPath)
				if !bytes.Equal(current, originalReceipt) {
					t.Fatal("recovery rewrote unexpected receipt evidence")
				}
			}
		})
	}
}
