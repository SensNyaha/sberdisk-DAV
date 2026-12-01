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
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type v123Transport struct {
	next                              http.RoundTripper
	readOnly                          bool
	sessions, files, renames, deletes atomic.Int64
}

func (tr *v123Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPost {
		if tr.readOnly {
			return nil, errors.New("read-only replacement inspection attempted mutation")
		}
		switch {
		case r.URL.Host == "upload.sberdisk.ru" && r.URL.Path == "/upload/multisessions":
			tr.sessions.Add(1)
		case r.URL.Host == "upload.sberdisk.ru" && strings.HasPrefix(r.URL.Path, "/upload/file/"):
			tr.files.Add(1)
		case r.URL.Host == "apigw.sberdisk.ru" && strings.HasPrefix(r.URL.Path, "/files/rename/"):
			tr.renames.Add(1)
		case r.URL.Path == "/files/delete":
			tr.deletes.Add(1)
			return nil, errors.New("replacement test forbids cloud deletion")
		case r.URL.Host == "apigw.sberdisk.ru" && r.URL.Path == "/files/create":
		default:
			return nil, errors.New("unexpected mutation route")
		}
	}
	return tr.next.RoundTrip(r)
}

func TestV123RealReplacementRetainsOriginal(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_REPLACE_TEST") != "1" {
		t.Skip("explicit live replacement opt-in required")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" {
		t.Fatal("explicit bounded write approval required")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if !regexp.MustCompile(`^/_go_sberdisk_rwtest_v123_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("unique replacement fixture required")
	}
	const base = "/data/v123-replace"
	if os.Mkdir(base, 0700) != nil {
		t.Fatal("one-use state exists or unavailable; inspect, no reset")
	}
	journal := filepath.Join(base, "journal")
	if os.Mkdir(journal, 0700) != nil {
		t.Fatal("private journal unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	source := v115TokenSource{file: os.Getenv("SBERDISK_LIVE_TOKEN_FILE")}
	c, err := New(source)
	if err != nil {
		t.Fatal(err)
	}
	api := &v123Transport{next: c.httpClient.Transport}
	upload := &v123Transport{next: c.uploadHTTPClient.Transport}
	c.httpClient.Transport, c.uploadHTTPClient.Transport = api, upload
	if c.ProfileReachable(ctx) != nil {
		t.Fatal("verified-TLS auth preflight failed")
	}
	quota := func(client *Client) int64 {
		t.Helper()
		p, e := client.QuoteRaw(ctx)
		if e != nil {
			t.Fatal("read-only quota failed")
		}
		var q struct{ All, Used struct{ Bytes int64 } }
		if json.Unmarshal(p, &q) != nil || q.All.Bytes <= q.Used.Bytes {
			t.Fatal("quota response rejected")
		}
		return q.All.Bytes - q.Used.Bytes
	}
	before := quota(c)
	old, newBytes := make([]byte, (64<<10)+13), make([]byte, (128<<10)+37)
	if _, err = rand.Read(old); err != nil {
		t.Fatal(err)
	}
	if _, err = rand.Read(newBytes); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string][]byte{"old.bin": old, "new.bin": newBytes} {
		if os.WriteFile(filepath.Join(base, name), p, 0600) != nil {
			t.Fatal("independent fixture unavailable")
		}
	}
	write := func(name string, value any) {
		t.Helper()
		f, e := os.OpenFile(filepath.Join(base, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal("exclusive receipt unavailable")
		}
		e = json.NewEncoder(f).Encode(value)
		if errors.Join(e, f.Sync(), f.Close()) != nil {
			t.Fatal("receipt durability")
		}
	}
	oldHash, newHash := sha256.Sum256(old), sha256.Sum256(newBytes)
	write("receipt.json", map[string]any{"root": root, "old_bytes": len(old), "new_bytes": len(newBytes), "old_sha256": hex.EncodeToString(oldHash[:]), "new_sha256": hex.EncodeToString(newHash[:])})
	w, err := NewSandboxWriterWithJournal(c, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.CreateSandboxRoot(ctx); err != nil {
		t.Fatal("scope creation stopped; no retry", err)
	}
	full := root + "/payload.bin"
	original, err := w.Upload(ctx, full, "application/octet-stream", int64(len(old)), bytes.NewReader(old))
	if err != nil {
		t.Fatal("original upload stopped; no retry", err)
	}
	t.Log("V123_ORIGINAL_CREATE_PASS")
	write("replace-started.json", map[string]bool{"one_use": true, "retain_backup": true, "non_atomic": true})
	r, err := w.ReplaceWithBackup(ctx, full, original.ID, "application/octet-stream", int64(len(newBytes)), bytes.NewReader(newBytes))
	if err != nil {
		t.Fatal("replacement stopped; retained all state, no re-POST", err)
	}
	// A fresh verified-TLS client is forbidden from POSTing. Comparison is
	// byte-for-byte against independent original/new fixture buffers.
	reader, err := New(source)
	if err != nil {
		t.Fatal(err)
	}
	ro := &v123Transport{next: reader.httpClient.Transport, readOnly: true}
	reader.httpClient.Transport = ro
	reader.uploadHTTPClient.Transport = &v123Transport{next: reader.uploadHTTPClient.Transport, readOnly: true}
	observer, err := NewSandboxWriterWithJournal(reader, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := observer.InspectReplacement(ctx, full)
	if err != nil || inspection.Phase != "complete" || !inspection.TargetMatchesNew || !inspection.BackupMatchesOld || inspection.CandidateMatchesNew || inspection.OriginalStillPresent {
		t.Fatal("fresh read-only inspection", inspection, err)
	}
	for _, item := range []struct {
		full string
		want []byte
	}{{full, newBytes}, {root + "/" + r.Backup.Name, old}} {
		e, e1 := reader.Find(ctx, item.full)
		if e1 != nil {
			t.Fatal("independent metadata read")
		}
		download, e1 := observer.c.downloadForReadback(ctx, item.full, e)
		if e1 != nil {
			t.Fatal("independent download")
		}
		p, e1 := io.ReadAll(io.LimitReader(download.Body, int64(len(item.want))+1))
		ce := download.Body.Close()
		if e1 != nil || ce != nil || !bytes.Equal(p, item.want) {
			t.Fatal("independent old/new bytes differ")
		}
	}
	if r.Backup.ID != original.ID || r.Current.ID == original.ID || upload.sessions.Load() != 2 || upload.files.Load() != 2 || api.renames.Load() != 2 || api.deletes.Load() != 0 {
		t.Fatal("unexpected identity or mutation counts")
	}
	if pending, e := w.journal.hasAnyPending(ctx); e != nil || pending {
		t.Fatal("pending reservations after verified success")
	}
	after := quota(reader)
	peak, _ := os.ReadFile("/sys/fs/cgroup/memory.peak")
	write("result.json", map[string]any{"old_and_new_independent_bytes": true, "backup_retained": true, "read_only_inspection": true, "non_atomic": true, "sessions": upload.sessions.Load(), "file_posts": upload.files.Load(), "rename_posts": api.renames.Load(), "delete_posts": api.deletes.Load(), "quota_before": before, "quota_after": after, "expected_stored_bytes": len(old) + len(newBytes), "memory_peak_bytes": string(peak)})
	t.Log("V123_REAL_REPLACEMENT_OLD_BACKUP_AND_NEW_TARGET_INDEPENDENT_BYTES_PASS_NO_DELETE")
}
