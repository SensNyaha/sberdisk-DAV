package chunkfs

import (
	"context"
	"fmt"
	"os"
	"strconv"
)

// Truncate updates the logical file size without ever exposing bytes beyond
// the new EOF after a subsequent extension. Shrink uses copy-on-write:
// fully discarded objects are retained as retired immutable references;
// a partial tail block is rebuilt from its readable prefix.
func (v *Volume) Truncate(ctx context.Context, size int64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if size < 0 || v.maxSize > 0 && size > v.maxSize {
		return ErrInvalid
	}
	if err := v.check(); err != nil {
		return err
	}
	if size == v.m.Size {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if size > v.m.Size {
		m := v.m
		m.Size = size
		return v.save(m)
	}
	// Flush all acknowledged writes before changing the layout. This can
	// require network access for a remote Store, and may return ErrPending.
	for len(v.m.Records) > 0 {
		if err := v.flushOne(ctx, false); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	rem := size % v.m.BlockBytes
	tail := size / v.m.BlockBytes
	var prefix []byte
	if rem > 0 {
		data, err := v.blockBytes(ctx, tail)
		if err != nil {
			return err
		}
		prefix = append([]byte(nil), data[:rem]...)
	}
	m := v.m
	m.Size = size
	m.Blocks = make(map[string]BlockRef, len(v.m.Blocks))
	m.Retired = append([]BlockRef(nil), v.m.Retired...)
	for key, ref := range v.m.Blocks {
		idx, err := strconv.ParseInt(key, 10, 64)
		if err != nil {
			return ErrInvalid
		}
		if idx < tail {
			m.Blocks[key] = ref
		} else {
			// Do not delete the old cloud block: it may be needed for
			// ambiguity recovery or post-finalization garbage collection.
			m.Retired = append(m.Retired, ref)
		}
	}
	// A successful tail read can race cancellation. Once we begin the
	// local commit, keep the tail record and manifest atomic.
	if err := ctx.Err(); err != nil {
		return err
	}
	if rem > 0 {
		// Persist the future tail payload first, then atomically reference it
		// in the same metadata snapshot that records the shorter size.
		seq := v.m.Seq + 1
		if seq == 0 {
			return ErrInvalid
		}
		path := v.recPath(seq)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if _, err = f.Write(prefix); err != nil {
			f.Close()
			os.Remove(path)
			return err
		}
		if err = f.Sync(); err != nil {
			f.Close()
			os.Remove(path)
			return err
		}
		if err = f.Close(); err != nil {
			os.Remove(path)
			return err
		}
		if err = syncDir(v.stage); err != nil {
			v.poisoned = true
			return err
		}
		m.Seq = seq
		m.Records = []Record{{Seq: seq, Block: tail, Offset: 0, Length: rem, SHA256: digest(prefix)}}
	} else {
		m.Records = nil
	}
	if err := v.save(m); err != nil {
		v.poisoned = true
		return fmt.Errorf("chunkfs truncate metadata: %w", err)
	}
	return nil
}
