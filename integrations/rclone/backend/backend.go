// Package backend is the native, read-only rclone backend for SberDisk.
// Writes are explicitly disabled until the undocumented mutation API is verified.
package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/configmap"
	"github.com/rclone/rclone/fs/hash"
)

var ErrReadOnly = errors.New("SberDisk write API unverified: read-only backend")

type apiClient interface {
	ListAll(context.Context, string) ([]sdk.Entry, error)
	Find(context.Context, string) (sdk.Entry, error)
	Download(context.Context, int64, int64) (sdk.DownloadResponse, error)
	DownloadURL(context.Context, string, int64) (sdk.DownloadResponse, error)
}
type Fs struct {
	name     string
	root     string
	client   apiClient
	features *fs.Features
}
type Object struct {
	fs     *Fs
	remote string
	entry  sdk.Entry
}

func init() {
	fs.Register(&fs.RegInfo{
		Name: "sberdisk", Description: "SberDisk (unofficial, read-only)",
		NewFs: NewFs,
		Options: []fs.Option{
			{Name: "token_file", Help: "Absolute path to private JWT JSON (0600)", Required: true},
			{Name: "insecure_skip_verify", Help: "Skip SberDisk API TLS server certificate verification (INSECURE; default false)", Default: false, Advanced: true},
		},
	})
}
func NewFs(ctx context.Context, name, root string, config configmap.Mapper) (fs.Fs, error) {
	file, ok := config.Get("token_file")
	if !ok || file == "" {
		return nil, errors.New("sberdisk token_file is required")
	}
	insecure := false
	if raw, exists := config.Get("insecure_skip_verify"); exists && strings.TrimSpace(raw) != "" {
		parsed, parseErr := strconv.ParseBool(strings.TrimSpace(raw))
		if parseErr != nil {
			return nil, fmt.Errorf("sberdisk insecure_skip_verify must be true or false: %w", parseErr)
		}
		insecure = parsed
	}
	client, err := sdk.NewWithOptions(TokenFile{Path: file}, sdk.ClientOptions{InsecureSkipVerify: insecure})
	if err != nil {
		return nil, err
	}
	f := &Fs{name: name, root: strings.Trim(path.Clean("/"+root), "/"), client: client}
	f.features = (&fs.Features{ReadMimeType: true}).Fill(ctx, f)
	if f.root != "" {
		item, err := client.Find(ctx, "/"+f.root)
		if err == nil && !item.IsFolder {
			f.root = path.Dir(f.root)
			return f, fs.ErrorIsFile
		}
		if err != nil && !sdk.IsStatus(err, 404) {
			return nil, err
		}
	}
	return f, nil
}
func (f *Fs) Name() string             { return f.name }
func (f *Fs) Root() string             { return f.root }
func (f *Fs) String() string           { return fmt.Sprintf("SberDisk root %q", f.root) }
func (f *Fs) Precision() time.Duration { return fs.ModTimeNotSupported }
func (f *Fs) Hashes() hash.Set         { return hash.Set(hash.None) }
func (f *Fs) Features() *fs.Features   { return f.features }
func (f *Fs) full(remote string) string {
	return "/" + strings.Trim(path.Join(f.root, strings.TrimPrefix(remote, "/")), "/")
}

// The remote is a relative rclone path. Reject traversal components but
// allow legitimate file names such as "backup..2026".
func safeRemote(remote string) bool {
	if strings.HasPrefix(remote, "/") || strings.ContainsRune(remote, 0) {
		return false
	}
	for _, part := range strings.Split(remote, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}
func (f *Fs) List(ctx context.Context, dir string) (fs.DirEntries, error) {
	if !safeRemote(dir) {
		return nil, fs.ErrorDirNotFound
	}
	items, err := f.client.ListAll(ctx, f.full(dir))
	if err != nil {
		if sdk.IsStatus(err, 404) {
			return nil, fs.ErrorDirNotFound
		}
		return nil, err
	}
	result := make(fs.DirEntries, 0, len(items))
	for _, item := range items {
		if item.Name == "" || item.Name == "." || item.Name == ".." || strings.Contains(item.Name, "/") {
			continue
		}
		remote := path.Join(dir, item.Name)
		if item.IsFolder {
			result = append(result, fs.NewDir(remote, time.Time{}))
		} else {
			result = append(result, &Object{fs: f, remote: remote, entry: item})
		}
	}
	return result, nil
}
func (f *Fs) NewObject(ctx context.Context, remote string) (fs.Object, error) {
	if !safeRemote(remote) {
		return nil, fs.ErrorObjectNotFound
	}
	entry, err := f.client.Find(ctx, f.full(remote))
	if sdk.IsStatus(err, 404) {
		return nil, fs.ErrorObjectNotFound
	}
	if err != nil {
		return nil, err
	}
	if entry.IsFolder {
		return nil, fs.ErrorIsDir
	}
	return &Object{fs: f, remote: remote, entry: entry}, nil
}
func (f *Fs) Put(context.Context, io.Reader, fs.ObjectInfo, ...fs.OpenOption) (fs.Object, error) {
	return nil, ErrReadOnly
}
func (f *Fs) Mkdir(context.Context, string) error                 { return ErrReadOnly }
func (f *Fs) Rmdir(context.Context, string) error                 { return ErrReadOnly }
func (o *Object) Fs() fs.Info                                     { return o.fs }
func (o *Object) String() string                                  { return o.remote }
func (o *Object) Remote() string                                  { return o.remote }
func (o *Object) ModTime(context.Context) time.Time               { return time.Time{} }
func (o *Object) Size() int64                                     { return o.entry.Bytes }
func (o *Object) Hash(context.Context, hash.Type) (string, error) { return "", hash.ErrUnsupported }
func (o *Object) Storable() bool                                  { return true }
func (o *Object) MimeType(context.Context) string                 { return o.entry.MimeType }
func (o *Object) SetModTime(context.Context, time.Time) error     { return ErrReadOnly }
func (o *Object) Update(context.Context, io.Reader, fs.ObjectInfo, ...fs.OpenOption) error {
	return ErrReadOnly
}
func (o *Object) Remove(context.Context) error { return ErrReadOnly }
func (o *Object) Open(ctx context.Context, options ...fs.OpenOption) (io.ReadCloser, error) {
	var start int64
	limit := int64(-1)
	for _, option := range options {
		switch v := option.(type) {
		case *fs.SeekOption:
			start = v.Offset
		case *fs.RangeOption:
			start = v.Start
			if v.End >= start && v.End >= 0 {
				limit = v.End - start + 1
			}
		}
	}
	if start < 0 {
		return nil, errors.New("negative range offset")
	}
	response, err := o.download(ctx, start)
	if err != nil {
		return nil, err
	}
	if limit >= 0 {
		return &boundedReader{Reader: io.LimitReader(response.Body, limit), close: response.Body}, nil
	}
	return response.Body, nil
}

type boundedReader struct {
	io.Reader
	close io.Closer
}

// ID is the stable provider identity used to reject stale replacement attempts.
func (o *Object) ID() string {
	if o.entry.ID <= 0 {
		return ""
	}
	return strconv.FormatInt(o.entry.ID, 10)
}

func (b *boundedReader) Close() error { return b.close.Close() }

var _ fs.Fs = (*Fs)(nil)
var _ fs.Object = (*Object)(nil)
var _ fs.MimeTyper = (*Object)(nil)
var _ fs.IDer = (*Object)(nil)

func (o *Object) download(ctx context.Context, start int64) (sdk.DownloadResponse, error) {
	if o.entry.DownloadURL == "" {
		return o.fs.client.Download(ctx, o.entry.ID, start)
	}
	response, err := o.fs.client.DownloadURL(ctx, o.entry.DownloadURL, start)
	if !sdk.IsStatus(err, 401) && !sdk.IsStatus(err, 403) {
		return response, err
	}
	// Download URLs can expire independently of the JWT. Refresh the
	// listing for this exact object and retry only once. No mutation of
	// o.entry: concurrent readers can safely perform their own refresh.
	fresh, refreshErr := o.fs.client.Find(ctx, o.fs.full(o.remote))
	if refreshErr != nil {
		return sdk.DownloadResponse{}, refreshErr
	}
	if fresh.IsFolder || fresh.ID != o.entry.ID || fresh.DownloadURL == "" {
		return sdk.DownloadResponse{}, fs.ErrorObjectNotFound
	}
	return o.fs.client.DownloadURL(ctx, fresh.DownloadURL, start)
}
