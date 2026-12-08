// sberdisk-live-canary exercises the REAL provider SDK on the authorized
// Windows host without transferring Authorization cookies to Linux/Docker.
// This is a restricted 1 MiB backend contract test, NOT a FUSE replacement.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const (
	blockSize  = 128 << 10
	blockCount = 8
	finalSize  = blockSize * blockCount
)

var idPattern = regexp.MustCompile(`^v104live[a-z0-9]{9,25}$`)

type credentialFile struct{ path string }

func (s credentialFile) Credentials(ctx context.Context) (sdk.Credentials, error) {
	if err := ctx.Err(); err != nil {
		return sdk.Credentials{}, err
	}
	info, err := os.Lstat(s.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 20 || info.Size() > 16<<10 {
		return sdk.Credentials{}, errors.New("private credential file unavailable")
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return sdk.Credentials{}, errors.New("credential read failed")
	}
	var c sdk.Credentials
	if json.Unmarshal(b, &c) != nil || c.Authorization == "" ||
		strings.ContainsAny(c.Authorization, "\r\n\t ") {
		return sdk.Credentials{}, errors.New("invalid local credential structure")
	}
	return c, nil
}

type canaryReceipt struct {
	Version int    `json:"version"`
	Root    string `json:"root"`
	ID      string `json:"id"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}
type stats struct {
	All struct {
		Bytes int64 `json:"bytes"`
	} `json:"all"`
	Used struct {
		Bytes int64 `json:"bytes"`
	} `json:"used"`
	Categories struct {
		Trash struct {
			Bytes int64 `json:"bytes"`
		} `json:"trash"`
	} `json:"categories"`
}

func quota(ctx context.Context, c *sdk.Client) (stats, error) {
	raw, err := c.QuoteRaw(ctx)
	if err != nil {
		return stats{}, err
	}
	var q stats
	if json.Unmarshal(raw, &q) != nil || q.All.Bytes <= 0 || q.Used.Bytes < 0 || q.Used.Bytes > q.All.Bytes {
		return stats{}, errors.New("invalid quote response")
	}
	return q, nil
}
func sample(id string, number int) []byte {
	p := make([]byte, blockSize)
	for at := 0; at < len(p); at += 32 {
		sum := sha256.Sum256([]byte("v104-live-canary:" + id + ":" + strconv.Itoa(number) + ":" + strconv.Itoa(at)))
		copy(p[at:], sum[:])
	}
	return p
}
func checksum(id string) string {
	h := sha256.New()
	for i := 0; i < blockCount; i++ {
		_, _ = h.Write(sample(id, i))
	}
	return hex.EncodeToString(h.Sum(nil))
}
func chunkKey(id string, i int) string { return fmt.Sprintf("chunkfs/%s/part-%02d.bin", id, i) }
func finalKey(id string) string        { return "final/" + id + "/ordinary.bin" }
func directProbeKey(id string) string  { return "final/" + id + "/ordinary-buffered-probe.bin" }
func prefetchKey(id string) string     { return "final/" + id + "/ordinary-prefetch-v105.bin" }
func privateState(state string, create bool) error {
	if state == "" || !filepath.IsAbs(state) {
		return errors.New("state must be absolute")
	}
	if create {
		if err := os.Mkdir(state, 0700); err != nil {
			return err
		}
	} else {
		st, err := os.Lstat(state)
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return errors.New("invalid state directory")
		}
	}
	return os.MkdirAll(filepath.Join(state, "sdk-journal"), 0700)
}
func saveReceipt(state string, r canaryReceipt) error {
	f, err := os.OpenFile(filepath.Join(state, "receipt.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	body, err := json.Marshal(r)
	if err == nil {
		_, err = f.Write(append(body, '\n'))
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}
func loadReceipt(state, root, id string) (canaryReceipt, error) {
	b, err := os.ReadFile(filepath.Join(state, "receipt.json"))
	if err != nil {
		return canaryReceipt{}, err
	}
	var r canaryReceipt
	if json.Unmarshal(b, &r) != nil || r.Version != 1 || r.Root != root || r.ID != id ||
		r.Bytes != finalSize || r.SHA256 != checksum(id) {
		return canaryReceipt{}, errors.New("state receipt conflicts with requested canary")
	}
	return r, nil
}
func verifyKey(ctx context.Context, s *chunkfs.SberDiskAdapter, id, key string) (int64, error) {
	r, err := s.OpenFinal(ctx, key)
	if err != nil {
		return 0, err
	}
	h := sha256.New()
	n, readErr := io.CopyBuffer(h, r, make([]byte, 128<<10))
	closeErr := r.Close()
	if readErr != nil {
		return n, readErr
	}
	if closeErr != nil {
		return n, closeErr
	}
	if n != finalSize || hex.EncodeToString(h.Sum(nil)) != checksum(id) {
		return n, errors.New("independent final SHA-256 or size mismatch")
	}
	// A real final object must also support byte-range reads after publish.
	page := make([]byte, 1024)
	at := int64(blockSize + 1234)
	read, err := s.ReadFinalAt(ctx, key, page, at)
	if err != nil || read != len(page) || !bytes.Equal(page, sample(id, 1)[1234:1234+1024]) {
		return n, errors.New("provider range read not verified")
	}
	return n, nil
}
func verify(ctx context.Context, s *chunkfs.SberDiskAdapter, id string) (int64, error) {
	return verifyKey(ctx, s, id, finalKey(id))
}
func doProbeDirect(ctx context.Context, s *chunkfs.SberDiskAdapter, id string) error {
	// The original "ordinary.bin" upload is quarantined after HTTP 502.
	// This intentionally uses a DIFFERENT path and never retries its POST.
	// Build a 1 MiB local source from verified remote chunk GETs to
	// distinguish a slow provider-stream source from multipart API failure.
	source := make([]byte, 0, finalSize)
	for i := 0; i < blockCount; i++ {
		p, err := s.Get(ctx, chunkKey(id, i))
		if err != nil {
			return err
		}
		if !bytes.Equal(p, sample(id, i)) {
			return errors.New("provider chunk mismatches deterministic source")
		}
		source = append(source, p...)
	}
	if len(source) != finalSize {
		return errors.New("buffered test source size mismatch")
	}
	fmt.Println("LIVE_DIAGNOSTIC_BUFFERED_FINAL_STARTED")
	if err := s.PutStreamOnce(ctx, directProbeKey(id), finalSize, bytes.NewReader(source)); err != nil {
		return err
	}
	n, err := verifyKey(ctx, s, id, directProbeKey(id))
	if err != nil || n != finalSize {
		return errors.New("buffered final independent verification failed")
	}
	fmt.Println("V104_LIVE_BUFFERED_FINAL_PROBE_VERIFIED")
	return nil
}
func cloudStream(ctx context.Context, s *chunkfs.SberDiskAdapter, id string) *io.PipeReader {
	r, w := io.Pipe()
	go func() {
		for i := 0; i < blockCount; i++ {
			actual, err := s.Get(ctx, chunkKey(id, i))
			if err != nil {
				w.CloseWithError(err)
				return
			}
			expected := sample(id, i)
			if !bytes.Equal(actual, expected) {
				w.CloseWithError(errors.New("remote chunk SHA-256 mismatch"))
				return
			}
			if _, err := w.Write(actual); err != nil {
				w.CloseWithError(err)
				return
			}
		}
		_ = w.Close()
	}()
	return r
}
func doWriteChunks(ctx context.Context, s *chunkfs.SberDiskAdapter, w *sdk.SandboxWriter, state, root, id string) error {
	receipt := canaryReceipt{Version: 1, Root: root, ID: id, Bytes: finalSize, SHA256: checksum(id)}
	// O_EXCL receipt BEFORE the first possible cloud POST. Reusing this ID
	// after any failure is forbidden, including a lost upload response.
	if err := saveReceipt(state, receipt); err != nil {
		return err
	}
	// The real provider returns 422 for listing children of a parent
	// that does not exist. Explicitly create the scoped parents first,
	// one at a time, rather than trusting createsFolders on upload.
	for _, dir := range []string{root + "/chunkfs", root + "/chunkfs/" + id, root + "/final", root + "/final/" + id} {
		fmt.Println("LIVE_SANDBOX_DIRECTORY_PREFLIGHT")
		if err := w.EnsureDirectory(ctx, dir); err != nil {
			return err
		}
	}
	for i := 0; i < blockCount; i++ {
		p := sample(id, i)
		fmt.Printf("LIVE_CHUNK_UPLOAD_STARTED index=%d\n", i)
		if err := s.PutOnce(ctx, chunkKey(id, i), p); err != nil {
			return err
		}
		got, err := s.Get(ctx, chunkKey(id, i))
		if err != nil || !bytes.Equal(got, p) {
			return errors.New("chunk upload independent readback failed")
		}
		fmt.Printf("LIVE_CHUNK_VERIFIED index=%d bytes=%d\n", i, len(p))
	}
	fmt.Println("V105_LIVE_SOURCE_CHUNKS_COMPLETE")
	return nil
}
func doWrite(ctx context.Context, s *chunkfs.SberDiskAdapter, w *sdk.SandboxWriter, state, root, id string) error {
	if err := doWriteChunks(ctx, s, w, state, root, id); err != nil {
		return err
	}
	receipt := canaryReceipt{SHA256: checksum(id)}
	fmt.Println("LIVE_FINAL_STREAM_UPLOAD_STARTED")
	if err := s.PutStreamOnce(ctx, finalKey(id), finalSize, cloudStream(ctx, s, id)); err != nil {
		return err
	}
	if _, err := verify(ctx, s, id); err != nil {
		return err
	}
	fmt.Printf("V104_LIVE_FINAL_VERIFIED bytes=%d sha256=%s source_chunks_retained=8\n", finalSize, receipt.SHA256)
	return nil
}

// inspect never creates an SDK writer and performs no provider mutation.
func doInspect(ctx context.Context, s *chunkfs.SberDiskAdapter, id string) error {
	present := 0
	for i := 0; i < blockCount; i++ {
		exists, err := s.ChunkExists(ctx, chunkKey(id, i))
		if err != nil {
			return fmt.Errorf("read-only inventory: %w", err)
		}
		if !exists {
			fmt.Printf("LIVE_REMOTE_CHUNK_ABSENT index=%d\n", i)
			continue
		}
		actual, err := s.Get(ctx, chunkKey(id, i))
		if err != nil {
			return fmt.Errorf("read-only chunk fetch: %w", err)
		}
		if !bytes.Equal(actual, sample(id, i)) {
			return errors.New("live chunk digest mismatch")
		}
		fmt.Printf("LIVE_REMOTE_CHUNK_PRESENT_VERIFIED index=%d\n", i)
		present++
	}
	n, err := s.FinalSize(ctx, finalKey(id))
	if sdk.IsStatus(err, 404) {
		fmt.Println("LIVE_REMOTE_FINAL_ABSENT")
	} else if err != nil {
		return fmt.Errorf("read-only final stat: %w", err)
	} else {
		if n != finalSize {
			return errors.New("unexpected final object size")
		}
		if _, err := verify(ctx, s, id); err != nil {
			return err
		}
		fmt.Println("LIVE_REMOTE_FINAL_INDEPENDENTLY_VERIFIED")
	}
	fmt.Printf("V104_LIVE_READONLY_INVENTORY_PASS verified_chunks=%d expected_chunks=%d\n", present, blockCount)
	return nil
}
func doResume(ctx context.Context, s *chunkfs.SberDiskAdapter, state, root, id string) error {
	pending, err := sdk.ListSandboxPendingUploads(root, filepath.Join(state, "sdk-journal"))
	if err != nil || len(pending) != 0 {
		return errors.New("unresolved upload journal; never retry unknown POST")
	}
	for i := 0; i < blockCount; i++ {
		key := chunkKey(id, i)
		exists, err := s.ChunkExists(ctx, key)
		if err != nil {
			return err
		}
		if exists {
			b, err := s.Get(ctx, key)
			if err != nil {
				return err
			}
			if !bytes.Equal(b, sample(id, i)) {
				return errors.New("existing cloud chunk content mismatch")
			}
			fmt.Printf("LIVE_RESUME_EXISTING_CHUNK_VERIFIED index=%d\n", i)
			continue
		}
		// Existing SDK journal proves no ambiguous upload intent remains.
		// New immutable path is created only after an independent 404.
		fmt.Printf("LIVE_RESUME_NEW_CHUNK_UPLOAD index=%d\n", i)
		if err := s.PutOnce(ctx, key, sample(id, i)); err != nil {
			return err
		}
		b, err := s.Get(ctx, key)
		if err != nil || !bytes.Equal(b, sample(id, i)) {
			return errors.New("new chunk readback failed")
		}
	}
	n, err := s.FinalSize(ctx, finalKey(id))
	if err == nil {
		if n != finalSize {
			return errors.New("existing final size mismatch")
		}
		if _, err := verify(ctx, s, id); err != nil {
			return err
		}
		fmt.Println("V104_LIVE_RESUME_EXISTING_FINAL_PASS")
		return nil
	}
	if !sdk.IsStatus(err, 404) {
		return err
	}
	fmt.Println("LIVE_RESUME_FINAL_STREAM_STARTED")
	if err := s.PutStreamOnce(ctx, finalKey(id), finalSize, cloudStream(ctx, s, id)); err != nil {
		return err
	}
	if _, err := verify(ctx, s, id); err != nil {
		return err
	}
	fmt.Println("V104_LIVE_RESUME_FINAL_PUBLISHED_VERIFIED")
	return nil
}
func auditTrashCandidates(ctx context.Context, c *sdk.Client, id, root string) error {
	list, err := c.ProbeTrashGroup(ctx, 1, 100, "bracket")
	if err != nil {
		return err
	}
	ready := 0
	for i := 0; i < blockCount; i++ {
		expectedName := fmt.Sprintf("part-%02d.bin", i)
		matches := []sdk.Entry{}
		for _, e := range list.Data {
			if e.Name == expectedName && e.Bytes == blockSize && !e.IsFolder && e.ID > 0 {
				matches = append(matches, e)
			}
		}
		if len(matches) != 1 {
			fmt.Printf("V104_TRASH_CANDIDATE index=%d exact_name_size_matches=%d\n", i, len(matches))
			continue
		}
		e := matches[0]
		if i == 0 {
			fmt.Printf("V104_TEST_TRASH_TIMESTAMP created=%q changed=%q filepath_length=%d\n",
				e.CreatedAt, e.ChangedAt, len(e.FilePath))
		}
		recent := false
		if parsed, er := time.Parse(time.RFC3339, e.CreatedAt); er == nil {
			recent = time.Since(parsed) >= 0 && time.Since(parsed) < 6*time.Hour
		}
		parentRoot := strings.Contains(e.FilePath, root)
		parentID := strings.Contains(e.FilePath, id)
		verifiedBody := false
		download, er := c.Download(ctx, e.ID, 0)
		if er == nil {
			b, rerr := io.ReadAll(io.LimitReader(download.Body, blockSize+1))
			_ = download.Body.Close()
			verifiedBody = rerr == nil && bytes.Equal(b, sample(id, i))
		}
		fmt.Printf("V104_TRASH_CANDIDATE index=%d exact_matches=1 recent=%t path_has_root=%t path_has_id=%t bytes_verified=%t\n",
			i, recent, parentRoot, parentID, verifiedBody)
		if verifiedBody {
			ready++
		}
	}
	fmt.Printf("V104_TRASH_AUDIT_SAFE_BODY_MATCHES=%d total=%d\n", ready, blockCount)
	return nil
}
func inspectTrash(ctx context.Context, c *sdk.Client, id, style string) error {
	// The only documented read listing is /files. Querying its /trash
	// virtual parent is read-only; no private filenames or IDs are logged.
	list, err := c.ProbeTrashGroup(ctx, 1, 100, style)
	if err != nil {
		return err
	}
	matches := 0
	for _, e := range list.Data {
		if strings.Contains(e.FilePath, id) || strings.Contains(e.Name, id) {
			matches++
		}
	}
	fmt.Printf("V104_TRASH_READONLY_LIST_OK entries=%d total=%d matching_test_scope=%d\n",
		len(list.Data), list.Meta.Total, matches)
	return nil
}
func doCleanup(ctx context.Context, s *chunkfs.SberDiskAdapter, state, id, verifiedFinalKey string) error {
	// Original stream-upload name remains in quarantine after HTTP 502.
	// Select ONLY an independently verified alternate ordinary final
	// object, never infer publication from an accepted upload session.
	finalName := verifiedFinalKey
	if _, err := verifyKey(ctx, s, id, finalName); err != nil {
		return err
	}
	fmt.Println("V104_FINAL_SHA256_CONFIRMED_BEFORE_SOURCE_GC")
	// The cleanup intent remains permanently. Never repeat a possibly
	// accepted DELETE if the reply was lost.
	f, err := os.OpenFile(filepath.Join(state, "cleanup-started"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	for i := 0; i < blockCount; i++ {
		key := chunkKey(id, i)
		exists, err := s.ChunkExists(ctx, key)
		if err != nil || !exists {
			return errors.New("expected owned temporary chunk missing before cleanup")
		}
		if err := s.DeleteChunk(ctx, key); err != nil {
			return err
		}
		exists, err = s.ChunkExists(ctx, key)
		if err != nil || exists {
			return errors.New("chunk deletion not independently confirmed")
		}
		fmt.Printf("LIVE_SOURCE_CHUNK_REMOVED index=%d\n", i)
	}
	if _, err := verifyKey(ctx, s, id, finalName); err != nil {
		return err
	}
	fmt.Printf("V104_LIVE_FINAL_ONLY_ACTIVE_OBJECTS_VERIFIED chunks_deleted=%d final_bytes=%d\n", blockCount, finalSize)
	return nil
}
func classify(err error) string {
	if err == nil {
		return "ok"
	}
	var api *sdk.APIError
	if errors.As(err, &api) {
		return fmt.Sprintf("api_http_%d", api.StatusCode)
	}
	if errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		return "upload_quarantined_no_retry"
	}
	if errors.Is(err, os.ErrExist) {
		return "existing_state_no_retry"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout_no_retry"
	}
	if errors.Is(err, chunkfs.ErrCorrupt) {
		return "integrity_check_failed"
	}
	// Do not print remote URLs, signed links, cookies or private local paths.
	return "operation_failed_inspect_private_journal"
}
func run() error {
	action := flag.String("action", "preflight", "preflight,write,write-chunks,prefetch-final,verify-prefetch,cleanup-prefetch,inspect,resume,probe-direct,trash-inspect,trash-audit,trash-purge,verify,cleanup")
	root := flag.String("root", "", "existing dedicated SberDisk test sandbox")
	id := flag.String("id", "", "unique v104live<random> test marker")
	trashStyle := flag.String("trash-query", "plain", "read-only virtual Trash query style: plain/bracket/index")
	token := flag.String("token-file", "", "existing private Windows credential JSON; not logged")
	state := flag.String("state", "", "existing or new private journal state path")
	approveWrite := flag.Bool("approve-write", false, "explicit one-time approved test write")
	approveDelete := flag.Bool("approve-delete", false, "explicit one-time source chunk cleanup")
	approvePermanent := flag.Bool("approve-permanent-delete", false, "explicit irreversible deletion of exact owned trash chunk IDs only")
	flag.Parse()
	if !idPattern.MatchString(*id) || !strings.HasPrefix(*root, "/_go_sberdisk_rwtest_") ||
		path.Clean(*root) != *root || path.Dir(*root) != "/" || *token == "" || !filepath.IsAbs(*token) {
		return errors.New("invalid canary input")
	}
	if *action != "preflight" && *action != "write" && *action != "write-chunks" && *action != "prefetch-final" && *action != "verify-prefetch" && *action != "cleanup-prefetch" && *action != "inspect" && *action != "resume" && *action != "probe-direct" && *action != "trash-inspect" && *action != "trash-audit" && *action != "trash-purge" && *action != "verify" && *action != "cleanup" {
		return errors.New("unknown action")
	}
	if (*action == "write" || *action == "write-chunks" || *action == "prefetch-final" || *action == "resume" || *action == "probe-direct") && !*approveWrite {
		return errors.New("write permission missing")
	}
	if *action == "trash-purge" && !*approvePermanent {
		return errors.New("explicit permanent trash deletion approval required")
	}
	if (*action == "cleanup" || *action == "cleanup-prefetch") && !*approveDelete {
		return errors.New("cleanup permission missing")
	}
	if *action != "preflight" {
		if err := privateState(*state, *action == "write" || *action == "write-chunks"); err != nil {
			return err
		}
		if *action != "write" && *action != "write-chunks" {
			if _, err := loadReceipt(*state, *root, *id); err != nil {
				return err
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	c, err := sdk.New(credentialFile{path: *token})
	if err != nil {
		return err
	}
	obj, err := c.Find(ctx, *root)
	if err != nil || !obj.IsFolder {
		return errors.New("required exact sandbox root not accessible")
	}
	q, err := quota(ctx, c)
	if err != nil {
		return err
	}
	fmt.Printf("LIVE_ACCOUNT_QUOTA_BEFORE free_bytes=%d used_bytes=%d trash_bytes=%d\n", q.All.Bytes-q.Used.Bytes, q.Used.Bytes, q.Categories.Trash.Bytes)
	if *action == "preflight" {
		fmt.Println("V104_LIVE_READONLY_PREFLIGHT_PASS")
		return nil
	}
	if *action == "trash-inspect" {
		return inspectTrash(ctx, c, *id, *trashStyle)
	}
	if *action == "trash-audit" {
		return auditTrashCandidates(ctx, c, *id, *root)
	}
	var writer *sdk.SandboxWriter
	if *action == "write" || *action == "write-chunks" || *action == "prefetch-final" || *action == "cleanup-prefetch" || *action == "cleanup" || *action == "resume" || *action == "probe-direct" || *action == "trash-purge" {
		writer, err = sdk.NewSandboxWriterWithJournal(c, *root, filepath.Join(*state, "sdk-journal"))
		if err != nil {
			return err
		}
	}
	adapter, err := chunkfs.NewSberDiskAdapter(c, writer, *root, blockSize, finalSize)
	if err != nil {
		return err
	}
	switch *action {
	case "write":
		err = doWrite(ctx, adapter, writer, *state, *root, *id)
	case "write-chunks":
		err = doWriteChunks(ctx, adapter, writer, *state, *root, *id)
	case "prefetch-final":
		err = doV105PrefetchFinal(ctx, adapter, *state, *root, *id)
	case "verify-prefetch":
		var n int64
		n, err = verifyKey(ctx, adapter, *id, prefetchKey(*id))
		if err == nil {
			fmt.Printf("V105_LIVE_FINAL_READONLY_SHA256_RANGE_PASS bytes=%d\n", n)
		}
	case "cleanup-prefetch":
		err = doCleanup(ctx, adapter, *state, *id, prefetchKey(*id))
	case "inspect":
		err = doInspect(ctx, adapter, *id)
	case "resume":
		err = doResume(ctx, adapter, *state, *root, *id)
	case "probe-direct":
		err = doProbeDirect(ctx, adapter, *id)
	case "verify":
		var n int64
		n, err = verify(ctx, adapter, *id)
		if err == nil {
			fmt.Printf("V104_LIVE_INDEPENDENT_FINAL_VERIFY_PASS bytes=%d\n", n)
		}
	case "cleanup":
		err = doCleanup(ctx, adapter, *state, *id, directProbeKey(*id))
	case "trash-purge":
		err = purgeExactTrashedTestChunks(ctx, c, writer, adapter, *state, *root, *id)
	}
	if err != nil {
		return err
	}
	pending, e := sdk.ListSandboxPendingUploads(*root, filepath.Join(*state, "sdk-journal"))
	if e != nil {
		return errors.New("cannot inspect SDK quarantine journal")
	}
	if len(pending) > 0 {
		// Other previously uncertain uploads remain blocked. A successful
		// independent final + source cleanup does not resolve their
		// server-side session, so report separately without clearing it.
		fmt.Printf("V104_LIVE_UNRESOLVED_UPLOAD_SESSIONS count=%d\n", len(pending))
	}
	q, err = quota(ctx, c)
	if err == nil {
		fmt.Printf("LIVE_ACCOUNT_QUOTA_AFTER free_bytes=%d used_bytes=%d trash_bytes=%d\n", q.All.Bytes-q.Used.Bytes, q.Used.Bytes, q.Categories.Trash.Bytes)
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "V104_LIVE_STAGE_FAILED", classify(err))
		os.Exit(1)
	}
}

// purgeExactTrashedTestChunks is IRREVERSIBLE and deliberately limited to
// this single validated v104 test. Never use the account-wide /trash/delete.
// The trash listing flattens FilePath to "/", so ownership must come from
// ALL eight unique exact name/size/timestamps + the local canary receipt,
// prior successful soft-delete checkpoint and the verified final payload.
// IDs are persisted privately BEFORE any destructive HTTP request.
func purgeExactTrashedTestChunks(ctx context.Context, c *sdk.Client, w *sdk.SandboxWriter,
	s *chunkfs.SberDiskAdapter, state, root, id string) error {
	if w == nil {
		return errors.New("permanent deletion requires guarded SDK writer")
	}
	if _, err := os.Stat(filepath.Join(state, "cleanup-started")); err != nil {
		return err
	}
	if _, err := verifyKey(ctx, s, id, directProbeKey(id)); err != nil {
		return err
	}
	for i := 0; i < blockCount; i++ {
		still, err := s.ChunkExists(ctx, chunkKey(id, i))
		if err != nil || still {
			return errors.New("owned source chunk remains active or cannot be verified absent")
		}
	}
	listing, err := c.ProbeTrashGroup(ctx, 1, 100, "bracket")
	if err != nil {
		return err
	}
	if listing.Meta.LastPage > 1 || listing.Meta.Total != len(listing.Data) {
		return errors.New("trash listing is not a complete single-page snapshot")
	}
	var ids [blockCount]int64
	seen := map[int64]bool{}
	now := time.Now()
	const layout = "Mon Jan 02 2006 15:04:05 GMT-0700"
	for i := 0; i < blockCount; i++ {
		matches := []sdk.Entry{}
		expected := fmt.Sprintf("part-%02d.bin", i)
		for _, e := range listing.Data {
			if e.Name == expected && e.Bytes == blockSize && !e.IsFolder && e.ID > 0 {
				matches = append(matches, e)
			}
		}
		if len(matches) != 1 {
			return errors.New("trash candidate count not exactly one for each owned chunk")
		}
		e := matches[0]
		created, er := time.Parse(layout, e.CreatedAt)
		if er != nil {
			return errors.New("trash creation timestamp format unverified")
		}
		deleted, er := time.Parse(layout, e.ChangedAt)
		if er != nil {
			return errors.New("trash deletion timestamp format unverified")
		}
		if e.FilePath != "/" || created.Before(now.Add(-6*time.Hour)) ||
			deleted.Before(now.Add(-6*time.Hour)) || created.After(now.Add(5*time.Minute)) ||
			deleted.After(now.Add(5*time.Minute)) || deleted.Before(created) || seen[e.ID] {
			return errors.New("trash candidate does not satisfy exact isolated time and path guards")
		}
		// Never purge legacy soft-deletes identified only by name/size/time:
		// the test SDK must have persisted the exact original ID before
		// /files/delete. The older v104 live trial intentionally lacks it.
		if !w.HasOwnedTrashReceipt(root+"/"+chunkKey(id, i), e.ID, blockSize) {
			return errors.New("trusted pre-delete cloud ID receipt missing; permanent purge disabled")
		}
		ids[i] = e.ID
		seen[e.ID] = true
	}
	// Local plan has IDs but no tokens. O_EXCL makes a second automatic
	// purge of any unknown POST impossible. Additional SDK per-ID intents
	// are fsynced before EACH remote permanent delete.
	blob, err := json.Marshal(struct {
		Version int               `json:"version"`
		Scope   string            `json:"scope"`
		IDs     [blockCount]int64 `json:"ids"`
	}{1, id, ids})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(state, "trash-purge-plan.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(blob); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	fmt.Println("V104_TRASH_PURGE_EXACT_EIGHT_ITEM_PLAN_COMMITTED")
	for i := 0; i < blockCount; i++ {
		original := root + "/" + chunkKey(id, i)
		if err := w.PurgeTrashedOwned(ctx, original, ids[i], blockSize, true); err != nil {
			return err
		}
		fmt.Printf("V104_TRASH_ONE_OWNED_OBJECT_PERMANENTLY_REMOVED index=%d\n", i)
	}
	if _, err := verifyKey(ctx, s, id, directProbeKey(id)); err != nil {
		return err
	}
	fmt.Println("V104_LIVE_TEST_TRASH_PERMANENT_GC_VERIFIED count=8 final_file_retained=true")
	return nil
}
