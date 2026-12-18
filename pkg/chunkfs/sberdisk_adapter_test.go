package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

type noNetworkSource struct{}

func (noNetworkSource) Credentials(context.Context) (sdk.Credentials, error) {
	return sdk.Credentials{Authorization: "offline-fixture-token-not-valid"}, nil
}

func TestOrdinaryPublicationTierBindsAdapterAndTransferLimit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("publication ledger lock behavior requires Linux")
	}
	client, err := sdk.New(noNetworkSource{})
	if err != nil {
		t.Fatal(err)
	}
	const root = "/_go_sberdisk_rwtest_publicationtier"
	const block = 2 << 20
	base := t.TempDir()
	journal := filepath.Join(base, "journal")
	if err = os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = NewSberDiskPublicationAdapter(client, nil, root, journal, block, MaxLivePublicationBytes+1); !errors.Is(err, ErrInvalid) {
		t.Fatal("publication accepted oversized tier", err)
	}
	if _, err = NewSberDiskPublicationAdapter(client, nil, root, journal, block/2, 3<<30); !errors.Is(err, ErrInvalid) {
		t.Fatal("3 GiB publication accepted undersized blocks", err)
	}
	a, err := NewSberDiskPublicationAdapter(client, nil, root, journal, block, MaxLivePublicationBytes)
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(base, "state")
	if _, err = NewTransferBudget(a, state, root, MaxLiveTransferBudget, block, MaxLivePublicationBytes+1); !errors.Is(err, ErrInvalid) {
		t.Fatal("ledger accepted limit higher than adapter", err)
	}
	if _, err = NewTransferBudget(a, state, root, MaxLiveTransferBudget, block/2, 3<<30); !errors.Is(err, ErrInvalid) {
		t.Fatal("3 GiB ledger accepted undersized blocks", err)
	}
	b, err := NewTransferBudget(a, state, root, MaxLiveTransferBudget, block, MaxLivePublicationBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	p := Publication{VolumeID: strings.Repeat("a", 32), Key: "files/large.bin", Size: MaxLivePublicationBytes + 1, SHA256: strings.Repeat("b", 64)}
	if err := b.PreflightPublication(context.Background(), p, false); !errors.Is(err, ErrInvalid) || b.Stats().AttemptedOps != 0 {
		t.Fatal("oversized proof spent ledger or reached provider", err)
	}
}

func TestOrdinaryLargeTransferLedgerIncreasePreservesSpend(t *testing.T) {
	const scope = "/_go_sberdisk_rwtest_large_budget"
	const block = 4 << 20
	const next = 80_000_000_000
	const reserved = 33_000_000_000
	const ops = 6500
	ctx := t.Context()
	root := t.TempDir()
	journal := filepath.Join(root, "journal")
	state := filepath.Join(root, "state")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	client, err := sdk.New(noNetworkSource{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewSberDiskPublicationAdapter(client, nil, scope, journal, block, MaxLivePublicationBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenExistingTransferLedger(state, scope, MaxLiveTransferBudget, MaxLivePublicationBytes); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("local review created or opened missing accounting", err)
	}
	b, err := NewTransferBudget(a, state, scope, MaxLiveTransferBudget, block, MaxLivePublicationBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := b.CarryForwardSpend(ctx, budgetReviewSHA(t, b), reserved, ops); err != nil {
		t.Fatal(err)
	}
	if locked, err := OpenExistingTransferLedger(state, scope, MaxLiveTransferBudget, MaxLivePublicationBytes); err == nil {
		locked.Close()
		t.Fatal("local review opened accounting held by a live owner")
	}
	oldSHA := budgetReviewSHA(t, b)
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	legacy, err := OpenExistingTransferLedger(state, scope, MaxLiveTransferBudget, LargePublicationThreshold)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	if err := legacy.IncreaseLimit(ctx, oldSHA, next); !errors.Is(err, ErrInvalid) || legacy.Stats().MaximumBytes != MaxLiveTransferBudget {
		t.Fatal("1 GiB review raised its ceiling", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	local, err := OpenExistingTransferLedger(state, scope, MaxLiveTransferBudget, MaxLivePublicationBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	if err := local.IncreaseLimit(ctx, oldSHA, MaxLargeLiveTransferBudget+1); !errors.Is(err, ErrInvalid) {
		t.Fatal("local review raised the technical limit", err)
	}
	if err := local.IncreaseLimit(ctx, oldSHA, next); err != nil {
		t.Fatal(err)
	}
	if err := local.IncreaseLimit(ctx, oldSHA, next+1); !errors.Is(err, ErrBusy) || local.Stats().MaximumBytes != next {
		t.Fatal("local review accepted the consumed hash", err)
	}
	if err := local.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTransferBudget(a, state, scope, MaxLiveTransferBudget, block, MaxLivePublicationBytes); !errors.Is(err, ErrInvalid) {
		t.Fatal("owner accepted the old configured ceiling", err)
	}
	if _, err := NewTransferBudget(a, state, scope, next, block, LargePublicationThreshold); !errors.Is(err, ErrInvalid) {
		t.Fatal("1 GiB profile reopened the raised ledger", err)
	}
	after, err := NewTransferBudget(a, state, scope, next, block, MaxLivePublicationBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	if actual := after.Stats(); actual.ReservedBytes != reserved || actual.AttemptedOps != ops || actual.MaximumBytes != next || actual.Scope != scope {
		t.Fatalf("raising the ceiling changed accumulated accounting: %+v", actual)
	}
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
	readOnlyLarge, err := NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_abcdefgh", 2<<20, 512<<20)
	if err != nil {
		t.Fatal("writerless legacy adapter refused an existing large file read bound", err)
	}
	if _, err := NewSberDiskAdapter(client, nil, "/_go_sberdisk_rwtest_abcdefgh", 2<<20, MaxLivePublicationBytes+1); !errors.Is(err, ErrInvalid) {
		t.Fatal("writerless adapter allowed a read bound above the explicit large-file ceiling")
	}
	writer, err := sdk.NewSandboxWriter(client, "/_go_sberdisk_rwtest_abcdefgh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewSberDiskAdapter(client, writer, "/_go_sberdisk_rwtest_abcdefgh", 2<<20, DefaultLiveObjectMax+1); !errors.Is(err, ErrInvalid) {
		t.Fatal("writable legacy adapter allowed a file cap above 100 MiB")
	}
	if runtime.GOOS == "linux" {
		budget, err := NewTransferBudget(readOnlyLarge, t.TempDir(), "/_go_sberdisk_rwtest_abcdefgh", MaxLiveTransferBudget, 2<<20, 512<<20)
		if err != nil {
			t.Fatalf("writerless large-file transfer ledger refused GET-only bounds: %v (maxFinal=%d maxFinalCap=%d block=%d ledger=%d ledgerCeiling=%d root=%q writerless=%t)", err, readOnlyLarge.maxFinal, MaxLivePublicationBytes, 2<<20, MaxLiveTransferBudget, LiveTransferBudgetLimit(512<<20), readOnlyLarge.SandboxRoot(), readOnlyLarge.writer == nil)
		}
		defer budget.Close()
		if err := budget.PutOnce(context.Background(), "chunkfs/0123456789abcdef/block-0002", bytes.Repeat([]byte{1}, 4096)); !errors.Is(err, ErrInvalid) {
			t.Fatal("writerless transfer budget admitted a mutation", err)
		}
		if stats := budget.Stats(); stats.ReservedBytes != 0 || stats.AttemptedOps != 0 {
			t.Fatalf("refused writerless mutation spent the ledger: %+v", stats)
		}
	}
	_ = io.EOF
}
