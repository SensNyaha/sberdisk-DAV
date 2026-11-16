package sberdisk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestSandboxSourceDigestDurableBeforeProviderReceipt(t *testing.T) {
	data := bytes.Repeat([]byte("source-before-receipt"), 3277)
	sum := sha256.Sum256(data)
	expected := hex.EncodeToString(sum[:])
	full := safeConcurrentTestRoot + "/receipt-window.bin"
	dir := t.TempDir()
	observed := make(chan PendingUploadInfo, 1)
	release := make(chan struct{})
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files":
			emptyRemoteList(w)
		case "/upload/multisessions":
			posts.Add(1)
			var request struct {
				Files []UploadFileSpec `json:"files"`
			}
			if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Files) != 1 {
				w.WriteHeader(400)
				return
			}
			f := request.Files[0]
			fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"receipt-window","size":%d,"filePath":%q,"fileId":"701"}]}`, f.ID, f.Size, f.FilePath)
		case "/upload/file/receipt-window":
			posts.Add(1)
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				return
			}
			info, _ := ReadSandboxPendingUpload(safeConcurrentTestRoot, dir, full)
			observed <- info
			select {
			case <-release:
			case <-r.Context().Done():
			}
			// Lost/invalid receipt must leave the exact source quarantined.
			fmt.Fprint(w, `{"message":`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	writer := persistentMockWriter(t, server.URL, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := writer.Upload(ctx, full, "application/octet-stream", int64(len(data)), bytes.NewReader(data))
		result <- err
	}()
	var info PendingUploadInfo
	select {
	case info = <-observed:
	case <-ctx.Done():
		close(release)
		t.Fatal("multipart did not reach receipt wait")
	}
	close(release)
	if info.SourceSHA256 != expected || info.ExpectedSize != int64(len(data)) {
		t.Fatal("source digest was not durable while the receipt was outstanding")
	}
	if err := <-result; !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("invalid receipt did not retain uncertainty")
	}
	afterRestart := persistentMockWriter(t, server.URL, dir)
	_, err := afterRestart.Upload(ctx, full, "application/octet-stream", int64(len(data)), forbiddenInputReader{})
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
		t.Fatal("restart replayed an upload with an outstanding receipt")
	}
}

type receiptWindowReader struct {
	data      *bytes.Reader
	afterRead func() error
}

func (r *receiptWindowReader) Read(p []byte) (int, error) {
	n, err := r.data.Read(p)
	if r.data.Len() == 0 && r.afterRead != nil {
		after := r.afterRead
		r.afterRead = nil
		if e := after(); e != nil {
			return n, e
		}
	}
	return n, err
}

func TestSandboxSourceDigestFailureDoesNotCompleteMultipart(t *testing.T) {
	for _, mode := range []string{"short_source", "journal_unavailable"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			var complete atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/files":
					emptyRemoteList(w)
				case "/upload/multisessions":
					var request struct {
						Files []UploadFileSpec `json:"files"`
					}
					if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Files) != 1 {
						w.WriteHeader(400)
						return
					}
					f := request.Files[0]
					fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"incomplete-source","size":%d,"filePath":%q,"fileId":"702"}]}`, f.ID, f.Size, f.FilePath)
				case "/upload/file/incomplete-source":
					_, err := io.Copy(io.Discard, r.Body)
					complete.Store(err == nil)
					fmt.Fprint(w, `{"message":"accepted"}`)
				default:
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			writer := persistentMockWriter(t, server.URL, dir)
			full := safeConcurrentTestRoot + "/incomplete-source.bin"
			var src io.Reader = bytes.NewReader([]byte("short"))
			if mode == "journal_unavailable" {
				src = &receiptWindowReader{data: bytes.NewReader(bytes.Repeat([]byte{'x'}, 64)), afterRead: func() error { return os.Rename(dir, dir+"-moved") }}
				defer func() {
					if err := os.Rename(dir+"-moved", dir); err != nil {
						t.Error("restore private test journal failed")
					}
				}()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err := writer.Upload(ctx, full, "application/octet-stream", 64, src)
			if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || complete.Load() {
				t.Fatal("incomplete source/checksum durability failure completed an upload")
			}
			if mode == "journal_unavailable" {
				writer.journal.dir = dir + "-moved" // Inspect the preserved original marker only.
			}
			info, err := writer.journal.info(full)
			if err != nil || info.SourceSHA256 != "" {
				t.Fatal("incomplete/unpersisted source gained a trusted digest or lost quarantine")
			}
		})
	}
}
