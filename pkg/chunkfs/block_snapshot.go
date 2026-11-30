package chunkfs

import (
	"cmp"
	"context"
	"io"
	"os"
	"slices"
	"strconv"
)

// blockSnapshot retains the immutable block references and, when requested,
// the acknowledged staging descriptors in their original write order.
type blockSnapshot struct {
	refs               map[string]BlockRef
	records            map[int64][]Record
	stage              string
	retrySignedTimeout bool
}

func snapshotBlocks(refs map[string]BlockRef, records []Record, stage string) blockSnapshot {
	snapshot := blockSnapshot{refs: make(map[string]BlockRef, len(refs)), stage: stage}
	for key, ref := range refs {
		snapshot.refs[key] = ref
	}
	if len(records) != 0 {
		snapshot.records = make(map[int64][]Record)
		for _, record := range records {
			snapshot.records[record.Block] = append(snapshot.records[record.Block], record)
		}
	}
	return snapshot
}

func readBlockRef(ctx context.Context, store Store, ref BlockRef, blockBytes int64, retrySignedTimeout bool) ([]byte, error) {
	retry := blockReadStandard
	if retrySignedTimeout {
		retry = blockReadWithSignedTimeout
	}
	data, err := readImmutableBlockWithRetry(ctx, store, ref.Key, retry)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != blockBytes || digest(data) != ref.SHA256 {
		return nil, ErrCorrupt
	}
	return data, nil
}

// One buffer per scan, private to its caller. A read returns bytes valid
// until the next read on this buffer.
type stagedRecordBuffer []byte

// Bound the probe to the declared length plus one even when the buffer was
// used for a larger record or the backing file is oversized.
func (b *stagedRecordBuffer) read(path string, record Record) ([]byte, error) {
	if record.Length <= 0 || record.Length > 16<<20 {
		return nil, ErrCorrupt
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, ErrCorrupt
	}
	defer file.Close()
	length := record.Length + 1
	if int64(cap(*b)) < length {
		*b = make([]byte, length)
	}
	data := (*b)[:length]
	n, err := io.ReadFull(file, data)
	// An exact record reaches EOF while filling the extra probe byte.
	if err != io.ErrUnexpectedEOF || int64(n) != record.Length || digest(data[:n]) != record.SHA256 {
		return nil, ErrCorrupt
	}
	return data[:n], nil
}

func (b *stagedRecordBuffer) overlay(stage string, data []byte, blockBytes, start int64, record Record) error {
	if record.Offset < 0 || record.Length <= 0 || record.Offset > blockBytes || record.Length > blockBytes-record.Offset {
		return ErrCorrupt
	}
	payload, err := b.read(stageRecordPath(stage, record.Seq), record)
	if err != nil {
		return err
	}
	left := max(start, record.Offset)
	right := min(start+int64(len(data)), record.Offset+record.Length)
	if left < right {
		copy(data[left-start:right-start], payload[left-record.Offset:right-record.Offset])
	}
	return nil
}

func (s blockSnapshot) read(ctx context.Context, store Store, index, blockBytes int64) ([]byte, error) {
	ref := s.refs[strconv.FormatInt(index, 10)]
	return assembleBlock(ctx, store, ref, blockBytes, s.stage, s.records[index], s.retrySignedTimeout)
}

func assembleBlock(ctx context.Context, store Store, ref BlockRef, blockBytes int64, stage string, records []Record, retrySignedTimeout bool) ([]byte, error) {
	return assembleBlockRange(ctx, store, ref, blockBytes, 0, blockBytes, stage, records, retrySignedTimeout)
}

func assembleBlockRange(ctx context.Context, store Store, ref BlockRef, blockBytes, start, end int64, stage string, records []Record, retrySignedTimeout bool) ([]byte, error) {
	var data []byte
	if ref.Key == "" || stagedCoversRange(records, start, end) {
		data = make([]byte, end-start)
	} else if cache, ok := store.(*ReadCache); ok {
		var err error
		data, err = cache.readVerifiedRange(ctx, ref, blockBytes, start, end, retrySignedTimeout)
		if err != nil {
			return nil, err
		}
	} else {
		block, err := readBlockRef(ctx, store, ref, blockBytes, retrySignedTimeout)
		if err != nil {
			return nil, err
		}
		data = block[start:end]
		if len(records) != 0 {
			data = append([]byte(nil), data...)
		}
	}
	// Verify every record in the block before returning the assembled range.
	var staged stagedRecordBuffer
	for _, record := range records {
		if err := staged.overlay(stage, data, blockBytes, start, record); err != nil {
			return nil, err
		}
	}
	return data, nil
}

// Overlapping journal writes do not count twice toward coverage. Check a copy
// ordered by offset so assembleBlock still applies records in write order.
func stagedCoversRange(records []Record, start, end int64) bool {
	var staged int64
	for _, record := range records {
		left := max(start, record.Offset)
		right := min(end, record.Offset+record.Length)
		if left == start && right == end {
			return true
		}
		staged += max(0, right-left)
	}
	if staged < end-start {
		return false
	}
	ordered := slices.Clone(records)
	slices.SortFunc(ordered, func(a, b Record) int { return cmp.Compare(a.Offset, b.Offset) })
	covered := start
	for _, record := range ordered {
		if record.Offset > covered {
			return false
		}
		covered = max(covered, record.Offset+record.Length)
		if covered >= end {
			return true
		}
	}
	return false
}
