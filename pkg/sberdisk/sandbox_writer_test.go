package sberdisk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSandboxWriterScopedWriteReadbackAndCleanup(t *testing.T) {
	testWriterWriteReadbackAndCleanup(t, "/_go_sberdisk_rwtest_mock20261031")
}

func TestAccountWriterRootWriteReadbackAndCleanup(t *testing.T) {
	testWriterWriteReadbackAndCleanup(t, "/")
}

func testWriterWriteReadbackAndCleanup(t *testing.T, root string) {
	t.Helper()
	sub := path.Join(root, "sub")
	uploadFolder := sub
	if root == "/" {
		uploadFolder = root
	}
	targetFile := path.Join(uploadFolder, "test.bin")
	inScope := func(p string) bool {
		return validCloudPath(p, false) && (root == "/" || p == root || strings.HasPrefix(p, root+"/"))
	}
	var mu sync.Mutex
	objects := map[string]Entry{}
	if root == "/" {
		objects["/existing"] = Entry{ID: 1, Name: "existing", FilePath: "/", IsFolder: true}
	}
	payloads := map[string][]byte{}
	nextID := int64(200)
	posts := 0
	content := bytes.Repeat([]byte{0, 1, 2, 3, 99, 100}, 4000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "GET" && r.URL.Path == "/files" {
			parent := r.URL.Query().Get("parent")
			listed := []Entry{}
			for full, e := range objects {
				if path.Dir(full) == parent {
					listed = append(listed, e)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": listed, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(listed)}})
			return
		}
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/download/file/") {
			id := strings.TrimPrefix(r.URL.Path, "/download/file/")
			for p, entry := range objects {
				if strconv.FormatInt(entry.ID, 10) == id {
					_, _ = w.Write(payloads[p])
					return
				}
			}
			w.WriteHeader(404)
			return
		}
		if r.Method != "POST" {
			w.WriteHeader(404)
			return
		}
		posts++
		switch r.URL.Path {
		case "/files/create":
			var b struct {
				FileName, FilePath string
				AutoRename         bool
			}
			if e := json.NewDecoder(r.Body).Decode(&b); e != nil {
				t.Error(e)
			}
			destination := path.Join(b.FilePath, b.FileName)
			if b.AutoRename || !inScope(destination) {
				t.Error("unexpected create outside sandbox")
			}
			if _, exists := objects[destination]; exists {
				t.Error("duplicate create")
			}
			nextID++
			objects[destination] = Entry{ID: nextID, Name: b.FileName, FilePath: b.FilePath, IsFolder: true}
			w.WriteHeader(201)
			fmt.Fprint(w, `{"operationId":"create-fixture","payload":{"message":"ok"}}`)
		case "/upload/multisessions":
			var b struct{ Files []UploadFileSpec }
			if e := json.NewDecoder(r.Body).Decode(&b); e != nil || len(b.Files) != 1 {
				t.Error("invalid session request")
				w.WriteHeader(400)
				return
			}
			item := b.Files[0]
			if item.FilePath != targetFile || item.ID != 2 || item.AutoRename || !item.CreatesFolders {
				t.Error("invalid upload sandbox or flags")
			}
			fmt.Fprintf(w, `{"sessions":[{"id":2,"sessionId":"session-fixture","size":%d,"filePath":%q,"fileId":"501"}]}`, item.Size, item.FilePath)
		case "/upload/file/session-fixture":
			if r.ContentLength <= int64(len(content)) || len(r.TransferEncoding) != 0 {
				t.Errorf("multipart must have exact Content-Length and no chunked Transfer-Encoding: length=%d encoding=%v", r.ContentLength, r.TransferEncoding)
			}
			mt, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if e != nil || mt != "multipart/form-data" {
				t.Error("invalid upload mime")
				w.WriteHeader(400)
				return
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			part, e := mr.NextPart()
			if e != nil || part.FormName() != "file" || part.FileName() != "blob" {
				t.Error("invalid upload file part")
				w.WriteHeader(400)
				return
			}
			data, e := io.ReadAll(part)
			if e != nil {
				t.Error(e)
			}
			dir, e := mr.NextPart()
			if e != nil || dir.FormName() != "path" {
				t.Error("missing upload dir")
				w.WriteHeader(400)
				return
			}
			folderBytes, e := io.ReadAll(dir)
			if e != nil {
				t.Error(e)
			}
			folder := string(folderBytes)
			if folder != uploadFolder {
				t.Error("wrong upload parent")
			}
			filename := "test.bin"
			target := path.Join(folder, filename)
			objects[target] = Entry{ID: 501, Name: filename, FilePath: folder, IsFolder: false, Bytes: int64(len(data))}
			payloads[target] = data
			fmt.Fprint(w, `{"message":"upload success"}`)
		case "/files/delete":
			var b struct {
				FileIDs []string `json:"fileIds"`
			}
			if e := json.NewDecoder(r.Body).Decode(&b); e != nil {
				t.Error(e)
			}
			if len(b.FileIDs) != 1 {
				t.Error("unexpected deletion batch")
				w.WriteHeader(400)
				return
			}
			found := false
			for full, e := range objects {
				if strconv.FormatInt(e.ID, 10) == b.FileIDs[0] {
					delete(objects, full)
					delete(payloads, full)
					found = true
					break
				}
			}
			if !found {
				t.Error("deletion ID not found")
			}
			fmt.Fprint(w, `{"operationId":"delete-fixture","payload":{"message":"ok"}}`)
		default:
			t.Errorf("unexpected request to %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	client, _ := New(fakeSource{c: Credentials{Authorization: "jwt-fixture"}})
	client.endpoint = server.URL
	client.uploadEndpoint = server.URL
	writer := &SandboxWriter{c: client, root: root, offlineTest: true}
	writer.uploadSerial.Store(1) // browser HAR showed client id=2; this must not be hardcoded to 1
	ctx := context.Background()
	if root != "/" {
		if _, err := writer.Mkdir(ctx, "/unrelated/sub"); err == nil {
			t.Fatal("allowed mkdir outside sandbox")
		}
		if _, err := writer.Upload(ctx, "/unrelated/file", "application/octet-stream", int64(len(content)), bytes.NewReader(content)); err == nil {
			t.Fatal("allowed upload outside sandbox")
		}
		if err := writer.Remove(ctx, "/unrelated/file"); err == nil {
			t.Fatal("allowed deletion outside sandbox")
		}
		if _, err := writer.CreateSandboxRoot(ctx); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := writer.EnsureDirectory(ctx, "/"); err != nil {
			t.Fatal(err)
		}
		list, err := client.ListAll(ctx, "/")
		if err != nil || len(list) != 1 || list[0].Name != "existing" {
			t.Fatalf("normal account root not visible: %v, %v", list, err)
		}
		if _, err := writer.CreateSandboxRoot(ctx); !errors.Is(err, ErrWriteContractUnverified) {
			t.Fatal("account root creation was not rejected")
		}
		if _, err := writer.Mkdir(ctx, "/.."); !errors.Is(err, ErrWriteContractUnverified) {
			t.Fatal("account traversal was not rejected")
		}
	}
	if _, err := writer.Mkdir(ctx, sub); err != nil {
		t.Fatal(err)
	}
	entry, err := writer.Upload(ctx, targetFile, "application/octet-stream", int64(len(content)), bytes.NewReader(content))
	if err != nil || entry.Bytes != int64(len(content)) {
		t.Fatalf("upload: %+v %v", entry, err)
	}
	download, err := client.Download(ctx, entry.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(download.Body)
	download.Body.Close()
	if err != nil || !bytes.Equal(got, content) {
		t.Fatal("binary data mismatch after download")
	}
	if _, err := writer.Upload(ctx, targetFile, "application/octet-stream", int64(len(content)), bytes.NewReader(content)); err == nil {
		t.Fatal("overwrote existing object despite create-only policy")
	}
	if root != "/" {
		if err := writer.Remove(ctx, sub); err == nil {
			t.Fatal("removed nonempty folder")
		}
	}
	if err := writer.Remove(ctx, targetFile); err != nil {
		t.Fatal(err)
	}
	if err := writer.Remove(ctx, sub); err != nil {
		t.Fatal(err)
	}
	if err := writer.Remove(ctx, root); err == nil {
		t.Fatal("deleted test root")
	}
	mu.Lock()
	defer mu.Unlock()
	wantPosts := 6
	if root == "/" {
		wantPosts--
	}
	if posts != wantPosts {
		t.Fatalf("expected %d write POSTs, got %d", wantPosts, posts)
	}
	if len(objects) != 1 {
		t.Fatalf("unexpected final object count %d", len(objects))
	}
}

func TestSandboxRootStrictValidation(t *testing.T) {
	for _, p := range []string{"/", "/personal", "/x/_go_sberdisk_rwtest_12345678", "/_go_sberdisk_rwtest_x", "/_go_sberdisk_rwtest_!12345678", "/_go_sberdisk_rwtest_12345678/child"} {
		if validateSandboxRoot(p) == nil {
			t.Errorf("unsafe sandbox accepted %q", p)
		}
	}
	if err := validateSandboxRoot("/_go_sberdisk_rwtest_abc12345"); err != nil {
		t.Fatal(err)
	}
}

func TestMultipartOverheadMatchesWireBytesAndLargeHAR(t *testing.T) {
	for _, tc := range []struct {
		size   int64
		parent string
	}{
		{0, "/_go_sberdisk_rwtest_abc12345"},
		{3, "/_go_sberdisk_rwtest_abc12345/sub"},
		{469287776, "/_go_sberdisk_rwtest_abc12345"},
	} {
		var out bytes.Buffer
		m := multipart.NewWriter(&out)
		mimeType := "application/octet-stream"
		parent := tc.parent
		overhead, err := calculateMultipartOverhead(m.Boundary(), mimeType, parent)
		if err != nil || overhead <= 0 {
			t.Fatalf("overhead calculation: %v %d", err, overhead)
		}
		if overhead+tc.size <= tc.size {
			t.Fatal("multipart Content-Length overflow")
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="file"; filename="blob"`)
		h.Set("Content-Type", mimeType)
		part, err := m.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		// For large HAR fixture we verify length analytically:
		// no >400MiB byte allocation and no network transfer.
		testPayloadSize := tc.size
		if testPayloadSize > 3 {
			testPayloadSize = 3
		}
		if _, err := io.CopyN(part, strings.NewReader("abc"), testPayloadSize); err != nil {
			t.Fatal(err)
		}
		if err := m.WriteField("path", parent); err != nil {
			t.Fatal(err)
		}
		if err := m.Close(); err != nil {
			t.Fatal(err)
		}
		if int64(out.Len()) != overhead+testPayloadSize {
			t.Fatalf("wire multipart overhead mismatch for size %d: want=%d got=%d", tc.size, overhead+testPayloadSize, out.Len())
		}
	}
}

func TestSandboxWriterRejectsServerAutoRenameWithoutTransferringBytes(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_mock20261031"
	const requested = root + "/sub/probe.bin"
	var chunks atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/files":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
		case req.Method == http.MethodPost && req.URL.Path == "/upload/multisessions":
			var body struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Files) != 1 {
				t.Errorf("invalid upload request: %v", err)
				w.WriteHeader(400)
				return
			}
			item := body.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"valid-fixture","size":%d,"filePath":%q,"fileId":"123"}]}`,
				item.ID, item.Size, root+"/sub/probe (1).bin")
		case req.Method == http.MethodPost && strings.HasPrefix(req.URL.Path, "/upload/file/"):
			chunks.Add(1)
			w.WriteHeader(200)
		default:
			t.Errorf("unexpected method/path %s %s", req.Method, req.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	client, err := New(fakeSource{c: Credentials{Authorization: "test-only"}})
	if err != nil {
		t.Fatal(err)
	}
	client.endpoint = server.URL
	client.uploadEndpoint = server.URL
	writer := &SandboxWriter{c: client, root: root, offlineTest: true}
	_, err = writer.Upload(context.Background(), requested, "application/octet-stream", 4, strings.NewReader("test"))
	if err == nil || !strings.Contains(err.Error(), "sameName=false") {
		t.Fatalf("server-side rename must fail closed: %v", err)
	}
	var protocol *UploadProtocolError
	if !errors.As(err, &protocol) || protocol.Stage != "session_response" || protocol.Kind != "file_path" {
		t.Fatalf("missing safe response invariant: %v", err)
	}
	if chunks.Load() != 0 {
		t.Fatal("multipart upload was sent despite filePath mismatch")
	}
}

func TestSandboxLargeUploadSessionAllowedWithoutSourceRead(t *testing.T) {
	const fileSize int64 = 256 << 20
	var sessions atomic.Int64
	var observedSize atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
		case "/upload/multisessions":
			sessions.Add(1)
			var request struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Files) != 1 {
				t.Error("invalid upload-session request")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			observedSize.Store(request.Files[0].Size)
			w.WriteHeader(http.StatusConflict)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client, err := New(fakeSource{c: Credentials{Authorization: "fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	client.endpoint, client.uploadEndpoint = server.URL, server.URL
	writer := &SandboxWriter{c: client, root: "/_go_sberdisk_rwtest_mock20261031", offlineTest: true}
	// 256 MiB is metadata only: no data is allocated, copied or uploaded.
	// A mock 409 must STILL retain the unknown-outcome quarantine.
	_, err = writer.Upload(context.Background(), writer.root+"/large.dat",
		"application/octet-stream", fileSize, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !IsStatus(err, http.StatusConflict) {
		t.Fatalf("expected quarantined remote 409, got %v", err)
	}
	if sessions.Load() != 1 || observedSize.Load() != fileSize {
		t.Fatalf("large upload session did not preserve size: sessions=%d observedSize=%d", sessions.Load(), observedSize.Load())
	}
}

func TestSandboxMultipartSizeOverflowBeforeAnyNetworkIO(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	client, err := New(fakeSource{c: Credentials{Authorization: "fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	client.endpoint, client.uploadEndpoint = server.URL, server.URL
	writer := &SandboxWriter{c: client, root: "/_go_sberdisk_rwtest_mock20261031", offlineTest: true}
	_, err = writer.Upload(context.Background(), writer.root+"/unrepresentable.dat",
		"application/octet-stream", math.MaxInt64, forbiddenInputReader{})
	if err == nil || !strings.Contains(err.Error(), "Content-Length") {
		t.Fatalf("expected HTTP length overflow, got %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("network accessed before Content-Length overflow detection")
	}
}

func TestUploadSessionBuilderSupportsStrictNamePolicy(t *testing.T) {
	spec := UploadFileSpec{
		ID: 42, AutoRename: false, Category: "Autoload",
		CreatesFolders: true,
		FilePath:       "/_go_sberdisk_rwtest_mock20261031/sub/file.bin",
		FileType:       "application/octet-stream", Size: 1024,
	}
	req, err := BuildUploadSessionMutation([]UploadFileSpec{spec})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(req.Body, []byte(`"autoRename":false`)) {
		t.Fatalf("request missing strict name policy")
	}
}

func TestSandboxUploadSessionConflictSinglePOSTNoFileTransfer(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_mock20261031"
	var sessions atomic.Int64
	var bodyPosts atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
		case "/upload/multisessions":
			sessions.Add(1)
			var request struct {
				Files []UploadFileSpec `json:"files"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Files) != 1 || request.Files[0].AutoRename {
				t.Error("sandbox session must explicitly disable autoRename")
			}
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"message":"fake sensitive conflict body not echoed"}`)
		case "/upload/file/session-fixture":
			bodyPosts.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c, err := New(fakeSource{c: Credentials{Authorization: "test-only"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint, c.uploadEndpoint = srv.URL, srv.URL
	w := &SandboxWriter{c: c, root: root, offlineTest: true}
	_, err = w.Upload(context.Background(), root+"/one.bin", "application/octet-stream", 4, strings.NewReader("1234"))
	if err == nil || !IsStatus(err, 409) {
		t.Fatalf("expected HTTP conflict with zero file bytes: %v", err)
	}
	if sessions.Load() != 1 || bodyPosts.Load() != 0 {
		t.Fatalf("unsafe retry or multipart transfer: sessions=%d filePosts=%d", sessions.Load(), bodyPosts.Load())
	}
	if strings.Contains(err.Error(), "sensitive conflict body") || strings.Contains(err.Error(), "test-only") {
		t.Fatal("private server response or JWT leaked to error")
	}
}
