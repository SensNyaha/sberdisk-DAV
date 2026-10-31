//go:build sberdisk_offline_lab

package sberdisk

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// OfflineLabWriter exists ONLY in explicit -tags sberdisk_offline_lab
// builds and accepts ONLY a literal 127.0.0.1:<port> HTTP mock.
// No production binary contains this constructor.
func NewOfflineLabWriter(root, dir, endpoint string) (*SandboxWriter, error) {
	if os.Getenv("SBERDISK_V17_OFFLINE_LAB") != "1" {
		return nil, errors.New("v17 isolated lab gate is required")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" ||
		u.Port() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" ||
		u.Fragment != "" || strings.Contains(endpoint, "@") {
		return nil, errors.New("v17 accepts only literal loopback HTTP endpoint")
	}
	if err := validateSandboxRoot(root); err != nil {
		return nil, err
	}
	journal, err := openSandboxUploadJournal(root, dir)
	if err != nil {
		return nil, err
	}
	client, err := New(offlineLabCredentials{})
	if err != nil {
		return nil, err
	}
	client.endpoint = endpoint
	client.uploadEndpoint = endpoint
	client.httpClient = &http.Client{Timeout: 5e9, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	client.uploadHTTPClient = &http.Client{Timeout: 5e9, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &SandboxWriter{c: client, root: root, offlineTest: true, journal: journal}, nil
}

type offlineLabCredentials struct{}

func (offlineLabCredentials) Credentials(context.Context) (Credentials, error) {
	return Credentials{Authorization: "offline-nonsecret-test-cookie"}, nil
}
