//go:build linux

package sberdisk

import (
	"bytes"
	"context"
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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	replacementCrashToken = "/run/sberdav-credentials/token.json"
	replacementCrashChunk = 256 << 10
	replacementCrashBytes = 8 << 20
	replacementCrashOps   = 128
)

type replacementCrashAttempt struct {
	Kind          string
	AttemptedOps  int
	ReservedBytes int64
}

type replacementCrashGate struct {
	mu             sync.Mutex
	log            *os.File
	counts         map[string]int
	last           replacementCrashAttempt
	readOnly       bool
	stopped        bool
	onlyRenames    []ObservedMutation
	denyRename     bool
	cutOrdinal     int
	cut            func(*http.Request, *http.Response) error
	before         func(*http.Request) error
	allowedDeletes []int64
	allowedPurges  []int64
	operationLimit int
}

func (g *replacementCrashGate) wrap(next http.RoundTripper) http.RoundTripper {
	return replacementCrashRoundTrip(func(req *http.Request) (*http.Response, error) {
		attempt, err := g.reserve(req)
		if err != nil {
			return nil, err
		}
		if g.before != nil {
			if err := g.before(req); err != nil {
				return nil, err
			}
		}
		res, err := next.RoundTrip(req)
		if err != nil {
			return res, err
		}
		if res.TLS == nil || len(res.TLS.VerifiedChains) == 0 {
			res.Body.Close()
			return nil, errors.New("replacement crash fixture requires verified TLS")
		}
		if attempt == "download" {
			res.Body = struct {
				io.Reader
				io.Closer
			}{io.LimitReader(res.Body, replacementCrashChunk), res.Body}
		}
		g.mu.Lock()
		boundary := attempt == "rename" && g.counts["rename"] == g.cutOrdinal
		g.mu.Unlock()
		if boundary && g.cut != nil {
			return nil, g.cut(req, res)
		}
		return res, nil
	})
}

type replacementCrashRoundTrip func(*http.Request) (*http.Response, error)

func (tr replacementCrashRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return tr(req)
}

func (g *replacementCrashGate) reserve(req *http.Request) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if req.URL.Scheme != "https" {
		return "", ErrWriteContractUnverified
	}
	kind, max := "metadata", replacementCrashOps
	var payload int64
	switch req.Method {
	case http.MethodGet:
		if req.URL.Host != "apigw.sberdisk.ru" || (req.URL.Path != "/files" && req.URL.Path != "/profile" && req.URL.Path != "/quote") {
			kind, payload = "download", replacementCrashChunk
		}
	case http.MethodPost:
		if g.readOnly || req.ContentLength <= 0 || req.ContentLength > replacementCrashChunk {
			return "", ErrWriteContractUnverified
		}
		if g.onlyRenames != nil {
			next := g.counts["rename"]
			if next >= len(g.onlyRenames) || !replacementCrashMatchesRename(req, g.onlyRenames[next]) {
				return "", ErrWriteContractUnverified
			}
		}
		payload = req.ContentLength
		switch {
		case req.URL.Host == "apigw.sberdisk.ru" && req.URL.Path == "/files/create":
			kind, max = "root", 1
		case req.URL.Host == "apigw.sberdisk.ru" && strings.HasPrefix(req.URL.Path, "/files/rename/"):
			if g.denyRename {
				return "", ErrWriteContractUnverified
			}
			kind, max = "rename", 2
			if g.onlyRenames != nil {
				max = len(g.onlyRenames)
			}
		case req.URL.Host == "upload.sberdisk.ru" && req.URL.Path == "/upload/multisessions":
			kind, max = "session", 2
		case req.URL.Host == "upload.sberdisk.ru" && strings.HasPrefix(req.URL.Path, "/upload/file/"):
			kind, max = "multipart", 2
		case req.URL.Host == "apigw.sberdisk.ru" && req.URL.Path == "/files/delete":
			next := g.counts["delete"]
			if next >= len(g.allowedDeletes) || !replacementCrashMatchesID(req, "/files/delete", g.allowedDeletes[next]) {
				return "", ErrWriteContractUnverified
			}
			kind, max = "delete", len(g.allowedDeletes)
		case req.URL.Host == "apigw.sberdisk.ru" && req.URL.Path == "/trash/files/delete":
			next := g.counts["purge"]
			if next >= len(g.allowedPurges) || !replacementCrashMatchesID(req, "/trash/files/delete", g.allowedPurges[next]) {
				return "", ErrWriteContractUnverified
			}
			kind, max = "purge", len(g.allowedPurges)
		default:
			return "", ErrWriteContractUnverified
		}
	default:
		return "", ErrWriteContractUnverified
	}
	operationLimit := g.operationLimit
	if operationLimit <= 0 {
		operationLimit = replacementCrashOps
	}
	if g.stopped || g.counts[kind] >= max || g.last.AttemptedOps >= operationLimit || payload > replacementCrashBytes-g.last.ReservedBytes {
		return "", errors.New("replacement crash fixture exhausted its original budget")
	}
	attempt := replacementCrashAttempt{kind, g.last.AttemptedOps + 1, g.last.ReservedBytes + payload}
	g.stopped = true
	if err := json.NewEncoder(g.log).Encode(attempt); err != nil {
		return "", err
	}
	if err := g.log.Sync(); err != nil {
		return "", err
	}
	g.counts[kind]++
	g.last = attempt
	g.stopped = false
	return kind, nil
}

func replacementCrashMatchesID(req *http.Request, route string, id int64) bool {
	if req.URL.Host != "apigw.sberdisk.ru" || req.URL.Path != route || req.ContentLength <= 0 || req.GetBody == nil || id <= 0 {
		return false
	}
	body, err := req.GetBody()
	if err != nil {
		return false
	}
	data, readErr := io.ReadAll(io.LimitReader(body, 64<<10))
	if errors.Join(readErr, body.Close()) != nil {
		return false
	}
	want, err := json.Marshal(struct {
		FileIDs []string `json:"fileIds"`
	}{[]string{strconv.FormatInt(id, 10)}})
	return err == nil && bytes.Equal(data, want)
}

func replacementCrashMatchesRename(req *http.Request, want ObservedMutation) bool {
	if req.URL.Host != "apigw.sberdisk.ru" || req.URL.Path != want.Route.Path || req.ContentLength != int64(len(want.Body)) || req.GetBody == nil {
		return false
	}
	body, err := req.GetBody()
	if err != nil {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(body, int64(len(want.Body))+1))
	return errors.Join(err, body.Close()) == nil && bytes.Equal(data, want.Body)
}

func replacementCrashWrite(base, name string, value any) error {
	f, err := os.OpenFile(filepath.Join(base, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = errors.Join(json.NewEncoder(f).Encode(value), f.Sync(), f.Close())
	if err != nil {
		return err
	}
	d, err := os.Open(base)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

func replacementCrashClient(t *testing.T, base, actor string, initial replacementCrashAttempt) (*Client, *replacementCrashGate) {
	t.Helper()
	log, err := os.OpenFile(filepath.Join(base, actor+"-attempts.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("exclusive attempt ledger unavailable", err)
	}
	t.Cleanup(func() { _ = log.Close() })
	dir, err := os.Open(base)
	if err != nil {
		t.Fatal("ledger directory unavailable", err)
	}
	if err = errors.Join(log.Sync(), dir.Sync(), dir.Close()); err != nil {
		t.Fatal("ledger directory not durable", err)
	}
	c, err := New(v115TokenSource{replacementCrashToken})
	if err != nil {
		t.Fatal("replacement crash client unavailable", err)
	}
	g := &replacementCrashGate{log: log, counts: make(map[string]int), last: initial, readOnly: actor == "observer"}
	replacementCrashWrapClients(c, g)
	return c, g
}

func replacementCrashWrapClients(c *Client, g *replacementCrashGate) {
	c.httpClient.Transport = g.wrap(c.httpClient.Transport)
	c.freshHTTPClient.Transport = g.wrap(c.freshHTTPClient.Transport)
	c.uploadHTTPClient.Transport = g.wrap(c.uploadHTTPClient.Transport)
}

func TestReplacementCrashGateWrapsEveryHTTPClient(t *testing.T) {
	pass := replacementCrashRoundTrip(func(*http.Request) (*http.Response, error) { return nil, nil })
	c := &Client{
		httpClient:       &http.Client{Transport: pass},
		freshHTTPClient:  &http.Client{Transport: pass},
		uploadHTTPClient: &http.Client{Transport: pass},
	}
	replacementCrashWrapClients(c, &replacementCrashGate{counts: make(map[string]int)})
	for name, client := range map[string]*http.Client{
		"api": c.httpClient, "fresh-api": c.freshHTTPClient, "upload": c.uploadHTTPClient,
	} {
		if _, ok := client.Transport.(replacementCrashRoundTrip); !ok {
			t.Fatalf("%s HTTP client bypasses the cleanup transport gate", name)
		}
	}
}

type replacementCrashBoundary struct {
	Record           replacementRecord
	Attempt          replacementCrashAttempt
	CandidateReceipt *OwnedUploadInfo `json:",omitempty"`
}

func TestRealReplacementSIGKILLAfterCandidateReceipt(t *testing.T) {
	testRealReplacementSIGKILL(t, 0)
}

func TestRealReplacementSIGKILLAfterPublication(t *testing.T) {
	testRealReplacementSIGKILL(t, 2)
}

func TestRealReplacementSIGKILLAfterBackup(t *testing.T) {
	testRealReplacementSIGKILL(t, 1)
}

func TestReplacementSIGKILLAfterCandidateReceipt(t *testing.T) {
	const helper = "SBERDISK_TEST_REPLACEMENT_CANDIDATE_CUT"
	type fixture struct {
		Endpoint, Root, Journal string
	}
	if raw := os.Getenv(helper); raw != "" {
		var config fixture
		if err := json.Unmarshal([]byte(raw), &config); err != nil ||
			!isOfflineMutationEndpoint(config.Endpoint) || !filepath.IsAbs(config.Journal) {
			t.Fatal("invalid loopback child setup")
		}
		c, err := New(fakeSource{c: Credentials{Authorization: "offline-only"}})
		if err != nil {
			t.Fatal(err)
		}
		c.endpoint, c.uploadEndpoint = config.Endpoint, config.Endpoint
		journal, err := openSandboxUploadJournal(config.Root, config.Journal)
		if err != nil {
			t.Fatal(err)
		}
		w := &SandboxWriter{c: c, root: config.Root, offlineTest: true, journal: journal}
		target := config.Root + "/file.bin"
		next := c.httpClient.Transport
		c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodGet || req.URL.Path != "/download/file/11" {
				return next.RoundTrip(req)
			}
			record, err := w.loadReplacement(target)
			if err != nil || record.Phase != "preparing" {
				return nil, errors.New("candidate GET did not follow preparation")
			}
			receipt, err := replacementCrashOwnedCandidate(w, record)
			if err != nil || receipt.FileID != 11 {
				return nil, errors.New("candidate upload receipt unavailable at cut")
			}
			return nil, syscall.Kill(os.Getpid(), syscall.SIGKILL)
		})
		_, err = w.ReplaceWithBackup(t.Context(), target, 10, "application/octet-stream", 1, strings.NewReader("x"))
		t.Fatal("child reached replacement return instead of SIGKILL", err)
	}
	w, cloud := newReplaceFixture(t, 0, false)
	raw, err := json.Marshal(fixture{w.c.endpoint, w.root, w.journal.dir})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestReplacementSIGKILLAfterCandidateReceipt$")
	cmd.Env = append(os.Environ(), helper+"="+string(raw))
	output, err := cmd.CombinedOutput()
	var exited *exec.ExitError
	if !errors.As(err, &exited) {
		t.Fatal("child did not terminate at the candidate receipt", err, string(output))
	}
	status, ok := exited.Sys().(syscall.WaitStatus)
	if ctx.Err() != nil || !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatal("child did not receive the expected SIGKILL", status, string(output))
	}
	target := w.root + "/file.bin"
	record, err := w.loadReplacement(target)
	if err != nil || record.Phase != "preparing" {
		t.Fatal("writer did not retain the pre-rename phase", err)
	}
	cloud.mu.Lock()
	uploaded, renames := cloud.uploads, cloud.renames
	cloud.mu.Unlock()
	if uploaded != 1 || renames != 0 {
		t.Fatal("writer passed the cut", uploaded, renames)
	}
	proof, err := w.ResumeReplacement(t.Context(), target, record.Transaction)
	if err != nil || proof.Current.ID != 11 || proof.Backup.ID != 10 {
		t.Fatal("fresh process did not recover the exact transaction", err)
	}
	cloud.mu.Lock()
	defer cloud.mu.Unlock()
	if cloud.uploads != 1 || cloud.renames != 2 || cloud.deletes != 0 ||
		string(cloud.bytes[proof.Current.ID]) != "x" || string(cloud.bytes[proof.Backup.ID]) != "old-content" {
		t.Fatal("unexpected object or mutation after resume")
	}
}

func testRealReplacementSIGKILL(t *testing.T, ordinal int) {
	if os.Getenv("SBERDISK_LIVE_REPLACEMENT_CRASH") != "1" {
		t.Skip("explicit live replacement crash test")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	base := os.Getenv("SBERDISK_LIVE_REPLACEMENT_CRASH_DIR")
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" ||
		!regexp.MustCompile(`^/_go_sberdisk_rwtest_v1replacecrash_[a-f0-9]{16}$`).MatchString(root) || !filepath.IsAbs(base) ||
		filepath.Base(base) != strings.TrimPrefix(root, "/_go_sberdisk_rwtest_") {
		t.Fatal("fresh dedicated replacement crash scope required")
	}
	var fs syscall.Statfs_t
	const tmpfsMagic = 0x01021994
	if syscall.Statfs(replacementCrashToken, &fs) != nil || fs.Type != tmpfsMagic {
		t.Fatal("live replacement crash requires the native tmpfs credential")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	old := bytes.Repeat([]byte{0x65, 0x8a, 0x16}, 5467)
	newBody := bytes.Repeat([]byte{0x1a, 0xb0, 0x03}, 21904)
	journal, target := filepath.Join(base, "journal"), root+"/payload.bin"
	newDigest := sha256.Sum256(newBody)
	newSHA := hex.EncodeToString(newDigest[:])
	switch os.Getenv("SBERDISK_REPLACEMENT_CRASH_HELPER") {
	case "writer":
		c, gate := replacementCrashClient(t, base, "writer", replacementCrashAttempt{})
		w, err := NewSandboxWriterWithJournal(c, root, journal)
		if err != nil {
			t.Fatal("replacement crash writer unavailable", err)
		}
		gate.cutOrdinal = ordinal
		if ordinal == 0 {
			gate.denyRename = true
			gate.before = func(req *http.Request) error {
				return replacementCrashCandidateCut(req, gate, w, base, target, newSHA)
			}
		}
		gate.cut = func(req *http.Request, response *http.Response) error {
			var receipt MutationReceipt
			err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&receipt)
			closeErr := response.Body.Close()
			r, loadErr := w.loadReplacement(target)
			phase, id := "publish_rename_intent", r.CandidateID
			if ordinal == 1 {
				phase, id = "old_rename_intent", r.PreviousID
			}
			gate.mu.Lock()
			countsMatch := gate.counts["root"] == 1 && gate.counts["session"] == 2 && gate.counts["multipart"] == 2
			last := gate.last
			gate.mu.Unlock()
			if response.StatusCode != http.StatusOK || err != nil || closeErr != nil || receipt.OperationID == "" || loadErr != nil ||
				r.Phase != phase || req.URL.Path != "/files/rename/"+strconv.FormatInt(id, 10) ||
				!countsMatch {
				return errors.New("exact successful rename receipt and durable intent required")
			}
			if err := replacementCrashWrite(base, "boundary.json", replacementCrashBoundary{Record: r, Attempt: last}); err != nil {
				return err
			}
			if err := syscall.Kill(os.Getpid(), syscall.SIGKILL); err != nil {
				return err
			}
			select {}
		}
		if err = c.ProfileReachable(ctx); err != nil {
			t.Fatal("replacement crash profile preflight failed", err)
		}
		if _, err = w.CreateSandboxRoot(ctx); err != nil {
			t.Fatal("scope create stopped", err)
		}
		e, err := w.Upload(ctx, target, "application/octet-stream", int64(len(old)), bytes.NewReader(old))
		if err != nil {
			t.Fatal("original fixture upload stopped", err)
		}
		_, err = w.ReplaceWithBackup(ctx, target, e.ID, "application/octet-stream", int64(len(newBody)), bytes.NewReader(newBody))
		t.Fatal("writer returned before expected SIGKILL", err)
	case "":
	default:
		t.Fatal("invalid replacement crash helper mode")
	}
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal("one-use crash directory unavailable", err)
	}
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal("private replacement journal unavailable", err)
	}
	if err := replacementCrashWrite(base, "admitted.json", map[string]any{
		"root": root, "payload_ceiling": replacementCrashBytes, "attempts_ceiling": replacementCrashOps,
		"root_posts": 1, "session_posts": 2, "multipart_posts": 2, "rename_posts": 2,
		"kill_after_rename": ordinal, "kill_after_candidate_receipt": ordinal == 0,
	}); err != nil {
		t.Fatal("exact replacement crash plan unavailable", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	writer := exec.CommandContext(ctx, exe, "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.v", "-test.timeout=10m")
	writer.Env = append(os.Environ(), "SBERDISK_REPLACEMENT_CRASH_HELPER=writer")
	log, err := os.OpenFile(filepath.Join(base, "writer.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	writer.Stdout, writer.Stderr = log, log
	err = writer.Run()
	closeErr := log.Close()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || closeErr != nil || ctx.Err() != nil {
		t.Fatal("replacement writer did not reach its crash boundary", err)
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatal("replacement writer did not terminate by SIGKILL", err)
	}
	boundaryBytes, err := os.ReadFile(filepath.Join(base, "boundary.json"))
	var boundary replacementCrashBoundary
	oldDigest := sha256.Sum256(old)
	if err != nil || json.Unmarshal(boundaryBytes, &boundary) != nil || boundary.Record.Target != target ||
		boundary.Record.PreviousSize != int64(len(old)) || boundary.Record.Size != int64(len(newBody)) ||
		boundary.Record.PreviousSHA256 != hex.EncodeToString(oldDigest[:]) {
		t.Fatal("durable crash boundary or original content evidence differs", err)
	}
	if ordinal == 0 {
		if receipt := boundary.CandidateReceipt; receipt == nil || receipt.SourceSHA256 != newSHA {
			t.Fatal("original candidate receipt differs")
		}
	} else if boundary.CandidateReceipt != nil || boundary.Record.SHA256 != newSHA {
		t.Fatal("durable rename boundary or candidate digest differs")
	}
	replacementCrashObserve(t, ctx, root, journal, base, boundary, ordinal)
}

func replacementCrashCandidateCut(req *http.Request, gate *replacementCrashGate, w *SandboxWriter, base, target, wantSHA string) error {
	if req.Method != http.MethodGet || req.URL.Host != "apigw.sberdisk.ru" || req.URL.Path != "/files" ||
		req.URL.Query().Get("parent") != w.root {
		return nil
	}
	gate.mu.Lock()
	uploaded := gate.counts["root"] == 1 && gate.counts["session"] == 2 &&
		gate.counts["multipart"] == 2 && gate.counts["rename"] == 0
	last := gate.last
	gate.mu.Unlock()
	if !uploaded {
		return nil
	}
	r, err := w.loadReplacement(target)
	if err != nil || r.Phase != "preparing" {
		return errors.New("candidate cut requires the original preparing transaction")
	}
	if _, err := w.journal.info(r.Candidate); err == nil {
		return nil // Upload visibility checks still hold the pending marker.
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	receipt, err := replacementCrashOwnedCandidate(w, r)
	if err != nil || receipt.SourceSHA256 != wantSHA {
		return errors.New("candidate cut requires the exact durable upload receipt")
	}
	if err := replacementCrashWrite(base, "boundary.json", replacementCrashBoundary{
		Record: r, Attempt: last, CandidateReceipt: &receipt,
	}); err != nil {
		return err
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGKILL); err != nil {
		return err
	}
	select {}
}

func replacementCrashOwnedCandidate(w *SandboxWriter, r replacementRecord) (OwnedUploadInfo, error) {
	prefix := w.journal.digest(r.Candidate) + "-"
	files, err := filepath.Glob(filepath.Join(w.journal.dir, prefix+"*.upload-owned"))
	if err != nil || len(files) != 1 {
		return OwnedUploadInfo{}, ErrReplacementPending
	}
	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(files[0]), prefix), ".upload-owned"), 10, 64)
	if err != nil || id == r.PreviousID {
		return OwnedUploadInfo{}, ErrReplacementPending
	}
	receipt, err := w.journal.readOwnedUpload(r.Candidate, id)
	if err != nil || receipt.Version != 2 || receipt.OwnerSHA256 != r.Transaction || receipt.FileBytes != r.Size {
		return OwnedUploadInfo{}, ErrReplacementPending
	}
	return receipt, nil
}

func replacementCrashObserve(t *testing.T, ctx context.Context, root, journal, base string, boundary replacementCrashBoundary, ordinal int) {
	t.Helper()
	c, observer := replacementCrashClient(t, base, "observer", boundary.Attempt)
	w, err := NewSandboxWriterWithJournal(c, root, journal)
	if err != nil {
		t.Fatal("read-only replacement observer unavailable", err)
	}
	r := boundary.Record
	phase, visible := "publish_rename_intent", r.Target
	if ordinal == 1 {
		phase, visible = "old_rename_intent", r.Backup
	} else if ordinal == 0 {
		phase = "preparing"
	}
	local, err := w.loadReplacement(r.Target)
	if err != nil || local != r || local.Phase != phase {
		t.Fatal("rename intent did not survive the kill", err)
	}
	if ordinal == 0 {
		receipt, err := replacementCrashOwnedCandidate(w, r)
		pending, pendingErr := w.journal.hasAnyPending(ctx)
		if err != nil || boundary.CandidateReceipt == nil || receipt != *boundary.CandidateReceipt ||
			pendingErr != nil || pending {
			t.Fatal("candidate receipt did not survive the kill exactly", err, pendingErr)
		}
		r.CandidateID, r.SHA256 = receipt.FileID, receipt.SourceSHA256
		proof, err := w.verifyReplacementContents(ctx, r, r.Candidate, r.Target)
		if err != nil {
			t.Fatal("read-only proof before the first rename failed", err)
		}
		if err = w.confirmReplacementLayout(ctx, r, r.Candidate, r.Target, r.Backup, proof); err != nil {
			t.Fatal("the two original names and vacant backup were not confirmed", err)
		}
		backup, err := BuildRenameMutation(r.PreviousID, filepath.Base(r.Backup), false)
		if err != nil {
			t.Fatal("backup rename plan unavailable", err)
		}
		observer.onlyRenames = []ObservedMutation{backup}
	} else {
		if reservations, err := w.replacementReservations(r); err != nil || len(reservations) != 3 {
			t.Fatal("publication reservations did not survive the kill", err)
		}
		if _, err = w.awaitObject(ctx, visible, true); err != nil {
			t.Fatal("confirmed rename result was not visible after the kill", err)
		}
	}
	if ordinal < 2 {
		publication, err := BuildRenameMutation(r.CandidateID, filepath.Base(r.Target), false)
		if err != nil {
			t.Fatal("candidate rename plan unavailable", err)
		}
		observer.onlyRenames = append(observer.onlyRenames, publication)
		observer.readOnly = false
		resumed, err := w.ResumeReplacement(ctx, r.Target, r.Transaction)
		observer.readOnly = true
		if err != nil || resumed.Current.ID != r.CandidateID || resumed.Backup.ID != r.PreviousID {
			t.Fatal("replacement resume stopped", err)
		}
	}
	receipt, err := w.RecoverPublishedReplacement(ctx, r.Target, r.Transaction)
	if err != nil || receipt.Current.ID != r.CandidateID || receipt.Backup.ID != r.PreviousID {
		t.Fatal("read-only replacement recovery stopped", err)
	}
	state, err := w.loadReplacement(r.Target)
	pending, pendingErr := w.journal.hasAnyPending(ctx)
	if err != nil || state.Phase != "complete" || pending || pendingErr != nil || observer.counts["rename"] != 2-ordinal {
		t.Fatal("replacement journal did not settle exactly", err, pendingErr)
	}
	result := map[string]any{
		"writer_sigkill": true, "verified_publication_response": ordinal == 2, "read_only_recovery": true,
		"resumed_from_backup": ordinal == 1, "observer_rename_posts": observer.counts["rename"],
		"previous_id": r.PreviousID, "current_id": r.CandidateID, "previous_sha256": r.PreviousSHA256,
		"current_sha256": r.SHA256, "total_reserved_bytes": observer.last.ReservedBytes, "total_attempts": observer.last.AttemptedOps,
	}
	if ordinal == 0 {
		result["verified_candidate_receipt"] = true
		result["resumed_before_first_rename"] = true
	}
	if err = replacementCrashWrite(base, "result.json", result); err != nil {
		t.Fatal("exact replacement crash result unavailable", err)
	}
	t.Logf("REPLACEMENT_SIGKILL_GET_RECOVERY_PASS bytes=%d attempts=%d observer_rename_posts=%d",
		observer.last.ReservedBytes, observer.last.AttemptedOps, observer.counts["rename"])
}

func TestReplacementCrashGateKeepsItsBudgetAcrossRoles(t *testing.T) {
	log, err := os.CreateTemp(t.TempDir(), "attempts-")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	gate := &replacementCrashGate{readOnly: true, log: log, counts: make(map[string]int),
		last: replacementCrashAttempt{"rename", replacementCrashOps - 2, replacementCrashBytes - replacementCrashChunk}}
	post, err := http.NewRequest(http.MethodPost, "https://apigw.sberdisk.ru/files/rename/10", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gate.reserve(post); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatal("observer admitted a provider mutation", err)
	}
	get, err := http.NewRequest(http.MethodGet, "https://apigw.sberdisk.ru/download/file/10", nil)
	if err != nil {
		t.Fatal(err)
	}
	if kind, err := gate.reserve(get); err != nil || kind != "download" {
		t.Fatal("last budgeted read refused", kind, err)
	}
	if _, err := gate.reserve(get); err == nil {
		t.Fatal("observer exceeded the counted writer budget")
	}
	data, err := os.ReadFile(log.Name())
	var entry replacementCrashAttempt
	if err != nil || json.Unmarshal(data, &entry) != nil || entry.ReservedBytes != replacementCrashBytes || entry.AttemptedOps != replacementCrashOps-1 {
		t.Fatal("observer failed to persist cumulative admission", err)
	}
}

func TestReplacementCrashGateAdmitsOnlyTheExactCandidatePublication(t *testing.T) {
	log, err := os.CreateTemp(t.TempDir(), "attempts-")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	mutation, err := BuildRenameMutation(10, "payload.bin", false)
	if err != nil {
		t.Fatal(err)
	}
	gate := &replacementCrashGate{onlyRenames: []ObservedMutation{mutation}, log: log, counts: make(map[string]int),
		last: replacementCrashAttempt{"rename", 23, replacementCrashChunk}}
	makeRequest := func(path string, body []byte) *http.Request {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, "https://apigw.sberdisk.ru"+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	wrong := bytes.Replace(mutation.Body, []byte("payload.bin"), []byte("another.bin"), 1)
	for _, req := range []*http.Request{makeRequest("/files/rename/9", mutation.Body), makeRequest(mutation.Route.Path, wrong)} {
		if _, err := gate.reserve(req); !errors.Is(err, ErrWriteContractUnverified) {
			t.Fatal("first-rename observer admitted a different mutation", err)
		}
	}
	if kind, err := gate.reserve(makeRequest(mutation.Route.Path, mutation.Body)); err != nil || kind != "rename" {
		t.Fatal("observer refused the exact candidate rename", kind, err)
	}
	if _, err := gate.reserve(makeRequest(mutation.Route.Path, mutation.Body)); err == nil || gate.last.AttemptedOps != 24 {
		t.Fatal("observer did not consume its only publication slot", err)
	}
}

func TestReplacementCrashGateAdmitsBackupAndPublicationInOrder(t *testing.T) {
	log, err := os.CreateTemp(t.TempDir(), "attempts-")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	backup, err := BuildRenameMutation(10, ".go-sberdisk-previous-"+strings.Repeat("a", 64)+".bin", false)
	if err != nil {
		t.Fatal(err)
	}
	publication, err := BuildRenameMutation(11, "payload.bin", false)
	if err != nil {
		t.Fatal(err)
	}
	g := &replacementCrashGate{onlyRenames: []ObservedMutation{backup, publication}, log: log, counts: make(map[string]int)}
	call := func(mutation ObservedMutation, allowed bool) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, "https://apigw.sberdisk.ru"+mutation.Route.Path,
			bytes.NewReader(mutation.Body))
		if err != nil {
			t.Fatal(err)
		}
		kind, err := g.reserve(req)
		if allowed && (err != nil || kind != "rename") || !allowed && err == nil {
			t.Fatal("rename order/authorization differs", allowed, kind, err)
		}
	}
	g.denyRename = true
	call(backup, false)
	g.denyRename = false
	call(publication, false)
	call(backup, true)
	call(backup, false)
	call(publication, true)
	call(publication, false)
	if g.last.AttemptedOps != 2 || g.last.ReservedBytes != int64(len(backup.Body)+len(publication.Body)) {
		t.Fatal("rename budget did not account for exactly the admitted mutations")
	}
}
