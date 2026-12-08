package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func runTrash(parent context.Context, args []string) error {
	if len(args) == 0 || args[0] != "purge-recover" && args[0] != "purge-inspect" {
		return errors.New("use: trash purge-inspect|purge-recover")
	}
	action := args[0]
	fs := flag.NewFlagSet("trash "+action, flag.ContinueOnError)
	tokenFile := fs.String("token-file", os.Getenv("SBERDISK_TOKEN_FILE"), "protected credential JSON")
	root := fs.String("sandbox-root", "", "exact dedicated disposable SberDisk sandbox")
	journal := fs.String("journal-dir", "", "private SDK journal directory for this sandbox")
	state := fs.String("state-dir", "", "existing private cumulative transfer-ledger directory")
	target := fs.String("target", "", "exact cloud path of the soft-deleted owned object")
	id := fs.Int64("id", 0, "exact provider ID of that object")
	size := fs.Int64("size", 0, "exact provider size in bytes")
	maximumBytes := fs.Int64("maximum-bytes", 0, "exact existing cumulative ledger ceiling; never reset or increase here")
	ledgerSHA := fs.String("expected-ledger-sha256", "", "exact current ledger SHA-256 pin")
	timeout := fs.Duration("timeout", 2*time.Minute, "maximum duration for this GET-only reconciliation")
	confirmQuiesced := fs.Bool("confirm-owner-quiesced", false, "confirm the original mutating process and request have terminated and this namespace is exclusively owned")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 || action == "purge-recover" && !*confirmQuiesced {
		return errors.New("purge recovery requires exclusive ownership confirmation and no positional arguments")
	}
	if *tokenFile == "" || !filepath.IsAbs(*tokenFile) || *journal == "" || !filepath.IsAbs(*journal) ||
		*state == "" || !filepath.IsAbs(*state) || *maximumBytes < 4096 || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(*ledgerSHA) ||
		!strings.HasPrefix(*root, "/_go_sberdisk_rwtest_") || path.Clean(*root) != *root || path.Dir(*root) != "/" ||
		*target == "" || path.Clean(*target) != *target || !strings.HasPrefix(*target, *root+"/") || *id <= 0 || *size <= 0 ||
		*timeout <= 0 || *timeout > 15*time.Minute {
		return errors.New("invalid exact sandbox, target, ID, size, credential, journal, or timeout")
	}
	ledgerPath := filepath.Join(*state, "transfer-budget.json")
	ledgerInfo, err := os.Lstat(ledgerPath)
	if err != nil || !ledgerInfo.Mode().IsRegular() || ledgerInfo.Mode().Perm()&0077 != 0 || ledgerInfo.Size() > 4096 {
		return errors.New("cumulative transfer ledger is missing or not private")
	}
	ledger, err := os.ReadFile(ledgerPath)
	if err != nil {
		return errors.New("cumulative transfer ledger cannot be read")
	}
	ledgerDigest := sha256.Sum256(ledger)
	if hex.EncodeToString(ledgerDigest[:]) != *ledgerSHA {
		return errors.New("cumulative transfer ledger SHA-256 differs from reviewed pin")
	}
	client, err := sberdisk.NewReadOnly(auth.FileSource{Path: *tokenFile})
	if err != nil {
		return errors.New("cannot initialize verified-TLS read-only client")
	}
	adapter, err := chunkfs.NewSberDiskAdapter(client, nil, *root, 2<<20, chunkfs.DefaultLiveObjectMax)
	if err != nil {
		return errors.New("cannot bind read-only recovery to exact sandbox")
	}
	budget, err := chunkfs.NewTransferBudget(adapter, *state, *root, *maximumBytes, 2<<20, chunkfs.DefaultLiveObjectMax)
	if err != nil {
		return errors.New("cannot open existing cumulative transfer ledger")
	}
	closed := false
	defer func() {
		if !closed {
			_ = budget.Close()
		}
	}()
	network, err := chunkfs.NewNetworkBudget(1, 64<<10)
	if err != nil {
		return errors.New("cannot create bounded read-only network gate")
	}
	store, err := chunkfs.NewNetworkStore(budget, network, 2<<20)
	if err != nil {
		return errors.New("cannot create bounded recovery store")
	}
	ctx, cancel := context.WithTimeout(parent, *timeout)
	defer cancel()
	key := strings.TrimPrefix(*target, *root+"/")
	var observation sberdisk.PurgeObservation
	if action == "purge-inspect" {
		observation, err = store.InspectOwnedPurge(ctx, key, chunkfs.ObjectIdentity{ID: *id, Size: *size}, *journal)
	} else {
		observation, err = store.RecoverOwnedPurge(ctx, key, chunkfs.ObjectIdentity{ID: *id, Size: *size}, *journal)
	}
	if err != nil {
		return fmt.Errorf("GET-only purge %s not confirmed (%s) absent=%t in_trash=%t active=%t path_reused=%t attempted=%t completed=%t pending=%t; no purge request was sent",
			action, purgeRecoveryErrorClass(err), observation.ExpectedAbsent, observation.ExpectedInTrash,
			observation.ExpectedStillActive, observation.PathReused, observation.AttemptRecorded,
			observation.CompletionRecorded, observation.PendingRecorded)
	}
	if action == "purge-inspect" {
		stats := budget.Stats()
		if err := budget.Close(); err != nil {
			return errors.New("inspection completed but cumulative ledger close failed")
		}
		closed = true
		ledgerAfter, err := os.ReadFile(ledgerPath)
		if err != nil {
			return errors.New("inspection completed but cumulative ledger could not be read back")
		}
		ledgerAfterDigest := sha256.Sum256(ledgerAfter)
		fmt.Printf("SBERDISK_TRASH_PURGE_INSPECT provider_id=%d bytes=%d expected_absent=%t in_trash=%t active=%t path_reused=%t attempted=%t completed=%t pending=%t provider_mutations=0 ledger_sha256=%s reserved_bytes=%d attempted_ops=%d\n",
			*id, *size, observation.ExpectedAbsent, observation.ExpectedInTrash, observation.ExpectedStillActive,
			observation.PathReused, observation.AttemptRecorded, observation.CompletionRecorded,
			observation.PendingRecorded, hex.EncodeToString(ledgerAfterDigest[:]), stats.ReservedBytes, stats.AttemptedOps)
		return nil
	}
	if !observation.ExpectedAbsent || !observation.CompletionRecorded || observation.PendingRecorded ||
		observation.ExpectedStillActive || observation.PathReused {
		return errors.New("GET-only purge recovery returned an inconsistent observation; no purge request was sent")
	}
	stats := budget.Stats()
	if err := budget.Close(); err != nil {
		return errors.New("recovery completed but cumulative ledger close failed")
	}
	closed = true
	ledgerAfter, err := os.ReadFile(ledgerPath)
	if err != nil {
		return errors.New("recovery completed but cumulative ledger could not be read back")
	}
	ledgerAfterDigest := sha256.Sum256(ledgerAfter)
	fmt.Printf("SBERDISK_TRASH_PURGE_GET_RECOVERY_PASS provider_id=%d bytes=%d expected_absent=true completion_receipt=true pending=false provider_mutations=0 ledger_sha256=%s reserved_bytes=%d attempted_ops=%d\n",
		*id, *size, hex.EncodeToString(ledgerAfterDigest[:]), stats.ReservedBytes, stats.AttemptedOps)
	return nil
}

func purgeRecoveryErrorClass(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, sberdisk.ErrSandboxUploadOutcomeUncertain):
		return "outcome_not_proved"
	case errors.Is(err, sberdisk.ErrSandboxObjectChanged):
		return "identity_changed"
	case errors.Is(err, sberdisk.ErrWriteContractUnverified):
		return "ownership_receipt_missing"
	default:
		if kind := sberdisk.TransportFailureKind(err); kind != "other" {
			return "transport_" + kind
		}
		return "provider_observation_failed"
	}
}
