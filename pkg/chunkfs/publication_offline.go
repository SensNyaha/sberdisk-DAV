package chunkfs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
)

func (s OfflineStore) CheckPublicationRoute(key string) error {
	if !validPublicationKey(key) {
		return ErrInvalid
	}
	_, err := s.target(key)
	return err
}

func publicationReceiptKey(key string) string { return ".publication-owned/" + digest([]byte(key)) }

// The explicit offline emulator retains a create-only local origin receipt.
// A failed/crashed receipt write does not make a matching object adoptable.
// Production SDK receipts instead bind the provider's positive object ID.
func (s OfflineStore) PutPublishedOnce(ctx context.Context, p Publication, r io.Reader) error {
	if !p.valid() || r == nil {
		return ErrInvalid
	}
	if err := s.CheckPublicationRoute(p.Key); err != nil {
		return err
	}
	h := sha256.New()
	if err := s.putFinalStream(ctx, p.Key, p.Size, io.TeeReader(r, h)); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != p.SHA256 {
		return ErrCorrupt
	}
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err = s.PutOnce(ctx, publicationReceiptKey(p.Key), body); err != nil {
		return errors.Join(ErrPending, err)
	}
	return nil
}

func (s OfflineStore) OpenPublished(ctx context.Context, p Publication) (io.ReadCloser, error) {
	if !p.valid() {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := s.target(publicationReceiptKey(p.Key))
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(file)
	if err != nil {
		return nil, errors.Join(ErrPending, err)
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 2048 {
		return nil, ErrPending
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		f.Close()
		return nil, ErrPending
	}
	body, err := io.ReadAll(io.LimitReader(f, 2049))
	f.Close()
	if err != nil || len(body) > 2048 {
		return nil, ErrPending
	}
	var receipt Publication
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	var extra any
	if d.Decode(&receipt) != nil || receipt != p || !errors.Is(d.Decode(&extra), io.EOF) {
		return nil, ErrPending
	}
	r, err := s.openFinalStream(p.Key)
	if err != nil {
		return nil, err
	}
	info, err := r.(*os.File).Stat()
	if err != nil || info.Size() != p.Size {
		r.Close()
		return nil, ErrCorrupt
	}
	return r, nil
}

func (s OfflineStore) ReadPublishedAt(ctx context.Context, p Publication, out []byte, off int64) (int, error) {
	if off < 0 {
		return 0, ErrInvalid
	}
	r, err := s.OpenPublished(ctx, p)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	return r.(*os.File).ReadAt(out, off)
}

var _ PublicationStore = OfflineStore{}
