// Command sberdisk-v16-vfs-lab exercises REAL rclone VFS writeback,
// not the FUSE kernel. Strictly OFFLINE, no JWT or SberDisk HTTP code.
// It is only intended to run in separately recreated Docker containers.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/mockrw"
	_ "github.com/rclone/rclone/backend/local" // rclone VFS data and metadata cache
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config"
	"github.com/rclone/rclone/fs/config/configmap"
	"github.com/rclone/rclone/vfs"
	"github.com/rclone/rclone/vfs/vfscommon"
)

const (
	gate      = "SBERDISK_V16_OFFLINE_LAB"
	cachePath = "/v16-vfs-cache"
	storePath = "/tmp/sberdisk-mock-rw/v16"
	testName  = "v16-dirty-write-1mib.bin"
	fileSize  = 1 << 20
)

func fail(err error) {
	fmt.Fprintln(os.Stderr, "v16-vfs-lab:", err)
	os.Exit(1)
}
func fixture() []byte {
	pattern := []byte("rclone-native-VFS-writeback-v16-offline\n")
	return bytes.Repeat(pattern, fileSize/len(pattern)+1)[:fileSize]
}
func main() {
	phase := flag.String("phase", "", "prepare or recover")
	flag.Parse()
	if os.Getenv(gate) != "1" || os.Getenv("SBERDISK_OFFLINE_RW_TEST") != "1" ||
		(*phase != "prepare" && *phase != "recover") {
		fail(errors.New("offline-only test gate and phase required"))
	}
	for _, dir := range []string{cachePath, storePath} {
		st, e := os.Lstat(dir)
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			fail(fmt.Errorf("missing real offline named volume: %s", dir))
		}
	}
	if err := config.SetCacheDir(cachePath); err != nil {
		fail(err)
	}
	ctx := context.Background()
	remote, err := mockrw.NewFs(ctx, "v16-mock", "", configmap.Simple{"root_dir": storePath})
	if err != nil {
		fail(err)
	}
	opt := vfscommon.Opt
	opt.CacheMode = vfscommon.CacheModeWrites
	opt.PollInterval = 0
	opt.Refresh = false
	opt.CachePollInterval = fs.Duration(60 * time.Second)
	// In prepare phase VFS must NOT upload the file. Recover opens the
	// same disk cache with a short writeback delay and no user writes.
	if *phase == "prepare" {
		opt.WriteBack = fs.Duration(24 * time.Hour)
	} else {
		opt.WriteBack = fs.Duration(200 * time.Millisecond)
	}
	payload := fixture()
	digest := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(digest[:])
	backendFile := filepath.Join(storePath, testName)
	switch *phase {
	case "prepare":
		if _, e := os.Stat(backendFile); !errors.Is(e, os.ErrNotExist) {
			fail(fmt.Errorf("backend fixture already exists; refusing overwrite: %v", e))
		}
		entries, e := os.ReadDir(storePath)
		if e != nil || len(entries) != 0 {
			fail(errors.New("mock backend volume not empty; refusing reuse"))
		}
		v := vfs.New(ctx, remote, &opt)
		handle, e := v.Create(testName)
		if e != nil {
			fail(e)
		}
		n, e := handle.Write(payload)
		if e != nil || n != len(payload) {
			fail(fmt.Errorf("VFS short write: %d / %v", n, e))
		}
		if e = handle.Close(); e != nil {
			fail(e)
		}
		// The absence of the backend file is the key distinction from
		// an already-uploaded and merely cached readback.
		if _, e = os.Stat(backendFile); !errors.Is(e, os.ErrNotExist) {
			fail(fmt.Errorf("writeback happened too soon: %v", e))
		}
		// Deliberately exit WITHOUT VFS.Shutdown(), simulating an abrupt
		// process death after the write handle closed and disk cache was
		// populated. The container is subsequently deleted.
		fmt.Printf("V16_REAL_RCLONE_VFS_DIRTY_CACHE_PREPARED size=%d sha256=%s\n", n, expectedHash)
		os.Exit(0)
	case "recover":
		if _, e := os.Stat(backendFile); !errors.Is(e, os.ErrNotExist) {
			fail(fmt.Errorf("backend already contains fixture before recover: %v", e))
		}
		v := vfs.New(ctx, remote, &opt)
		defer v.Shutdown()
		deadline := time.Now().Add(20 * time.Second)
		for {
			f, e := os.Open(backendFile)
			if e == nil {
				h := sha256.New()
				n, copyErr := io.Copy(h, io.LimitReader(f, fileSize+1))
				closeErr := f.Close()
				if copyErr == nil && closeErr == nil && n == fileSize &&
					hex.EncodeToString(h.Sum(nil)) == expectedHash {
					break
				}
			} else if !errors.Is(e, os.ErrNotExist) {
				fail(e)
			}
			if time.Now().After(deadline) {
				fail(errors.New("rclone VFS did not replay pending cache on restart or readback mismatched"))
			}
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Printf("V16_REAL_RCLONE_VFS_REPLAY_AFTER_CONTAINER_RECREATE_PASS size=%d sha256=%s\n", fileSize, expectedHash)
	}
}
