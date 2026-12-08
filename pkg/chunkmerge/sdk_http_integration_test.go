//go:build sberdisk_offline_lab

package chunkmerge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type mockObject struct {
	id    int64
	bytes []byte
}
type mockCloud struct {
	mu          sync.Mutex
	objects     map[string]mockObject
	pendingName string
	pendingSize int64
	sessions    int
	uploads     int
	readbacks   int
}

func (m *mockCloud) serve(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == "GET" && r.URL.Path == "/files":
		parent := r.URL.Query().Get("parent")
		var list []sdk.Entry
		for k, v := range m.objects {
			if path.Dir(k) == parent {
				list = append(list, sdk.Entry{ID: v.id, Name: path.Base(k), FilePath: parent, Bytes: int64(len(v.bytes))})
			}
		}
		if list == nil {
			list = []sdk.Entry{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": list, "meta": map[string]any{"current_page": 1, "last_page": 1, "total": len(list)}})
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/download/file/"):
		id, e := strconv.ParseInt(path.Base(r.URL.Path), 10, 64)
		if e != nil {
			w.WriteHeader(400)
			return
		}
		for _, v := range m.objects {
			if v.id == id {
				m.readbacks++
				// The download body can block on upload pipe backpressure.
				// Release the metadata mutex before sending multi-MiB data.
				content := v.bytes // mock objects are immutable
				m.mu.Unlock()
				w.Header().Set("Content-Type", "application/octet-stream")
				_, _ = w.Write(content)
				m.mu.Lock()
				return
			}
		}
		w.WriteHeader(404)
	case r.Method == "POST" && r.URL.Path == "/upload/multisessions":
		var request struct {
			Files []sdk.UploadFileSpec `json:"files"`
		}
		if e := json.NewDecoder(r.Body).Decode(&request); e != nil || len(request.Files) != 1 {
			w.WriteHeader(400)
			return
		}
		spec := request.Files[0]
		if spec.Size <= 0 || spec.AutoRename || m.pendingName != "" {
			w.WriteHeader(409)
			return
		}
		if _, exists := m.objects[spec.FilePath]; exists {
			w.WriteHeader(409)
			return
		}
		m.pendingName = spec.FilePath
		m.pendingSize = spec.Size
		m.sessions++
		_, _ = fmt.Fprintf(w, `{"sessions":[{"id":%d,"sessionId":"session-merge-mock","size":%d,"filePath":%q,"fileId":"105"}]}`, spec.ID, spec.Size, spec.FilePath)
	case r.Method == "POST" && r.URL.Path == "/upload/file/session-merge-mock":
		if m.pendingName == "" {
			w.WriteHeader(400)
			return
		}
		// Upload streaming and source GETs run concurrently. Never hold
		// the mock provider's metadata mutex while reading multipart bytes,
		// or the test would invent a deadlock absent from real cloud storage.
		pendingName, pendingSize := m.pendingName, m.pendingSize
		var content []byte
		ok := func() bool {
			m.mu.Unlock()
			defer m.mu.Lock()
			kind, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if e != nil || kind != "multipart/form-data" || r.ContentLength <= pendingSize {
				w.WriteHeader(400)
				return false
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			filePart, e := mr.NextPart()
			if e != nil || filePart.FormName() != "file" {
				w.WriteHeader(400)
				return false
			}
			content, e = io.ReadAll(io.LimitReader(filePart, pendingSize+1))
			if e != nil || int64(len(content)) != pendingSize {
				w.WriteHeader(400)
				return false
			}
			parentPart, e := mr.NextPart()
			if e != nil || parentPart.FormName() != "path" {
				w.WriteHeader(400)
				return false
			}
			parent, e := io.ReadAll(io.LimitReader(parentPart, 512))
			if e != nil || string(parent) != path.Dir(pendingName) {
				w.WriteHeader(400)
				return false
			}
			return true
		}()
		if !ok {
			return
		}
		m.objects[pendingName] = mockObject{id: 105, bytes: content}
		m.pendingName = ""
		m.uploads++
		_, _ = io.WriteString(w, `{"message":"upload confirmed"}`)
	default:
		w.WriteHeader(404)
	}
}

func TestV51ActualSDKHTTPMultiChunkStreamToOneFile(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v51httponly"
	const chunkBytes = 4 << 20
	var parts []Part
	mock := &mockCloud{objects: make(map[string]mockObject)}
	expected := make([]byte, 0, 3*chunkBytes)
	for i := 0; i < 3; i++ {
		content := bytes.Repeat([]byte{byte(0x42 + i)}, chunkBytes)
		id := path.Join(root, fmt.Sprintf("piece-%d.bin", i))
		mock.objects[id] = mockObject{id: int64(i + 1), bytes: content}
		sum := sha256.Sum256(content)
		parts = append(parts, Part{ID: id, Offset: int64(i * chunkBytes), Size: chunkBytes, SHA256: hex.EncodeToString(sum[:]), Verified: true})
		expected = append(expected, content...)
	}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	journal := t.TempDir()
	if e := os.Chmod(journal, 0700); e != nil {
		t.Fatal(e)
	}
	client, writer, e := sdk.NewOfflineLabClientAndWriter(root, journal, server.URL)
	if e != nil {
		t.Fatal(e)
	}
	store, e := NewSberDiskStore(client, writer, root)
	if e != nil {
		t.Fatal(e)
	}
	group, e := PlanFinal(parts, int64(len(expected)))
	if e != nil {
		t.Fatal(e)
	}
	output, e := Merge(context.Background(), store, group, root+"/merged-12mib.bin", 128<<10)
	if e != nil {
		t.Fatal(e)
	}
	if !output.Verified || output.Level != 1 || output.Size != int64(len(expected)) {
		t.Fatal("invalid verified output metadata")
	}
	mock.mu.Lock()
	actual := mock.objects[root+"/merged-12mib.bin"].bytes
	sessions, uploads, readbacks := mock.sessions, mock.uploads, mock.readbacks
	sourceCount := len(mock.objects)
	mock.mu.Unlock()
	if !bytes.Equal(actual, expected) {
		t.Fatal("cloud mock received incorrect stream order/bytes")
	}
	if sessions != 1 || uploads != 1 || readbacks != 4 || sourceCount != 4 {
		t.Fatalf("expected 3 streamed part downloads + 1 independent output SHA256 readback: sessions=%d uploads=%d reads=%d objects=%d", sessions, uploads, readbacks, sourceCount)
	}
}

func TestV52SDKReadOnlyRecoveryOfAcceptedUpload(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v52httponly"
	mock := &mockCloud{objects: make(map[string]mockObject)}
	var parts []Part
	for i := 0; i < 3; i++ {
		content := bytes.Repeat([]byte{byte(0x31 + i)}, 64<<10)
		id := path.Join(root, fmt.Sprintf("chunk-%d.bin", i))
		mock.objects[id] = mockObject{id: int64(i + 1), bytes: content}
		sum := sha256.Sum256(content)
		parts = append(parts, Part{ID: id, Offset: int64(i * len(content)), Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:]), Verified: true})
	}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	client, writer, err := sdk.NewOfflineLabClientAndWriter(root, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	rw, err := NewSberDiskStore(client, writer, root)
	if err != nil {
		t.Fatal(err)
	}
	ro, err := NewSberDiskReadOnlyStore(client, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ro.Upload(context.Background(), root+"/should-not-exist.bin", 1, bytes.NewReader([]byte("x"))); err == nil {
		t.Fatal("read-only store allowed an upload")
	}
	dir := t.TempDir()
	if err = os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	manifestPath := path.Join(dir, "job.json")
	manifest := Manifest{Version: 1, Name: "result.bin", Size: 3 * (64 << 10), Parts: parts}
	if err = SaveAtomic(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	g, err := PlanFinal(parts, manifest.Size)
	if err != nil {
		t.Fatal(err)
	}
	target := root + "/result.bin"
	if _, err = BeginIntent(manifestPath, manifest, "final", target, g); err != nil {
		t.Fatal(err)
	}
	if _, err = Merge(context.Background(), rw, g, target, 128<<10); err != nil {
		t.Fatal(err)
	}
	mock.mu.Lock()
	beforeUploads, beforeSessions, beforeReads := mock.uploads, mock.sessions, mock.readbacks
	mock.mu.Unlock()
	// Original caller crashes here; new process may ONLY read cloud data.
	result, err := ReconcilePending(context.Background(), manifestPath, ro, 128<<10)
	if err != nil {
		t.Fatal(err)
	}
	if result.ID != target || !result.Verified || result.Size != manifest.Size {
		t.Fatalf("wrong result %+v", result)
	}
	mock.mu.Lock()
	afterUploads, afterSessions, afterReads := mock.uploads, mock.sessions, mock.readbacks
	mock.mu.Unlock()
	if beforeUploads != afterUploads || beforeSessions != afterSessions || afterReads-beforeReads != 4 {
		t.Fatalf("reconciliation performed writes or skipped independent readback: uploads=%d/%d sessions=%d/%d readbacks=%d/%d", beforeUploads, afterUploads, beforeSessions, afterSessions, beforeReads, afterReads)
	}
	onDisk, err := Load(manifestPath)
	if err != nil || len(onDisk.Parts) != 1 || onDisk.Parts[0] != result {
		t.Fatalf("invalid manifest: %+v %v", onDisk, err)
	}
	if _, err = InspectIntent(manifestPath); !os.IsNotExist(err) {
		t.Fatalf("pending marker remains: %v", err)
	}
}

func TestV54SDKReadOnlyIngestExistingChunksWithoutCloudMutation(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v54httponly"
	mock := &mockCloud{objects: make(map[string]mockObject)}
	var parts []Part
	for i := 0; i < 3; i++ {
		data := bytes.Repeat([]byte{byte('a' + i)}, 64<<10)
		id := path.Join(root, fmt.Sprintf("piece-%d.bin", i))
		mock.objects[id] = mockObject{id: int64(i + 1), bytes: data}
		sum := sha256.Sum256(data)
		parts = append(parts, Part{ID: id, Offset: int64(i) * int64(len(data)), Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Verified: true})
	}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	client, _, err := sdk.NewOfflineLabClientAndWriter(root, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ro, err := NewSberDiskReadOnlyStore(client, root)
	if err != nil {
		t.Fatal(err)
	}
	manifestDir := t.TempDir()
	if err := os.Chmod(manifestDir, 0700); err != nil {
		t.Fatal(err)
	}
	job := path.Join(manifestDir, "job.json")
	if err := InitializeManifest(job, "movie.mkv", 3*(64<<10)); err != nil {
		t.Fatal(err)
	}
	for _, p := range []Part{parts[2], parts[0], parts[1]} {
		got, err := IngestVerifiedChunk(context.Background(), job, ro, candidate(p), 100<<20)
		if err != nil || got != p {
			t.Fatalf("SDK ingest failure: %+v %v", got, err)
		}
	}
	// Repeating exactly one committed chunk requires no additional HTTP call.
	got, err := IngestVerifiedChunk(context.Background(), job, ro, candidate(parts[0]), 100<<20)
	if err != nil || got != parts[0] {
		t.Fatalf("idempotent SDK ingest: %+v %v", got, err)
	}
	m, err := Load(job)
	if err != nil {
		t.Fatal(err)
	}
	progress, err := m.Progress()
	if err != nil || !progress.Complete || progress.Parts != 3 || progress.RemainingBytes != 0 {
		t.Fatalf("incomplete durable metadata %+v %v", progress, err)
	}
	mock.mu.Lock()
	readbacks, sessions, uploads := mock.readbacks, mock.sessions, mock.uploads
	mock.mu.Unlock()
	if readbacks != 3 || sessions != 0 || uploads != 0 {
		t.Fatalf("ingestion unexpectedly mutated provider or repeated reads: GET=%d sessions=%d uploads=%d", readbacks, sessions, uploads)
	}
}

func TestV55StagedChunkReadOnlySDKRegistrationNoPOST(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v55offline"
	raw := bytes.Repeat([]byte("only-verified-chunks-"), 10000)
	sha := sha256.Sum256(raw)
	expected := hex.EncodeToString(sha[:])
	cloudID := path.Join(root, "prepared-001.bin")
	mock := &mockCloud{objects: map[string]mockObject{cloudID: {id: 1, bytes: raw}}}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	client, _, err := sdk.NewOfflineLabClientAndWriter(root, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ro, err := NewSberDiskReadOnlyStore(client, root)
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	if err := os.Chmod(work, 0700); err != nil {
		t.Fatal(err)
	}
	stageDir := filepath.Join(work, "stage")
	if err := os.Mkdir(stageDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := InitializeStage(stageDir, StageSpec{Offset: 1234, Size: int64(len(raw)), SHA256: expected}, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	for at := 0; at < len(raw); {
		end := at + 20000
		if end > len(raw) {
			end = len(raw)
		}
		if _, err := AppendStageFragment(context.Background(), stageDir, int64(at), raw[at:end]); err != nil {
			t.Fatal(err)
		}
		at = end
	}
	manifest := filepath.Join(work, "manifest.json")
	if err := InitializeManifest(manifest, "movie.mkv", 1234+int64(len(raw))); err != nil {
		t.Fatal(err)
	}
	got, err := RegisterStagedChunk(context.Background(), manifest, stageDir, cloudID, ro, DefaultStageLimit)
	if err != nil || got.SHA256 != expected || got.Offset != 1234 {
		t.Fatalf("staged upload not independently verified: %+v %v", got, err)
	}
	got, err = RegisterStagedChunk(context.Background(), manifest, stageDir, cloudID, ro, DefaultStageLimit)
	if err != nil || got.SHA256 != expected {
		t.Fatalf("duplicate registration broke idempotence: %+v %v", got, err)
	}
	mock.mu.Lock()
	reads, sessions, uploads := mock.readbacks, mock.sessions, mock.uploads
	mock.mu.Unlock()
	if reads != 1 || sessions != 0 || uploads != 0 {
		t.Fatalf("cloud mutation/duplicate reads from read-only stage register: reads=%d sessions=%d uploads=%d", reads, sessions, uploads)
	}
	if _, err := os.Stat(stageData(stageDir)); err != nil {
		t.Fatalf("stage incorrectly deleted: %v", err)
	}
}

func TestV56SparseStageVerifiedSDKReadOnlyNoProviderMutation(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v56loophome"
	payload := bytes.Repeat([]byte("V56 out of order SAFE"), 10500)
	hash := sha256.Sum256(payload)
	expected := hex.EncodeToString(hash[:])
	cloudID := path.Join(root, "random-blocks.bin")
	mock := &mockCloud{objects: map[string]mockObject{cloudID: {id: 1, bytes: payload}}}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	client, _, err := sdk.NewOfflineLabClientAndWriter(root, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ro, err := NewSberDiskReadOnlyStore(client, root)
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	if err := os.Chmod(work, 0700); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(work, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	spec := SparseStageSpec{Version: 1, Offset: 2048, Size: int64(len(payload)), SHA256: expected, BlockBytes: 32768}
	if err := InitializeSparseStage(stage, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(work, "manifest.json")
	if err := InitializeManifest(manifest, "movie.mkv", spec.Offset+spec.Size); err != nil {
		t.Fatal(err)
	}
	// Final block first, then reverse order. The missing bitmap decreases.
	for index := sparseBlockCount(spec) - 1; index >= 0; index-- {
		if _, err := PutSparseBlock(context.Background(), stage, index, sparseBlock(payload, index, spec.BlockBytes)); err != nil {
			t.Fatal(err)
		}
	}
	ready, err := InspectSparseStage(context.Background(), stage)
	if err != nil || !ready.Ready {
		t.Fatalf("assembled stage invalid %+v %v", ready, err)
	}
	part, err := RegisterSparseStage(context.Background(), manifest, stage, cloudID, ro, DefaultStageLimit)
	if err != nil || part.SHA256 != expected {
		t.Fatalf("cloud readback failed: %+v %v", part, err)
	}
	_, err = RegisterSparseStage(context.Background(), manifest, stage, cloudID, ro, DefaultStageLimit)
	if err != nil {
		t.Fatal(err)
	}
	mock.mu.Lock()
	reads, sessions, uploads := mock.readbacks, mock.sessions, mock.uploads
	mock.mu.Unlock()
	if reads != 1 || sessions != 0 || uploads != 0 {
		t.Fatalf("unexpected network mutation/repeated read: readbacks=%d sessions=%d uploads=%d", reads, sessions, uploads)
	}
}

func TestV57SparseReaderStreamsToExistingSDKOfflineUploader(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v57offline"
	raw := bytes.Repeat([]byte("V57 stream no second SSD file."), 32000)
	hash := sha256.Sum256(raw)
	expected := hex.EncodeToString(hash[:])
	cloudID := path.Join(root, "streamed-stage.bin")
	work := t.TempDir()
	if err := os.Chmod(work, 0700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(work, "stage")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	spec := SparseStageSpec{Version: 1, Offset: 0, Size: int64(len(raw)), SHA256: expected, BlockBytes: 64 << 10}
	if err := InitializeSparseStage(dir, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	for i := sparseBlockCount(spec) - 1; i >= 0; i-- {
		if _, err := PutSparseBlock(context.Background(), dir, i, sparseBlock(raw, i, spec.BlockBytes)); err != nil {
			t.Fatal(err)
		}
	}
	mock := &mockCloud{objects: make(map[string]mockObject)}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	client, writer, err := sdk.NewOfflineLabClientAndWriter(root, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	r, gotSpec, err := OpenSparseVerifiedReader(context.Background(), dir)
	if err != nil || gotSpec.Size != int64(len(raw)) {
		t.Fatalf("no verified stream: %+v %v", gotSpec, err)
	}
	obj, uploadErr := writer.Upload(context.Background(), cloudID, "application/octet-stream", gotSpec.Size, r)
	closeErr := r.Close()
	if uploadErr != nil || closeErr != nil {
		t.Fatalf("loopback stream failed upload=%v close=%v", uploadErr, closeErr)
	}
	if obj.Bytes != int64(len(raw)) {
		t.Fatalf("uploaded wrong length: %+v", obj)
	}
	ro, err := NewSberDiskReadOnlyStore(client, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := ro.Verify(context.Background(), cloudID, gotSpec.Size, expected); err != nil {
		t.Fatalf("independent cloud readback failed: %v", err)
	}
	mock.mu.Lock()
	contents := append([]byte(nil), mock.objects[cloudID].bytes...)
	sessions, uploads, reads := mock.sessions, mock.uploads, mock.readbacks
	mock.mu.Unlock()
	if !bytes.Equal(contents, raw) {
		t.Fatal("remote bytes differ from locally verified blocks")
	}
	if sessions != 1 || uploads != 1 || reads != 1 {
		t.Fatalf("unexpected mock SDK activity: sessions=%d uploads=%d readbacks=%d", sessions, uploads, reads)
	}
	if _, err := os.Stat(filepath.Join(dir, "streamed-stage.bin")); !os.IsNotExist(err) {
		t.Fatalf("unexpected full-sized local output: %v", err)
	}
}

func TestV58SparseSDKJournaledUploadAndIndependentReadback(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v58sdk12345"
	raw := bytes.Repeat([]byte("V58-PIPELINE"), 22000)
	sha := sha256.Sum256(raw)
	stageRoot := t.TempDir()
	if err := os.Chmod(stageRoot, 0700); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(stageRoot, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	spec := SparseStageSpec{Version: 1, Offset: 700, Size: int64(len(raw)), SHA256: hex.EncodeToString(sha[:]), BlockBytes: 32 << 10}
	if err := InitializeSparseStage(stage, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	for i := sparseBlockCount(spec) - 1; i >= 0; i-- {
		if _, err := PutSparseBlock(context.Background(), stage, i, sparseBlock(raw, i, spec.BlockBytes)); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(stageRoot, "manifest.json")
	if err := InitializeManifest(manifest, "movie.mkv", spec.Offset+spec.Size+300); err != nil {
		t.Fatal(err)
	}
	mock := &mockCloud{objects: map[string]mockObject{}}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	client, writer, err := sdk.NewOfflineLabClientAndWriter(root, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewSberDiskStore(client, writer, root)
	if err != nil {
		t.Fatal(err)
	}
	part, err := UploadSparseStage(context.Background(), manifest, stage, root+"/from-stage.bin", root, store, DefaultStageLimit)
	if err != nil || part.ID != root+"/from-stage.bin" {
		t.Fatalf("SDK stage upload failed %+v %v", part, err)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 1 || m.Parts[0] != part {
		t.Fatalf("manifest not committed after GET: %+v %v", m, err)
	}
	if _, err := os.Lstat(intentPath(manifest)); !os.IsNotExist(err) {
		t.Fatalf("intent persisted after confirmed complete: %v", err)
	}
	mock.mu.Lock()
	sessions, uploads, readbacks := mock.sessions, mock.uploads, mock.readbacks
	cloudBytes := append([]byte(nil), mock.objects[root+"/from-stage.bin"].bytes...)
	mock.mu.Unlock()
	if sessions != 1 || uploads != 1 || readbacks != 1 || !bytes.Equal(cloudBytes, raw) {
		t.Fatalf("incorrect cloud side effects sessions=%d uploads=%d GET=%d", sessions, uploads, readbacks)
	}
}
func TestV58SparseSDKLostUploadResponseReconcilesGETOnly(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	const root = "/_go_sberdisk_rwtest_v58lostreply"
	raw := bytes.Repeat([]byte("no_duplicate_posts"), 14000)
	sha := sha256.Sum256(raw)
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(dir, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	spec := SparseStageSpec{Version: 1, Offset: 123, Size: int64(len(raw)), SHA256: hex.EncodeToString(sha[:]), BlockBytes: 32 << 10}
	if err := InitializeSparseStage(stage, spec, DefaultStageLimit); err != nil {
		t.Fatal(err)
	}
	for i := sparseBlockCount(spec) - 1; i >= 0; i-- {
		if _, err := PutSparseBlock(context.Background(), stage, i, sparseBlock(raw, i, spec.BlockBytes)); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(dir, "manifest.json")
	if err := InitializeManifest(manifest, "movie.mkv", spec.Offset+spec.Size); err != nil {
		t.Fatal(err)
	}
	mock := &mockCloud{objects: map[string]mockObject{}}
	// The mock receives + stores the entire uploaded object, then drops
	// the HTTP response to emulate a network disconnect at the worst time.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/upload/file/") {
			drop := &discardUploadResponse{headers: make(http.Header)}
			mock.serve(drop, r)
			panic(http.ErrAbortHandler)
		}
		mock.serve(w, r)
	}))
	defer server.Close()
	journal := t.TempDir()
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	client, writer, err := sdk.NewOfflineLabClientAndWriter(root, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewSberDiskStore(client, writer, root)
	if err != nil {
		t.Fatal(err)
	}
	target := root + "/lost-reply.bin"
	_, err = UploadSparseStage(context.Background(), manifest, stage, target, root, store, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("lost response did not preserve intent: %v", err)
	}
	if _, err := InspectIntent(manifest); err != nil {
		t.Fatalf("no durable pending marker: %v", err)
	}
	mock.mu.Lock()
	beforeSessions, beforeUploads := mock.sessions, mock.uploads
	data := append([]byte(nil), mock.objects[target].bytes...)
	mock.mu.Unlock()
	if beforeSessions != 1 || beforeUploads != 1 || !bytes.Equal(data, raw) {
		t.Fatalf("mock did not accept full upload before disconnect: sessions=%d uploads=%d", beforeSessions, beforeUploads)
	}
	// New caller is blocked by on-disk pending before reaching the writer.
	_, err = UploadSparseStage(context.Background(), manifest, stage, target, root, store, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("cloud retry not blocked: %v", err)
	}
	ro, err := NewSberDiskReadOnlyStore(client, root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReconcileSparseUploadPending(context.Background(), manifest, stage, root, ro, DefaultStageLimit)
	if err != nil || got.ID != target || !got.Verified {
		t.Fatalf("read-only pending recovery failed: %+v %v", got, err)
	}
	mock.mu.Lock()
	afterSessions, afterUploads, readbacks := mock.sessions, mock.uploads, mock.readbacks
	mock.mu.Unlock()
	if afterSessions != 1 || afterUploads != 1 || readbacks != 1 {
		t.Fatalf("read-only recovery sent another POST: sessions=%d uploads=%d GET=%d", afterSessions, afterUploads, readbacks)
	}
	if _, err := os.Stat(intentPath(manifest)); !os.IsNotExist(err) {
		t.Fatalf("pending marker not released: %v", err)
	}
}

type discardUploadResponse struct{ headers http.Header }

func (w *discardUploadResponse) Header() http.Header         { return w.headers }
func (w *discardUploadResponse) Write(p []byte) (int, error) { return len(p), nil }
func (w *discardUploadResponse) WriteHeader(statusCode int)  {}

func TestV60ActualSDKHTTPReadOnlyQuarantineReviewNeverPOST(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	manifest, stage, journal, marker, spec, mockLocal := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, spec.SHA256)
	mock := &mockCloud{objects: map[string]mockObject{
		testStageTarget: {id: 1, bytes: mockLocal.objects[testStageTarget]},
	}}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	client, _, err := sdk.NewOfflineLabClientAndWriter(testStageRoot, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ro, err := NewSberDiskReadOnlyStore(client, testStageRoot)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, ro, DefaultStageLimit)
	if err != nil || review.SDKQuarantine != "recorded_match" ||
		review.CloudVerification != "verified" || !review.ManualReviewRequired ||
		!review.LocalSourceVerified {
		t.Fatalf("SDK quarantine check failed: %+v %v", review, err)
	}
	mock.mu.Lock()
	reads, sessions, uploads := mock.readbacks, mock.sessions, mock.uploads
	mock.mu.Unlock()
	if reads != 1 || sessions != 0 || uploads != 0 {
		t.Fatalf("read-only review mutated SDK mock: GET=%d sessions=%d uploads=%d", reads, sessions, uploads)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("review removed SDK marker", err)
	}
	if _, err := InspectIntent(manifest); err != nil {
		t.Fatal("review removed application pending", err)
	}
}

func TestV61VerifiedSparsePruneOverActualSDKLoopbackGETOnly(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	manifest, stage, journal, spec, local := v61PruneFixture(t)
	mock := &mockCloud{objects: map[string]mockObject{
		testStageTarget: {id: 1, bytes: local.objects[testStageTarget]},
	}}
	server := httptest.NewServer(http.HandlerFunc(mock.serve))
	defer server.Close()
	client, _, err := sdk.NewOfflineLabClientAndWriter(testStageRoot, journal, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ro, err := NewSberDiskReadOnlyStore(client, testStageRoot)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := CheckSparsePruneEligible(context.Background(), manifest, stage, testStageRoot, journal, ro, DefaultStageLimit)
	if err != nil || plan.Bytes != spec.Size || !plan.CloudReadbackVerified {
		t.Fatalf("read-only SDK plan failed %+v %v", plan, err)
	}
	if _, err := os.Stat(sparseSpecPath(stage)); err != nil {
		t.Fatal("plan deleted local stage", err)
	}
	done, err := PruneVerifiedSparseStage(context.Background(), manifest, stage, testStageRoot, journal, ro, DefaultStageLimit, true)
	if err != nil || done.Bytes != spec.Size {
		t.Fatalf("approved local cleanup failed %+v %v", done, err)
	}
	if _, err := os.Stat(sparseSpecPath(stage)); !os.IsNotExist(err) {
		t.Fatalf("local stage descriptor not removed: %v", err)
	}
	mock.mu.Lock()
	reads, sessions, uploads := mock.readbacks, mock.sessions, mock.uploads
	mock.mu.Unlock()
	if reads != 2 || sessions != 0 || uploads != 0 {
		t.Fatalf("local cleanup unexpectedly mutated cloud: GET=%d sessions=%d uploads=%d", reads, sessions, uploads)
	}
}
