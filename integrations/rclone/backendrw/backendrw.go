// Package backendrw provides a separate EXPERIMENTAL SberDisk backend.
// All mutations are limited by sdk.SandboxWriter to a dedicated root folder.
// Production "sberdisk" continues to be a separate read-only plugin.
package backendrw

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"example.com/go-sberdisk-rclone/backend"
	sdk "example.com/go-sberdisk/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
	rcloneconfig "github.com/rclone/rclone/fs/config"
	"github.com/rclone/rclone/fs/config/configmap"
	"github.com/rclone/rclone/fs/hash"
)

type Fs struct {
	name        string
	sandboxRoot string
	base        fs.Fs
	root        string
	writer      *sdk.SandboxWriter
	features    *fs.Features
}
type Object struct {
	fs       *Fs
	delegate fs.Object
}

func init() {
	fs.Register(&fs.RegInfo{
		Name:        "sberdisk_rw_test",
		Description: "EXPERIMENTAL SberDisk RW limited to a dedicated sandbox; writes disabled in production backend",
		NewFs:       NewFs,
		Options: []fs.Option{
			{Name: "token_file", Help: "Private JWT file in container tmpfs", Required: true},
			{Name: "sandbox_root", Help: "Required pre-existing /_go_sberdisk_rwtest_<unique> cloud directory", Required: true},
			{Name: "journal_dir", Help: "Required persistent private (0700) host-mounted directory for crash-safe pending uploads", Required: true},
			{Name: "vfs_cache_dir", Help: "Required private persistent rclone VFS cache directory; MUST match --cache-dir at mount time", Required: true},
			{Name: "insecure_skip_verify", Help: "INSECURE TLS server identity bypass; default false", Advanced: true, Default: false},
		},
	})
}
func NewFs(ctx context.Context, name, root string, config configmap.Mapper) (fs.Fs, error) {
	if !safeRemote(root) {
		return nil, errors.New("unsafe test RW remote root")
	}
	scope, ok := config.Get("sandbox_root")
	if !ok {
		return nil, errors.New("sandbox_root is required")
	}
	token, ok := config.Get("token_file")
	if !ok || token == "" {
		return nil, errors.New("token_file is required")
	}
	// Validate both storage locations BEFORE any cloud client or credential
	// source can be initialized. Journal must never overlap the VFS cache.
	journal, ok := config.Get("journal_dir")
	if !ok || journal == "" {
		return nil, errors.New("journal_dir is required for experimental RW")
	}
	cache, ok := config.Get("vfs_cache_dir")
	if !ok || cache == "" {
		return nil, errors.New("vfs_cache_dir is required for experimental RW; must equal rclone --cache-dir")
	}
	if _, err := InspectRWStorage(scope, journal, cache); err != nil {
		return nil, fmt.Errorf("experimental RW storage preflight: %w", err)
	}
	// Validate the ACTUAL configured rclone --cache-dir rather than trusting
	// an unused INI path. A mismatch can silently put VFS dirty bytes in
	// ephemeral overlayfs even while the journal is durable.
	if err := requireMatchingCacheDir(cache, rcloneconfig.GetCacheDir()); err != nil {
		return nil, err
	}
	insecure := false
	if raw, ok := config.Get("insecure_skip_verify"); ok && raw != "" {
		value, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return nil, err
		}
		insecure = value
	}
	c, err := sdk.NewWithOptions(backend.TokenFile{Path: token},
		sdk.ClientOptions{InsecureSkipVerify: insecure})
	if err != nil {
		return nil, err
	}
	writer, err := sdk.NewSandboxWriterWithJournal(c, scope, journal)
	if err != nil {
		return nil, err
	}
	// Reuse readonly listing and range downloads for every subdirectory
	// or file-specific rclone remote. All writes still remain confined
	// to the dedicated absolute sandbox prefix.
	baseRoot := path.Join(strings.TrimPrefix(scope, "/"), root)
	base, err := backend.NewFs(ctx, name, baseRoot, config)
	if err != nil && !errors.Is(err, fs.ErrorIsFile) {
		return nil, err
	}
	// backend.NewFs can adjust its root to the parent of a file and
	// return fs.ErrorIsFile; forward that signal unchanged to rclone.
	f := &Fs{name: name, sandboxRoot: scope, base: base, root: "/" + strings.TrimPrefix(base.Root(), "/"), writer: writer}
	f.features = (&fs.Features{ReadMimeType: true, CanHaveEmptyDirectories: true}).Fill(ctx, f)
	if errors.Is(err, fs.ErrorIsFile) {
		return f, fs.ErrorIsFile
	}
	return f, nil
}

// requireMatchingCacheDir ensures the inspected persistent directory is
// the directory rclone will actually use for its VFS writeback cache.
// Cache configuration alone is insufficient without --cache-dir.
func requireMatchingCacheDir(declared, actual string) error {
	if declared == "" || actual == "" || !filepath.IsAbs(declared) || !filepath.IsAbs(actual) ||
		filepath.Clean(declared) != filepath.Clean(actual) {
		return errors.New("experimental RW VFS cache directory mismatch: vfs_cache_dir must equal rclone --cache-dir")
	}
	return nil
}
func (f *Fs) Name() string             { return f.name }
func (f *Fs) Root() string             { return f.root }
func (f *Fs) String() string           { return "SberDisk sandbox RW test only" }
func (f *Fs) Precision() time.Duration { return fs.ModTimeNotSupported }
func (f *Fs) Hashes() hash.Set         { return hash.Set(hash.None) }
func (f *Fs) Features() *fs.Features   { return f.features }
func safeRemote(p string) bool {
	if strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00\r\n") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}
func (f *Fs) target(remote string) (string, error) {
	if !safeRemote(remote) {
		return "", errors.New("unsafe remote path")
	}
	if remote == "" {
		return f.root, nil
	}
	return path.Join(f.root, remote), nil
}
func (f *Fs) List(ctx context.Context, dir string) (fs.DirEntries, error) {
	if !safeRemote(dir) {
		return nil, fs.ErrorDirNotFound
	}
	entries, err := f.base.List(ctx, dir)
	if err != nil {
		return nil, err
	}
	out := make(fs.DirEntries, 0, len(entries))
	for _, entry := range entries {
		if obj, ok := entry.(fs.Object); ok {
			out = append(out, &Object{fs: f, delegate: obj})
		} else {
			out = append(out, entry)
		}
	}
	return out, nil
}
func (f *Fs) NewObject(ctx context.Context, remote string) (fs.Object, error) {
	if !safeRemote(remote) {
		return nil, fs.ErrorObjectNotFound
	}
	obj, err := f.base.NewObject(ctx, remote)
	if err != nil {
		return nil, err
	}
	return &Object{fs: f, delegate: obj}, nil
}

// rclone mkdir remote:subdir and rmdir remote:subdir both call the
// respective backend method with dir="" and a subdirectory Fs.Root().
// Never treat an empty dir argument as the account's sandbox root.
func (f *Fs) Mkdir(ctx context.Context, dir string) error {
	full, err := f.target(dir)
	if err != nil {
		return err
	}
	return f.writer.EnsureDirectory(ctx, full)
}
func (f *Fs) Rmdir(ctx context.Context, dir string) error {
	full, err := f.target(dir)
	if err != nil {
		return err
	}
	if full == f.sandboxRoot {
		return errors.New("cannot delete sandbox root")
	}
	return f.writer.Remove(ctx, full)
}
func (f *Fs) Put(ctx context.Context, in io.Reader, src fs.ObjectInfo, options ...fs.OpenOption) (fs.Object, error) {
	if src == nil || in == nil {
		return nil, errors.New("missing file input")
	}
	full, err := f.target(src.Remote())
	if err != nil {
		return nil, err
	}
	if src.Size() < 0 {
		return nil, errors.New("unknown upload size")
	}
	mimeType := "application/octet-stream"
	if m, ok := src.(fs.MimeTyper); ok {
		if typ := m.MimeType(ctx); typ != "" {
			mimeType = typ
		}
	}
	_, err = f.writer.Upload(ctx, full, mimeType, src.Size(), in)
	if err != nil {
		return nil, err
	}
	obj, err := f.NewObject(ctx, src.Remote())
	if err != nil {
		return nil, fmt.Errorf("uploaded but cannot resolve metadata: %w", err)
	}
	return obj, nil
}

// Copy delegates same-remote, same-name object copying to the observed
// SberDisk server operation. Cross-remote copying stays with rclone.
func (f *Fs) Copy(ctx context.Context, src fs.Object, remote string) (fs.Object, error) {
	other, ok := src.(*Object)
	if !ok || other.fs.name != f.name || other.fs.sandboxRoot != f.sandboxRoot || !safeRemote(remote) {
		return nil, fs.ErrorCantCopy
	}
	if path.Base(src.Remote()) != path.Base(remote) {
		return nil, fs.ErrorCantCopy
	}
	source, err := other.fs.target(src.Remote())
	if err != nil {
		return nil, err
	}
	relativeDir := path.Dir(remote)
	if relativeDir == "." {
		relativeDir = ""
	}
	destDir, err := f.target(relativeDir)
	if err != nil {
		return nil, err
	}
	if _, err := f.writer.TransferFile(ctx, sdk.MutationCopy, source, destDir); err != nil {
		return nil, err
	}
	return f.NewObject(ctx, remote)
}

// Move delegates same-directory rename and cross-directory moves.
// Unsupported combined move+rename must not be misrepresented as atomic.
func (f *Fs) Move(ctx context.Context, src fs.Object, remote string) (fs.Object, error) {
	other, ok := src.(*Object)
	if !ok || other.fs.name != f.name || other.fs.sandboxRoot != f.sandboxRoot || !safeRemote(remote) {
		return nil, fs.ErrorCantMove
	}
	source, err := other.fs.target(src.Remote())
	if err != nil {
		return nil, err
	}
	destination, err := f.target(remote)
	if err != nil {
		return nil, err
	}
	if path.Dir(source) == path.Dir(destination) {
		if _, err := f.writer.RenameFile(ctx, source, path.Base(destination)); err != nil {
			return nil, err
		}
	} else if path.Base(source) == path.Base(destination) {
		if _, err := f.writer.TransferFile(ctx, sdk.MutationMove, source, path.Dir(destination)); err != nil {
			return nil, err
		}
	} else {
		return nil, fs.ErrorCantMove
	}
	return f.NewObject(ctx, remote)
}

func (o *Object) Fs() fs.Info                           { return o.fs }
func (o *Object) String() string                        { return o.delegate.String() }
func (o *Object) Remote() string                        { return o.delegate.Remote() }
func (o *Object) ModTime(ctx context.Context) time.Time { return o.delegate.ModTime(ctx) }
func (o *Object) Size() int64                           { return o.delegate.Size() }
func (o *Object) Hash(ctx context.Context, ty hash.Type) (string, error) {
	return o.delegate.Hash(ctx, ty)
}
func (o *Object) Storable() bool { return o.delegate.Storable() }
func (o *Object) Open(ctx context.Context, opts ...fs.OpenOption) (io.ReadCloser, error) {
	return o.delegate.Open(ctx, opts...)
}
func (o *Object) MimeType(ctx context.Context) string {
	if m, ok := o.delegate.(fs.MimeTyper); ok {
		return m.MimeType(ctx)
	}
	return "application/octet-stream"
}
func (o *Object) SetModTime(ctx context.Context, t time.Time) error {
	return sdk.ErrWriteContractUnverified
}
func (o *Object) Update(ctx context.Context, in io.Reader, src fs.ObjectInfo, options ...fs.OpenOption) error {
	return errors.New("sandbox overwrite not verified; update disabled")
}
func (o *Object) Remove(ctx context.Context) error {
	full, err := o.fs.target(o.Remote())
	if err != nil {
		return err
	}
	return o.fs.writer.Remove(ctx, full)
}

var _ fs.Fs = (*Fs)(nil)
var _ fs.Copier = (*Fs)(nil)
var _ fs.Mover = (*Fs)(nil)
var _ fs.Object = (*Object)(nil)
var _ fs.MimeTyper = (*Object)(nil)
