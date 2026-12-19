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
	"sync"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/backend"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
	rcloneconfig "github.com/rclone/rclone/fs/config"
	"github.com/rclone/rclone/fs/config/configmap"
	"github.com/rclone/rclone/fs/fserrors"
	"github.com/rclone/rclone/fs/hash"
)

type Fs struct {
	name              string
	sandboxRoot       string
	base              fs.Fs
	root              string
	writer            rwWriter
	features          *fs.Features
	replaceWithBackup bool
	replacer          backupReplacer
}

type backupReplacer interface {
	ReplaceWithBackup(context.Context, string, int64, string, int64, io.Reader) (sdk.ReplacementReceipt, error)
}

type rwWriter interface {
	backupReplacer
	EnsureDirectory(context.Context, string) error
	Remove(context.Context, string) error
	Upload(context.Context, string, string, int64, io.Reader) (sdk.Entry, error)
	TransferFile(context.Context, sdk.MutationKind, string, string) (sdk.Entry, error)
	RenameFile(context.Context, string, string) (sdk.Entry, error)
}

type Object struct {
	fs       *Fs
	mu       sync.RWMutex
	updateMu sync.Mutex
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
			{Name: "replace_with_backup", Help: "Enable NON-ATOMIC updates: retain old file as a visible .go-sberdisk-previous-* backup; no automatic cleanup", Default: false, Advanced: true},
			{Name: "insecure_skip_verify", Help: "INSECURE TLS server identity bypass; default false", Advanced: true, Default: false},
		},
	})
}
func NewFs(ctx context.Context, name, root string, config configmap.Mapper) (fs.Fs, error) {
	return newFs(ctx, name, root, config, false)
}

func NewAccountFs(ctx context.Context, name, root string, config configmap.Mapper) (fs.Fs, error) {
	raw, _ := config.Get("account_rw")
	if raw != "true" {
		return nil, errors.New("sberdisk_rw requires explicit account_rw = true")
	}
	if scope, _ := config.Get("sandbox_root"); scope != "" {
		return nil, errors.New("account RW must not reuse a sandbox configuration")
	}
	return newFs(ctx, name, root, config, true)
}

func newFs(ctx context.Context, name, root string, config configmap.Mapper, account bool) (fs.Fs, error) {
	if !safeRemote(root) {
		return nil, errors.New("unsafe test RW remote root")
	}
	scope := "/"
	if !account {
		var ok bool
		scope, ok = config.Get("sandbox_root")
		if !ok {
			return nil, errors.New("sandbox_root is required")
		}
	}
	token, ok := config.Get("token_file")
	if !ok || token == "" {
		return nil, errors.New("token_file is required")
	}
	replaceWithBackup := false
	if raw, ok := config.Get("replace_with_backup"); ok && strings.TrimSpace(raw) != "" {
		var err error
		replaceWithBackup, err = strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return nil, errors.New("replace_with_backup must be true or false")
		}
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
	if _, err := inspectRWStorage(scope, journal, cache, account); err != nil {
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
	if account && insecure {
		return nil, errors.New("account RW requires TLS verification")
	}
	c, err := sdk.NewWithOptions(backend.TokenFile{Path: token},
		sdk.ClientOptions{InsecureSkipVerify: insecure})
	if err != nil {
		return nil, err
	}
	var writer *sdk.SandboxWriter
	if account {
		writer, err = sdk.NewAccountWriterWithJournal(c, true, journal)
	} else {
		writer, err = sdk.NewSandboxWriterWithJournal(c, scope, journal)
	}
	if err != nil {
		return nil, err
	}
	// Reuse readonly listing and range downloads for every subdirectory
	// or file-specific rclone remote. All writes still remain confined
	// to the dedicated absolute sandbox prefix.
	baseRoot := path.Join(strings.TrimPrefix(scope, "/"), root)
	if baseRoot == "." {
		baseRoot = ""
	}
	base, err := backend.NewFs(ctx, name, baseRoot, config)
	if err != nil && !errors.Is(err, fs.ErrorIsFile) {
		return nil, err
	}
	// backend.NewFs can adjust its root to the parent of a file and
	// return fs.ErrorIsFile; forward that signal unchanged to rclone.
	basePath := path.Join("/", base.Root())
	f := &Fs{name: name, sandboxRoot: scope, base: base, root: basePath, writer: writer, replacer: writer, replaceWithBackup: replaceWithBackup}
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
func (f *Fs) Name() string { return f.name }
func (f *Fs) Root() string { return f.root }
func (f *Fs) String() string {
	if f.sandboxRoot == "/" {
		return "SberDisk account RW candidate"
	}
	return "SberDisk sandbox RW test only"
}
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
	return noReplayMutationError(f.writer.EnsureDirectory(ctx, full))
}
func (f *Fs) Rmdir(ctx context.Context, dir string) error {
	full, err := f.target(dir)
	if err != nil {
		return err
	}
	if full == f.sandboxRoot {
		return errors.New("cannot delete sandbox root")
	}
	return noReplayMutationError(f.writer.Remove(ctx, full))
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
	if f.replaceWithBackup {
		existing, e := f.NewObject(ctx, src.Remote())
		if e == nil {
			if e = existing.Update(ctx, in, src, options...); e != nil {
				return existing, e
			}
			return existing, nil
		}
		if !errors.Is(e, fs.ErrorObjectNotFound) {
			return nil, e
		}
	}
	mimeType := "application/octet-stream"
	if m, ok := src.(fs.MimeTyper); ok {
		if typ := m.MimeType(ctx); typ != "" {
			mimeType = typ
		}
	}
	_, err = f.writer.Upload(ctx, full, mimeType, src.Size(), in)
	if err != nil {
		return nil, noReplayError(err)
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
		return nil, noReplayMutationError(err)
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
		// The provider keeps the source extension even if a different
		// extension is requested. Use rclone's fallback, not this rename.
		if path.Ext(source) != path.Ext(destination) {
			return nil, fs.ErrorCantMove
		}
		if _, err := f.writer.RenameFile(ctx, source, path.Base(destination)); err != nil {
			return nil, noReplayMutationError(err)
		}
	} else if path.Base(source) == path.Base(destination) {
		if _, err := f.writer.TransferFile(ctx, sdk.MutationMove, source, path.Dir(destination)); err != nil {
			return nil, noReplayMutationError(err)
		}
	} else {
		return nil, fs.ErrorCantMove
	}
	return f.NewObject(ctx, remote)
}

func (o *Object) Fs() fs.Info                           { return o.fs }
func (o *Object) String() string                        { return o.snapshot().String() }
func (o *Object) Remote() string                        { return o.snapshot().Remote() }
func (o *Object) ModTime(ctx context.Context) time.Time { return o.snapshot().ModTime(ctx) }
func (o *Object) Size() int64                           { return o.snapshot().Size() }
func (o *Object) Hash(ctx context.Context, ty hash.Type) (string, error) {
	return o.snapshot().Hash(ctx, ty)
}
func (o *Object) Storable() bool { return o.snapshot().Storable() }
func (o *Object) Open(ctx context.Context, opts ...fs.OpenOption) (io.ReadCloser, error) {
	return o.snapshot().Open(ctx, opts...)
}
func (o *Object) MimeType(ctx context.Context) string {
	if m, ok := o.snapshot().(fs.MimeTyper); ok {
		return m.MimeType(ctx)
	}
	return "application/octet-stream"
}
func (o *Object) SetModTime(ctx context.Context, t time.Time) error {
	return sdk.ErrWriteContractUnverified
}
func (o *Object) Update(ctx context.Context, in io.Reader, src fs.ObjectInfo, options ...fs.OpenOption) error {
	if !o.fs.replaceWithBackup {
		return fserrors.NoRetryError(errors.New("updates require explicit replace_with_backup=true (non-atomic, retains previous file)"))
	}
	if in == nil || src == nil || src.Size() < 0 {
		return fserrors.NoRetryError(errors.New("replacement requires input and known nonnegative size"))
	}
	o.updateMu.Lock()
	defer o.updateMu.Unlock()
	old := o.snapshot()
	identity, ok := old.(fs.IDer)
	if !ok {
		return fserrors.NoRetryError(errors.New("replacement requires original provider ID"))
	}
	id, err := strconv.ParseInt(identity.ID(), 10, 64)
	if err != nil || id <= 0 {
		return fserrors.NoRetryError(errors.New("replacement requires original provider ID"))
	}
	full, err := o.fs.target(old.Remote())
	if err != nil {
		return err
	}
	replacer := o.fs.replacer
	if replacer == nil && o.fs.writer != nil {
		replacer = o.fs.writer
	}
	if replacer == nil {
		return errors.New("replacement writer unavailable")
	}
	mime := "application/octet-stream"
	if m, ok := src.(fs.MimeTyper); ok {
		if value := m.MimeType(ctx); value != "" {
			mime = value
		}
	}
	receipt, err := replacer.ReplaceWithBackup(ctx, full, id, mime, src.Size(), in)
	if err != nil {
		return noReplayError(err)
	}
	fresh, err := o.fs.base.NewObject(ctx, old.Remote())
	if err != nil {
		return noReplayError(errors.Join(sdk.ErrReplacementPending, replacementMetadataError{cause: err}))
	}
	newIdentity, ok := fresh.(fs.IDer)
	if !ok || newIdentity.ID() != strconv.FormatInt(receipt.Current.ID, 10) || fresh.Size() != receipt.Current.Bytes || fresh.Size() != src.Size() {
		return noReplayError(errors.Join(sdk.ErrReplacementPending, errors.New("replacement metadata changed after verification")))
	}
	o.mu.Lock()
	o.delegate = fresh
	o.mu.Unlock()
	return nil
}
func (o *Object) Remove(ctx context.Context) error {
	o.updateMu.Lock()
	defer o.updateMu.Unlock()
	full, err := o.fs.target(o.Remote())
	if err != nil {
		return err
	}
	return noReplayMutationError(o.fs.writer.Remove(ctx, full))
}

func (o *Object) snapshot() fs.Object { o.mu.RLock(); defer o.mu.RUnlock(); return o.delegate }
func (o *Object) ID() string {
	if id, ok := o.snapshot().(fs.IDer); ok {
		return id.ID()
	}
	return ""
}

func noReplayError(err error) error {
	if errors.Is(err, sdk.ErrReplacementPending) || errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		return fserrors.NoRetryError(fserrors.NoLowLevelRetryError(err))
	}
	return err
}

// Every error returned after an rclone mutation method is treated as
// non-retryable. The provider may have applied the POST even when its reply
// or subsequent visibility check failed.
func noReplayMutationError(err error) error {
	if err == nil {
		return nil
	}
	return fserrors.NoRetryError(fserrors.NoLowLevelRetryError(err))
}

// Keep transport causes available to errors.Is/As without rendering a raw
// provider URL in the rclone error message.
type replacementMetadataError struct{ cause error }

func (replacementMetadataError) Error() string {
	return "replacement verified but metadata refresh failed"
}
func (e replacementMetadataError) Unwrap() error { return e.cause }

var _ fs.Fs = (*Fs)(nil)
var _ fs.Copier = (*Fs)(nil)
var _ fs.Mover = (*Fs)(nil)
var _ fs.Object = (*Object)(nil)
var _ fs.MimeTyper = (*Object)(nil)
var _ fs.IDer = (*Object)(nil)
