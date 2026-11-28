//go:build linux

package sberdisk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type findFirstMetadataTransport struct {
	next     http.RoundTripper
	parent   string
	requests atomic.Int64
	verified atomic.Int64
}

func (tr *findFirstMetadataTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "apigw.sberdisk.ru" || r.URL.Path != "/files" || r.URL.Query().Get("parent") != tr.parent || tr.requests.Add(1) > 64 {
		return nil, errors.New("bounded exact-parent GET-only metadata guard")
	}
	res, err := tr.next.RoundTrip(r)
	if err == nil && res.TLS != nil && len(res.TLS.VerifiedChains) > 0 {
		tr.verified.Add(1)
	}
	return res, err
}

// This observer neither constructs a writer nor downloads file content. It
// compares two fresh metadata observations against a pinned owned receipt.
func TestFindFirstRealOwnedSourceMetadataReadonly(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_FIND_FIRST") != "1" {
		t.Skip("explicit retained-source metadata-only canary")
	}
	const base = "/var/lib/sberdav-v1-stock512-retained-b1f19e6e099041e0"
	const root = "/_go_sberdisk_rwtest_v145large_b1f19e6e099041e0"
	p, err := os.ReadFile(base + "/state/volumes/610c5cb550897ddaa13d5da524a9121f/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(p)
	if hex.EncodeToString(h[:]) != "6e359075b787d7e71afdd765997007683e9e3ad476c406b400b33a854c44670d" {
		t.Fatal("pinned old manifest changed")
	}
	var m struct {
		Blocks map[string]struct{ Key, SHA256 string }
	}
	if err = json.Unmarshal(p, &m); err != nil {
		t.Fatal(err)
	}
	key, sourceSHA, generation := "", "", ""
	for _, b := range m.Blocks {
		_, gen, ok := strings.Cut(b.Key, "-gen-")
		if ok && len(gen) == 20 && gen > generation {
			key, sourceSHA, generation = b.Key, b.SHA256, gen
		}
	}
	if !strings.HasPrefix(key, "chunkfs/e8901d1acb13e82967d0b73ddb1f8657/block-") || generation == "" {
		t.Fatal("owned immutable source missing")
	}
	full := root + "/" + key
	digest := (&sandboxUploadJournal{root: root}).digest(full)
	files, err := filepath.Glob(base + "/journal/" + digest + "-*.upload-owned")
	if err != nil || len(files) != 1 {
		t.Fatal("exact single source receipt required", err)
	}
	p, err = os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var receipt struct {
		FileID int64 `json:"fileId"`
	}
	if json.Unmarshal(p, &receipt) != nil || receipt.FileID <= 0 {
		t.Fatal("invalid source receipt")
	}
	proof, err := ReadSandboxOwnedUpload(root, base+"/journal", full, receipt.FileID)
	if err != nil || proof.SourceSHA256 != sourceSHA || proof.FileBytes != 2<<20 {
		t.Fatal("source receipt proof mismatch", err)
	}
	c, err := New(v115TokenSource{file: "/run/sberdav-credentials/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	tr := &findFirstMetadataTransport{next: c.httpClient.Transport, parent: path.Dir(full)}
	c.httpClient.Transport = tr
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	first, err := c.FindFirst(ctx, full)
	if err != nil {
		t.Fatal(err)
	}
	fastCalls := tr.requests.Load()
	all, err := c.Find(ctx, full)
	if err != nil {
		t.Fatal(err)
	}
	fullCalls := tr.requests.Load() - fastCalls
	if first.ID != receipt.FileID || all.ID != receipt.FileID || first.Name != path.Base(full) || all.Name != first.Name || first.Bytes != proof.FileBytes || all.Bytes != proof.FileBytes || first.IsFolder || all.IsFolder || fastCalls < 1 || fastCalls > fullCalls || tr.verified.Load() != tr.requests.Load() {
		t.Fatal("fresh metadata identity/TLS/request count proof mismatch")
	}
	t.Logf("SDK_FIND_FIRST_REAL_READONLY_PASS early_gets=%d full_gets=%d total_gets=%d file_payload=0 mutation_requests=0 verified_tls=true content_sha_audit=false", fastCalls, fullCalls, tr.requests.Load())
}
