//go:build linux

package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestKernelReadOnlyMountRetainsStagingAfterAbsentMultipart502(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("kernel FUSE unavailable")
	}
	const root, block, limit = "/_go_sberdisk_rwtest_v96mockonly", 4096, 16 * 4096
	base := t.TempDir()
	state, mnt, journal := filepath.Join(base, "state"), filepath.Join(base, "mnt"), filepath.Join(base, "journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	mock := newV96Cloud()
	var multipart atomic.Int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/upload/file/") {
			multipart.Add(1)
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		mock.ServeHTTP(w, r)
	}))
	defer server.Close()
	gate := &completionHTTPGate{}
	restore := gate.transport(server)
	defer restore()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	budgetFor := func(w *sdk.SandboxWriter) *chunkfs.TransferBudget {
		t.Helper()
		store, err := chunkfs.NewSberDiskPublicationAdapter(client, w, root, journal, block, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		b, err := chunkfs.NewTransferBudget(store, state, root, limit, block, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	budget := budgetFor(writer)
	ns, err := openNamespaceWithConfig(state, budget, block, 2*block, 2*block, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := ns.create(nsRoot, "retained.bin", "file")
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0xa6}, block)
	ctx := t.Context()
	if n, err := ns.WriteAt(ctx, entry.ID, payload, 0); err != nil || n != block {
		t.Fatal("exact staged bytes unavailable", err)
	}
	if err := ns.Sync(ctx, entry.ID); !sdk.IsStatus(err, http.StatusBadGateway) || !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("multipart did not establish unknown block outcome", err)
	}
	manifestPath := filepath.Join(ns.volumePath(entry.ID), "manifest.json")
	ns.close()
	if err := budget.Close(); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	pendingPaths, err := filepath.Glob(filepath.Join(journal, "*.pending"))
	if err != nil || len(pendingPaths) != 1 {
		t.Fatal("expected one SDK marker", err)
	}
	marker, err := os.ReadFile(pendingPaths[0])
	if err != nil {
		t.Fatal(err)
	}
	budget = budgetFor(writer)
	if ns, err := openNamespaceWithConfig(state, budget, block, 2*block, 2*block, 1<<20); ns != nil || !errors.Is(err, chunkfs.ErrPending) {
		t.Fatal("writer mounted with an unresolved block", err)
	}
	if err := budget.Close(); err != nil {
		t.Fatal(err)
	}
	budget = budgetFor(nil)
	defer budget.Close()
	done := make(chan error, 1)
	go func() { done <- runMultiMountWithStore(mnt, state, budget, block, 2*block, 2*block, 1<<20, true) }()
	deadline := time.After(10 * time.Second)
	for exec.Command("mountpoint", "-q", mnt).Run() != nil {
		select {
		case err := <-done:
			t.Fatal("read-only mount refused staged bytes", err)
		case <-deadline:
			t.Fatal("read-only kernel mount deadline")
		case <-time.After(50 * time.Millisecond):
		}
	}
	defer func() {
		if err := exec.Command("fusermount3", "-u", mnt).Run(); err != nil {
			t.Error("same read-only owner unmount", err)
			return
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Error("same read-only owner exit deadline")
		}
	}()
	file := filepath.Join(mnt, entry.Name)
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, payload) {
		t.Fatal("read-only mount lost acknowledged bytes", err)
	}
	fd, err := os.OpenFile(file, os.O_WRONLY, 0)
	if fd != nil {
		fd.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatal("cold mount did not enforce EROFS", err)
	}
	if p, err := os.ReadFile(manifestPath); err != nil || !bytes.Equal(p, manifest) {
		t.Fatal("read-only mount changed pending manifest", err)
	}
	if p, err := os.ReadFile(pendingPaths[0]); err != nil || !bytes.Equal(p, marker) {
		t.Fatal("read-only mount changed SDK marker", err)
	}
	st := budget.Stats()
	if st.AttemptedOps != 3 || st.ReservedBytes != 3*block || multipart.Load() != 1 {
		t.Fatal("unexpected verification traffic or repeated POST", st.AttemptedOps, st.ReservedBytes, multipart.Load())
	}
}
