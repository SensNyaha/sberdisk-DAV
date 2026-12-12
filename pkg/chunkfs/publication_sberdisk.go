package chunkfs

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const (
	publishedRangeStallTimeout = 2 * time.Minute
	publishedRangeFreshWindow  = time.Minute
)

var errPublishedIdentityRead = errors.New("published object identity check failed")

// NewSberDiskPublicationAdapter explicitly supplies local ownership evidence.
// A nil writer supports GET-only cold reads/recovery; it is never constructed
// implicitly. The legacy constructor cannot access ordinary publication paths.
func NewSberDiskPublicationAdapter(c *sdk.Client, w *sdk.SandboxWriter, root, journal string, maxChunk, maxFinal int64) (*SberDiskAdapter, error) {
	if maxFinal > LargePublicationThreshold && maxChunk < MinLargePublicationBlockBytes {
		return nil, ErrInvalid
	}
	a, err := newSberDiskAdapter(c, w, root, maxChunk, maxFinal, MaxLivePublicationBytes)
	if err != nil {
		return nil, err
	}
	if w != nil {
		if err := w.CheckUploadJournalBinding(root, journal); err != nil {
			return nil, err
		}
	}
	if _, err := sdk.ListSandboxPendingUploads(root, journal); err != nil {
		return nil, err
	}
	a.publicationJournal = journal
	a.publishedRangeStallTimeout = publishedRangeStallTimeout
	return a, nil
}

func (s *SberDiskAdapter) publicationTarget(p Publication) (string, string, error) {
	if s == nil || !p.valid() || p.Size > s.maxFinal {
		return "", "", ErrInvalid
	}
	if err := s.CheckPublicationRoute(p.Key); err != nil {
		return "", "", err
	}
	owner, err := p.OwnerSHA256()
	if err != nil {
		return "", "", err
	}
	return s.sandbox + "/" + p.Key, owner, nil
}

func (s *SberDiskAdapter) CheckPublicationRoute(key string) error {
	if s == nil || s.publicationJournal == "" || !validPublicationKey(key) || len(key) > 220 {
		return ErrInvalid
	}
	return nil
}

func (s *SberDiskAdapter) PreflightPublication(ctx context.Context, p Publication, existing bool) error {
	full, _, err := s.publicationTarget(p)
	if err != nil {
		return err
	}
	if existing {
		_, err = s.publishedObject(ctx, p)
		return err
	}
	// Walk from the known root: listing a nonexistent parent returns422 and
	// cannot safely stand in for proof that an exact target is absent.
	parent := s.sandbox
	parts := strings.Split(p.Key, "/")
	for _, part := range parts[:len(parts)-1] {
		parent += "/" + part
		entry, err := s.client.Find(ctx, parent)
		if sdk.IsPathMissing(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !entry.IsFolder {
			return ErrCorrupt
		}
	}
	_, err = s.client.Find(ctx, full)
	if sdk.IsPathMissing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return ErrPending // no existing-name adoption, including equal bytes
}

func (s *SberDiskAdapter) PutPublishedOnce(ctx context.Context, p Publication, source io.Reader) error {
	full, owner, err := s.publicationTarget(p)
	if err != nil {
		return err
	}
	if s.writer == nil || source == nil {
		return ErrInvalid
	}
	if err = s.ensureParents(ctx, full); err != nil {
		return err
	}
	entry, err := s.writer.UploadOwnedFor(ctx, full, "application/octet-stream", owner, p.Size, source)
	if err != nil {
		return classifySandboxUploadError(err)
	}
	if entry.IsFolder || entry.ID <= 0 || entry.Bytes != p.Size {
		return ErrCorrupt
	}
	return s.checkPublicationReceipt(p, full, owner, entry.ID)
}

func (s *SberDiskAdapter) checkPublicationReceipt(p Publication, full, owner string, id int64) error {
	receipt, err := sdk.ReadSandboxOwnedUploadFor(s.sandbox, s.publicationJournal, full, id, owner)
	if err != nil {
		return errors.Join(ErrPending, err)
	}
	if receipt.FileBytes != p.Size || receipt.SourceSHA256 != p.SHA256 {
		return ErrCorrupt
	}
	return nil
}

func (s *SberDiskAdapter) publishedObject(ctx context.Context, p Publication) (sdk.Entry, error) {
	full, owner, err := s.publicationTarget(p)
	if err != nil {
		return sdk.Entry{}, err
	}
	entry, err := s.client.Find(ctx, full)
	if err != nil {
		return sdk.Entry{}, err
	}
	if entry.IsFolder || entry.ID <= 0 || entry.Bytes != p.Size {
		return sdk.Entry{}, ErrCorrupt
	}
	if err = s.checkPublicationReceipt(p, full, owner, entry.ID); err != nil {
		return sdk.Entry{}, err
	}
	return entry, nil
}

func (s *SberDiskAdapter) OpenPublished(ctx context.Context, p Publication) (io.ReadCloser, error) {
	entry, err := s.publishedObject(ctx, p)
	if err != nil {
		return nil, err
	}
	return s.openPublishedEntry(ctx, p, entry, 0)
}

func (s *SberDiskAdapter) OpenPublishedRecovery(ctx context.Context, p Publication) (io.ReadCloser, func() error, error) {
	entry, settle, err := s.preparePublishedRecovery(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	r, err := s.openPublishedEntry(ctx, p, entry, 0)
	return r, settle, err
}

func (s *SberDiskAdapter) preparePublishedRecovery(ctx context.Context, p Publication) (sdk.Entry, func() error, error) {
	entry, err := s.publishedObject(ctx, p)
	if err != nil {
		return sdk.Entry{}, nil, err
	}
	full, owner, err := s.publicationTarget(p)
	if err != nil {
		return sdk.Entry{}, nil, err
	}
	settle, err := sdk.PrepareConfirmedSandboxUploadRelease(s.sandbox, s.publicationJournal, full, owner, entry.ID, p.Size, p.SHA256)
	if err != nil {
		return sdk.Entry{}, nil, err
	}
	return entry, settle, nil
}

func (s *SberDiskAdapter) preparePublishedRangeRecovery(ctx context.Context, p Publication) (publishedRangeRecovery, error) {
	original, settle, err := s.preparePublishedRecovery(ctx, p)
	if err != nil {
		return publishedRangeRecovery{}, err
	}
	freshEntry := func() (sdk.Entry, error) {
		entry, err := s.publishedObject(ctx, p)
		if err == nil && !samePublishedEntry(original, entry) {
			return sdk.Entry{}, ErrCorrupt
		}
		return entry, err
	}
	return publishedRangeRecovery{
		openAt: func(rangeCtx context.Context, off, length int64) (io.ReadCloser, error) {
			entry, err := freshEntry()
			if err != nil {
				return nil, err
			}
			body, err := s.openBoundedPublishedRange(rangeCtx, entry, p.Size, off, length)
			if err != nil {
				return nil, err
			}
			return s.pinPublishedEntry(ctx, p, entry, body), nil
		},
		close:  func() error { _, err := freshEntry(); return err },
		settle: settle,
	}, nil
}

// Prefer independent signed connections briefly after a transport stall.
// This changes only connection selection, not the range or retry count.
// Never retire active streams or influence the metadata/upload transport.
func (s *SberDiskAdapter) preferFreshPublishedRange(now time.Time) bool {
	s.publishedRangeConnMu.Lock()
	defer s.publishedRangeConnMu.Unlock()
	return now.Before(s.publishedRangeFreshUntil)
}

func (s *SberDiskAdapter) notePublishedRangeTransportFailure(ctx context.Context, err error, now time.Time) {
	if err == nil || ctx.Err() != nil {
		return
	}
	switch sdk.TransportFailureKind(err) {
	case "timeout", "deadline", "connection_reset":
	default:
		return
	}
	s.publishedRangeConnMu.Lock()
	defer s.publishedRangeConnMu.Unlock()
	// Do not perpetually extend the window on failures of fresh connections.
	if !now.Before(s.publishedRangeFreshUntil) {
		s.publishedRangeFreshUntil = now.Add(publishedRangeFreshWindow)
	}
}

func (s *SberDiskAdapter) openBoundedPublishedRange(ctx context.Context, entry sdk.Entry, size, off, length int64) (io.ReadCloser, error) {
	var noteFailure func(error)
	if entry.DownloadURL != "" {
		parent := ctx
		noteFailure = func(err error) {
			s.notePublishedRangeTransportFailure(parent, err, time.Now())
		}
		if s.preferFreshPublishedRange(time.Now()) {
			ctx = sdk.WithFreshSignedDownloadConnection(ctx)
		}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	body := &publishedRangeBody{ctx: ctx, cancel: cancel, timeout: s.publishedRangeStallTimeout, noteFailure: noteFailure}
	timer := time.AfterFunc(body.timeout, body.expire)
	var resp sdk.DownloadResponse
	var err error
	if entry.DownloadURL != "" {
		resp, err = s.client.DownloadURLRange(ctx, entry.DownloadURL, off, length, size)
	} else {
		resp, err = s.client.DownloadRange(ctx, entry.ID, off, length, size)
	}
	if !timer.Stop() {
		body.expire()
	}
	if err != nil {
		err = body.transferError(err)
		if noteFailure != nil {
			noteFailure(err)
		}
		cancel(nil)
		return nil, err
	}
	body.ReadCloser = resp.Body
	return body, nil
}

// Keep caller pacing outside the timeout. Each active body read has its own
// interval, and cancelling one request does not change the caller's context
// used by the original publication pin and its separately metered retry.
type publishedRangeBody struct {
	io.ReadCloser
	ctx         context.Context
	cancel      context.CancelCauseFunc
	timeout     time.Duration
	noteFailure func(error)
}

func (r *publishedRangeBody) expire() { r.cancel(context.DeadlineExceeded) }

func (r *publishedRangeBody) transferError(err error) error {
	if errors.Is(err, context.Canceled) && context.Cause(r.ctx) == context.DeadlineExceeded {
		return context.DeadlineExceeded
	}
	return err
}

func (r *publishedRangeBody) Read(p []byte) (int, error) {
	timer := time.AfterFunc(r.timeout, r.expire)
	n, err := r.ReadCloser.Read(p)
	if !timer.Stop() {
		r.expire()
	}
	err = r.transferError(err)
	if err != nil && r.noteFailure != nil {
		r.noteFailure(err)
	}
	return n, err
}

func (r *publishedRangeBody) Close() error {
	r.cancel(nil)
	return r.ReadCloser.Close()
}

type publishedReadCloser struct {
	io.ReadCloser
	once   sync.Once
	verify func() error
	err    error
}

func (r *publishedReadCloser) Close() error {
	r.once.Do(func() {
		bodyErr := r.ReadCloser.Close()
		verifyErr := r.verify()
		if verifyErr != nil {
			verifyErr = errors.Join(errPublishedIdentityRead, verifyErr)
		}
		r.err = errors.Join(bodyErr, verifyErr)
	})
	return r.err
}

func samePublishedEntry(original, fresh sdk.Entry) bool {
	return fresh.ID == original.ID &&
		(original.ChangedAt == "" || fresh.ChangedAt == original.ChangedAt) &&
		(original.CreatedAt == "" || fresh.CreatedAt == original.CreatedAt)
}

func (s *SberDiskAdapter) observePublicationRevision(ctx context.Context, p Publication) (publicationRevision, error) {
	entry, err := s.lookupPublishedForRead(ctx, p)
	if err != nil {
		return publicationRevision{}, err
	}
	return revisionOfEntry(entry), nil
}

func (s *SberDiskAdapter) lookupPublishedForRead(ctx context.Context, p Publication) (sdk.Entry, error) {
	started := time.Now()
	entry, err := s.publishedObject(ctx, p)
	if timing := publishedReadTiming(ctx); timing != nil {
		timing.Lookup += time.Since(started)
	}
	return entry, err
}

func revisionOfEntry(entry sdk.Entry) publicationRevision {
	return publicationRevision{entry.ID, entry.CreatedAt, entry.ChangedAt}
}

func (s *SberDiskAdapter) openPublishedEntry(ctx context.Context, p Publication, entry sdk.Entry, off int64) (io.ReadCloser, error) {
	body, err := s.download(ctx, entry, off)
	if err != nil {
		return nil, err
	}
	return s.pinPublishedEntry(ctx, p, entry, body), nil
}

func (s *SberDiskAdapter) pinPublishedEntry(ctx context.Context, p Publication, entry sdk.Entry, body io.ReadCloser) io.ReadCloser {
	return s.pinPublishedEntryWithRevision(ctx, p, entry, body, nil)
}

func (s *SberDiskAdapter) pinPublishedEntryWithRevision(ctx context.Context, p Publication, entry sdk.Entry, body io.ReadCloser, expected *publicationRevision) io.ReadCloser {
	return &publishedReadCloser{ReadCloser: body, verify: func() error {
		fresh, err := s.publishedObject(ctx, p)
		if err != nil {
			return err
		}
		if !samePublishedEntry(entry, fresh) || expected != nil && revisionOfEntry(fresh) != *expected {
			return ErrCorrupt
		}
		return nil
	}}
}

func (s *SberDiskAdapter) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	return s.readPublishedAt(ctx, p, out, off, nil, nil)
}

func (s *SberDiskAdapter) readPinnedPublishedAt(ctx context.Context, p Publication, out []byte, off int64, expected publicationRevision) (int, error) {
	return s.readPublishedAt(ctx, p, out, off, nil, &expected)
}

var errPublicationRangeRetryAdmission = errors.New("publication range retry admission failed")

type publishedReadError struct {
	phase string
	err   error
}

func (e *publishedReadError) Error() string { return e.err.Error() }
func (e *publishedReadError) Unwrap() error { return e.err }

func publishedReadFailure(phase string, err error) error {
	if err == nil {
		return nil
	}
	return &publishedReadError{phase: phase, err: err}
}

// PublishedReadFailure selects the controlling phase and cause for a
// read diagnostic while leaving the complete error chain available.
func PublishedReadFailure(err error) (phase string, cause error) {
	var failure *publishedReadError
	if errors.As(err, &failure) {
		return failure.phase, failure.err
	}
	return "", err
}

func (s *SberDiskAdapter) readPublishedAt(ctx context.Context, p Publication, out []byte, off int64, admitRetry func(int64) error, expected *publicationRevision) (int, error) {
	if off < 0 {
		return 0, ErrInvalid
	}
	entry, err := s.lookupPublishedForRead(ctx, p)
	if err != nil {
		return 0, publishedReadFailure("published_lookup", err)
	}
	if expected != nil && revisionOfEntry(entry) != *expected {
		return 0, publishedReadFailure("published_lookup", ErrCorrupt)
	}
	if off >= p.Size {
		return 0, io.EOF
	}
	if int64(len(out)) > p.Size-off {
		out = out[:p.Size-off]
	}
	if len(out) == 0 {
		return 0, nil
	}
	n, readErr, closeErr := s.readPublishedInterval(ctx, p, entry, out, off, expected)
	failure := directPublicationReadError(readErr)
	if admitRetry == nil || closeErr != nil || ctx.Err() != nil || !retryablePublicationRange(readErr) {
		return n, errors.Join(closeErr, failure)
	}

	// Replace the entire direct response so bytes from separate provider
	// responses never compose a kernel read, even without a revision value.
	if err = admitRetry(int64(len(out))); err != nil {
		return n, errors.Join(publishedReadFailure("published_retry_admission", err), errPublicationRangeRetryAdmission, failure)
	}
	fresh, err := s.lookupPublishedForRead(ctx, p)
	if err != nil {
		return n, errors.Join(publishedReadFailure("published_retry_lookup", err), failure)
	}
	if !samePublishedEntry(entry, fresh) || expected != nil && revisionOfEntry(fresh) != *expected {
		return n, errors.Join(publishedReadFailure("published_retry_lookup", ErrCorrupt), failure)
	}
	retryCtx := publicationRangeRetryContext(ctx, readErr)
	n, secondErr, closeErr := s.readPublishedInterval(retryCtx, p, fresh, out, off, expected)
	if secondErr != nil || closeErr != nil {
		return n, errors.Join(closeErr, directPublicationReadError(secondErr), failure)
	}
	return n, nil
}

func directPublicationReadError(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		phase, _ := PublishedReadFailure(err)
		return publishedReadFailure(phase, ErrCorrupt)
	}
	return err
}

func (s *SberDiskAdapter) readPublishedInterval(ctx context.Context, p Publication, entry sdk.Entry, out []byte, off int64, expected *publicationRevision) (int, error, error) {
	// A range read must not ask the provider to stream the entire remaining
	// published object (potentially gigabytes for a 512-byte FUSE read).
	// The SDK rejects 200/full-body downgrades and mismatched Content-Range;
	// retain the exact publication receipt/ID/revision pin on Close.
	timing := publishedReadTiming(ctx)
	started := time.Now()
	body, err := s.openBoundedPublishedRange(ctx, entry, p.Size, off, int64(len(out)))
	if timing != nil {
		timing.RangeOpen += time.Since(started)
	}
	if err != nil {
		return 0, publishedReadFailure("published_range_open", err), nil
	}
	reader := s.pinPublishedEntryWithRevision(ctx, p, entry, body, expected)
	started = time.Now()
	n, err := io.ReadFull(reader, out)
	if timing != nil {
		timing.RangeBody += time.Since(started)
	}
	started = time.Now()
	closeErr := reader.Close()
	if timing != nil {
		timing.RangeClose += time.Since(started)
	}
	return n, publishedReadFailure("published_range_body", err), publishedReadFailure("published_range_close", closeErr)
}

// Only observation/planner APIs may resolve an ordinary key without a
// Publication. They still require the explicit publication adapter; source
// writes, legacy final writes and deletes keep their old prefix gates.
func (s *SberDiskAdapter) acceptsObservedKey(key string) bool {
	return strings.HasPrefix(key, "chunkfs/") || strings.HasPrefix(key, "final/") ||
		s.publicationJournal != "" && validPublicationKey(key)
}

var _ PublicationStore = (*SberDiskAdapter)(nil)
