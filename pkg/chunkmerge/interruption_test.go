package chunkmerge

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
)

var errSimulatedDisconnect = errors.New("simulated remote upload disconnect")

type interruptedStore struct{ *localStore }

func (s *interruptedStore) Upload(ctx context.Context, id string, size int64, src io.Reader) (string, error) {
	// Simulate a remote provider closing a connection after 32KiB.
	f, e := os.OpenFile(s.file(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	_, e = io.CopyN(f, src, 32<<10)
	_ = f.Close()
	if e != nil {
		return "", e
	}
	return "", errSimulatedDisconnect
}
func TestInterruptedLargeMergePreservesAllSourcesAndRefusesSuccess(t *testing.T) {
	base := &localStore{dir: t.TempDir()}
	a := base.seed(t, "a", 1<<20, 'a')
	b := base.seed(t, "b", 1<<20, 'b')
	b.Offset = a.Size
	group, e := PlanFinal([]Part{a, b}, a.Size+b.Size)
	if e != nil {
		t.Fatal(e)
	}
	_, e = Merge(context.Background(), &interruptedStore{base}, group, "uncertain.tmp", 128<<10)
	if e == nil {
		t.Fatal("aborted upload was published as verified")
	}
	for _, part := range group.Parts {
		if _, e = os.Stat(base.file(part.ID)); e != nil {
			t.Fatalf("cloud source lost on failure: %v", e)
		}
	}
	// The ambiguous incomplete destination must not be silently replaced.
	if _, e = base.Upload(context.Background(), "uncertain.tmp", 0, io.LimitReader(nilReader{}, 0)); !os.IsExist(e) {
		t.Fatalf("ambiguous destination unexpectedly overwritable: %v", e)
	}
}

type nilReader struct{}

func (nilReader) Read(p []byte) (int, error) { return 0, io.EOF }
