package sberdisk

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestTransientUploadLookupErrorUsesBoundedNetworkCategories(t *testing.T) {
	for _, tc := range []struct {
		name      string
		err       error
		transient bool
	}{
		{"connection aborted", syscall.ECONNABORTED, true},
		{"connection refused", syscall.ECONNREFUSED, true},
		{"host unreachable", syscall.EHOSTUNREACH, true},
		{"network unreachable", syscall.ENETUNREACH, true},
		{"closed socket", syscall.EPIPE, true},
		{"closed connection", net.ErrClosed, true},
		{"connection reset", syscall.ECONNRESET, true},
		{"HTTP forbidden", &APIError{Operation: "/files", StatusCode: http.StatusForbidden}, false},
		{"HTTP too many requests", &APIError{Operation: "/files", StatusCode: http.StatusTooManyRequests}, true},
		{"HTTP service unavailable", &APIError{Operation: "/files", StatusCode: http.StatusServiceUnavailable}, true},
		{"timeout", context.DeadlineExceeded, true},
		{"cancelled", context.Canceled, false},
		{"unclassified", errors.New("private transport detail"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := transientUploadLookupError(tc.err); got != tc.transient {
				t.Fatalf("transient classification=%t, want %t", got, tc.transient)
			}
		})
	}
}

func TestSandboxUploadPreflightEscapesAnHTTP2ConnectionWithAnActiveStream(t *testing.T) {
	const full = safeConcurrentTestRoot + "/preflight-fresh.bin"
	type connectionKey struct{}
	var connections, sharedConnection, sharedGETs, freshGETs, sessions atomic.Int32
	profileClosed := make(chan struct{})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connection := r.Context().Value(connectionKey{}).(int32)
		if r.Method != http.MethodGet || r.ProtoMajor != 2 {
			t.Errorf("unexpected request method or protocol: %s %s", r.Method, r.Proto)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/profile":
			defer close(profileClosed)
			sharedConnection.Store(connection)
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/files":
			if connection == sharedConnection.Load() {
				sharedGETs.Add(1)
				w.Header().Set("Content-Length", "128")
				fmt.Fprint(w, `{"data":[]`)
				return
			}
			freshGETs.Add(1)
			fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1}}`)
		default:
			t.Errorf("unexpected API request: %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	server.EnableHTTP2 = true
	server.Config.ConnContext = func(ctx context.Context, _ net.Conn) context.Context {
		return context.WithValue(ctx, connectionKey{}, connections.Add(1))
	}
	server.StartTLS()
	defer server.Close()

	upload := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/upload/multisessions" {
			t.Errorf("preflight dispatched an unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		sessions.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer upload.Close()
	writer := persistentMockWriter(t, upload.URL, t.TempDir())
	writer.c.endpoint = server.URL
	shared := server.Client().Transport.(*http.Transport).Clone()
	shared.ForceAttemptHTTP2 = true
	fresh := shared.Clone()
	fresh.DisableKeepAlives = true
	writer.c.httpClient.Transport = shared
	writer.c.freshHTTPClient.Transport = fresh
	defer shared.CloseIdleConnections()
	defer fresh.CloseIdleConnections()
	profile, err := writer.c.request(t.Context(), http.MethodGet, "/profile", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	defer profile.Body.Close()
	_, err = writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{})
	if sharedGETs.Load() != 2 || freshGETs.Load() != 1 || connections.Load() != 2 || sessions.Load() != 1 ||
		!errors.Is(err, ErrSandboxUploadOutcomeUncertain) || !IsStatus(err, http.StatusServiceUnavailable) {
		t.Fatalf("preflight did not use one fresh GET before dispatch: shared=%d fresh=%d connections=%d sessions=%d err=%v",
			sharedGETs.Load(), freshGETs.Load(), connections.Load(), sessions.Load(), err)
	}
	if exists, err := writer.journal.contains(full); err != nil || !exists {
		t.Fatal("uncertain session lost its durable marker", err)
	}
	select {
	case <-profileClosed:
		t.Fatal("preflight closed the original active stream")
	default:
	}
	_, err = writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || sessions.Load() != 1 ||
		sharedGETs.Load() != 2 || freshGETs.Load() != 1 {
		t.Fatal("repeat upload bypassed the original quarantine", err)
	}
}

func TestSandboxUploadPreflightRetriesOnlyMetadataGET(t *testing.T) {
	const full = safeConcurrentTestRoot + "/lookup-retry.bin"
	for _, tc := range []struct {
		name       string
		second     string
		wantPOST   int32
		wantMarker bool
		wantAbsent bool
		shortBody  bool
	}{
		{"second page still malformed", `{"data":[],"meta":{"current_page":1,"last_page":0}}`, 0, false, true, false},
		{"target appeared", `{"data":[{"id":99,"name":"lookup-retry.bin"}],"meta":{"current_page":1,"last_page":1}}`, 0, false, false, false},
		{"fresh absence", `{"data":[],"meta":{"current_page":1,"last_page":1}}`, 1, true, false, false},
		{"body cut then fresh absence", `{"data":[],"meta":{"current_page":1,"last_page":1}}`, 1, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gets, posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/files":
					if r.Method != http.MethodGet {
						t.Error("preflight used a mutation")
					}
					if gets.Add(1) == 1 {
						if tc.shortBody {
							w.Header().Set("Content-Length", "1024")
							fmt.Fprint(w, `{"data":[]`)
						} else {
							fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":0}}`)
						}
					} else {
						fmt.Fprint(w, tc.second)
					}
				case "/upload/multisessions":
					posts.Add(1)
					w.WriteHeader(http.StatusServiceUnavailable)
				default:
					t.Errorf("unexpected route %s", r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			dir := t.TempDir()
			writer := persistentMockWriter(t, server.URL, dir)
			_, err := writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{})
			if gets.Load() != 2 || posts.Load() != tc.wantPOST {
				t.Fatal("unexpected preflight/mutation attempts", gets.Load(), posts.Load(), err)
			}
			if errors.Is(err, ErrSandboxUploadNotDispatched) != tc.wantAbsent ||
				errors.Is(err, ErrSandboxUploadOutcomeUncertain) != tc.wantMarker {
				t.Fatal("wrong dispatch classification", err)
			}
			marker, markerErr := writer.journal.contains(full)
			if markerErr != nil || marker != tc.wantMarker {
				t.Fatal("wrong durable marker state", marker, markerErr)
			}
		})
	}
}

func TestSandboxUploadCancellationAfterPreflightIsDefinitelyNotDispatched(t *testing.T) {
	const full = safeConcurrentTestRoot + "/preflight-cancel-before-session.bin"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	writer := persistentMockWriter(t, "http://127.0.0.1:1", t.TempDir())
	var gets, posts atomic.Int32
	writer.c.httpClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			t.Errorf("unexpected preflight request: %s %s", r.Method, r.URL.Path)
			return trashReply(http.StatusBadRequest, `{}`)
		}
		gets.Add(1)
		response, err := trashReply(http.StatusOK, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
		cancel() // The GET proved absence, then the caller cancelled before POST.
		return response, err
	})
	writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		posts.Add(1)
		t.Errorf("cancelled preflight reached mutation transport: %s %s", r.Method, r.URL.Path)
		return trashReply(http.StatusBadRequest, `{}`)
	})

	_, err := writer.UploadOwned(ctx, full, "application/octet-stream", 1, forbiddenInputReader{})
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrSandboxUploadNotDispatched) || errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("post-preflight cancellation was not classified as definite no-dispatch", err)
	}
	if gets.Load() != 1 || posts.Load() != 0 {
		t.Fatal("cancelled upload sent unexpected requests", gets.Load(), posts.Load())
	}
	if pending, err := writer.journal.contains(full); err != nil || pending {
		t.Fatal("definitely undispatched upload retained a journal marker", pending, err)
	}
}

func TestSandboxUploadPreDispatchReleaseFailureStaysQuarantined(t *testing.T) {
	const full = safeConcurrentTestRoot + "/preflight-cancel-release-failure.bin"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	writer := persistentMockWriter(t, "http://127.0.0.1:1", t.TempDir())
	marker := writer.journal.marker(full)
	held := marker + ".held-by-test"
	var gets, posts atomic.Int32
	writer.c.httpClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			t.Errorf("unexpected preflight request: %s %s", r.Method, r.URL.Path)
			return trashReply(http.StatusBadRequest, `{}`)
		}
		gets.Add(1)
		if err := os.Rename(marker, held); err != nil {
			t.Fatal("could not preserve original pending marker", err)
		}
		if err := os.Mkdir(marker, 0700); err != nil {
			t.Fatal("could not create marker-path obstruction", err)
		}
		if err := os.WriteFile(marker+string(os.PathSeparator)+"keep", []byte("test"), 0600); err != nil {
			t.Fatal("could not make marker-path obstruction nonempty", err)
		}
		cancel() // Cancellation is observed after absence proof; release now fails.
		return trashReply(http.StatusOK, `{"data":[],"meta":{"current_page":1,"last_page":1,"total":0}}`)
	})
	writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		posts.Add(1)
		t.Errorf("cancelled preflight reached mutation transport: %s %s", r.Method, r.URL.Path)
		return trashReply(http.StatusBadRequest, `{}`)
	})

	_, err := writer.UploadOwned(ctx, full, "application/octet-stream", 1, forbiddenInputReader{})
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || errors.Is(err, ErrSandboxUploadNotDispatched) {
		t.Fatal("failed durable release was reported as definite no-dispatch", err)
	}
	if gets.Load() != 1 || posts.Load() != 0 {
		t.Fatal("release failure reached an unexpected request boundary", gets.Load(), posts.Load())
	}
	if st, statErr := os.Stat(marker); statErr != nil || !st.IsDir() {
		t.Fatal("marker-path obstruction disappeared after release failure", statErr)
	}
	if st, statErr := os.Stat(held); statErr != nil || !st.Mode().IsRegular() {
		t.Fatal("original pending evidence was not retained", statErr)
	}
	if err := os.Remove(marker + string(os.PathSeparator) + "keep"); err != nil {
		t.Fatal("could not remove test obstruction sentinel", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal("could not remove test obstruction directory", err)
	}
	if err := os.Rename(held, marker); err != nil {
		t.Fatal("could not restore original pending marker", err)
	}
	if pending, err := ReadSandboxPendingUpload(writer.root, writer.journal.dir, full); err != nil || pending.ExpectedSize != 1 {
		t.Fatal("restored pending evidence was not readable", pending, err)
	}
}

func TestSandboxUploadPreflightRestartsListingAfterTransientLaterPage(t *testing.T) {
	const full = safeConcurrentTestRoot + "/preflight-later-page-reset.bin"
	var page1, page2, posts atomic.Int32
	writer := persistentMockWriter(t, "http://127.0.0.1:1", t.TempDir())
	writer.c.httpClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			t.Errorf("unexpected preflight request: %s %s", r.Method, r.URL.Path)
			return trashReply(http.StatusBadRequest, `{}`)
		}
		switch r.URL.Query().Get("page") {
		case "1":
			page1.Add(1)
			return trashReply(http.StatusOK, `{"data":[{"id":11,"name":"other.bin","bytes":1}],"meta":{"current_page":1,"last_page":2,"total":2}}`)
		case "2":
			if page2.Add(1) == 1 {
				return nil, syscall.ECONNRESET
			}
			return trashReply(http.StatusOK, `{"data":[{"id":12,"name":"preflight-later-page-reset.bin","bytes":1}],"meta":{"current_page":2,"last_page":2,"total":2}}`)
		default:
			t.Errorf("lookup did not restart from page one: %q", r.URL.RawQuery)
			return trashReply(http.StatusBadRequest, `{}`)
		}
	})
	writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		posts.Add(1)
		t.Errorf("preflight dispatched a session POST after finding the target: %s %s", r.Method, r.URL.Path)
		return trashReply(http.StatusBadRequest, `{}`)
	})

	if _, err := writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{}); err == nil ||
		errors.Is(err, ErrSandboxUploadNotDispatched) || errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("complete restarted listing did not refuse the existing target", err)
	}
	if page1.Load() != 2 || page2.Load() != 2 || posts.Load() != 0 {
		t.Fatal("retry did not restart all pages or dispatched mutation", page1.Load(), page2.Load(), posts.Load())
	}
	if exists, err := writer.journal.contains(full); err != nil || exists {
		t.Fatal("existing target left an upload claim", exists, err)
	}
}

func TestSandboxUploadPreflightRestartsListingAfterLaterPageTimeout(t *testing.T) {
	const full = safeConcurrentTestRoot + "/preflight-later-page-timeout.bin"
	var page1, page2, posts atomic.Int32
	writer := persistentMockWriter(t, "http://127.0.0.1:1", t.TempDir())
	writer.c.httpClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			t.Errorf("unexpected preflight request: %s %s", r.Method, r.URL.Path)
			return trashReply(http.StatusBadRequest, `{}`)
		}
		switch r.URL.Query().Get("page") {
		case "1":
			page1.Add(1)
			return trashReply(http.StatusOK, `{"data":[{"id":11,"name":"other.bin","bytes":1}],"meta":{"current_page":1,"last_page":2,"total":2}}`)
		case "2":
			if page2.Add(1) == 1 {
				return nil, context.DeadlineExceeded
			}
			return trashReply(http.StatusOK, `{"data":[{"id":12,"name":"preflight-later-page-timeout.bin","bytes":1}],"meta":{"current_page":2,"last_page":2,"total":2}}`)
		default:
			t.Errorf("lookup did not restart from page one: %q", r.URL.RawQuery)
			return trashReply(http.StatusBadRequest, `{}`)
		}
	})
	writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		posts.Add(1)
		t.Errorf("preflight dispatched a session POST after finding the target: %s %s", r.Method, r.URL.Path)
		return trashReply(http.StatusBadRequest, `{}`)
	})

	if _, err := writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{}); err == nil ||
		errors.Is(err, ErrSandboxUploadNotDispatched) || errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("complete restarted listing did not refuse the existing target", err)
	}
	if page1.Load() != 2 || page2.Load() != 2 || posts.Load() != 0 {
		t.Fatal("timeout retry continued a partial listing instead of restarting", page1.Load(), page2.Load(), posts.Load())
	}
	if exists, err := writer.journal.contains(full); err != nil || exists {
		t.Fatal("existing target left an upload claim", exists, err)
	}
}

func TestSandboxUploadPreflightRestartsListingAfterLaterPageHTTP503(t *testing.T) {
	const full = safeConcurrentTestRoot + "/preflight-later-page-503.bin"
	var page1, page2, posts atomic.Int32
	writer := persistentMockWriter(t, "http://127.0.0.1:1", t.TempDir())
	writer.c.httpClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			t.Errorf("unexpected preflight request: %s %s", r.Method, r.URL.Path)
			return trashReply(http.StatusBadRequest, `{}`)
		}
		switch r.URL.Query().Get("page") {
		case "1":
			page1.Add(1)
			return trashReply(http.StatusOK, `{"data":[{"id":11,"name":"other.bin","bytes":1}],"meta":{"current_page":1,"last_page":2,"total":2}}`)
		case "2":
			if page2.Add(1) == 1 {
				response, err := trashReply(http.StatusServiceUnavailable, `{}`)
				response.Header.Set("Retry-After", "1")
				return response, err
			}
			return trashReply(http.StatusOK, `{"data":[{"id":12,"name":"preflight-later-page-503.bin","bytes":1}],"meta":{"current_page":2,"last_page":2,"total":2}}`)
		default:
			t.Errorf("lookup did not restart from page one: %q", r.URL.RawQuery)
			return trashReply(http.StatusBadRequest, `{}`)
		}
	})
	writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		posts.Add(1)
		t.Errorf("preflight dispatched a session POST after finding the target: %s %s", r.Method, r.URL.Path)
		return trashReply(http.StatusBadRequest, `{}`)
	})

	started := time.Now()
	if _, err := writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{}); err == nil ||
		errors.Is(err, ErrSandboxUploadNotDispatched) || errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("complete restarted listing did not refuse the existing target", err)
	}
	if elapsed := time.Since(started); elapsed < 900*time.Millisecond {
		t.Fatal("preflight ignored Retry-After", elapsed)
	}
	if page1.Load() != 2 || page2.Load() != 2 || posts.Load() != 0 {
		t.Fatal("HTTP 503 retry continued a partial listing instead of restarting", page1.Load(), page2.Load(), posts.Load())
	}
	if exists, err := writer.journal.contains(full); err != nil || exists {
		t.Fatal("existing target left an upload claim", exists, err)
	}
}

func TestSandboxUploadPreflightRestartsWholeListing(t *testing.T) {
	const full = safeConcurrentTestRoot + "/late.bin"
	var firstPages, secondPages, posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files" {
			posts.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("page") == "1" {
			if firstPages.Add(1) == 1 {
				fmt.Fprint(w, `{"data":[{"id":1,"name":"other.bin"}],"meta":{"current_page":1,"last_page":2}}`)
			} else {
				fmt.Fprint(w, `{"data":[{"id":2,"name":"late.bin"}],"meta":{"current_page":1,"last_page":1}}`)
			}
			return
		}
		secondPages.Add(1)
		fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":2}}`)
	}))
	defer server.Close()
	writer := persistentMockWriter(t, server.URL, t.TempDir())
	if _, err := writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{}); err == nil {
		t.Fatal("existing target accepted")
	}
	if firstPages.Load() != 2 || secondPages.Load() != 1 || posts.Load() != 0 {
		t.Fatal("lookup reused a partial page or dispatched mutation", firstPages.Load(), secondPages.Load(), posts.Load())
	}
	if marker, err := writer.journal.contains(full); err != nil || marker {
		t.Fatal("non-dispatched lookup left a marker", marker, err)
	}
}

func TestSandboxUploadPreflightRejectsRepeatedListingID(t *testing.T) {
	const full = safeConcurrentTestRoot + "/target.bin"
	var pages, posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			t.Error("unexpected preflight request", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		page := r.URL.Query().Get("page")
		if page != "1" && page != "2" {
			t.Error("unexpected page", page)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		pages.Add(1)
		fmt.Fprintf(w, `{"data":[{"id":7,"name":"other.bin"}],"meta":{"current_page":%s,"last_page":2,"total":2}}`, page)
	}))
	defer server.Close()
	writer := persistentMockWriter(t, server.URL, t.TempDir())
	_, err := writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadNotDispatched) || !errors.Is(err, ErrInvalidPagination) || IsPathMissing(err) {
		t.Fatal("duplicate ID classified as valid absence or an attempted upload", err)
	}
	if pages.Load() != 4 || posts.Load() != 0 {
		t.Fatal("expected two full GET scans and zero POSTs", pages.Load(), posts.Load())
	}
	if marker, err := writer.journal.contains(full); err != nil || marker {
		t.Fatal("non-dispatched lookup left a marker", marker, err)
	}
}

func TestSandboxUploadHTTP404DoesNotProveAbsence(t *testing.T) {
	const full = safeConcurrentTestRoot + "/lookup-404.bin"
	for _, missingPage := range []int{1, 2} {
		t.Run(fmt.Sprint(missingPage), func(t *testing.T) {
			var gets, posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					posts.Add(1)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if r.Method != http.MethodGet || r.URL.Path != "/files" {
					t.Error("unexpected preflight request", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				gets.Add(1)
				if r.URL.Query().Get("page") == fmt.Sprint(missingPage) {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				fmt.Fprint(w, `{"data":[{"id":9,"name":"other.bin"}],"meta":{"current_page":1,"last_page":2}}`)
			}))
			defer server.Close()
			writer := persistentMockWriter(t, server.URL, t.TempDir())

			_, err := writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{})
			if gets.Load() != int32(missingPage) || posts.Load() != 0 {
				t.Fatal("listing 404 admitted a session POST", gets.Load(), posts.Load(), err)
			}
			var status *APIError
			if !errors.As(err, &status) || status.StatusCode != http.StatusNotFound || status.Operation != "/files" ||
				!errors.Is(err, ErrSandboxUploadNotDispatched) || errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatal("wrong listing failure classification", err)
			}
			if exists, err := writer.journal.contains(full); err != nil || exists {
				t.Fatal("definite no-dispatch retained a marker", exists, err)
			}
		})
	}
}

func TestSandboxUploadPreflightRefusesChangedPageCount(t *testing.T) {
	const full = safeConcurrentTestRoot + "/changed-pagination.bin"
	var gets, posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			t.Error("unexpected preflight request", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gets.Add(1)
		switch r.URL.Query().Get("page") {
		case "1":
			fmt.Fprint(w, `{"data":[{"id":1,"name":"a"}],"meta":{"current_page":1,"last_page":3}}`)
		case "2":
			fmt.Fprint(w, `{"data":[{"id":2,"name":"b"}],"meta":{"current_page":2,"last_page":2}}`)
		default:
			t.Error("unexpected page")
		}
	}))
	defer server.Close()
	writer := persistentMockWriter(t, server.URL, t.TempDir())

	_, err := writer.UploadOwned(t.Context(), full, "application/octet-stream", 1, forbiddenInputReader{})
	if gets.Load() != 4 || posts.Load() != 0 {
		t.Fatal("changing listing admitted a session POST or exceeded the retry", gets.Load(), posts.Load(), err)
	}
	if !errors.Is(err, ErrSandboxUploadNotDispatched) || !errors.Is(err, ErrInvalidPagination) {
		t.Fatal("wrong listing failure classification", err)
	}
	if exists, err := writer.journal.contains(full); err != nil || exists {
		t.Fatal("definite no-dispatch retained a marker", exists, err)
	}
}

func TestSandboxUploadPreflightOneDelayedTransientGET(t *testing.T) {
	const full = safeConcurrentTestRoot + "/preflight-reset.bin"
	for _, tc := range []struct {
		name        string
		faults      int
		wantGET     int
		wantSession int
		cancel      bool
		mixed       bool
		failure     error
	}{
		{name: "recovers", faults: 2, wantGET: 3, wantSession: 1},
		{name: "persistent", faults: 3, wantGET: 3},
		{name: "caller cancelled", faults: 2, wantGET: 2, cancel: true},
		{name: "malformed then reset", faults: 2, wantGET: 2, mixed: true},
		{name: "connection refused retries only metadata GET", faults: 2, wantGET: 3, wantSession: 1, failure: syscall.ECONNREFUSED},
		{name: "network unavailable retries only metadata GET", faults: 2, wantGET: 3, wantSession: 1, failure: syscall.ENETUNREACH},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			writer := persistentMockWriter(t, "http://127.0.0.1:1", t.TempDir())
			gets, sessions := 0, 0
			var claim os.FileInfo
			metadata := testRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.Path != "/files" || r.URL.Query().Get("page") != "1" {
					t.Fatal("retry did not restart from the first metadata page", r.Method, r.URL.Path)
				}
				st, err := os.Lstat(writer.journal.marker(full))
				if err != nil || claim != nil && !os.SameFile(claim, st) {
					t.Fatal("lookup retried without the original durable claim", err)
				}
				claim = st
				gets++
				if tc.cancel && gets == 2 {
					cancel()
				}
				if tc.mixed && gets == 1 {
					return trashReply(http.StatusOK, `{"data":[],"meta":{"current_page":1,"last_page":0}}`)
				}
				if gets <= tc.faults {
					failure := tc.failure
					if failure == nil {
						failure = syscall.ECONNRESET
					}
					return nil, failure
				}
				return trashReply(http.StatusOK, `{"data":[],"meta":{"current_page":1,"last_page":1}}`)
			})
			writer.c.httpClient.Transport = metadata
			writer.c.freshHTTPClient.Transport = metadata
			writer.c.uploadHTTPClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPost || r.URL.Path != "/upload/multisessions" {
					t.Fatal("unexpected upload request", r.Method, r.URL.Path)
				}
				sessions++
				return trashReply(http.StatusServiceUnavailable, `{}`)
			})

			_, err := writer.UploadOwned(ctx, full, "application/octet-stream", 1, forbiddenInputReader{})
			if gets != tc.wantGET || sessions != tc.wantSession {
				t.Fatal("wrong preflight or session attempt count", gets, sessions, err)
			}
			if tc.wantSession == 0 {
				if !errors.Is(err, ErrSandboxUploadNotDispatched) || errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
					t.Fatal("definite no-dispatch outcome changed", err)
				}
			} else {
				if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
					t.Fatal("unconfirmed session lost quarantine", err)
				}
				_, err = writer.UploadOwned(ctx, full, "application/octet-stream", 1, forbiddenInputReader{})
				if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || sessions != 1 || gets != tc.wantGET {
					t.Fatal("unconfirmed session was replayed", err)
				}
			}
			if exists, err := writer.journal.contains(full); err != nil || exists != (tc.wantSession == 1) {
				t.Fatal("wrong durable marker outcome", exists, err)
			}
		})
	}
}
