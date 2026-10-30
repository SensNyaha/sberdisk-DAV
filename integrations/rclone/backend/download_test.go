package backend

import (
	"context"
	"io"
	"strings"
	"testing"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
)

func TestObjectOpenPrefersSignedDownloadURL(t *testing.T) {
	mock := &mockAPI{}
	f := &Fs{name: "test", client: mock}
	originalURL := "https://download.sberdisk.ru/signed?secret=fixture"
	o := &Object{fs: f, remote: "download.bin", entry: sdk.Entry{ID: 5, DownloadURL: originalURL}}
	in, err := o.Open(context.Background(), &fs.RangeOption{Start: 1, End: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	bytes, err := io.ReadAll(in)
	if err != nil || string(bytes) != "bcd" {
		t.Fatalf("bytes=%q error=%v", bytes, err)
	}
	if mock.lastURL != originalURL || mock.lastOffset != 1 {
		t.Fatalf("did not select signed URL download: url match=%t offset=%d", mock.lastURL == originalURL, mock.lastOffset)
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
	return sdk.Entry{ID: 5, Name: "data.bin", DownloadURL: "https://download.sberdisk.ru/new"}, nil
}
func (m *refreshedLinkAPI) DownloadURL(_ context.Context, rawURL string, offset int64) (sdk.DownloadResponse, error) {
	m.attempts++
	m.lastURL = rawURL
	m.lastOffset = offset
	if rawURL == "https://download.sberdisk.ru/old" {
		return sdk.DownloadResponse{}, &sdk.APIError{Operation: "signed download", StatusCode: 403}
	}
	return sdk.DownloadResponse{Body: io.NopCloser(strings.NewReader("abcdef"[offset:]))}, nil
}

func TestExpiredSignedLinkRefreshesOnce(t *testing.T) {
	api := &refreshedLinkAPI{}
	obj := &Object{fs: &Fs{name: "sber", client: api}, remote: "data.bin", entry: sdk.Entry{
		ID: 5, DownloadURL: "https://download.sberdisk.ru/old",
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
	if api.attempts != 2 || api.relookups != 1 || api.lastOffset != 2 {
		t.Fatalf("calls=%d refreshes=%d offset=%d", api.attempts, api.relookups, api.lastOffset)
	}
}
