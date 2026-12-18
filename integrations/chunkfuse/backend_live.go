//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// This experimental backend is intentionally disabled unless an operator
// supplies every required explicit test-sandbox guard. All real requests
// use the existing pinned official SDK with TLS verification ON.
type liveConfig struct {
	State              string
	Mountpoint         string
	SandboxRoot        string
	TokenFile          string
	JournalDir         string
	Action             string
	ApproveWrites      bool
	ReadOnly           bool
	ApproveDeletes     bool
	ApproveChunkDelete bool
	ApprovePurge       bool
	OwnerPurge         bool // set only after the CLI validated an exact owner-purge policy
	Publication        bool // selected from the durable namespace layout, never implicit migration
	MaxFinalBytes      int64
	BlockBytes         int64
	MaxTransferBytes   int64
}

func privateFile(p string) (os.FileInfo, error) {
	if p == "" || !filepath.IsAbs(p) {
		return nil, errors.New("private file must have an absolute path")
	}
	st, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("private file must be regular and mode 0600")
	}
	if st.Size() <= 0 || st.Size() > 16<<10 {
		return nil, errors.New("credential file size rejected")
	}
	return st, nil
}
func privateDir(p string) error {
	if p == "" || !filepath.IsAbs(p) {
		return errors.New("private directory needs absolute path")
	}
	st, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
		return errors.New("private directory must be a real directory mode 0700")
	}
	return nil
}
func containedPath(p, ancestor string) bool {
	rel, err := filepath.Rel(ancestor, p)
	return err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
}

func (c liveConfig) uploads() bool {
	return c.Action == "mount" || c.Action == "finalize" || c.Action == "finalize-batch" || c.Action == "canary-write" || c.Action == "canary-resume"
}
func (c liveConfig) deletes() bool {
	return c.Action == "cleanup" || c.Action == "canary-cleanup" || c.Action == "execute-completion-gc" || c.Action == "resume-completion-gc"
}
func (c liveConfig) purges() bool {
	return c.Action == "execute-completion-purge" || c.Action == "resume-completion-purge"
}
func (c liveConfig) needsWriter() bool {
	return !c.ReadOnly && (c.uploads() || c.deletes() || c.purges())
}
func validateLiveConfig(c liveConfig) error {
	if c.OwnerPurge && (c.Action != "mount" || c.ReadOnly || !c.ApproveWrites || !c.ApproveDeletes || !c.ApprovePurge) {
		return errors.New("owner purge mount requires explicit write, live-cleanup and permanent-purge authority")
	}
	if c.Action == "plan-completion-purge" || c.Action == "recover-completion-purge" {
		if c.ReadOnly || c.ApproveWrites || c.ApproveDeletes || c.ApproveChunkDelete || c.ApprovePurge {
			return errors.New("GET-only purge roles forbid all mutation approvals")
		}
	}
	if c.purges() && (!c.ApprovePurge || !c.ApproveDeletes || c.ApproveWrites || c.ApproveChunkDelete || c.ReadOnly) {
		return errors.New("permanent purge requires separate purge/live-cleanup consent and forbids upload/chunk-delete options")
	}
	if c.ApprovePurge && !c.purges() && !c.OwnerPurge {
		return errors.New("purge consent cannot authorize another action")
	}
	if c.Action == "plan-completion-gc" && (c.ReadOnly || c.ApproveWrites || c.ApproveDeletes || c.ApproveChunkDelete) {
		return errors.New("GC review forbids mutation approvals and mount-only options")
	}
	if (c.Action == "recover-completion-gc" || c.Action == "review-interrupted-completion-gc") && (c.ReadOnly || c.ApproveWrites || c.ApproveDeletes || c.ApproveChunkDelete || c.ApprovePurge) {
		return errors.New("GET-only GC recovery/review forbids mutation approvals")
	}
	if c.ReadOnly && (c.Action != "mount" || c.ApproveWrites || c.ApproveDeletes || c.ApproveChunkDelete) {
		return errors.New("read-only mount cannot be combined with mutation actions or approvals")
	}
	finalCeiling := chunkfs.DefaultLiveObjectMax
	if c.Publication || c.ReadOnly {
		finalCeiling = chunkfs.MaxLivePublicationBytes
	}
	if c.MaxFinalBytes < 4096 || c.MaxFinalBytes > finalCeiling {
		return fmt.Errorf("maximum test file must be between 4096 and %d bytes for this layout", finalCeiling)
	}
	if c.BlockBytes != 0 && (c.BlockBytes < 4096 || c.BlockBytes > 16<<20 || c.BlockBytes&(c.BlockBytes-1) != 0) {
		return errors.New("cloud immutable block size invalid")
	}
	if c.MaxFinalBytes > chunkfs.LargePublicationThreshold && c.BlockBytes < chunkfs.MinLargePublicationBlockBytes {
		return fmt.Errorf("maximum test file above %d bytes requires explicit blocks of at least %d bytes",
			chunkfs.LargePublicationThreshold, chunkfs.MinLargePublicationBlockBytes)
	}
	transferCeiling := chunkfs.LiveTransferBudgetLimit(c.MaxFinalBytes)
	if c.MaxTransferBytes != 0 && (c.MaxTransferBytes < 4096 || c.MaxTransferBytes > transferCeiling) {
		return fmt.Errorf("cloud payload admission budget must be <=%d bytes", transferCeiling)
	}
	if c.Action != "mount" && c.Action != "finalize" && c.Action != "finalize-batch" && c.Action != "cleanup" &&
		c.Action != "recover-final" && c.Action != "recover-cleanup" && c.Action != "preflight" && c.Action != recoverAcknowledgedBlock &&
		c.Action != "plan-completion-gc" &&
		c.Action != "execute-completion-gc" && c.Action != "resume-completion-gc" && c.Action != "recover-completion-gc" && c.Action != "review-interrupted-completion-gc" &&
		c.Action != "plan-completion-purge" && c.Action != "execute-completion-purge" && c.Action != "recover-completion-purge" && c.Action != "resume-completion-purge" &&
		c.Action != "canary-write" && c.Action != "canary-check" && c.Action != "canary-cleanup" &&
		c.Action != "canary-recover-final" && c.Action != "canary-recover-cleanup" &&
		c.Action != "canary-recover-block" && c.Action != "canary-resume" {
		return errors.New("live action unsupported")
	}
	if err := validateLiveSandboxRoot(c.SandboxRoot); err != nil {
		return err
	}
	if c.uploads() {
		if !c.ApproveWrites && !c.ReadOnly {
			return errors.New("cloud writes require -approve-live-writes")
		}
	}
	if c.deletes() && !c.ApproveDeletes {
		return errors.New("cloud chunk deletion requires -approve-live-cleanup")
	}
	if c.deletes() && !c.ApproveChunkDelete {
		return errors.New("chunk GC also requires -approve-chunk-delete")
	}
	if err := privateDir(c.State); err != nil {
		return fmt.Errorf("private state: %w", err)
	}
	if err := privateDir(c.JournalDir); err != nil {
		return fmt.Errorf("SDK journal: %w", err)
	}
	if _, err := privateFile(c.TokenFile); err != nil {
		return fmt.Errorf("private token file: %w", err)
	}
	if containedPath(c.State, c.JournalDir) || containedPath(c.JournalDir, c.State) ||
		containedPath(c.TokenFile, c.State) || containedPath(c.TokenFile, c.JournalDir) {
		return errors.New("token, state, and journal must be separate private directories")
	}
	if c.Action == "mount" {
		if c.Mountpoint == "" || !filepath.IsAbs(c.Mountpoint) ||
			containedPath(c.Mountpoint, c.State) || containedPath(c.Mountpoint, c.JournalDir) {
			return errors.New("invalid live mountpoint")
		}
	}
	return nil
}

func validateLiveSandboxRoot(root string) error {
	if path.Clean(root) != root || path.Dir(root) != "/" {
		return errors.New("unique root-level sandbox required")
	}
	name := path.Base(root)
	prefix := "_go_sberdisk_rwtest_"
	if !strings.HasPrefix(name, prefix) || len(name) < len(prefix)+8 || len(name) > 100 {
		return errors.New("invalid sandbox name length or prefix")
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return errors.New("invalid sandbox name characters")
		}
	}
	return nil
}

type privateJSONCredentials struct{ path string }

func (s privateJSONCredentials) Credentials(ctx context.Context) (sdk.Credentials, error) {
	if err := ctx.Err(); err != nil {
		return sdk.Credentials{}, err
	}
	if _, err := privateFile(s.path); err != nil {
		return sdk.Credentials{}, errors.New("invalid private credential file")
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return sdk.Credentials{}, errors.New("cannot read private credentials")
	}
	var c sdk.Credentials
	if json.Unmarshal(data, &c) != nil {
		return sdk.Credentials{}, errors.New("invalid private credential JSON")
	}
	c.Authorization = strings.TrimSpace(c.Authorization)
	if c.Authorization == "" || strings.ContainsAny(c.Authorization, "\x00\r\n \t") {
		return sdk.Credentials{}, errors.New("invalid local authorization value")
	}
	return c, nil
}
func newLiveStore(ctx context.Context, c liveConfig) (*chunkfs.SberDiskAdapter, error) {
	if err := validateLiveConfig(c); err != nil {
		return nil, err
	}
	// Never direct real credentials at test-loopback or private DNS
	// destinations, even if an earlier SDK mock changed /etc/hosts.
	if err := validateCloudDNS(ctx); err != nil {
		return nil, err
	}
	source := privateJSONCredentials{path: c.TokenFile}
	newClient := sdk.NewReadOnly
	needsWriter := c.needsWriter()
	if needsWriter {
		newClient = sdk.New
	}
	client, err := newClient(source) // default secure TLS; HTTPS hosts hard-pinned
	if err != nil {
		return nil, err
	}
	var writer *sdk.SandboxWriter
	// For read-only reconciliation, no mutation-capable SDK writer exists.
	if needsWriter {
		writer, err = sdk.NewSandboxWriterWithJournal(client, c.SandboxRoot, c.JournalDir)
		if err != nil {
			return nil, err
		}
	}
	block := c.BlockBytes
	if block == 0 {
		block = 256 << 10
	}
	var store *chunkfs.SberDiskAdapter
	if c.Publication {
		store, err = chunkfs.NewSberDiskPublicationAdapter(client, writer, c.SandboxRoot, c.JournalDir, block, c.MaxFinalBytes)
	} else {
		store, err = chunkfs.NewSberDiskAdapter(client, writer, c.SandboxRoot, block, c.MaxFinalBytes)
	}
	if err != nil {
		return nil, err
	}
	// Fail closed if the unique operator test root is absent/not a directory.
	// The code NEVER creates the root implicitly, and doesn't upload anything
	// until the following authenticated GET confirms its existence.
	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	entry, err := client.Find(checkCtx, c.SandboxRoot)
	if err != nil {
		var apiErr *sdk.APIError
		if errors.As(err, &apiErr) {
			// Return status ONLY; cloud paths or URLs can be sensitive.
			return nil, fmt.Errorf("sandbox root verification returned HTTP %d", apiErr.StatusCode)
		}
		return nil, errors.New("cannot verify the exact cloud sandbox root")
	}
	if !entry.IsFolder {
		return nil, errors.New("selected sandbox root is not a directory")
	}
	return store, nil
}
