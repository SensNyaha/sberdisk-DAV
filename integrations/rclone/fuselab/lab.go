//go:build linux && sberdisk_offline_lab

// Package fuselab registers a strictly offline rclone backend. Only
// built with explicit sberdisk_offline_lab tag, and isolated by Docker
// --network none. No SberDisk URL or credential is accepted.
package fuselab

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backendrw"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/configmap"
)

const (
	backendName  = "sberdisk_v18_offline"
	root         = "/_go_sberdisk_rwtest_v18fuseoffline2026"
	journal      = "/v18-journal"
	cache        = "/v18-vfs-cache"
	mock         = "/tmp/sberdisk-mock-rw/v18"
	expectedName = "v18-fuse-pending-1mib.bin"
	expectedSize = 1 << 20
)

func init() {
	fs.Register(&fs.RegInfo{Name: backendName, Description: "OFFLINE Linux FUSE + VFS + SDK quarantine test (no cloud)",
		NewFs: NewFs})
}
func event(name string) error {
	if name != "SESSION" && name != "GET" && name != "MULTIPART" && name != "PUT" && name != "BLOCK" {
		return errors.New("unknown safe event code")
	}
	f, err := os.OpenFile(filepath.Join(journal, "v18-events.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(name + "\n")
	if werr == nil {
		werr = f.Sync()
	}
	return errors.Join(werr, f.Close())
}
func validateDir(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
		return errors.New("offline lab requires private non-symlink directory")
	}
	return backendrw.ValidateJournalStorage(dir)
}

type observableFs struct{ *backendrw.OfflineLabFs }

func (f *observableFs) Put(ctx context.Context, in io.Reader, src fs.ObjectInfo, opts ...fs.OpenOption) (fs.Object, error) {
	if err := event("PUT"); err != nil {
		return nil, err
	}
	obj, err := f.OfflineLabFs.Put(ctx, in, src, opts...)
	if errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		if writeErr := event("BLOCK"); writeErr != nil {
			return nil, errors.Join(err, writeErr)
		}
	}
	return obj, err
}
func NewFs(ctx context.Context, name, remoteRoot string, _ configmap.Mapper) (fs.Fs, error) {
	if os.Getenv("SBERDISK_V18_OFFLINE_FUSE") != "1" || os.Getenv("SBERDISK_V17_OFFLINE_LAB") != "1" ||
		os.Getenv("SBERDISK_OFFLINE_RW_TEST") != "1" {
		return nil, errors.New("v18 runtime offline gates are required")
	}
	if remoteRoot != "" {
		return nil, errors.New("v18 prohibits remote roots")
	}
	for _, dir := range []string{journal, cache, mock} {
		if err := validateDir(dir); err != nil {
			return nil, err
		}
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	endpoint := "http://" + listener.Addr().String()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/files":
			if err := event("GET"); err != nil {
				w.WriteHeader(500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
		case r.Method == "POST" && r.URL.Path == "/upload/multisessions":
			var spec struct {
				Files []struct {
					FilePath   string `json:"filePath"`
					Size       int64  `json:"size"`
					AutoRename bool   `json:"autoRename"`
				} `json:"files"`
			}
			err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&spec)
			if err != nil || len(spec.Files) != 1 || spec.Files[0].Size != expectedSize ||
				spec.Files[0].FilePath != root+"/"+expectedName || spec.Files[0].AutoRename {
				w.WriteHeader(400)
				return
			}
			if err := event("SESSION"); err != nil {
				w.WriteHeader(500)
				return
			}
			if os.Getenv("SBERDISK_V18_FAULT") == "disconnect" {
				h, ok := w.(http.Hijacker)
				if !ok {
					w.WriteHeader(500)
					return
				}
				conn, _, err := h.Hijack()
				if err == nil {
					_ = conn.Close()
				}
				return
			}
			if os.Getenv("SBERDISK_V18_FAULT") == "conflict" {
				// HTTP 409 is NOT proof that a previous session was
				// cancelled or expired. SDK v20 must retain quarantine.
				w.WriteHeader(http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.Method == "POST":
			_ = event("MULTIPART")
			w.WriteHeader(500)
		default:
			w.WriteHeader(404)
		}
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 2 * time.Second}
	go func() { _ = server.Serve(listener) }()
	client, err := backendrw.NewOfflineLabFs(ctx, root, journal, endpoint, mock)
	if err != nil {
		_ = server.Close()
		return nil, err
	}
	return &observableFs{OfflineLabFs: client}, nil
}
