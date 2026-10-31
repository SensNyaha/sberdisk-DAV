package sberdisk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync"
	"testing"
)

func TestVerifiedCreateAndUploadJSONShapes(t *testing.T) {
	folder, err := BuildCreateFolderMutation("/existing", "new-folder", false)
	if err != nil {
		t.Fatal(err)
	}
	if folder.Route.Path != "/files/create" || folder.Route.SuccessStatus != 201 ||
		string(folder.Body) != `{"filePath":"/existing","fileName":"new-folder","autoRename":false}` {
		t.Fatalf("create JSON or route mismatch: %q", folder.Body)
	}
	spec := UploadFileSpec{
		ID: 1, AutoRename: true, Category: "Autoload", CreatesFolders: true,
		FilePath: "/existing/new-folder/sample.bin", FileType: "application/octet-stream", Size: 11480,
	}
	session, err := BuildUploadSessionMutation([]UploadFileSpec{spec})
	if err != nil {
		t.Fatal(err)
	}
	if session.Route.Path != "/upload/multisessions" || session.Route.SuccessStatus != 200 ||
		string(session.Body) != `{"files":[{"id":1,"autoRename":true,"category":"Autoload","createsFolders":true,"filePath":"/existing/new-folder/sample.bin","fileType":"application/octet-stream","size":11480}]}` {
		t.Fatalf("multisessions JSON does not match observed HAR: %q", session.Body)
	}
	for _, bad := range []UploadFileSpec{
		{ID: 1, AutoRename: true, Category: "Autoload", CreatesFolders: true, FilePath: "/../outside", FileType: "application/octet-stream", Size: 1},
		{ID: 1, AutoRename: false, Category: "Autoload", CreatesFolders: false, FilePath: "/ok", FileType: "application/octet-stream", Size: 1},
		{ID: 1, AutoRename: true, Category: "wrong", CreatesFolders: true, FilePath: "/ok", FileType: "application/octet-stream", Size: 1},
	} {
		if _, e := BuildUploadSessionMutation([]UploadFileSpec{bad}); e == nil {
			t.Fatalf("unobserved upload parameters accepted: %+v", bad)
		}
	}
}

func TestOfflineBrowserSequenceCreateUploadAndReadback(t *testing.T) {
	ctx := context.Background()
	content := bytes.Repeat([]byte("SberDisk test binary data\x00"), 1000)
	checksum := sha256.Sum256(content)
	var mu sync.Mutex
	created := false
	uploaded := false
	calls := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls[r.URL.Path]++
		mu.Unlock()
		auth, err := r.Cookie("Authorization")
		if err != nil || auth.Value != "fixture-jwt" {
			t.Error("fixture JWT absent")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/files/create":
			if r.Method != "POST" {
				t.Error("create wrong method")
			}
			var v struct {
				FilePath, FileName string
				AutoRename         bool
			}
			if err := json.NewDecoder(r.Body).Decode(&v); err != nil || v.FilePath != "/existing" ||
				v.FileName != "test-folder" || v.AutoRename {
				t.Errorf("unexpected folder request")
			}
			mu.Lock()
			created = true
			mu.Unlock()
			w.WriteHeader(201)
			fmt.Fprint(w, `{"operationId":"op-create","payload":{"message":"created"}}`)
		case "/upload/multisessions":
			var v struct{ Files []UploadFileSpec }
			if err := json.NewDecoder(r.Body).Decode(&v); err != nil || len(v.Files) != 1 ||
				v.Files[0].FilePath != "/existing/test-folder/test.bin" || v.Files[0].Size != int64(len(content)) {
				t.Errorf("unexpected session spec: %v", err)
			}
			mu.Lock()
			wasCreated := created
			mu.Unlock()
			if !wasCreated {
				t.Error("upload started before folder creation")
			}
			fmt.Fprintf(w, `{"sessions":[{"id":1,"sessionId":"uuid-fixture","size":%d,"filePath":"/existing/test-folder/test.bin","fileId":"999999"}]}`, len(content))
		case "/upload/file/uuid-fixture":
			media, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if e != nil || media != "multipart/form-data" {
				t.Errorf("wrong multipart mime: %v", e)
				w.WriteHeader(400)
				return
			}
			reader := multipart.NewReader(r.Body, params["boundary"])
			filePart, e := reader.NextPart()
			if e != nil || filePart.FormName() != "file" || filePart.FileName() != "blob" ||
				filePart.Header.Get("Content-Type") != "application/octet-stream" {
				t.Errorf("wrong file multipart part: %v", e)
				w.WriteHeader(400)
				return
			}
			hash := sha256.New()
			n, e := io.Copy(hash, filePart)
			if e != nil || n != int64(len(content)) || !bytes.Equal(hash.Sum(nil), checksum[:]) {
				t.Errorf("multipart content corrupt: len=%d err=%v", n, e)
			}
			dest, e := reader.NextPart()
			if e != nil || dest.FormName() != "path" {
				t.Errorf("missing path form field: %v", e)
				w.WriteHeader(400)
				return
			}
			value, e := io.ReadAll(dest)
			if e != nil || string(value) != "/existing/test-folder" {
				t.Errorf("wrong upload directory")
			}
			mu.Lock()
			uploaded = true
			mu.Unlock()
			fmt.Fprint(w, `{"message":"uploaded"}`)
		case "/files":
			mu.Lock()
			wasUploaded := uploaded
			mu.Unlock()
			if !wasUploaded {
				t.Error("readback before upload")
			}
			fmt.Fprintf(w, `{"data":[{"id":999999,"name":"test.bin","bytes":%d,"isFolder":false,"filePath":"/existing/test-folder"}],"meta":{"current_page":1,"last_page":1,"total":1}}`, len(content))
		default:
			t.Errorf("unexpected mock path")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	client, err := New(fakeSource{c: Credentials{Authorization: "fixture-jwt"}})
	if err != nil {
		t.Fatal(err)
	}
	client.endpoint = server.URL
	if e := client.SetOfflineUploadTestEndpoint(server.URL); e != nil {
		t.Fatal(e)
	}
	folder, e := BuildCreateFolderMutation("/existing", "test-folder", false)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := client.ExecuteObservedCreateOffline(ctx, folder, true)
	if e != nil || receipt.OperationID != "op-create" {
		t.Fatalf("create %+v: %v", receipt, e)
	}
	sessionReq, e := BuildUploadSessionMutation([]UploadFileSpec{{ID: 1, AutoRename: true, Category: "Autoload", CreatesFolders: true, FilePath: "/existing/test-folder/test.bin", FileType: "application/octet-stream", Size: int64(len(content))}})
	if e != nil {
		t.Fatal(e)
	}
	sessions, e := client.ExecuteObservedSessionsOffline(ctx, sessionReq, true)
	if e != nil || len(sessions.Sessions) != 1 || sessions.Sessions[0].SessionID != "uuid-fixture" {
		t.Fatalf("sessions %+v: %v", sessions, e)
	}
	confirm, e := client.ExecuteObservedUploadOffline(ctx, sessions.Sessions[0], "application/octet-stream", bytes.NewReader(content), true)
	if e != nil || confirm.Message != "uploaded" {
		t.Fatalf("file receipt %+v: %v", confirm, e)
	}
	listing, e := client.Find(ctx, "/existing/test-folder/test.bin")
	if e != nil || listing.Bytes != int64(len(content)) {
		t.Fatalf("readback listing: %+v: %v", listing, e)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, want := range []string{"/files/create", "/upload/multisessions", "/upload/file/uuid-fixture", "/files"} {
		if calls[want] != 1 {
			t.Errorf("%s called %d times", want, calls[want])
		}
	}
}

func TestUploadOfflineGuardAndShortSource(t *testing.T) {
	c, _ := New(fakeSource{c: Credentials{Authorization: "fixture"}})
	ss := UploadSession{ID: 1, SessionID: "session-id", Size: 10, FilePath: "/test/x.txt", FileID: "1"}
	if _, err := c.ExecuteObservedUploadOffline(context.Background(), ss, "text/plain", strings.NewReader("a"), true); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatalf("production upload host not rejected: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		fmt.Fprint(w, `{"message":"ok"}`)
	}))
	defer srv.Close()
	if err := c.SetOfflineUploadTestEndpoint(srv.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteObservedUploadOffline(context.Background(), ss, "text/plain", strings.NewReader("a"), true); err == nil {
		t.Fatal("short file upload treated as success")
	}
	if e := c.SetOfflineUploadTestEndpoint(UploadAPIEndpoint); !errors.Is(e, ErrWriteContractUnverified) {
		t.Fatalf("nonlocal endpoint allowed: %v", e)
	}
}

func TestFolderCreateValidation(t *testing.T) {
	for _, tc := range []struct{ parent, name string }{
		{"relative", "f"}, {"/../bad", "f"}, {"/", ""}, {"/", "../x"},
		{"/ok", "a/b"}, {"/ok", "x\\y"},
	} {
		if _, err := BuildCreateFolderMutation(tc.parent, tc.name, false); err == nil {
			t.Errorf("unsafe create accepted: parent=%q", tc.parent)
		}
	}
	folder, err := BuildCreateFolderMutation("/", "root-test", false)
	if err != nil || folder.Route.SuccessStatus != 201 {
		t.Fatalf("valid root create rejected: %v", err)
	}
	if path.Dir("/existing/test-folder/test.bin") != "/existing/test-folder" {
		t.Fatal("incorrect file parent")
	}
}
