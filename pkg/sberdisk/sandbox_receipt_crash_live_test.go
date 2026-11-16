//go:build linux

package sberdisk

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const v115Base = "/data/v115-crash"
const v115Size = 256 << 10

type v115Receipt struct {
	Root         string `json:"root"`
	SHA256       string `json:"sha256"`
	Bytes        int64  `json:"bytes"`
	HTTP         int    `json:"http,omitempty"`
	VerifiedTLS  bool   `json:"verified_tls,omitempty"`
	SessionPosts int64  `json:"session_posts,omitempty"`
	FilePosts    int64  `json:"file_posts,omitempty"`
}

func v115Exclusive(name string, value any) error {
	f, err := os.OpenFile(filepath.Join(v115Base, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(value)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	d, err := os.Open(v115Base)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

type v115TokenSource struct{ file string }

func (s v115TokenSource) Credentials(context.Context) (Credentials, error) {
	st, err := os.Lstat(s.file)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() > 4096 {
		return Credentials{}, errors.New("private service token unavailable")
	}
	p, err := os.ReadFile(s.file)
	if err != nil {
		return Credentials{}, errors.New("private service token unreadable")
	}
	var c Credentials
	if json.Unmarshal(p, &c) != nil || !regexp.MustCompile(`^[A-Za-z0-9._~-]+$`).MatchString(c.Authorization) {
		return Credentials{}, errors.New("invalid private service token")
	}
	return c, nil
}

// This wraps the original verified-TLS transport only in an explicit live
// test. No proxy/MITM, certificate override or production fault switch.
type v115CrashTransport struct {
	next            http.RoundTripper
	journal         *sandboxUploadJournal
	receipt         v115Receipt
	sessions, files atomic.Int64
}

func (tr *v115CrashTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPost || req.URL.Scheme != "https" || req.URL.Host != "upload.sberdisk.ru" {
		return nil, errors.New("unexpected fault-injection request")
	}
	file := strings.HasPrefix(req.URL.Path, "/upload/file/")
	if req.URL.Path == "/upload/multisessions" {
		if tr.sessions.Add(1) != 1 {
			return nil, errors.New("second session POST refused")
		}
	} else if file {
		if tr.files.Add(1) != 1 {
			return nil, errors.New("second multipart POST refused")
		}
	} else {
		return nil, errors.New("unexpected upload route")
	}
	res, err := tr.next.RoundTrip(req)
	if err != nil || !file {
		return res, err
	}
	if res.StatusCode != http.StatusOK || res.TLS == nil || len(res.TLS.VerifiedChains) == 0 {
		res.Body.Close()
		return nil, errors.New("successful verified-TLS receipt required before crash")
	}
	p, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	closeErr := res.Body.Close()
	var confirm UploadReceipt
	if err != nil || closeErr != nil || len(p) > 65536 || json.Unmarshal(p, &confirm) != nil || confirm.Message == "" {
		return nil, errors.New("complete provider receipt required before crash")
	}
	info, err := tr.journal.info(tr.receipt.Root + "/payload.bin")
	if err != nil || info.SourceSHA256 != tr.receipt.SHA256 || info.ExpectedSize != tr.receipt.Bytes {
		return nil, errors.New("source digest not durable at crash boundary")
	}
	r := tr.receipt
	r.HTTP, r.VerifiedTLS, r.SessionPosts, r.FilePosts = 200, true, tr.sessions.Load(), tr.files.Load()
	if r.SessionPosts != 1 || r.FilePosts != 1 || v115Exclusive("crash-boundary.json", r) != nil {
		return nil, errors.New("exclusive durable crash boundary unavailable")
	}
	// Kill ONLY this owned helper, before returning any receipt to Upload.
	if err := syscall.Kill(os.Getpid(), syscall.SIGKILL); err != nil {
		return nil, errors.New("self SIGKILL failed")
	}
	select {} // The kernel must terminate this helper, never resume Upload.
}

type v115ReadOnlyTransport struct {
	next  http.RoundTripper
	calls atomic.Int64
}

func (tr *v115ReadOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.calls.Add(1)
	if req.Method != http.MethodGet {
		return nil, errors.New("recovery mutation refused")
	}
	return tr.next.RoundTrip(req)
}

func v115Quota(t *testing.T, ctx context.Context, c *Client) (int64, int64, int64) {
	t.Helper()
	p, err := c.QuoteRaw(ctx)
	if err != nil {
		t.Fatal("read-only quota request failed")
	}
	var q struct {
		All struct {
			Bytes int64 `json:"bytes"`
		} `json:"all"`
		Used struct {
			Bytes int64 `json:"bytes"`
		} `json:"used"`
		Categories struct {
			Trash struct {
				Bytes int64 `json:"bytes"`
			} `json:"trash"`
		} `json:"categories"`
	}
	if json.Unmarshal(p, &q) != nil || q.All.Bytes <= 0 || q.Used.Bytes < 0 || q.Used.Bytes > q.All.Bytes {
		t.Fatal("read-only quota schema failed")
	}
	return q.All.Bytes, q.Used.Bytes, q.Categories.Trash.Bytes
}

// Default unit/race runs skip. Uses a fresh exact v115 root, fixed-size
// fixture and exclusive persistent state; never resets or deletes a run.
func TestV115RealProviderReceiptSIGKILL(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_RECEIPT_CRASH_TEST") != "1" {
		t.Skip("explicit real-provider receipt crash opt-in required")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("explicit bounded live write approval required")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v115_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("unique v115 disposable root required")
	}
	token := os.Getenv("SBERDISK_LIVE_TOKEN_FILE")
	if token != "/run/sberdisk/token.json" {
		t.Fatal("private tmpfs credential required")
	}
	c, err := New(v115TokenSource{token})
	if err != nil {
		t.Fatal("verified-TLS client unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	phase := os.Getenv("SBERDISK_V115_PHASE")
	if phase != "" && phase != "upload" && phase != "verify" {
		t.Fatal("invalid helper phase")
	}
	journal := filepath.Join(v115Base, "journal")
	if phase == "" {
		if err := os.Mkdir(v115Base, 0700); err != nil {
			t.Fatal("one-use state unavailable; inspect existing run, no reset")
		}
		if err := os.Mkdir(journal, 0700); err != nil {
			t.Fatal("private journal unavailable")
		}
		all, used, trash := v115Quota(t, ctx, c)
		if all-used < 32<<20 {
			t.Fatal("insufficient quota headroom")
		}
		f, err := os.OpenFile(filepath.Join(v115Base, "fixture.bin"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal("exclusive independent fixture unavailable")
		}
		h := sha256.New()
		n, err := io.CopyN(io.MultiWriter(f, h), rand.Reader, v115Size)
		if err != nil || n != v115Size {
			f.Close()
			t.Fatal("fixture generation failed")
		}
		if errors.Join(f.Sync(), f.Close()) != nil {
			t.Fatal("fixture durability failed")
		}
		r := v115Receipt{Root: root, SHA256: hex.EncodeToString(h.Sum(nil)), Bytes: v115Size}
		if v115Exclusive("fixture-receipt.json", r) != nil {
			t.Fatal("fixture receipt durability failed")
		}
		w, err := NewSandboxWriterWithJournal(c, root, journal)
		if err != nil {
			t.Fatal("sandbox writer unavailable")
		}
		if _, err := w.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("fresh exact sandbox setup failed; do not replay")
		}
		exe, err := os.Executable()
		if err != nil {
			t.Fatal("owned test executable unavailable")
		}
		run := func(mode string) ([]byte, error) {
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestV115RealProviderReceiptSIGKILL$", "-test.v", "-test.timeout=7m")
			cmd.Env = append(os.Environ(), "SBERDISK_V115_PHASE="+mode)
			return cmd.CombinedOutput()
		}
		_, killed := run("upload")
		var exit *exec.ExitError
		if !errors.As(killed, &exit) {
			t.Fatal("upload helper was not terminated by signal; inspect preserved state")
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL || ctx.Err() != nil {
			t.Fatal("expected guarded self SIGKILL not established")
		}
		p, err := os.ReadFile(filepath.Join(v115Base, "crash-boundary.json"))
		var boundary v115Receipt
		if err != nil || json.Unmarshal(p, &boundary) != nil || boundary.Root != r.Root || boundary.SHA256 != r.SHA256 || boundary.Bytes != r.Bytes || boundary.HTTP != 200 || !boundary.VerifiedTLS || boundary.SessionPosts != 1 || boundary.FilePosts != 1 {
			t.Fatal("durable provider-success crash boundary not established")
		}
		info, err := w.journal.info(root + "/payload.bin")
		if err != nil || info.SourceSHA256 != r.SHA256 {
			t.Fatal("pending source checksum did not survive SIGKILL")
		}
		before, err := os.ReadFile(w.journal.marker(root + "/payload.bin"))
		if err != nil {
			t.Fatal("pending marker unavailable")
		}
		t.Log("V115_REAL_PROVIDER_200_RECEIPT_WITHHELD_SELF_SIGKILL_CONFIRMED")
		out, err := run("verify")
		if err != nil || !bytes.Contains(out, []byte("V115_FRESH_PROCESS_REMOTE_SHA256_NO_POST_QUARANTINE_RETAINED_PASS")) {
			t.Fatal("fresh process read-only recovery failed; preserve run")
		}
		after, err := os.ReadFile(w.journal.marker(root + "/payload.bin"))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("read-only recovery changed the pending marker")
		}
		_, afterUsed, afterTrash := v115Quota(t, ctx, c)
		if afterUsed-used != v115Size || afterTrash != trash {
			t.Fatal("quota delta did not match retained fixture; no cleanup attempted")
		}
		if v115Exclusive("result.json", map[string]any{"root": root, "bytes": r.Bytes, "sha256": r.SHA256, "quota_delta": afterUsed - used, "trash_unchanged": true, "quarantine_retained": true}) != nil {
			t.Fatal("result durability failed")
		}
		t.Logf("V115_REAL_INFLIGHT_RECEIPT_CRASH_READONLY_RECOVERY_PASS bytes=%d sha256=%s session_posts=1 multipart_posts=1 quarantine_retained=true", r.Bytes, r.SHA256)
		return
	}
	p, err := os.ReadFile(filepath.Join(v115Base, "fixture-receipt.json"))
	var receipt v115Receipt
	if err != nil || json.Unmarshal(p, &receipt) != nil || receipt.Root != root || receipt.Bytes != v115Size || !validPendingDigest(receipt.SHA256) {
		t.Fatal("independent fixture receipt invalid")
	}
	w, err := NewSandboxWriterWithJournal(c, root, journal)
	if err != nil {
		t.Fatal("helper journal unavailable")
	}
	f, err := os.Open(filepath.Join(v115Base, "fixture.bin"))
	if err != nil {
		t.Fatal("helper source unavailable")
	}
	defer f.Close()
	if phase == "upload" {
		c.uploadHTTPClient.Transport = &v115CrashTransport{next: c.uploadHTTPClient.Transport, journal: w.journal, receipt: receipt}
		_, _ = w.Upload(ctx, root+"/payload.bin", "application/octet-stream", v115Size, f)
		t.Fatal("upload returned without the guarded crash; do not repeat")
	}
	api := &v115ReadOnlyTransport{next: c.httpClient.Transport}
	upload := &v115ReadOnlyTransport{next: c.uploadHTTPClient.Transport}
	c.httpClient.Transport, c.uploadHTTPClient.Transport = api, upload
	markerBefore, err := os.ReadFile(w.journal.marker(root + "/payload.bin"))
	if err != nil {
		t.Fatal("recovery marker unavailable")
	}
	_, err = w.Upload(ctx, root+"/payload.bin", "application/octet-stream", v115Size, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || api.calls.Load() != 0 || upload.calls.Load() != 0 {
		t.Fatal("persisted quarantine allowed replay network/source access")
	}
	verified, err := w.InspectUncertainUploadVerified(ctx, root+"/payload.bin")
	if err != nil || verified.Status != UploadVerificationMatch || verified.SourceSHA256 != receipt.SHA256 || verified.DownloadedSHA256 != receipt.SHA256 {
		status := 0
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			status = apiErr.StatusCode
		}
		kind := "none"
		if err != nil {
			kind = TransportFailureKind(err)
		}
		t.Logf("V115_READONLY_DIAG status=%s http=%d cause=%s source_match=%t download_match=%t", verified.Status, status, kind, verified.SourceSHA256 == receipt.SHA256, verified.DownloadedSHA256 == receipt.SHA256)
		obj, lookupErr := c.Find(ctx, root+"/payload.bin")
		t.Logf("V115_METADATA_DIAG found=%t positive_id=%t folder=%t size_match=%t path_empty=%t path_is_parent=%t path_is_full=%t name_matches=%t", lookupErr == nil, obj.ID > 0, obj.IsFolder, obj.Bytes == v115Size, obj.FilePath == "", obj.FilePath == root, obj.FilePath == root+"/payload.bin", obj.Name == "payload.bin")
		t.Fatal("actual remote source verification failed")
	}
	review, err := w.InspectUncertainUploadWithCandidate(ctx, root+"/payload.bin", f)
	if err != nil || review.CandidateStatus != CandidateMatchesJournal || review.Cloud == nil || review.Cloud.Status != UploadVerificationMatch || !review.QuarantineRetained {
		t.Fatal("independent candidate verification failed")
	}
	_, err = w.Upload(ctx, root+"/payload.bin", "application/octet-stream", v115Size, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || upload.calls.Load() != 0 {
		t.Fatal("verified remote bytes permitted a second upload")
	}
	markerAfter, err := os.ReadFile(w.journal.marker(root + "/payload.bin"))
	if err != nil || !bytes.Equal(markerBefore, markerAfter) {
		t.Fatal("read-only recovery altered the journal")
	}
	if v115Exclusive("verification.json", map[string]any{"root": root, "bytes": receipt.Bytes, "sha256": receipt.SHA256, "get_requests": api.calls.Load(), "upload_requests": upload.calls.Load(), "quarantine_unchanged": true, "verified": true}) != nil {
		t.Fatal("exclusive local verification receipt unavailable")
	}
	t.Log("V115_FRESH_PROCESS_REMOTE_SHA256_NO_POST_QUARANTINE_RETAINED_PASS")
}
