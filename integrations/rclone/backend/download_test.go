package backend

import (
	"context"
	"io"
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
