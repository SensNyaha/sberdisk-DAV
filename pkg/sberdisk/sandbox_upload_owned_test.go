package sberdisk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/testtemp"
)

func ownedUploadFixture(t *testing.T, collision bool) (*SandboxWriter, string, []byte, *atomic.Int32) {
	return ownedUploadFixtureWithOwner(t, collision, "")
}

func ownedUploadFixtureWithOwner(t *testing.T, collision bool, expectedOwner string) (*SandboxWriter, string, []byte, *atomic.Int32) {
	t.Helper()
	full := safeConcurrentTestRoot + "/owned.bin"
	data := []byte("private source with cookies/session/Authorization text; never persist these bytes")
	dir := testtemp.Dir(t)
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	j, err := openSandboxUploadJournal(safeConcurrentTestRoot, dir)
	if err != nil {
		t.Fatal(err)
	}
	var visible atomic.Bool
	posts := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/files" {
			entries := []Entry{}
			if visible.Load() {
				entries = append(entries, Entry{ID: 83, Name: path.Base(full), FilePath: path.Dir(full), Bytes: int64(len(data))})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": entries, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(entries)}})
			return
		}
		if r.Method != "POST" {
			w.WriteHeader(404)
			return
		}
		posts.Add(1)
		if expectedOwner != "" {
			pending, err := ReadSandboxPendingUpload(j.root, j.dir, full)
			if err != nil || pending.Version != 3 || pending.OwnerSHA256 != expectedOwner {
				t.Error("caller context was not durable before POST", err)
				w.WriteHeader(500)
				return
			}
		}
		switch r.URL.Path {
		case "/upload/multisessions":
			var spec struct{ Files []UploadFileSpec }
			if json.NewDecoder(r.Body).Decode(&spec) != nil || len(spec.Files) != 1 {
				t.Error("invalid upload session")
				w.WriteHeader(400)
				return
			}
			f := spec.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"owned-session","size":%d,"filePath":%q,"fileId":"83"}]}`, f.ID, f.Size, f.FilePath)
		case "/upload/file/owned-session":
			mr, e := r.MultipartReader()
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			part, e := mr.NextPart()
			if e != nil {
				t.Error(e)
				return
			}
			body, e := io.ReadAll(part)
			if e != nil || !bytes.Equal(body, data) {
				t.Error("source mismatch")
			}
			for {
				p, e := mr.NextPart()
				if e == io.EOF {
					break
				}
				if e != nil {
					t.Error(e)
					break
				}
				_, _ = io.Copy(io.Discard, p)
			}
			if collision {
				if e := os.Mkdir(j.ownedUploadPath(full, 83), 0700); e != nil {
					t.Error(e)
				}
			}
			visible.Store(true)
			fmt.Fprint(w, `{"message":"ok"}`)
		default:
			t.Errorf("unexpected mutation %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	return persistentMockWriter(t, server.URL, dir), full, data, posts
}

func TestOwnedUploadConfirmedProvenanceSurvivesRestart(t *testing.T) {
	w, full, data, posts := ownedUploadFixture(t, false)
	e, err := w.UploadOwned(context.Background(), full, "application/octet-stream", int64(len(data)), bytes.NewReader(data))
	if err != nil || e.ID != 83 || posts.Load() != 2 {
		t.Fatal("confirmed upload failed", err)
	}
	if _, err = os.Stat(w.journal.marker(full)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("success retained pending reservation", err)
	}
	r, err := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83)
	h := sha256.Sum256(data)
	if err != nil || r.FileBytes != int64(len(data)) || r.SourceSHA256 != hex.EncodeToString(h[:]) || r.PathDigest != w.journal.digest(full) {
		t.Fatal("owned receipt mismatch", err)
	}
	file := w.journal.ownedUploadPath(full, 83)
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(before, data) || bytes.Contains(before, []byte(w.root)) || bytes.Contains(before, []byte("owned-session")) || bytes.Contains(before, []byte("Authorization")) {
		t.Fatal("source/path/session leaked into receipt")
	}
	if st, err := os.Stat(file); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatal("receipt not private", err)
	}
	if _, err = w.UploadOwned(context.Background(), full, "application/octet-stream", int64(len(data)), forbiddenInputReader{}); err == nil || posts.Load() != 2 {
		t.Fatal("owned upload replaced existing object", err)
	}
	after, _ := os.ReadFile(file)
	if !bytes.Equal(before, after) {
		t.Fatal("existing origin was rewritten")
	}
	otherRoot := w.root + "_other"
	other, err := openSandboxUploadJournal(otherRoot, w.journal.dir)
	if err != nil {
		t.Fatal(err)
	}
	otherFull := otherRoot + "/owned.bin"
	if err = os.WriteFile(other.ownedUploadPath(otherFull, 83), before, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadSandboxOwnedUpload(otherRoot, w.journal.dir, otherFull, 83); err == nil {
		t.Fatal("copied receipt crossed sandbox ownership")
	}
	if _, err = ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 84); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrong ID adopted origin", err)
	}
	if _, err = ReadSandboxOwnedUpload(w.root, w.journal.dir, full+"-other", 83); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrong path adopted origin", err)
	}
	if _, err = ReadSandboxOwnedUpload(w.root, w.journal.dir, "/unrelated/owned.bin", 83); !errors.Is(err, ErrWriteContractUnverified) {
		t.Fatal("outside-root origin accepted", err)
	}
}

func TestOwnedByteUploadPreparesSourceBeforeSession(t *testing.T) {
	for _, loseSession := range []bool{false, true} {
		t.Run(fmt.Sprintf("loseSession=%t", loseSession), func(t *testing.T) {
			w, full, data, posts := ownedUploadFixture(t, false)
			wantSHA := fmt.Sprintf("%x", sha256.Sum256(data))
			transport := w.c.uploadHTTPClient.Transport
			markerPath := w.journal.marker(full)
			var original os.FileInfo
			w.c.uploadHTTPClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/upload/multisessions" {
					p, err := w.journal.info(full)
					if err != nil || p.Version != PendingUploadPrehashedVersion || p.SourceSHA256 != wantSHA || p.ExpectedSize != int64(len(data)) {
						t.Error("prepared source was not durable before session", err)
					}
					original, err = os.Stat(markerPath)
					if err != nil {
						t.Error("initial marker is missing", err)
					}
				}
				res, err := transport.RoundTrip(req)
				if err != nil {
					return nil, err
				}
				if req.URL.Path == "/upload/multisessions" && loseSession {
					res.Body.Close()
					return nil, io.ErrUnexpectedEOF
				}
				if req.URL.Path == "/upload/file/owned-session" {
					after, statErr := os.Stat(markerPath)
					if statErr != nil || original == nil || !os.SameFile(original, after) {
						t.Error("multipart replaced the durable digest marker", statErr)
					}
				}
				return res, nil
			})
			entry, err := w.UploadOwnedBytes(t.Context(), full, "application/octet-stream", data)
			if loseSession {
				if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 1 {
					t.Fatal("lost session was treated as confirmed or replayed", err)
				}
				p, readErr := w.journal.info(full)
				if readErr != nil || p.Version != PendingUploadPrehashedVersion || p.SourceSHA256 != wantSHA {
					t.Fatal("lost session dropped its prepared-source evidence", readErr)
				}
				if _, readErr = ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); !errors.Is(readErr, os.ErrNotExist) {
					t.Fatal("unknown session created an ownership receipt", readErr)
				}
				fresh := persistentMockWriter(t, w.c.endpoint, w.journal.dir)
				if _, err = fresh.UploadOwnedBytes(t.Context(), full, "application/octet-stream", data); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 1 {
					t.Fatal("fresh writer replayed the unknown session", err)
				}
				return
			}
			if err != nil || entry.ID != 83 || posts.Load() != 2 {
				t.Fatal("owned block upload failed", err)
			}
			receipt, err := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, entry.ID)
			if err != nil || receipt.Version != 1 || receipt.SourceSHA256 != wantSHA || receipt.FileBytes != int64(len(data)) {
				t.Fatal("confirmed receipt differs", err)
			}
			if _, err := w.journal.info(full); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("confirmed upload kept its pending marker", err)
			}
		})
	}
}

func TestPreparedMultipartDeadlineReportsRequestAndLastSourceRead(t *testing.T) {
	for _, readSource := range []bool{false, true} {
		t.Run(fmt.Sprintf("readSource=%t", readSource), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir := testtemp.Dir(t)
				if err := os.Chmod(dir, 0700); err != nil {
					t.Fatal(err)
				}
				writer := persistentMockWriter(t, "http://127.0.0.1:1", dir)
				full := safeConcurrentTestRoot + "/partial-block.bin"
				data := bytes.Repeat([]byte{0x3c}, 4<<20)
				writer.c.httpClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
					if r.Method != http.MethodGet || r.URL.Path != "/files" {
						t.Fatal("unexpected metadata call")
					}
					return trashReply(http.StatusOK, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
				})
				sessions, bodies := 0, 0
				writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
					defer r.Body.Close()
					switch r.URL.Path {
					case "/upload/multisessions":
						sessions++
						var request struct{ Files []UploadFileSpec }
						if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Files) != 1 {
							return nil, errors.New("invalid fixture session")
						}
						time.Sleep(40 * time.Second)
						file := request.Files[0]
						return trashReply(http.StatusOK, fmt.Sprintf(`{"sessions":[{"id":%d,"sessionId":"fixture-session","size":%d,"filePath":%q,"fileId":"83"}]}`, file.ID, file.Size, file.FilePath))
					case "/upload/file/fixture-session":
						bodies++
						if readSource {
							time.Sleep(5 * time.Second)
							parts, err := r.MultipartReader()
							if err != nil {
								return nil, err
							}
							part, err := parts.NextPart()
							if err != nil {
								return nil, err
							}
							if _, err := io.CopyN(io.Discard, part, 1); err != nil {
								return nil, err
							}
						}
						<-r.Context().Done()
						return nil, r.Context().Err()
					default:
						return nil, errors.New("unexpected fixture POST")
					}
				})
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				_, err := writer.UploadOwnedBytes(ctx, full, "application/octet-stream", data)
				var transport *UploadTransportError
				var progress *MultipartSourceProgress
				if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.Is(err, context.DeadlineExceeded) ||
					!errors.As(err, &transport) || transport.Stage != "multipart" || !errors.As(err, &progress) {
					t.Fatal("lost multipart deadline or quarantine", err)
				}
				elapsed, observed := transport.RequestElapsed()
				budget, bounded := transport.StartDeadlineBudget()
				age, read := progress.SourceProgressAge()
				if !observed || !bounded || elapsed != 20*time.Second || budget != elapsed || read != readSource ||
					read && (age != 15*time.Second || progress.ReadBytes <= 0 || progress.ReadBytes >= int64(len(data))) ||
					!read && (age != 0 || progress.ReadBytes != 0) {
					t.Fatal("incorrect request timing or local progress", elapsed, budget, age, progress)
				}
				marker, err := ReadSandboxPendingUpload(writer.root, writer.journal.dir, full)
				if err != nil || marker.MultipartAcknowledged || marker.Version != PendingUploadPrehashedVersion ||
					marker.SourceSHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
					t.Fatal("unexpected prepared intent", marker, err)
				}
				if _, err := writer.UploadOwnedBytes(t.Context(), full, "application/octet-stream", data); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || sessions != 1 || bodies != 1 {
					t.Fatal("uncertain POST was replayed", err, sessions, bodies)
				}
			})
		})
	}
}

func TestOwnedReceiptNeverReleasesPendingQuarantine(t *testing.T) {
	dir := testtemp.Dir(t)
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	j, err := openSandboxUploadJournal(safeConcurrentTestRoot, dir)
	if err != nil {
		t.Fatal(err)
	}
	full := safeConcurrentTestRoot + "/receipt-before-release.bin"
	if err = j.acquire(full, 4); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte("DATA"))
	if err = j.setSourceChecksum(full, hex.EncodeToString(h[:])); err != nil {
		t.Fatal(err)
	}
	if err = j.recordOwnedUpload(full, 91, 4); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(j.marker(full))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ReadSandboxOwnedUpload(j.root, dir, full, 91); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(j.marker(full))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("ownership inspection modified quarantine", err)
	}
	w := &SandboxWriter{root: j.root, journal: j}
	if err = w.CheckCleanupReady(context.Background()); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("owned receipt granted cleanup over pending operation", err)
	}
}

func TestOwnedUploadReceiptFailureRetainsUnknownOutcomeNoReplay(t *testing.T) {
	w, full, data, posts := ownedUploadFixture(t, true)
	_, err := w.UploadOwned(context.Background(), full, "application/octet-stream", int64(len(data)), bytes.NewReader(data))
	var failure *UploadProtocolError
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 ||
		!errors.As(err, &failure) || failure.Stage != "ownership_receipt" || failure.Kind != "local_io" {
		t.Fatal("receipt failure lost uncertainty", err)
	}
	pending, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
	if err != nil || !validPendingDigest(pending.SourceSHA256) {
		t.Fatal("durable pending/source SHA lost", err)
	}
	w2 := persistentMockWriter(t, w.c.endpoint, w.journal.dir)
	if _, err = w2.UploadOwned(context.Background(), full, "application/octet-stream", int64(len(data)), forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
		t.Fatal("new writer retried receipt-failed upload", err)
	}
	if _, err = ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); err == nil {
		t.Fatal("receipt directory accepted")
	}
}

func TestOwnedUploadAfterMultipartIdentifiesVisibilityFailure(t *testing.T) {
	w, full, data, posts := ownedUploadFixture(t, false)
	transport := w.c.httpClient.Transport
	visibilityGETs := 0
	w.c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet && req.URL.Path == "/files" && posts.Load() == 2 {
			visibilityGETs++
			pending, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
			if err != nil || !pending.MultipartAcknowledged {
				t.Fatal("multipart acknowledgment was not durable before visibility lookup", err)
			}
			return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		}
		return transport.RoundTrip(req)
	})
	_, err := w.UploadOwned(t.Context(), full, "application/octet-stream", int64(len(data)), bytes.NewReader(data))
	var failure *UploadProtocolError
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !IsStatus(err, http.StatusForbidden) ||
		!errors.As(err, &failure) || failure.Stage != "visibility" || failure.Kind != "metadata" ||
		posts.Load() != 2 || visibilityGETs != 1 {
		t.Fatal("post-multipart metadata failure lost stage or quarantine", err)
	}
	h := sha256.Sum256(data)
	pending, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
	if err != nil || pending.SourceSHA256 != hex.EncodeToString(h[:]) || !pending.MultipartAcknowledged {
		t.Fatal("readback failure changed the pending source proof", err)
	}
	if _, err = ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("readback failure produced a confirmed receipt", err)
	}
	if _, err = w.UploadOwned(t.Context(), full, "application/octet-stream", int64(len(data)), forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
		t.Fatal("visibility failure admitted a second mutation", err)
	}
}

func TestAcknowledgedUploadVisibilityPolls(t *testing.T) {
	for _, tc := range []struct {
		name         string
		acknowledged bool
		visibleAfter time.Duration
		timeout      time.Duration
		wantPolls    int
		wantElapsed  time.Duration
		wantErr      error
	}{
		{"late visibility", true, 9 * time.Second, time.Minute, 7, 12800 * time.Millisecond, nil},
		{"visible after VPS failure window", true, 90 * time.Second, 3 * time.Minute, 11, 97600 * time.Millisecond, nil},
		{"still absent", true, time.Hour, 3 * time.Minute, 12, 121600 * time.Millisecond, errMutationNotVisible},
		{"caller deadline", true, time.Hour, 5 * time.Second, 5, 5 * time.Second, context.DeadlineExceeded},
		{"deadline during longer pause", true, time.Hour, 70 * time.Second, 9, 70 * time.Second, context.DeadlineExceeded},
		{"ordinary mutation", false, 9 * time.Second, time.Minute, 12, 4400 * time.Millisecond, errMutationNotVisible},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), tc.timeout)
				defer cancel()
				start := time.Now()
				polls := 0
				entry, err := awaitMutationVisibility(ctx, "/fixture/data", true, func(ctx context.Context, _ string) (Entry, error) {
					if ctx.Err() != nil {
						t.Fatal("lookup after caller cancellation")
					}
					polls++
					if time.Since(start) >= tc.visibleAfter {
						return Entry{ID: 83}, nil
					}
					return Entry{}, &APIError{Operation: "find", StatusCode: http.StatusNotFound}
				}, tc.acknowledged)
				if !errors.Is(err, tc.wantErr) || polls != tc.wantPolls ||
					time.Since(start) != tc.wantElapsed || err == nil && entry.ID != 83 {
					t.Fatal("visibility disposition or poll budget differs", entry.ID, polls, time.Since(start), err)
				}
			})
		})
	}
}

func TestOwnedUploadConfirmsLateVisibilityWithoutRepeatingPOST(t *testing.T) {
	w, full, data, posts := ownedUploadFixture(t, false)
	transport := w.c.httpClient.Transport
	var firstLookup time.Time
	visibilityGETs := 0
	w.c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.URL.Path != "/files" || posts.Load() != 2 {
			return transport.RoundTrip(req)
		}
		visibilityGETs++
		pending, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
		if err != nil || !pending.MultipartAcknowledged {
			t.Fatal("late observation lacks a durable acknowledgment", err)
		}
		if firstLookup.IsZero() {
			firstLookup = time.Now()
		}
		if time.Since(firstLookup) < 6*time.Second {
			return trashReply(http.StatusOK, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
		}
		return transport.RoundTrip(req)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	entry, err := w.UploadOwnedBytes(ctx, full, "application/octet-stream", data)
	receipt, receiptErr := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83)
	_, pendingErr := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
	sum := sha256.Sum256(data)
	if err != nil || entry.ID != 83 || posts.Load() != 2 || visibilityGETs > 12 ||
		receiptErr != nil || receipt.SourceSHA256 != hex.EncodeToString(sum[:]) || !errors.Is(pendingErr, os.ErrNotExist) {
		t.Fatal("late visibility failed to settle the exact original upload", posts.Load(), visibilityGETs, err, receiptErr, pendingErr)
	}
}

func TestOwnedUploadReobservesTruncatedVisibilityBody(t *testing.T) {
	for _, name := range []string{"recovers", "persistent"} {
		t.Run(name, func(t *testing.T) {
			w, full, data, posts := ownedUploadFixture(t, false)
			transport := w.c.httpClient.Transport
			visibilityGETs := 0
			w.c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
				if req.Method == http.MethodGet && req.URL.Path == "/files" && posts.Load() == 2 {
					if req.URL.Query().Get("page") != "1" {
						t.Fatal("visibility check did not start at page one")
					}
					visibilityGETs++
					if visibilityGETs == 1 || name == "persistent" {
						return trashReply(http.StatusOK, `{"data":[`)
					}
				}
				return transport.RoundTrip(req)
			})

			entry, err := w.UploadOwned(t.Context(), full, "application/octet-stream", int64(len(data)), bytes.NewReader(data))
			if posts.Load() != 2 || visibilityGETs != 2 {
				t.Fatal("expected one session, one multipart and two observations", posts.Load(), visibilityGETs, err)
			}
			receipt, receiptErr := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83)
			pending, pendingErr := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
			sum := sha256.Sum256(data)
			sha := hex.EncodeToString(sum[:])
			if name == "recovers" {
				if err != nil || entry.ID != 83 || receiptErr != nil || receipt.SourceSHA256 != sha || !errors.Is(pendingErr, os.ErrNotExist) {
					t.Fatal("complete visibility proof did not settle ownership", entry.ID, receiptErr, pendingErr, err)
				}
				return
			}
			var protocol *UploadProtocolError
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &protocol) ||
				protocol.Stage != "visibility" || protocol.Kind != "unexpected_eof" || !errors.Is(receiptErr, os.ErrNotExist) ||
				pendingErr != nil || !pending.MultipartAcknowledged || pending.SourceSHA256 != sha {
				t.Fatal("persistent truncation changed the pending proof", receiptErr, pendingErr, err)
			}
			if _, err := w.UploadOwned(t.Context(), full, "application/octet-stream", int64(len(data)), forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
				t.Fatal("pending visibility failure admitted a new upload", err)
			}
		})
	}
}

func TestPreparedUploadOnlyRecordsCompleteMultipartAcknowledgment(t *testing.T) {
	for _, tc := range []struct {
		name    string
		trailer io.Reader
		wantAck bool
	}{
		{"complete", strings.NewReader("\n"), true},
		{"truncated_after_json", iotest.ErrReader(io.ErrUnexpectedEOF), false},
		{"extra_json", strings.NewReader(` {}`), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, full, data, posts := ownedUploadFixture(t, false)
			upload := w.c.uploadHTTPClient.Transport
			w.c.uploadHTTPClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
				res, err := upload.RoundTrip(req)
				if err != nil || !strings.HasPrefix(req.URL.Path, "/upload/file/") {
					return res, err
				}
				pending, readErr := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
				if readErr != nil || pending.Version != PendingUploadPrehashedVersion || pending.MultipartAcknowledged {
					t.Fatal("partial response became an acknowledgment", readErr)
				}
				_ = res.Body.Close()
				res.ContentLength = -1
				res.Body = io.NopCloser(io.MultiReader(strings.NewReader(`{"message":"ok"}`), tc.trailer))
				return res, nil
			})
			api := w.c.httpClient.Transport
			visibility := 0
			w.c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
				if req.Method == http.MethodGet && req.URL.Path == "/files" && posts.Load() == 2 {
					visibility++
					return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader("{}"))}, nil
				}
				return api.RoundTrip(req)
			})
			_, err := w.UploadOwnedBytes(t.Context(), full, "application/octet-stream", data)
			var protocol *UploadProtocolError
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &protocol) || posts.Load() != 2 {
				t.Fatal("unexpected multipart result", posts.Load(), err)
			}
			if tc.wantAck && (protocol.Stage != "visibility" || visibility != 1) ||
				!tc.wantAck && (protocol.Stage != "multipart_response" || protocol.Kind != "json" || visibility != 0) {
				t.Fatal("incorrect acknowledgment boundary", protocol, visibility)
			}
			pending, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
			sum := sha256.Sum256(data)
			if err != nil || pending.MultipartAcknowledged != tc.wantAck || pending.SourceSHA256 != hex.EncodeToString(sum[:]) {
				t.Fatal("pending result differs", pending, err)
			}
			if _, err := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("acknowledgment alone created ownership", err)
			}
			if _, err := w.UploadOwnedBytes(t.Context(), full, "application/octet-stream", data); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
				t.Fatal("acknowledgment alone allowed replay", err)
			}
		})
	}
}

func TestOwnedUploadRestartsInconsistentVisibilityListingWithoutRepeatingPOST(t *testing.T) {
	for _, tc := range []struct {
		name        string
		wantVisible bool
	}{
		{"transient", true},
		{"persistent", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, full, data, posts := ownedUploadFixture(t, false)
			transport := w.c.httpClient.Transport
			var pages strings.Builder
			w.c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.Path != "/files" || posts.Load() != 2 {
					return transport.RoundTrip(req)
				}
				page := req.URL.Query().Get("page")
				pages.WriteString(page)
				entry := Entry{ID: 10, Name: "unrelated.bin", Bytes: 16}
				meta := ListMeta{CurrentPage: 1, LastPage: 2, Total: 101}
				switch {
				case page == "2":
					meta.CurrentPage, meta.Total = 2, 102
				case page != "1":
					t.Fatal("visibility read tried an unexpected page", page)
				case tc.wantVisible && pages.Len() == 3:
					entry = Entry{ID: 83, Name: path.Base(full), FilePath: path.Dir(full), Bytes: int64(len(data))}
				}
				raw, err := json.Marshal(ListResponse{Data: []Entry{entry}, Meta: meta})
				if err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw))}, nil
			})
			entry, err := w.UploadOwned(t.Context(), full, "application/octet-stream", int64(len(data)), bytes.NewReader(data))
			if posts.Load() != 2 {
				t.Fatal("visibility polling sent a duplicate upload request", posts.Load())
			}
			if tc.wantVisible {
				if err != nil || entry.ID != 83 || pages.String() != "121" {
					t.Fatal("visibility did not restart from page one", pages.String(), err)
				}
				if _, err := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); err != nil {
					t.Fatal("confirmed upload lacks an ownership receipt", err)
				}
				if _, err := os.Stat(w.journal.marker(full)); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("confirmed upload did not retire the pending marker", err)
				}
				return
			}
			var failure *UploadProtocolError
			if !errors.Is(err, ErrInvalidPagination) || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) ||
				!errors.As(err, &failure) || failure.Stage != "visibility" || failure.Kind != "pagination" ||
				pages.String() != strings.Repeat("12", 12) {
				t.Fatal("persistent list inconsistency did not retain the bounded visibility failure", pages.String(), err)
			}
			sum := sha256.Sum256(data)
			pending, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
			if err != nil || pending.SourceSHA256 != hex.EncodeToString(sum[:]) {
				t.Fatal("persistent list inconsistency changed the pending source proof", err)
			}
			if _, err := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("persistent list inconsistency created an ownership receipt", err)
			}
			if _, err := w.UploadOwned(t.Context(), full, "application/octet-stream", int64(len(data)), forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
				t.Fatal("pending visibility failure admitted a new upload", err)
			}
		})
	}
}

func TestOwnedUploadVisibilityStopsAtExactMatch(t *testing.T) {
	for _, matchPage := range []int{1, 2} {
		t.Run(fmt.Sprint(matchPage), func(t *testing.T) {
			w, full, data, posts := ownedUploadFixture(t, false)
			transport := w.c.httpClient.Transport
			var listed []string
			w.c.httpClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.Path != "/files" || posts.Load() != 2 {
					return transport.RoundTrip(req)
				}
				page := req.URL.Query().Get("page")
				listed = append(listed, page)
				if page != "1" && page != "2" || page == "2" && matchPage == 1 {
					return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader("{}"))}, nil
				}
				entry := Entry{ID: 10, Name: "unrelated.bin", Bytes: 16}
				if page == fmt.Sprint(matchPage) {
					entry = Entry{ID: 83, Name: path.Base(full), FilePath: path.Dir(full), Bytes: int64(len(data))}
				}
				raw, err := json.Marshal(ListResponse{Data: []Entry{entry}, Meta: ListMeta{
					CurrentPage: len(listed), LastPage: 3, Total: 201,
				}})
				if err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw))}, nil
			})
			entry, err := w.UploadOwned(t.Context(), full, "application/octet-stream", int64(len(data)), bytes.NewReader(data))
			if err != nil || entry.ID != 83 || posts.Load() != 2 || len(listed) != matchPage {
				t.Fatalf("confirmed upload did not stop at the exact match: pages=%v posts=%d err=%v", listed, posts.Load(), err)
			}
			if _, err := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); err != nil {
				t.Fatal("confirmed upload lacks a durable ownership receipt", err)
			}
			if _, err := os.Stat(w.journal.marker(full)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("confirmed upload did not retire its marker", err)
			}
		})
	}
}

func TestOwnedUploadRequiresJournalBeforeAnyRequest(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(500) }))
	defer s.Close()
	w := offlineUploadWriter(t, s.URL)
	_, err := w.UploadOwned(context.Background(), safeConcurrentTestRoot+"/owned.bin", "application/octet-stream", 4, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadJournalRequired) || calls.Load() != 0 {
		t.Fatal("unbound owned upload consumed input/network", err)
	}
}

func TestOwnedUploadReaderRejectsCorruptionAndForeignBinding(t *testing.T) {
	for _, kind := range []string{"truncated", "unknown-field", "extra-json", "id", "size", "checksum", "digest", "time", "symlink", "permissions"} {
		t.Run(kind, func(t *testing.T) {
			if runtime.GOOS == "windows" && (kind == "permissions" || kind == "symlink") {
				t.Skip("Unix filesystem proof")
			}
			w, full, data, _ := ownedUploadFixture(t, false)
			if _, err := w.UploadOwned(context.Background(), full, "application/octet-stream", int64(len(data)), bytes.NewReader(data)); err != nil {
				t.Fatal(err)
			}
			file := w.journal.ownedUploadPath(full, 83)
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if json.Unmarshal(b, &fields) != nil {
				t.Fatal("receipt fixture")
			}
			switch kind {
			case "truncated":
				b = []byte(`{"version":1`)
			case "extra-json":
				b = append(b, []byte(`{}`)...)
			case "unknown-field":
				fields["url"] = "must-refuse"
			case "id":
				fields["fileId"] = float64(84)
			case "size":
				fields["fileBytes"] = float64(-1)
			case "checksum":
				fields["sourceSha256"] = "not-a-digest"
			case "digest":
				fields["pathDigest"] = strings.Repeat("f", 64)
			case "time":
				fields["createdAt"] = "0001-01-01T00:00:00Z"
			case "symlink":
				copy := filepath.Join(w.journal.dir, "copied-receipt")
				if err = os.WriteFile(copy, b, 0600); err != nil {
					t.Fatal(err)
				}
				if err = os.Remove(file); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(copy, file); err != nil {
					t.Fatal(err)
				}
			case "permissions":
				if err = os.Chmod(file, 0644); err != nil {
					t.Fatal(err)
				}
			}
			if kind != "truncated" && kind != "extra-json" && kind != "symlink" && kind != "permissions" {
				b, err = json.Marshal(fields)
				if err != nil {
					t.Fatal(err)
				}
			}
			if kind != "symlink" && kind != "permissions" {
				if err = os.WriteFile(file, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); err == nil {
				t.Fatal("invalid provenance accepted", kind)
			}
		})
	}
}
