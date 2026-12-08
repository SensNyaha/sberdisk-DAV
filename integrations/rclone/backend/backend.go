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

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/configmap"
	"github.com/rclone/rclone/fs/hash"
)

var ErrReadOnly = errors.New("SberDisk write API unverified: read-only backend")

type apiClient interface {
	ListAll(context.Context, string) ([]sdk.Entry, error)
	Find(context.Context, string) (sdk.Entry, error)
	Download(context.Context, int64, int64) (sdk.DownloadResponse, error)
	DownloadRange(context.Context, int64, int64, int64, int64) (sdk.DownloadResponse, error)
	DownloadURL(context.Context, string, int64) (sdk.DownloadResponse, error)
	DownloadURLRange(context.Context, string, int64, int64, int64) (sdk.DownloadResponse, error)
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
	start, end := int64(0), int64(-1)
	bounded := false
	for _, option := range options {
		switch v := option.(type) {
		case *fs.SeekOption:
			start, bounded = v.Offset, false
		case *fs.RangeOption:
			start, end, bounded = v.Start, v.End, v.End >= 0
			if start < 0 {
				start = 0
				if bounded && o.Size() >= 0 {
					start, end = max(0, o.Size()-end), o.Size()-1
				}
			}
		}
	}
	if start < 0 {
		return nil, errors.New("negative range offset")
	}
	limit := int64(-1)
	if bounded {
		if o.Size() < 0 {
			return nil, errors.New("cannot verify byte range without object size")
		}
		if start >= o.Size() {
			return io.NopCloser(strings.NewReader("")), nil
		}
		if end < start {
			return nil, errors.New("range end precedes its offset")
		}
		limit = min(end, o.Size()-1) - start + 1
	}
	response, err := o.download(ctx, start, limit)
	if err != nil {
		return nil, err
	}
	verifyEnd := limit < 0
	if verifyEnd {
		if o.Size() < 0 {
			return response.Body, nil
		}
		limit = max(0, o.Size()-start)
	}
	return &boundedReader{
		limited:   io.LimitedReader{R: response.Body, N: limit},
		close:     response.Body,
		verifyEnd: verifyEnd,
	}, nil
}

type boundedReader struct {
	limited   io.LimitedReader
	close     io.Closer
	verifyEnd bool
	endErr    error
}

func (b *boundedReader) Read(p []byte) (int, error) {
	if b.verifyEnd && b.limited.N == 0 {
		if len(p) == 0 {
			return 0, nil
		}
		if b.endErr == nil {
			// An open-ended response must end at the size in its metadata.
			// Probe without exposing a byte past that size.
			var extra [1]byte
			n, err := b.limited.R.Read(extra[:])
			b.endErr = err
			if n != 0 {
				b.endErr = errors.New("download exceeds the object size")
			}
		}
		return 0, b.endErr
	}
	n, err := b.limited.Read(p)
	if err == io.EOF && b.limited.N > 0 {
		return n, io.ErrUnexpectedEOF
	}
	return n, err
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

func (o *Object) download(ctx context.Context, start, limit int64) (sdk.DownloadResponse, error) {
	client := o.fs.client
	if o.entry.DownloadURL == "" {
		if limit >= 0 {
			return client.DownloadRange(ctx, o.entry.ID, start, limit, o.Size())
		}
		return client.Download(ctx, o.entry.ID, start)
	}
	downloadSigned := func(url string) (sdk.DownloadResponse, error) {
		if limit >= 0 {
			return client.DownloadURLRange(ctx, url, start, limit, o.Size())
		}
		return client.DownloadURL(ctx, url, start)
	}
	response, err := downloadSigned(o.entry.DownloadURL)
	if !sdk.IsStatus(err, 401) && !sdk.IsStatus(err, 403) {
		return response, err
	}
	// Download URLs can expire independently of the JWT. Refresh the
	// listing for this exact object and retry only once. No mutation of
	// o.entry: concurrent readers can safely perform their own refresh.
	fresh, refreshErr := client.Find(ctx, o.fs.full(o.remote))
	if refreshErr != nil {
		return sdk.DownloadResponse{}, refreshErr
	}
	if fresh.IsFolder || fresh.ID != o.entry.ID || fresh.DownloadURL == "" || (o.Size() >= 0 && fresh.Bytes != o.Size()) {
		return sdk.DownloadResponse{}, fs.ErrorObjectNotFound
	}
	return downloadSigned(fresh.DownloadURL)
}
