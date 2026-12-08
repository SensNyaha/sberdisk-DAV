//go:build sberdisk_offline_lab

// Real VFS -> real backendrw.Fs.Put -> real SandboxWriter -> loopback mock.
// NEVER compiled into a production binary without explicit build tag.
// Run in two different Docker containers, all networking disabled.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backendrw"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	_ "github.com/rclone/rclone/backend/local"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config"
	"github.com/rclone/rclone/vfs"
	"github.com/rclone/rclone/vfs/vfscommon"
)

const (
	gate       = "SBERDISK_V17_OFFLINE_LAB"
	root       = "/_go_sberdisk_rwtest_v17offline2026"
	filename   = "pending-sberdisk-1mib.bin"
	journalDir = "/v17-journal"
	cacheDir   = "/v17-vfs-cache"
	backingDir = "/tmp/sberdisk-mock-rw/v17"
	size       = 1 << 20
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "V17_FAIL", err)
		os.Exit(1)
	}
}
func fixture() []byte {
	pattern := []byte("v17-real-rclone-vfs-sdk-upload-session-offline\n")
	return bytes.Repeat(pattern, size/len(pattern)+1)[:size]
}
func validPrivateDir(dir string) error {
	st, e := os.Lstat(dir)
	if e != nil {
		return e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
		return errors.New("v17 requires a private real directory")
	}
	return backendrw.ValidateJournalStorage(dir)
}
func eventCount() (int, error) {
	b, err := os.ReadFile(filepath.Join(journalDir, "v17-accepted-sessions.log"))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return bytes.Count(b, []byte("SESSION_POST\n")), nil
}
func appendSession() error {
	f, err := os.OpenFile(filepath.Join(journalDir, "v17-accepted-sessions.log"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write([]byte("SESSION_POST\n"))
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	return errors.Join(writeErr, closeErr)
}
func main() {
	phase := flag.String("phase", "", "prepare or recover")
	fault := flag.String("fault", "503", "only 503 or disconnect (loopback fixture)")
	flag.Parse()
	if os.Getenv(gate) != "1" || os.Getenv("SBERDISK_OFFLINE_RW_TEST") != "1" ||
		(*phase != "prepare" && *phase != "recover") || (*fault != "503" && *fault != "disconnect") {
		must(errors.New("offline gates and explicit phase are mandatory"))
	}
	for _, dir := range []string{journalDir, cacheDir, backingDir} {
		must(validPrivateDir(dir))
	}
	if *phase == "prepare" {
		entries, err := os.ReadDir(journalDir)
		must(err)
		if len(entries) > 0 {
			must(errors.New("journal not empty; refusing to reuse"))
		}
		entries, err = os.ReadDir(backingDir)
		must(err)
		if len(entries) > 0 {
			must(errors.New("backing store not empty; refusing to reuse"))
		}
	} else {
		n, err := eventCount()
		must(err)
		if n != 1 {
			must(fmt.Errorf("expected exactly one previous session, got %d", n))
		}
		info, err := sdk.ReadSandboxPendingUpload(root, journalDir, root+"/"+filename)
		must(err)
		if info.Version != 2 || info.ExpectedSize != size {
			must(fmt.Errorf("pending marker lost/corrupt: %+v", info))
		}
	}
	var gets, posts, uploads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/files":
			gets.Add(1)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
		case r.Method == "POST" && r.URL.Path == "/upload/multisessions":
			posts.Add(1)
			if e := appendSession(); e != nil {
				w.WriteHeader(500)
				return
			}
			var req struct {
				Files []struct {
					AutoRename bool   `json:"autoRename"`
					Size       int64  `json:"size"`
					FilePath   string `json:"filePath"`
				} `json:"files"`
			}
			if e := json.NewDecoder(r.Body).Decode(&req); e != nil || len(req.Files) != 1 ||
				req.Files[0].AutoRename || req.Files[0].Size != size || req.Files[0].FilePath != root+"/"+filename {
				w.WriteHeader(400)
				return
			}
			// Server may have committed a session. For disconnect, the
			// loopback server deliberately drops TCP without any response.
			if *fault == "disconnect" {
				h, ok := w.(http.Hijacker)
				if !ok {
					w.WriteHeader(500)
					return
				}
				conn, _, e := h.Hijack()
				if e != nil {
					return
				}
				_ = conn.Close()
				return
			}
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.Method == "POST":
			uploads.Add(1)
			w.WriteHeader(500)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	must(config.SetCacheDir(cacheDir))
	ctx := context.Background()
	backend, err := backendrw.NewOfflineLabFs(ctx, root, journalDir, server.URL, backingDir)
	must(err)
	opt := vfscommon.Opt
	opt.CacheMode = vfscommon.CacheModeWrites
	opt.PollInterval = 0
	opt.Refresh = false
	opt.CachePollInterval = fs.Duration(60 * time.Second)
	opt.WriteBack = fs.Duration(200 * time.Millisecond)
	// Real VFS writes through the production backendrw.Put method;
	// the offline-only hook only replaces fixed API hosts + read metadata.
	v := vfs.New(ctx, backend, &opt)
	payload := fixture()
	sum := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(sum[:])
	if *phase == "prepare" {
		h, e := v.Create(filename)
		must(e)
		n, e := h.Write(payload)
		if e != nil || n != size {
			must(fmt.Errorf("VFS write failed: %d %v", n, e))
		}
		must(h.Close())
	}
	// The restarted VFS must retry more than once. This is essential:
	// the journal must survive AUTOMATIC backoff/retry, not merely block
	// one manually initiated Put. The prepare phase needs one POST only.
	minimumAttempts := int32(1)
	if *phase == "recover" {
		minimumAttempts = 3
	}
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		if backend.Attempts() >= minimumAttempts && backend.Blocked() >= minimumAttempts {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if backend.Attempts() < minimumAttempts || backend.Blocked() < minimumAttempts {
		must(fmt.Errorf("VFS replay did not retry safely: want=%d attempts=%d blocked=%d", minimumAttempts, backend.Attempts(), backend.Blocked()))
	}
	n, err := eventCount()
	must(err)
	if n != 1 || uploads.Load() != 0 || (*phase == "recover" && (posts.Load() != 0 || gets.Load() != 0)) ||
		(*phase == "prepare" && posts.Load() != 1) {
		must(fmt.Errorf("unsafe HTTP replay: sessions=%d GET=%d POST=%d multipart=%d",
			n, gets.Load(), posts.Load(), uploads.Load()))
	}
	info, err := sdk.ReadSandboxPendingUpload(root, journalDir, root+"/"+filename)
	must(err)
	if info.Version != 2 || info.ExpectedSize != size {
		must(errors.New("quarantine marker disappeared"))
	}
	if _, err = os.Stat(filepath.Join(backingDir, filename)); !errors.Is(err, os.ErrNotExist) {
		must(errors.New("mock backend unexpectedly got full file"))
	}
	if *phase == "prepare" {
		fmt.Printf("V17_REAL_SDK_SESSION_AMBIGUOUS_QUARANTINED attempts=%d post=%d bytes=%d sha256=%s\n",
			backend.Attempts(), posts.Load(), size, expectedHash)
	} else {
		fmt.Printf("V17_REAL_VFS_REPLAY_BLOCKED_BEFORE_HTTP attempts=%d blocked=%d session_posts_total=%d new_get=%d new_post=%d\n",
			backend.Attempts(), backend.Blocked(), n, gets.Load(), posts.Load())
	}
	// Intentionally terminate without VFS.Shutdown, preserving dirty
	// VFS data for restart. Neither phase erases the pending marker.
	os.Exit(0)
}
