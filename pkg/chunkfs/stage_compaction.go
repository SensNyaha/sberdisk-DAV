package chunkfs

import (
	"cmp"
	"context"
	"errors"
	"os"
	"slices"
)

// Select one connected range within a single block. It must reclaim enough
// record slots to amortize another durable record and manifest write. A range
// never includes a gap which would require loading its remote predecessor.
func stagedCompactionRange(records []Record) ([]Record, int64, int64) {
	const minRecords = 8
	const minBytes = 128 << 10
	ordered := slices.Clone(records)
	slices.SortFunc(ordered, func(a, b Record) int {
		if block := cmp.Compare(a.Block, b.Block); block != 0 {
			return block
		}
		return cmp.Compare(a.Offset, b.Offset)
	})
	var best []Record
	var start, end int64
	for i := 0; i < len(ordered); {
		first := ordered[i]
		right := first.Offset + first.Length
		j := i + 1
		for ; j < len(ordered) && ordered[j].Block == first.Block && ordered[j].Offset <= right; j++ {
			right = max(right, ordered[j].Offset+ordered[j].Length)
		}
		if j-i >= minRecords && right-first.Offset >= minBytes && j-i > len(best) {
			best, start, end = ordered[i:j], first.Offset, right
		}
		i = j
	}
	return best, start, end
}

// Called with the Volume lock during record pressure. The manifest references
// the original records until the replacement payload and manifest have been
// durably committed. A staged verification stream can still need the old
// files, so leave compaction to a write without any active stream pins.
func (v *Volume) compactStagedRecords(ctx context.Context) (bool, error) {
	if v.streamReaders != 0 || v.m.Seq >= ^uint64(0)-3 {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	records, start, end := stagedCompactionRange(v.m.Records)
	if len(records) == 0 {
		return false, nil
	}
	slices.SortFunc(records, func(a, b Record) int { return cmp.Compare(a.Seq, b.Seq) })
	data := make([]byte, end-start)
	var buffer stagedRecordBuffer
	obsolete := make(map[uint64]bool, len(records))
	for _, record := range records {
		if err := buffer.overlay(v.stage, data, v.m.BlockBytes, start, record); err != nil {
			return false, err
		}
		obsolete[record.Seq] = true
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	m := v.m
	m.Seq++
	m.Records = make([]Record, 0, len(v.m.Records)-len(records)+1)
	for _, record := range v.m.Records {
		if !obsolete[record.Seq] {
			m.Records = append(m.Records, record)
		}
	}
	m.Records = append(m.Records, Record{
		Seq: m.Seq, Block: records[0].Block, Offset: start, Length: end - start, SHA256: digest(data),
	})
	if err := v.commitStagedRecord(m, data); err != nil {
		return false, err
	}
	var pruneErr error
	for _, record := range records {
		if err := os.Remove(v.recPath(record.Seq)); err != nil && !errors.Is(err, os.ErrNotExist) {
			pruneErr = errors.Join(pruneErr, err)
		}
	}
	if err := errors.Join(pruneErr, syncDir(v.stage)); err != nil {
		// Reopen can finish pruning; stop further writes until then so a
		// directory that cannot unlink files cannot accumulate old payloads.
		v.poisoned = true
		return false, err
	}
	return true, nil
}
