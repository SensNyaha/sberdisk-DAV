package backendrw

import (
	"context"
	"testing"

	"github.com/rclone/rclone/fs"
)

func TestSandboxRWAdvertisesServerSideCopyAndMove(t *testing.T) {
	f := &Fs{name: "sandbox-fixture", sandboxRoot: "/_go_sberdisk_rwtest_feature20261101"}
	f.features = (&fs.Features{ReadMimeType: true, CanHaveEmptyDirectories: true}).Fill(context.Background(), f)
	if !f.Features().CanHaveEmptyDirectories {
		t.Fatal("rclone must preserve explicit Mkdir/Rmdir semantics; false causes rclone mkdir to silently skip cloud folder creation")
	}
	if f.Features().Copy == nil {
		t.Fatal("rclone must detect server-side Copy")
	}
	if f.Features().Move == nil {
		t.Fatal("rclone must detect server-side Move/Rename")
	}
	if f.Features().DirMove != nil {
		t.Fatal("directory move was not implemented and must not be advertised")
	}
}
