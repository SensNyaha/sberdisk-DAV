package chunkfs

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestParentPreflightDistinguishesReadFailureFromDispatchedCreate(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_parentpreflight"
	const block = 4096
	want := bytes.Repeat([]byte{0x85}, block)
	for _, mode := range []string{"block", "ordinary final"} {
		t.Run(mode, func(t *testing.T) {
			for _, fault := range []struct {
				name             string
				failLookup       int32
				dispatchedCreate bool
			}{
				{name: "initial lookup fails", failLookup: 1},
				{name: "mkdir lookup fails", failLookup: 2},
				{name: "create response fails", dispatchedCreate: true},
			} {
				t.Run(fault.name, func(t *testing.T) {
					cloud := newLocalLoopbackCloud()
					var armed, denyLookup atomic.Bool
					var parentGETs, folderPOSTs, uploadPOSTs atomic.Int32
					failLookup := fault.failLookup
					if mode == "ordinary final" && failLookup != 0 {
						failLookup++ // Finalize checks the publication path before the intent.
					}
					srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if armed.Load() {
							switch {
							case r.Method == "GET" && r.URL.Path == "/files" && r.URL.Query().Get("parent") == root:
								if parentGETs.Add(1) >= failLookup && denyLookup.Load() {
									w.WriteHeader(http.StatusBadGateway)
									return
								}
							case r.Method == "POST" && r.URL.Path == "/files/create":
								folderPOSTs.Add(1)
								if fault.dispatchedCreate {
									w.WriteHeader(http.StatusBadGateway)
									return
								}
							case r.Method == "POST":
								uploadPOSTs.Add(1)
							}
						}
						cloud.ServeHTTP(w, r)
					}))
					t.Cleanup(srv.Close)
					client := newTrustedPublicationLoopbackClient(t, srv)
					journal := t.TempDir()
					if err := os.Chmod(journal, 0700); err != nil {
						t.Fatal(err)
					}
					writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
					if err != nil {
						t.Fatal(err)
					}
					store, err := NewSberDiskPublicationAdapter(client, writer, root, journal, block, block)
					if err != nil {
						t.Fatal(err)
					}
					v, err := Open(Options{Dir: t.TempDir(), BlockBytes: block, MaxStageBytes: 2 * block, Store: store})
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = v.Close() })
					ctx := t.Context()
					if n, err := v.WriteAt(ctx, want, 0); n != len(want) || err != nil {
						t.Fatalf("stage write: %d %v", n, err)
					}
					attempt := func() error { return v.Sync(ctx) }
					if mode == "ordinary final" {
						if err := v.Sync(ctx); err != nil {
							t.Fatal(err)
						}
						const key = "files/final.bin"
						if err := v.BindPublication(ctx, key); err != nil {
							t.Fatal(err)
						}
						attempt = func() error { return v.Finalize(ctx, key, block, digest(want)) }
					}
					denyLookup.Store(failLookup != 0)
					armed.Store(true)
					err = attempt()
					if !sdk.IsStatus(err, http.StatusBadGateway) || errors.Is(err, ErrPending) != fault.dispatchedCreate {
						t.Fatalf("parent failure disposition: %v", err)
					}
					_, final := v.FinalState()
					if (v.m.Pending != nil || final) != fault.dispatchedCreate || uploadPOSTs.Load() != 0 {
						t.Fatal("wrong durable intent or a file upload was dispatched")
					}
					if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
						t.Fatalf("unexpected file-upload marker: %v", err)
					}
					got := make([]byte, len(want))
					if n, err := v.ReadAt(ctx, got, 0); n != len(want) || err != nil || !bytes.Equal(got, want) {
						t.Fatalf("acknowledged bytes changed: %d %v", n, err)
					}
					if fault.dispatchedCreate {
						before := parentGETs.Load()
						if err := attempt(); !errors.Is(err, ErrPending) || parentGETs.Load() != before ||
							folderPOSTs.Load() != 1 || uploadPOSTs.Load() != 0 {
							t.Fatalf("uncertain create was replayed: %v", err)
						}
						return
					}
					if folderPOSTs.Load() != 0 {
						t.Fatal("read failure dispatched a create")
					}
					denyLookup.Store(false)
					if err := attempt(); err != nil || uploadPOSTs.Load() != 2 {
						t.Fatalf("fresh attempt should complete exactly one file upload: %v", err)
					}
				})
			}
		})
	}
}
