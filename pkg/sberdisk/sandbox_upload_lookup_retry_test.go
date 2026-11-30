package sberdisk

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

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
