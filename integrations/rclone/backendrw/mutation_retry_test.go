package backendrw

import (
	"context"
	"errors"
	"io"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/rclone/rclone/fs/fserrors"
)

type mutationRetryWriter struct {
	err                error
	mkdir, remove      int
	copy, move, rename int
}

func (w *mutationRetryWriter) EnsureDirectory(context.Context, string) error {
	w.mkdir++
	return w.err
}
func (w *mutationRetryWriter) Remove(context.Context, string) error {
	w.remove++
	return w.err
}
func (*mutationRetryWriter) Upload(context.Context, string, string, int64, io.Reader) (sdk.Entry, error) {
	return sdk.Entry{}, nil
}
func (w *mutationRetryWriter) TransferFile(_ context.Context, kind sdk.MutationKind, _, _ string) (sdk.Entry, error) {
	switch kind {
	case sdk.MutationCopy:
		w.copy++
	case sdk.MutationMove:
		w.move++
	}
	return sdk.Entry{}, w.err
}
func (w *mutationRetryWriter) RenameFile(context.Context, string, string) (sdk.Entry, error) {
	w.rename++
	return sdk.Entry{}, w.err
}
func (*mutationRetryWriter) ReplaceWithBackup(context.Context, string, int64, string, int64, io.Reader) (sdk.ReplacementReceipt, error) {
	return sdk.ReplacementReceipt{}, nil
}

func TestV126MutationErrorsForbidRcloneRetries(t *testing.T) {
	unknown := errors.New("synthetic unknown provider outcome")
	writer := &mutationRetryWriter{err: unknown}
	f := &Fs{name: "fixture", sandboxRoot: "/", root: "/_go_sberdisk_rwtest_v126", writer: writer}
	source := &Object{fs: f, delegate: &updateObject{id: "10", remote: "from.bin", data: "x"}}

	cases := []struct {
		name string
		run  func() error
	}{
		{"mkdir", func() error { return f.Mkdir(context.Background(), "new-dir") }},
		{"rmdir", func() error { return f.Rmdir(context.Background(), "empty-dir") }},
		{"copy", func() error { _, err := f.Copy(context.Background(), source, "copy/from.bin"); return err }},
		{"same-directory-rename", func() error { _, err := f.Move(context.Background(), source, "renamed.bin"); return err }},
		{"cross-directory-move", func() error { _, err := f.Move(context.Background(), source, "target/from.bin"); return err }},
		{"file-remove", func() error { return source.Remove(context.Background()) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if !errors.Is(err, unknown) || !fserrors.IsNoRetryError(err) || !fserrors.IsNoLowLevelRetryError(err) {
				t.Fatalf("mutation error can be replayed by rclone: %v", err)
			}
		})
	}
	if writer.mkdir != 1 || writer.remove != 2 || writer.copy != 1 || writer.rename != 1 || writer.move != 1 {
		t.Fatalf("unexpected dispatch counts: mkdir=%d remove=%d copy=%d rename=%d move=%d", writer.mkdir, writer.remove, writer.copy, writer.rename, writer.move)
	}
}

func TestV126MutationNoRetryMarkerDoesNotChangeSuccess(t *testing.T) {
	if err := noReplayMutationError(nil); err != nil {
		t.Fatalf("successful mutation changed into an error: %v", err)
	}
	if !fserrors.IsNoRetryError(noReplayMutationError(errors.New("x"))) ||
		!fserrors.IsNoLowLevelRetryError(noReplayMutationError(errors.New("x"))) {
		t.Fatal("mutation errors are missing rclone no-retry markers")
	}
	if !errors.Is(noReplayMutationError(errors.Join(sdk.ErrSandboxUploadOutcomeUncertain, errors.New("x"))), sdk.ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("mutation wrapping discarded the provider outcome cause")
	}
}
