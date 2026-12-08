package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// SberDiskStore uses the already tested SDK sandbox writer. Every output is a
// real ordinary file in the cloud. The backend streams each source and upload,
// and performs a separate full-object SHA-256 readback before verification.
// No remote file is renamed/deleted by this adapter.
type SberDiskStore struct {
	Client      *sdk.Client
	Writer      *sdk.SandboxWriter
	SandboxRoot string
}

func NewSberDiskStore(c *sdk.Client, w *sdk.SandboxWriter, root string) (*SberDiskStore, error) {
	if c == nil || w == nil || path.Clean(root) != root || path.Dir(root) != "/" ||
		!strings.HasPrefix(path.Base(root), "_go_sberdisk_rwtest_") {
		return nil, errors.New("chunk merger requires an explicit sandbox root and validated SDK writer")
	}
	return &SberDiskStore{Client: c, Writer: w, SandboxRoot: root}, nil
}

// NewSberDiskReadOnlyStore deliberately has no mutation-capable writer.
// It is intended only for independent cloud readback and reconciliation.
func NewSberDiskReadOnlyStore(c *sdk.Client, root string) (*SberDiskStore, error) {
	if c == nil || path.Clean(root) != root || path.Dir(root) != "/" ||
		!strings.HasPrefix(path.Base(root), "_go_sberdisk_rwtest_") {
		return nil, errors.New("read-only chunk merger requires a validated sandbox root")
	}
	return &SberDiskStore{Client: c, SandboxRoot: root}, nil
}
func (s *SberDiskStore) allowed(p string) bool {
	return p != "" && path.Clean(p) == p && strings.HasPrefix(p, s.SandboxRoot+"/")
}
func (s *SberDiskStore) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	if !s.allowed(id) {
		return nil, errors.New("cloud source outside designated sandbox")
	}
	entry, e := s.Client.Find(ctx, id)
	if e != nil {
		return nil, e
	}
	if entry.IsFolder || entry.ID <= 0 {
		return nil, errors.New("not a regular cloud source file")
	}
	var response sdk.DownloadResponse
	if entry.DownloadURL != "" {
		response, e = s.Client.DownloadURL(ctx, entry.DownloadURL, 0)
	} else {
		response, e = s.Client.Download(ctx, entry.ID, 0)
	}
	if e != nil {
		return nil, e
	}
	return response.Body, nil
}
func (s *SberDiskStore) Upload(ctx context.Context, name string, size int64, r io.Reader) (string, error) {
	if s.Writer == nil || !s.allowed(name) || size < 0 || r == nil {
		return "", errors.New("invalid cloud compaction target")
	}
	object, e := s.Writer.Upload(ctx, name, "application/octet-stream", size, r)
	if e != nil {
		return "", e
	}
	if object.IsFolder || object.Bytes != size {
		return "", ErrUnverified
	}
	return name, nil
}
func (s *SberDiskStore) Verify(ctx context.Context, id string, size int64, digest string) error {
	if !s.allowed(id) || size < 0 || size == math.MaxInt64 || len(digest) != 64 {
		return ErrUnverified
	}
	entry, e := s.Client.Find(ctx, id)
	if e != nil {
		return e
	}
	if entry.IsFolder || entry.Bytes != size {
		return ErrUnverified
	}
	reader, e := s.Open(ctx, id)
	if e != nil {
		return e
	}
	defer reader.Close()
	h := sha256.New()
	n, e := io.CopyBuffer(h, io.LimitReader(reader, size+1), make([]byte, 128*1024))
	if e != nil {
		return e
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != digest {
		return fmt.Errorf("%w: independent cloud readback SHA256", ErrUnverified)
	}
	return nil
}

var _ Store = (*SberDiskStore)(nil)
