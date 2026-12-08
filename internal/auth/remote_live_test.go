//go:build linux

package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// One actual rejected GET, one bounded automatic refresh over local mTLS,
// then an authorized GET and a real fixture Range read using the SAME SDK.
// No SSO state crosses to Linux and no provider mutation is performed.
func TestV117RealProvider401MTLSHandoffAndRange(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_AUTH_TEST") != "1" {
		t.Skip("explicit real-provider read-only auth opt-in required")
	}
	const sourceFile = "/run/sberdisk/source-token.json"
	const consumerFile = "/run/sberdisk/consumer-token.json"
	const base = "/data/v117-auth"
	root := os.Getenv("SBERDISK_AUTH_READ_SCOPE")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v116_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact own v116 read-only fixture required")
	}
	if os.Mkdir(base, 0700) != nil {
		t.Fatal("one-use auth run exists or unavailable; inspect, no reset")
	}
	if _, err := os.Lstat(consumerFile); !os.IsNotExist(err) {
		t.Fatal("consumer token state already exists; no reset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	actual, err := (FileSource{Path: sourceFile}).Credentials(ctx)
	if err != nil || actual.Authorization == "" || actual.APISession != "" {
		t.Fatal("private service-JWT-only source required")
	}
	fixtureJWT := "v117-deliberately-invalid-local-fixture"
	if actual.Authorization == fixtureJWT {
		t.Fatal("actual source was a fixture")
	}
	// First establish the real provider's status; do not substitute a local
	// HTTP mock for its unauthorized response.
	rejected, _ := sberdisk.New(fixedCredentials{value: sberdisk.Credentials{Authorization: fixtureJWT}})
	if err := rejected.ProfileReachable(ctx); !sberdisk.IsStatus(err, http.StatusUnauthorized) {
		t.Fatal("real provider 401 not established")
	}
	if Save(consumerFile, sberdisk.Credentials{Authorization: fixtureJWT}) != nil {
		t.Fatal("isolated consumer fixture unavailable")
	}
	pki := t.TempDir() // /tmp is tmpfs; certificate private keys never enter /data.
	ca, serverCert, serverKey, clientCert, clientKey := remoteTestCertificates(t, pki)
	agent, err := NewAgentServer("127.0.0.1:0", ca, serverCert, serverKey, sourceFile)
	if err != nil {
		t.Fatal("local mTLS agent setup failed")
	}
	var fetches atomic.Int64
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fetches.Add(1); agent.Handler.ServeHTTP(w, r) }))
	server.TLS = agent.TLSConfig
	server.StartTLS()
	defer server.Close()
	remote := RemoteSource{Endpoint: server.URL, CAFile: ca, CertFile: clientCert, KeyFile: clientKey, ServerName: "agent.test"}
	var refreshes atomic.Int64
	m := NewManager(consumerFile, RenewFunc(func(ctx context.Context) (sberdisk.Credentials, error) { refreshes.Add(1); return remote.Renew(ctx) }))
	client, err := sberdisk.New(m)
	if err != nil || client.ProfileReachable(ctx) != nil {
		t.Fatal("actual 401-to-mTLS-to-authorized recovery failed")
	}
	loaded, err := m.Store.Credentials(ctx)
	if err != nil || loaded.Authorization != actual.Authorization || loaded.APISession != "" {
		t.Fatal("excess/incorrect credentials in consumer handoff")
	}
	paths, err := filepath.Glob("/fixture/v116-transmission/state/volumes/*/manifest.json")
	if err != nil || len(paths) != 1 {
		t.Fatal("one retained fixture manifest required")
	}
	p, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal("fixture manifest unavailable")
	}
	var manifest struct {
		Size  int64
		Final struct {
			Key      string
			Verified bool
		}
	}
	if json.Unmarshal(p, &manifest) != nil || manifest.Size != 8<<20 || !manifest.Final.Verified || !regexp.MustCompile(`^final/[a-f0-9]{32}/payload\.bin$`).MatchString(manifest.Final.Key) {
		t.Fatal("verified own ordinary final required")
	}
	entry, err := client.Find(ctx, root+"/"+manifest.Final.Key)
	if err != nil || entry.IsFolder || entry.Bytes != manifest.Size {
		t.Fatal("authorized real-file metadata failed")
	}
	const tail = 99
	offset := manifest.Size - tail
	var response sberdisk.DownloadResponse
	if entry.DownloadURL != "" {
		response, err = client.DownloadURL(ctx, entry.DownloadURL, offset)
	} else {
		response, err = client.Download(ctx, entry.ID, offset)
	}
	if err != nil {
		t.Fatal("authorized real Range request failed")
	}
	got, readErr := io.ReadAll(io.LimitReader(response.Body, tail+1))
	closeErr := response.Body.Close()
	f, err := os.Open("/fixture/v116-transmission/seed/LiveV116/payload.bin")
	if err != nil {
		t.Fatal("independent fixture unavailable")
	}
	want := make([]byte, tail)
	_, localErr := f.ReadAt(want, offset)
	f.Close()
	if readErr != nil || closeErr != nil || localErr != nil || !response.Partial || !bytes.Equal(got, want) {
		t.Fatal("actual 206 tail Range did not match independent source")
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if m.RefreshIfUnchanged(ctx, fixtureJWT) != nil {
				t.Error("late old-token 401 ignored current credential")
			}
		}()
	}
	wg.Wait()
	if refreshes.Load() != 1 || fetches.Load() != 1 {
		t.Fatal("handoff/late 401 repeated a credential pull")
	}
	if state, err := m.Status(); state != "ready" || err != nil {
		t.Fatal("handoff did not restore manager status")
	}
	receipt, err := os.OpenFile(filepath.Join(base, "result.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("exclusive local result unavailable")
	}
	err = json.NewEncoder(receipt).Encode(map[string]any{"real_401": true, "authorized_after_refresh": true, "range_bytes": tail, "range_206": true, "refreshes": refreshes.Load(), "agent_fetches": fetches.Load(), "service_jwt_only": true, "provider_writes": 0})
	if err != nil || receipt.Sync() != nil || receipt.Close() != nil {
		t.Fatal("result durability failed")
	}
	t.Log("V117_REAL_PROVIDER_401_MTLS_SINGLE_REFRESH_206_RANGE_PASS bytes=99 refreshes=1 agent_fetches=1 provider_writes=0")
}
