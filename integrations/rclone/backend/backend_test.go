package backend

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
)

type mockAPI struct {
	lastParent string
	lastOffset int64
	lastURL    string
	lastLength int64
	lastTotal  int64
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
func (m *mockAPI) DownloadRange(_ context.Context, id, offset, length, total int64) (sdk.DownloadResponse, error) {
	if id != 1 {
		return sdk.DownloadResponse{}, errors.New("wrong file id")
	}
	return m.exactRange(offset, length, total)
}
func (m *mockAPI) DownloadURLRange(_ context.Context, rawURL string, offset, length, total int64) (sdk.DownloadResponse, error) {
	m.lastURL = rawURL
	return m.exactRange(offset, length, total)
}
func (m *mockAPI) exactRange(offset, length, total int64) (sdk.DownloadResponse, error) {
	m.lastOffset, m.lastLength, m.lastTotal = offset, length, total
	return sdk.DownloadResponse{Body: io.NopCloser(strings.NewReader("abcdef"[offset : offset+length]))}, nil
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
	if err != nil || string(b) != "cde" || mock.lastOffset != 2 || mock.lastLength != 3 || mock.lastTotal != 6 {
		t.Fatalf("read=%q offset=%d length=%d total=%d err=%v", b, mock.lastOffset, mock.lastLength, mock.lastTotal, err)
	}
	if err := f.Mkdir(context.Background(), "no"); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
	if err := ob.Remove(context.Background()); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
}

func TestSafeRemotePathSegments(t *testing.T) {
	for _, name := range []string{"", "a..b", "docs/backup..2026", "some folder/a.b"} {
		if !safeRemote(name) {
			t.Fatalf("unexpectedly rejected safe remote path")
		}
	}
	for _, name := range []string{"../test", "docs/../secret", ".", "/etc/passwd", "dir/./child", "a\x00b"} {
		if safeRemote(name) {
			t.Fatalf("unexpectedly accepted unsafe remote path")
		}
	}
}
func TestListAllowsValidDoubleDotName(t *testing.T) {
	mock := &mockAPI{}
	f := &Fs{name: "test", root: "root", client: mock}
	_, err := f.List(context.Background(), "2026..backup")
	if err != nil || mock.lastParent != "/root/2026..backup" {
		t.Fatalf("listing failed for a legitimate double-dot path: err=%v parent=%q", err, mock.lastParent)
	}
	_, err = f.List(context.Background(), "dir/../escape")
	if !errors.Is(err, fs.ErrorDirNotFound) {
		t.Fatalf("expected traversal guard: %v", err)
	}
}
