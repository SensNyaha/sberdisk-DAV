package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
)

// fixedByteSource produces arbitrary amounts of data without allocations
// proportional to object size, without disk writes and without network IO.
type fixedByteSource struct{}

func (fixedByteSource) Read(buf []byte) (int, error) {
	for i := range buf {
		buf[i] = 0x5a
	}
	return len(buf), nil
}

func TestSandboxLarge256MiBStreamsWithoutDiskOrFullRAMBuffer(t *testing.T) {
	if testing.Short() {
		t.Skip("256 MiB local-only streaming acceptance")
	}
	testSandboxLargeStreamingUpload(t, 256<<20)
}

func TestSandboxLarge512MiBStreamsWithoutDiskOrFullRAMBuffer(t *testing.T) {
	if testing.Short() {
		t.Skip("512 MiB local-only streaming acceptance")
	}
	testSandboxLargeStreamingUpload(t, 512<<20)
}

func TestSandboxGiBMultipartStreaming(t *testing.T) {
	if os.Getenv("SBERDISK_OFFLINE_GIB_MULTIPART") != "1" {
		t.Skip("explicit GiB local-only streaming acceptance")
	}
	t.Run("one GiB", func(t *testing.T) {
		testSandboxLargeStreamingUpload(t, 1<<30)
	})
	t.Run("above 32-bit length", func(t *testing.T) {
		testSandboxLargeStreamingUpload(t, (4<<30)+37)
	})
}

func testSandboxLargeStreamingUpload(t *testing.T, size int64) {
	t.Helper()
	const root = "/_go_sberdisk_rwtest_streamlarge20261101"
	var completed atomic.Bool
	var bodyLength atomic.Int64
	var sessions atomic.Int64
	var fullBodyPosts atomic.Int64
	var actualHash atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/files":
			entries := []Entry{}
			if completed.Load() {
				entries = append(entries, Entry{ID: 101, Name: "large.bin", FilePath: root, Bytes: size})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": entries,
				"meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(entries)}})
		case "/upload/multisessions":
			sessions.Add(1)
			var req struct {
				Files []UploadFileSpec `json:"files"`
			}
			if e := json.NewDecoder(r.Body).Decode(&req); e != nil || len(req.Files) != 1 ||
				req.Files[0].Size != size || req.Files[0].AutoRename ||
				req.Files[0].FilePath != root+"/large.bin" {
				t.Error("invalid create-only upload session for streaming fixture")
				w.WriteHeader(400)
				return
			}
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"session-large-fixture","size":%d,"filePath":%q,"fileId":"101"}]}`,
				req.Files[0].ID, size, root+"/large.bin")
		case "/upload/file/session-large-fixture":
			fullBodyPosts.Add(1)
			contentType, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if e != nil || contentType != "multipart/form-data" {
				t.Error("unexpected multipart")
				w.WriteHeader(400)
				return
			}
			overhead, e := calculateMultipartOverhead(params["boundary"], "application/octet-stream", root)
			if e != nil || r.ContentLength != size+overhead || len(r.TransferEncoding) > 0 {
				t.Errorf("streaming Content-Length invalid: %d", r.ContentLength)
				w.WriteHeader(400)
				return
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			p, e := mr.NextPart()
			if e != nil || p.FormName() != "file" {
				t.Error("file part missing")
				w.WriteHeader(400)
				return
			}
			h := sha256.New()
			n, e := io.Copy(h, p)
			if e != nil || n != size {
				t.Errorf("streamed bytes incorrect: %d %v", n, e)
				w.WriteHeader(400)
				return
			}
			bodyLength.Store(n)
			var sum [32]byte
			copy(sum[:], h.Sum(nil))
			actualHash.Store(sum)
			field, e := mr.NextPart()
			if e != nil || field.FormName() != "path" {
				t.Error("path field missing")
				w.WriteHeader(400)
				return
			}
			dirname, e := io.ReadAll(io.LimitReader(field, 2048))
			if e != nil || string(dirname) != root {
				t.Error("invalid multipart parent")
				w.WriteHeader(400)
				return
			}
			completed.Store(true)
			_, _ = io.WriteString(w, `{"message":"fixture accepted"}`)
		default:
			t.Errorf("unexpected local HTTP request: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c, e := New(fakeSource{c: Credentials{Authorization: "dummy-local-fixture"}})
	if e != nil {
		t.Fatal(e)
	}
	c.endpoint, c.uploadEndpoint = srv.URL, srv.URL
	writer := &SandboxWriter{c: c, root: root, offlineTest: true}
	obj, e := writer.Upload(context.Background(), root+"/large.bin", "application/octet-stream", size, fixedByteSource{})
	if e != nil {
		t.Fatal(e)
	}
	if obj.Bytes != size || sessions.Load() != 1 || fullBodyPosts.Load() != 1 || bodyLength.Load() != size {
		t.Fatalf("full local streaming mismatch: entry=%d sessions=%d filePosts=%d bytes=%d",
			obj.Bytes, sessions.Load(), fullBodyPosts.Load(), bodyLength.Load())
	}
	expected := sha256.New()
	block := make([]byte, 32<<10)
	for i := range block {
		block[i] = 0x5a
	}
	for remaining := size; remaining > 0; remaining -= int64(len(block)) {
		_, _ = expected.Write(block[:min(remaining, int64(len(block)))])
	}
	var expectedSum [32]byte
	copy(expectedSum[:], expected.Sum(nil))
	got, ok := actualHash.Load().([32]byte)
	if !ok || got != expectedSum {
		t.Fatal("remote streaming SHA256 differs from source")
	}
}
