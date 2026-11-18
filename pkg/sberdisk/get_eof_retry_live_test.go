//go:build linux

package sberdisk

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Synthetic pre-response cut before the first /files request is sent. All
// delegated requests use the unmodified verified-TLS transport and pinned API;
// mutations, redirects to other hosts and unbounded metadata scans are refused.
type metadataEOFLiveTransport struct {
	next      http.RoundTripper
	cut       atomic.Bool
	delegated atomic.Int64
	verified  atomic.Bool
}

func (tr *metadataEOFLiveTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "apigw.sberdisk.ru" {
		return nil, errors.New("GET-only pinned metadata canary refused request")
	}
	if r.URL.Path == "/files" && tr.cut.CompareAndSwap(false, true) {
		return nil, io.ErrUnexpectedEOF
	}
	if tr.delegated.Add(1) > 32 {
		return nil, errors.New("metadata canary request ceiling reached")
	}
	res, e := tr.next.RoundTrip(r)
	if e == nil && res.TLS != nil && len(res.TLS.VerifiedChains) > 0 {
		tr.verified.Store(true)
	}
	return res, e
}

func TestMetadataGETRealEOFRecoveryReadonly(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_GET_EOF_CANARY") != "1" {
		t.Skip("explicit bounded synthetic-EOF/real-provider GET canary")
	}
	root := os.Getenv("SBERDISK_GET_EOF_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("exact retained disposable root required")
	}
	c, e := New(v115TokenSource{file: "/run/sberdisk/token.json"})
	if e != nil {
		t.Fatal(e)
	}
	tr := &metadataEOFLiveTransport{next: c.httpClient.Transport}
	c.httpClient.Transport = tr
	c.uploadHTTPClient.Transport = tr
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	entry, e := c.Find(ctx, root)
	if e != nil || entry.ID <= 0 || !entry.IsFolder || entry.Name != strings.TrimPrefix(root, "/") {
		t.Fatal("synthetic EOF recovery did not verify exact real root", e)
	}
	if e = c.ProfileReachable(ctx); e != nil {
		t.Fatal("normal-TLS server authority GET", e)
	}
	if !tr.cut.Load() || tr.delegated.Load() < 1 || !tr.verified.Load() {
		t.Fatal("synthetic cut/real verified-TLS GET proof missing")
	}
	t.Logf("SDK_REAL_GET_EOF_RECOVERY_READONLY_PASS synthetic_pre_request_cut=1 delegated_gets=%d mutation_requests=0 tls_verified=true", tr.delegated.Load())
}
