package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestSandboxObservedFileRenameCopyMoveDelete(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_mutations20261101"
	const a = root + "/a"
	const b = root + "/b"
	var mu sync.Mutex
	entries := map[string]Entry{
		root:             {ID: 1, Name: path.Base(root), FilePath: "/", IsFolder: true},
		a:                {ID: 2, Name: "a", FilePath: root, IsFolder: true},
		b:                {ID: 3, Name: "b", FilePath: root, IsFolder: true},
		a + "/first.bin": {ID: 40, Name: "first.bin", FilePath: a, Bytes: 72},
	}
	nextID := int64(40)
	posts := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "GET" && r.URL.Path == "/files" {
			dir := r.URL.Query().Get("parent")
			list := []Entry{}
			for k, v := range entries {
				if path.Dir(k) == dir {
					list = append(list, v)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(list)}})
			return
		}
		if r.Method != "POST" {
			w.WriteHeader(405)
			return
		}
		posts[r.URL.Path]++
		switch {
		case strings.HasPrefix(r.URL.Path, "/files/rename/"):
			var input struct {
				FileName   string `json:"fileName"`
				AutoRename bool   `json:"autoRename"`
			}
			if json.NewDecoder(r.Body).Decode(&input) != nil || input.AutoRename {
				w.WriteHeader(400)
				return
			}
			id, err := strconv.ParseInt(path.Base(r.URL.Path), 10, 64)
			if err != nil {
				w.WriteHeader(400)
				return
			}
			for k, v := range entries {
				if v.ID != id {
					continue
				}
				dest := path.Join(path.Dir(k), input.FileName)
				if _, exists := entries[dest]; exists {
					w.WriteHeader(409)
					return
				}
				delete(entries, k)
				v.Name = input.FileName
				entries[dest] = v
				_, _ = fmt.Fprint(w, `{"operationId":"mock-rename","payload":{"message":"ok"}}`)
				return
			}
			w.WriteHeader(404)
		case r.URL.Path == "/files/copy" || r.URL.Path == "/files/move":
			var request struct {
				Files      []MutationFile `json:"files"`
				AutoRename bool           `json:"autoRename"`
			}
			if json.NewDecoder(r.Body).Decode(&request) != nil || request.AutoRename || len(request.Files) != 1 {
				w.WriteHeader(400)
				return
			}
			f := request.Files[0]
			prior, ok := entries[f.FromPath]
			if !ok || !entries[f.ToPath].IsFolder {
				w.WriteHeader(404)
				return
			}
			dest := path.Join(f.ToPath, path.Base(f.FromPath))
			if _, exists := entries[dest]; exists {
				w.WriteHeader(409)
				return
			}
			prior.FilePath = f.ToPath
			if r.URL.Path == "/files/copy" {
				nextID++
				prior.ID = nextID
			} else {
				delete(entries, f.FromPath)
			}
			entries[dest] = prior
			_, _ = fmt.Fprint(w, `{"operationId":"mock-transfer","payload":{"message":"ok"}}`)
		case r.URL.Path == "/files/delete":
			var request struct {
				FileIDs []string `json:"fileIds"`
			}
			if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.FileIDs) != 1 {
				w.WriteHeader(400)
				return
			}
			found := false
			for k, v := range entries {
				if strconv.FormatInt(v.ID, 10) == request.FileIDs[0] {
					delete(entries, k)
					found = true
					break
				}
			}
			if !found {
				w.WriteHeader(404)
				return
			}
			_, _ = fmt.Fprint(w, `{"operationId":"mock-delete","payload":{"message":"ok"}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c, e := New(fakeSource{c: Credentials{Authorization: "fake-only"}})
	if e != nil {
		t.Fatal(e)
	}
	c.endpoint, c.uploadEndpoint = server.URL, server.URL
	journal := &sandboxUploadJournal{dir: t.TempDir(), root: root}
	writer := &SandboxWriter{c: c, root: root, offlineTest: true, journal: journal}
	ctx := context.Background()
	src := a + "/first.bin"
	renamed, err := writer.RenameFile(ctx, src, "renamed.bin")
	if err != nil || renamed.ID != 40 {
		t.Fatalf("rename: %+v %v", renamed, err)
	}
	src = a + "/renamed.bin"
	if _, err = writer.TransferFile(ctx, MutationCopy, src, b); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if _, err = writer.TransferFile(ctx, MutationCopy, src, b); err == nil {
		t.Fatal("duplicate copy overwrote existing target")
	}
	if _, err = writer.TransferFile(ctx, MutationMove, b+"/renamed.bin", root); err != nil {
		t.Fatalf("move: %v", err)
	}
	if err = writer.Remove(ctx, root+"/renamed.bin"); err != nil {
		t.Fatalf("remove copy: %v", err)
	}
	if err = writer.Remove(ctx, src); err != nil {
		t.Fatalf("remove source: %v", err)
	}
	any, err := journal.hasAnyPending(ctx)
	if err != nil || any {
		t.Fatalf("mutation reservations not cleaned after successful verification: %v %v", any, err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, k := range []string{"/files/rename/40", "/files/copy", "/files/move", "/files/delete"} {
		if posts[k] != map[string]int{"/files/rename/40": 1, "/files/copy": 1, "/files/move": 1, "/files/delete": 2}[k] {
			t.Fatalf("unexpected POST count %s: %d", k, posts[k])
		}
	}
	if len(entries) != 3 {
		t.Fatalf("unexpected remaining objects: %d", len(entries))
	}
}

func TestSandboxRename503RetainsCrashPersistentQuarantine(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_renamefail20261101"
	var count int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/files":
			entries := []Entry{}
			if r.URL.Query().Get("parent") == root {
				entries = append(entries, Entry{ID: 113, Name: "old.bin", FilePath: root, Bytes: 128})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"data": entries,
				"meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(entries)}})
		case r.Method == "POST" && r.URL.Path == "/files/rename/113":
			count++
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Errorf("unexpected mock request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	client, err := New(fakeSource{c: Credentials{Authorization: "local-fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	client.endpoint, client.uploadEndpoint = server.URL, server.URL
	journalDir := t.TempDir()
	first := &SandboxWriter{c: client, root: root, offlineTest: true, journal: &sandboxUploadJournal{dir: journalDir, root: root}}
	_, err = first.RenameFile(context.Background(), root+"/old.bin", "new.bin")
	if err == nil || !IsStatus(err, 503) {
		t.Fatalf("expected HTTP 503 quarantine: %v", err)
	}
	if count != 1 {
		t.Fatalf("unexpected rename retries: %d", count)
	}
	second := &SandboxWriter{c: client, root: root, offlineTest: true, journal: &sandboxUploadJournal{dir: journalDir, root: root}}
	if _, err = second.RenameFile(context.Background(), root+"/old.bin", "new.bin"); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("second process failed to preserve pending mutation: %v", err)
	}
	if err = second.Remove(context.Background(), root+"/old.bin"); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatalf("mutated source allowed deletion despite uncertainty: %v", err)
	}
	if count != 1 {
		t.Fatalf("ambiguous mutation was repeated: %d", count)
	}
}
