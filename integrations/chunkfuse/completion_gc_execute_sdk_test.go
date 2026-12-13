//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestGCExecutionSDKHTTPSExactReceiptsAndWriterFreeRecovery(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "applied"}[applied], func(t *testing.T) {
			ctx := context.Background()
			cloud := newV96Cloud()
			var posts atomic.Int64
			var waitingProof atomic.Bool
			var proofParents, proofTrash atomic.Int64
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" && r.URL.Path == "/files/delete" {
					if posts.Add(1) == 1 {
						if applied {
							cloud.ServeHTTP(httptest.NewRecorder(), r)
						}
						w.WriteHeader(503)
						return
					}
					waitingProof.Store(true)
				}
				if r.Method == "GET" && r.URL.Path == "/files" && waitingProof.Load() {
					query := r.URL.Query()
					if query.Get("filesGroups[]") == "Trash" {
						proofTrash.Add(1)
						waitingProof.Store(false)
					} else if strings.Contains(query.Get("parent"), "/chunkfs/") {
						proofParents.Add(1)
					}
				}
				cloud.ServeHTTP(w, r)
			}))
			defer server.Close()
			gate := &completionHTTPGate{held: make(chan struct{}), exited: make(chan struct{})}
			restore := gate.transport(server)
			defer restore()
			const root = "/_go_sberdisk_rwtest_v96mockonly"
			base := t.TempDir()
			state, journal, queue, mnt := filepath.Join(base, "state"), filepath.Join(base, "journal"), filepath.Join(base, "queue"), filepath.Join(base, "mnt")
			for _, dir := range []string{journal, queue} {
				if os.Mkdir(dir, 0700) != nil {
					t.Fatal("private fixture")
				}
			}
			client, err := sdk.New(v96Creds{})
			if err != nil {
				t.Fatal(err)
			}
			writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
			if err != nil {
				t.Fatal(err)
			}
			adapter, err := chunkfs.NewSberDiskAdapter(client, writer, root, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			store, err := chunkfs.NewTransferBudget(adapter, state, root, 5_000_000, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			n, err := openNamespaceWithConfig(state, store, 4096, 8192, 16384, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			q, err := openCompletionQueue(queue)
			if err != nil {
				t.Fatal(err)
			}
			if err = q.prepare(ctx, n, mnt); err != nil {
				t.Fatal(err)
			}
			original := bytes.Repeat([]byte{37}, 9001)
			item, err := n.create(nsRoot, "source.bin", "file")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = n.WriteAt(ctx, item.ID, original, 0); err != nil {
				t.Fatal(err)
			}
			meta := completionMetainfo([]string{"source.bin"}, [][]byte{original}, false)
			m, err := parseCompletionTorrent(meta)
			if err != nil {
				t.Fatal(err)
			}
			if err = q.register(ctx, meta); err != nil {
				t.Fatal(err)
			}
			if err = q.enqueue(ctx, m.InfoHash, "", false); err != nil {
				t.Fatal(err)
			}
			if err = q.process(ctx, n, m.InfoHash); err != nil {
				t.Fatal(err)
			}
			proof, err := chunkfs.NewNetworkStore(store, n.networkBudget, 4096)
			if err != nil {
				t.Fatal(err)
			}
			check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, root, journal) }
			plan, err := planCompletionGC(ctx, n, q, m.InfoHash, proof, check)
			if err != nil {
				t.Fatal(err)
			}
			sha, _ := gcPlanSHA(plan)
			if err = executeCompletionGC(ctx, n, q, plan, sha, journal, proof, check, false, false); !errors.Is(err, chunkfs.ErrPending) {
				t.Fatal("SDK lost response not retained", err)
			}
			if posts.Load() != 1 {
				t.Fatal("multiple initial deletion calls")
			}
			n.close()
			if err = store.Close(); err != nil {
				t.Fatal(err)
			}
			// Fresh process-equivalent store has NO SDK writer. It can only GET
			// exact receipt/trash identity and locally commit the pending Volume.
			readClient, err := sdk.NewReadOnly(v96Creds{})
			if err != nil {
				t.Fatal(err)
			}
			readonly, err := chunkfs.NewSberDiskAdapter(readClient, nil, root, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			roBudget, err := chunkfs.NewTransferBudget(readonly, state, root, 5_000_000, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			n, err = openNamespaceForReview(state, roBudget, 4096, 8192, 16384, 1<<20, true)
			if err != nil {
				t.Fatal(err)
			}
			if err = q.prepare(ctx, n, mnt); err != nil {
				t.Fatal(err)
			}
			roProof, err := chunkfs.NewNetworkStore(roBudget, n.networkBudget, 4096)
			if err != nil {
				t.Fatal(err)
			}
			err = executeCompletionGC(ctx, n, q, plan, sha, journal, roProof, check, false, true)
			if err != nil {
				t.Fatal("wrong writer-free recovery", err)
			}
			if posts.Load() != 1 {
				t.Fatal("writer-free recovery replayed POST")
			}
			latest, readErr := q.readGCTx(sha)
			wantRecoveryPhase, wantAttempt := "recovered", "confirmed"
			if !applied {
				wantRecoveryPhase, wantAttempt = "partial", "retained"
			}
			if readErr != nil || latest.Phase != wantRecoveryPhase || latest.Attempts[plan.Files[0].Sources[0].Key] != wantAttempt || !errors.Is(q.gcFence(ctx), chunkfs.ErrBusy) {
				t.Fatal("writer-free recovery did not preserve the exact durable source/fence", readErr, latest.Phase)
			}
			data := make([]byte, len(original))
			if _, err = n.volume(item.ID).ReadAt(ctx, data, 0); err != nil || !bytes.Equal(data, original) {
				t.Fatal("final-only recovered bytes differ", err)
			}
			n.close()
			if err = roBudget.Close(); err != nil {
				t.Fatal(err)
			}
			freshWriter, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
			if err != nil {
				t.Fatal(err)
			}
			adapter, err = chunkfs.NewSberDiskAdapter(client, freshWriter, root, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			store, err = chunkfs.NewTransferBudget(adapter, state, root, 5_000_000, 4096, 1<<20)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			n, err = openNamespaceForReview(state, store, 4096, 8192, 16384, 1<<20, true)
			if err != nil {
				t.Fatal(err)
			}
			defer n.close()
			if err = q.prepare(ctx, n, mnt); err != nil {
				t.Fatal(err)
			}
			proof, err = chunkfs.NewNetworkStore(store, n.networkBudget, 4096)
			if err != nil {
				t.Fatal(err)
			}
			err = executeCompletionGC(ctx, n, q, plan, sha, journal, proof, check, true, false)
			if applied {
				if err != nil || posts.Load() != int64(plan.SourceObjects) {
					t.Fatal("SDK untouched remainder failed", err, posts.Load())
				}
				wantProofs := int64(plan.SourceObjects - 1)
				if proofParents.Load() != wantProofs || proofTrash.Load() != wantProofs {
					t.Fatal("resumed exact removal repeated parent proof or skipped Trash", proofParents.Load(), proofTrash.Load())
				}
			} else if err != nil || posts.Load() != int64(plan.SourceObjects) {
				t.Fatal("SDK untouched-source continuation failed or retried the uncertain POST", err, posts.Load())
			}
			for _, file := range plan.Files {
				for _, obj := range file.Sources {
					if tx, e := q.readGCTx(sha); e != nil {
						t.Fatal(e)
					} else if tx.Attempts[obj.Key] != "" && !freshWriter.HasOwnedTrashReceipt(root+"/"+obj.Key, obj.Identity.ID, obj.Identity.Size) {
						t.Fatal("pre-delete ownership proof missing")
					}
				}
			}
		})
	}
}
