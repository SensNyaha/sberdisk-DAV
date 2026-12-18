package chunkfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// TransferBudget is a fail-closed, durable admission ledger for a bounded
// cloud test. Entries count pessimistically RESERVED application payload
// bytes, not measured wire traffic (HTTP headers, TLS overhead and server
// responses are not included). Reservations are NEVER refunded, including
// after a timeout, unsuccessful request or power loss.
type TransferBudget struct {
	*TransferLedger
	underlying Store
	blockBytes int64
	maxFinal   int64
	readOnly   bool
}

// TransferLedger owns local transfer accounting without a provider client.
type TransferLedger struct {
	mu       sync.Mutex
	dir      string
	lock     *os.File
	ceiling  int64
	state    transferBudgetDisk
	closed   bool
	poisoned bool
}
type transferBudgetDisk struct {
	Version       int
	Scope         string
	MaximumBytes  int64
	ReservedBytes int64
	AttemptedOps  uint64
}
type TransferBudgetStats struct {
	Scope          string
	MaximumBytes   int64
	ReservedBytes  int64
	RemainingBytes int64
	AttemptedOps   uint64
}

const (
	MaxLiveTransferBudget      int64  = 64_000_000_000
	MaxLargeLiveTransferBudget int64  = 256_000_000_000
	MaxLiveTransferOps         uint64 = 50000
	maxTransferBudgetJSONBytes int64  = 4096
)

// LiveTransferBudgetLimit returns the ledger ceiling for the file-size tier.
func LiveTransferBudgetLimit(maxFinal int64) int64 {
	if maxFinal > LargePublicationThreshold && maxFinal <= MaxLivePublicationBytes {
		return MaxLargeLiveTransferBudget
	}
	return MaxLiveTransferBudget
}

func NewTransferBudget(store Store, dir, scope string, maxBytes, blockBytes, maxFinal int64) (*TransferBudget, error) {
	finalCeiling := DefaultLiveObjectMax
	readOnly := false
	if remote, ok := store.(*SberDiskAdapter); ok {
		if remote == nil || remote.SandboxRoot() != scope {
			return nil, ErrInvalid
		}
		readOnly = remote.writer == nil
		if readOnly {
			finalCeiling = MaxLivePublicationBytes
		}
		if remote.publicationJournal != "" {
			finalCeiling = remote.maxFinal
		}
	}
	if store == nil || blockBytes < 4096 ||
		blockBytes > 16<<20 || maxFinal <= 0 || maxFinal > finalCeiling ||
		(maxFinal > LargePublicationThreshold && blockBytes < MinLargePublicationBlockBytes) {
		return nil, ErrInvalid
	}
	ledger, err := openTransferLedger(dir, scope, maxBytes, LiveTransferBudgetLimit(maxFinal), true)
	if err != nil {
		return nil, err
	}
	return &TransferBudget{TransferLedger: ledger, underlying: store, blockBytes: blockBytes, maxFinal: maxFinal, readOnly: readOnly}, nil
}

// OpenExistingTransferLedger takes the live owner's exclusive ledger lock
// for offline maintenance. It requires the original scope and ceiling and
// does not create missing state. The file-size tier bounds any increase.
func OpenExistingTransferLedger(dir, scope string, maxBytes, maxFinal int64) (*TransferLedger, error) {
	if maxFinal <= 0 || maxFinal > MaxLivePublicationBytes {
		return nil, ErrInvalid
	}
	return openTransferLedger(dir, scope, maxBytes, LiveTransferBudgetLimit(maxFinal), false)
}

func openTransferLedger(dir, scope string, maxBytes, ceiling int64, create bool) (*TransferLedger, error) {
	if dir == "" || scope == "" || maxBytes < 4096 || maxBytes > ceiling {
		return nil, ErrInvalid
	}
	flags := os.O_RDWR
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		flags |= os.O_CREATE
	}
	f, err := os.OpenFile(filepath.Join(dir, ".transfer-budget.lock"), flags, 0600)
	if err != nil {
		return nil, err
	}
	if err := lockExclusive(f); err != nil {
		f.Close()
		return nil, err
	}
	b := &TransferLedger{dir: dir, lock: f, ceiling: ceiling}
	content, err := readBoundedDurableJSON(filepath.Join(dir, "transfer-budget.json"), maxTransferBudgetJSONBytes)
	if errors.Is(err, os.ErrNotExist) && create {
		// A previously used live namespace MUST NOT silently reset
		// historical spend if its budget journal was lost or deleted.
		if _, e := os.Stat(filepath.Join(dir, "tree.json")); e == nil {
			b.Close()
			return nil, ErrInvalid
		} else if !errors.Is(e, os.ErrNotExist) {
			b.Close()
			return nil, e
		}
		b.state = transferBudgetDisk{Version: 1, Scope: scope, MaximumBytes: maxBytes}
		err = b.persist(b.state)
	} else if err == nil {
		err = json.Unmarshal(content, &b.state)
		if err == nil && (b.state.Version != 1 || b.state.Scope != scope ||
			b.state.MaximumBytes != maxBytes || b.state.ReservedBytes < 0 ||
			b.state.ReservedBytes > maxBytes || b.state.AttemptedOps > MaxLiveTransferOps) {
			err = ErrInvalid
		}
	}
	if err != nil {
		b.Close()
		return nil, err
	}
	return b, nil
}
func (b *TransferBudget) Underlying() Store {
	if b == nil {
		return nil
	}
	return b.underlying
}
func (b *TransferLedger) journalPath() string { return filepath.Join(b.dir, "transfer-budget.json") }
func (b *TransferLedger) persist(state transferBudgetDisk) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	// Do not persist a ledger that a subsequent boot will refuse to read.
	if int64(len(data)) > maxTransferBudgetJSONBytes {
		return ErrBudget
	}
	f, err := os.CreateTemp(b.dir, ".transfer-budget-next-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(name, b.journalPath()); err != nil {
		return err
	}
	return syncDir(b.dir)
}
func (b *TransferLedger) reserve(ctx context.Context, n int64) error {
	return b.reserveOperations(ctx, n, 1)
}
func (b *TransferLedger) reserveOperations(ctx context.Context, n int64, operations uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// A caller may have been canceled while waiting for another durable
	// reservation. Never admit that request or spend its transfer budget.
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.closed || b.poisoned {
		return ErrPending
	}
	if n < 0 || n > b.state.MaximumBytes || operations == 0 ||
		operations > MaxLiveTransferOps-b.state.AttemptedOps ||
		n > b.state.MaximumBytes-b.state.ReservedBytes {
		return ErrBudget
	}
	next := b.state
	next.ReservedBytes += n
	next.AttemptedOps += operations
	if err := b.persist(next); err != nil {
		b.poisoned = true
		return fmt.Errorf("%w: transfer reservation could not be committed", ErrPending)
	}
	b.state = next
	return nil
}
func (b *TransferLedger) Stats() TransferBudgetStats {
	b.mu.Lock()
	defer b.mu.Unlock()
	return TransferBudgetStats{Scope: b.state.Scope, MaximumBytes: b.state.MaximumBytes,
		ReservedBytes: b.state.ReservedBytes, RemainingBytes: b.state.MaximumBytes - b.state.ReservedBytes,
		AttemptedOps: b.state.AttemptedOps}
}

// CarryForwardSpend imports conservatively reviewed cumulative spend into
// an existing locked ledger (for example, when joining checkpoint forks).
// Only totals may increase; scope and ceiling stay fixed. It does not prove
// an external accounting calculation or make a Store call. The caller must
// bind that calculation to its reviewed evidence and exact old file SHA.
func (b *TransferLedger) CarryForwardSpend(ctx context.Context, expectedSHA string, reservedBytes int64, attemptedOps uint64) error {
	if ctx == nil {
		return ErrInvalid
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.closed || b.poisoned {
		return ErrPending
	}
	if !validDigest(expectedSHA) || reservedBytes < b.state.ReservedBytes || attemptedOps < b.state.AttemptedOps ||
		reservedBytes > b.state.MaximumBytes || attemptedOps > MaxLiveTransferOps ||
		reservedBytes == b.state.ReservedBytes && attemptedOps == b.state.AttemptedOps {
		return ErrInvalid
	}
	if err := b.checkLedgerChangeSHA(expectedSHA); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	next := b.state
	next.ReservedBytes, next.AttemptedOps = reservedBytes, attemptedOps
	if err := b.persist(next); err != nil {
		b.poisoned = true
		return errors.Join(ErrPending, err)
	}
	b.state = next
	return nil
}

// IncreaseLimit changes only the ceiling of an exclusively owned existing
// ledger. The caller supplies the exact reviewed file SHA; spend/attempts are
// never reset or refunded. This performs local IO only, not a cloud request.
func (b *TransferLedger) IncreaseLimit(ctx context.Context, expectedSHA string, maximum int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.poisoned {
		return ErrPending
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(expectedSHA) != 64 || maximum <= b.state.MaximumBytes || maximum > b.ceiling {
		return ErrInvalid
	}
	if err := b.checkLedgerChangeSHA(expectedSHA); err != nil {
		return err
	}
	next := b.state
	next.MaximumBytes = maximum
	if err := b.persist(next); err != nil {
		b.poisoned = true
		return errors.Join(ErrPending, err)
	}
	b.state = next
	return nil
}

// The ledger lock and mu are held by the caller.
func (b *TransferLedger) checkLedgerChangeSHA(expectedSHA string) error {
	st, err := os.Lstat(b.journalPath())
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > maxTransferBudgetJSONBytes {
		return ErrInvalid
	}
	f, err := os.Open(b.journalPath())
	if err != nil {
		return err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) {
		f.Close()
		return ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, maxTransferBudgetJSONBytes+1))
	closed := f.Close()
	if err != nil || closed != nil || int64(len(data)) > maxTransferBudgetJSONBytes {
		return errors.Join(ErrInvalid, err, closed)
	}
	h := sha256.Sum256(data)
	if hex.EncodeToString(h[:]) != expectedSHA {
		return ErrBusy
	}
	var disk transferBudgetDisk
	if json.Unmarshal(data, &disk) != nil || disk != b.state {
		return ErrPending
	}
	return nil
}
func (b *TransferLedger) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	if b.lock == nil {
		return nil
	}
	err := unlock(b.lock)
	e := b.lock.Close()
	b.lock = nil
	if err != nil {
		return err
	}
	return e
}
func (b *TransferBudget) PutOnce(ctx context.Context, key string, p []byte) error {
	if b.readOnly || len(p) == 0 || int64(len(p)) > b.blockBytes {
		return ErrInvalid
	}
	if err := b.reserve(ctx, int64(len(p))); err != nil {
		return errors.Join(errPutNotDispatched, err)
	}
	return b.underlying.PutOnce(ctx, key, p)
}
func (b *TransferBudget) Get(ctx context.Context, key string) ([]byte, error) {
	// The underlying SDK will not allow a chunk longer than the
	// configured logical block size; this is the worst-case payload.
	if err := b.reserve(ctx, b.blockBytes); err != nil {
		return nil, err
	}
	data, err := b.underlying.Get(ctx, key)
	if int64(len(data)) > b.blockBytes {
		return nil, ErrCorrupt
	}
	return data, err
}
func (b *TransferBudget) PutStreamOnce(ctx context.Context, key string, size int64, r io.Reader) error {
	f, ok := b.underlying.(FinalStore)
	if b.readOnly || !ok || size < 0 || size > b.maxFinal {
		return ErrInvalid
	}
	if err := b.reserve(ctx, size); err != nil {
		return errors.Join(errPutNotDispatched, err)
	}
	return f.PutStreamOnce(ctx, key, size, r)
}

type finalSizeReader interface {
	FinalSize(context.Context, string) (int64, error)
}

// FinalSize is an explicit network metadata operation. Preserve the
// durable live request-count guard even when the SDK is nested inside
// the v110 namespace-wide network admission wrapper.
func (b *TransferBudget) FinalSize(ctx context.Context, key string) (int64, error) {
	siz, ok := b.underlying.(finalSizeReader)
	if !ok {
		return 0, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return 0, err
	}
	size, err := siz.FinalSize(ctx, key)
	if err != nil {
		return 0, err
	}
	if size < 0 || size > b.maxFinal {
		return 0, ErrBudget
	}
	return size, nil
}

func (b *TransferBudget) OpenFinal(ctx context.Context, key string) (io.ReadCloser, error) {
	f, ok := b.underlying.(FinalStore)
	if !ok {
		return nil, ErrInvalid
	}
	size := b.maxFinal // conservative fallback for stores without size lookup
	if siz, ok := b.underlying.(finalSizeReader); ok {
		n, err := siz.FinalSize(ctx, key)
		if err != nil {
			return nil, err
		}
		if n < 0 || n > b.maxFinal {
			return nil, ErrBudget
		}
		size = n
	}
	if err := b.reserve(ctx, size); err != nil {
		return nil, err
	}
	return f.OpenFinal(ctx, key)
}
func (b *TransferBudget) ReadFinalAt(ctx context.Context, key string, p []byte, offset int64) (int, error) {
	f, ok := b.underlying.(FinalStore)
	if !ok || int64(len(p)) > b.maxFinal {
		return 0, ErrInvalid
	}
	if err := b.reserve(ctx, int64(len(p))); err != nil {
		return 0, err
	}
	return f.ReadFinalAt(ctx, key, p, offset)
}
func (b *TransferBudget) DeleteChunk(ctx context.Context, key string) error {
	f, ok := b.underlying.(GCStore)
	if b.readOnly || !ok {
		return ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return err
	}
	return f.DeleteChunk(ctx, key)
}

func (b *TransferBudget) CheckGCReady(ctx context.Context) error {
	if b.readOnly {
		return ErrInvalid
	}
	return checkGCReady(ctx, b.underlying)
}
func (b *TransferBudget) ChunkExists(ctx context.Context, key string) (bool, error) {
	f, ok := b.underlying.(GCStore)
	if !ok {
		return false, ErrInvalid
	}
	if err := b.reserve(ctx, 0); err != nil {
		return false, err
	}
	return f.ChunkExists(ctx, key)
}

var _ Store = (*TransferBudget)(nil)
var _ FinalStore = (*TransferBudget)(nil)
var _ GCStore = (*TransferBudget)(nil)
