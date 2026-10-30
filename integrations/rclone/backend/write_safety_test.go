package backend

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Until real SberDisk mutation contracts are verified, every write entry
// point must fail closed even if rclone does not supply --read-only.
// This test never sends any request to the cloud.
func TestAllMutationEntryPointsRejectWrites(t *testing.T) {
	ctx := context.Background()
	f := &Fs{name: "sber", root: "", client: &mockAPI{}}
	object := &Object{fs: f, remote: "fixture.txt"}
	checks := map[string]func() error{
		"create-file": func() error { _, err := f.Put(ctx, nil, nil); return err },
		"mkdir":       func() error { return f.Mkdir(ctx, "no-write") },
		"rmdir":       func() error { return f.Rmdir(ctx, "no-write") },
		"overwrite":   func() error { return object.Update(ctx, nil, nil) },
		"remove":      func() error { return object.Remove(ctx) },
		"set-modtime": func() error { return object.SetModTime(ctx, time.Now()) },
	}
	for name, fn := range checks {
		t.Run(name, func(t *testing.T) {
			if err := fn(); !errors.Is(err, ErrReadOnly) {
				t.Fatalf("write operation did not fail closed: %v", err)
			}
		})
	}
}
