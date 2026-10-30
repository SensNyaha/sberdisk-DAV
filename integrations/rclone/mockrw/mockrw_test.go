package mockrw

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/configmap"
)

func newTestFS(t *testing.T) *Fs {
	t.Helper()
	t.Setenv(gate, "1")
	if err := os.MkdirAll(sandboxRoot, 0700); err != nil {
		t.Fatal(err)
	}
	base, err := os.MkdirTemp(sandboxRoot, "go-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	r, err := NewFs(context.Background(), "mock", "", configmap.Simple{"root_dir": base})
	if err != nil {
		t.Fatal(err)
	}
	return r.(*Fs)
}
func TestOfflineGateAndSandbox(t *testing.T) {
	t.Setenv(gate, "")
	if _, err := NewFs(context.Background(), "mock", "", configmap.Simple{"root_dir": sandboxRoot}); !errors.Is(err, ErrOfflineOnly) {
		t.Fatalf("gate: %v", err)
	}
	t.Setenv(gate, "1")
	for _, p := range []string{"/etc", "/tmp", "/tmp/sberdisk-mock-rw-other", "relative"} {
		if _, err := NewFs(context.Background(), "mock", "", configmap.Simple{"root_dir": p}); !errors.Is(err, ErrOfflineOnly) {
			t.Fatalf("accepted unsafe base %q: %v", p, err)
		}
	}
}
func TestFullLocalRWLifecycle(t *testing.T) {
	f := newTestFS(t)
	ctx := context.Background()
	if err := f.Mkdir(ctx, "a/b"); err != nil {
		t.Fatal(err)
	}
	source := &Object{fs: f, remote: "a/b/first.txt", size: int64(len("hello")), mod: time.Now()}
	created, err := f.Put(ctx, strings.NewReader("hello"), source)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := f.List(ctx, "a/b")
	if err != nil || len(entries) != 1 {
		t.Fatalf("list: %v entries=%d", err, len(entries))
	}
	reader, err := created.Open(ctx, &fs.RangeOption{Start: 1, End: 3})
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || string(b) != "ell" {
		t.Fatalf("range=%q err=%v", b, err)
	}
	if err := created.Update(ctx, strings.NewReader("replacement"), &Object{fs: f, remote: "a/b/first.txt", size: 11, mod: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if created.Size() != 11 {
		t.Fatalf("size: %d", created.Size())
	}
	moved, err := f.Move(ctx, created, "a/b/renamed.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.NewObject(ctx, "a/b/first.txt"); !errors.Is(err, fs.ErrorObjectNotFound) {
		t.Fatalf("stale rename source: %v", err)
	}
	reader, err = moved.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b, err = io.ReadAll(reader)
	reader.Close()
	if err != nil || string(b) != "replacement" {
		t.Fatalf("after rename: %q / %v", b, err)
	}
	if err := f.Rmdir(ctx, "a/b"); err == nil {
		t.Fatal("removed nonempty directory")
	}
	if err := moved.Remove(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.Rmdir(ctx, "a/b"); err != nil {
		t.Fatal(err)
	}
	if err := f.Rmdir(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := f.Rmdir(ctx, ""); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("allowed root removal: %v", err)
	}
}
func TestPathEscapesAndSymlinksDenied(t *testing.T) {
	f := newTestFS(t)
	for _, bad := range []string{"../oops", "x/../oops", "/abs", "x//y", "x/./y", "x\\y"} {
		if _, err := f.local(bad); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("accepted %q: %v", bad, err)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(f.base, "escape")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.local("escape/file"); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("followed symlink: %v", err)
	}
	if err := f.Mkdir(context.Background(), "escape/subdir"); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("wrote through symlink: %v", err)
	}
}

type failReader struct{}

func (failReader) Read(b []byte) (int, error) {
	copy(b, "partial")
	return 7, errors.New("simulated upload interruption")
}
func TestInterruptedWriteDoesNotReplaceFile(t *testing.T) {
	f := newTestFS(t)
	ctx := context.Background()
	src := &Object{fs: f, remote: "file.txt", size: 3, mod: time.Now()}
	if _, err := f.Put(ctx, strings.NewReader("old"), src); err != nil {
		t.Fatal(err)
	}
	if err := f.write(ctx, "file.txt", failReader{}); err == nil {
		t.Fatal("partial upload falsely succeeded")
	}
	file, err := os.ReadFile(filepath.Join(f.base, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(file) != "old" {
		t.Fatalf("partial upload corrupted old file: %q", file)
	}
	all, err := os.ReadDir(f.base)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Fatalf("temp file leaked, count %d", len(all))
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := f.write(cancelled, "file.txt", strings.NewReader("new")); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	file, err = os.ReadFile(filepath.Join(f.base, "file.txt"))
	if err != nil || string(file) != "old" {
		t.Fatalf("cancel corrupted file: %q %v", file, err)
	}
}
