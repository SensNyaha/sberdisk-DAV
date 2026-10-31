package sberdisk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// This deliberately opt-in test is run in TWO freshly created Linux
// containers sharing exactly two named Docker volumes. Containers have
// --network none, NO credentials and NO FUSE. It validates storage
// persistence across container DELETION, not cloud session expiration.
const (
	v15Gate       = "SBERDISK_V15_VOLUME_ACCEPTANCE"
	v15Phase      = "SBERDISK_V15_PHASE"
	v15JournalEnv = "SBERDISK_V15_JOURNAL_DIR"
	v15CacheEnv   = "SBERDISK_V15_CACHE_DIR"
	v15Size       = 1 << 20
)

func TestSandboxDockerVolumeRecreation(t *testing.T) {
	if os.Getenv(v15Gate) != "offline-only" {
		t.Skip("requires explicit offline Docker volume test gate")
	}
	journalDir := os.Getenv(v15JournalEnv)
	cacheDir := os.Getenv(v15CacheEnv)
	phase := os.Getenv(v15Phase)
	if (phase != "prepare" && phase != "verify") ||
		!filepath.IsAbs(journalDir) || !filepath.IsAbs(cacheDir) ||
		journalDir == cacheDir {
		t.Fatal("invalid isolated v15 Docker test configuration")
	}
	for _, dir := range []string{journalDir, cacheDir} {
		st, err := os.Lstat(dir)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 ||
			st.Mode().Perm()&0077 != 0 {
			t.Fatalf("private dedicated Docker volume required: %v", err)
		}
	}
	root := "/_go_sberdisk_rwtest_v15docker2026"
	full := root + "/unresolved-session-1mib.bin"
	cacheFile := filepath.Join(cacheDir, "v15-1mib-vfs-cache-fixture.bin")
	source := bytes.Repeat([]byte("v15-safe-offline-test-block"), v15Size/len("v15-safe-offline-test-block")+1)
	source = source[:v15Size]
	hash := sha256.Sum256(source)
	expectedDigest := hex.EncodeToString(hash[:])
	j, err := openSandboxUploadJournal(root, journalDir)
	if err != nil {
		t.Fatal(err)
	}

	switch phase {
	case "prepare":
		// Fresh namespaced volumes only. Never overwrite an old run,
		// or replace an existing v11/v12 journal marker.
		entries, err := os.ReadDir(journalDir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("test journal not empty; refuse mutation: %v", err)
		}
		if _, err := os.Stat(cacheFile); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("test VFS fixture already exists: %v", err)
		}
		if err := j.acquire(full, v15Size); err != nil {
			t.Fatal(err)
		}
		if err := j.setSourceChecksum(full, expectedDigest); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(cacheFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := f.Write(source)
		if writeErr == nil {
			writeErr = f.Sync()
		}
		closeErr := f.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			t.Fatal(err)
		}
		// The fixture acts as inert VFS-cache data; NO FUSE daemon
		// is launched and no bytes are uploaded anywhere.
		t.Log("V15_PREPARE_1MIB_MARKER_AND_VOLUME_FIXTURE_PASS")
	case "verify":
		info, err := j.info(full)
		if err != nil {
			t.Fatal(err)
		}
		if info.Version != 2 || info.ExpectedSize != v15Size ||
			info.SourceSHA256 != expectedDigest || info.CreatedAt.IsZero() {
			t.Fatalf("journal corruption after container replacement: %+v", info)
		}
		f, err := os.Open(cacheFile)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.New()
		n, readErr := io.Copy(digest, io.LimitReader(f, v15Size+1))
		closeErr := f.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			t.Fatal(err)
		}
		if n != v15Size || hex.EncodeToString(digest.Sum(nil)) != expectedDigest {
			t.Fatal("cached fixture changed after Docker container deletion/recreation")
		}
		// Construct a new SDK instance against an isolated loopback
		// server. No HTTP POST/GET is allowed by the persisted marker.
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()
		client := offlineUploadWriter(t, server.URL)
		client.root = root
		client.journal = j
		_, err = client.Upload(context.Background(), full, "application/octet-stream", v15Size, strings.NewReader("not-sent"))
		if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
			t.Fatalf("new SDK writer bypassed durable marker: %v", err)
		}
		if calls.Load() != 0 {
			t.Fatal("new process contacted mock despite reserved pathname")
		}
		if markerExists, err := j.contains(full); err != nil || !markerExists {
			t.Fatalf("reconciliation changed marker: %v %v", markerExists, err)
		}
		t.Log("V15_VERIFY_AFTER_CONTAINER_DELETE_RECREATE_PASS; NETWORK_REQUESTS=0")
	}
}
