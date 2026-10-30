// Package mockrw is a deliberately OFFLINE read/write filesystem double.
// It proves rclone/FUSE mutation semantics but DOES NOT implement SberDisk
// HTTP mutations. The real "sberdisk" backend remains strictly read-only.
package mockrw

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/configmap"
	"github.com/rclone/rclone/fs/hash"
)

const gate = "SBERDISK_OFFLINE_RW_TEST"
const sandboxRoot = "/tmp/sberdisk-mock-rw"
const backendName = "sberdisk_mockrw"

var ErrOfflineOnly = errors.New("mock RW backend requires offline test flag and sandbox")
var ErrUnsafePath = errors.New("unsafe mock file path")

type Fs struct {
	name, root, base string
	features         *fs.Features
}
type Object struct {
	fs     *Fs
	remote string
	size   int64
	mod    time.Time
}

func init() {
	fs.Register(&fs.RegInfo{
		Name: backendName, Description: "OFFLINE test-only SberDisk RW FUSE fixture (never contacts cloud)",
		NewFs: NewFs,
		Options: []fs.Option{
			{Name: "root_dir", Help: "MUST be an absolute path under /tmp/sberdisk-mock-rw", Required: true},
		},
	})
}
func safe(remote string) bool {
	if strings.HasPrefix(remote, "/") || strings.ContainsRune(remote, 0) || strings.Contains(remote, "\\") {
		return false
	}
	for _, part := range strings.Split(remote, "/") {
		if part == "." || part == ".." || part == "" {
			return remote == "" && part == ""
		}
	}
	return true
}
func NewFs(ctx context.Context, name, root string, config configmap.Mapper) (fs.Fs, error) {
	if os.Getenv(gate) != "1" {
		return nil, ErrOfflineOnly
	}
	base, ok := config.Get("root_dir")
	if !ok || base == "" || !filepath.IsAbs(base) {
		return nil, ErrOfflineOnly
	}
	base = filepath.Clean(base)
	if base != sandboxRoot && !strings.HasPrefix(base, sandboxRoot+string(filepath.Separator)) {
		return nil, ErrOfflineOnly
	}
	if !safe(root) {
		return nil, ErrUnsafePath
	}
	// Scratch root must be provisioned by the test operator, never silently
	// resolve a symlink outside it.
	realBase, err := filepath.EvalSymlinks(base)
	if err != nil || (realBase != sandboxRoot && !strings.HasPrefix(realBase, sandboxRoot+string(filepath.Separator))) {
		return nil, ErrOfflineOnly
	}
	f := &Fs{name: name, root: root, base: realBase}
	f.features = (&fs.Features{}).Fill(ctx, f)
	if root != "" {
		full, err := f.local(root)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(full)
		if err == nil && !info.IsDir() {
			f.root = path.Dir(root)
			return f, fs.ErrorIsFile
		}
		if err != nil {
			return nil, err
		}
	}
	return f, nil
}
func (f *Fs) Name() string             { return f.name }
func (f *Fs) Root() string             { return f.root }
func (f *Fs) String() string           { return "OFFLINE mock SberDisk RW sandbox" }
func (f *Fs) Precision() time.Duration { return time.Nanosecond }
func (f *Fs) Hashes() hash.Set         { return hash.Set(hash.None) }
func (f *Fs) Features() *fs.Features   { return f.features }

// Every path is validated AGAINST symlink traversal (not only lexical "..").
// The root is owned by the isolated mock container and is never cloud-backed.
func (f *Fs) local(remote string) (string, error) {
	if !safe(remote) {
		return "", ErrUnsafePath
	}
	joined := filepath.Join(f.base, filepath.FromSlash(path.Join(f.root, remote)))
	relative, err := filepath.Rel(f.base, joined)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", ErrUnsafePath
	}
	current := f.base
	for _, part := range strings.Split(filepath.ToSlash(relative), "/") {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, e := os.Lstat(current)
		if e == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", ErrUnsafePath
		}
		if e != nil && !os.IsNotExist(e) {
			return "", e
		}
	}
	return joined, nil
}
func (f *Fs) List(ctx context.Context, dir string) (fs.DirEntries, error) {
	full, err := f.local(dir)
	if err != nil {
		return nil, fs.ErrorDirNotFound
	}
	entries, err := os.ReadDir(full)
	if os.IsNotExist(err) {
		return nil, fs.ErrorDirNotFound
	}
	if err != nil {
		return nil, err
	}
	answer := make(fs.DirEntries, 0, len(entries))
	for _, e := range entries {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if e.Type()&os.ModeSymlink != 0 || !safe(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		name := path.Join(dir, e.Name())
		if info.IsDir() {
			answer = append(answer, fs.NewDir(name, info.ModTime()))
		} else if info.Mode().IsRegular() {
			answer = append(answer, &Object{fs: f, remote: name, size: info.Size(), mod: info.ModTime()})
		}
	}
	return answer, nil
}
func (f *Fs) NewObject(ctx context.Context, remote string) (fs.Object, error) {
	full, err := f.local(remote)
	if err != nil {
		return nil, fs.ErrorObjectNotFound
	}
	info, err := os.Stat(full)
	if os.IsNotExist(err) {
		return nil, fs.ErrorObjectNotFound
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrorIsDir
	}
	return &Object{fs: f, remote: remote, size: info.Size(), mod: info.ModTime()}, nil
}
func (f *Fs) Mkdir(ctx context.Context, dir string) error {
	full, err := f.local(dir)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.MkdirAll(full, 0700)
}
func (f *Fs) Rmdir(ctx context.Context, dir string) error {
	if dir == "" {
		return ErrUnsafePath
	}
	full, err := f.local(dir)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Remove(full) // refuses nonempty directory
}
func (f *Fs) Put(ctx context.Context, in io.Reader, src fs.ObjectInfo, opts ...fs.OpenOption) (fs.Object, error) {
	if src == nil || in == nil {
		return nil, errors.New("missing input")
	}
	remote := src.Remote()
	if err := f.write(ctx, remote, in); err != nil {
		return nil, err
	}
	return f.NewObject(ctx, remote)
}
func (f *Fs) write(ctx context.Context, remote string, in io.Reader) error {
	if remote == "" {
		return ErrUnsafePath
	}
	target, err := f.local(remote)
	if err != nil {
		return err
	}
	parent := filepath.Dir(target)
	stat, err := os.Stat(parent)
	if err != nil {
		return err
	}
	if !stat.IsDir() {
		return fs.ErrorDirNotFound
	}
	temp, err := os.CreateTemp(parent, ".sberdisk-mock-tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	buffer := make([]byte, 256*1024)
	for {
		if err := ctx.Err(); err != nil {
			temp.Close()
			return err
		}
		n, rerr := in.Read(buffer)
		if n > 0 {
			if _, err := temp.Write(buffer[:n]); err != nil {
				temp.Close()
				return err
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			temp.Close()
			return rerr
		}
		if n == 0 {
			temp.Close()
			return io.ErrNoProgress
		}
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Retest after writing to catch a symlink created during transfer.
	if _, err := f.local(remote); err != nil {
		return err
	}
	return os.Rename(tempName, target)
}
func (o *Object) Fs() fs.Info                                     { return o.fs }
func (o *Object) String() string                                  { return o.remote }
func (o *Object) Remote() string                                  { return o.remote }
func (o *Object) Size() int64                                     { return o.size }
func (o *Object) Storable() bool                                  { return true }
func (o *Object) ModTime(ctx context.Context) time.Time           { return o.mod }
func (o *Object) Hash(context.Context, hash.Type) (string, error) { return "", hash.ErrUnsupported }
func (o *Object) MimeType(context.Context) string                 { return mime.TypeByExtension(path.Ext(o.remote)) }
func (o *Object) SetModTime(ctx context.Context, t time.Time) error {
	full, err := o.fs.local(o.remote)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Chtimes(full, t, t); err != nil {
		return err
	}
	o.mod = t
	return nil
}
func (o *Object) Update(ctx context.Context, in io.Reader, src fs.ObjectInfo, opts ...fs.OpenOption) error {
	if err := o.fs.write(ctx, o.remote, in); err != nil {
		return err
	}
	full, err := o.fs.local(o.remote)
	if err != nil {
		return err
	}
	info, err := os.Stat(full)
	if err != nil {
		return err
	}
	o.size = info.Size()
	o.mod = info.ModTime()
	return nil
}
func (o *Object) Remove(ctx context.Context) error {
	full, err := o.fs.local(o.remote)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Remove(full)
}
func (o *Object) Open(ctx context.Context, opts ...fs.OpenOption) (io.ReadCloser, error) {
	full, err := o.fs.local(o.remote)
	if err != nil {
		return nil, err
	}
	fd, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	var offset int64
	length := int64(-1)
	for _, option := range opts {
		switch v := option.(type) {
		case *fs.SeekOption:
			offset = v.Offset
		case *fs.RangeOption:
			offset = v.Start
			if v.End >= v.Start && v.End >= 0 {
				length = v.End - v.Start + 1
			}
		}
	}
	if offset < 0 {
		fd.Close()
		return nil, errors.New("negative seek")
	}
	if _, err = fd.Seek(offset, io.SeekStart); err != nil {
		fd.Close()
		return nil, err
	}
	if length >= 0 {
		return &limitedReadCloser{Reader: io.LimitReader(fd, length), Closer: fd}, nil
	}
	return fd, nil
}

type limitedReadCloser struct {
	io.Reader
	io.Closer
}

func (f *Fs) Move(ctx context.Context, src fs.Object, remote string) (fs.Object, error) {
	orig, ok := src.(*Object)
	if !ok || orig.fs.base != f.base || orig.fs.root != f.root {
		return nil, fs.ErrorCantMove
	}
	from, err := f.local(orig.remote)
	if err != nil {
		return nil, err
	}
	to, err := f.local(remote)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.Rename(from, to); err != nil {
		return nil, fmt.Errorf("mock move: %w", err)
	}
	return f.NewObject(ctx, remote)
}

var _ fs.Fs = (*Fs)(nil)
var _ fs.Object = (*Object)(nil)
var _ fs.Mover = (*Fs)(nil)
