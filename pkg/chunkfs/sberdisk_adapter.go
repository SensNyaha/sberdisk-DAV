package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"path"
	"strings"
	"sync"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// SberDiskAdapter is an EXPERIMENTAL network adapter, not enabled by the
// offline FUSE command. It can only use a caller-supplied SDK sandbox
// writer with its own persistent mutation-session journal.
// Nothing is sent to the real provider unless its methods are invoked.
type SberDiskAdapter struct {
	client                     *sdk.Client
	writer                     *sdk.SandboxWriter
	sandbox                    string
	maxChunk                   int64
	maxFinal                   int64
	blockDownloadTimeout       time.Duration // immutable GET only; set at construction
	publishedRangeStallTimeout time.Duration // bounded ordinary-final verification ranges
	publishedRangeConnMu       sync.Mutex
	publishedRangeFreshUntil   time.Time
	parentsMu                  sync.Mutex
	parents                    map[string]struct{}
	publicationJournal         string // explicit opt-in; readonly evidence is allowed
}

const (
	DefaultLiveObjectMax          int64 = 100_000_000
	immutableBlockDownloadTimeout       = 2 * time.Minute
	LargePublicationThreshold     int64 = 1 << 30
	// This explicit opt-in tier is separate from the unchanged default CLI cap.
	MaxLivePublicationBytes       int64 = 4 << 30
	MinLargePublicationBlockBytes int64 = 2 << 20
)

// SandboxRoot is solely the strict dedicated SDK test sandbox, never an
// arbitrary account folder. This immutable binding is persisted by FUSE.
func (s *SberDiskAdapter) SandboxRoot() string {
	if s == nil {
		return ""
	}
	return s.sandbox
}

func validAdapterSandbox(root string) bool {
	if path.Clean(root) != root || path.Dir(root) != "/" {
		return false
	}
	name := path.Base(root)
	if !strings.HasPrefix(name, "_go_sberdisk_rwtest_") || len(name) < len("_go_sberdisk_rwtest_")+8 || len(name) > 100 {
		return false
	}
	for _, c := range name {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

// NewSberDiskAdapter accepts a previously constructed journal-gated SDK
// writer. Writable legacy adapters keep the 100-MiB safety cap. A writerless
// adapter may read larger existing legacy files; its SDK client cannot mutate
// the cloud and all adapter write methods fail closed.
func NewSberDiskAdapter(c *sdk.Client, w *sdk.SandboxWriter, root string, maxChunk, maxFinal int64) (*SberDiskAdapter, error) {
	ceiling := DefaultLiveObjectMax
	if w == nil {
		ceiling = MaxLivePublicationBytes
	}
	return newSberDiskAdapter(c, w, root, maxChunk, maxFinal, ceiling)
}

func newSberDiskAdapter(c *sdk.Client, w *sdk.SandboxWriter, root string, maxChunk, maxFinal, ceiling int64) (*SberDiskAdapter, error) {
	if c == nil || !validAdapterSandbox(root) || maxChunk < 4096 || maxChunk > 16<<20 ||
		maxFinal < 0 || maxFinal > ceiling {
		return nil, ErrInvalid
	}
	return &SberDiskAdapter{client: c, writer: w, sandbox: root, maxChunk: maxChunk, maxFinal: maxFinal, blockDownloadTimeout: immutableBlockDownloadTimeout}, nil
}
func (s *SberDiskAdapter) target(key string) (string, error) {
	if s == nil || key == "" || len(key) > 220 || path.Clean(key) != key ||
		strings.ContainsAny(key, "\\\x00\r\n") ||
		strings.HasPrefix(key, "/") || strings.Contains(key, "..") && !(s.publicationJournal != "" && validPublicationKey(key)) ||
		!s.acceptsObservedKey(key) {
		return "", ErrInvalid
	}
	return s.sandbox + "/" + key, nil
}
func (s *SberDiskAdapter) object(ctx context.Context, key string) (sdk.Entry, error) {
	full, err := s.target(key)
	if err != nil {
		return sdk.Entry{}, err
	}
	lookup := s.client.Find
	if strings.HasPrefix(key, "chunkfs/") {
		// Immutable source bytes are independently checked against the
		// manifest SHA. Resolve fresh presence without listing later pages.
		lookup = s.client.FindFirst
	}
	entry, err := lookup(ctx, full)
	if err != nil {
		return sdk.Entry{}, err
	}
	if entry.IsFolder || entry.ID <= 0 {
		return sdk.Entry{}, ErrCorrupt
	}
	return entry, nil
}
func (s *SberDiskAdapter) download(ctx context.Context, e sdk.Entry, offset int64) (io.ReadCloser, error) {
	var resp sdk.DownloadResponse
	var err error
	if e.DownloadURL != "" {
		resp, err = s.client.DownloadURL(ctx, e.DownloadURL, offset)
	} else {
		resp, err = s.client.Download(ctx, e.ID, offset)
	}
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// The real provider returns 422 when listing children of a nonexistent
// parent. createsFolders in a later upload session cannot repair that
// earlier metadata lookup. Prepare scoped parents in ancestor order before
// Upload, serializing directory setup across concurrent file volumes.
func (s *SberDiskAdapter) ensureParents(ctx context.Context, full string) error {
	s.parentsMu.Lock()
	defer s.parentsMu.Unlock()
	parent := path.Dir(full)
	if parent == s.sandbox {
		return nil
	}
	if !strings.HasPrefix(parent, s.sandbox+"/") || s.writer == nil {
		return ErrInvalid
	}
	current := s.sandbox
	for _, component := range strings.Split(strings.TrimPrefix(parent, s.sandbox+"/"), "/") {
		current += "/" + component
		if _, known := s.parents[current]; known {
			continue
		}
		if err := s.writer.EnsureDirectory(ctx, current); err != nil {
			// A GET-only failure cannot strand an upload intent. Keep the
			// intent if a parent create may have reached the provider.
			if errors.Is(err, sdk.ErrSandboxDirectoryCreateNotDispatched) {
				return errors.Join(errPutNotDispatched, err)
			}
			return err
		}
		if s.parents == nil {
			s.parents = make(map[string]struct{})
		}
		s.parents[current] = struct{}{}
	}
	return nil
}

func (s *SberDiskAdapter) PutOnce(ctx context.Context, key string, p []byte) error {
	if s.writer == nil || !strings.HasPrefix(key, "chunkfs/") ||
		len(p) == 0 || int64(len(p)) > s.maxChunk {
		return ErrInvalid
	}
	full, err := s.target(key)
	if err != nil {
		return err
	}
	if err := s.ensureParents(ctx, full); err != nil {
		return err
	}
	// SandboxWriter.Upload itself enforces create-only, a durable upload
	// session journal, exact Content-Length and no blind retry.
	entry, err := s.writer.UploadOwnedBytes(ctx, full, "application/octet-stream", p)
	if err != nil {
		return classifySandboxUploadError(err)
	}
	if entry.IsFolder || entry.Bytes != int64(len(p)) {
		return ErrCorrupt
	}
	return nil
}

func classifySandboxUploadError(err error) error {
	if errors.Is(err, sdk.ErrSandboxUploadNotDispatched) && !errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		return errors.Join(errPutNotDispatched, err)
	}
	return err
}
func (s *SberDiskAdapter) Get(ctx context.Context, key string) ([]byte, error) {
	return s.getChunk(ctx, key, nil)
}

func (s *SberDiskAdapter) getChunk(ctx context.Context, key string, expected *ObjectIdentity) ([]byte, error) {
	if !strings.HasPrefix(key, "chunkfs/") {
		return nil, ErrInvalid
	}
	e, err := s.object(ctx, key)
	if err != nil {
		return nil, &blockReadPhaseError{"metadata", providerBlockReadError(ctx, false, err)}
	}
	if e.Bytes < 0 || e.Bytes > s.maxChunk {
		return nil, ErrBudget
	}
	if expected != nil && (e.ID != expected.ID || e.Bytes != expected.Size) {
		return nil, ErrBusy
	}
	// An immutable block is at most 16 MiB, unlike a final-file stream.
	// Keep an individual body stall from consuming the entire detached
	// post-PUT verification context. Classify against the parent context:
	// a per-attempt timeout can be retried under the existing GET policy,
	// but cancellation of the parent must not admit another attempt.
	downloadCtx, cancel := context.WithTimeout(ctx, s.blockDownloadTimeout)
	defer cancel()
	reader, err := s.download(downloadCtx, e, 0)
	if err != nil {
		return nil, s.blockDownloadError(ctx, e.DownloadURL != "", "download_headers", err)
	}
	// Reserve the listed size once, with room for the oversize probe
	// and ReadFrom's final read. Avoid growing and copying each block
	// repeatedly while keeping the reader's original error semantics.
	var body bytes.Buffer
	body.Grow(int(e.Bytes) + bytes.MinRead + 1)
	n, err := body.ReadFrom(io.LimitReader(reader, e.Bytes+1))
	_ = reader.Close()
	if err != nil {
		return nil, s.blockDownloadError(ctx, e.DownloadURL != "", "download_body", err)
	}
	if n != e.Bytes {
		return nil, ErrCorrupt
	}
	return body.Bytes(), nil
}

func (s *SberDiskAdapter) blockDownloadError(ctx context.Context, signed bool, phase string, err error) error {
	err = providerBlockReadError(ctx, signed, err)
	if errors.Is(err, ErrSignedBlockReadTimeout) || errors.Is(err, ErrSignedBlockReadReset) {
		s.client.CloseIdleReadConnections()
	}
	return &blockReadPhaseError{phase, err}
}

type blockReadPhaseError struct {
	phase string
	err   error
}

func (e *blockReadPhaseError) Error() string {
	return "immutable block " + e.phase + ": " + e.err.Error()
}
func (e *blockReadPhaseError) Unwrap() error { return e.err }

// BlockReadFailurePhase returns a fixed diagnostic label without exposing
// the immutable key, signed URL, provider response or credentials.
// Existing error identity and retry classifications are preserved.
func BlockReadFailurePhase(err error) string {
	var phase *blockReadPhaseError
	if errors.As(err, &phase) {
		switch phase.phase {
		case "metadata", "download_headers", "download_body":
			return phase.phase
		}
	}
	return ""
}

// ErrSignedBlockReadTimeout identifies a timeout inside a signed block GET
// while the caller's operation context was still live.
var ErrSignedBlockReadTimeout = errors.New("signed block download timed out")

// ErrSignedBlockReadReset identifies a reset during an immutable signed GET
// while its parent operation context is still live.
var ErrSignedBlockReadReset = errors.New("signed block download connection reset")

// ErrBlockReadInterrupted marks provider EOF or transient DNS failure
// during an immutable block lookup or download with a live context.
var ErrBlockReadInterrupted = errors.New("provider block read ended unexpectedly")

func providerBlockReadError(ctx context.Context, signed bool, err error) error {
	if ctx.Err() != nil {
		return err
	}
	kind := sdk.TransportFailureKind(err)
	if kind == "unexpected_eof" || isTransientDNSError(err) {
		return errors.Join(ErrBlockReadInterrupted, err)
	}
	if signed && kind == "connection_reset" {
		return errors.Join(ErrSignedBlockReadReset, err)
	}
	if signed && (kind == "timeout" || kind == "deadline") {
		return errors.Join(ErrSignedBlockReadTimeout, err)
	}
	return err
}

func isTransientDNSError(err error) bool {
	var dns *net.DNSError
	return errors.As(err, &dns) && !dns.IsNotFound && (dns.IsTemporary || dns.IsTimeout)
}

func (s *SberDiskAdapter) PutStreamOnce(ctx context.Context, key string, size int64, r io.Reader) error {
	if s.writer == nil || !strings.HasPrefix(key, "final/") || size < 0 ||
		size > s.maxFinal || r == nil {
		return ErrInvalid
	}
	full, err := s.target(key)
	if err != nil {
		return err
	}
	if err := s.ensureParents(ctx, full); err != nil {
		return err
	}
	e, err := s.writer.Upload(ctx, full, "application/octet-stream", size, r)
	if err != nil {
		return classifySandboxUploadError(err)
	}
	if e.IsFolder || e.Bytes != size {
		return ErrCorrupt
	}
	return nil
}

// FinalSize uses an authenticated metadata GET; it never downloads
// body bytes or changes cloud state. Budget reservations use this
// known size before opening the final object read stream.
func (s *SberDiskAdapter) FinalSize(ctx context.Context, key string) (int64, error) {
	if !strings.HasPrefix(key, "final/") {
		return 0, ErrInvalid
	}
	e, err := s.object(ctx, key)
	if err != nil {
		return 0, err
	}
	if e.Bytes < 0 || e.Bytes > s.maxFinal {
		return 0, ErrBudget
	}
	return e.Bytes, nil
}
func (s *SberDiskAdapter) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	if !strings.HasPrefix(key, "final/") {
		return nil, ErrInvalid
	}
	e, err := s.object(ctx, key)
	if err != nil {
		return nil, err
	}
	if e.Bytes < 0 || e.Bytes > s.maxFinal {
		return nil, ErrBudget
	}
	return s.download(ctx, e, 0)
}
func (s *SberDiskAdapter) ReadFinalAt(ctx context.Context, key string, p []byte, off int64) (int, error) {
	if off < 0 || !strings.HasPrefix(key, "final/") {
		return 0, ErrInvalid
	}
	e, err := s.object(ctx, key)
	if err != nil {
		return 0, err
	}
	if e.Bytes < 0 || e.Bytes > s.maxFinal {
		return 0, ErrBudget
	}
	if off >= e.Bytes {
		return 0, io.EOF
	}
	if int64(len(p)) > e.Bytes-off {
		p = p[:e.Bytes-off]
	}
	reader, err := s.download(ctx, e, off)
	if err != nil {
		return 0, err
	}
	defer reader.Close()
	n, err := io.ReadFull(reader, p)
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return n, ErrCorrupt
	}
	return n, err
}
func (s *SberDiskAdapter) CheckGCReady(ctx context.Context) error {
	if s.writer == nil {
		return ErrInvalid
	}
	return s.writer.CheckCleanupReady(ctx)
}
func (s *SberDiskAdapter) DeleteChunk(ctx context.Context, key string) error {
	if s.writer == nil || !strings.HasPrefix(key, "chunkfs/") {
		return ErrInvalid
	}
	full, err := s.target(key)
	if err != nil {
		return err
	}
	if err := s.CheckGCReady(ctx); err != nil {
		return err
	}
	// Called ONLY after Final.Verify and durable per-object GC intent.
	// Quarantine is checked across the journal, not just the source pathname.
	return s.writer.Remove(ctx, full)
}
func (s *SberDiskAdapter) ChunkExists(ctx context.Context, key string) (bool, error) {
	if !strings.HasPrefix(key, "chunkfs/") {
		return false, ErrInvalid
	}
	full, err := s.target(key)
	if err != nil {
		return false, err
	}
	e, err := s.client.Find(ctx, full)
	if sdk.IsPathMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if e.IsFolder {
		return false, fmt.Errorf("%w: cloud object is a folder", ErrCorrupt)
	}
	return true, nil
}

var _ Store = (*SberDiskAdapter)(nil)
var _ FinalStore = (*SberDiskAdapter)(nil)
var _ GCStore = (*SberDiskAdapter)(nil)
