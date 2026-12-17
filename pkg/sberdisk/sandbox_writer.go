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
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SandboxWriter is an opt-in write experiment confined to a dedicated
// top-level SberDisk folder. It cannot access personal paths for mutation.
// It is NOT enabled by ordinary read-only rclone clients.
type SandboxWriter struct {
	c            *Client
	root         string
	offlineTest  bool          // only set by in-package tests, not public options
	uploadSerial atomic.Uint64 // browser request correlation id, unique per writer
	inflightMu   sync.Mutex
	inflight     map[string]struct{}   // same-path concurrent uploads are refused, not queued
	uncertain    map[string]struct{}   // indeterminate session outcomes: no automatic retry in this instance
	journal      *sandboxUploadJournal // optional persistent pre-session pathname reservation
}

const sandboxNamePrefix = "_go_sberdisk_rwtest_"

// Upload size is not capped by the SDK. Streaming transfers are constrained
// by HTTP Content-Length (int64), provider limits, available disk/cache and
// actual network reliability; none is a fixed 100 MB policy.
// ErrSandboxUploadJournalRequired prevents cloud POST without durable quarantine.
var ErrSandboxUploadJournalRequired = errors.New("sandbox cloud uploads require a persistent journal")

// ErrSandboxUploadOutcomeUncertain means the server may retain an upload
// session or partial/completed object. Do NOT automatically retry that path.
// The in-memory quarantine is deliberately NOT a distributed/durable lock.
var ErrSandboxUploadOutcomeUncertain = errors.New("sandbox upload outcome uncertain; manual reconciliation required")

// ErrSandboxUploadNotDispatched means the target lookup failed before any
// upload POST and the attempt's journal reservation was durably released.
var ErrSandboxUploadNotDispatched = errors.New("sandbox upload was not dispatched")

func NewSandboxWriter(c *Client, root string) (*SandboxWriter, error) {
	if err := validateSandboxRoot(root); err != nil {
		return nil, err
	}
	return newMutationWriter(c, root)
}

func newMutationWriter(c *Client, root string) (*SandboxWriter, error) {
	if c == nil || c.httpClient == nil || c.endpoint != APIEndpoint || c.uploadEndpoint != UploadAPIEndpoint {
		return nil, ErrWriteContractUnverified
	}
	if _, readOnly := c.httpClient.Transport.(readOnlyTransport); readOnly {
		return nil, ErrReadOnlyClient
	}
	return &SandboxWriter{c: c, root: root}, nil
}

// CheckUploadJournalBinding verifies a caller's expected immutable root and
// journal before constructing an ownership-aware adapter. It performs no IO
// and does not expose the stored path, credentials or upload session state.
func (w *SandboxWriter) CheckUploadJournalBinding(root, dir string) error {
	if w == nil || w.journal == nil || w.root != root || w.journal.root != root ||
		w.journal.dir != dir {
		return ErrSandboxUploadJournalRequired
	}
	return nil
}
func validateSandboxRoot(root string) error {
	if !validCloudPath(root, false) || path.Dir(root) != "/" {
		return errors.New("sandbox must be a dedicated root-level directory")
	}
	name := path.Base(root)
	if !strings.HasPrefix(name, sandboxNamePrefix) || len(name) < len(sandboxNamePrefix)+8 ||
		len(name) > 100 {
		return errors.New("sandbox name must contain an independent unique suffix")
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return errors.New("sandbox name must be ASCII alphanumerics/underscore")
		}
	}
	return nil
}
func (w *SandboxWriter) scope(p string) bool {
	if w.root == "/" {
		return validCloudPath(p, true)
	}
	return validCloudPath(p, false) && (p == w.root || strings.HasPrefix(p, w.root+"/"))
}
func (w *SandboxWriter) ensureEndpoint(host string) error {
	if w.offlineTest {
		if isOfflineMutationEndpoint(host) {
			return nil
		}
		return ErrWriteContractUnverified
	}
	if w.c.endpoint != APIEndpoint || w.c.uploadEndpoint != UploadAPIEndpoint {
		return ErrWriteContractUnverified
	}
	if host != APIEndpoint && host != UploadAPIEndpoint {
		return ErrWriteContractUnverified
	}
	return nil
}
func (w *SandboxWriter) send(ctx context.Context, host, route, contentType string, body io.Reader, knownLength ...int64) (*http.Response, error) {
	if err := w.ensureEndpoint(host); err != nil {
		return nil, err
	}
	creds, err := w.c.source.Credentials(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(creds.Authorization) == "" {
		return nil, errors.New("missing auth cookie")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+route, body)
	if err != nil {
		return nil, err
	}
	if len(knownLength) > 1 || (len(knownLength) == 1 && knownLength[0] < 0) {
		return nil, errors.New("invalid Content-Length")
	}
	if len(knownLength) == 1 {
		req.ContentLength = knownLength[0]
	}
	req.AddCookie(&http.Cookie{Name: "Authorization", Value: creds.Authorization})
	if creds.APISession != "" {
		req.AddCookie(&http.Cookie{Name: "api_session", Value: creds.APISession})
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", "https://files.sberdisk.ru")
	req.Header.Set("Referer", "https://files.sberdisk.ru/")
	req.Header.Set("platform", "web")
	req.Header.Set("language", "ru")
	httpClient := w.c.httpClient
	switch {
	case host == APIEndpoint && route == trashPurgeRoute:
		// The prior Trash and parent GETs may leave an idle connection.
		// Use a fresh TLS connection and remove the transport's ability
		// to rewind this one-shot purging request.
		req.GetBody = nil
		if w.c.freshHTTPClient != nil {
			httpClient = w.c.freshHTTPClient
		}
	case host == w.c.uploadEndpoint:
		httpClient = w.c.uploadHTTPClient
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("SberDisk write transport: %w", err)
	}
	return res, nil
}
func (w *SandboxWriter) sendMutation(ctx context.Context, mutation ObservedMutation) (MutationReceipt, error) {
	if mutation.Route.Method != "POST" ||
		(mutation.Route.SuccessStatus != 200 && mutation.Route.SuccessStatus != 201) {
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	res, err := w.send(ctx, w.c.endpoint, mutation.Route.Path, "application/json", strings.NewReader(string(mutation.Body)))
	if err != nil {
		return MutationReceipt{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != mutation.Route.SuccessStatus {
		return MutationReceipt{}, &APIError{Operation: mutation.Route.Path, StatusCode: res.StatusCode}
	}
	var receipt MutationReceipt
	if err := json.NewDecoder(io.LimitReader(res.Body, maxJSONBody+1)).Decode(&receipt); err != nil {
		return MutationReceipt{}, fmt.Errorf("decode write receipt: %w", err)
	}
	if receipt.OperationID == "" {
		return MutationReceipt{}, errors.New("missing operationId")
	}
	return receipt, nil
}
func (w *SandboxWriter) lookup(ctx context.Context, p string) (Entry, error) {
	if !w.scope(p) {
		return Entry{}, ErrWriteContractUnverified
	}
	return w.c.Find(ctx, p)
}
func (w *SandboxWriter) awaitObject(ctx context.Context, p string, shouldExist bool) (Entry, error) {
	return awaitMutationVisibility(ctx, p, shouldExist, w.c.Find, false)
}

var errMutationNotVisible = errors.New("cloud mutation was accepted but not yet visible")

const (
	mutationVisibilityPolls                 = 12
	mutationVisibilityInterval              = 400 * time.Millisecond
	acknowledgedUploadVisibilityMaxInterval = 24 * time.Second
)

func awaitMutationVisibility(ctx context.Context, p string, shouldExist bool, find func(context.Context, string) (Entry, error), retryAcknowledgedUpload bool) (Entry, error) {
	var entry Entry
	var lookupErr error
	transportRetryAvailable := retryAcknowledgedUpload
	err := waitMutationVisibility(ctx, func() (bool, error) {
		entry, lookupErr = find(ctx, p)
		if shouldExist && lookupErr == nil {
			return true, nil
		}
		// After an acknowledged upload, retry an unavailable observation
		// from page one within the existing GET poll budget.
		if retryAcknowledgedUpload && errors.Is(lookupErr, ErrInvalidPagination) {
			return false, nil
		}
		if transportRetryAvailable && lookupErr != nil && transientUploadLookupError(lookupErr) {
			transportRetryAvailable = false
			return false, nil
		}
		missing := IsPathMissing(lookupErr)
		if !shouldExist && missing {
			entry = Entry{}
			return true, nil
		}
		if lookupErr != nil && !missing {
			return false, lookupErr
		}
		return false, nil
	}, func(poll int) time.Duration {
		if retryAcknowledgedUpload && IsPathMissing(lookupErr) {
			// A complete listing can still lag the successful multipart
			// response. Spread the same reads across a longer window.
			return min(mutationVisibilityInterval<<max(poll-1, 0), acknowledgedUploadVisibilityMaxInterval)
		}
		return mutationVisibilityInterval
	})
	if errors.Is(err, errMutationNotVisible) && retryAcknowledgedUpload && lookupErr != nil && !IsPathMissing(lookupErr) {
		err = lookupErr
	}
	if err != nil {
		return Entry{}, err
	}
	return entry, nil
}

func waitMutationVisibility(ctx context.Context, visible func() (bool, error), pause func(int) time.Duration) error {
	for i := 0; i < mutationVisibilityPolls; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		ok, err := visible()
		if err != nil || ok {
			return err
		}
		if i+1 == mutationVisibilityPolls {
			break
		}
		delay := mutationVisibilityInterval
		if pause != nil {
			delay = pause(i)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return errMutationNotVisible
}

// CreateSandboxRoot is the ONLY permitted create operation outside the
// sandbox: it creates exactly the explicitly selected unique root folder.
func (w *SandboxWriter) CreateSandboxRoot(ctx context.Context) (MutationReceipt, error) {
	if w.root == "/" {
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	existing, err := w.c.Find(ctx, w.root)
	if err == nil {
		if existing.IsFolder {
			return MutationReceipt{}, errors.New("sandbox already exists")
		}
		return MutationReceipt{}, errors.New("sandbox root occupied by a file")
	}
	if !IsPathMissing(err) {
		return MutationReceipt{}, err
	}
	req, err := BuildCreateFolderMutation("/", path.Base(w.root), false)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt, err := w.sendMutation(ctx, req)
	if err != nil {
		return MutationReceipt{}, err
	}
	obj, err := w.awaitObject(ctx, w.root, true)
	if err != nil {
		return receipt, err
	}
	if !obj.IsFolder {
		return receipt, errors.New("sandbox creation returned a file")
	}
	return receipt, nil
}

// ErrSandboxDirectoryCreateNotDispatched reports that a directory lookup
// failed before any create request for that path was dispatched.
var ErrSandboxDirectoryCreateNotDispatched = errors.New("SberDisk directory create not dispatched")

// EnsureDirectory provides rclone's idempotent mkdir semantics while
// preserving the write sandbox boundary. It never creates the sandbox
// itself (that requires the separately approved CreateSandboxRoot).
func (w *SandboxWriter) EnsureDirectory(ctx context.Context, full string) error {
	if !w.scope(full) {
		return ErrWriteContractUnverified
	}
	if full == "/" {
		_, err := w.c.ListAll(ctx, "/")
		return err
	}
	existing, err := w.c.Find(ctx, full)
	if err == nil {
		if !existing.IsFolder {
			return errors.New("cannot create directory: path occupied by a file")
		}
		return nil
	}
	if !IsPathMissing(err) {
		return errors.Join(ErrSandboxDirectoryCreateNotDispatched, err)
	}
	if full == w.root {
		return errors.New("sandbox root not found: only explicit approved setup may create it")
	}
	_, err = w.Mkdir(ctx, full)
	return err
}

func (w *SandboxWriter) Mkdir(ctx context.Context, full string) (MutationReceipt, error) {
	if !w.scope(full) || full == w.root {
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	_, err := w.c.Find(ctx, full)
	if err == nil {
		return MutationReceipt{}, errors.New("target already exists")
	}
	if !IsPathMissing(err) {
		return MutationReceipt{}, errors.Join(ErrSandboxDirectoryCreateNotDispatched, err)
	}
	parent := path.Dir(full)
	if !w.scope(parent) {
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	req, err := BuildCreateFolderMutation(parent, path.Base(full), false)
	if err != nil {
		return MutationReceipt{}, err
	}
	receipt, err := w.sendMutation(ctx, req)
	if err != nil {
		return MutationReceipt{}, err
	}
	obj, err := w.awaitObject(ctx, full, true)
	if err != nil {
		return receipt, err
	}
	if !obj.IsFolder {
		return receipt, errors.New("folder creation returned a file")
	}
	return receipt, nil
}

// uploadSizePlusOne prevents integer overflow while bounding streaming
// readback. Multipart uploads themselves cannot reach MaxInt64 bytes
// because framing requires additional Content-Length bytes.
func uploadSizePlusOne(size int64) int64 {
	if size >= math.MaxInt64 {
		return math.MaxInt64
	}
	return size + 1
}

// countOnlyWriter measures the multipart metadata without materializing
// even a byte of a potentially multi-gigabyte file in memory.
type countOnlyWriter struct{ n int64 }

func (c *countOnlyWriter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	return len(p), nil
}

// calculateMultipartOverhead serializes ONLY multipart headers, parent path
// field and the final boundary. File payload contributes exactly fileSize
// bytes, accounted for by the caller.
func calculateMultipartOverhead(boundary, mimeType, parent string) (int64, error) {
	counter := new(countOnlyWriter)
	writer := multipart.NewWriter(counter)
	if err := writer.SetBoundary(boundary); err != nil {
		return 0, err
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="blob"`)
	header.Set("Content-Type", mimeType)
	if _, err := writer.CreatePart(header); err != nil {
		return 0, err
	}
	if err := writer.WriteField("path", parent); err != nil {
		return 0, err
	}
	if err := writer.Close(); err != nil {
		return 0, err
	}
	return counter.n, nil
}

// claimUpload prevents two goroutines sharing this SDK writer from both
// observing a missing object, obtaining sessions and racing to upload it.
// This is deliberately a per-instance guard, not a distributed cloud lock.
func (w *SandboxWriter) claimUpload(full string) (func(), error) {
	w.inflightMu.Lock()
	if w.inflight == nil {
		w.inflight = make(map[string]struct{})
	}
	if _, exists := w.inflight[full]; exists {
		w.inflightMu.Unlock()
		return nil, errors.New("sandbox upload already in progress for requested path")
	}
	if _, unsafe := w.uncertain[full]; unsafe {
		w.inflightMu.Unlock()
		return nil, ErrSandboxUploadOutcomeUncertain
	}
	w.inflight[full] = struct{}{}
	w.inflightMu.Unlock()
	return func() {
		w.inflightMu.Lock()
		delete(w.inflight, full)
		w.inflightMu.Unlock()
	}, nil
}

// quarantineUpload records an unresolved accepted session without logging any
// file path, cookie, session ID, token or raw HTTP response.
func (w *SandboxWriter) quarantineUpload(full string) {
	w.inflightMu.Lock()
	if w.uncertain == nil {
		w.uncertain = make(map[string]struct{})
	}
	w.uncertain[full] = struct{}{}
	w.inflightMu.Unlock()
}

// UploadReconciliationStatus describes READ-ONLY cloud metadata. It does not
// confirm bytes or resolve an in-flight session left on the server.
type UploadReconciliationStatus string

const (
	UploadNotVisible       UploadReconciliationStatus = "not_visible"
	UploadMetadataMatch    UploadReconciliationStatus = "metadata_matches_unverified_content"
	UploadMetadataMismatch UploadReconciliationStatus = "metadata_mismatch"
)

// InspectUncertainUpload checks the cloud listing for a path quarantined by
// this writer after a session was accepted. An absent file DOES NOT mean the
// upload session was cancelled: a provider may still reserve that name.
// This operation deliberately NEVER clears the quarantine or retries POST.
func (w *SandboxWriter) InspectUncertainUpload(ctx context.Context, full string, size int64) (UploadReconciliationStatus, error) {
	if !w.scope(full) || full == w.root || size < 0 {
		return "", ErrWriteContractUnverified
	}
	w.inflightMu.Lock()
	_, uncertain := w.uncertain[full]
	w.inflightMu.Unlock()
	if w.journal != nil {
		persisted, err := w.journal.contains(full)
		if err != nil {
			return "", err
		}
		uncertain = uncertain || persisted
	}
	if !uncertain {
		return "", errors.New("no uncertain upload recorded for requested path")
	}
	entry, err := w.c.Find(ctx, full)
	if IsPathMissing(err) {
		return UploadNotVisible, nil
	}
	if err != nil {
		return "", err
	}
	if entry.IsFolder || entry.Bytes != size {
		return UploadMetadataMismatch, nil
	}
	return UploadMetadataMatch, nil
}

// Upload is create-only. Existing objects MUST NOT be overwritten until
// the server-side overwrite/conflict contract is observed and verified.
func (w *SandboxWriter) Upload(ctx context.Context, full, mimeType string, size int64, source io.Reader) (uploaded Entry, uploadErr error) {
	return w.upload(ctx, full, mimeType, size, source, false, "", "")
}

// UploadOwned retains private immutable provenance for a confirmed upload.
// The receipt is fsynced before pending-path release and before success is
// returned. It grants no deletion authority and cannot adopt an existing path.
func (w *SandboxWriter) UploadOwned(ctx context.Context, full, mimeType string, size int64, source io.Reader) (Entry, error) {
	if w == nil || w.journal == nil {
		return Entry{}, ErrSandboxUploadJournalRequired
	}
	return w.upload(ctx, full, mimeType, size, source, true, "", "")
}

// UploadOwnedBytes writes a stable caller-owned buffer. The original source
// checksum is included in the initial durable pathname claim, so the multipart
// file and trailer need no intervening journal sync. The caller must keep the
// buffer unchanged until this returns. Uncertain requests remain quarantined.
func (w *SandboxWriter) UploadOwnedBytes(ctx context.Context, full, mimeType string, source []byte) (Entry, error) {
	if w == nil || w.journal == nil {
		return Entry{}, ErrSandboxUploadJournalRequired
	}
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	sum := sha256.Sum256(source)
	return w.upload(ctx, full, mimeType, int64(len(source)), bytes.NewReader(source), true, "", hex.EncodeToString(sum[:]))
}

// UploadOwnedFor binds confirmed provenance to an opaque caller SHA-256
// context, durably recorded before any POST. This supports distinct owners
// whose ordinary paths do not encode a VolumeID; it never adopts an existing
// target or retries an uncertain mutation. The context must not contain secrets.
func (w *SandboxWriter) UploadOwnedFor(ctx context.Context, full, mimeType, owner string, size int64, source io.Reader) (Entry, error) {
	if !validPendingDigest(owner) {
		return Entry{}, ErrWriteContractUnverified
	}
	if w == nil || w.journal == nil {
		return Entry{}, ErrSandboxUploadJournalRequired
	}
	return w.upload(ctx, full, mimeType, size, source, true, owner, "")
}

// This lookup runs before any upload POST, with the original name claim
// held. A retry restarts the complete listing and cannot replay a mutation.
func (w *SandboxWriter) uploadTargetExists(ctx context.Context, full string) (bool, error) {
	firstTransient := false
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		// This caller retries the complete listing below. Suppress per-request
		// transport/status retries so a failed page cannot mix listing epochs.
		lookupCtx := context.WithValue(ctx, immutableLookupResetRetryKey{}, false)
		lookupCtx = context.WithValue(lookupCtx, uploadPreflightLookupKey{}, true)
		_, err := w.c.Find(lookupCtx, full)
		if err == nil {
			return true, nil
		}
		if IsPathMissing(err) {
			return false, nil
		}
		if ctx.Err() != nil {
			return false, err
		}
		transient := transientUploadLookupError(err)
		structural := errors.Is(err, ErrInvalidPagination)
		var api *APIError
		if errors.As(err, &api) && !transient {
			return false, err
		}
		if !transient && !structural {
			return false, err
		}
		var wait time.Duration
		switch {
		case attempt == 0:
			firstTransient = transient
			wait = 200 * time.Millisecond
		case attempt == 1 && firstTransient && transient:
			wait = 2 * time.Second
			// A connection can stay in use through other HTTP/2 streams
			// after its listing responses start failing. Run the final
			// complete GET lookup through the force-fresh transport.
			ctx = context.WithValue(ctx, freshUploadPreflightKey{}, true)
		default:
			return false, err
		}
		if errors.As(err, &api) && api.RetryAfter > wait {
			wait = min(api.RetryAfter, 10*time.Second)
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(wait):
		}
	}
}

func transientUploadLookupError(err error) bool {
	var api *APIError
	if errors.As(err, &api) {
		return api.StatusCode == http.StatusTooManyRequests || api.StatusCode >= 500 && api.StatusCode <= 599
	}
	switch TransportFailureKind(err) {
	case "connection_reset", "connection_aborted", "connection_refused",
		"host_unreachable", "network_unreachable", "connection_closed",
		"unexpected_eof", "timeout", "deadline":
		return true
	case "dns":
		var dns *net.DNSError
		return errors.As(err, &dns) && !dns.IsNotFound && (dns.IsTemporary || dns.IsTimeout)
	}
	return false
}

func (w *SandboxWriter) upload(ctx context.Context, full, mimeType string, size int64, source io.Reader, owned bool, owner, preparedSHA string) (uploaded Entry, uploadErr error) {
	if owner != "" && (!owned || !validPendingDigest(owner)) {
		return Entry{}, ErrWriteContractUnverified
	}
	// No artificial upload-size cap. The multipart Content-Length must
	// still be representable in int64; check it before starting a session.
	if w.journal == nil && !w.offlineTest {
		// Existing SDK callers must explicitly opt into persistence too.
		return Entry{}, ErrSandboxUploadJournalRequired
	}
	if !w.scope(full) || full == w.root || !validFileName(path.Base(full)) ||
		source == nil || size < 0 || mimeType == "" {
		return Entry{}, ErrWriteContractUnverified
	}
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	parent := path.Dir(full)
	if !w.scope(parent) {
		return Entry{}, ErrWriteContractUnverified
	}
	// Validate the exact upload Content-Length before any network request,
	// local source read or journal mutation. No arbitrary size ceiling.
	framing := multipart.NewWriter(io.Discard)
	boundary := framing.Boundary()
	overhead, err := calculateMultipartOverhead(boundary, mimeType, parent)
	if err != nil || overhead < 0 || size > math.MaxInt64-overhead {
		return Entry{}, errors.New("multipart Content-Length exceeds int64")
	}
	bodyLength := size + overhead
	release, err := w.claimUpload(full)
	if err != nil {
		return Entry{}, err
	}
	defer release()
	// Reserve the pathname durably BEFORE even considering a mutating
	// request. A process crash is then fail-closed on the next launch.
	journalRelease := false
	lookupFailed := false
	if w.journal != nil {
		if err := w.journal.acquireUpload(full, size, owner, preparedSHA); err != nil {
			return Entry{}, err
		}
		journalRelease = true // safe to undo until the first mutating POST
		defer func() {
			if journalRelease {
				if err := w.journal.release(full); err != nil {
					w.quarantineUpload(full)
					uploadErr = errors.Join(ErrSandboxUploadOutcomeUncertain, uploadErr, err)
					uploaded = Entry{}
				} else if lookupFailed {
					uploadErr = errors.Join(ErrSandboxUploadNotDispatched, uploadErr)
				}
			}
		}()
	}
	exists, err := w.uploadTargetExists(ctx, full)
	if err != nil {
		lookupFailed = true
		return Entry{}, err
	}
	if exists {
		return Entry{}, errors.New("refusing overwrite: target already exists")
	}
	serial := w.uploadSerial.Add(1)
	if serial > math.MaxInt32 {
		return Entry{}, errors.New("upload request ID exhausted")
	}
	requestID := int(serial)
	// Exact-name write is needed for POSIX/FUSE semantics. Never silently
	// upload under a server-chosen filename on retry/collision.
	spec := UploadFileSpec{ID: requestID, AutoRename: false, Category: "Autoload", CreatesFolders: true, FilePath: full, FileType: mimeType, Size: size}
	mutation, err := BuildUploadSessionMutation([]UploadFileSpec{spec})
	if err != nil {
		return Entry{}, err
	}
	// This is the last safe point to observe cancellation before retaining the
	// non-replayable session POST intent. If cancellation is already visible,
	// release the claim as definite no-dispatch; after this boundary, transport
	// errors remain quarantined because dispatch can no longer be disproven.
	if err := ctx.Err(); err != nil {
		lookupFailed = true
		return Entry{}, err
	}
	// Once a session POST could have been sent, retain the marker for
	// every ambiguous outcome, including a crash or network timeout.
	journalRelease = false
	res, err := w.sendUpload(ctx, "session", mutation.Route.Path, "application/json", strings.NewReader(string(mutation.Body)))
	if err != nil {
		// A lost session-creation response may still leave a name reservation.
		// Do not blindly request a second session for the same pathname.
		w.quarantineUpload(full)
		return Entry{}, errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	if res.StatusCode != http.StatusOK {
		status := res.StatusCode
		res.Body.Close()
		statusErr := &APIError{Operation: mutation.Route.Path, StatusCode: status}
		// Important: a 409 is NOT proof that the provider declined
		// to create a session. An earlier session may reserve the same
		// filename; the session lifecycle/expiry contract is unknown.
		// Keep the durable marker for 409 and all other non-200
		// responses, including 408/429/5xx. No automatic retry.
		w.quarantineUpload(full)
		return Entry{}, errors.Join(ErrSandboxUploadOutcomeUncertain, statusErr)
	}
	// The server acknowledged creating a session. Every subsequent
	// failure leaves its server-side outcome indeterminate. Do not allow
	// another upload of this exact path through this writer instance.
	defer func() {
		if uploadErr != nil {
			w.quarantineUpload(full)
			uploadErr = errors.Join(ErrSandboxUploadOutcomeUncertain, uploadErr)
		}
	}()
	var sessions UploadSessionsResponse
	err = json.NewDecoder(io.LimitReader(res.Body, maxJSONBody+1)).Decode(&sessions)
	res.Body.Close()
	if err != nil {
		return Entry{}, &UploadProtocolError{Stage: "session_response", Kind: "json"}
	}
	if len(sessions.Sessions) != 1 {
		return Entry{}, &UploadProtocolError{Stage: "session_response", Kind: "session_count"}
	}
	s := sessions.Sessions[0]
	// Report only the field name, never private file paths, session IDs,
	// JWT values or response bodies. This is safe for INFO-level VFS logs.
	if s.ID != requestID {
		return Entry{}, &UploadProtocolError{Stage: "session_response", Kind: "client_id"}
	}
	if s.Size != size {
		return Entry{}, &UploadProtocolError{Stage: "session_response", Kind: "size"}
	}
	if s.FilePath != full {
		// Safe structural diagnostics only: never log private path contents.
		return Entry{}, fmt.Errorf("%w: filePath (sameParent=%t sameName=%t absolute=%t inSandbox=%t gotLen=%d expectedLen=%d)", &UploadProtocolError{Stage: "session_response", Kind: "file_path"},
			path.Dir(s.FilePath) == parent, path.Base(s.FilePath) == path.Base(full),
			strings.HasPrefix(s.FilePath, "/"), w.scope(s.FilePath), len(s.FilePath), len(full))
	}
	if !validUploadSessionID(s.SessionID) {
		return Entry{}, &UploadProtocolError{Stage: "session_response", Kind: "session_id"}
	}
	if s.FileID == "" {
		return Entry{}, &UploadProtocolError{Stage: "session_response", Kind: "file_id"}
	}
	// Calculate exact multipart length without buffering the file, so net/http
	// sends Content-Length rather than Transfer-Encoding: chunked.
	// The known source size is supplied by rclone's VFS writeback cache.
	pipeR, pipeW := io.Pipe()
	multi := multipart.NewWriter(pipeW)
	if err := multi.SetBoundary(boundary); err != nil {
		pipeR.Close()
		pipeW.Close()
		return Entry{}, errors.New("cannot set multipart boundary")
	}
	type multipartProducerResult struct {
		err   error
		stage string
		kind  string
	}
	done := make(chan multipartProducerResult, 1)
	fileSource := multipartSourceReader{reader: source, started: time.Now()}
	go func() {
		result := multipartProducerResult{stage: "multipart_header", kind: "write"}
		h := sha256.New()
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="file"; filename="blob"`)
		header.Set("Content-Type", mimeType)
		part, e := multi.CreatePart(header)
		if e == nil {
			result.stage, result.kind = "multipart_source", "read"
			_, e = io.CopyN(part, io.TeeReader(&fileSource, h), size)
		}
		// Persist proof of the complete source BEFORE sending the trailing
		// multipart fields/boundary. Waiting for send to return loses this
		// digest if the process dies while awaiting the provider receipt.
		// This records source bytes only; it never confirms remote success
		// or releases the pending pathname reservation.
		if e == nil && preparedSHA != "" {
			if hex.EncodeToString(h.Sum(nil)) != preparedSHA {
				result.stage, result.kind = "source_checksum", "source_changed"
				e = errors.New("prepared upload source checksum changed")
			}
		} else if e == nil && w.journal != nil {
			result.stage, result.kind = "source_checksum", "local_io"
			if digestErr := w.journal.setSourceChecksum(full, hex.EncodeToString(h.Sum(nil))); digestErr != nil {
				e = errors.New("cannot persist upload source checksum")
			}
		}
		if e == nil {
			result.stage, result.kind = "multipart_trailer", "write"
			e = multi.WriteField("path", parent)
		}
		if e == nil {
			e = multi.Close()
		}
		pipeW.CloseWithError(e)
		result.err = e
		done <- result
	}()
	response, err := w.sendUpload(ctx, "multipart", "/upload/file/"+s.SessionID, multi.FormDataContentType(), pipeR, bodyLength)
	if err != nil {
		reading := fileSource.reading.Load()
		lastProgress := fileSource.lastProgress.Load()
		failedAt := time.Since(fileSource.started)
		pipeR.CloseWithError(err)
		if stop, _ := ctx.Value(multipartSourceCancelKey{}).(context.CancelFunc); stop != nil {
			stop()
		}
		<-done
		progress := fileSource.progress(size)
		progress.transportFailed, progress.readingAtFailure = true, reading
		if lastProgress != 0 {
			progress.sinceSourceProgress = failedAt - time.Duration(lastProgress-1)
			progress.observedSourceProgress = true
		}
		return Entry{}, errors.Join(err, progress)
	}
	defer response.Body.Close()
	if producer := <-done; producer.err != nil {
		failure := errors.Join(&UploadProtocolError{Stage: producer.stage, Kind: producer.kind}, fileSource.progress(size))
		// A provider can send a non-200 response before the trailing multipart
		// field is written. Retain that observed HTTP status as well as the
		// interrupted source stream; neither settles the upload outcome.
		if response.StatusCode != http.StatusOK {
			failure = errors.Join(&APIError{Operation: "/upload/file/{sessionId}", StatusCode: response.StatusCode}, failure)
		}
		return Entry{}, failure
	}
	if response.StatusCode != http.StatusOK {
		return Entry{}, &APIError{Operation: "/upload/file/{sessionId}", StatusCode: response.StatusCode}
	}
	var confirm UploadReceipt
	body := &io.LimitedReader{R: response.Body, N: maxJSONBody + 1}
	decoder := json.NewDecoder(body)
	if err := decoder.Decode(&confirm); err != nil {
		return Entry{}, &UploadProtocolError{Stage: "multipart_response", Kind: "json"}
	}
	if _, err := decoder.Token(); err != io.EOF || body.N == 0 {
		return Entry{}, &UploadProtocolError{Stage: "multipart_response", Kind: "json"}
	}
	if confirm.Message == "" {
		return Entry{}, &UploadProtocolError{Stage: "multipart_response", Kind: "confirmation"}
	}
	if w.journal != nil {
		if err := w.journal.recordMultipartAcknowledgment(full); err != nil {
			return Entry{}, errors.Join(&UploadProtocolError{Stage: "multipart_acknowledgment", Kind: "local_io"}, err)
		}
	}
	obj, err := awaitMutationVisibility(ctx, full, true, w.c.findUploadedObject, true)
	if err != nil {
		kind := TransportFailureKind(err)
		if errors.Is(err, errMutationNotVisible) {
			kind = "not_visible"
		} else if kind == "transport" {
			kind = "metadata"
		}
		return Entry{}, errors.Join(&UploadProtocolError{Stage: "visibility", Kind: kind}, err)
	}
	if obj.IsFolder || obj.Bytes != size {
		return Entry{}, &UploadProtocolError{Stage: "visibility", Kind: "metadata"}
	}
	if owned {
		if obj.ID <= 0 || !recoveryEntryMatchesPath(obj, full) {
			return Entry{}, &UploadProtocolError{Stage: "visibility", Kind: "identity"}
		}
		if err := w.journal.recordOwnedUpload(full, obj.ID, size); err != nil {
			return Entry{}, errors.Join(ErrSandboxUploadOutcomeUncertain, &UploadProtocolError{Stage: "ownership_receipt", Kind: "local_io"}, err)
		}
	}
	journalRelease = true // confirmed receipt and expected cloud metadata
	return obj, nil
}

// checkFileMutation refuses changes while ANY upload has an uncertain
// outcome. A pending reservation can outlive the process and must never
// be silently discarded by rename, move or copy.
func (w *SandboxWriter) checkFileMutation(ctx context.Context, source, destination string) (Entry, error) {
	if !w.scope(source) || !w.scope(destination) || source == w.root ||
		destination == w.root || source == destination ||
		!validFileName(path.Base(destination)) {
		return Entry{}, ErrWriteContractUnverified
	}
	if w.journal == nil && !w.offlineTest {
		return Entry{}, ErrSandboxUploadJournalRequired
	}
	if w.journal != nil {
		pending, err := w.journal.hasAnyPending(ctx)
		if err != nil {
			return Entry{}, err
		}
		if pending {
			return Entry{}, ErrSandboxUploadOutcomeUncertain
		}
	}
	entry, err := w.c.Find(ctx, source)
	if err != nil {
		return Entry{}, err
	}
	if entry.IsFolder || entry.ID <= 0 {
		return Entry{}, errors.New("file mutation requires existing regular file")
	}
	if _, err := w.c.Find(ctx, destination); err == nil {
		return Entry{}, errors.New("file mutation destination already exists")
	} else if !IsPathMissing(err) {
		return Entry{}, err
	}
	return entry, nil
}

// applyFileMutation reserves both paths durably before sending a POST.
// If the response or readback is ambiguous, both names remain quarantined
// across process restarts. No automatic rename/move/copy retry is safe.
func (w *SandboxWriter) applyFileMutation(ctx context.Context, source, destination string, previous Entry, mutation ObservedMutation, moving bool) (Entry, error) {
	if w.journal != nil {
		if err := w.journal.acquire(source, previous.Bytes); err != nil {
			return Entry{}, err
		}
		if err := w.journal.acquire(destination, previous.Bytes); err != nil {
			if releaseErr := w.journal.release(source); releaseErr != nil {
				w.quarantineUpload(source)
				return Entry{}, errors.Join(err, releaseErr)
			}
			return Entry{}, err
		}
	}
	// Once a POST can leave the machine, preserve both path reservations
	// on every error. For the offline lab, use only in-memory quarantine.
	quarantine := true
	defer func() {
		if quarantine {
			w.quarantineUpload(source)
			w.quarantineUpload(destination)
		}
	}()
	if _, err := w.sendMutation(ctx, mutation); err != nil {
		return Entry{}, err
	}
	result, err := w.awaitObject(ctx, destination, true)
	if err != nil {
		return Entry{}, err
	}
	if result.IsFolder || result.Bytes != previous.Bytes {
		return Entry{}, errors.New("mutation result metadata differs; manual review required")
	}
	if moving {
		if _, err := w.awaitObject(ctx, source, false); err != nil {
			return Entry{}, err
		}
	} else {
		sourceObject, err := w.awaitObject(ctx, source, true)
		if err != nil {
			return Entry{}, err
		}
		if sourceObject.Bytes != previous.Bytes || sourceObject.IsFolder {
			return Entry{}, errors.New("copy changed the original metadata")
		}
	}
	if w.journal != nil {
		// Releasing two reservations is not atomic. On any error at least
		// one remains; also keep the in-memory quarantine fail-closed.
		if err := w.journal.release(destination); err != nil {
			return Entry{}, errors.New("confirmed mutation but destination journal release failed")
		}
		if err := w.journal.release(source); err != nil {
			return Entry{}, errors.New("confirmed mutation but source journal release failed")
		}
	}
	quarantine = false
	return result, nil
}

// RenameFile uses the observed server-side rename endpoint. It never
// overwrites existing files or automatically retries uncertain POSTs.
func (w *SandboxWriter) RenameFile(ctx context.Context, source, newName string) (Entry, error) {
	if !validFileName(newName) {
		return Entry{}, ErrWriteContractUnverified
	}
	destination := path.Join(path.Dir(source), newName)
	releaseSource, err := w.claimUpload(source)
	if err != nil {
		return Entry{}, err
	}
	defer releaseSource()
	releaseDestination, err := w.claimUpload(destination)
	if err != nil {
		return Entry{}, err
	}
	defer releaseDestination()
	entry, err := w.checkFileMutation(ctx, source, destination)
	if err != nil {
		return Entry{}, err
	}
	mutation, err := BuildRenameMutation(entry.ID, newName, false)
	if err != nil {
		return Entry{}, err
	}
	return w.applyFileMutation(ctx, source, destination, entry, mutation, true)
}

// TransferFile uses observed /files/move and /files/copy operations,
// whose toPath field is the DESTINATION DIRECTORY, not the final filename.
// All mutations stay strictly inside the dedicated test sandbox.
func (w *SandboxWriter) TransferFile(ctx context.Context, kind MutationKind, source, targetDir string) (Entry, error) {
	if kind != MutationMove && kind != MutationCopy || !w.scope(targetDir) {
		return Entry{}, ErrWriteContractUnverified
	}
	destination := path.Join(targetDir, path.Base(source))
	releaseSource, err := w.claimUpload(source)
	if err != nil {
		return Entry{}, err
	}
	defer releaseSource()
	releaseDestination, err := w.claimUpload(destination)
	if err != nil {
		return Entry{}, err
	}
	defer releaseDestination()
	entry, err := w.checkFileMutation(ctx, source, destination)
	if err != nil {
		return Entry{}, err
	}
	if targetDir == "/" {
		if _, err := w.c.ListAll(ctx, "/"); err != nil {
			return Entry{}, err
		}
	} else {
		dirEntry, err := w.c.Find(ctx, targetDir)
		if err != nil {
			return Entry{}, err
		}
		if !dirEntry.IsFolder {
			return Entry{}, errors.New("destination must be an existing directory")
		}
	}
	mutation, err := BuildTransferMutation(kind, []MutationFile{{FromPath: source, ToPath: targetDir}}, false)
	if err != nil {
		return Entry{}, err
	}
	return w.applyFileMutation(ctx, source, destination, entry, mutation, kind == MutationMove)
}

func (w *SandboxWriter) Remove(ctx context.Context, full string) error {
	return w.removeExpected(ctx, full, nil, "")
}

// RemoveExpected is create-only-source cleanup, bound to a reviewed provider
// identity. The durable ownership receipt precedes the one POST and prevents
// replay after restart even if its outcome is unknown. It accepts files only.
func (w *SandboxWriter) RemoveExpected(ctx context.Context, full string, id, size int64) error {
	if w == nil || w.journal == nil || id <= 0 || size <= 0 {
		return ErrWriteContractUnverified
	}
	if err := w.CheckCleanupReady(ctx); err != nil {
		return err
	}
	return w.removeExpected(ctx, full, &softDeleteReceipt{FileID: id, FileBytes: size}, "")
}

var ErrSandboxObjectChanged = errors.New("sandbox object no longer matches reviewed identity")

// RemoveExpectedConfirmed waits for exact active-ID absence and a matching
// Trash entry after a single acknowledged POST. The review must reference the
// writer's own journal. Any error after dispatch leaves the original receipt
// for separate GET-only reconciliation.
func (w *SandboxWriter) RemoveExpectedConfirmed(ctx context.Context, full string, id, size int64, journal string) error {
	if w == nil || w.journal == nil || journal != w.journal.dir || id <= 0 || size <= 0 {
		return ErrWriteContractUnverified
	}
	if err := w.CheckCleanupReady(ctx); err != nil {
		return err
	}
	return w.removeExpected(ctx, full, &softDeleteReceipt{FileID: id, FileBytes: size}, journal)
}

func (w *SandboxWriter) removeExpected(ctx context.Context, full string, expected *softDeleteReceipt, confirmationJournal string) error {
	if !w.scope(full) || full == w.root {
		return ErrWriteContractUnverified
	}
	release, err := w.claimUpload(full)
	if err != nil {
		return err
	}
	defer release()
	if w.journal != nil {
		replacement, e := w.loadReplacement(full)
		if e != nil && !errors.Is(e, os.ErrNotExist) || e == nil && replacement.Phase != "complete" {
			return ErrReplacementPending
		}
	}
	w.inflightMu.Lock()
	_, pending := w.uncertain[full]
	w.inflightMu.Unlock()
	if w.journal != nil {
		persisted, err := w.journal.contains(full)
		if err != nil {
			return err
		}
		pending = pending || persisted
	}
	if pending {
		return ErrSandboxUploadOutcomeUncertain
	}
	obj, err := w.lookup(ctx, full)
	if err != nil {
		return err
	}
	if expected != nil && (obj.IsFolder || obj.ID != expected.FileID || obj.Bytes != expected.FileBytes) {
		return ErrSandboxObjectChanged
	}
	if obj.IsFolder {
		if w.journal != nil {
			pending, err := w.journal.hasAnyPending(ctx)
			if err != nil {
				return err
			}
			if pending {
				return ErrSandboxUploadOutcomeUncertain
			}
		}
		children, err := w.c.ListAll(ctx, full)
		if err != nil {
			return err
		}
		if len(children) != 0 {
			return errors.New("refusing to delete nonempty directory")
		}
	}
	if obj.ID <= 0 {
		return errors.New("invalid file ID")
	}
	// The trash API strips the original directory from filePath.
	// Persist the exact original cloud ID BEFORE soft-delete so a
	// future selective purge cannot accidentally target an unrelated
	// entry with the same generic basename.
	if w.journal != nil {
		if err := w.journal.recordSoftDelete(full, obj.ID, obj.Bytes); err != nil {
			return err
		}
	}
	mutation, err := BuildDeleteMutation([]string{strconv.FormatInt(obj.ID, 10)})
	if err != nil {
		return err
	}
	if _, err := w.sendMutation(ctx, mutation); err != nil {
		if expected != nil {
			return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
		}
		return err
	}
	if confirmationJournal == "" {
		_, err = w.awaitObject(ctx, full, false)
	} else {
		_, err = w.c.inspectOwnedSoftDelete(ctx, w.root, confirmationJournal, full, obj.ID, obj.Bytes, true)
	}
	if err != nil && expected != nil {
		return errors.Join(ErrSandboxUploadOutcomeUncertain, err)
	}
	return err
}
