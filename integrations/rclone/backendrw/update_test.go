package backendrw

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/configmap"
	"github.com/rclone/rclone/fs/fserrors"
	"github.com/rclone/rclone/fs/hash"
)

type updateObject struct {
	fs.Object
	id, remote, data string
}

func (o *updateObject) ID() string                        { return o.id }
func (o *updateObject) Remote() string                    { return o.remote }
func (o *updateObject) String() string                    { return o.remote }
func (o *updateObject) Size() int64                       { return int64(len(o.data)) }
func (o *updateObject) MimeType(context.Context) string   { return "application/octet-stream" }
func (o *updateObject) Storable() bool                    { return true }
func (o *updateObject) ModTime(context.Context) time.Time { return time.Time{} }
func (o *updateObject) Hash(context.Context, hash.Type) (string, error) {
	return "", hash.ErrUnsupported
}
func (o *updateObject) Open(context.Context, ...fs.OpenOption) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(o.data)), nil
}

type updateBase struct {
	fs.Fs
	mu      sync.Mutex
	current fs.Object
	err     error
}

func (b *updateBase) NewObject(context.Context, string) (fs.Object, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.current, b.err
}

type replaceFunc func(context.Context, string, int64, string, int64, io.Reader) (sdk.ReplacementReceipt, error)

func (f replaceFunc) ReplaceWithBackup(c context.Context, p string, id int64, m string, n int64, r io.Reader) (sdk.ReplacementReceipt, error) {
	return f(c, p, id, m, n, r)
}

type panicInput struct{}

func (panicInput) Read([]byte) (int, error) { panic("unexpected source read") }

type unknownSizeInfo struct{ fs.ObjectInfo }

func (unknownSizeInfo) Size() int64 { return -1 }

func TestV124UnknownSizeAndMissingIdentityFailBeforeInputRead(t *testing.T) {
	o, _, calls := newUpdateFixture()
	if err := o.Update(context.Background(), panicInput{}, unknownSizeInfo{}); err == nil || *calls != 0 {
		t.Fatal("unknown size entered replacement", err)
	}
	bad := &updateObject{id: "not-a-provider-id", remote: "payload.bin", data: "old"}
	o.delegate = bad
	if err := o.Update(context.Background(), panicInput{}, &updateObject{data: "new"}); err == nil || *calls != 0 {
		t.Fatal("missing stable identity entered replacement", err)
	}
}

func TestV124UpdateRequiresExplicitModeBeforeReadingInput(t *testing.T) {
	o := &Object{fs: &Fs{}, delegate: &updateObject{id: "10", remote: "payload.bin", data: "old"}}
	if err := o.Update(context.Background(), panicInput{}, nil); err == nil || !fserrors.IsNoRetryError(err) {
		t.Fatal("default mode enabled replacement", err)
	}
	_, err := NewFs(context.Background(), "test", "", configmap.Simple{"sandbox_root": "/_go_sberdisk_rwtest_v124_flags", "token_file": "/unused", "replace_with_backup": "invalid"})
	if err == nil || !strings.Contains(err.Error(), "replace_with_backup must be true or false") {
		t.Fatal("invalid mode was not rejected before storage/network", err)
	}
}

func newUpdateFixture() (*Object, *updateBase, *int) {
	old := &updateObject{id: "10", remote: "payload.bin", data: "old"}
	base := &updateBase{current: old}
	calls := 0
	f := &Fs{root: "/_go_sberdisk_rwtest_v124_fixture", base: base, replaceWithBackup: true}
	f.replacer = replaceFunc(func(_ context.Context, full string, id int64, _ string, n int64, r io.Reader) (sdk.ReplacementReceipt, error) {
		if full != f.root+"/payload.bin" {
			return sdk.ReplacementReceipt{}, errors.New("wrong target")
		}
		p, err := io.ReadAll(r)
		if err != nil || int64(len(p)) != n {
			return sdk.ReplacementReceipt{}, errors.New("bad fixture source")
		}
		calls++
		base.mu.Lock()
		base.current = &updateObject{id: strconv.FormatInt(id+1, 10), remote: "payload.bin", data: string(p)}
		base.mu.Unlock()
		return sdk.ReplacementReceipt{Current: sdk.Entry{ID: id + 1, Bytes: n}}, nil
	})
	return &Object{fs: f, delegate: old}, base, &calls
}

func TestV124UpdateRefreshesOriginalObjectDespiteDifferentSourceName(t *testing.T) {
	o, _, calls := newUpdateFixture()
	info := &updateObject{remote: "different-local-name.bin", data: "replacement"}
	if err := o.Update(context.Background(), strings.NewReader(info.data), info); err != nil {
		t.Fatal(err)
	}
	if o.ID() != "11" || o.Size() != int64(len(info.data)) || o.Remote() != "payload.bin" || *calls != 1 {
		t.Fatal("original rclone object metadata did not change")
	}
	r, err := o.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p, _ := io.ReadAll(r)
	r.Close()
	if string(p) != info.data {
		t.Fatal("original object still reads old content")
	}
}

func TestV124PutExistingUsesSameReplacementPath(t *testing.T) {
	o, _, calls := newUpdateFixture()
	info := &updateObject{remote: "payload.bin", data: "replacement"}
	fresh, err := o.fs.Put(context.Background(), strings.NewReader(info.data), info)
	if err != nil || fresh.Size() != int64(len(info.data)) || *calls != 1 {
		t.Fatal("Put(existing) did not use verified replacement", err)
	}
}

func TestV124UncertainUpdateForbidsBothRcloneRetryLevels(t *testing.T) {
	o, _, _ := newUpdateFixture()
	o.fs.replacer = replaceFunc(func(context.Context, string, int64, string, int64, io.Reader) (sdk.ReplacementReceipt, error) {
		return sdk.ReplacementReceipt{}, sdk.ErrReplacementPending
	})
	info := &updateObject{data: "replacement"}
	err := o.Update(context.Background(), panicInput{}, info)
	if !errors.Is(err, sdk.ErrReplacementPending) || !fserrors.IsNoRetryError(err) || !fserrors.IsNoLowLevelRetryError(err) || o.ID() != "10" || o.Size() != 3 {
		t.Fatal("uncertainty lost or metadata advanced", err)
	}
}

func TestV124PostReplacementMetadataFailureDoesNotAdvanceObject(t *testing.T) {
	o, base, _ := newUpdateFixture()
	base.err = errors.New("https://apigw.sberdisk.ru/files?parent=private-fixture")
	info := &updateObject{data: "replacement"}
	err := o.Update(context.Background(), strings.NewReader(info.data), info)
	if !errors.Is(err, sdk.ErrReplacementPending) || !errors.Is(err, base.err) || strings.Contains(err.Error(), "private-fixture") || !fserrors.IsNoRetryError(err) || o.ID() != "10" {
		t.Fatal("post-success metadata failure hidden", err)
	}
}

func TestV124DifferentPostReplacementIdentityIsNotAccepted(t *testing.T) {
	o, _, _ := newUpdateFixture()
	o.fs.replacer = replaceFunc(func(context.Context, string, int64, string, int64, io.Reader) (sdk.ReplacementReceipt, error) {
		return sdk.ReplacementReceipt{Current: sdk.Entry{ID: 11, Bytes: 3}}, nil
	})
	err := o.Update(context.Background(), strings.NewReader("new"), &updateObject{data: "new"})
	if !errors.Is(err, sdk.ErrReplacementPending) || !fserrors.IsNoRetryError(err) || o.ID() != "10" {
		t.Fatal("unverified post-update identity accepted", err)
	}
}

func TestV124ReadersAndConcurrentUpdatesUseImmutableDelegateSnapshots(t *testing.T) {
	o, _, calls := newUpdateFixture()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var readers sync.WaitGroup
	for i := 0; i < 8; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for ctx.Err() == nil {
				o.ID()
				o.Size()
				o.Storable()
				o.MimeType(ctx)
				r, err := o.Open(ctx)
				if err == nil {
					io.Copy(io.Discard, r)
					r.Close()
				}
			}
		}()
	}
	var updates sync.WaitGroup
	for _, text := range []string{"first replacement", "second replacement"} {
		updates.Add(1)
		go func(s string) {
			defer updates.Done()
			info := &updateObject{data: s}
			if err := o.Update(ctx, strings.NewReader(s), info); err != nil {
				t.Error(err)
			}
		}(text)
	}
	updates.Wait()
	cancel()
	readers.Wait()
	if *calls != 2 || o.ID() != "12" {
		t.Fatal("concurrent updates did not serialize by observed provider generation")
	}
}
