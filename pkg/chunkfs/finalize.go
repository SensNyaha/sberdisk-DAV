package chunkfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// FinalStore accepts a full file as a STREAM with a known exact length,
// never a whole-object byte slice. It can independently read back the final
// object and serve POSIX ranges after old chunks have been collected.
type FinalStore interface {
	PutStreamOnce(context.Context, string, int64, io.Reader) error
	OpenFinal(context.Context, string) (io.ReadCloser, error)
	ReadFinalAt(context.Context, string, []byte, int64) (int, error)
}

// GCStore is separately gated and only used after independently verified
// publication. The sandbox SDK records exact ownership before soft-delete.
type GCStore interface {
	DeleteChunk(context.Context, string) error
	ChunkExists(context.Context, string) (bool, error)
}

// GCPresentSourceRetainer is implemented by reviewed owner stores that can
// durably record an uncertain source as intentionally retained after an
// independent check proves that it is still active. The owner record must be
// saved before Volume clears its pending GCKey.
type GCPresentSourceRetainer interface {
	RetainPresentGCSource(context.Context, string) error
	IsRetainedGCSource(string) bool
}

// GCPreflight admits source cleanup before any pruning state is persisted.
// Network-backed stores can retain uncertainty outside the Volume journal.
type GCPreflight interface{ CheckGCReady(context.Context) error }

// GCDeletePreflight lets a reviewed GC store stop at a source boundary
// before the Volume persists a delete intent.
type GCDeletePreflight interface{ CheckGCDeleteReady(context.Context) error }

func checkGCReady(ctx context.Context, store Store) error {
	if ctx == nil {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if gate, ok := store.(GCPreflight); ok {
		return gate.CheckGCReady(ctx)
	}
	return nil
}

type FinalRecord struct {
	Key      string
	SHA256   string
	Size     int64
	Verified bool
	Pruning  bool
	GCDone   bool
	GCKey    string
}

func (v *Volume) FinalState() (FinalRecord, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.m.Final == nil {
		return FinalRecord{}, false
	}
	return *v.m.Final, true
}

var errFinalReadInterrupted = errors.New("final read interrupted")

// ErrGCFinalVerification and ErrGCSourceReconciliation identify the two
// read-only phases of recovering an uncertain source removal. They retain
// their causes so callers can report a fixed, privacy-safe phase without
// guessing from provider error text.
var (
	ErrGCFinalVerification        = errors.New("GC recovery final verification")
	ErrGCSourceReconciliation     = errors.New("GC recovery source reconciliation")
	ErrGCSourceRemovalUnconfirmed = errors.New("GC recovery source removal unconfirmed")
)

// ErrFinalSourceVerification marks an error while hashing the complete source before the final intent.
var ErrFinalSourceVerification = errors.New("verify final source")

// ErrFinalBodyPreparation marks an error while buffering the upload body before the final intent.
var ErrFinalBodyPreparation = errors.New("prepare final upload body")

func finalReadEOF(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func (v *Volume) verifyFinal(ctx context.Context, rec FinalRecord) error {
	if v.finalStore == nil {
		return ErrInvalid
	}
	reader, err := v.openFinal(ctx, rec)
	if err != nil {
		if finalReadEOF(err) {
			err = errors.Join(errFinalReadInterrupted, err)
		}
		return fmt.Errorf("%w: final read unavailable: %w", ErrPending, err)
	}
	return verifyFinalStream(rec, reader)
}

func verifyFinalStream(rec FinalRecord, reader io.ReadCloser) error {
	h := sha256.New()
	count, err := io.CopyBuffer(h, io.LimitReader(reader, rec.Size), make([]byte, 256<<10))
	var oversized bool
	if err == nil && count == rec.Size {
		var excess [1]byte
		n, endErr := io.ReadFull(reader, excess[:])
		oversized = n != 0
		if endErr != io.EOF {
			err = endErr
		}
	}
	closeErr := reader.Close()
	if err != nil {
		if closeErr == nil && finalReadEOF(err) {
			err = errors.Join(errFinalReadInterrupted, err)
		} else if closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		return fmt.Errorf("%w: final read failed: %w", ErrPending, err)
	}
	if oversized || count != rec.Size || hex.EncodeToString(h.Sum(nil)) != rec.SHA256 {
		return ErrCorrupt
	}
	return closeErr
}

func (v *Volume) verifyFinalBeforePruning(ctx context.Context, rec FinalRecord) error {
	err := v.verifyFinal(ctx, rec)
	transportReadFailure := retryableFinalReadTransport(err)
	if !errors.Is(err, errFinalReadInterrupted) && !transportReadFailure {
		return err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return errors.Join(err, ctxErr)
	}
	// Reopen from byte zero through the same store and its transfer budget.
	// Pruning changes and delete intents follow a successful full read.
	if retryErr := v.verifyFinal(ctx, rec); retryErr != nil {
		return errors.Join(err, retryErr)
	}
	return nil
}

func retryableFinalReadTransport(err error) bool {
	if err == nil || errors.Is(err, ErrCorrupt) || errors.Is(err, ErrInvalid) || errors.Is(err, ErrBudget) {
		return false
	}
	if !errors.Is(err, ErrPending) && !errors.Is(err, errPublishedIdentityRead) {
		return false
	}
	var api *sdk.APIError
	if errors.As(err, &api) {
		return api.StatusCode == 429 || api.StatusCode >= 500 && api.StatusCode <= 599
	}
	// Close may include a fresh provider identity GET, tagged by
	// errPublishedIdentityRead. Only that error or the existing ErrPending
	// read path can use a GET-only reopen under the same budget.
	return sdk.TransportFailureKind(err) == "transport"
}
func digestStream(ctx context.Context, r io.Reader) (int64, string, error) {
	h := sha256.New()
	n, err := io.CopyBuffer(h, &contextReader{ctx: ctx, reader: r}, make([]byte, 256<<10))
	return n, hex.EncodeToString(h.Sum(nil)), err
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
func validFinalKey(key, id string) bool {
	return strings.HasPrefix(key, "final/"+id+"/") && len(key) < 256 &&
		!strings.Contains(key, "..") && !strings.ContainsAny(key, "\\\x00\r\n")
}

func (v *Volume) finalSourceLocked(ctx context.Context, store Store, parallel bool) (io.ReadCloser, error) {
	if parallel {
		if len(v.m.Records) != 0 {
			snapshot := snapshotBlocks(v.m.Blocks, v.m.Records, v.stage)
			snapshot.retrySignedTimeout = true
			return newParallelBlockStream(ctx, store, snapshot, v.m.Size, v.m.BlockBytes)
		}
		return newParallelFinalSource(ctx, store, v.m.Blocks, v.m.Size, v.m.BlockBytes)
	}
	snapshot := snapshotBlocks(v.m.Blocks, nil, "")
	snapshot.retrySignedTimeout = true
	source := v.snapshotStreamLocked(ctx, snapshot)
	source.store = store
	return source, nil
}

// Finalize requires an explicit trusted final byte count and SHA256 obtained
// independently of the cloud. It creates one durable intent before Put.
// A lost server response is NEVER automatically retried.
func (v *Volume) Finalize(ctx context.Context, key string, size int64, expectedSHA string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return io.ErrClosedPipe
	}
	if v.poisoned || v.m.Pending != nil {
		return ErrPending
	}
	if v.m.Final != nil {
		f := v.m.Final
		if f.Key == key && f.Size == size && f.SHA256 == expectedSHA && f.Verified {
			if v.m.PublicationKey != "" {
				return v.finalStore.(PublicationStore).PreflightPublication(ctx, v.publication(*f), true)
			}
			return nil
		}
		return ErrPending
	}
	staged := len(v.m.Records) != 0
	if v.finalStore == nil || !v.acceptsFinalKey(key) || size != v.m.Size ||
		!validDigest(expectedSHA) || staged && v.m.Version != manifestWithStagedPublication {
		return ErrInvalid
	}
	if staged && v.streamReaders != 0 {
		return ErrBusy
	}
	spoolMax := v.spoolBudget.maxFinalSize()
	spoolBody := size > FinalPrefetchBytes && size <= spoolMax
	largeSpool := spoolBody && size > FinalDiskSpoolMaxBytes
	if size > FinalDiskSpoolMaxBytes && !largeSpool && len(v.m.Blocks) != 0 {
		sourceBudget := storeNetworkBudget(v.store)
		if sourceBudget != nil && sourceBudget == storeNetworkBudget(v.finalStore) {
			release, err := sourceBudget.reserveStreamingFinal(ctx)
			if err != nil {
				return err
			}
			defer release()
		}
	}
	if v.m.PublicationKey != "" {
		if err := v.finalStore.(PublicationStore).PreflightPublication(ctx, Publication{VolumeID: v.m.VolumeID, Key: key, Size: size, SHA256: expectedSHA}, false); err != nil {
			return err
		}
	}
	// Fail closed on mount-global RAM admission BEFORE any cloud source
	// GET or durable final upload intent. The same reservation covers
	// the hash prepass, buffered producer and multipart completion.
	releaseRAM, ramErr := v.finalRAMBudget.reserve(v.finalRAMBytesLocked(staged))
	if ramErr != nil {
		return ramErr
	}
	defer releaseRAM()
	limitedStore := finalReadLimitedStore{Store: v.store, budget: v.finalRAMBudget}
	// Every immutable chunk GET in every phase goes through the same
	// namespace-wide permit pool (including the independent digest).
	parallel := size > FinalDiskSpoolMaxBytes && v.m.BlockBytes <= parallelFinalMaxBlockBytes
	// Full verified local assembly is itself the independent digest pass.
	if !largeSpool {
		source, err := v.finalSourceLocked(ctx, limitedStore, parallel)
		if err != nil {
			return err
		}
		count, sha, err := digestStream(ctx, source)
		// Join the read-ahead workers before starting the next source, so both
		// phases can reuse the same fixed finalizer memory reservation.
		if err = errors.Join(err, source.Close()); err != nil {
			return errors.Join(ErrFinalSourceVerification, err)
		}
		if count != size || sha != expectedSHA {
			return ErrCorrupt
		}
	}
	var err error
	intent := FinalRecord{Key: key, Size: size, SHA256: expectedSHA}
	var uploadSource io.Reader
	uploadCtx := ctx
	var consumed func() bool
	var finish func()
	if spoolBody {
		// Use a quota-admitted private scratch inode BEFORE recording the
		// final intent. Large spools are opt-in, not the default.
		// The HTTP body is now independent of remote GET latency.
		release, e := v.spoolBudget.reserve(v.dir, size)
		if e != nil {
			return e
		}
		defer release()
		spoolSource, e := v.finalSourceLocked(ctx, limitedStore, largeSpool && parallel)
		if e != nil {
			return e
		}
		spool, cleanup, e := spoolFinalBody(ctx, spoolSource, v.dir, size, expectedSHA, spoolMax)
		if e != nil {
			return errors.Join(ErrFinalBodyPreparation, e)
		}
		uploadSource = spool
		finish = cleanup
		consumed = func() bool {
			pos, e := spool.Seek(0, io.SeekCurrent)
			return e == nil && pos == size
		}
	} else {
		// Large files retain an 8-MiB multipart prefetch. For cloud
		// blocks up to 4 MiB, an ordered source fetches immutable
		// blocks concurrently within a separate 8-MiB window.
		// A larger block falls back to the existing sequential Stream.
		// Neither path scales its local buffers with torrent size.
		prefetchCtx, prefetchCancel := context.WithCancel(ctx)
		uploadCtx = sdk.WithMultipartSourceCancel(ctx, prefetchCancel)
		remoteSource, err := v.finalSourceLocked(prefetchCtx, limitedStore, parallel)
		if err != nil {
			prefetchCancel()
			return err
		}
		counted := &countedFinalSource{source: remoteSource}
		prefetched, e := NewPrefetchedReader(prefetchCtx, counted, size, FinalPrefetchBytes)
		if e != nil {
			prefetchCancel()
			_ = counted.Close()
			return e
		}
		if e = prefetched.Warm(ctx); e != nil {
			prefetchCancel()
			_ = prefetched.Close()
			return errors.Join(ErrFinalBodyPreparation, e)
		}
		uploadSource = prefetched
		consumed = func() bool { return counted.count.Load() == size }
		finish = func() { prefetchCancel(); _ = prefetched.Close() }
	}
	defer finish()
	// Both strategies prepare and verify the first upload body BEFORE
	// creating a durable one-use intent. Unknown POST responses are
	// still quarantined, never automatically replayed.
	m := v.m
	m.Final = &intent
	if err = v.save(m); err != nil {
		return err
	}
	uploadHash := sha256.New()
	err = v.putFinal(uploadCtx, intent, io.TeeReader(uploadSource, uploadHash))
	if err != nil {
		if errors.Is(err, errPutNotDispatched) {
			m.Final = nil
			if saveErr := v.save(m); saveErr != nil {
				return fmt.Errorf("%w: cannot clear undispatched final intent: %w", ErrPending, errors.Join(err, saveErr))
			}
			return err
		}
		return fmt.Errorf("%w: final upload uncertain: %w", ErrPending, err)
	}
	if !consumed() || hex.EncodeToString(uploadHash.Sum(nil)) != expectedSHA {
		return fmt.Errorf("%w: final stream does not match trusted source", ErrPending)
	}
	if err = v.verifyFinal(ctx, intent); err != nil {
		return err
	}
	return v.commitVerifiedFinal(intent)
}

// RecoverFinal independently reads the exact final object and can settle a
// confirmed ordinary upload's residual local journal marker. It never sends
// a mutation request. The caller owns the namespace and its SDK journal.
func (v *Volume) RecoverFinal(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return io.ErrClosedPipe
	}
	if v.poisoned || v.m.Pending != nil {
		return ErrPending
	}
	if v.m.Final == nil {
		return ErrInvalid
	}
	if v.m.Final.Verified {
		if v.m.PublicationKey != "" {
			return v.finalStore.(PublicationStore).PreflightPublication(ctx, v.publication(*v.m.Final), true)
		}
		return nil
	}
	if len(v.m.Records) != 0 && v.streamReaders != 0 {
		return ErrBusy
	}
	intent := *v.m.Final
	if recovery, ok := v.finalStore.(publicationRecoveryStore); v.m.PublicationKey != "" && ok {
		r, settle, err := recovery.OpenPublishedRecovery(ctx, v.publication(intent))
		if err != nil {
			return fmt.Errorf("%w: final recovery read unavailable: %w", ErrPending, err)
		}
		if r == nil {
			return ErrCorrupt
		}
		if err := verifyFinalStream(intent, r); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if settle != nil {
			if err := settle(); err != nil {
				return fmt.Errorf("%w: confirmed upload journal settlement: %w", ErrPending, err)
			}
		}
	} else if err := v.verifyFinal(ctx, intent); err != nil {
		return err
	}
	return v.commitVerifiedFinal(intent)
}

func (v *Volume) commitVerifiedFinal(intent FinalRecord) error {
	intent.Verified = true
	m := v.m
	m.Final = &intent
	records := m.Records
	if len(records) != 0 {
		m.Records = nil
	}
	if err := v.save(m); err != nil {
		return err
	}
	if len(records) == 0 {
		return nil
	}
	// The verified final and absence of staging references are already
	// durable. An interrupted prune leaves only unreferenced local files.
	for _, record := range records {
		_ = os.Remove(v.recPath(record.Seq))
	}
	return syncDir(v.stage)
}
func (v *Volume) gcCandidates(gc GCStore) ([]string, bool) {
	out := make([]string, 0, len(v.m.Blocks)+len(v.m.Retired))
	seen := make(map[string]bool, len(v.m.Blocks)+len(v.m.Retired))
	retainer, _ := gc.(GCPresentSourceRetainer)
	retained := false
	add := func(r BlockRef) {
		if seen[r.Key] {
			return
		}
		seen[r.Key] = true
		if retainer != nil && retainer.IsRetainedGCSource(r.Key) {
			retained = true
			return
		}
		out = append(out, r.Key)
	}
	for _, r := range v.m.Blocks {
		add(r)
	}
	for _, r := range v.m.Retired {
		add(r)
	}
	sort.Strings(out)
	return out, retained
}
func (v *Volume) commitDeleted(key string) error {
	m := v.m
	m.Blocks = make(map[string]BlockRef, len(v.m.Blocks))
	for k, ref := range v.m.Blocks {
		if ref.Key != key {
			m.Blocks[k] = ref
		}
	}
	m.Retired = nil
	for _, ref := range v.m.Retired {
		if ref.Key != key {
			m.Retired = append(m.Retired, ref)
		}
	}
	current := *v.m.Final
	if current.GCKey != key {
		return ErrPending
	}
	current.GCKey = ""
	m.Final = &current
	return v.save(m)
}

// GarbageCollect is EXPLICIT and only permitted after the final object has
// been independently checked again. Each irreversible deletion gets its
// own durable intent; a lost DELETE response is never automatically retried.
func (v *Volume) GarbageCollect(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	gc, _ := v.store.(GCStore)
	return v.garbageCollectLocked(ctx, gc, 0, nil)
}

// GarbageCollectReviewed binds the first local pruning transition to the
// exact freshly reviewed manifest. Its caller supplies an exact-ID GCStore;
// uncertain intents still require separate GET-only RecoverGCWithStore.
func (v *Volume) GarbageCollectReviewed(ctx context.Context, manifestSHA string, gc GCStore) error {
	return v.garbageCollectReviewed(ctx, manifestSHA, gc, 0, nil)
}

// GarbageCollectReviewedStep removes up to maxSources reviewed sources. A
// successful partial step ends between objects with no unresolved GCKey.
// InspectReferences reports the remaining references and the new manifest SHA.
func (v *Volume) GarbageCollectReviewedStep(ctx context.Context, manifestSHA string, gc GCStore, maxSources int) error {
	if maxSources <= 0 {
		return ErrInvalid
	}
	return v.garbageCollectReviewed(ctx, manifestSHA, gc, maxSources, nil)
}

type reviewedGCFinal struct {
	identity ObjectIdentity
	inspect  ObjectInspector
	begin    func() error
}

// GarbageCollectReviewedExactStep checks the approved final's identity before
// and after the full digest verification already required by a GC pass.
// begin persists the caller's execution transaction after proof and before
// any source intent. It runs with the volume locked and must not reenter it.
func (v *Volume) GarbageCollectReviewedExactStep(ctx context.Context, manifestSHA string, gc GCStore, maxSources int, identity ObjectIdentity, inspect ObjectInspector, begin func() error) error {
	if maxSources <= 0 || identity.ID < 0 || identity.Size < 0 || inspect == nil || begin == nil {
		return ErrInvalid
	}
	return v.garbageCollectReviewed(ctx, manifestSHA, gc, maxSources, &reviewedGCFinal{identity: identity, inspect: inspect, begin: begin})
}

func (v *Volume) garbageCollectReviewed(ctx context.Context, manifestSHA string, gc GCStore, maxSources int, final *reviewedGCFinal) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !validDigest(manifestSHA) {
		return ErrInvalid
	}
	current, err := v.manifestStateSHA()
	if err != nil {
		return err
	}
	if current != manifestSHA {
		return ErrPending
	}
	return v.garbageCollectLocked(ctx, gc, maxSources, final)
}

func (v *Volume) garbageCollectLocked(ctx context.Context, gc GCStore, maxSources int, final *reviewedGCFinal) error {
	if v.closed {
		return io.ErrClosedPipe
	}
	if v.streamReaders != 0 {
		return ErrBusy
	}
	if v.poisoned || v.m.Pending != nil || len(v.m.Superseded) != 0 || v.m.Final == nil || !v.m.Final.Verified {
		return ErrPending
	}
	if gc == nil || v.finalStore == nil {
		return ErrInvalid
	}
	if v.m.Final.GCDone {
		return nil
	}
	if v.m.Final.GCKey != "" {
		return ErrPending
	}
	if err := checkGCReady(ctx, v.store); err != nil {
		return fmt.Errorf("%w: source cleanup admission refused: %w", ErrPending, err)
	}
	if err := v.verifyGCFinal(ctx, *v.m.Final, final); err != nil {
		return err
	}
	if !v.m.Final.Pruning {
		m := v.m
		current := *v.m.Final
		current.Pruning = true
		m.Final = &current
		if err := v.save(m); err != nil {
			return err
		}
	}
	keys, retained := v.gcCandidates(gc)
	count := len(keys)
	if maxSources > 0 {
		count = min(count, maxSources)
	}
	gate, _ := gc.(GCDeletePreflight)
	for _, key := range keys[:count] {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := checkGCReady(ctx, v.store); err != nil {
			return fmt.Errorf("%w: source cleanup admission refused: %w", ErrPending, err)
		}
		if gate != nil {
			if err := gate.CheckGCDeleteReady(ctx); err != nil {
				return err
			}
		}
		current := *v.m.Final
		current.GCKey = key
		m := v.m
		m.Final = &current
		if err := v.save(m); err != nil {
			return err
		}
		if err := gc.DeleteChunk(ctx, key); err != nil {
			return fmt.Errorf("%w: cloud chunk delete uncertain: %w", ErrPending, err)
		}
		exists, err := gc.ChunkExists(ctx, key)
		if err != nil {
			return fmt.Errorf("%w: cloud chunk removal not independently confirmed: %w", ErrPending, err)
		}
		if exists {
			return fmt.Errorf("%w: cloud chunk removal not independently confirmed", ErrPending)
		}
		if err := v.commitDeleted(key); err != nil {
			return err
		}
	}
	if count < len(keys) || retained {
		return nil
	}
	current := *v.m.Final
	current.GCDone = true
	m := v.m
	m.Final = &current
	return v.save(m)
}

func (v *Volume) verifyGCFinal(ctx context.Context, rec FinalRecord, expected *reviewedGCFinal) error {
	if expected == nil {
		return v.verifyFinalBeforePruning(ctx, rec)
	}
	if rec.Size != expected.identity.Size {
		return ErrCorrupt
	}
	checkIdentity := func() error {
		observed, err := expected.inspect.InspectObject(ctx, rec.Key)
		if err == nil && observed != expected.identity {
			return ErrCorrupt
		}
		return err
	}
	if err := checkIdentity(); err != nil {
		return err
	}
	if err := v.verifyFinalBeforePruning(ctx, rec); err != nil {
		return err
	}
	if err := checkIdentity(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return expected.begin()
}

// RecoverGC is a read-only reconciliation of a single uncertain deletion.
// It cannot be called before publication is confirmed.
func (v *Volume) RecoverGC(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	gc, _ := v.store.(GCStore)
	return v.recoverGCLocked(ctx, gc)
}

// RecoverGCWithStore only verifies an uncertain removal; it never calls the
// GCStore's DeleteChunk method. Exact-ID receipts can strengthen existence.
func (v *Volume) RecoverGCWithStore(ctx context.Context, gc GCStore) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.recoverGCLocked(ctx, gc)
}
func (v *Volume) recoverGCLocked(ctx context.Context, gc GCStore) error {
	if v.closed {
		return io.ErrClosedPipe
	}
	if v.streamReaders != 0 {
		return ErrBusy
	}
	if v.poisoned || v.m.Final == nil || !v.m.Final.Verified || !v.m.Final.Pruning ||
		v.m.Final.GCKey == "" {
		return ErrInvalid
	}
	if gc == nil {
		return ErrInvalid
	}
	if err := v.verifyFinalBeforePruning(ctx, *v.m.Final); err != nil {
		return fmt.Errorf("%w: %w", ErrGCFinalVerification, err)
	}
	key := v.m.Final.GCKey
	exists, err := gc.ChunkExists(ctx, key)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrGCSourceReconciliation, err)
	}
	if exists {
		if retainer, ok := gc.(GCPresentSourceRetainer); ok {
			if err := retainer.RetainPresentGCSource(ctx, key); err != nil {
				return fmt.Errorf("%w: %w", ErrGCSourceReconciliation, err)
			}
			current := *v.m.Final
			current.GCKey = ""
			m := v.m
			m.Final = &current
			return v.save(m)
		}
		return fmt.Errorf("%w: %w", ErrGCSourceRemovalUnconfirmed, ErrPending)
	}
	return v.commitDeleted(key)
}

// ReconcileRetainedGCSource performs a GET-only check for a source previously
// durably retained by a reviewed GC owner. The caller must first validate the
// bound final identity and transaction. If the exact source is now absent, it
// commits only the local reference removal; it never issues a DELETE.
func (v *Volume) ReconcileRetainedGCSource(ctx context.Context, key, finalSHA256 string, gc GCStore) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed || v.poisoned || v.m.Pending != nil || len(v.m.Records) != 0 ||
		v.m.Final == nil || !v.m.Final.Verified || !v.m.Final.Pruning ||
		v.m.Final.GCKey != "" || v.m.Final.SHA256 != finalSHA256 || gc == nil {
		return false, ErrPending
	}
	if !v.hasGCReference(key) {
		return false, ErrInvalid
	}
	exists, err := gc.ChunkExists(ctx, key)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrGCSourceReconciliation, err)
	}
	if exists {
		return false, nil
	}
	return true, v.commitRetainedDeleted(key)
}

func (v *Volume) hasGCReference(key string) bool {
	for _, ref := range v.m.Blocks {
		if ref.Key == key {
			return true
		}
	}
	for _, ref := range v.m.Retired {
		if ref.Key == key {
			return true
		}
	}
	return false
}

func (v *Volume) commitRetainedDeleted(key string) error {
	if v.m.Final == nil || v.m.Final.GCKey != "" || !v.hasGCReference(key) {
		return ErrPending
	}
	m := v.m
	m.Blocks = make(map[string]BlockRef, len(v.m.Blocks))
	for k, ref := range v.m.Blocks {
		if ref.Key != key {
			m.Blocks[k] = ref
		}
	}
	m.Retired = nil
	for _, ref := range v.m.Retired {
		if ref.Key != key {
			m.Retired = append(m.Retired, ref)
		}
	}
	return v.save(m)
}

// FinishRecoveredGC performs only final GET verification and a local commit.
// It cannot remove a source, or mask a pending key/dirty/poisoned Volume.
func (v *Volume) FinishRecoveredGC(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.streamReaders != 0 {
		return ErrBusy
	}
	if v.closed || v.poisoned || v.m.Pending != nil || len(v.m.Records) != 0 || v.m.Final == nil || !v.m.Final.Verified || !v.m.Final.Pruning || v.m.Final.GCKey != "" || len(v.m.Blocks) != 0 || len(v.m.Retired) != 0 {
		return ErrPending
	}
	if err := v.verifyFinal(ctx, *v.m.Final); err != nil {
		return err
	}
	if v.m.Final.GCDone {
		return nil
	}
	m := v.m
	f := *m.Final
	f.GCDone = true
	m.Final = &f
	return v.save(m)
}
