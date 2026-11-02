package chunkmerge

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type readOnlySpy struct {
	store    *localStore
	opens    int
	verifies int
	onVerify func()
}

func (r *readOnlySpy) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	r.opens++
	return r.store.Open(ctx, id)
}
func (r *readOnlySpy) Verify(ctx context.Context, id string, size int64, digest string) error {
	r.verifies++
	if r.onVerify != nil {
		r.onVerify()
	}
	return r.store.Verify(ctx, id, size, digest)
}
func makePendingReconcile(t *testing.T, mode string) (string, Manifest, Group, *localStore, Part) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s := &localStore{dir: dir}
	a := s.seed(t, "source-a.bin", 64<<10, 'a')
	b := s.seed(t, "source-b.bin", 64<<10, 'b')
	b.Offset = a.Size
	m := Manifest{Version: 1, Name: "media.mkv", Size: a.Size + b.Size, Parts: []Part{a, b}}
	name := filepath.Join(dir, "manifest.json")
	if err := SaveAtomic(name, m); err != nil {
		t.Fatal(err)
	}
	g, err := PlanFinal(m.Parts, m.Size)
	if err != nil {
		t.Fatal(err)
	}
	dest := "merged.bin"
	if mode == "final" {
		dest = "media.mkv"
	}
	if _, err = BeginIntent(name, m, mode, dest, g); err != nil {
		t.Fatal(err)
	}
	// Emulates a cloud success followed by a hard crash before SaveAtomic.
	result, err := Merge(context.Background(), s, g, dest, 128<<10)
	if err != nil {
		t.Fatal(err)
	}
	return name, m, g, s, result
}
func TestReconcilePendingReadOnlySuccessful(t *testing.T) {
	for _, mode := range []string{"compact", "final"} {
		t.Run(mode, func(t *testing.T) {
			name, original, _, s, alreadyUploaded := makePendingReconcile(t, mode)
			observer := &readOnlySpy{store: s}
			got, err := ReconcilePending(context.Background(), name, observer, 128<<10)
			if err != nil {
				t.Fatal(err)
			}
			if got != alreadyUploaded || observer.opens != 2 || observer.verifies != 1 {
				t.Fatalf("incorrect read-only reconciliation: %+v, expected %+v, opens=%d verifies=%d", got, alreadyUploaded, observer.opens, observer.verifies)
			}
			committed, err := Load(name)
			if err != nil || len(committed.Parts) != 1 || committed.Parts[0] != got {
				t.Fatalf("wrong manifest commit: %+v %v", committed, err)
			}
			if _, err = os.Stat(name + ".pending"); !os.IsNotExist(err) {
				t.Fatalf("pending intent not removed: %v", err)
			}
			for _, src := range original.Parts {
				if _, err = os.Stat(s.file(src.ID)); err != nil {
					t.Fatalf("source removed: %v", err)
				}
			}
		})
	}
}
func TestReconcilePendingMissingOrCorruptTargetRetainsIntent(t *testing.T) {
	for _, failure := range []string{"missing", "corrupt"} {
		t.Run(failure, func(t *testing.T) {
			name, original, _, s, result := makePendingReconcile(t, "compact")
			if failure == "missing" {
				if err := os.Remove(s.file(result.ID)); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(s.file(result.ID), []byte("bad target"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := ReconcilePending(context.Background(), name, &readOnlySpy{store: s}, 128<<10)
			if !errors.Is(err, ErrUnverified) {
				t.Fatalf("uncertain output accepted: %v", err)
			}
			assertPendingAndManifestUnchanged(t, name, original)
		})
	}
}
func TestReconcilePendingCorruptSourceRetainsIntent(t *testing.T) {
	name, original, _, s, _ := makePendingReconcile(t, "compact")
	if err := os.WriteFile(s.file(original.Parts[0].ID), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := ReconcilePending(context.Background(), name, &readOnlySpy{store: s}, 128<<10)
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt input accepted: %v", err)
	}
	assertPendingAndManifestUnchanged(t, name, original)
}
func TestReconcilePendingDetectsConcurrentManifestChange(t *testing.T) {
	name, original, _, s, _ := makePendingReconcile(t, "final")
	modified := original
	modified.Name = "another-name.mkv"
	spy := &readOnlySpy{store: s, onVerify: func() {
		if err := SaveAtomic(name, modified); err != nil {
			t.Fatal(err)
		}
	}}
	_, err := ReconcilePending(context.Background(), name, spy, 128<<10)
	if !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("concurrent change not detected: %v", err)
	}
	assertPendingAndManifestUnchanged(t, name, modified)
}
func TestReconcilePendingCancelledBeforeRemoteReads(t *testing.T) {
	name, original, _, s, _ := makePendingReconcile(t, "compact")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	spy := &readOnlySpy{store: s}
	_, err := ReconcilePending(ctx, name, spy, 128<<10)
	if !errors.Is(err, context.Canceled) || spy.opens != 0 || spy.verifies != 0 {
		t.Fatalf("unexpected cancelled behavior: %v (%d/%d)", err, spy.opens, spy.verifies)
	}
	assertPendingAndManifestUnchanged(t, name, original)
}
func TestReconcilePendingRefusesChangedPreexistingManifest(t *testing.T) {
	name, original, _, s, _ := makePendingReconcile(t, "compact")
	original.Name = "somebody-modified-it.mkv"
	if err := SaveAtomic(name, original); err != nil {
		t.Fatal(err)
	}
	spy := &readOnlySpy{store: s}
	_, err := ReconcilePending(context.Background(), name, spy, 128<<10)
	if !errors.Is(err, ErrPendingOperation) || spy.opens != 0 {
		t.Fatalf("stale snapshot accepted: %v; reads=%d", err, spy.opens)
	}
	assertPendingAndManifestUnchanged(t, name, original)
}
func assertPendingAndManifestUnchanged(t *testing.T, name string, want Manifest) {
	t.Helper()
	if _, err := InspectIntent(name); err != nil {
		t.Fatalf("lost uncertain intent: %v", err)
	}
	got, err := Load(name)
	if err != nil {
		t.Fatal(err)
	}
	gd, err := ManifestDigest(got)
	if err != nil {
		t.Fatal(err)
	}
	wd, err := ManifestDigest(want)
	if err != nil {
		t.Fatal(err)
	}
	if gd != wd {
		t.Fatal("manifest changed despite failed reconciliation")
	}
}
