package backend

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
)

type mockAPI struct {
	lastParent string
	lastOffset int64
	lastURL    string
}

func (m *mockAPI) ListAll(_ context.Context, parent string) ([]sdk.Entry, error) {
	m.lastParent = parent
	return []sdk.Entry{{ID: 1, Name: "abc.txt", Bytes: 6, MimeType: "text/plain"},
		{ID: 2, Name: "a_dir", IsFolder: true}}, nil
}
func (m *mockAPI) Find(_ context.Context, p string) (sdk.Entry, error) {
	if p != "/root/abc.txt" {
		return sdk.Entry{}, &sdk.APIError{StatusCode: 404}
	}
	return sdk.Entry{ID: 1, Name: "abc.txt", Bytes: 6, MimeType: "text/plain"}, nil
}
func (m *mockAPI) Download(_ context.Context, id int64, offset int64) (sdk.DownloadResponse, error) {
	m.lastOffset = offset
	if id != 1 {
		return sdk.DownloadResponse{}, errors.New("wrong file id")
	}
	return sdk.DownloadResponse{Body: io.NopCloser(strings.NewReader("abcdef"[offset:]))}, nil
}
func (m *mockAPI) DownloadURL(_ context.Context, rawURL string, offset int64) (sdk.DownloadResponse, error) {
	m.lastURL = rawURL
	m.lastOffset = offset
	return sdk.DownloadResponse{Body: io.NopCloser(strings.NewReader("abcdef"[offset:]))}, nil
}
func TestFsListingObjectOpenAndReadOnly(t *testing.T) {
	mock := &mockAPI{}
	f := &Fs{name: "sber", root: "root", client: mock}
	entries, err := f.List(context.Background(), "")
	if err != nil || len(entries) != 2 {
		t.Fatalf("list %v %+v", err, entries)
	}
	if mock.lastParent != "/root" {
		t.Fatalf("parent=%q", mock.lastParent)
	}
	ob, err := f.NewObject(context.Background(), "abc.txt")
	if err != nil || ob.Size() != 6 {
		t.Fatalf("object=%v %v", ob, err)
	}
	if ob.Remote() != "abc.txt" {
		t.Fatalf("remote=%s", ob.Remote())
	}
	r, err := ob.Open(context.Background(), &fs.RangeOption{Start: 2, End: 4})
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	r.Close()
	if err != nil || string(b) != "cde" || mock.lastOffset != 2 {
		t.Fatalf("read=%q offset=%d err=%v", b, mock.lastOffset, err)
	}
	if err := f.Mkdir(context.Background(), "no"); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
	if err := ob.Remove(context.Background()); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
}
