//go:build linux

package sberdisk

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOwnerContextLiveGuardUsesBothPinnedHostsAndRetainsIntent(t *testing.T) {
	for _, c := range []struct {
		name, host, path string
		allowed          bool
	}{
		{"create-api", "apigw.sberdisk.ru", "/files/create", true},
		{"session-upload", "upload.sberdisk.ru", "/upload/multisessions", true},
		{"multipart-upload", "upload.sberdisk.ru", "/upload/file/offline-session", true},
		{"wrong-session-host", "apigw.sberdisk.ru", "/upload/multisessions", false},
		{"wrong-create-host", "upload.sberdisk.ru", "/files/create", false},
		{"delete-forbidden", "apigw.sberdisk.ru", "/files/delete", false},
		{"untrusted-host", "example.invalid", "/upload/multisessions", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if e := os.Chmod(dir, 0700); e != nil {
				t.Fatal(e)
			}
			root := safeConcurrentTestRoot
			full := root + "/owner.bin"
			owner := strings.Repeat("a", 64)
			j, e := openSandboxUploadJournal(root, dir)
			if e != nil {
				t.Fatal(e)
			}
			if e = j.acquireWithOwner(full, 4, owner); e != nil {
				t.Fatal(e)
			}
			before, e := os.ReadFile(j.marker(full))
			if e != nil {
				t.Fatal(e)
			}
			var delegated atomic.Int32
			g := &ownerContextLiveGuard{root: root, journal: dir, full: full, owner: owner, next: testRoundTrip(func(*http.Request) (*http.Response, error) {
				delegated.Add(1)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
			})}
			r, e := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://"+c.host+c.path, nil)
			if e != nil {
				t.Fatal(e)
			}
			res, e := g.RoundTrip(r)
			if res != nil {
				res.Body.Close()
			}
			if c.allowed && (e != nil || delegated.Load() != 1) || !c.allowed && (e == nil || delegated.Load() != 0) {
				t.Fatal("pinned canary route delegated incorrectly", e)
			}
			after, e := os.ReadFile(j.marker(full))
			if e != nil || string(before) != string(after) {
				t.Fatal("transport guard changed caller quarantine", e)
			}
		})
	}
}
