package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestPublicationWrapperBudgetsAndStreamPermit(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	cloud := OfflineStore{Root: filepath.Join(root, "cloud")}
	b, err := NewTransferBudget(cloud, filepath.Join(root, "state"), "offline-publication", 16384, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	network, _ := NewNetworkBudget(1, 1<<20)
	ns, err := NewNetworkStore(b, network, 4096)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := NewReadCache(ns, 4096)
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte{87}, 4096)
	p := Publication{strings.Repeat("a", 32), "files/torrent/a.bin", 4096, digest(data)}
	if err = cache.PutPublishedOnce(ctx, p, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	r, err := cache.OpenPublished(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if st := network.Stats(); st.Active != 1 {
		t.Fatal("stream released permit early")
	}
	cancelled, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err = cache.OpenPublished(cancelled, p); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("open bypassed permit", err)
	}
	got, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("wrapped bytes", err)
	}
	if err = r.Close(); err != nil {
		t.Fatal(err)
	}
	// Pacing charges requested read windows (including EOF), so its admission
	// total is deliberately pessimistic rather than exact wire payload.
	if st := network.Stats(); st.Active != 0 || st.Peak != 1 || st.ApplicationBytes < 8192 {
		t.Fatal("network accounting", st)
	}
	out := make([]byte, 17)
	if n, err := cache.ReadPublishedAt(ctx, p, out, 1); err != nil || n != 17 || !bytes.Equal(out, data[1:18]) {
		t.Fatal("wrapped range", err)
	}
	if st := b.Stats(); st.ReservedBytes != 8209 || st.AttemptedOps != 3 {
		t.Fatal("reservation leak/reset", st)
	}
	// Provenance is always freshly inspected, never satisfied by chunk LRU.
	file, _ := cloud.target(publicationReceiptKey(p.Key))
	if err = os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err = cache.OpenPublished(ctx, p); !errors.Is(err, ErrPending) {
		t.Fatal("cache invented provenance", err)
	}
	if st := network.Stats(); st.Active != 0 {
		t.Fatal("failed open leaked permit")
	}
	if st := b.Stats(); st.ReservedBytes != 12305 || st.AttemptedOps != 4 {
		t.Fatal("failed read reservation refunded", st)
	}
	if _, err = cache.OpenPublished(ctx, p); !errors.Is(err, ErrBudget) {
		t.Fatal("publication bypassed cumulative limit", err)
	}
}

func TestPublicationAdapterExplicitEvidenceAndLegacyRefusal(t *testing.T) {
	c, err := sdk.New(noNetworkSource{})
	if err != nil {
		t.Fatal(err)
	}
	root := "/_go_sberdisk_rwtest_pubroute0001"
	legacy, err := NewSberDiskAdapter(c, nil, root, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if err = legacy.CheckPublicationRoute("files/a.bin"); !errors.Is(err, ErrInvalid) {
		t.Fatal("legacy adapter adopted ordinary route", err)
	}
	journal := t.TempDir()
	if err = os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	a, err := NewSberDiskPublicationAdapter(c, nil, root, journal, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.CheckPublicationRoute("files/torrent/a..bin"); err != nil {
		t.Fatal("valid ordinary name", err)
	}
	if _, err = a.target("files/torrent/a..bin"); err != nil {
		t.Fatal("ordinary observation route", err)
	}
	if _, err = legacy.target("files/a.bin"); !errors.Is(err, ErrInvalid) {
		t.Fatal("old adapter observation gate weakened", err)
	}
	p := Publication{strings.Repeat("a", 32), "files/a.bin", 4096, digest([]byte("trusted"))}
	if err = a.PutPublishedOnce(context.Background(), p, strings.NewReader("x")); !errors.Is(err, ErrInvalid) {
		t.Fatal("readonly adapter uploaded", err)
	}
	if err = a.PutStreamOnce(context.Background(), p.Key, 4096, strings.NewReader("x")); !errors.Is(err, ErrInvalid) {
		t.Fatal("legacy final method bypassed context", err)
	}
	p.Key = "files/../escape"
	if _, err = a.OpenPublished(context.Background(), p); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid read reached network", err)
	}
	if err = a.CheckPublicationRoute("files/" + strings.Repeat("a", 215)); !errors.Is(err, ErrInvalid) {
		t.Fatal("backend route bound exceeds limit", err)
	}
}
