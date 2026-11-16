package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestV119PollingCLIRejectsUnboundedOrAggressivePolicies(t *testing.T) {
	for _, p := range [][2]time.Duration{{time.Second, time.Second}, {25 * time.Hour, time.Second}, {time.Minute, 0}, {time.Minute, 6 * time.Minute}} {
		if _, err := pollingPolicy(p[0], p[1]); err == nil {
			t.Fatal("unsafe poll policy accepted")
		}
	}
	if _, err := pollingPolicy(5*time.Minute, 45*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestV119RemoteWatcherRejectsPublicEndpointBeforeWork(t *testing.T) {
	err := runRemoteWatch([]string{"--endpoint", "https://8.8.8.8:9443", "--server-name", "agent.test", "--ca", "missing", "--cert", "missing", "--key", "missing", "--token-file", filepath.Join(t.TempDir(), "token.json")})
	if err == nil {
		t.Fatal("public endpoint entered watch loop")
	}
}

func TestV119AgentBrowserFlagsMustBePairedBeforeListening(t *testing.T) {
	err := runAgentServe([]string{"--listen", "127.0.0.1:0", "--ca", "missing", "--cert", "missing", "--key", "missing", "--token-file", filepath.Join(t.TempDir(), "token.json"), "--browser-path", filepath.Join(t.TempDir(), "browser")})
	if err == nil {
		t.Fatal("partial browser config entered agent serve")
	}
}

func TestV119AgentRejectsRenewalOptionsWithoutBrowser(t *testing.T) {
	for _, option := range []string{"--renew-check-interval", "--renew-timeout"} {
		err := runAgentServe([]string{"--listen", "127.0.0.1:0", "--ca", "missing", "--cert", "missing", "--key", "missing", "--token-file", filepath.Join(t.TempDir(), "token.json"), option, "1m"})
		if err == nil || err.Error() != "renewal options require browser-path and dedicated profile-dir" {
			t.Fatalf("%s must reject configuration before opening certificates/listener: %v", option, err)
		}
	}
}
