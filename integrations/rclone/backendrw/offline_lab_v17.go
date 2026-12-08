//go:build sberdisk_offline_lab

package backendrw

import (
	"context"
	"errors"
	"io"
	"os"
	"sync/atomic"

	"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/mockrw"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/config/configmap"
)

// OfflineLabFs wraps the ACTUAL experimental backendrw.Fs.Put,
// tracking attempted VFS replay independently of HTTP request counts.
// This code is excluded from ALL default and production builds.
type OfflineLabFs struct {
	*Fs
	attempts atomic.Int32
	blocked  atomic.Int32
}

func NewOfflineLabFs(ctx context.Context, root, journal, endpoint, mockRoot string) (*OfflineLabFs, error) {
	if os.Getenv("SBERDISK_V17_OFFLINE_LAB") != "1" || os.Getenv("SBERDISK_OFFLINE_RW_TEST") != "1" {
		return nil, errors.New("v17 mock-only build requires both offline gates")
	}
	if err := ValidateJournalStorage(journal); err != nil {
		return nil, err
	}
	writer, err := sdk.NewOfflineLabWriter(root, journal, endpoint)
	if err != nil {
		return nil, err
	}
	base, err := mockrw.NewFs(ctx, "v17-mock-readonly-fixture", "", configmap.Simple{"root_dir": mockRoot})
	if err != nil {
		return nil, err
	}
	f := &Fs{name: "v17-sberdisk-rwtest", root: root, base: base, writer: writer}
	observed := &OfflineLabFs{Fs: f}
	f.features = (&fs.Features{ReadMimeType: true}).Fill(ctx, observed)
	return observed, nil
}
func (f *OfflineLabFs) Put(ctx context.Context, reader io.Reader, src fs.ObjectInfo, opts ...fs.OpenOption) (fs.Object, error) {
	f.attempts.Add(1)
	obj, err := f.Fs.Put(ctx, reader, src, opts...)
	if errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		f.blocked.Add(1)
	}
	return obj, err
}
func (f *OfflineLabFs) Attempts() int32 { return f.attempts.Load() }
func (f *OfflineLabFs) Blocked() int32  { return f.blocked.Load() }
