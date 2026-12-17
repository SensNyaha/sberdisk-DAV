package chunkfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"syscall"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func (v *Volume) writeRecord(p []byte, index, offset, endSize int64) error {
	m := v.m
	m.Seq++
	if endSize > m.Size {
		m.Size = endSize
	}
	// Under v.mu, append can reuse capacity without changing any committed
	// record. The live slice retains its old length until save succeeds.
	// Staged readers snapshot their record descriptors under the same lock.
	m.Records = append(m.Records, Record{
		Seq: m.Seq, Block: index, Offset: offset, Length: int64(len(p)), SHA256: digest(p),
	})
	return v.commitStagedRecord(m, p)
}

// Sync the record before publishing the manifest that references it. Keep
// the record if the manifest commit may have taken effect.
func (v *Volume) commitStagedRecord(m manifest, p []byte) error {
	name := v.recPath(m.Seq)
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(p); err != nil {
		return v.discardStagedRecord(name, errors.Join(err, f.Close()))
	}
	if err = errors.Join(f.Sync(), f.Close()); err != nil {
		return v.discardStagedRecord(name, err)
	}
	if err = syncDir(v.stage); err != nil {
		return v.discardStagedRecord(name, err)
	}
	err = v.save(m)
	if err != nil && !v.poisoned {
		return v.discardStagedRecord(name, err)
	}
	return err
}

func (v *Volume) discardStagedRecord(name string, err error) error {
	if removeErr := os.Remove(name); removeErr != nil {
		v.poisoned = true
		return errors.Join(err, removeErr)
	}
	return err
}

// WriteAt accepts arbitrary aligned or unaligned partial writes. It
// acknowledges only data already recorded in the durable local journal.
// When staging fills, it flushes dirty blocks until the next span fits.
func (v *Volume) WriteAt(ctx context.Context, p []byte, offset int64) (int, error) {
	MarkWritePhase(ctx, WriteVolumeLock)
	v.mu.Lock()
	defer v.mu.Unlock()
	if offset < 0 || offset > int64(^uint64(0)>>1)-int64(len(p)) ||
		v.maxSize > 0 && offset+int64(len(p)) > v.maxSize {
		return 0, ErrInvalid
	}
	if err := v.check(); err != nil {
		return 0, err
	}
	// A larger staging byte budget can accommodate more fragmented writes.
	// Bound metadata even when the caller stages many tiny writes.
	// Stock Transmission can issue 16 KiB writes. Reserve one record per
	// such write so the count limit does not flush incomplete large blocks
	// while most of the admitted staging byte budget is still free.
	recordLimit := int(min(6144, max(2048, v.maxStage/(16<<10))))
	if v.maxSize > LargePublicationThreshold {
		// A larger profile can keep more small writes staged while the byte
		// admission limits continue to bound the payload on disk.
		recordLimit = 6144
	}
	n := 0
	for n < len(p) {
		index := offset / v.m.BlockBytes
		local := offset % v.m.BlockBytes
		count := int(v.m.BlockBytes - local)
		if count > len(p)-n {
			count = len(p) - n
		}
		for v.StageBytes()+int64(count) > v.maxStage || len(v.m.Records) >= recordLimit {
			order := flushForRecords
			if v.StageBytes()+int64(count) > v.maxStage {
				order = flushForBytes
			} else {
				compacted, err := v.compactStagedRecords(ctx)
				if err != nil && (v.poisoned || !errors.Is(err, syscall.ENOSPC)) {
					return n, err
				}
				if compacted {
					continue
				}
			}
			if err := v.flushOne(ctx, order); err != nil {
				return n, err
			}
		}
		// An admitted pressure flush may finish after the caller cancels.
		// Check before accepting new bytes into the local journal.
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if v.m.Seq >= ^uint64(0)-2 {
			return n, ErrInvalid
		}
		MarkWritePhase(ctx, WriteRecordCommit)
		if err := v.writeRecord(p[n:n+count], index, local, offset+int64(count)); err != nil {
			return n, err
		}
		n += count
		offset += int64(count)
	}
	return n, nil
}

// blockBytes overlays all dirty acknowledged writes on the last verified
// immutable remote block, in journal sequence order. Unwritten holes are 0.
func (v *Volume) blockBytes(ctx context.Context, index int64) ([]byte, error) {
	return v.blockBytesForRange(ctx, index, 0, v.m.BlockBytes)
}

func (v *Volume) blockBytesForRange(ctx context.Context, index, start, end int64) ([]byte, error) {
	ref := v.m.Blocks[strconv.FormatInt(index, 10)]
	var records []Record
	for _, rec := range v.m.Records {
		if rec.Block == index {
			records = append(records, rec)
		}
	}
	// No partial provider body escapes assembly. Reads and rewrites can
	// retry one signed body timeout before using the verified block.
	return assembleBlockRange(ctx, v.store, ref, v.m.BlockBytes, start, end, v.stage, records, true)
}

// ReadAt includes dirty journal data and clean remote chunks and correctly
// reads sparse holes. A pending uncertain upload does not hide local writes.
func (v *Volume) ReadAt(ctx context.Context, p []byte, offset int64) (int, error) {
	return v.readAt(ctx, p, offset, false)
}

// ReadForVerificationAt reads an unpublished, non-pending snapshot range.
// Callers must exclude writers and compare the staged verification revision.
func (v *Volume) ReadForVerificationAt(ctx context.Context, p []byte, offset int64) (int, error) {
	return v.readAt(ctx, p, offset, true)
}

func (v *Volume) readAt(ctx context.Context, p []byte, offset int64, verify bool) (int, error) {
	if ctx == nil {
		return 0, ErrInvalid
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return 0, os.ErrClosed
	}
	if v.poisoned || verify && (v.m.Pending != nil || v.m.Final != nil) {
		return 0, ErrPending
	}
	if offset < 0 {
		return 0, ErrInvalid
	}
	if offset >= v.m.Size {
		return 0, io.EOF
	}
	limit := int64(len(p))
	if limit > v.m.Size-offset {
		limit = v.m.Size - offset
	}
	if v.finalReadRequired() {
		if v.finalStore == nil {
			return 0, ErrPending
		}
		n, err := v.readFinalAt(ctx, *v.m.Final, p[:int(limit)], offset)
		if err != nil && !(errors.Is(err, io.EOF) && n == int(limit)) {
			return n, err
		}
		if n != int(limit) {
			return n, io.ErrUnexpectedEOF
		}
		if int64(len(p)) > limit {
			return n, io.EOF
		}
		return n, nil
	}
	n := 0
	for int64(n) < limit {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		idx := (offset + int64(n)) / v.m.BlockBytes
		local := (offset + int64(n)) % v.m.BlockBytes
		take := v.m.BlockBytes - local
		if take > limit-int64(n) {
			take = limit - int64(n)
		}
		span, err := v.blockBytesForRange(ctx, idx, local, local+take)
		if err != nil {
			return n, err
		}
		copy(p[n:n+int(take)], span)
		n += int(take)
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

type blockFlushOrder uint8

const (
	flushInJournalOrder blockFlushOrder = iota
	flushForBytes
	flushForRecords
)

// Byte pressure favors denser blocks among the oldest candidates. At the
// record ceiling a sparse, fragmented file may still have plenty of byte
// capacity. Count records across all dirty blocks so each PUT frees as
// many record slots as possible. Ties preserve the oldest journal order.
func (v *Volume) writePressureBlock(order blockFlushOrder) int64 {
	const candidateLimit = 8
	candidates := make([]int64, 0, candidateLimit)
	weight := make(map[int64]int64, candidateLimit)
	for _, record := range v.m.Records {
		total, seen := weight[record.Block]
		if !seen {
			if order == flushForBytes && len(candidates) == candidateLimit {
				continue
			}
			candidates = append(candidates, record.Block)
		}
		if order == flushForRecords {
			weight[record.Block] = total + 1
		} else {
			weight[record.Block] = total + record.Length
		}
	}
	best := candidates[0]
	for _, block := range candidates[1:] {
		if weight[block] > weight[best] {
			best = block
		}
	}
	return best
}

// flushOne follows write-ahead intent -> create-only upload -> independent
// GET/hash verification -> atomic manifest commit -> local log pruning.
func (v *Volume) flushOne(ctx context.Context, order blockFlushOrder) (result error) {
	defer func() {
		if result != nil && v.m.Pending != nil && v.pendingCause == nil {
			v.pendingCause = result
		}
	}()
	if err := v.check(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(v.m.Records) == 0 {
		return nil
	}
	index := v.m.Records[0].Block
	if order != flushInJournalOrder {
		index = v.writePressureBlock(order)
	}
	MarkWritePhase(ctx, WritePressureAssemble)
	block, err := v.blockBytes(ctx, index)
	if err != nil {
		return err
	}
	expected := digest(block)
	key := immutableBlockKey(v.m.VolumeID, index, v.m.Seq+1)
	m := v.m
	MarkWritePhase(ctx, WritePressureIntent)
	m.Pending = &Intent{Block: index, Key: key, SHA256: expected}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err = v.save(m); err != nil {
		return err
	}
	// Once an immutable PUT intent is fsynced, a transient cancellation
	// of the calling FUSE request must not strand a never-started upload.
	// Complete THIS single attempt and its independent GET under a bounded
	// detached context. An ambiguous outcome keeps the intent quarantined.
	commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	MarkWritePhase(ctx, WritePressureUpload)
	if err = v.store.PutOnce(commitCtx, key, block); err != nil {
		if errors.Is(err, errPutNotDispatched) {
			m.Pending = nil
			if saveErr := v.save(m); saveErr != nil {
				return fmt.Errorf("%w: cannot clear undispatched PUT intent: %w", ErrPending, errors.Join(err, saveErr))
			}
			return err
		}
		return fmt.Errorf("%w: immutable put uncertain: %w", ErrPending, err)
	}
	return v.verifyAndCommit(commitCtx, blockReadAfterConfirmedPut)
}

type blockReadRetry uint8

const (
	blockReadStandard blockReadRetry = iota
	blockReadWithSignedTimeout
	blockReadAfterConfirmedPut
)

// ReadImmutableBlock reads one exact immutable key with a bounded retry for
// provider EOF, transient DNS failure, signed HTTP 502 or signed download
// timeout before headers, or signed connection reset. Callers still
// verify the returned bytes.
func ReadImmutableBlock(ctx context.Context, store Store, key string) ([]byte, error) {
	return readImmutableBlockWithRetry(ctx, store, key, blockReadStandard)
}

// ReadReviewedChunk permits one retry of a signed body timeout as well as
// the ordinary immutable GET retry cases. No partial payload escapes the
// proof, and every attempt resolves the same expected identity and reserves
// traffic. This is a read-only review, not a confirmed-PUT recovery path.
func ReadReviewedChunk(ctx context.Context, store ChunkReviewStore, key string, expected ObjectIdentity) ([]byte, error) {
	return retryBlockRead(ctx, blockReadWithSignedTimeout, func(ctx context.Context) ([]byte, error) {
		return store.GetChunkForReview(ctx, key, expected)
	})
}

func readImmutableBlockWithRetry(ctx context.Context, store Store, key string, retry blockReadRetry) ([]byte, error) {
	return retryBlockRead(ctx, retry, func(ctx context.Context) ([]byte, error) { return store.Get(ctx, key) })
}

func retryBlockRead(ctx context.Context, retry blockReadRetry, read func(context.Context) ([]byte, error)) ([]byte, error) {
	data, err := read(ctx)
	// A pre-response signed timeout has exposed no bytes to the caller and
	// can use the same single GET allowance during a normal immutable read.
	// Broader signed timeouts retain the existing verification/final policy.
	signedTimeout := errors.Is(err, ErrSignedBlockReadTimeout) &&
		(retry != blockReadStandard || BlockReadFailurePhase(err) == "download_headers")
	signedReset := errors.Is(err, ErrSignedBlockReadReset)
	retryable := errors.Is(err, ErrBlockReadInterrupted) || sdk.IsSignedDownloadStatus(err, http.StatusBadGateway) ||
		signedTimeout || signedReset
	if !retryable {
		return data, err
	}
	retryCtx := ctx
	if signedTimeout || signedReset {
		retryCtx = sdk.WithFreshSignedDownloadConnection(ctx)
	}
	data, retryErr := readImmutableBlockAfter(retryCtx, read, 200*time.Millisecond)
	if retryErr == nil {
		return data, nil
	}
	// An acknowledged PUT can remain quarantined if the resolver is
	// down longer than the first retry interval. Wait once more only
	// after two classified DNS failures reading this confirmed key.
	if retry == blockReadAfterConfirmedPut &&
		errors.Is(err, ErrBlockReadInterrupted) && isTransientDNSError(err) &&
		errors.Is(retryErr, ErrBlockReadInterrupted) && isTransientDNSError(retryErr) {
		data, finalErr := readImmutableBlockAfter(ctx, read, 2*time.Second)
		if finalErr == nil {
			return data, nil
		}
		return nil, errors.Join(err, retryErr, finalErr)
	}
	return nil, errors.Join(err, retryErr)
}

func readImmutableBlockAfter(ctx context.Context, read func(context.Context) ([]byte, error), delay time.Duration) ([]byte, error) {
	// Each retry re-enters the Store to reserve its own GET payload.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(delay):
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return read(ctx)
}

func (v *Volume) verifyAndCommit(ctx context.Context, retry blockReadRetry) error {
	pending := v.m.Pending
	if pending == nil {
		return nil
	}
	MarkWritePhase(ctx, WritePressureVerify)
	data, err := readImmutableBlockWithRetry(ctx, v.store, pending.Key, retry)
	if err != nil {
		return fmt.Errorf("%w: remote verification unavailable: %w", ErrPending, err)
	}
	if int64(len(data)) != v.m.BlockBytes || digest(data) != pending.SHA256 {
		return fmt.Errorf("%w: remote content mismatch", ErrPending)
	}
	m := v.m
	m.Pending = nil
	m.Blocks = make(map[string]BlockRef, len(v.m.Blocks)+1)
	for key, ref := range v.m.Blocks {
		m.Blocks[key] = ref
	}
	indexKey := strconv.FormatInt(pending.Block, 10)
	if prior, ok := v.m.Blocks[indexKey]; ok {
		// Preserve all historical objects for post-final-publication garbage
		// collection; never discard the only reference to an old version.
		m.Retired = append(append([]BlockRef(nil), v.m.Retired...), prior)
	}
	m.Blocks[indexKey] = BlockRef{Key: pending.Key, SHA256: pending.SHA256}
	var retained []Record
	var toPrune []uint64
	for _, rec := range v.m.Records {
		if rec.Block == pending.Block {
			toPrune = append(toPrune, rec.Seq)
		} else {
			retained = append(retained, rec)
		}
	}
	m.Records = retained
	MarkWritePhase(ctx, WritePressureCommit)
	if err = v.save(m); err != nil {
		return fmt.Errorf("%w: metadata commit uncertain: %w", ErrPending, err)
	}
	v.pendingCause = nil
	// An interruption here can leave redundant local records. They are
	// unreferenced and safe to clean later; no original remote is deleted.
	MarkWritePhase(ctx, WritePressurePrune)
	for _, seq := range toPrune {
		_ = os.Remove(v.recPath(seq))
	}
	return syncDir(v.stage)
}
func (v *Volume) Sync(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	// An open client FD may fsync after automatic finalization. Only a
	// healthy, clean, durably verified final permits this idempotent no-op.
	// Keep the check under the Volume lock so poison/close cannot be hidden.
	if !v.closed && !v.poisoned && v.m.Pending == nil && len(v.m.Records) == 0 && v.m.Final != nil && v.m.Final.Verified {
		return ctx.Err()
	}
	if err := v.check(); err != nil {
		return err
	}
	return v.flushStaged(ctx, 0)
}

// SyncSealed acknowledges a namespace seal whose source records were
// already fsynced. It never creates a block upload while a final is pending.
func (v *Volume) SyncSealed(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return os.ErrClosed
	}
	if v.poisoned || v.m.Pending != nil || v.m.Final != nil && !v.m.Final.Verified {
		return v.pendingError()
	}
	return ctx.Err()
}

// FlushStaged commits whole dirty blocks until at most keepBytes of staged
// payload remain. It is used for shared-budget pressure. Sync still commits
// all dirty data for explicit fsync.
func (v *Volume) FlushStaged(ctx context.Context, keepBytes int64) error {
	if keepBytes < 0 {
		return ErrInvalid
	}
	MarkWritePhase(ctx, WriteVolumeLock)
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.check(); err != nil {
		return err
	}
	return v.flushStaged(ctx, keepBytes)
}

func (v *Volume) flushStaged(ctx context.Context, keepBytes int64) error {
	for v.StageBytes() > keepBytes {
		if err := v.flushOne(ctx, flushInJournalOrder); err != nil {
			return err
		}
	}
	return nil
}

// Recover is read-only with respect to the remote Store. It never repeats
// an unknown upload. It verifies prior bytes, or releases a proven-absent
// intent only for the local filesystem emulator.
func (v *Volume) Recover(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return os.ErrClosed
	}
	if v.poisoned {
		return ErrPending
	}
	if v.m.Pending == nil {
		return nil
	}
	err := v.verifyAndCommit(ctx, blockReadWithSignedTimeout)
	if v.m.Pending == nil || !errors.Is(err, os.ErrNotExist) {
		return err
	}
	local, ok := localOfflineStore(v.store)
	if !ok {
		return err
	}
	if recoveryErr := v.releaseAbsentOfflineIntent(ctx, local); recoveryErr != nil {
		return errors.Join(err, recoveryErr)
	}
	return nil
}
func (v *Volume) HasPending() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.m.Pending != nil
}
func (v *Volume) ReadAll(ctx context.Context) ([]byte, error) {
	size := v.Size()
	if size > 64<<20 {
		return nil, errors.New("chunkfs: ReadAll is debug-only, limited to 64 MiB")
	}
	data := make([]byte, int(size))
	_, err := v.ReadAt(ctx, data, 0)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return data, nil
}
