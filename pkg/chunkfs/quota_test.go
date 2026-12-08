package chunkfs

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestReadOnlyQuotaPreflightValidatesCloudResponse(t *testing.T) {
	var mu sync.Mutex
	body := `{"all":{"bytes":1000000000000},"used":{"bytes":12000000000}}`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/quote" ||
			r.Header.Get("Origin") != "https://files.sberdisk.ru" {
			http.Error(w, "invalid read-only request", 400)
			return
		}
		mu.Lock()
		value := body
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(value))
	}))
	defer srv.Close()
	orig := http.DefaultTransport
	tr := orig.(*http.Transport).Clone()
	tr.Proxy = nil
	addr := srv.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "apigw.sberdisk.ru:443" {
			return nil, ErrInvalid
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
	}
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}
	http.DefaultTransport = tr
	defer func() { http.DefaultTransport = orig }()
	client, err := sdk.New(noNetworkSource{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_quota12345678", 4096, DefaultLiveObjectMax)
	if err != nil {
		t.Fatal(err)
	}
	scenarios := []struct {
		raw       string
		valid     bool
		available int64
	}{
		{`{"all":{"bytes":1000000000000},"used":{"bytes":12000000000}}`, true, 988000000000},
		{`{"all":{"bytes":100},"used":{"bytes":0}}`, true, 100},
		{`{"all":{"bytes":100},"used":{"bytes":100}}`, true, 0},
		{`{"all":{"bytes":100}}`, false, 0},
		{`{"all":{"bytes":100},"used":{}}`, false, 0},
		{`{"all":{"bytes":100},"used":{"bytes":null}}`, false, 0},
		{`{"all":{"bytes":100},"used":{"bytes":101}}`, false, 0},
		{`{"all":{"bytes":0},"used":{"bytes":0}}`, false, 0},
		{`{"all":{"bytes":"100"},"used":{"bytes":20}}`, false, 0},
		{`{"used":{"bytes":2}}`, false, 0},
		{`{"all":{"bytes":999},"used":{"bytes":-1}}`, false, 0},
	}
	for i, tc := range scenarios {
		mu.Lock()
		body = tc.raw
		mu.Unlock()
		quota, err := store.ReadQuota(context.Background())
		if tc.valid && (err != nil || quota.AvailableBytes != tc.available) {
			t.Fatalf("case %d: valid quota rejected: %+v %v", i, quota, err)
		}
		if !tc.valid && err == nil {
			t.Fatalf("case %d: malformed quota accepted: %+v", i, quota)
		}
	}
	if !strings.HasPrefix(store.SandboxRoot(), "/_go_sberdisk_rwtest_") {
		t.Fatal("lost root binding")
	}
}
