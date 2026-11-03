package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

type noNetworkSource struct{}

func (noNetworkSource) Credentials(context.Context) (sdk.Credentials, error) {
	return sdk.Credentials{Authorization: "offline-fixture-token-not-valid"}, nil
}
func TestSberDiskAdapterPinnedSandboxAndFailClosed(t *testing.T) {
	client, err := sdk.New(noNetworkSource{})
	if err != nil {
		t.Fatal(err)
	}
	bad := []string{"", "/", "/Users", "/_go_sberdisk_rwtest_x", "/_go_sberdisk_rwtest_valid0123/../escape",
		"/_go_sberdisk_rwtest_valid0-012", "/_go_sberdisk_rwtest_valid0123/abc"}
	for _, root := range bad {
		if _, err := NewSberDiskAdapter(client, nil, root, 4096, DefaultLiveObjectMax); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted out-of-sandbox root %q: %v", root, err)
		}
	}
	store, err := NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_abcdefgh", 4096, DefaultLiveObjectMax)
	if err != nil {
		t.Fatal(err)
	}
	invalid := []string{"", "/etc/passwd", "../escape", "chunkfs/../../escape", "chunkfs/a/../b",
		"final/abc/../hack", "somewhere/key", "chunkfs\\evil", "final/a\x00b"}
	for _, key := range invalid {
		if _, err := store.target(key); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted target key %q: %v", key, err)
		}
	}
	target, err := store.target("chunkfs/0123456789abcdef/block-0001")
	if err != nil || target != "/_go_sberdisk_rwtest_abcdefgh/chunkfs/0123456789abcdef/block-0001" {
		t.Fatalf("unexpected target %q %v", target, err)
	}
	ctx := context.Background()
	if err := store.PutOnce(ctx, "chunkfs/valid", bytes.Repeat([]byte{1}, 4096)); !errors.Is(err, ErrInvalid) {
		t.Fatal("write allowed without durable SDK writer:", err)
	}
	if err := store.PutStreamOnce(ctx, "final/valid", 1, strings.NewReader("a")); !errors.Is(err, ErrInvalid) {
		t.Fatal("final write allowed without durable SDK writer:", err)
	}
	if err := store.DeleteChunk(ctx, "chunkfs/valid"); !errors.Is(err, ErrInvalid) {
		t.Fatal("cloud deletion allowed without SDK writer:", err)
	}
	if err := store.PutStreamOnce(ctx, "final/valid", DefaultLiveObjectMax+1, strings.NewReader("x")); !errors.Is(err, ErrInvalid) {
		t.Fatal("live size cap ignored:", err)
	}
	if _, err := NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_abcdefgh", 4096, DefaultLiveObjectMax+1); !errors.Is(err, ErrInvalid) {
		t.Fatal("oversized live cap allowed")
	}
	_ = io.EOF
}
