package chunkfs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type localLoopbackCloud struct {
	mu       sync.Mutex
	data     map[string][]byte
	ids      map[string]int64
	dirs     map[string]int64
	sessions map[string]struct {
		path string
		size int64
	}
	nextID      int64
	nextSession int64
	uploads     int
	deletes     int
	signedReads bool
	createdAt   string
	changedAt   string
	signedGets  int
}

func newLocalLoopbackCloud() *localLoopbackCloud {
	return &localLoopbackCloud{data: map[string][]byte{}, ids: map[string]int64{}, dirs: map[string]int64{}, sessions: map[string]struct {
		path string
		size int64
	}{}}
}
func (s *localLoopbackCloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The incoming upload must be consumed WITHOUT holding the cloud
	// metadata mutex: the source reader concurrently downloads existing
	// immutable chunks from this same HTTPS emulator. This models a real
	// streaming provider rather than serializing all HTTP request bodies.
	if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/upload/file/") {
		s.serveUploadStreaming(w, r)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if _, err := r.Cookie("Authorization"); err != nil {
		http.Error(w, "missing mock auth", 401)
		return
	}
	signedRead := s.signedReads && r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/signed/")
	if signedRead {
		s.signedGets++
	}
	if !signedRead && (r.Header.Get("Origin") != "https://files.sberdisk.ru" || r.Header.Get("Language") != "ru") {
		http.Error(w, "wrong required browser headers", 422)
		return
	}
	switch {
	case r.Method == "GET" && r.URL.Path == "/files":
		parent := r.URL.Query().Get("parent")
		if parent != "/" && !validAdapterSandbox(parent) {
			if _, ok := s.dirs[parent]; !ok {
				w.WriteHeader(422)
				return
			}
		}
		entries := []sdk.Entry{}
		for p, id := range s.dirs {
			if path.Dir(p) == parent {
				entries = append(entries, sdk.Entry{ID: id, Name: path.Base(p), FilePath: parent, IsFolder: true})
			}
		}
		for p, b := range s.data {
			if path.Dir(p) == parent {
				entry := sdk.Entry{
					ID: s.ids[p], Name: path.Base(p), FilePath: parent, Bytes: int64(len(b)), IsFolder: false,
					CreatedAt: s.createdAt, ChangedAt: s.changedAt,
				}
				if s.signedReads {
					entry.DownloadURL = "https://download.sberdisk.ru/signed/" + strconv.FormatInt(entry.ID, 10)
				}
				entries = append(entries, entry)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": entries, "meta": map[string]any{
			"current_page": 1, "last_page": 1, "total": len(entries),
		}})
	case r.Method == "POST" && r.URL.Path == "/files/create":
		var b struct {
			FileName, FilePath string
			AutoRename         bool
		}
		if json.NewDecoder(r.Body).Decode(&b) != nil || b.AutoRename || path.Base(b.FileName) != b.FileName {
			w.WriteHeader(400)
			return
		}
		if !validAdapterSandbox(b.FilePath) {
			if _, ok := s.dirs[b.FilePath]; !ok {
				w.WriteHeader(422)
				return
			}
		}
		p := path.Join(b.FilePath, b.FileName)
		if _, ok := s.dirs[p]; ok {
			w.WriteHeader(409)
			return
		}
		s.nextID++
		s.dirs[p] = s.nextID
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"operationId":"local-mkdir","payload":{"message":"ok"}}`))
	case signedRead || r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/download/file/"):
		id, err := strconv.ParseInt(path.Base(r.URL.Path), 10, 64)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		var data []byte
		found := false
		for p, storedID := range s.ids {
			if storedID == id {
				data = s.data[p]
				found = true
				break
			}
		}
		if !found {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	case r.Method == "POST" && r.URL.Path == "/upload/multisessions":
		var body struct {
			Files []sdk.UploadFileSpec `json:"files"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body) != nil || len(body.Files) != 1 {
			w.WriteHeader(400)
			return
		}
		it := body.Files[0]
		if _, ok := s.dirs[path.Dir(it.FilePath)]; !ok {
			w.WriteHeader(422)
			return
		}
		if !strings.HasPrefix(it.FilePath, "/_go_sberdisk_rwtest_") || it.AutoRename || !it.CreatesFolders || it.Size < 0 {
			w.WriteHeader(400)
			return
		}
		if _, ok := s.data[it.FilePath]; ok {
			w.WriteHeader(409)
			return
		}
		s.nextSession++
		sid := fmt.Sprintf("local-session-%d", s.nextSession)
		s.sessions[sid] = struct {
			path string
			size int64
		}{it.FilePath, it.Size}
		_ = json.NewEncoder(w).Encode(map[string]any{"sessions": []map[string]any{{
			"id": it.ID, "sessionId": sid, "size": it.Size, "filePath": it.FilePath, "fileId": "generated-fixture",
		}}})
	case r.Method == "POST" && r.URL.Path == "/files/delete":
		var body struct {
			IDs []string `json:"fileIds"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body) != nil || len(body.IDs) != 1 {
			w.WriteHeader(400)
			return
		}
		target, err := strconv.ParseInt(body.IDs[0], 10, 64)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		found := false
		for p, id := range s.ids {
			if id == target {
				delete(s.ids, p)
				delete(s.data, p)
				found = true
				break
			}
		}
		if !found {
			w.WriteHeader(404)
			return
		}
		s.deletes++
		_, _ = w.Write([]byte(`{"operationId":"local-delete","payload":{"message":"ok"}}`))
	default:
		http.Error(w, "unmodeled method/path", 404)
	}
}

func newTrustedPublicationLoopbackClient(t *testing.T, server *httptest.Server) *sdk.Client {
	t.Helper()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.Proxy = nil
	if server.EnableHTTP2 {
		transport.ForceAttemptHTTP2 = true
	}
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "example.com"}
	transport.DialContext = func(ctx context.Context, network, endpoint string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(endpoint)
		if err != nil || port != "443" || (host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, errors.New("test denies external network destination")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	http.DefaultTransport = transport
	client, err := sdk.New(noNetworkSource{})
	http.DefaultTransport = original
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestSberDiskListingHTTP404DoesNotProveAbsence(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_listing404"
	mock := newLocalLoopbackCloud()
	mock.dirs[root+"/files"] = 1
	mock.dirs[root+"/chunkfs"] = 2
	var failedParent atomic.Value
	failedParent.Store("")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/files" {
			t.Error("unexpected request during absence proof", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("parent") == failedParent.Load().(string) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		mock.ServeHTTP(w, r)
	}))
	defer server.Close()
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	adapter, err := NewSberDiskPublicationAdapter(newTrustedPublicationLoopbackClient(t, server), nil, root, journal, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	p := Publication{strings.Repeat("b", 32), "files/a.bin", 4096, digest(make([]byte, 4096))}
	for _, directory := range []string{root, root + "/files"} {
		failedParent.Store(directory)
		if err := adapter.PreflightPublication(ctx, p, false); !sdk.IsStatus(err, http.StatusNotFound) {
			t.Fatal("listing 404 admitted an ordinary final", err)
		}
	}
	failedParent.Store(root + "/chunkfs")
	if exists, err := adapter.ChunkExists(ctx, "chunkfs/a"); exists || !sdk.IsStatus(err, http.StatusNotFound) {
		t.Fatal("listing 404 confirmed chunk absence", exists, err)
	}
	failedParent.Store("")
	if err := adapter.PreflightPublication(ctx, p, false); err != nil {
		t.Fatal("valid empty listing refused publication", err)
	}
	if exists, err := adapter.ChunkExists(ctx, "chunkfs/a"); exists || err != nil {
		t.Fatal("valid empty listing failed absence proof", exists, err)
	}
}

func TestSignedPublicationRangeProofRejectsChangedRevisionBeforeNextGet(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_rangepinloopback"
	mock := newLocalLoopbackCloud()
	mock.signedReads = true
	mock.changedAt = "initial-revision"
	var requestsMu sync.Mutex
	var ranges []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/signed/") || strings.HasPrefix(r.URL.Path, "/download/file/") {
			requestsMu.Lock()
			ranges = append(ranges, r.Header.Get("Range"))
			requestsMu.Unlock()
		}
		// A provider that ignores an exact range and returns 200 must never
		// be permitted to satisfy ReadPublishedAt from a full-body response.
		if strings.HasPrefix(r.URL.Path, "/signed/") && r.Header.Get("Range") == "bytes=31-62" {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte("fixture"), 1024))
			return
		}
		mock.ServeHTTP(w, r)
	}))
	defer server.Close()
	client := newTrustedPublicationLoopbackClient(t, server)
	journal := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("fixture"), 16*1024)
	size := int64(len(data))
	p := Publication{strings.Repeat("b", 32), "files/a.bin", size, digest(data)}
	author, err := NewSberDiskPublicationAdapter(client, writer, root, journal, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	if err = author.PutPublishedOnce(ctx, p, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	observer, err := NewSberDiskPublicationAdapter(client, nil, root, journal, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := observer.preparePublishedRangeRecovery(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	r, err := proof.openAt(ctx, 4096, 1024)
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := io.ReadAll(r)
	if err := errors.Join(readErr, r.Close()); err != nil || !bytes.Equal(got, data[4096:5120]) {
		t.Fatal("pinned signed range read failed", err)
	}
	// Every ordinary FUSE range, including offset zero and the final tail,
	// must request exactly the bytes read, never the rest of the large file.
	for _, offset := range []int64{0, 17, size - 32} {
		out := make([]byte, 32)
		if n, err := observer.ReadPublishedAt(ctx, p, out, offset); err != nil ||
			n != len(out) || !bytes.Equal(out, data[offset:offset+32]) {
			t.Fatalf("strict signed published range %d: n=%d err=%v", offset, n, err)
		}
	}
	// 200 success on an exact range is an unsafe downgrade, even if the
	// returned first bytes happen to match the expected content.
	if n, err := observer.ReadPublishedAt(ctx, p, make([]byte, 32), 31); n != 0 || !errors.Is(err, sdk.ErrRangeUnsupported) {
		t.Fatalf("signed full-body response was accepted for a range: n=%d err=%v", n, err)
	}
	// Older SberDisk metadata may omit downloadUrl; keep strict ID-based
	// 206 behavior and the original publisher/receipt checks in this path.
	mock.mu.Lock()
	mock.signedReads = false
	mock.mu.Unlock()
	idOut := make([]byte, 32)
	if n, err := observer.ReadPublishedAt(ctx, p, idOut, 41); n != len(idOut) || err != nil ||
		!bytes.Equal(idOut, data[41:73]) {
		t.Fatalf("exact ID-based published range: n=%d err=%v", n, err)
	}
	mock.mu.Lock()
	mock.signedReads = true
	mock.mu.Unlock()
	requestsMu.Lock()
	wantRanges := []string{"bytes=4096-5119", "bytes=0-31", "bytes=17-48",
		fmt.Sprintf("bytes=%d-%d", size-32, size-1), "bytes=31-62", "bytes=41-72"}
	if !reflect.DeepEqual(ranges, wantRanges) {
		requestsMu.Unlock()
		t.Fatalf("published reads did not request strictly bounded ranges: got=%v", ranges)
	}
	requestsMu.Unlock()

	mock.mu.Lock()
	mock.createdAt, mock.changedAt = "provider-creation-timestamp", ""
	mock.mu.Unlock()
	budget, err := NewTransferBudget(observer, t.TempDir(), root, 4*publicationReadWindow, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	network, err := NewNetworkBudget(2, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	metered, err := NewNetworkStore(budget, network, 4096)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := NewReadCache(metered, publicationReadWindow)
	if err != nil {
		t.Fatal(err)
	}
	const sector = 512
	for offset := 0; offset < publicationReadWindow; offset += sector {
		out := make([]byte, sector)
		if n, err := cache.ReadPublishedAt(ctx, p, out, int64(offset)); err != nil || n != len(out) ||
			!bytes.Equal(out, data[offset:offset+sector]) {
			t.Fatalf("cached sector %d: n=%d err=%v", offset, n, err)
		}
	}
	// Each read observes fresh metadata, and the first also admits the range.
	if stats := budget.Stats(); stats.ReservedBytes != publicationReadWindow || stats.AttemptedOps != publicationReadWindow/sector+1 {
		t.Fatal("sector reads did not share one metered payload", stats)
	}
	if stats := cache.Stats(); stats.Hits != publicationReadWindow/sector-1 || stats.Bytes != publicationReadWindow {
		t.Fatal("unexpected range cache use", stats)
	}
	if n, err := cache.ReadPublishedAt(ctx, p, make([]byte, sector), publicationReadWindow); err != nil || n != sector {
		t.Fatal("read across cached windows", err)
	}
	if stats := cache.Stats(); stats.Entries != 1 || stats.Evictions != 1 || stats.Bytes != publicationReadWindow {
		t.Fatal("range cache exceeded the shared LRU budget", stats)
	}
	limited, err := NewTransferBudget(observer, t.TempDir(), root, 4096, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	defer limited.Close()
	limitedCache, err := NewReadCache(limited, publicationReadWindow)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, sector)
	if n, err := limitedCache.ReadPublishedAt(ctx, p, out, sector); n != sector || err != nil || !bytes.Equal(out, data[sector:2*sector]) {
		t.Fatalf("bounded ledger refused the original small read: n=%d err=%v", n, err)
	}
	if stats := limited.Stats(); stats.ReservedBytes != sector || stats.AttemptedOps != 2 || limitedCache.Stats().Entries != 0 {
		t.Fatal("unadmitted window consumed payload or entered the cache", stats)
	}
	requestsMu.Lock()
	wantRanges = append(wantRanges, "bytes=0-32767", "bytes=32768-65535", "bytes=512-1023")
	if !reflect.DeepEqual(ranges, wantRanges) {
		requestsMu.Unlock()
		t.Fatalf("small reads amplified provider payload requests: got=%v", ranges)
	}
	requestsMu.Unlock()
	mock.mu.Lock()
	reads := mock.signedGets
	mock.changedAt = "different-revision"
	mock.mu.Unlock()
	if n, err := cache.ReadPublishedAt(ctx, p, make([]byte, sector), publicationReadWindow); n != 0 || !errors.Is(err, ErrCorrupt) {
		t.Fatal("cached data survived a changed provider revision", err)
	}
	if r, err = proof.openAt(ctx, 0, 1024); !errors.Is(err, ErrCorrupt) || r != nil {
		if r != nil {
			_ = r.Close()
		}
		t.Fatal("new range accepted a changed revision", err)
	}
	if err = proof.close(); !errors.Is(err, ErrCorrupt) {
		t.Fatal("final pin accepted a changed revision", err)
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if mock.signedGets != reads || mock.uploads != 1 || mock.deletes != 0 {
		t.Fatal("changed revision reached the storage transport")
	}
}

func TestSignedPublicationRangeRetriesActiveBodyStallAndAllowsIdleCaller(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_publishedstall"
	const prefixSize = 1024
	const timeout = 250 * time.Millisecond
	data := bytes.Repeat([]byte("fixture-"), 1024)
	size := int64(len(data))
	mock := newLocalLoopbackCloud()
	mock.signedReads = true
	mock.changedAt = "original"
	var rangesMu sync.Mutex
	var ranges []string
	firstCanceled := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/signed/") {
			rangesMu.Lock()
			ranges = append(ranges, r.Header.Get("Range"))
			attempt := len(ranges)
			rangesMu.Unlock()
			if attempt == 1 || attempt == 3 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", size-1, size))
				w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(data[:prefixSize])
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				if attempt == 1 {
					close(firstCanceled)
				}
				return
			}
		}
		mock.ServeHTTP(w, r)
	}))
	defer server.Close()
	client := newTrustedPublicationLoopbackClient(t, server)
	journal := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	p := Publication{strings.Repeat("d", 32), "files/a.bin", size, digest(data)}
	author, err := NewSberDiskPublicationAdapter(client, writer, root, journal, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	if err = author.PutPublishedOnce(ctx, p, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	observer, err := NewSberDiskPublicationAdapter(client, nil, root, journal, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	observer.publishedRangeStallTimeout = timeout
	budget, err := NewTransferBudget(observer, t.TempDir(), root, 2*size, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	body, _, err := budget.openPublishedRangeRecovery(ctx, p, observer)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	out := make([]byte, len(data))
	if _, err = io.ReadFull(body, out[:prefixSize]); err != nil {
		t.Fatal("initial exact prefix", err)
	}
	timer := time.NewTimer(2 * timeout)
	defer timer.Stop()
	select {
	case <-firstCanceled:
		t.Fatal("an idle caller does not cause an active read timeout")
	case <-timer.C:
	}
	if _, err = io.ReadFull(body, out[prefixSize:]); err != nil || !bytes.Equal(out, data) {
		t.Fatal("active stall did not recover the exact range remainder", err)
	}
	if err := body.Close(); err != nil {
		t.Fatal("final ownership proof", err)
	}
	rangesMu.Lock()
	gotRanges := append([]string(nil), ranges...)
	rangesMu.Unlock()
	wantRanges := []string{fmt.Sprintf("bytes=0-%d", size-1), fmt.Sprintf("bytes=%d-%d", prefixSize, size-1)}
	if !reflect.DeepEqual(gotRanges, wantRanges) {
		t.Fatal("stalled range was replayed or recovered at the wrong offset", gotRanges)
	}
	if stats := budget.Stats(); stats.ReservedBytes != 2*size-prefixSize || stats.AttemptedOps != 4 {
		t.Fatal("stall recovery did not reserve the remainder before GET", stats)
	}

	t.Run("direct publication read refuses an unbudgeted retry", func(t *testing.T) {
		budget, err := NewTransferBudget(observer, t.TempDir(), root, size, 4096, size)
		if err != nil {
			t.Fatal(err)
		}
		defer budget.Close()
		clear(out)
		n, err := budget.ReadPublishedAt(ctx, p, out, 0)
		if n != prefixSize || !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrBudget) || ctx.Err() != nil || !bytes.Equal(out[:n], data[:n]) {
			t.Fatal("stalled direct read did not return its partial prefix and range timeout", n, err, ctx.Err())
		}
		if stats := budget.Stats(); stats.ReservedBytes != size || stats.AttemptedOps != 1 {
			t.Fatal("direct read must account for exactly one range attempt", stats)
		}
		rangesMu.Lock()
		defer rangesMu.Unlock()
		if len(ranges) != 3 || ranges[2] != wantRanges[0] {
			t.Fatal("unexpected direct range or automatic replay", ranges)
		}
	})
}

func TestPublishedRangeRetriesCleanEarlyEOF(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_cleanrangeeof"
	const size, prefix = 16 << 10, 1024
	data := bytes.Repeat([]byte{0x39}, size)
	mock := newLocalLoopbackCloud()
	mock.signedReads, mock.changedAt = true, "original"
	var gets atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/signed/") {
			attempt := gets.Add(1)
			if r.ProtoMajor != 2 {
				t.Error("range must use HTTP/2")
			}
			switch attempt {
			case 1:
				if r.Header.Get("Range") != fmt.Sprintf("bytes=0-%d", size-1) {
					t.Error("unexpected initial range", r.Header.Get("Range"))
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", size-1, size))
				w.WriteHeader(http.StatusPartialContent)
				w.(http.Flusher).Flush() // Send the headers without a Content-Length.
				_, _ = w.Write(data[:prefix])
				return
			case 2:
				if r.Header.Get("Range") != fmt.Sprintf("bytes=%d-%d", prefix, size-1) {
					t.Error("retry must request only the unread remainder", r.Header.Get("Range"))
				}
			default:
				t.Error("unexpected additional range attempt")
			}
		}
		mock.ServeHTTP(w, r)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	client := newTrustedPublicationLoopbackClient(t, server)
	journal := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	p := Publication{strings.Repeat("d", 32), "files/a.bin", size, digest(data)}
	author, err := NewSberDiskPublicationAdapter(client, writer, root, journal, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	if err := author.PutPublishedOnce(ctx, p, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	observer, err := NewSberDiskPublicationAdapter(client, nil, root, journal, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	budget, err := NewTransferBudget(observer, t.TempDir(), root, 2*size-prefix, 4096, size)
	if err != nil {
		t.Fatal(err)
	}
	defer budget.Close()
	body, _, err := budget.openPublishedRangeRecovery(ctx, p, observer)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(body)
	if err := errors.Join(err, body.Close()); err != nil || !bytes.Equal(got, data) || gets.Load() != 2 {
		t.Fatalf("short range did not recover: bytes=%d gets=%d err=%v", len(got), gets.Load(), err)
	}
	if stats := budget.Stats(); stats.ReservedBytes != 2*size-prefix || stats.AttemptedOps != 4 {
		t.Fatal("retry did not charge just the unread remainder", stats)
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if mock.uploads != 1 || mock.nextSession != 1 || mock.deletes != 0 {
		t.Fatal("range recovery replayed a mutation")
	}
}

func TestPublicationRangeTimeoutRetriesWhileAnotherStreamIsActive(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_rangestream"
	const size, prefix = 16 << 10, 1024
	data := bytes.Repeat([]byte{0x71}, size)
	for _, mode := range []string{"direct interval", "stream remainder", "direct header stall", "stream header stall"} {
		t.Run(mode, func(t *testing.T) {
			stream := strings.HasPrefix(mode, "stream")
			headerStall := strings.HasSuffix(mode, "header stall")
			mock := newLocalLoopbackCloud()
			mock.signedReads, mock.changedAt = true, "original"
			var mu sync.Mutex
			var heldPeer string
			var ranges, peers []string
			release := make(chan struct{})
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/signed/peer" {
					mu.Lock()
					heldPeer = r.RemoteAddr
					mu.Unlock()
					_, _ = w.Write(data[:prefix])
					w.(http.Flusher).Flush()
					select {
					case <-release:
						_, _ = w.Write(data[prefix:])
					case <-r.Context().Done():
					}
					return
				}
				if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/signed/") {
					if r.ProtoMajor != 2 {
						t.Error("range must use HTTP/2")
					}
					mu.Lock()
					ranges = append(ranges, r.Header.Get("Range"))
					peers = append(peers, r.RemoteAddr)
					stall := r.RemoteAddr == heldPeer
					mu.Unlock()
					if stall {
						if headerStall {
							<-r.Context().Done()
							return
						}
						offset := 0
						if stream && r.Header.Get("Range") == fmt.Sprintf("bytes=%d-%d", prefix, size-1) {
							offset = prefix
						}
						w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, size-1, size))
						w.Header().Set("Content-Length", strconv.Itoa(size-offset))
						w.WriteHeader(http.StatusPartialContent)
						_, _ = w.Write(data[offset : offset+prefix])
						w.(http.Flusher).Flush()
						<-r.Context().Done()
						return
					}
				}
				mock.ServeHTTP(w, r)
			}))
			server.EnableHTTP2 = true
			server.StartTLS()
			defer server.Close()

			client := newTrustedPublicationLoopbackClient(t, server)
			journal := filepath.Join(t.TempDir(), "journal")
			if err := os.Mkdir(journal, 0700); err != nil {
				t.Fatal(err)
			}
			writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			p := Publication{strings.Repeat("d", 32), "files/a.bin", size, digest(data)}
			author, err := NewSberDiskPublicationAdapter(client, writer, root, journal, 4096, size)
			if err != nil {
				t.Fatal(err)
			}
			if err = author.PutPublishedOnce(ctx, p, bytes.NewReader(data)); err != nil {
				t.Fatal(err)
			}
			observer, err := NewSberDiskPublicationAdapter(client, nil, root, journal, 4096, size)
			if err != nil {
				t.Fatal(err)
			}
			observer.publishedRangeStallTimeout = 250 * time.Millisecond
			ledger, err := NewTransferBudget(observer, t.TempDir(), root, 4*size, 4096, size)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			held, err := client.DownloadURL(ctx, "https://download.sberdisk.ru/signed/peer", 0)
			if err != nil {
				t.Fatal("open concurrent signed stream", err)
			}
			defer held.Body.Close()

			out := make([]byte, size)
			wantBytes, wantOps, offset := int64(2*size), uint64(2), 0
			if stream {
				body, _, openErr := ledger.openPublishedRangeRecovery(ctx, p, observer)
				if openErr != nil {
					t.Fatal(openErr)
				}
				_, err = io.ReadFull(body, out)
				err = errors.Join(err, body.Close())
				wantBytes, wantOps, offset = 2*size-prefix, 4, prefix
				if headerStall {
					wantBytes, offset = 2*size, 0
				}
			} else {
				_, err = ledger.ReadPublishedAt(ctx, p, out, 0)
			}
			if err != nil || !bytes.Equal(out, data) {
				close(release)
				t.Fatal("publication range did not recover", err)
			}
			// A subsequent independent read must not pay another timeout on
			// the poisoned shared connection while the other stream is active.
			clear(out)
			n, err := ledger.ReadPublishedAt(ctx, p, out, 0)
			close(release)
			if other, heldErr := io.ReadAll(held.Body); heldErr != nil || !bytes.Equal(other, data) {
				t.Fatal("concurrent signed stream was interrupted", heldErr)
			}
			if err != nil || n != size || !bytes.Equal(out, data) {
				t.Fatal("subsequent publication range failed", err)
			}
			wantBytes += size
			wantOps++
			mu.Lock()
			wantRanges := []string{fmt.Sprintf("bytes=0-%d", size-1), fmt.Sprintf("bytes=%d-%d", offset, size-1), fmt.Sprintf("bytes=0-%d", size-1)}
			exact := reflect.DeepEqual(ranges, wantRanges) && len(peers) == 3 && peers[0] == heldPeer && peers[1] != heldPeer && peers[2] != heldPeer
			mu.Unlock()
			if !exact {
				t.Fatal("wrong range or subsequent read reused the poisoned connection")
			}
			if stats := ledger.Stats(); stats.ReservedBytes != wantBytes || stats.AttemptedOps != wantOps {
				t.Fatal("range retry accounting differs", stats)
			}
			mock.mu.Lock()
			defer mock.mu.Unlock()
			if mock.uploads != 1 || mock.nextSession != 1 || mock.deletes != 0 {
				t.Fatal("publication retry dispatched a mutation")
			}
		})
	}
}

func TestPublicationRangeResetSelectsIndependentSignedTLSConnection(t *testing.T) {
	data := []byte("signed range")
	var mu sync.Mutex
	var peer string
	var rangeConnections []string
	release := make(chan struct{})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Error("signed request must use HTTP/2")
		}
		switch r.URL.Path {
		case "/signed/peer":
			mu.Lock()
			peer = r.RemoteAddr
			mu.Unlock()
			_, _ = w.Write(data[:1])
			w.(http.Flusher).Flush()
			select {
			case <-release:
				_, _ = w.Write(data[1:])
			case <-r.Context().Done():
			}
		case "/signed/range":
			mu.Lock()
			rangeConnections = append(rangeConnections, r.RemoteAddr)
			mu.Unlock()
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	client := newTrustedPublicationLoopbackClient(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	held, err := client.DownloadURL(ctx, "https://download.sberdisk.ru/signed/peer", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Body.Close()
	failure := publishedReadFailure("published_range_body", &net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET})
	for _, readCtx := range []context.Context{ctx, publicationRangeRetryContext(ctx, failure)} {
		resp, err := client.DownloadURLRange(readCtx, "https://download.sberdisk.ru/signed/range", 3, 5, int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(resp.Body)
		if err := errors.Join(err, resp.Body.Close()); err != nil || !bytes.Equal(got, data[3:8]) {
			t.Fatal("signed range differs", err)
		}
	}
	close(release)
	if got, err := io.ReadAll(held.Body); err != nil || !bytes.Equal(got, data) {
		t.Fatal("held stream failed", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(rangeConnections) != 2 || rangeConnections[0] != peer || rangeConnections[1] == peer {
		t.Fatal("reset retry reused the original HTTP/2 connection")
	}
}

func TestMeteredDirectPublicationRangeRetry(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_directretry"
	const size = 40 << 10
	const prefix = 1024
	data := bytes.Repeat([]byte{1, 2, 3, 4, 5}, size/5)
	for _, tc := range []struct {
		name               string
		wantError          error
		wantGETs           int32
		resetBeforeHeaders bool
		signed422          bool
	}{
		{"recovers whole interval", nil, 2, false, false},
		{"recovers connection reset", nil, 2, true, false},
		{"recovers signed 422", nil, 2, false, true},
		{"signed 422 revision changed", ErrCorrupt, 1, false, true},
		{"signed 422 budget denied", ErrBudget, 1, false, true},
		{"repeated stall", context.DeadlineExceeded, 2, false, false},
		{"changed revision", ErrCorrupt, 1, false, false},
		{"cache retry denied", ErrBudget, 1, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limit, interval, request := int64(2*size), int64(size), size
			if tc.wantError == ErrBudget {
				interval, request = publicationReadWindow, 512
				limit = interval + int64(2*request)
			}
			mock := newLocalLoopbackCloud()
			mock.signedReads = true
			mock.changedAt = "original"
			var gets atomic.Int32
			wantRange := fmt.Sprintf("bytes=0-%d", interval-1)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/signed/") {
					attempt := gets.Add(1)
					if r.Header.Get("Range") != wantRange {
						t.Error("GET does not request the exact original range", r.Header.Get("Range"))
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if attempt == 1 && tc.signed422 {
						if tc.wantError == ErrCorrupt {
							mock.mu.Lock()
							mock.changedAt = "different"
							mock.mu.Unlock()
						}
						w.WriteHeader(http.StatusUnprocessableEntity)
						return
					}
					if attempt == 1 && tc.resetBeforeHeaders {
						conn, _, err := http.NewResponseController(w).Hijack()
						if err != nil {
							t.Error("hijack signed response", err)
							return
						}
						tcp := conn.(*tls.Conn).NetConn().(*net.TCPConn)
						if err := errors.Join(tcp.SetLinger(0), tcp.Close()); err != nil {
							t.Error("reset signed response before headers", err)
						}
						return
					}
					if attempt == 1 || tc.wantError == context.DeadlineExceeded {
						if tc.wantError == ErrCorrupt {
							mock.mu.Lock()
							mock.changedAt = "different"
							mock.mu.Unlock()
						}
						w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", interval-1, size))
						w.Header().Set("Content-Length", strconv.FormatInt(interval, 10))
						w.WriteHeader(http.StatusPartialContent)
						_, _ = w.Write(make([]byte, prefix))
						w.(http.Flusher).Flush()
						<-r.Context().Done()
						return
					}
				}
				mock.ServeHTTP(w, r)
			}))
			defer server.Close()
			client := newTrustedPublicationLoopbackClient(t, server)
			journal := filepath.Join(t.TempDir(), "journal")
			if err := os.Mkdir(journal, 0700); err != nil {
				t.Fatal(err)
			}
			writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			p := Publication{strings.Repeat("d", 32), "files/a.bin", size, digest(data)}
			author, err := NewSberDiskPublicationAdapter(client, writer, root, journal, 4096, size)
			if err != nil {
				t.Fatal(err)
			}
			if err = author.PutPublishedOnce(ctx, p, bytes.NewReader(data)); err != nil {
				t.Fatal(err)
			}
			observer, err := NewSberDiskPublicationAdapter(client, nil, root, journal, 4096, size)
			if err != nil {
				t.Fatal(err)
			}
			observer.publishedRangeStallTimeout = 200 * time.Millisecond
			ledger, err := NewTransferBudget(observer, t.TempDir(), root, limit, 4096, size)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			network, err := NewNetworkBudget(1, 8<<20)
			if err != nil {
				t.Fatal(err)
			}
			store, err := NewNetworkStore(ledger, network, 4096)
			if err != nil {
				t.Fatal(err)
			}
			var reader PublicationStore = store
			wantBytes, wantOps := interval*int64(tc.wantGETs), uint64(tc.wantGETs)
			if tc.wantError == ErrBudget {
				cache, err := NewReadCache(store, publicationReadWindow)
				if err != nil {
					t.Fatal(err)
				}
				reader = cache
				wantOps++ // freshness metadata for the selected cache window
			}
			out := make([]byte, request)
			n, err := reader.ReadPublishedAt(ctx, p, out, 0)
			if !errors.Is(err, tc.wantError) || gets.Load() != tc.wantGETs {
				t.Fatal("unexpected result or GET count", n, err, gets.Load())
			}
			if tc.wantError == ErrCorrupt {
				phase, cause := PublishedReadFailure(err)
				wantPhase := "published_range_close"
				if tc.signed422 {
					wantPhase = "published_retry_lookup"
					wantBytes += interval // retry reserved before checking the fresh identity
					wantOps++
				}
				if phase != wantPhase || !errors.Is(cause, ErrCorrupt) {
					t.Fatal("diagnostic hid the controlling identity proof", phase, cause)
				}
			}
			if err == nil && (n != len(out) || !bytes.Equal(out, data)) {
				t.Fatal("retry failed to replace the entire response", n)
			}
			if stats := ledger.Stats(); stats.AttemptedOps != wantOps || stats.ReservedBytes != wantBytes {
				t.Fatal("range attempts were not independently reserved", stats)
			}
			if stats := network.Stats(); stats.Peak != 1 || stats.Active != 0 ||
				(tc.wantError != ErrBudget && stats.ApplicationBytes != uint64(wantBytes)) {
				t.Fatal("range attempts must share one permit and pace each payload", stats)
			}
		})
	}
}

func TestBlockVerificationRetriesTransientSignedDownloadFailure(t *testing.T) {
	const block = 4096
	const root = "/_go_sberdisk_rwtest_v94loopback123456"
	for _, tc := range []struct {
		name       string
		failDials  int64
		limit      int64
		wantGETs   int64
		wantCommit bool
		dns        *net.DNSError
		wantBudget bool
	}{
		{"single timeout", 1, 3 * block, 2, true, nil, false},
		{"repeated timeout", 2, 4 * block, 2, false, nil, false},
		{"timeout retry denied by budget", 1, 2 * block, 1, false, nil, true},
		{"temporary DNS failure", 1, 3 * block, 2, true, &net.DNSError{IsTemporary: true}, false},
		{"DNS recovers after two failures", 2, 4 * block, 3, true, &net.DNSError{IsTimeout: true}, false},
		{"persistent DNS timeout", 3, 5 * block, 3, false, &net.DNSError{IsTimeout: true}, false},
		{"DNS first retry denied by budget", 1, 2 * block, 1, false, &net.DNSError{IsTemporary: true}, true},
		{"DNS second retry denied by budget", 2, 3 * block, 2, false, &net.DNSError{IsTemporary: true}, true},
		{"missing DNS name", 1, 4 * block, 1, false, &net.DNSError{IsNotFound: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := newLocalLoopbackCloud()
			mock.signedReads = true
			server := httptest.NewTLSServer(mock)
			defer server.Close()
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			original := http.DefaultTransport
			transport := original.(*http.Transport).Clone()
			transport.Proxy = nil
			transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "example.com"}
			transport.TLSHandshakeTimeout = 250 * time.Millisecond
			var downloadDials atomic.Int64
			transport.DialContext = func(ctx context.Context, network, endpoint string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(endpoint)
				if err != nil || port != "443" || (host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
					return nil, errors.New("test denies external network destination")
				}
				if host == "download.sberdisk.ru" && downloadDials.Add(1) <= tc.failDials {
					if tc.dns != nil {
						return nil, tc.dns
					}
					client, stalledPeer := net.Pipe()
					go func() { defer stalledPeer.Close(); _, _ = io.Copy(io.Discard, stalledPeer) }()
					return client, nil
				}
				return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, server.Listener.Addr().String())
			}
			http.DefaultTransport = transport
			client, err := sdk.New(noNetworkSource{})
			http.DefaultTransport = original
			if err != nil {
				t.Fatal(err)
			}
			base := t.TempDir()
			journal := filepath.Join(base, "journal")
			if err := os.Mkdir(journal, 0700); err != nil {
				t.Fatal(err)
			}
			writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
			if err != nil {
				t.Fatal(err)
			}
			adapter, err := NewSberDiskAdapter(client, writer, root, block, DefaultLiveObjectMax)
			if err != nil {
				t.Fatal(err)
			}
			ledger, err := NewTransferBudget(adapter, filepath.Join(base, "budget"), root, tc.limit, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			v := createVolume(t, filepath.Join(base, "volume"), ledger, block, block)
			defer v.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			payload := bytes.Repeat([]byte{0xd7}, block)
			if n, err := v.WriteAt(ctx, payload, 0); n != block || err != nil {
				t.Fatalf("stage write: %d %v", n, err)
			}
			err = v.Sync(ctx)
			var key string
			if tc.wantCommit {
				if err != nil || v.HasPending() || v.StageBytes() != 0 || v.m.Blocks["0"].SHA256 != digest(payload) {
					t.Fatalf("signed GET failure prevented verification: %v", err)
				}
				key = v.m.Blocks["0"].Key
			} else {
				wantCause := "timeout"
				if tc.dns != nil {
					wantCause = "dns"
				}
				if !errors.Is(err, ErrPending) || !v.HasPending() || v.StageBytes() != block || sdk.TransportFailureKind(err) != wantCause {
					t.Fatalf("failed GET lost pending intent or transport cause: %v", err)
				}
				if errors.Is(err, ErrBudget) != tc.wantBudget {
					t.Fatalf("unexpected transfer-budget status: %v", err)
				}
				if BlockReadFailurePhase(err) != "download_headers" {
					t.Fatal("download connection failure lost its read phase")
				}
				key = v.m.Pending.Key
				if err := v.Sync(ctx); !errors.Is(err, ErrPending) {
					t.Fatalf("pending retry repeated a mutation: %v", err)
				}
			}
			mock.mu.Lock()
			objectID, uploads, sessions := mock.ids[root+"/"+key], mock.uploads, mock.nextSession
			mock.mu.Unlock()
			receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+key, objectID)
			if err != nil || receipt.FileBytes != block || receipt.SourceSHA256 != digest(payload) {
				t.Fatalf("original upload receipt missing: %v", err)
			}
			stats := ledger.Stats()
			if uploads != 1 || sessions != 1 || downloadDials.Load() != tc.wantGETs || stats.AttemptedOps != uint64(1+tc.wantGETs) || stats.ReservedBytes != (1+tc.wantGETs)*block {
				t.Fatalf("sessions=%d uploads=%d GET dials=%d accounting=%+v", sessions, uploads, downloadDials.Load(), stats)
			}
		})
	}
}

func TestSberDiskChunkBodyMustMatchListedSize(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_chunkbodysize"
	const block = 4 << 20
	const key = "chunkfs/0123456789abcdef0123456789abcdef/block-000000000000-gen-00000000000000000001"
	payload := bytes.Repeat([]byte{0x7e}, block+1)
	for _, tc := range []struct {
		name string
		size int
	}{
		{"exact", block},
		{"clean short response", block - 1},
		{"extra byte", block + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cloud := newLocalLoopbackCloud()
			cloud.signedReads = true
			cloud.data[root+"/"+key] = payload[:block]
			cloud.ids[root+"/"+key] = 101
			cloud.dirs[path.Dir(root+"/"+key)] = 100
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/signed/101" {
					w.Header().Set("Content-Length", strconv.Itoa(tc.size))
					_, _ = w.Write(payload[:tc.size])
					return
				}
				cloud.ServeHTTP(w, r)
			}))
			defer server.Close()
			client := newTrustedPublicationLoopbackClient(t, server)
			store, err := NewSberDiskAdapter(client, nil, root, block, block)
			if err != nil {
				t.Fatal(err)
			}
			got, err := store.Get(t.Context(), key)
			if tc.size == block {
				if err != nil || !bytes.Equal(got, payload[:block]) {
					t.Fatal("exact block read differed", err)
				}
			} else if got != nil || !errors.Is(err, ErrCorrupt) {
				t.Fatal("mismatched body size accepted", err)
			}
		})
	}
}

func TestReadImmutableBlockRetriesTruncatedProviderBody(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_chunkreadretry"
	const block = 4096
	const key = "chunkfs/0123456789abcdef0123456789abcdef/block-000000000000-gen-00000000000000000001"
	payload := bytes.Repeat([]byte{0x7e}, block)
	for _, tc := range []struct {
		name                  string
		interruptions         int32
		metadataInterruptions int32
		headerTimeouts        int32
		limit                 int64
		wantReads, wantBodies int32
		wantOK                bool
	}{
		{"one interrupted download", 1, 0, 0, 2 * block, 2, 2, true},
		{"interrupted metadata document", 0, 1, 0, 2 * block, 2, 1, true},
		{"both metadata documents interrupted", 0, 2, 0, 2 * block, 2, 0, false},
		{"both downloads interrupted", 2, 0, 0, 2 * block, 2, 2, false},
		{"retry admission denied", 1, 0, 0, block, 1, 1, false},
		{"signed connection timeout", 0, 0, 1, 2 * block, 2, 1, true},
		{"both signed connections timeout", 0, 0, 2, 2 * block, 2, 0, false},
		{"connection retry admission denied", 0, 0, 1, block, 1, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := newLocalLoopbackCloud()
			mock.signedReads = true
			mock.data[root+"/"+key] = payload
			mock.ids[root+"/"+key] = 101
			mock.dirs[path.Dir(root+"/"+key)] = 100
			var signedReads, metadataReads atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/files" && metadataReads.Add(1) <= tc.metadataInterruptions {
					_, _ = io.WriteString(w, `{"data":[`)
					return
				}
				if r.Method == http.MethodGet && r.URL.Path == "/signed/101" && signedReads.Add(1) <= tc.interruptions {
					w.Header().Set("Content-Length", strconv.Itoa(block))
					_, _ = w.Write(payload[:block/2])
					return
				}
				mock.ServeHTTP(w, r)
			}))
			defer server.Close()
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			original := http.DefaultTransport
			transport := original.(*http.Transport).Clone()
			transport.Proxy = nil
			transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "example.com"}
			var downloadDials atomic.Int32
			if tc.headerTimeouts > 0 {
				transport.TLSHandshakeTimeout = 250 * time.Millisecond
			}
			transport.DialContext = func(ctx context.Context, network, endpoint string) (net.Conn, error) {
				if endpoint != "apigw.sberdisk.ru:443" && endpoint != "download.sberdisk.ru:443" {
					return nil, errors.New("test denies external network destination")
				}
				if endpoint == "download.sberdisk.ru:443" && downloadDials.Add(1) <= tc.headerTimeouts {
					client, stalledPeer := net.Pipe()
					go func() { defer stalledPeer.Close(); _, _ = io.Copy(io.Discard, stalledPeer) }()
					return client, nil
				}
				return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
			}
			http.DefaultTransport = transport
			client, err := sdk.New(noNetworkSource{})
			http.DefaultTransport = original
			if err != nil {
				t.Fatal(err)
			}
			store, err := NewSberDiskAdapter(client, nil, root, block, block)
			if err != nil {
				t.Fatal(err)
			}
			ledger, err := NewTransferBudget(store, t.TempDir(), root, tc.limit, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			got, err := ReadImmutableBlock(t.Context(), ledger, key)
			if tc.wantOK {
				if err != nil || !bytes.Equal(got, payload) {
					t.Fatal("retry did not deliver the complete block", err)
				}
			} else {
				wantCause := ErrBlockReadInterrupted
				if tc.headerTimeouts > 0 {
					wantCause = ErrSignedBlockReadTimeout
				}
				if got != nil || !errors.Is(err, wantCause) || tc.headerTimeouts == 0 && !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("interrupted read accepted or lost the original cause", err)
				}
				if tc.wantReads == 1 && !errors.Is(err, ErrBudget) {
					t.Fatal("retry lost the budget refusal", err)
				}
				wantPhase := "download_body"
				if tc.metadataInterruptions > 0 {
					wantPhase = "metadata"
				} else if tc.headerTimeouts > 0 {
					wantPhase = "download_headers"
				}
				if BlockReadFailurePhase(err) != wantPhase {
					t.Fatal("read failure lost its bounded diagnostic phase")
				}
			}
			stats := ledger.Stats()
			if signedReads.Load() != tc.wantBodies || metadataReads.Load() != tc.wantReads || stats.AttemptedOps != uint64(tc.wantReads) ||
				stats.ReservedBytes != int64(tc.wantReads)*block {
				t.Fatal("signed reads and durable reservations differ", stats)
			}
		})
	}
}

func TestV94PinnedSDKLoopbackChunkFinalGC(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_v94loopback123456"
	mock := newLocalLoopbackCloud()
	server := httptest.NewTLSServer(mock)
	defer server.Close()
	addr := server.Listener.Addr().String()
	// NewWithOptions clones http.DefaultTransport. A test-only DialContext
	// ensures ONLY known official hostnames are routed to this local TLS
	// server; any other address is denied. No external traffic is possible.
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, endpoint string) (net.Conn, error) {
		hostname, port, err := net.SplitHostPort(endpoint)
		if err != nil {
			return nil, err
		}
		if port != "443" || (hostname != "apigw.sberdisk.ru" &&
			hostname != "upload.sberdisk.ru" && hostname != "download.sberdisk.ru") {
			return nil, fmt.Errorf("test denies external network destination")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
	}
	// The mock's self-signed certificate is allowed for this specific
	// isolated test only; no production client option is modified.
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = original }()
	client, err := sdk.NewWithOptions(noNetworkSource{}, sdk.ClientOptions{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := NewSberDiskAdapter(client, writer, root, 4096, DefaultLiveObjectMax)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Match the actual provider: a missing parent is HTTP 422, not an
	// empty directory. The subsequent random-write/final/GC cycle must
	// create its own immutable/final parents before any upload lookup.
	if _, err := client.List(ctx, root+"/chunkfs/missing-parent", 1, 50); !sdk.IsStatus(err, 422) {
		t.Fatalf("emulator failed to model the real missing-parent contract: %v", err)
	}
	state := t.TempDir()
	v, err := Open(Options{Dir: state, BlockBytes: 4096, MaxStageBytes: 8192, Store: adapter})
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 12*4096+17)
	for i := 11; i >= 0; i-- {
		piece := bytes.Repeat([]byte{byte(i + 10)}, 4096)
		copy(want[i*4096:], piece)
		if _, err := v.WriteAt(ctx, piece, int64(i*4096)); err != nil {
			t.Fatalf("chunk write %d: %v", i, err)
		}
	}
	tail := []byte("TEST-FINAL-CONTENT")
	copy(want[len(want)-len(tail):], tail)
	if _, err := v.WriteAt(ctx, tail, int64(len(want)-len(tail))); err != nil {
		t.Fatal(err)
	}
	if err := v.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if got := make([]byte, len(want)); true {
		n, err := v.ReadAt(ctx, got, 0)
		if err != nil || n != len(got) || !bytes.Equal(got, want) {
			t.Fatalf("remote-block readback: %d %v", n, err)
		}
	}
	sha := sha256.Sum256(want)
	key := "final/" + v.VolumeID() + "/complete.bin"
	if err := v.Finalize(ctx, key, int64(len(want)), hex.EncodeToString(sha[:])); err != nil {
		t.Fatal(err)
	}
	if err := v.GarbageCollect(ctx); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, err = Open(Options{Dir: state, BlockBytes: 4096, MaxStageBytes: 8192, Store: adapter})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	got := make([]byte, len(want))
	if n, err := v.ReadAt(ctx, got, 0); err != nil || n != len(want) || !bytes.Equal(got, want) {
		t.Fatalf("final range read after GC %d %v", n, err)
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if mock.uploads < 3 || mock.deletes < 2 {
		t.Fatalf("expected uploads/deletions from SDK: %d %d", mock.uploads, mock.deletes)
	}
	if len(mock.data) != 1 {
		t.Fatalf("wrong final remote object count: %d", len(mock.data))
	}
	if content, ok := mock.data[root+"/"+key]; !ok || !bytes.Equal(content, want) {
		t.Fatal("no correct single provider final object")
	}
	if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatalf("SDK upload journal was not drained: %d %v", len(pending), err)
	}
	t.Logf("V94_LOOPBACK_REAL_SDK_UPLOAD_FINAL_GC_PASS uploads=%d deletes=%d final_bytes=%d", mock.uploads, mock.deletes, len(want))
}

// serveUploadStreaming obtains a short metadata lock to resolve its
// upload session, releases it while consuming multipart bytes, and
// reacquires it only for atomic publication. It intentionally allows
// simultaneous GETs needed by cloud-backed io.Reader.
func (s *localLoopbackCloud) serveUploadStreaming(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if _, err := r.Cookie("Authorization"); err != nil ||
		r.Header.Get("Origin") != "https://files.sberdisk.ru" ||
		r.Header.Get("Language") != "ru" {
		w.WriteHeader(401)
		return
	}
	sid := strings.TrimPrefix(r.URL.Path, "/upload/file/")
	s.mu.Lock()
	session, ok := s.sessions[sid]
	s.mu.Unlock()
	if !ok || r.ContentLength < session.size || len(r.TransferEncoding) != 0 {
		w.WriteHeader(400)
		return
	}
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		w.WriteHeader(400)
		return
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "file" {
		w.WriteHeader(400)
		return
	}
	data, err := io.ReadAll(io.LimitReader(part, DefaultLiveObjectMax+1))
	if err != nil || int64(len(data)) != session.size {
		w.WriteHeader(400)
		return
	}
	field, err := mr.NextPart()
	if err != nil || field.FormName() != "path" {
		w.WriteHeader(400)
		return
	}
	folder, err := io.ReadAll(io.LimitReader(field, 500))
	if err != nil || string(folder) != path.Dir(session.path) {
		w.WriteHeader(400)
		return
	}
	if _, err = mr.NextPart(); !errors.Is(err, io.EOF) {
		w.WriteHeader(400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data[session.path]; ok {
		w.WriteHeader(409)
		return
	}
	s.nextID++
	s.ids[session.path] = s.nextID
	s.data[session.path] = data
	s.uploads++
	delete(s.sessions, sid)
	_, _ = w.Write([]byte("{\"message\":\"local uploaded\"}"))
}
