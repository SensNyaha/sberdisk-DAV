//go:build linux

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type cleanupBeforeProofFailure struct {
	*chunkfs.NetworkStore
	queue string
}

func (s cleanupBeforeProofFailure) InspectObject(ctx context.Context, key string) (chunkfs.ObjectIdentity, error) {
	files, err := filepath.Glob(filepath.Join(s.queue, "gc-tx-*.json"))
	if err != nil {
		return chunkfs.ObjectIdentity{}, err
	}
	if len(files) > 0 {
		return chunkfs.ObjectIdentity{}, errors.New("test-only pre-dispatch proof failure")
	}
	return s.NetworkStore.InspectObject(ctx, key)
}

// Drive the real worker to a retained transaction, then perform the real
// separate writer-free GET recovery. It never fabricates a successful delete.
func recoveredCleanupFixture(t *testing.T, applied bool) (*purgeFixture, completionCleanupConfig, completionGCTx) {
	t.Helper()
	first := true
	f := newPurgeFixtureOptions(t, purgeFixtureOptions{retainSources: true, interceptDelete: func(w http.ResponseWriter, r *http.Request, c *v96Cloud) bool {
		if !applied || !first {
			return false
		}
		first = false
		c.ServeHTTP(httptest.NewRecorder(), r)
		w.WriteHeader(503)
		return true
	}})
	cfg := consumerConfig(t, f, false)
	var proof chunkfs.Store = f.proof
	if !applied {
		proof = cleanupBeforeProofFailure{f.proof, f.q.dir}
	}
	w := completionCleanupWorker{cfg: cfg, proof: proof, done: map[string]bool{}}
	if err := w.ready(context.Background(), f.n, f.q); err == nil {
		t.Fatal("expected retained worker failure")
	}
	f.reopen(t, false, true)
	var tx completionGCTx
	if err := f.q.locked(context.Background(), func() error {
		txs, e := f.q.gcReceiptsLocked()
		if e != nil || len(txs) != 1 {
			return errNSInvalid
		}
		tx = txs[0]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context) error { return checkGCReviewJournal(ctx, f.root, f.journal) }
	if err := executeCompletionGC(context.Background(), f.n, f.q, tx.Plan, tx.PlanSHA256, f.journal, f.proof, check, false, true); err != nil {
		t.Fatal("separate GET-only recovery", err)
	}
	tx, err := f.q.readGCTx(tx.PlanSHA256)
	if err != nil || !cleanupTxRecovered(tx) {
		t.Fatal("GET-only recovered transaction missing", err)
	}
	if applied && len(tx.Attempts) != 1 || !applied && len(tx.Attempts) != 0 {
		t.Fatal("unexpected recovered attempt set")
	}
	f.reopen(t, true, true)
	cfg.ResumeRecovered = true
	return f, cfg, tx
}

func TestCompletionCleanupRecoveredStartupOnlyUntouchedSDK(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "zero-attempt", true: "confirmed-applied"}[applied], func(t *testing.T) {
			f, cfg, tx := recoveredCleanupFixture(t, applied)
			before := f.cloud.deletes
			w := completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if err := w.resumeStartup(context.Background(), f.n, f.q); err != nil {
				t.Fatal("startup recovered resume", err)
			}
			if w.completed.Load() != 1 || f.cloud.deletes != before+tx.Plan.SourceObjects-len(tx.Attempts) || f.q.gcFence(context.Background()) != nil {
				t.Fatal("confirmed source replayed or startup fence not completed")
			}
			if err := w.ready(context.Background(), f.n, f.q); err != nil {
				t.Fatal("other untouched job", err)
			}
			if f.cloud.deletes != 5 || f.cloud.purges != 0 {
				t.Fatal("wrong total exact source count")
			}
			f.verifyFinals(t)
		})
	}
}

func TestCompletionCleanupRecoveredStartupRefusesUnsafeLocalSet(t *testing.T) {
	for _, mode := range []string{"flag-off", "unrecovered", "intent", "missing-admission", "wrong-policy", "foreign-fence", "second-transaction", "purge-fence", "foreign-sdk-pending"} {
		t.Run(mode, func(t *testing.T) {
			f, cfg, tx := recoveredCleanupFixture(t, false)
			ctx := context.Background()
			switch mode {
			case "flag-off":
				cfg.ResumeRecovered = false
			case "unrecovered":
				tx.Phase = "prepared"
				if f.q.saveGCTx(ctx, &tx) != nil {
					t.Fatal("fixture")
				}
			case "intent":
				tx.Attempts[tx.Plan.Files[0].Sources[0].Key] = "intent"
				if f.q.saveGCTx(ctx, &tx) != nil {
					t.Fatal("fixture")
				}
			case "missing-admission":
				if os.Remove(filepath.Join(f.q.dir, cleanupIntentName(tx.Plan.InfoHash))) != nil {
					t.Fatal("fixture")
				}
			case "wrong-policy":
				cfg.SHA256 = strings.Repeat("f", 64)
			case "foreign-fence":
				if f.q.save("gc-active.json", completionGCFence{1, strings.Repeat("f", 64)}, false) != nil {
					t.Fatal("fixture")
				}
			case "purge-fence":
				if f.q.save("purge-active.json", completionGCFence{1, strings.Repeat("f", 64)}, true) != nil {
					t.Fatal("fixture")
				}
			case "second-transaction":
				p := cfg.Policy.Plans[1]
				sha, _ := gcPlanSHA(p)
				other := completionGCTx{Version: 1, Plan: p, PlanSHA256: sha, ExecutionQueueSHA256: tx.ExecutionQueueSHA256, Phase: "recovered", Attempts: map[string]string{}}
				if f.q.saveGCTx(ctx, &other) != nil {
					t.Fatal("fixture")
				}
			case "foreign-sdk-pending":
				body := []byte(`{"version":2,"pathDigest":"` + strings.Repeat("f", 64) + `","expectedSize":4096}`)
				if os.WriteFile(filepath.Join(f.journal, strings.Repeat("f", 64)+".pending"), body, 0600) != nil {
					t.Fatal("fixture")
				}
			}
			w := completionCleanupWorker{cfg: cfg, proof: f.proof, done: map[string]bool{}}
			if err := w.resumeStartup(ctx, f.n, f.q); err == nil || f.cloud.deletes != 0 {
				t.Fatal("unsafe resumed set reached deletion", err)
			}
			f.verifyFinals(t)
		})
	}
}

func TestCompletionCleanupRecoveredCLIWithoutPolicyRefusesBeforeSDK(t *testing.T) {
	cli := currentCompletionCLI(t, false)
	out, err := exec.Command(cli, "-completion-cleanup-resume-recovered").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "owner cleanup requires live RW multi mount") {
		t.Fatal("resume flag reached SDK without policy/consent", err)
	}
}
