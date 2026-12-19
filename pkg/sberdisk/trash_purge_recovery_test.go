package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"
)

type ownedPurgeFixture struct {
	c               *Client
	w               *SandboxWriter
	root, full, dir string
	active, trash   *Entry
	posts           int
	apply           bool
	status          int
	onTrashRead     func()
}

func newOwnedPurgeFixture(t *testing.T) *ownedPurgeFixture {
	t.Helper()
	f := &ownedPurgeFixture{root: "/_go_sberdisk_rwtest_purgerecovery", dir: t.TempDir(), apply: true, status: 200}
	if os.Chmod(f.dir, 0700) != nil {
		t.Fatal("private fixture")
	}
	f.full = f.root + "/chunkfs/owner/block-000000000000-gen-00000000000000000001"
	f.trash = &Entry{ID: 701, Name: path.Base(f.full), FilePath: "/", Bytes: 4096}
	f.c = &Client{endpoint: APIEndpoint, uploadEndpoint: UploadAPIEndpoint, source: trashTestCredentials{}}
	f.c.httpClient = &http.Client{Transport: trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "apigw.sberdisk.ru" {
			t.Fatal("unexpected provider host")
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/files":
			entries := []Entry{}
			entry := f.active
			if r.URL.Query().Get("filesGroups[]") == "Trash" {
				entry = f.trash
			}
			if entry != nil {
				entries = append(entries, *entry)
			}
			b, _ := json.Marshal(map[string]any{"data": entries, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(entries)}})
			if r.URL.Query().Get("filesGroups[]") == "Trash" && f.onTrashRead != nil {
				f.onTrashRead()
			}
			return trashReply(200, string(b))
		case r.Method == "POST" && r.URL.Path == "/trash/files/delete":
			f.posts++
			var body struct {
				IDs []string `json:"fileIds"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.IDs) != 1 || body.IDs[0] != strconv.FormatInt(701, 10) {
				t.Fatal("purge escaped the single reviewed ID")
			}
			if _, err := ReadSandboxPendingUpload(f.root, f.dir, f.full); err == nil {
				t.Fatal("purge reused the source-upload marker")
			}
			if f.w.journal.readPurgeRecord(f.full, 701, 4096, "attempted") != nil {
				t.Fatal("POST preceded immutable attempted receipt")
			}
			pending, err := f.w.journal.info(ownedPurgeIntent(f.full, 701))
			if err != nil || pending.ExpectedSize != 4096 || pending.Version != 2 {
				t.Fatal("POST preceded durable exact pending intent")
			}
			if f.apply {
				f.trash = nil
			}
			return trashReply(f.status, `{}`)
		default:
			t.Fatal("unexpected route/method; account-wide trash is forbidden")
		}
		return trashReply(500, `{}`)
	})}
	var err error
	f.w, err = NewSandboxWriterWithJournal(f.c, f.root, f.dir)
	if err != nil || f.w.journal.recordSoftDelete(f.full, 701, 4096) != nil {
		t.Fatal("owned fixture unavailable")
	}
	return f
}

type accountOwnedPurgeFixture struct {
	c               *Client
	w               *SandboxWriter
	root, full, dir string
	trash           *Entry
	posts           int
	apply           bool
	status          int
}

func newAccountOwnedPurgeFixture(t *testing.T) *accountOwnedPurgeFixture {
	t.Helper()
	f := &accountOwnedPurgeFixture{
		root:   "/_go_sberdisk_rwtest_accountpurge",
		dir:    t.TempDir(),
		apply:  true,
		status: http.StatusOK,
	}
	if os.Chmod(f.dir, 0700) != nil {
		t.Fatal("private account fixture")
	}
	f.full = f.root + "/output.bin"
	f.trash = &Entry{ID: 1701, Name: path.Base(f.full), FilePath: "/", Bytes: 4096}
	f.c = &Client{endpoint: APIEndpoint, uploadEndpoint: UploadAPIEndpoint, source: trashTestCredentials{}}
	f.c.httpClient = &http.Client{Transport: trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "apigw.sberdisk.ru" {
			t.Fatal("unexpected provider host")
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/files":
			entries := []Entry{}
			if r.URL.Query().Get("filesGroups[]") == "Trash" && f.trash != nil {
				entries = append(entries, *f.trash)
			}
			b, _ := json.Marshal(map[string]any{"data": entries, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(entries)}})
			return trashReply(http.StatusOK, string(b))
		case r.Method == http.MethodPost && r.URL.Path == trashPurgeRoute:
			f.posts++
			data, err := io.ReadAll(r.Body)
			if err != nil || string(data) != `{"fileIds":["1701"]}` {
				t.Fatal("account purge escaped the single exact ID")
			}
			if f.w.journal.readPurgeRecord(f.full, 1701, 4096, "attempted") != nil {
				t.Fatal("account POST preceded attempted receipt")
			}
			pending, err := f.w.journal.info(ownedPurgeIntent(f.full, 1701))
			if err != nil || pending.ExpectedSize != 4096 || pending.Version != 2 {
				t.Fatal("account POST preceded exact durable pending intent")
			}
			if f.apply {
				f.trash = nil
			}
			return trashReply(f.status, `{}`)
		default:
			t.Fatal("unexpected route/method; account-wide Trash is forbidden")
		}
		return trashReply(http.StatusInternalServerError, `{}`)
	})}
	var err error
	f.w, err = NewAccountWriterWithJournal(f.c, true, f.dir)
	if err != nil || f.w.journal.recordSoftDelete(f.full, 1701, 4096) != nil {
		t.Fatal("account-root owned fixture unavailable")
	}
	return f
}

func TestAccountOwnedPurgeUsesAccountReceiptAndExactSandbox(t *testing.T) {
	f := newAccountOwnedPurgeFixture(t)
	ctx := context.Background()
	if err := f.w.PurgeAccountTrashedOwned(ctx, f.root+"_other", f.full, 1701, 4096, true); !errors.Is(err, ErrWriteContractUnverified) || f.posts != 0 {
		t.Fatal("account purge escaped its exact disposable root", err)
	}
	obs, err := f.c.InspectAccountOwnedTrashPurge(ctx, f.root, f.dir, f.full, 1701, 4096)
	if err != nil || !obs.ExpectedInTrash || obs.ExpectedStillActive || obs.AttemptRecorded || f.posts != 0 {
		t.Fatal("account-root GET preflight", err)
	}
	if err := f.w.PurgeAccountTrashedOwned(ctx, f.root, f.full, 1701, 4096, true); err != nil || f.posts != 1 || f.trash != nil {
		t.Fatal("exact account-root purge", err)
	}
	obs, err = f.c.RecoverAccountOwnedTrashPurge(ctx, f.root, f.dir, f.full, 1701, 4096)
	if err != nil || !obs.ExpectedAbsent || !obs.CompletionRecorded || obs.PendingRecorded || f.posts != 1 {
		t.Fatal("GET-only account purge completion", err)
	}
	if err := f.w.PurgeAccountTrashedOwned(ctx, f.root, f.full, 1701, 4096, true); err != nil || f.posts != 1 {
		t.Fatal("completed account purge was not idempotent", err)
	}
}

func TestAccountOwnedPurgeUnknownOutcomeNeverResends(t *testing.T) {
	f := newAccountOwnedPurgeFixture(t)
	f.apply = false
	f.status = http.StatusServiceUnavailable
	ctx := context.Background()
	if err := f.w.PurgeAccountTrashedOwned(ctx, f.root, f.full, 1701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
		t.Fatal("account purge did not quarantine uncertain response", err)
	}
	if err := f.w.PurgeAccountTrashedOwned(ctx, f.root, f.full, 1701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
		t.Fatal("account purge retried the unknown POST", err)
	}
	obs, err := f.c.InspectAccountOwnedTrashPurge(ctx, f.root, f.dir, f.full, 1701, 4096)
	if err != nil || !obs.ExpectedInTrash || !obs.AttemptRecorded || !obs.PendingRecorded || obs.CompletionRecorded || f.posts != 1 {
		t.Fatal("account GET-only observation lost exact quarantine", err)
	}
}

func TestOwnedPurgeLostResponseWriterFreeRecoveryNeverResends(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(strconv.FormatBool(applied), func(t *testing.T) {
			f := newOwnedPurgeFixture(t)
			f.apply, f.status = applied, 503
			ctx := context.Background()
			if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatal(err)
			}
			w, err := NewSandboxWriterWithJournal(f.c, f.root, f.dir)
			if err != nil {
				t.Fatal(err)
			}
			if err = w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
				t.Fatal("restart replayed purge", err)
			}
			intent := f.w.journal.marker(ownedPurgeIntent(f.full, 701))
			before, _ := os.ReadFile(intent)
			obs, err := f.c.InspectOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
			after, _ := os.ReadFile(intent)
			if err != nil || !obs.AttemptRecorded || !obs.PendingRecorded || obs.CompletionRecorded || obs.ExpectedAbsent != applied || string(before) != string(after) {
				t.Fatal("read-only observation changed or fabricated evidence", err)
			}
			obs, err = f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
			if applied {
				if err != nil || !obs.CompletionRecorded || obs.PendingRecorded {
					t.Fatal("GET-only applied recovery", err)
				}
				if w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true) != nil {
					t.Fatal("completed receipt not idempotent")
				}
			} else {
				if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !obs.ExpectedInTrash {
					t.Fatal("unapplied outcome falsely recovered", err)
				}
				if _, err := os.Stat(intent); err != nil {
					t.Fatal("pending evidence removed", err)
				}
			}
			if f.posts != 1 {
				t.Fatal("recovery sent POST")
			}
		})
	}
}

func TestOwnedPurgeResponseReadFailureReportsSafeCauseWithoutReplay(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	base := f.c.httpClient.Transport
	f.c.httpClient.Transport = trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		res, err := base.RoundTrip(r)
		if err == nil && r.Method == http.MethodPost {
			_ = res.Body.Close()
			res.Body = io.NopCloser(iotest.ErrReader(errors.Join(io.ErrUnexpectedEOF, errors.New("private response URL"))))
		}
		return res, err
	})
	err := f.w.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true)
	var transport *UploadTransportError
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !errors.As(err, &transport) ||
		transport.Stage != "trash_purge_response" || transport.Kind != "unexpected_eof" ||
		strings.Contains(err.Error(), "private response URL") || f.posts != 1 {
		t.Fatal("response failure lost safe diagnostics or changed mutation count")
	}
	obs, err := f.c.InspectOwnedTrashPurge(t.Context(), f.root, f.dir, f.full, 701, 4096)
	if err != nil || !obs.AttemptRecorded || !obs.PendingRecorded || !obs.ExpectedAbsent || obs.CompletionRecorded {
		t.Fatal("response failure lost exact quarantine")
	}
	if err = f.w.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
		t.Fatal("purge replayed the unknown request")
	}
}

func TestOwnedPurgeLostResponseUsesFreshTLSWithoutReplay(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		t.Run(strconv.FormatBool(http2), func(t *testing.T) {
			f := newOwnedPurgeFixture(t)
			var posts, metadataDials, purgeDials atomic.Int32
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Host != "apigw.sberdisk.ru" || r.TLS == nil || (r.ProtoMajor == 2) != http2 {
					t.Errorf("purge test used protocol %s and TLS=%t", r.Proto, r.TLS != nil)
				}
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/files":
					entries := []Entry{}
					if r.URL.Query().Get("filesGroups[]") == "Trash" && posts.Load() == 0 {
						entries = append(entries, Entry{ID: 701, Name: path.Base(f.full), FilePath: "/", Bytes: 4096})
					}
					_ = json.NewEncoder(w).Encode(ListResponse{Data: entries, Meta: ListMeta{
						CurrentPage: 1, LastPage: 1, Total: len(entries),
					}})
				case r.Method == http.MethodPost && r.URL.Path == trashPurgeRoute:
					if data, err := io.ReadAll(r.Body); err != nil || string(data) != `{"fileIds":["701"]}` {
						t.Error("unexpected permanent-delete target")
					}
					posts.Add(1)
					// Apply the effect but terminate the response before headers.
					panic(http.ErrAbortHandler)
				default:
					t.Error("unexpected method or route")
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			server.EnableHTTP2 = http2
			server.StartTLS()
			defer server.Close()
			client, err := New(trashTestCredentials{})
			if err != nil {
				t.Fatal(err)
			}
			loopback := func(configured *http.Client, calls *atomic.Int32) *http.Transport {
				transport := server.Client().Transport.(*http.Transport).Clone()
				transport.Proxy = nil
				transport.TLSClientConfig.ServerName = "example.com"
				transport.DisableKeepAlives = configured.Transport.(*http.Transport).DisableKeepAlives
				transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
					if address != "apigw.sberdisk.ru:443" {
						return nil, errors.New("test refuses external destination")
					}
					calls.Add(1)
					return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, server.Listener.Addr().String())
				}
				t.Cleanup(transport.CloseIdleConnections)
				return transport
			}
			client.httpClient.Transport = loopback(client.httpClient, &metadataDials)
			fresh := loopback(client.freshHTTPClient, &purgeDials)
			client.freshHTTPClient.Transport = trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.GetBody != nil || r.Method != http.MethodPost || r.URL.Path != trashPurgeRoute {
					t.Error("purge request is rewindable or escaped its exact route")
				}
				return fresh.RoundTrip(r)
			})
			writer, err := NewSandboxWriterWithJournal(client, f.root, f.dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := writer.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatal("lost response did not retain the unknown outcome")
			}
			if posts.Load() != 1 || purgeDials.Load() != 1 || metadataDials.Load() != 1 {
				t.Fatalf("unexpected TLS or POST counts: metadata=%d purge=%d posts=%d",
					metadataDials.Load(), purgeDials.Load(), posts.Load())
			}
			if err := writer.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatal("same writer retried a quarantined purge")
			}
			proof, err := client.RecoverOwnedTrashPurge(t.Context(), f.root, f.dir, f.full, 701, 4096)
			if err != nil || !proof.ExpectedAbsent || !proof.CompletionRecorded || proof.PendingRecorded || posts.Load() != 1 {
				t.Fatal("GET recovery did not confirm the single effect")
			}
		})
	}
}

func TestUntouchedPurgeBatchRejectsUncertainAttemptBeforeGET(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	f.status = http.StatusServiceUnavailable
	if err := f.w.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("expected uncertain purge", err)
	}
	calls := 0
	f.c.httpClient.Transport = trashTestRoundTrip(func(_ *http.Request) (*http.Response, error) {
		calls++
		return trashReply(http.StatusForbidden, "{}")
	})
	result, err := f.c.InspectUntouchedTrashPurgeBatch(t.Context(), f.root, f.dir, []OwnedSoftDeleteTarget{
		{FullPath: f.full, ID: 701, Size: 4096},
	})
	if result != nil || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || calls != 0 || f.posts != 1 {
		t.Fatal("untouched batch admitted a previously attempted purge", err)
	}
}

func TestConfirmedPurgeBatchRequiresCompletedReceiptBeforeGET(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	f.status = http.StatusServiceUnavailable
	if err := f.w.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("expected uncertain purge", err)
	}
	calls := 0
	f.c.httpClient.Transport = trashTestRoundTrip(func(_ *http.Request) (*http.Response, error) {
		calls++
		return trashReply(http.StatusForbidden, "{}")
	})
	result, err := f.c.InspectConfirmedTrashPurgeBatch(t.Context(), f.root, f.dir, []OwnedSoftDeleteTarget{
		{FullPath: f.full, ID: 701, Size: 4096},
	})
	if result != nil || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || calls != 0 || f.posts != 1 {
		t.Fatal("confirmed batch admitted a missing completion receipt", err)
	}
}

func TestConfirmedPurgeBatchRejectsReappearanceAndKeepsPathReuse(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	ctx := t.Context()
	if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal(err)
	}
	targets := []OwnedSoftDeleteTarget{{FullPath: f.full, ID: 701, Size: 4096}}
	replacement := &Entry{ID: 999, Bytes: 17, Name: path.Base(f.full), FilePath: path.Dir(f.full)}
	f.active = replacement
	result, err := f.c.InspectConfirmedTrashPurgeBatch(ctx, f.root, f.dir, targets)
	if err != nil || len(result) != 1 || !result[0].ExpectedAbsent || !result[0].PathReused ||
		!result[0].CompletionRecorded || result[0].PendingRecorded {
		t.Fatal("completed batch lost a provider or journal proof", err)
	}
	original := &Entry{ID: 701, Bytes: 4096, Name: path.Base(f.full), FilePath: "/"}
	f.trash = original
	if result, err = f.c.InspectConfirmedTrashPurgeBatch(ctx, f.root, f.dir, targets); result != nil || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("completed batch accepted original ID in Trash", err)
	}
	f.trash = nil
	f.onTrashRead = func() { f.active = original }
	if result, err = f.c.InspectConfirmedTrashPurgeBatch(ctx, f.root, f.dir, targets); result != nil || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
		t.Fatal("completed batch accepted original ID restored during the scan", err)
	}
}

func TestOwnedPurgeListFailureCannotConfirmAbsence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		trash  bool
		status int
		body   string
	}{
		{"active endpoint 404", false, http.StatusNotFound, `{}`},
		{"incomplete active listing", false, http.StatusOK, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":1}}`},
		{"trash endpoint 404", true, http.StatusNotFound, `{}`},
		{"missing pagination", true, http.StatusOK, `{"data":[]}`},
		{"wrong page", true, http.StatusOK, `{"data":[],"meta":{"current_page":2,"last_page":1}}`},
		{"missing entries", true, http.StatusOK, `{"meta":{"current_page":1,"last_page":1}}`},
		{"incomplete page", true, http.StatusOK, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":1}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newOwnedPurgeFixture(t)
			transport := f.c.httpClient.Transport
			f.c.httpClient.Transport = trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
				trash := r.URL.Query().Get("filesGroups[]") == "Trash"
				if f.posts == 1 && r.Method == http.MethodGet && r.URL.Path == "/files" && trash == tc.trash {
					return trashReply(tc.status, tc.body)
				}
				return transport.RoundTrip(r)
			})
			ctx := t.Context()
			if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
				t.Fatalf("failed list falsely confirmed purge, posts=%d err=%v", f.posts, err)
			}
			intent := f.w.journal.marker(ownedPurgeIntent(f.full, 701))
			before, err := os.ReadFile(intent)
			if err != nil {
				t.Fatal("uncertain purge lost durable intent", err)
			}
			obs, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
			if err == nil || obs.ExpectedAbsent || obs.CompletionRecorded {
				t.Fatal("recovery accepted a failed lookup as absence", err)
			}
			if tc.status == http.StatusOK && !errors.Is(err, ErrInvalidPagination) {
				t.Fatal("recovery lost the invalid pagination classification", err)
			}
			after, err := os.ReadFile(intent)
			if err != nil || string(after) != string(before) {
				t.Fatal("failed recovery changed durable intent", err)
			}
			if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
				t.Fatal("failed lookup authorized another purge POST", err)
			}
		})
	}
}

func TestRemovalRecoveryRefusesIDRestoredUnderNewBasename(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	f.status = http.StatusServiceUnavailable
	ctx := t.Context()
	if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
		t.Fatal("missing lost-response fixture", err)
	}
	transport := f.c.httpClient.Transport
	f.c.httpClient.Transport = trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet && r.URL.Path == "/files" && r.URL.Query().Get("parent") == path.Dir(f.full) {
			entries := []Entry{
				{ID: 902, Name: path.Base(f.full), Bytes: 8192},
				{ID: 701, Name: "restored.bin", Bytes: 4096},
			}
			body, err := json.Marshal(ListResponse{Data: entries, Meta: ListMeta{CurrentPage: 1, LastPage: 1, Total: len(entries)}})
			if err != nil {
				t.Fatal(err)
			}
			return trashReply(http.StatusOK, string(body))
		}
		return transport.RoundTrip(r)
	})
	intent := f.w.journal.marker(ownedPurgeIntent(f.full, 701))
	before, err := os.ReadFile(intent)
	if err != nil {
		t.Fatal(err)
	}
	obs, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || obs.ExpectedAbsent || obs.CompletionRecorded {
		t.Fatal("restored ID falsely confirmed as purged", err)
	}
	soft, err := f.c.InspectOwnedSoftDelete(ctx, f.root, f.dir, f.full, 701, 4096)
	if err != nil || !soft.ExpectedStillActive || !soft.PathReused || soft.ExpectedInTrash {
		t.Fatal("soft-delete observation lost the restored ID or path replacement", err)
	}
	after, err := os.ReadFile(intent)
	if err != nil || string(after) != string(before) {
		t.Fatal("restored ID check modified durable intent", err)
	}
	if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
		t.Fatal("restored ID authorized another purge POST", err)
	}
}

func TestTrashLookupFindsExactIDOnSecondPage(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	calls := 0
	f.c.httpClient.Transport = trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		query := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/files" || query.Get("filesGroups[]") != "Trash" ||
			query.Get("cnt") != "100" || query.Get("page") != strconv.Itoa(calls) || calls > 2 {
			t.Fatal("unexpected Trash lookup request")
		}
		count := 100
		if calls == 2 {
			count = 6
		}
		entries := make([]Entry, 0, count)
		for i := range count {
			entries = append(entries, Entry{ID: int64((calls-1)*100 + i + 1), Name: f.trash.Name})
		}
		if calls == 2 {
			entries[count-1] = *f.trash
		}
		body, err := json.Marshal(ListResponse{Data: entries, Meta: ListMeta{CurrentPage: calls, LastPage: 2, Total: 106, PerPage: 100}})
		if err != nil {
			t.Fatal(err)
		}
		return trashReply(http.StatusOK, string(body))
	})
	entry, err := f.c.FindTrashedObjectByID(t.Context(), 701)
	if err != nil || calls != 2 || entry.ID != 701 || entry.Bytes != 4096 {
		t.Fatal("exact ID missing from second page", err)
	}
}

func TestOwnedPurgeAbsenceNeedsIntentAndKeepsForeignQuarantine(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	f.trash = nil
	ctx := context.Background()
	if _, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("absence without attempt accepted", err)
	}
	// Recover a legacy exact v1-purpose intent without instantiating a writer.
	if err := f.w.journal.acquire(ownedPurgeIntent(f.full, 701), 4096); err != nil {
		t.Fatal(err)
	}
	foreign := f.root + "/chunkfs/other/upload.bin"
	if err := f.w.journal.acquire(foreign, 8192); err != nil {
		t.Fatal(err)
	}
	obs, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
	if err != nil || !obs.AttemptRecorded || !obs.CompletionRecorded || f.posts != 0 {
		t.Fatal("legacy GET-only recovery", err)
	}
	if exists, err := f.w.journal.contains(foreign); err != nil || !exists {
		t.Fatal("foreign quarantine cleared", err)
	}
	if err := f.w.CheckCleanupReady(ctx); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("foreign pending no longer blocks cleanup", err)
	}
}

func TestOwnedPurgeRejectsChangedRestoredAndCorruptEvidence(t *testing.T) {
	for _, mode := range []string{"restored", "size", "name", "folder", "attempt-corrupt", "completion-without-attempt", "pending-corrupt", "pending-symlink", "foreign-pending"} {
		t.Run(mode, func(t *testing.T) {
			f := newOwnedPurgeFixture(t)
			j := f.w.journal
			switch mode {
			case "restored":
				e := *f.trash
				e.FilePath = path.Dir(f.full)
				f.active = &e
			case "size":
				f.trash.Bytes++
			case "name":
				f.trash.Name = "foreign.bin"
			case "folder":
				f.trash.IsFolder = true
			case "attempt-corrupt":
				if os.WriteFile(j.purgeRecordPath(f.full, 701, "attempted"), []byte(`{}`), 0600) != nil {
					t.Fatal("fixture")
				}
			case "completion-without-attempt":
				if j.ensurePurgeRecord(f.full, 701, 4096, "absent") != nil {
					t.Fatal("fixture")
				}
			case "pending-corrupt":
				if os.WriteFile(j.marker(ownedPurgeIntent(f.full, 701)), []byte(`{}`), 0600) != nil {
					t.Fatal("fixture")
				}
			case "pending-symlink":
				if runtime.GOOS == "windows" {
					t.Skip("Linux private-file policy")
				}
				outside := filepath.Join(t.TempDir(), "outside")
				if os.WriteFile(outside, []byte(`{}`), 0600) != nil || os.Symlink(outside, j.marker(ownedPurgeIntent(f.full, 701))) != nil {
					t.Fatal("fixture")
				}
			case "foreign-pending":
				if j.acquire(f.root+"/other.bin", 8192) != nil {
					t.Fatal("fixture")
				}
			}
			if err := f.w.PurgeTrashedOwned(context.Background(), f.full, 701, 4096, true); err == nil || f.posts != 0 {
				t.Fatal("unsafe purge passed preflight", err)
			}
		})
	}
}

func TestOwnedPurgeDurableCompletionDoesNotRepost(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	ctx := context.Background()
	if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal(err)
	}
	w, err := NewSandboxWriterWithJournal(f.c, f.root, f.dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal("durably completed purge should verify without another POST", err)
	}
	if f.posts != 1 {
		t.Fatal("completed purge replayed POST")
	}
}

func TestOwnedPurgePollsWithOneAbsenceScan(t *testing.T) {
	for _, visibleFirst := range []bool{false, true} {
		t.Run(strconv.FormatBool(visibleFirst), func(t *testing.T) {
			f := newOwnedPurgeFixture(t)
			f.apply = !visibleFirst
			trashReads, wantReads := 0, 1
			if visibleFirst {
				wantReads++
			}
			f.onTrashRead = func() {
				if f.posts != 0 {
					trashReads++
					f.trash = nil // The current response was captured before this hook.
				}
			}
			if err := f.w.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true); err != nil {
				t.Fatal(err)
			}
			if f.posts != 1 || trashReads != wantReads {
				t.Fatalf("post-acknowledgment Trash scans=%d want=%d posts=%d", trashReads, wantReads, f.posts)
			}
			obs, err := f.w.journal.inspectPurgeEvidence(f.full, 701, 4096)
			if err != nil || !obs.AttemptRecorded || !obs.CompletionRecorded || obs.PendingRecorded {
				t.Fatal("absence proof not committed", err)
			}
		})
	}
}

func TestOwnedPurgeRefusesIDRestoredDuringAbsenceScan(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	f.onTrashRead = func() {
		if f.posts == 1 {
			f.active = &Entry{ID: 701, Bytes: 4096, Name: "restored.bin", FilePath: path.Dir(f.full)}
		}
	}
	if err := f.w.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("restored ID accepted", err)
	}
	obs, err := f.w.journal.inspectPurgeEvidence(f.full, 701, 4096)
	if err != nil || !obs.AttemptRecorded || obs.CompletionRecorded || !obs.PendingRecorded {
		t.Fatal("restored ID did not preserve the intent", err)
	}
	if err := f.w.PurgeTrashedOwned(t.Context(), f.full, 701, 4096, true); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || f.posts != 1 {
		t.Fatal("restored ID authorized replay", err)
	}
}

func TestOwnedPurgeStalePreflightCannotReplayAfterAnotherOwnerCompletes(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	defer release()
	var calls atomic.Int32
	f.onTrashRead = func() {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("preflight not reached")
	}
	other, err := NewSandboxWriterWithJournal(f.c, f.root, f.dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = other.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal(err)
	}
	release()
	select {
	case err = <-done:
		if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
			t.Fatal("stale preflight accepted", err)
		}
	case <-ctx.Done():
		t.Fatal("first owner did not terminate")
	}
	if f.posts != 1 {
		t.Fatal("stale preflight replayed a permanent POST")
	}
	if _, err = f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096); err != nil {
		t.Fatal("late pending-marker reconciliation", err)
	}
}

func TestOwnedPurgeRecoveryAfterCompletionReceiptBeforeIntentRetirement(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	f.trash = nil
	j := f.w.journal
	intent := ownedPurgeIntent(f.full, 701)
	if j.acquire(intent, 4096) != nil || j.ensurePurgeRecord(f.full, 701, 4096, "attempted") != nil || j.ensurePurgeRecord(f.full, 701, 4096, "absent") != nil {
		t.Fatal("receipt-before-retirement crash-state fixture")
	}
	obs, err := f.c.InspectOwnedTrashPurge(context.Background(), f.root, f.dir, f.full, 701, 4096)
	if err != nil || !obs.PendingRecorded || !obs.CompletionRecorded {
		t.Fatal("incomplete local retirement was hidden", err)
	}
	obs, err = f.c.RecoverOwnedTrashPurge(context.Background(), f.root, f.dir, f.full, 701, 4096)
	if err != nil || obs.PendingRecorded || !obs.CompletionRecorded || f.posts != 0 {
		t.Fatal("GET-only local retirement", err)
	}
	if j.readPurgeRecord(f.full, 701, 4096, "attempted") != nil || j.readPurgeRecord(f.full, 701, 4096, "absent") != nil {
		t.Fatal("durable evidence was removed")
	}
}

func TestOwnedPurgeCompletedObservationRejectsReappearanceAndPreservesNewPathID(t *testing.T) {
	f := newOwnedPurgeFixture(t)
	ctx := context.Background()
	if err := f.w.PurgeTrashedOwned(ctx, f.full, 701, 4096, true); err != nil {
		t.Fatal(err)
	}
	f.trash = &Entry{ID: 701, Bytes: 4096, Name: path.Base(f.full), FilePath: "/"}
	if _, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("reappeared trash ID ignored", err)
	}
	f.trash = nil
	f.active = &Entry{ID: 999, Bytes: 17, Name: path.Base(f.full), FilePath: path.Dir(f.full)}
	obs, err := f.c.RecoverOwnedTrashPurge(ctx, f.root, f.dir, f.full, 701, 4096)
	if err != nil || !obs.PathReused || !obs.ExpectedAbsent || f.active.ID != 999 || f.posts != 1 {
		t.Fatal("new active ID touched or original replayed", err)
	}
}
