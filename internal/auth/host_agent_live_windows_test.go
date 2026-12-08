//go:build windows

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// Bounded native Windows fixture for a separate Linux consumer. Uses the
// production agent, localhost bind and current protected service token.
// SSO stays on Windows; the optional background case uses the dedicated
// browser locally. Test PKI stays in the private store.
func TestV118WindowsPrivateAgent(t *testing.T) {
	if os.Getenv("SBERDISK_V118_WINDOWS_AGENT") != "1" {
		t.Skip("explicit native private-agent opt-in required")
	}
	runWindowsPrivateAgent(t, 118, false)
}

func TestV119WindowsAutomaticRenewAgent(t *testing.T) {
	if os.Getenv("SBERDISK_V119_WINDOWS_AGENT") != "1" {
		t.Skip("explicit background SSO agent opt-in required")
	}
	runWindowsPrivateAgent(t, 119, true)
}

func TestV120WindowsServerRejectedCandidateAgent(t *testing.T) {
	if os.Getenv("SBERDISK_V120_WINDOWS_AGENT") != "1" {
		t.Skip("explicit server-rejected test-candidate opt-in required")
	}
	runWindowsPrivateAgent(t, 120, true)
}

func runWindowsPrivateAgent(t *testing.T, version int, automatic bool) {
	private := filepath.Join(os.Getenv("LOCALAPPDATA"), "go-sberdisk")
	dir := os.Getenv(fmt.Sprintf("SBERDISK_V%d_AGENT_DIR", version))
	if !filepath.IsAbs(dir) || filepath.Dir(dir) != private || !regexp.MustCompile(fmt.Sprintf(`^agent-v%d-[a-f0-9]{16}$`, version)).MatchString(filepath.Base(dir)) {
		t.Fatal("unique private agent fixture directory required")
	}
	if os.Mkdir(dir, 0700) != nil {
		t.Fatal("one-use private agent fixture exists or unavailable; no reset")
	}
	token := filepath.Join(private, "secrets", "token.json")
	if _, err := (FileSource{Path: token}).Credentials(context.Background()); err != nil {
		t.Fatal("current private token unavailable")
	}
	var renewals atomic.Int64
	var unauthorized atomic.Int64
	var loopDone chan error
	loopCtx, stopLoop := context.WithCancel(context.Background())
	defer func() {
		stopLoop()
		if loopDone != nil {
			<-loopDone
		}
	}()
	if automatic {
		current, err := (FileSource{Path: token}).Credentials(context.Background())
		if err != nil {
			t.Fatal("current token unavailable")
		}
		token = filepath.Join(dir, "agent-token.json")
		if Save(token, current) != nil {
			t.Fatal("private candidate source unavailable")
		}
		browser := BrowserRenewer{BrowserPath: os.Getenv("SBERDISK_BROWSER_TEST_PATH"), ProfileDir: filepath.Join(private, "dedicated-chrome-profile"), Headless: true}
		manager := NewManager(token, RenewFunc(func(ctx context.Context) (sberdisk.Credentials, error) { renewals.Add(1); return browser.Renew(ctx) }))
		step := RenewalStep(manager)
		if version >= 120 {
			step = verifiedRenewalStep(manager, func(ctx context.Context, c sberdisk.Credentials) error {
				err := verifyServiceToken(ctx, c)
				if sberdisk.IsStatus(err, http.StatusUnauthorized) {
					unauthorized.Add(1)
					t.Log("V120_REAL_PROVIDER_PROFILE_401_DESPITE_FUTURE_EXPIRY")
				}
				return err
			})
		}
		loopDone = make(chan error, 1)
		go func() {
			last := ""
			loopDone <- RunPeriodic(loopCtx, PollPolicy{Interval: 2 * time.Second, AttemptTimeout: 45 * time.Second, MaxBackoff: time.Minute}, step, func(e PollEvent) {
				if last != e.State {
					last = e.State
					t.Logf("V119_AGENT_BACKGROUND_STATE %s", e.State)
				}
			})
		}()
	}
	ca, serverCert, serverKey, clientCert, clientKey := remoteTestCertificates(t, dir)
	agent, err := NewAgentServer("127.0.0.1:0", ca, serverCert, serverKey, token)
	if err != nil {
		t.Fatal("production agent setup failed")
	}
	var fetches atomic.Int64
	completed := make(chan struct{})
	var completeOnce sync.Once
	handler := agent.Handler
	agent.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Test-only authenticated completion, not a production agent API.
		if automatic && r.URL.Path == "/v1/fixture/complete" && r.Method == http.MethodPost && r.TLS != nil && len(r.TLS.VerifiedChains) > 0 {
			w.WriteHeader(http.StatusNoContent)
			completeOnce.Do(func() { close(completed) })
			return
		}
		fetches.Add(1)
		handler.ServeHTTP(w, r)
	})
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal("private localhost listener unavailable")
	}
	done := make(chan error, 1)
	terminal := false
	go func() { done <- agent.ServeTLS(listener, "", "") }()
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		_ = agent.Shutdown(shutdown)
		stop()
		_ = agent.Close()
		if terminal {
			return
		}
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("same native agent has not terminated")
		}
	}()
	write := func(name string, value any) {
		f, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal("exclusive private agent receipt unavailable")
		}
		e = json.NewEncoder(f).Encode(value)
		if e != nil || f.Sync() != nil || f.Close() != nil {
			t.Fatal("agent receipt durability failed")
		}
	}
	write("ready.json", map[string]any{"port": listener.Addr().(*net.TCPAddr).Port, "server_name": "agent.test", "ca_file": ca, "client_cert": clientCert, "client_key": clientKey, "bind": "127.0.0.1"})
	t.Log("V118_WINDOWS_LOCALHOST_MTLS_AGENT_READY")
	deadline := time.NewTimer(20 * time.Minute)
	defer deadline.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	complete := false
	for !complete {
		if automatic {
			if _, err := os.Stat(filepath.Join(dir, "renew-request")); err == nil {
				if _, err := os.Stat(filepath.Join(dir, "source-missing.json")); os.IsNotExist(err) {
					// Move ONLY this run's newly created private candidate,
					// never the working token. No recursive move or deletion.
					if os.Rename(token, filepath.Join(dir, "pre-renew-token.json")) != nil {
						t.Fatal("controlled candidate-loss injection failed")
					}
					if version >= 120 {
						// Synthetic local fixture, not an issued or revoked JWT.
						// Its claims defer expiry; the real provider must reject it.
						if Save(token, sberdisk.Credentials{Authorization: makeJWT(time.Now().Add(30 * 24 * time.Hour))}) != nil {
							t.Fatal("own future-expiry rejection fixture unavailable")
						}
					}
					write("source-missing.json", map[string]bool{"own_candidate_moved": true, "working_token_untouched": true})
				}
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
			break
		}
		select {
		case <-completed:
			complete = true
		case <-done:
			terminal = true
			t.Fatal("native agent terminated unexpectedly")
		case <-deadline.C:
			t.Fatal("same native agent reached bounded deadline; no replacement")
		case <-tick.C:
		}
	}
	if version >= 120 && (unauthorized.Load() != 1 || renewals.Load() != 1) {
		t.Fatal("server-rejected candidate did not cause exactly one real 401 and one bounded browser renewal")
	}
	write("result.json", map[string]any{"authenticated_requests": fetches.Load(), "bind_loopback": true, "service_jwt_only": true, "background_renewals": renewals.Load(), "provider_unauthorized": unauthorized.Load(), "automatic": automatic})
	t.Logf("V118_WINDOWS_AGENT_COMPLETED authenticated_requests=%d", fetches.Load())
}
