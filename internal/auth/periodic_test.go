package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestV119PeriodicBackoffResetsWithoutLeakingError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var events []PollEvent
	calls := 0
	err := RunPeriodic(ctx, PollPolicy{Interval: time.Millisecond, AttemptTimeout: time.Second, MaxBackoff: 4 * time.Millisecond}, func(context.Context) (string, error) {
		calls++
		if calls <= 4 {
			return "private-token-value", errors.New("private-token-value")
		}
		return "updated", nil
	}, func(e PollEvent) {
		events = append(events, e)
		if len(events) == 6 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || len(events) != 6 {
		t.Fatal("periodic worker did not stop")
	}
	for i, want := range []time.Duration{time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond, 4 * time.Millisecond, time.Millisecond, time.Millisecond} {
		if events[i].NextIn != want {
			t.Fatal("backoff did not saturate/reset")
		}
		if i < 4 && events[i].State != "retry" {
			t.Fatal("untrusted state/error escaped into event")
		}
	}
}

func TestV119PeriodicDeadlineNoOverlapAndCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var active, peak atomic.Int32
	calls := 0
	err := RunPeriodic(ctx, PollPolicy{Interval: time.Millisecond, AttemptTimeout: 5 * time.Millisecond, MaxBackoff: time.Second}, func(ctx context.Context) (string, error) {
		n := active.Add(1)
		if n > peak.Load() {
			peak.Store(n)
		}
		defer active.Add(-1)
		<-ctx.Done()
		return "", ctx.Err()
	}, func(PollEvent) {
		calls++
		if calls == 3 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || peak.Load() != 1 || active.Load() != 0 {
		t.Fatal("deadline/cancel left an overlapping attempt")
	}
}

func TestV119RenewalFailurePreservesUsableStoreAndSignalsAction(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := makeJWT(time.Now().Add(time.Hour))
	if Save(file, sberdisk.Credentials{Authorization: old}) != nil {
		t.Fatal("fixture save failed")
	}
	m := NewManager(file, RenewFunc(func(context.Context) (sberdisk.Credentials, error) { return sberdisk.Credentials{}, ErrActionRequired }))
	if _, err := RenewalStep(m)(context.Background()); !errors.Is(err, ErrActionRequired) {
		t.Fatal("cached fallback hid failed browser renewal")
	}
	got, _ := m.Store.Credentials(context.Background())
	if got.Authorization != old {
		t.Fatal("failed renewal destroyed fallback")
	}
}

func TestV119RemoteSyncUnchangedAndFailurePreserveFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	creds := sberdisk.Credentials{Authorization: "offline-source-fixture"}
	if Save(file, creds) != nil {
		t.Fatal("fixture save failed")
	}
	before, _ := os.Stat(file)
	source := RenewFunc(func(context.Context) (sberdisk.Credentials, error) { return creds, nil })
	var checks int
	changed, err := syncRemoteToken(context.Background(), source, file, func(_ context.Context, candidate sberdisk.Credentials) error {
		checks++
		if candidate != creds {
			t.Fatal("wrong provider verification candidate")
		}
		return nil
	})
	after, _ := os.Stat(file)
	if err != nil || changed || checks != 1 || !os.SameFile(before, after) {
		t.Fatal("unchanged token was unverified or needlessly rewritten")
	}
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusServiceUnavailable} {
		changed, err = syncRemoteToken(context.Background(), source, file, func(context.Context, sberdisk.Credentials) error {
			return &sberdisk.APIError{StatusCode: status}
		})
		after, _ = os.Stat(file)
		if changed || err == nil || !os.SameFile(before, after) {
			t.Fatal("provider failure reported ready or rewrote current credential")
		}
		if status == http.StatusUnauthorized {
			if !errors.Is(err, ErrActionRequired) {
				t.Fatal("401 failed to request action")
			}
		} else if !sberdisk.IsStatus(err, status) || errors.Is(err, ErrActionRequired) {
			t.Fatal("temporary/provider error reported as an authentication failure")
		}
	}
	_, err = SyncRemoteToken(context.Background(), RenewFunc(func(context.Context) (sberdisk.Credentials, error) { return sberdisk.Credentials{}, ErrActionRequired }), file)
	if err == nil {
		t.Fatal("source failure hidden")
	}
	got, _ := (FileSource{Path: file}).Credentials(context.Background())
	if got != creds {
		t.Fatal("source failure replaced current credentials")
	}
}

func TestV119ChangedRemoteMustPassVerificationBeforeReplacement(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := sberdisk.Credentials{Authorization: "old-fixture"}
	next := sberdisk.Credentials{Authorization: "new-fixture"}
	if Save(file, old) != nil {
		t.Fatal("fixture save failed")
	}
	source := RenewFunc(func(context.Context) (sberdisk.Credentials, error) { return next, nil })
	changed, err := syncRemoteToken(context.Background(), source, file, func(context.Context, sberdisk.Credentials) error {
		return &sberdisk.APIError{StatusCode: http.StatusUnauthorized}
	})
	got, _ := (FileSource{Path: file}).Credentials(context.Background())
	if changed || !errors.Is(err, ErrActionRequired) || got != old {
		t.Fatal("unverified candidate replaced current token")
	}
	changed, err = syncRemoteToken(context.Background(), source, file, func(context.Context, sberdisk.Credentials) error { return nil })
	got, _ = (FileSource{Path: file}).Credentials(context.Background())
	if !changed || err != nil || got != next {
		t.Fatal("verified candidate did not replace current token")
	}
}

func TestRemoteTokenSyncPreservesUncertainDurabilityClassification(t *testing.T) {
	for _, cancelDuringSync := range []bool{false, true} {
		name := "directory sync failure"
		if cancelDuringSync {
			name = "cancellation during directory sync failure"
		}
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "token.json")
			old := sberdisk.Credentials{Authorization: "old-fixture"}
			next := sberdisk.Credentials{Authorization: "new-fixture"}
			if err := Save(file, old); err != nil {
				t.Fatal("save original credential", err)
			}
			store := FileSource{Path: file}
			source := RenewFunc(func(context.Context) (sberdisk.Credentials, error) { return next, nil })
			syncFailure := errors.New("private directory failure detail")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			save := func(saveCtx context.Context, _ tokenRevision, candidate sberdisk.Credentials) (sberdisk.Credentials, bool, error) {
				err := saveFileWithDirectorySync(saveCtx, file, candidate, func(string) error {
					if cancelDuringSync {
						cancel()
					}
					return syncFailure
				})
				return candidate, false, err
			}
			changed, err := syncRemoteTokenWithSaver(ctx, source, store,
				func(context.Context, sberdisk.Credentials) error { return nil }, save)
			if changed || !errors.Is(err, ErrCredentialDurabilityUncertain) {
				t.Fatalf("remote import lost or exposed uncertain durability state: changed=%t err=%v", changed, err)
			}
			got, readErr := store.Credentials(t.Context())
			if readErr != nil || got != next {
				t.Fatalf("visible replacement could not be recovered: %+v, %v", got, readErr)
			}
		})
	}
}

func TestV119AgentFileServingDoesNotWaitForBackgroundBrowser(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "token.json")
	old := sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(time.Hour))}
	if Save(file, old) != nil {
		t.Fatal("fixture save failed")
	}
	started := make(chan struct{})
	m := NewManager(file, RenewFunc(func(ctx context.Context) (sberdisk.Credentials, error) {
		close(started)
		<-ctx.Done()
		return sberdisk.Credentials{}, ctx.Err()
	}))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- RunPeriodic(ctx, PollPolicy{Interval: time.Second, AttemptTimeout: 10 * time.Second, MaxBackoff: time.Minute}, RenewalStep(m), nil)
	}()
	defer func() { cancel(); <-done }()
	<-started
	ca, cert, key, cc, ck := remoteTestCertificates(t, dir)
	agent, err := NewAgentServer("127.0.0.1:0", ca, cert, key, file)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(agent.Handler)
	srv.TLS = agent.TLSConfig
	srv.StartTLS()
	defer srv.Close()
	requestCtx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	got, err := (RemoteSource{Endpoint: srv.URL, ServerName: "agent.test", CAFile: ca, CertFile: cc, KeyFile: ck}).Renew(requestCtx)
	if err != nil || got.Authorization != old.Authorization {
		t.Fatal("mTLS agent blocked on background renewal or lost valid fallback")
	}
}

func TestRemoteSyncKeepsCredentialsPublishedDuringVerification(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	imported := sberdisk.Credentials{Authorization: "locally-imported"}
	source := RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
		return sberdisk.Credentials{Authorization: "remote-candidate"}, nil
	})
	changed, err := syncRemoteToken(t.Context(), source, file, func(context.Context, sberdisk.Credentials) error {
		return Save(file, imported)
	})
	if changed || err == nil || errors.Is(err, ErrActionRequired) {
		t.Fatal("remote sync should retry verification after another writer publishes")
	}
	if got, err := (FileSource{Path: file}).Credentials(t.Context()); err != nil || got != imported {
		t.Fatal("remote sync overwrote credentials already published", err)
	}
}

func TestRemoteTokenSyncStopsAfterCancellationFromNonCooperativeStage(t *testing.T) {
	for _, cancelAt := range []string{"renew", "verify"} {
		t.Run(cancelAt, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "token.json")
			old := sberdisk.Credentials{Authorization: "old-fixture"}
			next := sberdisk.Credentials{Authorization: "new-fixture"}
			if err := Save(file, old); err != nil {
				t.Fatal("save original credential", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var verifies, saves atomic.Int32
			source := RenewFunc(func(context.Context) (sberdisk.Credentials, error) {
				if cancelAt == "renew" {
					cancel()
				}
				return next, nil
			})
			store := FileSource{Path: file}
			changed, err := syncRemoteTokenWithSaver(ctx, source, store,
				func(context.Context, sberdisk.Credentials) error {
					verifies.Add(1)
					if cancelAt == "verify" {
						cancel()
					}
					return nil
				}, func(ctx context.Context, expected tokenRevision, candidate sberdisk.Credentials) (sberdisk.Credentials, bool, error) {
					saves.Add(1)
					return store.saveIfCurrent(ctx, expected, candidate)
				})
			if changed || !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled remote sync returned changed=%t err=%v", changed, err)
			}
			wantVerifies := int32(1)
			if cancelAt == "renew" {
				wantVerifies = 0
			}
			if verifies.Load() != wantVerifies || saves.Load() != 0 {
				t.Fatalf("canceled sync continued: verifies=%d saves=%d", verifies.Load(), saves.Load())
			}
			got, readErr := store.Credentials(context.Background())
			if readErr != nil || got != old {
				t.Fatalf("canceled sync changed credentials: got=%+v err=%v", got, readErr)
			}
		})
	}
}
