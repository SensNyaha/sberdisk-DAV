//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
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
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// V96 FUSE+SDK HTTPS emulator. All network dials target a local TLS
// server; no SDK request or credentials are allowed to leave the container.
type v96Cloud struct {
	mu    sync.Mutex
	files map[string][]byte
	// Large lifecycle fixtures keep payloads on disk so the TLS emulator does
	// not consume the memory being measured by the race/resource test.
	spoolDir   string
	diskFiles  map[string]string
	diskSizes  map[string]int64
	trashFiles map[int64]string
	ids        map[string]int64
	dirs       map[string]int64
	sessions   map[string]string
	sizes      map[string]int64
	next       int64
	uploads    int
	deletes    int
	purges     int
	trash      map[int64]sdk.Entry
	// Configured before serving; large loopback profiles explicitly opt in.
	maxUploadBytes int64
	quotaBytes     int64
	createdAt      string
	finalReads     int
	coldCutFinalID int64
	coldCutGETs    int

	visibilityDelay *v96ChunkVisibilityDelay
	signedReset     *v96ChunkSignedReset
}

// Covered by v96Cloud.mu. Only the first successful source multipart is
// hidden from listing. Its bytes and normal acknowledgment are retained.
type v96ChunkVisibilityDelay struct {
	duration           time.Duration
	until              time.Time
	file, session, sha string
	id                 int64
	misses, replays    int
}

// Covered by v96Cloud.mu. Only the first signed read of the first source
// upload is reset, after dispatch and before response headers.
type v96ChunkSignedReset struct {
	file, session, sha string
	id                 int64
	gets, replays      int
	first, second      string
	err                error
}

func resetFixtureTLSConnection(w http.ResponseWriter) error {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return err
	}
	raw := conn.(*tls.Conn).NetConn().(*net.TCPConn)
	return errors.Join(raw.SetLinger(0), raw.Close())
}

const v96ColdCutRange = "bytes=1048576-2097151"

func newV96Cloud() *v96Cloud {
	return &v96Cloud{files: map[string][]byte{}, ids: map[string]int64{}, dirs: map[string]int64{"/_go_sberdisk_rwtest_v96mockonly": 1}, next: 1,
		quotaBytes: 1 << 30,
		sessions:   map[string]string{}, sizes: map[string]int64{}, trash: map[int64]sdk.Entry{},
		diskFiles: map[string]string{}, diskSizes: map[string]int64{}, trashFiles: map[int64]string{}}
}

func (m *v96Cloud) fileSize(name string) int64 {
	if size, ok := m.diskSizes[name]; ok {
		return size
	}
	return int64(len(m.files[name]))
}
func (m *v96Cloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	signedID, signed := strings.CutPrefix(r.URL.Path, "/signed/")
	if _, err := r.Cookie("Authorization"); err != nil ||
		(!signed && (r.Header.Get("Origin") != "https://files.sberdisk.ru" || r.Header.Get("Language") != "ru")) {
		http.Error(w, "mock credentials or header missing", 401)
		return
	}
	if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/upload/file/") {
		m.upload(w, r)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == "GET" && r.URL.Path == "/quote":
		used := int64(0)
		for name := range m.files {
			used += m.fileSize(name)
		}
		for _, e := range m.trash {
			used += e.Bytes
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"all": map[string]int64{"bytes": m.quotaBytes}, "used": map[string]int64{"bytes": used}})
	case r.Method == "POST" && r.URL.Path == "/trash/files/delete":
		var b struct {
			IDs []string `json:"fileIds"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&b) != nil || len(b.IDs) != 1 {
			w.WriteHeader(400)
			return
		}
		id, err := strconv.ParseInt(b.IDs[0], 10, 64)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		if _, ok := m.trash[id]; !ok {
			w.WriteHeader(404)
			return
		}
		if path := m.trashFiles[id]; path != "" {
			if err := os.Remove(path); err != nil {
				w.WriteHeader(500)
				return
			}
			delete(m.trashFiles, id)
		}
		delete(m.trash, id)
		m.purges++
		_, _ = w.Write([]byte(`{}`))
	case r.Method == "GET" && r.URL.Path == "/files":
		if r.URL.Query().Get("filesGroups[]") == "Trash" {
			page, pageErr := strconv.Atoi(r.URL.Query().Get("page"))
			count, countErr := strconv.Atoi(r.URL.Query().Get("cnt"))
			if pageErr != nil || countErr != nil || page < 1 || page > 100 || count < 1 || count > 100 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			data := make([]sdk.Entry, 0, len(m.trash))
			for _, e := range m.trash {
				data = append(data, e)
			}
			sort.Slice(data, func(i, j int) bool { return data[i].ID < data[j].ID })
			first := min((page-1)*count, len(data))
			last := min(first+count, len(data))
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data[first:last], "meta": map[string]any{
				"current_page": page, "last_page": max(1, (len(data)+count-1)/count), "total": len(data),
			}})
			return
		}
		parent := r.URL.Query().Get("parent")
		if parent != "/" {
			if _, ok := m.dirs[parent]; !ok {
				w.WriteHeader(422)
				return
			}
		}
		data := []sdk.Entry{}
		for name, id := range m.dirs {
			if filepath.Dir(name) == parent {
				data = append(data, sdk.Entry{ID: id, Name: filepath.Base(name), FilePath: parent, IsFolder: true})
			}
		}
		for name := range m.files {
			if filepath.Dir(name) == parent {
				delay := m.visibilityDelay
				if delay != nil && name == delay.file && time.Now().Before(delay.until) {
					delay.misses++
					continue
				}
				entry := sdk.Entry{ID: m.ids[name], Name: filepath.Base(name),
					FilePath: parent, Bytes: m.fileSize(name), IsFolder: false, CreatedAt: m.createdAt}
				if fault := m.signedReset; fault != nil && name == fault.file {
					entry.DownloadURL = fmt.Sprintf("https://download.sberdisk.ru/signed/%d", entry.ID)
				}
				data = append(data, entry)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data,
			"meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(data)}})
	case r.Method == "POST" && r.URL.Path == "/files/create":
		var b struct {
			FileName, FilePath string
			AutoRename         bool
		}
		if json.NewDecoder(r.Body).Decode(&b) != nil || b.AutoRename || filepath.Base(b.FileName) != b.FileName {
			w.WriteHeader(400)
			return
		}
		if _, ok := m.dirs[b.FilePath]; !ok {
			w.WriteHeader(422)
			return
		}
		name := filepath.Join(b.FilePath, b.FileName)
		if _, ok := m.dirs[name]; ok {
			w.WriteHeader(409)
			return
		}
		m.next++
		m.dirs[name] = m.next
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"operationId":"mock-mkdir","payload":{"message":"ok"}}`))
	case r.Method == "GET" && (signed || strings.HasPrefix(r.URL.Path, "/download/file/")):
		idText := strings.TrimPrefix(r.URL.Path, "/download/file/")
		if signed {
			idText = signedID
		}
		id, err := strconv.ParseInt(idText, 10, 64)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		var body []byte
		var foundName string
		found := false
		for name, n := range m.ids {
			if n == id {
				if strings.Contains(name, "/files/") {
					m.finalReads++
				}
				body = m.files[name]
				foundName = name
				found = true
				break
			}
		}
		if !found {
			w.WriteHeader(404)
			return
		}
		fault := m.signedReset
		hasSignedURL := fault != nil && id == fault.id
		if signed != hasSignedURL {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if signed {
			fault.gets++
			switch fault.gets {
			case 1:
				fault.first = r.RemoteAddr
				fault.err = resetFixtureTLSConnection(w)
				return
			case 2:
				fault.second = r.RemoteAddr
			}
		}
		if id == m.coldCutFinalID && r.Header.Get("Range") == v96ColdCutRange {
			m.coldCutGETs++
			if m.coldCutGETs == 1 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 1048576-2097151/%d", m.fileSize(foundName)))
				w.Header().Set("Content-Length", strconv.Itoa(1<<20))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(make([]byte, 1024))
				w.(http.Flusher).Flush()
				return
			}
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		if path := m.diskFiles[foundName]; path != "" {
			file, err := os.Open(path)
			if err != nil {
				w.WriteHeader(500)
				return
			}
			defer file.Close()
			http.ServeContent(w, r, "", time.Time{}, file)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
	case r.Method == "POST" && r.URL.Path == "/upload/multisessions":
		var b struct {
			Files []sdk.UploadFileSpec `json:"files"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&b) != nil || len(b.Files) != 1 {
			w.WriteHeader(400)
			return
		}
		request := b.Files[0]
		if delay := m.visibilityDelay; delay != nil && request.FilePath == delay.file {
			delay.replays++
		}
		if fault := m.signedReset; fault != nil && request.FilePath == fault.file {
			fault.replays++
		}
		if _, ok := m.dirs[filepath.Dir(request.FilePath)]; !ok {
			w.WriteHeader(422)
			return
		}
		if !strings.HasPrefix(request.FilePath, "/_go_sberdisk_rwtest_v96mockonly/") ||
			request.AutoRename || !request.CreatesFolders || request.Size < 0 {
			w.WriteHeader(400)
			return
		}
		if _, ok := m.files[request.FilePath]; ok {
			w.WriteHeader(409)
			return
		}
		m.next++
		sid := fmt.Sprintf("v96-session-%d", m.next)
		m.sessions[sid] = request.FilePath
		m.sizes[sid] = request.Size
		_ = json.NewEncoder(w).Encode(map[string]any{"sessions": []map[string]any{{
			"id": request.ID, "sessionId": sid, "size": request.Size,
			"filePath": request.FilePath, "fileId": "local-id",
		}}})
	case r.Method == "POST" && r.URL.Path == "/files/delete":
		var b struct {
			IDs []string `json:"fileIds"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&b) != nil || len(b.IDs) != 1 {
			w.WriteHeader(400)
			return
		}
		id, err := strconv.ParseInt(b.IDs[0], 10, 64)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		found := false
		for name, n := range m.ids {
			if n == id {
				m.trash[n] = sdk.Entry{ID: n, Name: filepath.Base(name), FilePath: "/", Bytes: m.fileSize(name)}
				if path := m.diskFiles[name]; path != "" {
					m.trashFiles[n] = path
					delete(m.diskFiles, name)
					delete(m.diskSizes, name)
				}
				delete(m.ids, name)
				delete(m.files, name)
				found = true
				break
			}
		}
		if !found {
			w.WriteHeader(404)
			return
		}
		m.deletes++
		_, _ = w.Write([]byte(`{"operationId":"mock-del","payload":{"message":"ok"}}`))
	default:
		w.WriteHeader(404)
	}
}

// Never hold mutex while reading POST body: finalizer concurrently GETs
// already published chunks through the same HTTPS endpoint.
func (m *v96Cloud) upload(w http.ResponseWriter, r *http.Request) {
	sid := strings.TrimPrefix(r.URL.Path, "/upload/file/")
	m.mu.Lock()
	if delay := m.visibilityDelay; delay != nil && sid == delay.session {
		delay.replays++
	}
	if fault := m.signedReset; fault != nil && sid == fault.session {
		fault.replays++
	}
	name, found := m.sessions[sid]
	size := m.sizes[sid]
	m.mu.Unlock()
	if !found || r.ContentLength <= size || len(r.TransferEncoding) > 0 {
		w.WriteHeader(400)
		return
	}
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		w.WriteHeader(400)
		return
	}
	reader := multipart.NewReader(r.Body, params["boundary"])
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" {
		w.WriteHeader(400)
		return
	}
	limit := m.maxUploadBytes
	if limit == 0 {
		limit = 100_000_000
	}
	var data []byte
	var diskPath string
	if m.spoolDir == "" {
		data, err = io.ReadAll(io.LimitReader(part, limit+1))
		if err != nil || int64(len(data)) != size {
			w.WriteHeader(400)
			return
		}
	} else {
		file, createErr := os.CreateTemp(m.spoolDir, "upload-*")
		if createErr != nil {
			w.WriteHeader(500)
			return
		}
		diskPath = file.Name()
		defer func() {
			if diskPath != "" {
				os.Remove(diskPath)
			}
		}()
		var n int64
		n, err = io.Copy(file, io.LimitReader(part, limit+1))
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			w.WriteHeader(500)
			return
		}
		if n != size {
			w.WriteHeader(400)
			return
		}
	}
	dirPart, err := reader.NextPart()
	if err != nil || dirPart.FormName() != "path" {
		w.WriteHeader(400)
		return
	}
	dirname, err := io.ReadAll(io.LimitReader(dirPart, 512))
	if err != nil || string(dirname) != filepath.Dir(name) {
		w.WriteHeader(400)
		return
	}
	if _, err = reader.NextPart(); !errors.Is(err, io.EOF) {
		w.WriteHeader(400)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.files[name]; exists {
		w.WriteHeader(409)
		return
	}
	m.next++
	m.files[name] = data
	if diskPath != "" {
		m.diskFiles[name] = diskPath
		m.diskSizes[name] = size
		diskPath = ""
	}
	m.ids[name] = m.next
	m.uploads++
	if delay := m.visibilityDelay; delay != nil && delay.file == "" && strings.Contains(name, "/chunkfs/") {
		delay.file, delay.session, delay.id = name, sid, m.next
		delay.sha = reviewSHA(data)
		delay.until = time.Now().Add(delay.duration)
	}
	if fault := m.signedReset; fault != nil && fault.file == "" && strings.Contains(name, "/chunkfs/") {
		fault.file, fault.session, fault.id = name, sid, m.next
		fault.sha = reviewSHA(data)
	}
	delete(m.sessions, sid)
	delete(m.sizes, sid)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"message":"ok"}`))
}

type v96Creds struct{}

func (v96Creds) Credentials(context.Context) (sdk.Credentials, error) {
	return sdk.Credentials{Authorization: "only-offline-loopback-fixture"}, nil
}
func TestV96RealKernelFUSEThroughSDKLoopback(t *testing.T) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Skip("no kernel FUSE device")
	}
	if _, err := exec.LookPath("fusermount3"); err != nil {
		t.Skip("no fusermount3")
	}
	mock := newV96Cloud()
	server := httptest.NewTLSServer(mock)
	defer server.Close()
	addr := server.Listener.Addr().String()
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, hostport string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(hostport)
		if err != nil || port != "443" ||
			!(host == "apigw.sberdisk.ru" || host == "upload.sberdisk.ru" || host == "download.sberdisk.ru") {
			return nil, fmt.Errorf("v96 test rejects all external network")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
	}
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = original }()
	client, err := sdk.New(v96Creds{})
	if err != nil {
		t.Fatal(err)
	}
	root := "/_go_sberdisk_rwtest_v96mockonly"
	private := t.TempDir()
	state := filepath.Join(private, "state")
	journal := filepath.Join(private, "journal")
	mountpoint := filepath.Join(private, "mnt")
	for _, p := range []string{state, journal, mountpoint} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, writer, root, 4096, 100_000_000)
	if err != nil {
		t.Fatal(err)
	}
	// A failed assertion must not leak a mounted FUSE filesystem across tests.
	t.Cleanup(func() {
		if exec.Command("mountpoint", "-q", mountpoint).Run() == nil {
			_ = exec.Command("fusermount3", "-uz", mountpoint).Run()
		}
	})
	start := func() chan error {
		done := make(chan error, 1)
		go func() { done <- runMultiWithStore(mountpoint, state, adapter, 4096, 8192, 8192, 100_000_000) }()
		for i := 0; i < 60; i++ {
			if exec.Command("mountpoint", "-q", mountpoint).Run() == nil {
				return done
			}
			select {
			case err := <-done:
				t.Fatalf("FUSE exited early: %v", err)
			default:
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("FUSE mock mount timeout")
		return done
	}
	stop := func(done chan error) {
		if out, err := exec.Command("fusermount3", "-u", mountpoint).CombinedOutput(); err != nil {
			t.Fatalf("mock FUSE unmount: %v %s", err, out)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("mock FUSE server still running")
		}
	}
	done := start()
	folder := filepath.Join(mountpoint, "Release")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(folder, "episode.mkv")
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	const size = 24*4096 + 117
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	want := make([]byte, size)
	for i := 23; i >= 0; i-- {
		piece := bytes.Repeat([]byte{byte(i + 1)}, 4096)
		copy(want[i*4096:], piece)
		if n, e := f.WriteAt(piece, int64(i*4096)); e != nil || n != 4096 {
			t.Fatalf("real FUSE cloud-adapter write: %d %v", n, e)
		}
	}
	copy(want[size-4:], []byte("LAST"))
	if _, err := f.WriteAt([]byte("LAST"), size-4); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filename)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("real FUSE read differs via SDK mock:", err)
	}
	stop(done)
	sha := sha256.Sum256(want)
	expected := hex.EncodeToString(sha[:])
	if err := runStoreAction("finalize", state, adapter, "Release/episode.mkv",
		expected, size, 4096, 8192, 8192, 100_000_000, true, false); err != nil {
		t.Fatal(err)
	}
	if err := runStoreAction("cleanup", state, adapter, "Release/episode.mkv",
		expected, size, 4096, 8192, 8192, 100_000_000, false, true); err != nil {
		t.Fatal(err)
	}
	done = start()
	got, err = os.ReadFile(filename)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("post-GC readback via kernel FUSE:", err)
	}
	stop(done)
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if mock.uploads < 2 || mock.deletes < 1 || len(mock.files) != 1 {
		t.Fatalf("expected only one completed final object: uploads=%d deletes=%d files=%d",
			mock.uploads, mock.deletes, len(mock.files))
	}
	for key, content := range mock.files {
		if !strings.HasPrefix(key, root+"/final/") || !bytes.Equal(content, want) {
			t.Fatal("unexpected final cloud file or corrupt content")
		}
	}
	if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatalf("pending SDK journal after FUSE stream: %v count=%d", err, len(pending))
	}
	t.Logf("V96_KERNEL_FUSE_REAL_SDK_LOOPBACK_FINAL_GC_PASS bytes=%d uploads=%d deletes=%d",
		size, mock.uploads, mock.deletes)
}
