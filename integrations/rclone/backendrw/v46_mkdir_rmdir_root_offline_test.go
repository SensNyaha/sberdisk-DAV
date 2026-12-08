//go:build sberdisk_offline_lab

package backendrw

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strconv"
	"sync"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
)

// This reproduces rclone mkdir rwlab:alpha and rclone rmdir rwlab:alpha.
// Both pass dir="" to the backend: the target is encoded in Fs.Root().
func TestV46RcloneEmptyDirectoryRootMkdirAndRmdir(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v46emptyroot20261102"
	var mu sync.Mutex
	folders := map[string]int64{root: 1}
	nextID := int64(10)
	creates, deletes := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/files":
			parent := r.URL.Query().Get("parent")
			list := []sdk.Entry{}
			for p, id := range folders {
				if path.Dir(p) == parent {
					list = append(list, sdk.Entry{ID: id, Name: path.Base(p), FilePath: parent, IsFolder: true})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(list)}})
		case r.Method == "POST" && r.URL.Path == "/files/create":
			var input struct {
				FileName   string `json:"fileName"`
				FilePath   string `json:"filePath"`
				AutoRename bool   `json:"autoRename"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.AutoRename || input.FilePath != root || input.FileName != "alpha" {
				t.Errorf("unexpected cloud mkdir request: %+v %v", input, err)
				w.WriteHeader(400)
				return
			}
			full := path.Join(input.FilePath, input.FileName)
			if _, ok := folders[full]; ok {
				w.WriteHeader(409)
				return
			}
			nextID++
			folders[full] = nextID
			creates++
			w.WriteHeader(201)
			_, _ = fmt.Fprint(w, `{"operationId":"mock-create","payload":{"message":"ok"}}`)
		case r.Method == "POST" && r.URL.Path == "/files/delete":
			var input struct {
				IDs []string `json:"fileIds"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.IDs) != 1 {
				t.Errorf("bad delete %v %+v", err, input)
				w.WriteHeader(400)
				return
			}
			found := false
			for full, id := range folders {
				if full != root && strconv.FormatInt(id, 10) == input.IDs[0] {
					delete(folders, full)
					found = true
					break
				}
			}
			if !found {
				w.WriteHeader(404)
				return
			}
			deletes++
			_, _ = fmt.Fprint(w, `{"operationId":"mock-delete","payload":{"message":"ok"}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	journalDir, err := os.MkdirTemp("/tmp", "v46-journal-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(journalDir) })
	if err = os.Chmod(journalDir, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewOfflineLabWriter(root, journalDir, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	sandbox := &Fs{root: root, sandboxRoot: root, writer: writer}
	child := &Fs{root: root + "/alpha", sandboxRoot: root, writer: writer}
	for _, f := range []*Fs{sandbox, child} {
		f.features = (&fs.Features{ReadMimeType: true, CanHaveEmptyDirectories: true}).Fill(ctx, f)
		if !f.Features().CanHaveEmptyDirectories {
			t.Fatal("rclone empty directory feature missing")
		}
	}
	if err := sandbox.Mkdir(ctx, ""); err != nil {
		t.Fatal("already existing sandbox root must be idempotent", err)
	}
	if err := child.Mkdir(ctx, ""); err != nil {
		t.Fatal("rclone mkdir rwlab:alpha failed", err)
	}
	if err := child.Mkdir(ctx, ""); err != nil {
		t.Fatal("repeat rclone mkdir must be idempotent", err)
	}
	if err := sandbox.Rmdir(ctx, ""); err == nil {
		t.Fatal("sandbox root deletion was allowed")
	}
	if err := child.Rmdir(ctx, ""); err != nil {
		t.Fatal("rclone rmdir rwlab:alpha failed", err)
	}
	if creates != 1 || deletes != 1 {
		t.Fatalf("wrong cloud mutations mkdir=%d rmdir=%d", creates, deletes)
	}
	if _, ok := folders[root]; !ok {
		t.Fatal("sandbox root disappeared")
	}
	if _, ok := folders[root+"/alpha"]; ok {
		t.Fatal("alpha was not deleted")
	}
}
