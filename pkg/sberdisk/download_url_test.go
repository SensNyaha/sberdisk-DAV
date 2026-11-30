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
	"testing"
)

func TestDownloadURLHostValidation(t *testing.T) {
	invalid := []string{
		"", "http://download.sberdisk.ru/file",
		"https://evil.example/download",
		"https://download.sberdisk.ru.evil.example/file",
		"https://username:pass@download.sberdisk.ru/file",
		"https://download.sberdisk.ru:8443/file",
		"https://download.sberdisk.ru/file#frag",
		"//download.sberdisk.ru/file",
	}
	for _, candidate := range invalid {
		if _, err := parseDownloadURL(candidate); !errors.Is(err, ErrUnsafeDownloadURL) {
			t.Fatalf("invalid download URL unexpectedly allowed: %T", err)
		}
	}
	if _, err := parseDownloadURL("https://download.sberdisk.ru/signed/file?ticket=test"); err != nil {
		t.Fatal(err)
	}
}

func TestSignedDownloadSendsCookieOnlyToPinnedHostAndRange(t *testing.T) {
	const body = "hello world"
	var badHeader string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "Authorization=jwt-must-not-leak" || r.Header.Get("Authorization") != "" {
			badHeader = "unexpected SberDisk signed-host authorization headers"
		}
		if r.URL.Query().Get("ticket") != "fixture-secret" {
			badHeader = "signed download query missing"
		}
		if r.Header.Get("Range") == "bytes=5-" {
			w.Header().Set("Content-Range", "bytes 5-10/11")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = fmt.Fprint(w, " world")
			return
		}
		_, _ = fmt.Fprint(w, body)
	}))
	defer srv.Close()
	c, err := NewWithOptions(fakeSource{Credentials{Authorization: "jwt-must-not-leak"}}, ClientOptions{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	tr := c.httpClient.Transport.(*http.Transport)
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	raw := "https://download.sberdisk.ru/opaque?ticket=fixture-secret"
	for _, offset := range []int64{0, 5} {
		r, err := c.DownloadURL(context.Background(), raw, offset)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		want := body
		if offset > 0 {
			want = " world"
		}
		if err != nil || string(data) != want {
			t.Fatalf("offset=%d: got %q, err=%v", offset, data, err)
		}
	}
	if badHeader != "" {
		t.Fatal(badHeader)
	}
}

func TestSignedDownloadRefusesRedirectAndRangeDowngrade(t *testing.T) {
	responseStatus := http.StatusFound
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if responseStatus == http.StatusFound {
			w.Header().Set("Location", "https://untrusted.example/file?ticket=secret")
		}
		if responseStatus == http.StatusOK {
			_, _ = fmt.Fprint(w, "full response")
			return
		}
		w.WriteHeader(responseStatus)
	}))
	defer srv.Close()
	c, err := NewWithOptions(fakeSource{Credentials{Authorization: "jwt"}}, ClientOptions{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	tr := c.httpClient.Transport.(*http.Transport)
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	raw := "https://download.sberdisk.ru/private?ticket=secret-signed-value"
	_, err = c.DownloadURL(context.Background(), raw, 0)
	if !IsStatus(err, 302) || strings.Contains(fmt.Sprint(err), "secret-signed-value") {
		t.Fatalf("302 must not be followed or leak signed query: %v", err)
	}
	responseStatus = http.StatusOK
	_, err = c.DownloadURL(context.Background(), raw, 10)
	if !errors.Is(err, ErrRangeUnsupported) {
		t.Fatalf("expected Range rejection: %v", err)
	}
}

func TestDownloadExactRange(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		contentRange string
		body         string
		problem      string
	}{
		{"verified", http.StatusPartialContent, "bytes 0-3/11", "hell", ""},
		{"full response", http.StatusOK, "", "hello world", "status"},
		{"different start", http.StatusPartialContent, "bytes 1-4/11", "ello", "content_range"},
		{"different end", http.StatusPartialContent, "bytes 0-4/11", "hello", "content_range"},
		{"different total", http.StatusPartialContent, "bytes 0-3/12", "hell", "content_range"},
		{"different length", http.StatusPartialContent, "bytes 0-3/11", "hello", "content_length"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") != "bytes=0-3" {
					t.Error("missing exact range", r.Header.Get("Range"))
				}
				if tc.contentRange != "" {
					w.Header().Set("Content-Range", tc.contentRange)
				}
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			c, err := NewWithOptions(fakeSource{Credentials{Authorization: "jwt"}}, ClientOptions{InsecureSkipVerify: true})
			if err != nil {
				t.Fatal(err)
			}
			c.endpoint = srv.URL
			tr := c.httpClient.Transport.(*http.Transport)
			tr.Proxy = nil
			tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
			}
			ctx := t.Context()
			for _, open := range []func() (DownloadResponse, error){
				func() (DownloadResponse, error) {
					return c.DownloadURLRange(ctx, "https://download.sberdisk.ru/private", 0, 4, 11)
				},
				func() (DownloadResponse, error) {
					return c.DownloadRange(ctx, 42, 0, 4, 11)
				},
			} {
				resp, err := open()
				if tc.name != "verified" {
					if resp.Body != nil {
						resp.Body.Close()
					}
					if resp.Body != nil || !errors.Is(err, ErrRangeUnsupported) {
						t.Fatal("accepted response for a different range", err)
					}
					if status, problem := ExactRangeFailure(err); status != tc.status || problem != tc.problem {
						t.Fatal("range failure lost its safe HTTP diagnosis", status, problem)
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				got, readErr := io.ReadAll(resp.Body)
				if err = errors.Join(readErr, resp.Body.Close()); string(got) != tc.body || err != nil {
					t.Fatal("exact response bytes differ", err)
				}
			}
		})
	}
}
