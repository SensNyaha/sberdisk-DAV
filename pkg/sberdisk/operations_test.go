package sberdisk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func newMock(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(fakeSource{Credentials{Authorization: "test-jwt"}})
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = srv.URL
	return c
}
func TestListAllAndFind(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.URL.Query().Get("parent") != "/docs" {
			t.Error("wrong parent")
		}
		switch r.URL.Query().Get("page") {
		case "1":
			fmt.Fprint(w, `{"data":[{"id":1,"name":"a.txt","bytes":12}],"meta":{"current_page":1,"last_page":2}}`)
		case "2":
			fmt.Fprint(w, `{"data":[{"id":2,"name":"b.txt","bytes":32}],"meta":{"current_page":2,"last_page":2}}`)
		default:
			t.Error("unexpected page")
		}
	})
	items, err := c.ListAll(context.Background(), "/docs")
	if err != nil || len(items) != 2 {
		t.Fatalf("%v %+v", err, items)
	}
	found, err := c.Find(context.Background(), "/docs/b.txt")
	if err != nil || found.ID != 2 {
		t.Fatalf("%v %+v", err, found)
	}
	_, err = c.Find(context.Background(), "/docs/missing")
	if !IsStatus(err, 404) {
		t.Fatalf("expected 404, got %v", err)
	}
}

type findResetRoundTripper func(*http.Request) (*http.Response, error)

func (f findResetRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFindRetriesImmutableMetadataConnectionReset(t *testing.T) {
	var calls atomic.Int32
	c := newMock(t, func(http.ResponseWriter, *http.Request) {})
	c.httpClient = &http.Client{Transport: findResetRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/files" || r.URL.Query().Get("parent") != "/docs" || r.URL.Query().Get("page") != "1" {
			t.Errorf("unexpected immutable lookup request: %s %s", r.Method, r.URL)
		}
		if calls.Add(1) == 1 {
			return nil, &net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(
			`{"data":[{"id":7,"name":"target.bin","bytes":123}],"meta":{"current_page":1,"last_page":1}}`)), Request: r}, nil
	})}

	entry, err := c.Find(t.Context(), "/docs/target.bin")
	if err != nil || entry.ID != 7 || entry.Bytes != 123 || calls.Load() != 2 {
		t.Fatalf("immutable lookup did not recover once after reset: entry=%+v calls=%d err=%v", entry, calls.Load(), err)
	}
}

func TestFindDoesNotTreatMalformedFinalPageAsAbsence(t *testing.T) {
	for _, tc := range []struct {
		name, first, second string
	}{
		{"wrong page", `{"data":[],"meta":{"current_page":2,"last_page":2}}`, ""},
		{"missing last page", `{"data":[],"meta":{"current_page":1,"last_page":0}}`, ""},
		{"missing data", `{"meta":{"current_page":1,"last_page":1}}`, ""},
		{"wrong final page", `{"data":[{"id":1,"name":"other"}],"meta":{"current_page":1,"last_page":2}}`, `{"data":[],"meta":{"current_page":1,"last_page":2}}`},
		{"missing final data", `{"data":[{"id":1,"name":"other"}],"meta":{"current_page":1,"last_page":2}}`, `{"meta":{"current_page":2,"last_page":2}}`},
		{"page count shrank", `{"data":[{"id":1,"name":"a"}],"meta":{"current_page":1,"last_page":3}}`, `{"data":[{"id":2,"name":"b"}],"meta":{"current_page":2,"last_page":2}}`},
		{"total changed", `{"data":[{"id":1,"name":"a"}],"meta":{"current_page":1,"last_page":2,"total":3}}`, `{"data":[{"id":2,"name":"b"}],"meta":{"current_page":2,"last_page":2,"total":2}}`},
		{"total incomplete", `{"data":[{"id":1,"name":"a"}],"meta":{"current_page":1,"last_page":2,"total":3}}`, `{"data":[{"id":2,"name":"b"}],"meta":{"current_page":2,"last_page":2,"total":3}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != "/files" {
					t.Error("unexpected request")
				}
				if r.URL.Query().Get("page") == "2" {
					fmt.Fprint(w, tc.second)
				} else {
					fmt.Fprint(w, tc.first)
				}
			})
			for _, find := range []func(context.Context, string) (Entry, error){c.Find, c.FindFirst} {
				calls.Store(0)
				if _, err := find(t.Context(), "/docs/target"); !errors.Is(err, ErrInvalidPagination) || IsPathMissing(err) || TransportFailureKind(err) != "pagination" {
					t.Fatal("malformed list authorized target absence", err)
				}
				if calls.Load() < 1 || calls.Load() > 2 {
					t.Fatal("unexpected GET count", calls.Load())
				}
			}
		})
	}
}

func TestFindFirstStopsOnPresenceAndExhaustsAbsence(t *testing.T) {
	var requests atomic.Int64
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/files" || r.URL.Query().Get("parent") != "/docs" {
			t.Error("unexpected request")
		}
		page := r.URL.Query().Get("page")
		fmt.Fprintf(w, `{"data":[{"id":%s,"name":"page%s.bin","bytes":4096}],"meta":{"current_page":%s,"last_page":3}}`, page, page, page)
	})
	for _, tc := range []struct {
		name  string
		calls int64
		id    int64
	}{{"page1.bin", 1, 1}, {"page2.bin", 2, 2}, {"page3.bin", 3, 3}, {"absent.bin", 3, 0}} {
		requests.Store(0)
		entry, err := c.FindFirst(t.Context(), "/docs/"+tc.name)
		if requests.Load() != tc.calls || entry.ID != tc.id || tc.id > 0 && err != nil || tc.id == 0 && !IsStatus(err, 404) {
			t.Fatal("wrong fresh lookup/absence proof", tc, entry, err, requests.Load())
		}
	}
	requests.Store(0)
	if entry, err := c.Find(t.Context(), "/docs/page1.bin"); err != nil || entry.ID != 1 || requests.Load() != 3 {
		t.Fatal("original full-parent Find contract changed", err)
	}
}

func TestFindFirstRefusesBrokenPaginationAndUnsafeTargets(t *testing.T) {
	for _, body := range []string{
		`{"data":[{"id":1,"name":"target"}],"meta":{"current_page":2,"last_page":3}}`,
		`{"data":[{"id":1,"name":"target"}],"meta":{"current_page":1,"last_page":0}}`,
		`{"data":null,"meta":{"current_page":1,"last_page":1}}`,
		`{"data":[],"meta":{"current_page":1,"last_page":2}}`,
	} {
		c := newMock(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
		if _, err := c.FindFirst(t.Context(), "/docs/target"); !errors.Is(err, ErrInvalidPagination) || IsStatus(err, 404) {
			t.Fatal("broken metadata became presence or absence", err)
		}
	}
	var calls atomic.Int64
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	for _, target := range []string{"", "docs/a", "/", "/a/.."} {
		if _, err := c.FindFirst(t.Context(), target); err == nil {
			t.Fatal("unsafe target accepted")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid target reached network")
	}
}

func TestFindSiblingMetadataExhaustsOneListingBeforeReturning(t *testing.T) {
	for _, tc := range []struct {
		name, second string
		wantErr      error
		missing      bool
	}{
		{"ordered", `{"data":[{"id":9,"name":"b.bin","bytes":2048,"downloadUrl":"https://private.invalid/signed"}],"meta":{"current_page":2,"last_page":2,"total":2}}`, nil, false},
		{"duplicate name", `{"data":[{"id":9,"name":"a.bin","bytes":2048}],"meta":{"current_page":2,"last_page":2,"total":2}}`, ErrSandboxObjectChanged, false},
		{"duplicate ID", `{"data":[{"id":7,"name":"b.bin","bytes":2048}],"meta":{"current_page":2,"last_page":2,"total":2}}`, nil, false},
		{"changed total", `{"data":[{"id":9,"name":"b.bin","bytes":2048}],"meta":{"current_page":2,"last_page":2,"total":3}}`, nil, false},
		{"missing target", `{"data":[{"id":9,"name":"c.bin","bytes":2048}],"meta":{"current_page":2,"last_page":2,"total":2}}`, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/files" || r.URL.Query().Get("parent") != "/sources" {
					t.Error("unexpected sibling lookup request")
				}
				if calls.Add(1) == 1 && r.URL.Query().Get("page") == "1" {
					fmt.Fprint(w, `{"data":[{"id":7,"name":"a.bin","bytes":4096}],"meta":{"current_page":1,"last_page":2,"total":2}}`)
					return
				}
				if r.URL.Query().Get("page") != "2" {
					t.Error("lookup did not advance to the second page")
				}
				fmt.Fprint(w, tc.second)
			})
			paths := []string{"/sources/b.bin", "/sources/a.bin"}
			got, err := c.FindSiblingMetadata(t.Context(), paths)
			if calls.Load() != 2 {
				t.Fatal("expected one complete parent listing", calls.Load())
			}
			if tc.name == "ordered" {
				if err != nil || len(got) != 2 || got[0].ID != 9 || got[1].ID != 7 || got[0].Bytes != 2048 || got[0].DownloadURL != "" {
					t.Fatal("sibling result differs from input order", got, err)
				}
				return
			}
			if got != nil || err == nil || tc.wantErr != nil && !errors.Is(err, tc.wantErr) || IsStatus(err, http.StatusNotFound) != tc.missing {
				t.Fatal("partial or ambiguous listing accepted", got, err)
			}
		})
	}
}

func TestFindSiblingMetadataRejectsMixedOrRepeatedPathsBeforeGET(t *testing.T) {
	var calls atomic.Int32
	c := newMock(t, func(http.ResponseWriter, *http.Request) { calls.Add(1) })
	for _, paths := range [][]string{nil, {"/a/x", "/b/y"}, {"/a/x", "/a/x"}, {"/a/../x"}} {
		if got, err := c.FindSiblingMetadata(t.Context(), paths); got != nil || err == nil {
			t.Fatal("invalid batch accepted", got, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid batch contacted provider")
	}
}

func TestDownloadStreamsAndRange(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/download/file/9" {
			t.Errorf("path: %s", r.URL.Path)
		}
		if r.Header.Get("Range") == "bytes=3-" {
			w.Header().Set("Content-Range", "bytes 3-5/6")
			w.WriteHeader(206)
			fmt.Fprint(w, "def")
			return
		}
		fmt.Fprint(w, "abcdef")
	})
	full, err := c.Download(context.Background(), 9, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(full.Body)
	full.Body.Close()
	if err != nil || string(b) != "abcdef" {
		t.Fatalf("%q %v", b, err)
	}
	partial, err := c.Download(context.Background(), 9, 3)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(partial.Body)
	partial.Body.Close()
	if string(b) != "def" || !partial.Partial {
		t.Fatalf("range %q", b)
	}
}
func TestRangeIgnoredFailsClosed(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "abcdef") })
	_, err := c.Download(context.Background(), 1, 3)
	if !errors.Is(err, ErrRangeUnsupported) {
		t.Fatalf("expected range unsupported: %v", err)
	}
}
func TestRateLimitRetry(t *testing.T) {
	var attempts atomic.Int32
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, `{"data":[],"meta":{"current_page":1,"last_page":1}}`)
	})
	_, err := c.List(context.Background(), "/", 1, 50)
	if err != nil || attempts.Load() != 2 {
		t.Fatalf("err %v count %d", err, attempts.Load())
	}
}

func TestBoundedRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	future := now.Add(5 * time.Second).Format(http.TimeFormat)
	for _, tc := range []struct {
		value string
		want  time.Duration
	}{
		{"0", 0},
		{"1", time.Second},
		{"10", 10 * time.Second},
		{"18446744073709551615", 10 * time.Second}, // Clamp before duration multiplication.
		{future, 5 * time.Second},
		{now.Add(time.Hour).Format(http.TimeFormat), 10 * time.Second},
		{now.Add(-time.Second).Format(http.TimeFormat), 0},
		{"-1", 0},
		{"not-a-date", 0},
	} {
		t.Run(tc.value, func(t *testing.T) {
			if got := boundedRetryAfter(tc.value, now); got != tc.want {
				t.Fatalf("boundedRetryAfter(%q)=%s, want %s", tc.value, got, tc.want)
			}
		})
	}
}

func TestRetryCancellation(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.List(ctx, "/", 1, 50)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}
func TestNoRedirectAndNoLeak(t *testing.T) {
	c := newMock(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://outside.example/?token=x", 302)
	})
	_, err := c.Download(context.Background(), 1, 0)
	if !IsStatus(err, 302) || strings.Contains(err.Error(), "outside.example") {
		t.Fatalf("unexpected %v", err)
	}
}
