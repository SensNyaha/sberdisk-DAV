//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
	"github.com/hanwen/go-fuse/v2/fs"
)

func TestConfirmedBlockSignedReadRetryRealProvider(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_CONFIRMED_READ_RETRY") != "1" {
		t.Skip("fresh real signed-block GET retry scope")
	}
	root := os.Getenv("SBERDISK_LIVE_TEST_ROOT")
	if os.Getenv("SBERDISK_APPROVE_LIVE_WRITES") != "1" || !regexp.MustCompile(`^/_go_sberdisk_rwtest_v148signedget_[a-f0-9]{16}$`).MatchString(root) {
		t.Fatal("fresh approved disposable root required")
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		t.Fatal("kernel FUSE unavailable")
	}
	const base = "/data/confirmed-read-retry"
	const block, maximum = 4096, 16384
	state, journal, mnt := base+"/state", base+"/journal", base+"/mnt"
	for _, dir := range []string{base, state, journal, mnt} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal("one-use local scope", err)
		}
	}
	ctx, cancel, _, verified := publicationVolumeTrace(t, 64)
	defer cancel()
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	dial := transport.DialContext
	if dial == nil {
		t.Fatal("expected the standard pinned SDK transport dialer")
	}
	var failedSignedDial atomic.Bool
	var normalSignedDials atomic.Int64
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || port != "443" || (host != "apigw.sberdisk.ru" && host != "upload.sberdisk.ru" && host != "download.sberdisk.ru") {
			return nil, errors.New("unexpected provider transport destination")
		}
		if host == "download.sberdisk.ru" {
			if failedSignedDial.CompareAndSwap(false, true) {
				local, stalled := net.Pipe()
				_ = local.SetDeadline(time.Now().Add(250 * time.Millisecond))
				go func() { defer stalled.Close(); _, _ = io.Copy(io.Discard, stalled) }()
				return local, nil
			}
			normalSignedDials.Add(1)
		}
		return dial(ctx, network, address)
	}
	transport.Proxy = nil
	http.DefaultTransport = transport
	client, clientErr := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	http.DefaultTransport = original
	if clientErr != nil || client.ProfileReachable(ctx) != nil || !verified.Load() {
		t.Fatal("verified TLS profile unavailable")
	}
	writer, err := sdk.NewSandboxWriterWithJournal(client, root, journal)
	if err != nil {
		t.Fatal("owned writer initialization")
	}
	if _, err := writer.CreateSandboxRoot(ctx); err != nil {
		t.Fatal("fresh root creation stopped; retain evidence")
	}
	mount := func(c *sdk.Client, w *sdk.SandboxWriter) (*namespace, *chunkfs.TransferBudget, func()) {
		t.Helper()
		adapter, err := chunkfs.NewSberDiskPublicationAdapter(c, w, root, journal, block, 1<<20)
		if err != nil {
			t.Fatal("scoped provider adapter")
		}
		ledger, err := chunkfs.NewTransferBudget(adapter, state, root, maximum, block, 1<<20)
		if err != nil {
			t.Fatal("scoped durable accounting")
		}
		n, err := openNamespaceWithConfig(state, ledger, block, 2*block, 2*block, 1<<20)
		if err != nil {
			ledger.Close()
			t.Fatal("open staging namespace")
		}
		opts := &fs.Options{}
		if w == nil {
			opts.Options = []string{"ro"}
		}
		server, err := fs.Mount(mnt, &treeDir{ns: n, id: nsRoot}, opts)
		if err != nil {
			n.close()
			ledger.Close()
			t.Fatal("kernel FUSE mount", err)
		}
		stopped := false
		return n, ledger, func() {
			t.Helper()
			if stopped {
				return
			}
			stopped = true
			if err := server.Unmount(); err != nil {
				t.Fatal("same FUSE unmount", err)
			}
			server.Wait()
			n.close()
			if err := ledger.Close(); err != nil {
				t.Fatal("same transfer ledger close", err)
			}
		}
	}
	n, ledger, closeOwner := mount(client, writer)
	defer closeOwner()
	const name = "confirmed-read.bin"
	file := filepath.Join(mnt, name)
	fd, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal("kernel create", err)
	}
	defer fd.Close()
	payload := deterministicStockPayload(block)
	if count, err := fd.WriteAt(payload, 0); err != nil || count != block {
		t.Fatal("kernel stage write", err)
	}
	if err := errors.Join(fd.Sync(), fd.Close()); err != nil {
		t.Fatal("same kernel descriptor verification failed", err)
	}
	if st := ledger.Stats(); !failedSignedDial.Load() || normalSignedDials.Load() != 1 || st.AttemptedOps != 3 || st.ReservedBytes != 3*block {
		t.Fatal("one fault and one admitted verification retry required")
	}
	volume, _, err := n.completionVolume(name)
	if err != nil || volume.HasPending() || volume.StageBytes() != 0 || len(volume.RemoteBlocks()) != 1 {
		t.Fatal("confirmed block did not become durable")
	}
	key := volume.RemoteBlocks()[0]
	closeOwner()
	cold := publicationVolumeClient(t)
	object, err := cold.Find(ctx, root+"/"+key)
	if err != nil || object.ID <= 0 || object.Bytes != block || object.IsFolder {
		t.Fatal("independent provider identity unavailable")
	}
	receipt, err := sdk.ReadSandboxOwnedUpload(root, journal, root+"/"+key, object.ID)
	if err != nil || receipt.FileBytes != block || receipt.SourceSHA256 != fmt.Sprintf("%x", sha256.Sum256(payload)) {
		t.Fatal("independent original receipt mismatch")
	}
	if pending, err := sdk.ListSandboxPendingUploads(root, journal); err != nil || len(pending) != 0 {
		t.Fatal("unexpected SDK pending state")
	}
	if receipts, err := filepath.Glob(journal + "/*.upload-owned"); err != nil || len(receipts) != 1 {
		t.Fatal("expected just one owned receipt")
	}
	_, coldLedger, closeCold := mount(cold, nil)
	defer closeCold()
	data, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(data, payload) {
		t.Fatal("cold exact kernel readback", err)
	}
	w, err := os.OpenFile(file, os.O_WRONLY, 0)
	if w != nil {
		w.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatal("cold mount did not return EROFS", err)
	}
	if st := coldLedger.Stats(); st.AttemptedOps != 4 || st.ReservedBytes != maximum {
		t.Fatal("cold read did not preserve cumulative accounting")
	}
	closeCold()
	t.Log("CONFIRMED_SIGNED_GET_RETRY_REAL_KERNEL_PASS block_bytes=4096 receipts=1 ledger_bytes=16384 ledger_attempts=4")
}
