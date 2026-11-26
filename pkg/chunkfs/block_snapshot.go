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
	if ref.Key == "" {
		return make([]byte, int(blockBytes)), nil
	}
	data, err := readImmutableBlockWithRetry(ctx, store, ref.Key, retrySignedTimeout)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != blockBytes || digest(data) != ref.SHA256 {
		return nil, ErrCorrupt
	}
	return data, nil
}

// readStagedRecord verifies a journal payload with at most its declared
// length plus one byte resident, even when the backing file is oversized.
func readStagedRecord(path string, record Record) ([]byte, error) {
	if record.Length <= 0 || record.Length > 16<<20 {
		return nil, ErrCorrupt
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, ErrCorrupt
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, record.Length+1))
	if err != nil || int64(len(data)) != record.Length || digest(data) != record.SHA256 {
		return nil, ErrCorrupt
	}
	return data, nil
}

func overlayRecord(stage string, block []byte, record Record) error {
	if record.Offset < 0 || record.Length <= 0 || record.Offset > int64(len(block)) || record.Length > int64(len(block))-record.Offset {
		return ErrCorrupt
	}
	data, err := readStagedRecord(stageRecordPath(stage, record.Seq), record)
	if err != nil {
		return err
	}
	copy(block[record.Offset:record.Offset+record.Length], data)
	return nil
}

func (s blockSnapshot) read(ctx context.Context, store Store, index, blockBytes int64) ([]byte, error) {
	ref := s.refs[strconv.FormatInt(index, 10)]
	return assembleBlock(ctx, store, ref, blockBytes, s.stage, s.records[index], s.retrySignedTimeout)
}

func assembleBlock(ctx context.Context, store Store, ref BlockRef, blockBytes int64, stage string, records []Record, retrySignedTimeout bool) ([]byte, error) {
	if ref.Key != "" && stagedCoversRange(records, 0, blockBytes) {
		ref = BlockRef{}
	}
	data, err := readBlockRef(ctx, store, ref, blockBytes, retrySignedTimeout)
	if err != nil {
		return nil, err
	}
	if len(records) != 0 && ref.Key != "" {
		data = append([]byte(nil), data...)
	}
	for _, record := range records {
		if err := overlayRecord(stage, data, record); err != nil {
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
