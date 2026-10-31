package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSandboxRecoveryDetectsReplacementDuringReadback(t *testing.T) {
	cases := []struct {
		name, after string
		want        UploadVerificationStatus
	}{
		{name: "stable_metadata", after: "stable", want: UploadVerificationMatch},
		{name: "object_id_changed", after: "id", want: UploadVerificationChangedDuringRead},
		{name: "revision_changed_same_id", after: "revision", want: UploadVerificationChangedDuringRead},
		{name: "object_disappeared", after: "absent", want: UploadVerificationChangedDuringRead},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var downloaded atomic.Bool
			var getCount, postCount atomic.Int32
			p := safeConcurrentTestRoot + "/revision.bin"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					postCount.Add(1)
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				switch r.URL.Path {
				case "/files":
					getCount.Add(1)
					if downloaded.Load() && tc.after == "absent" {
						emptyRemoteList(w)
						return
					}
					id, revision := 77, "revision-one"
					if downloaded.Load() && tc.after == "id" {
						id = 78
					}
					if downloaded.Load() && tc.after == "revision" {
						revision = "revision-two"
					}
					fmt.Fprintf(w, `{"data":[{"id":%d,"name":"revision.bin","filePath":%q,"isFolder":false,"bytes":4,"lastChangeAt":%q}],"meta":{"current_page":1,"last_page":1,"total":1}}`, id, p, revision)
				case "/download/file/77":
					downloaded.Store(true)
					fmt.Fprint(w, "DATA")
				default:
					t.Errorf("unexpected route %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			writer := persistentMockWriter(t, srv.URL, t.TempDir())
			if err := writer.journal.acquire(p, 4); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256([]byte("DATA"))
			if err := writer.journal.setSourceChecksum(p, hex.EncodeToString(sum[:])); err != nil {
				t.Fatal(err)
			}
			result, err := writer.InspectUncertainUploadVerified(context.Background(), p)
			if err != nil || result.Status != tc.want {
				t.Fatalf("want %q, got %+v, err=%v", tc.want, result, err)
			}
			pending, err := writer.journal.contains(p)
			if err != nil || !pending {
				t.Fatalf("read-only verification released marker: %v %v", pending, err)
			}
			if postCount.Load() != 0 || getCount.Load() != 2 {
				t.Fatalf("expected exactly two listing GETs and zero POSTs: GET=%d POST=%d",
					getCount.Load(), postCount.Load())
			}
			if strings.TrimSpace(result.DownloadedSHA256) == "" {
				t.Fatal("download checksum missing from diagnostic result")
			}
		})
	}
}
