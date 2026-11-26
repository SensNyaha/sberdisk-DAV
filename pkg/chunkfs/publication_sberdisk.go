package chunkfs

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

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
		if sdk.IsStatus(err, 404) {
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
	if sdk.IsStatus(err, 404) {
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
		openAt: func(off, length int64) (io.ReadCloser, error) {
			entry, err := freshEntry()
			if err != nil {
				return nil, err
			}
			var resp sdk.DownloadResponse
			if entry.DownloadURL != "" {
				resp, err = s.client.DownloadURLRange(ctx, entry.DownloadURL, off, length, p.Size)
			} else {
				resp, err = s.client.DownloadRange(ctx, entry.ID, off, length, p.Size)
			}
			if err != nil {
				return nil, err
			}
			return s.pinPublishedEntry(ctx, p, entry, resp.Body), nil
		},
		close:  func() error { _, err := freshEntry(); return err },
		settle: settle,
	}, nil
}

type publishedReadCloser struct {
	io.ReadCloser
	once   sync.Once
	verify func() error
	err    error
}

func (r *publishedReadCloser) Close() error {
	r.once.Do(func() { r.err = errors.Join(r.ReadCloser.Close(), r.verify()) })
	return r.err
}

func samePublishedEntry(original, fresh sdk.Entry) bool {
	return fresh.ID == original.ID &&
		(original.ChangedAt == "" || fresh.ChangedAt == original.ChangedAt) &&
		(original.CreatedAt == "" || fresh.CreatedAt == original.CreatedAt)
}

func (s *SberDiskAdapter) observePublicationRevision(ctx context.Context, p Publication) (publicationRevision, error) {
	entry, err := s.publishedObject(ctx, p)
	if err != nil {
		return publicationRevision{}, err
	}
	return publicationRevision{entry.ID, entry.CreatedAt, entry.ChangedAt}, nil
}

func (s *SberDiskAdapter) openPublishedEntry(ctx context.Context, p Publication, entry sdk.Entry, off int64) (io.ReadCloser, error) {
	body, err := s.download(ctx, entry, off)
	if err != nil {
		return nil, err
	}
	return s.pinPublishedEntry(ctx, p, entry, body), nil
}

func (s *SberDiskAdapter) pinPublishedEntry(ctx context.Context, p Publication, entry sdk.Entry, body io.ReadCloser) io.ReadCloser {
	return &publishedReadCloser{ReadCloser: body, verify: func() error {
		fresh, err := s.publishedObject(ctx, p)
		if err != nil {
			return err
		}
		if !samePublishedEntry(entry, fresh) {
			return ErrCorrupt
		}
		return nil
	}}
}

func (s *SberDiskAdapter) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	if off < 0 {
		return 0, ErrInvalid
	}
	entry, err := s.publishedObject(ctx, p)
	if err != nil {
		return 0, err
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
	// A range read must not ask the provider to stream the entire remaining
	// published object (potentially gigabytes for a 512-byte FUSE read).
	// The SDK rejects 200/full-body downgrades and mismatched Content-Range;
	// retain the exact publication receipt/ID/revision pin on Close.
	var resp sdk.DownloadResponse
	if entry.DownloadURL != "" {
		resp, err = s.client.DownloadURLRange(ctx, entry.DownloadURL, off, int64(len(out)), p.Size)
	} else {
		resp, err = s.client.DownloadRange(ctx, entry.ID, off, int64(len(out)), p.Size)
	}
	if err != nil {
		return 0, err
	}
	reader := s.pinPublishedEntry(ctx, p, entry, resp.Body)
	n, err := io.ReadFull(reader, out)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		err = ErrCorrupt
	}
	return n, errors.Join(err, reader.Close())
}

// Only observation/planner APIs may resolve an ordinary key without a
// Publication. They still require the explicit publication adapter; source
// writes, legacy final writes and deletes keep their old prefix gates.
func (s *SberDiskAdapter) acceptsObservedKey(key string) bool {
	return strings.HasPrefix(key, "chunkfs/") || strings.HasPrefix(key, "final/") ||
		s.publicationJournal != "" && validPublicationKey(key)
}

var _ PublicationStore = (*SberDiskAdapter)(nil)
