// sberdisk-spool-canary checks the production bounded final-body spool on
// the Windows host. Credentials never leave their existing private store.
// It is an SDK contract test, not a Linux FUSE or crash-durability claim.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const (
	chunkBytes   = 1 << 20
	fixtureBytes = 9*chunkBytes + 99
	finalName    = "final/v111/spooled.bin"
)

var scopePattern = regexp.MustCompile(`^/_go_sberdisk_rwtest_v[0-9]{3}_[a-f0-9]{16}$`)

type receipt struct {
	Version int    `json:"version"`
	Root    string `json:"root"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}

type cloud interface {
	chunkfs.Store
	chunkfs.FinalStore
}

func sample(root string, block int) []byte {
	n := chunkBytes
	if remaining := fixtureBytes - block*chunkBytes; remaining < n {
		n = remaining
	}
	if n <= 0 {
		return nil
	}
	p := make([]byte, n)
	for off := 0; off < n; off += sha256.Size {
		h := sha256.Sum256([]byte(fmt.Sprintf("v111:%s:%d:%d", root, block, off)))
		copy(p[off:], h[:])
	}
	return p
}

func expected(root string) receipt {
	h := sha256.New()
	for i := 0; i*chunkBytes < fixtureBytes; i++ {
		_, _ = h.Write(sample(root, i))
	}
	return receipt{1, root, fixtureBytes, hex.EncodeToString(h.Sum(nil))}
}

// Never overwrite a receipt or one-use intent, even after a process failure.
func exclusiveFile(name string, value any) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(value)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil && runtime.GOOS != "windows" {
		d, e := os.Open(filepath.Dir(name))
		if e != nil {
			return e
		}
		err = errors.Join(d.Sync(), d.Close())
	}
	return err
}

func readReceipt(state, root string) (receipt, error) {
	var r receipt
	f, err := os.Open(filepath.Join(state, "receipt.json"))
	if err != nil {
		return r, err
	}
	defer f.Close()
	if json.NewDecoder(io.LimitReader(f, 4096)).Decode(&r) != nil || r != expected(root) {
		return receipt{}, chunkfs.ErrInvalid
	}
	return r, nil
}

func key(block int) string { return fmt.Sprintf("chunkfs/v111/part-%02d.bin", block) }

// A resume first independently verifies ALL existing fixture blocks.
// The caller has already refused any pending SDK session/final intent.
// Only missing paths are then offered to the SDK's create-only uploader.
func prepareSource(ctx context.Context, store chunkfs.Store, root string, resume bool) error {
	missing := make([]int, 0, 10)
	for i := 0; i*chunkBytes < fixtureBytes; i++ {
		if resume {
			got, err := store.Get(ctx, key(i))
			if err == nil {
				if !bytes.Equal(got, sample(root, i)) {
					return chunkfs.ErrCorrupt
				}
				fmt.Printf("V112_EXISTING_SOURCE_BLOCK_VERIFIED index=%d\n", i)
				continue
			}
			if !sdk.IsStatus(err, 404) {
				return err
			}
		}
		missing = append(missing, i)
	}
	for _, i := range missing {
		p := sample(root, i)
		fmt.Printf("V111_LIVE_SOURCE_UPLOAD_STARTED index=%d bytes=%d\n", i, len(p))
		if err := store.PutOnce(ctx, key(i), p); err != nil {
			return err
		}
		got, err := store.Get(ctx, key(i))
		if err != nil {
			return err
		}
		if !bytes.Equal(got, p) {
			return chunkfs.ErrCorrupt
		}
		fmt.Printf("V111_LIVE_SOURCE_BLOCK_VERIFIED index=%d bytes=%d\n", i, len(p))
	}
	fmt.Printf("V111_LIVE_SOURCE_PREPARED_PASS bytes=%d chunks=10\n", fixtureBytes)
	return nil
}

// A sequential source holds one verified cloud chunk, independently of
// file size. No cloud GET is made once the prepared spool is uploaded.
type source struct {
	ctx     context.Context
	store   chunkfs.Store
	root    string
	block   int
	pending []byte
}

func (s *source) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	if len(s.pending) == 0 {
		want := sample(s.root, s.block)
		if len(want) == 0 {
			return 0, io.EOF
		}
		got, err := s.store.Get(s.ctx, key(s.block))
		if err != nil {
			return 0, err
		}
		if !bytes.Equal(got, want) {
			return 0, chunkfs.ErrCorrupt
		}
		s.pending = got
		s.block++
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}
func (s *source) Close() error { s.pending = nil; return nil }

func verify(ctx context.Context, c cloud, root string) error {
	r, err := c.OpenFinal(ctx, finalName)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.CopyBuffer(h, io.LimitReader(r, fixtureBytes+1), make([]byte, 128<<10))
	err = errors.Join(err, r.Close())
	if err != nil {
		return err
	}
	if n != fixtureBytes || hex.EncodeToString(h.Sum(nil)) != expected(root).SHA256 {
		return chunkfs.ErrCorrupt
	}
	for _, at := range []int64{chunkBytes - 512, 4*chunkBytes + 123, fixtureBytes - 99} {
		length := 1024
		if at+int64(length) > fixtureBytes {
			length = fixtureBytes - int(at)
		}
		buf := make([]byte, length)
		n, err := c.ReadFinalAt(ctx, finalName, buf, at)
		if err != nil || n != len(buf) {
			return chunkfs.ErrCorrupt
		}
		for i, b := range buf {
			off := int(at) + i
			if b != sampleByte(root, off) {
				return chunkfs.ErrCorrupt
			}
		}
	}
	fmt.Printf("V111_LIVE_SPOOLED_FINAL_SHA256_RANGE_PASS bytes=%d\n", n)
	return nil
}

func sampleByte(root string, off int) byte {
	block, within := off/chunkBytes, off%chunkBytes
	h := sha256.Sum256([]byte(fmt.Sprintf("v111:%s:%d:%d", root, block, within/32*32)))
	return h[within%32]
}

func publish(ctx context.Context, c cloud, state, root string) error {
	if _, err := readReceipt(state, root); err != nil {
		return err
	}
	intent := filepath.Join(state, "final-intent.json")
	if _, err := os.Lstat(intent); !errors.Is(err, os.ErrNotExist) {
		return chunkfs.ErrPending
	}
	f, clean, err := chunkfs.SpoolFinalBody(ctx, &source{ctx: ctx, store: c, root: root}, state, fixtureBytes, expected(root).SHA256)
	if err != nil {
		return err
	}
	defer clean()
	fmt.Printf("V111_REMOTE_SOURCE_SPOOLED_BEFORE_POST_PASS bytes=%d\n", fixtureBytes)
	if err = exclusiveFile(intent, expected(root)); err != nil {
		return err
	}
	if err = c.PutStreamOnce(ctx, finalName, fixtureBytes, f); err != nil {
		return err
	}
	if pos, err := f.Seek(0, io.SeekCurrent); err != nil || pos != fixtureBytes {
		return chunkfs.ErrCorrupt
	}
	return verify(ctx, c, root)
}

// inspect never constructs a writer, clears a marker or retries a POST.
func inspect(ctx context.Context, c *chunkfs.NetworkStore, state, root string) error {
	pending, err := sdk.ListSandboxPendingUploads(root, filepath.Join(state, "sdk-journal"))
	if err != nil {
		return err
	}
	for _, p := range pending {
		fmt.Printf("V111_PENDING_UPLOAD expected_bytes=%d source_fully_read=%t\n", p.ExpectedSize, p.SourceSHA256 != "")
	}
	present := 0
	for i := 0; i*chunkBytes < fixtureBytes; i++ {
		fmt.Printf("V112_READONLY_SOURCE_BLOCK_CHECK index=%d\n", i)
		exists, err := c.ChunkExists(ctx, key(i))
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		got, err := c.Get(ctx, key(i))
		if err != nil {
			return err
		}
		if !bytes.Equal(got, sample(root, i)) {
			return chunkfs.ErrCorrupt
		}
		present++
		fmt.Printf("V112_READONLY_SOURCE_BLOCK_VERIFIED index=%d\n", i)
	}
	final := false
	if _, err = c.FinalSize(ctx, finalName); err == nil {
		if err = verify(ctx, c, root); err != nil {
			return err
		}
		final = true
	} else if !sdk.IsStatus(err, 404) {
		return err
	}
	fmt.Printf("V111_LIVE_READONLY_INVENTORY_PASS verified_chunks=%d expected_chunks=10 final_verified=%t pending_uploads=%d\n", present, final, len(pending))
	return nil
}

func run() error {
	action := flag.String("action", "preflight", "preflight, health, setup, prepare, resume, publish, verify, inspect (no deletion)")
	root := flag.String("root", "", "new unique /_go_sberdisk_rwtest_v<3 digits>_<16 hex> sandbox")
	state := flag.String("state", "", "private absolute canary state directory")
	token := flag.String("token-file", "", "existing private credential file, never printed")
	approve := flag.Bool("approve-write", false, "explicit bounded sandbox write approval")
	flag.Parse()
	if !scopePattern.MatchString(*root) || !filepath.IsAbs(*state) || !filepath.IsAbs(*token) {
		return chunkfs.ErrInvalid
	}
	if *action != "preflight" && *action != "health" && *action != "setup" && *action != "prepare" && *action != "resume" && *action != "publish" && *action != "verify" && *action != "inspect" {
		return chunkfs.ErrInvalid
	}
	if (*action == "setup" || *action == "prepare" || *action == "resume" || *action == "publish") && !*approve {
		return errors.New("write_approval_missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	c, err := sdk.New(auth.FileSource{Path: *token})
	if err != nil {
		return err
	}
	if err = c.ProfileReachable(ctx); err != nil {
		return err
	}
	fmt.Println("V111_LIVE_AUTH_TLS_VERIFIED_PASS")
	if *action == "health" {
		p, err := c.ProbeUpload(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("V112_READONLY_UPLOAD_PROBE http=%d protocol=%s verified_tls=%t\n", p.StatusCode, p.Protocol, p.TLSVerified)
		return nil
	}
	if *action == "preflight" {
		return nil
	}
	if *action == "prepare" || *action == "setup" {
		// Failing/reusing local state cannot trigger another cloud mutation.
		if err = os.Mkdir(*state, 0700); err != nil {
			return err
		}
		if err = exclusiveFile(filepath.Join(*state, "receipt.json"), expected(*root)); err != nil {
			return err
		}
		if err = os.Mkdir(filepath.Join(*state, "sdk-journal"), 0700); err != nil {
			return err
		}
	} else {
		if _, err = readReceipt(*state, *root); err != nil {
			return err
		}
	}
	if *action == "resume" {
		if _, err := os.Lstat(filepath.Join(*state, "final-intent.json")); !errors.Is(err, os.ErrNotExist) {
			return chunkfs.ErrPending
		}
	}
	var writer *sdk.SandboxWriter
	if *action == "setup" || *action == "prepare" || *action == "resume" || *action == "publish" {
		pending, e := sdk.ListSandboxPendingUploads(*root, filepath.Join(*state, "sdk-journal"))
		if e != nil {
			return e
		}
		if len(pending) != 0 {
			return sdk.ErrSandboxUploadOutcomeUncertain
		}
		writer, err = sdk.NewSandboxWriterWithJournal(c, *root, filepath.Join(*state, "sdk-journal"))
		if err != nil {
			return err
		}
	}
	adapter, err := chunkfs.NewSberDiskAdapter(c, writer, *root, chunkBytes, fixtureBytes)
	if err != nil {
		return err
	}
	budget, err := chunkfs.NewNetworkBudget(4, 8<<20)
	if err != nil {
		return err
	}
	store, err := chunkfs.NewNetworkStore(adapter, budget, chunkBytes)
	if err != nil {
		return err
	}
	switch *action {
	case "setup", "prepare":
		fmt.Println("V111_SANDBOX_CREATE_STARTED")
		if _, err = writer.CreateSandboxRoot(ctx); err != nil {
			return err
		}
		for _, dir := range []string{"chunkfs", "chunkfs/v111", "final", "final/v111"} {
			fmt.Println("V111_SANDBOX_SUBDIRECTORY_PREFLIGHT")
			if err = writer.EnsureDirectory(ctx, *root+"/"+dir); err != nil {
				return err
			}
		}
		if *action == "setup" {
			fmt.Println("V112_LIVE_DISPOSABLE_ROOT_SETUP_PASS")
			return nil
		}
		return prepareSource(ctx, store, *root, false)
	case "resume":
		return prepareSource(ctx, store, *root, true)
	case "publish":
		return publish(ctx, store, *state, *root)
	case "verify":
		return verify(ctx, store, *root)
	case "inspect":
		return inspect(ctx, store, *state, *root)
	}
	return nil
}

// Retain both uncertainty and HTTP status, without exposing transport URLs.
func classify(err error) string {
	class := "operation_failed_state_retained"
	if errors.Is(err, chunkfs.ErrPending) || errors.Is(err, sdk.ErrSandboxUploadOutcomeUncertain) {
		class = "uncertain_upload_no_retry"
	}
	if errors.Is(err, chunkfs.ErrCorrupt) {
		class = "integrity_check_failed"
	}
	var api *sdk.APIError
	if errors.As(err, &api) {
		class += fmt.Sprintf("_http_%d", api.StatusCode)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		class += "_deadline"
	}
	var transport *sdk.UploadTransportError
	if errors.As(err, &transport) {
		class += "_stage_" + transport.Stage + "_cause_" + transport.Kind
	}
	var protocol *sdk.UploadProtocolError
	if errors.As(err, &protocol) {
		class += "_stage_" + protocol.Stage + "_cause_" + protocol.Kind
	}
	if transport == nil && protocol == nil {
		if kind := sdk.TransportFailureKind(err); kind != "transport" && kind != "deadline" {
			class += "_cause_" + kind
		}
	}
	return class
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "V111_LIVE_FAILED", classify(err))
		os.Exit(1)
	}
}
