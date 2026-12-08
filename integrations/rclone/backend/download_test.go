package backend

import (
	"context"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
)

func TestObjectOpenPrefersSignedDownloadURL(t *testing.T) {
	mock := &mockAPI{}
	f := &Fs{name: "test", client: mock}
	originalURL := "https://download.sberdisk.ru/signed?secret=fixture"
	o := &Object{fs: f, remote: "download.bin", entry: sdk.Entry{ID: 5, Bytes: 6, DownloadURL: originalURL}}
	in, err := o.Open(context.Background(), &fs.RangeOption{Start: 1, End: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	bytes, err := io.ReadAll(in)
	if err != nil || string(bytes) != "bcd" {
		t.Fatalf("bytes=%q error=%v", bytes, err)
	}
	if mock.lastURL != originalURL || mock.lastOffset != 1 || mock.lastLength != 3 || mock.lastTotal != 6 {
		t.Fatalf("signed range: url match=%t offset=%d length=%d total=%d", mock.lastURL == originalURL, mock.lastOffset, mock.lastLength, mock.lastTotal)
	}
}

type refreshedLinkAPI struct {
	mockAPI
	attempts  int
	relookups int
}

func (m *refreshedLinkAPI) Find(_ context.Context, p string) (sdk.Entry, error) {
	m.relookups++
	if p != "/data.bin" {
		return sdk.Entry{}, &sdk.APIError{StatusCode: 404}
	}
	return sdk.Entry{ID: 5, Bytes: 6, Name: "data.bin", DownloadURL: "https://download.sberdisk.ru/new"}, nil
}
func (m *refreshedLinkAPI) DownloadURLRange(ctx context.Context, rawURL string, offset, length, total int64) (sdk.DownloadResponse, error) {
	m.attempts++
	if rawURL == "https://download.sberdisk.ru/old" {
		return sdk.DownloadResponse{}, &sdk.APIError{Operation: "signed download", StatusCode: 403}
	}
	return m.mockAPI.DownloadURLRange(ctx, rawURL, offset, length, total)
}

func (m *refreshedLinkAPI) DownloadURL(ctx context.Context, rawURL string, offset int64) (sdk.DownloadResponse, error) {
	m.attempts++
	if rawURL == "https://download.sberdisk.ru/old" {
		return sdk.DownloadResponse{}, &sdk.APIError{Operation: "signed download", StatusCode: 403}
	}
	return m.mockAPI.DownloadURL(ctx, rawURL, offset)
}

func TestExpiredSignedLinkRefreshesOnce(t *testing.T) {
	api := &refreshedLinkAPI{}
	obj := &Object{fs: &Fs{name: "sber", client: api}, remote: "data.bin", entry: sdk.Entry{
		ID: 5, Bytes: 6, DownloadURL: "https://download.sberdisk.ru/old",
	}}
	in, err := obj.Open(context.Background(), &fs.RangeOption{Start: 2, End: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	b, err := io.ReadAll(in)
	if err != nil || string(b) != "cde" {
		t.Fatalf("read %q err=%v", b, err)
	}
	if api.attempts != 2 || api.relookups != 1 || api.lastOffset != 2 || api.lastLength != 3 || api.lastTotal != 6 {
		t.Fatalf("calls=%d refreshes=%d offset=%d length=%d total=%d", api.attempts, api.relookups, api.lastOffset, api.lastLength, api.lastTotal)
	}
}

func TestWholeReadRejectsChangedSizeAfterSignedLinkRefresh(t *testing.T) {
	api := &refreshedLinkAPI{}
	object := &Object{fs: &Fs{client: api}, remote: "data.bin", entry: sdk.Entry{
		ID: 5, Bytes: 7, DownloadURL: "https://download.sberdisk.ru/old",
	}}
	body, err := object.Open(t.Context())
	if body != nil {
		body.Close()
	}
	if !errors.Is(err, fs.ErrorObjectNotFound) || api.attempts != 1 || api.relookups != 1 {
		t.Fatalf("refresh used changed metadata: attempts=%d lookups=%d err=%v", api.attempts, api.relookups, err)
	}
}

func TestObjectOpenRangeBounds(t *testing.T) {
	for _, tc := range []struct {
		name          string
		start, end    int64
		want          string
		offset, limit int64
	}{
		{"first bytes", 0, 2, "abc", 0, 3},
		{"clamp to the end", 4, math.MaxInt64, "ef", 4, 2},
		{"suffix", -1, 2, "ef", 4, 2},
		{"at EOF", 6, 7, "", 0, 0},
		{"open end", 2, -1, "cdef", 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &mockAPI{}
			o := &Object{fs: &Fs{client: api}, entry: sdk.Entry{ID: 1, Bytes: 6}}
			body, err := o.Open(context.Background(), &fs.RangeOption{Start: tc.start, End: tc.end})
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			got, err := io.ReadAll(body)
			if err != nil || string(got) != tc.want || api.lastOffset != tc.offset || api.lastLength != tc.limit {
				t.Fatalf("data=%q offset=%d length=%d err=%v", got, api.lastOffset, api.lastLength, err)
			}
		})
	}
}

type shortSignedRangeAPI struct{ mockAPI }

func (m *shortSignedRangeAPI) DownloadURLRange(_ context.Context, _ string, offset, length, total int64) (sdk.DownloadResponse, error) {
	m.lastOffset, m.lastLength, m.lastTotal = offset, length, total
	return sdk.DownloadResponse{
		Body:         io.NopCloser(strings.NewReader("cd")),
		Size:         -1,
		Partial:      true,
		ContentRange: "bytes 2-4/6",
	}, nil
}

func TestObjectOpenReportsShortSignedRange(t *testing.T) {
	api := &shortSignedRangeAPI{}
	object := &Object{fs: &Fs{client: api}, entry: sdk.Entry{
		ID: 1, Bytes: 6, DownloadURL: "https://download.sberdisk.ru/signed",
	}}
	body, err := object.Open(t.Context(), &fs.RangeOption{Start: 2, End: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	got, err := io.ReadAll(body)
	if string(got) != "cd" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("short range: received %q with error %v", got, err)
	}
	if api.lastOffset != 2 || api.lastLength != 3 || api.lastTotal != 6 {
		t.Fatalf("unexpected range request: offset %d, length %d, total %d", api.lastOffset, api.lastLength, api.lastTotal)
	}
}

type signedStreamAPI struct {
	mockAPI
	payload string
}

func (m *signedStreamAPI) DownloadURL(_ context.Context, url string, offset int64) (sdk.DownloadResponse, error) {
	m.lastURL, m.lastOffset = url, offset
	return sdk.DownloadResponse{Body: io.NopCloser(strings.NewReader(m.payload)), Size: -1}, nil
}

func TestObjectOpenVerifiesStreamLength(t *testing.T) {
	for _, tc := range []struct {
		name          string
		size, seek    int64
		payload, want string
		short, extra  bool
	}{
		{name: "exact", size: 6, payload: "abcdef", want: "abcdef"},
		{name: "short full", size: 6, payload: "abcd", want: "abcd", short: true},
		{name: "short seek", size: 6, seek: 2, payload: "cd", want: "cd", short: true},
		{name: "oversized", size: 6, payload: "abcdefg", want: "abcdef", extra: true},
		{name: "exact empty", size: 0},
		{name: "oversized empty", size: 0, payload: "a", extra: true},
		{name: "unknown size", size: -1, payload: "abc", want: "abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &signedStreamAPI{payload: tc.payload}
			object := &Object{fs: &Fs{client: api}, entry: sdk.Entry{
				ID: 5, Bytes: tc.size, DownloadURL: "https://download.sberdisk.ru/signed",
			}}
			var opts []fs.OpenOption
			if tc.seek > 0 {
				opts = append(opts, &fs.SeekOption{Offset: tc.seek})
			}
			body, err := object.Open(t.Context(), opts...)
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			got, err := io.ReadAll(body)
			if string(got) != tc.want || tc.short != errors.Is(err, io.ErrUnexpectedEOF) || (err != nil) != (tc.short || tc.extra) {
				t.Fatalf("payload %q, error %v", got, err)
			}
			if api.lastOffset != tc.seek || api.lastURL == "" || api.lastLength != 0 {
				t.Fatal("whole or seek read changed the open-ended request")
			}
		})
	}
}
