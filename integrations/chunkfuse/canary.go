//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// A dedicated direct-volume cloud canary exercises the production chunkfs
// backend WITHOUT mounting a user-visible path or using a torrent client.
// Each canary owns one randomly generated VolumeID. Existing names are
// never reused. No cloud delete occurs without a separate explicit action.
var canaryIDRE = regexp.MustCompile(`^v101[a-z0-9]{8,24}$`)

const (
	canaryMinSize int64 = 1 << 20
	canaryMaxSize int64 = 8 << 20
)

type canaryRecord struct {
	Version    int
	TestID     string
	Size       int64
	BlockBytes int64
	SHA256     string
}

func makeCanaryBlock(id string, index, size int64) []byte {
	p := make([]byte, size)
	var serial [8]byte
	binary.LittleEndian.PutUint64(serial[:], uint64(index))
	seed := sha256.Sum256(append([]byte("go-sberdisk-canary-v101:"+id+":"), serial[:]...))
	for i := range p {
		p[i] = seed[i%len(seed)] ^ byte((i/257+int(index))%251)
	}
	return p
}
func expectedCanary(id string, size, block int64) (string, error) {
	if size < canaryMinSize || size > canaryMaxSize || block < 4096 || block > 1<<20 ||
		block&(block-1) != 0 {
		return "", chunkfs.ErrInvalid
	}
	h := sha256.New()
	for off := int64(0); off < size; off += block {
		n := block
		if off+n > size {
			n = size - off
		}
		p := makeCanaryBlock(id, off/block, n)
		if _, err := h.Write(p); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func canaryMetadata(dir string, m canaryRecord) error {
	blob, err := json.Marshal(m)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "canary.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(blob); err != nil {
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
	dd, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = dd.Sync()
	dd.Close()
	return err
}
func readCanaryMetadata(dir, id string) (canaryRecord, error) {
	data, err := os.ReadFile(filepath.Join(dir, "canary.json"))
	if err != nil {
		return canaryRecord{}, err
	}
	var rec canaryRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, err
	}
	if rec.Version != 1 || rec.TestID != id {
		return rec, chunkfs.ErrInvalid
	}
	sha, err := expectedCanary(rec.TestID, rec.Size, rec.BlockBytes)
	if err != nil || sha != rec.SHA256 {
		return rec, chunkfs.ErrInvalid
	}
	return rec, nil
}
func assertCanaryBytes(ctx context.Context, v *chunkfs.Volume, rec canaryRecord) error {
	for off := int64(0); off < rec.Size; off += rec.BlockBytes {
		n := rec.BlockBytes
		if off+n > rec.Size {
			n = rec.Size - off
		}
		buf := make([]byte, n)
		got, err := v.ReadAt(ctx, buf, off)
		if err != nil || int64(got) != n || !bytes.Equal(buf, makeCanaryBlock(rec.TestID, off/rec.BlockBytes, n)) {
			return fmt.Errorf("%w: canary logical readback mismatch", chunkfs.ErrCorrupt)
		}
	}
	return nil
}
func assertCanaryFinal(ctx context.Context, store chunkfs.Store, rec canaryRecord, key string) error {
	f, ok := store.(chunkfs.FinalStore)
	if !ok {
		return chunkfs.ErrInvalid
	}
	reader, err := f.OpenFinal(ctx, key)
	if err != nil {
		return err
	}
	defer reader.Close()
	h := sha256.New()
	n, err := io.CopyBuffer(h, reader, make([]byte, 256<<10))
	if err != nil || n != rec.Size || hex.EncodeToString(h.Sum(nil)) != rec.SHA256 {
		return fmt.Errorf("%w: canary independent final object mismatch", chunkfs.ErrCorrupt)
	}
	return nil
}
func canaryAction(ctx context.Context, action, state, testID string, size, block, stage, finalLimit int64, store chunkfs.Store) error {
	if !canaryIDRE.MatchString(testID) || state == "" || store == nil ||
		block < 4096 || block > 1<<20 || block&(block-1) != 0 ||
		stage < block || finalLimit < canaryMinSize || size < 0 {
		return chunkfs.ErrInvalid
	}
	dir := filepath.Join(state, "canary-"+testID)
	var rec canaryRecord
	if action == "canary-write" {
		if size < canaryMinSize || size > canaryMaxSize || size > finalLimit {
			return chunkfs.ErrInvalid
		}
		sha, err := expectedCanary(testID, size, block)
		if err != nil {
			return err
		}
		rec = canaryRecord{Version: 1, TestID: testID, Size: size, BlockBytes: block, SHA256: sha}
		// O_EXCL directory and metadata: a failed or ambiguous previous
		// attempt is NEVER implicitly replayed.
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		// The new directory entry itself must survive power loss BEFORE
		// issuing any non-idempotent cloud PUT.
		parent, err := os.Open(state)
		if err != nil {
			return err
		}
		syncErr := parent.Sync()
		_ = parent.Close()
		if syncErr != nil {
			return syncErr
		}
		if err := canaryMetadata(dir, rec); err != nil {
			return err
		}
	} else {
		if action != "canary-check" && action != "canary-cleanup" &&
			action != "canary-recover-final" && action != "canary-recover-cleanup" &&
			action != "canary-recover-block" && action != "canary-resume" {
			return chunkfs.ErrInvalid
		}
		var err error
		rec, err = readCanaryMetadata(dir, testID)
		if err != nil {
			return err
		}
		if rec.BlockBytes != block || rec.Size > finalLimit {
			return chunkfs.ErrInvalid
		}
		// Reconciliation and resume must never silently initialize a
		// fresh VolumeID after losing local persistent cloud references.
		manifestPath := filepath.Join(dir, "volume", "manifest.json")
		info, e := os.Lstat(manifestPath)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return chunkfs.ErrInvalid
		}
	}
	v, err := chunkfs.Open(chunkfs.Options{Dir: filepath.Join(dir, "volume"),
		Store: store, BlockBytes: rec.BlockBytes, MaxStageBytes: stage, MaxSizeBytes: finalLimit})
	if err != nil {
		return err
	}
	defer v.Close()
	key := "final/" + v.VolumeID() + "/canary.bin"
	switch action {
	case "canary-write":
		if err := v.Truncate(ctx, rec.Size); err != nil {
			return err
		}
		blocks := int((rec.Size + rec.BlockBytes - 1) / rec.BlockBytes)
		seed := sha256.Sum256([]byte(testID))
		order := rand.New(rand.NewSource(int64(binary.LittleEndian.Uint64(seed[:8])))).Perm(blocks)
		for _, idx := range order {
			off := int64(idx) * rec.BlockBytes
			n := rec.BlockBytes
			if off+n > rec.Size {
				n = rec.Size - off
			}
			if _, err := v.WriteAt(ctx, makeCanaryBlock(testID, int64(idx), n), off); err != nil {
				return err
			}
		}
		if err := v.Sync(ctx); err != nil {
			return err
		}
		// Force one retired generation: a real torrent can write the same
		// offset more than once, even after fsync.
		if _, err := v.WriteAt(ctx, makeCanaryBlock(testID, 0, rec.BlockBytes), 0); err != nil {
			return err
		}
		if err := v.Sync(ctx); err != nil {
			return err
		}
		if err := assertCanaryBytes(ctx, v, rec); err != nil {
			return err
		}
		if err := v.Finalize(ctx, key, rec.Size, rec.SHA256); err != nil {
			return err
		}
		if err := assertCanaryFinal(ctx, store, rec, key); err != nil {
			return err
		}
		fmt.Printf("V101_CANARY_FINAL_VERIFIED bytes=%d source_blocks_retained=yes cleanup=not_requested\n", rec.Size)
	case "canary-resume":
		if v.HasPending() {
			return chunkfs.ErrPending
		}
		if _, exists := v.FinalState(); exists {
			// A committed or unknown final POST requires a separate
			// read-only check/recover, NEVER another publication.
			return chunkfs.ErrPending
		}
		// The process can stop after creating the new durable volume
		// but before completing its initial sparse truncate. Extending
		// the local logical size does not send a cloud PUT.
		if v.Size() > rec.Size {
			return chunkfs.ErrInvalid
		}
		if v.Size() < rec.Size {
			if err := v.Truncate(ctx, rec.Size); err != nil {
				return err
			}
		}
		// All prior acknowledged spans survive in the local journal.
		// Inspect each block and only write missing/different bytes.
		// A failed remote GET is fatal, not evidence of a missing block.
		for off := int64(0); off < rec.Size; off += rec.BlockBytes {
			n := rec.BlockBytes
			if off+n > rec.Size {
				n = rec.Size - off
			}
			expected := makeCanaryBlock(rec.TestID, off/rec.BlockBytes, n)
			current := make([]byte, n)
			read, readErr := v.ReadAt(ctx, current, off)
			if readErr != nil || int64(read) != n {
				return fmt.Errorf("%w: resume read unavailable: %v", chunkfs.ErrPending, readErr)
			}
			if bytes.Equal(current, expected) {
				continue
			}
			written, writeErr := v.WriteAt(ctx, expected, off)
			if writeErr != nil || int64(written) != n {
				return fmt.Errorf("%w: resume write incomplete: %v", chunkfs.ErrPending, writeErr)
			}
		}
		if err := v.Sync(ctx); err != nil {
			return err
		}
		if err := assertCanaryBytes(ctx, v, rec); err != nil {
			return err
		}
		if err := v.Finalize(ctx, key, rec.Size, rec.SHA256); err != nil {
			return err
		}
		if err := assertCanaryFinal(ctx, store, rec, key); err != nil {
			return err
		}
		fmt.Printf("V102_CANARY_RESUMED_AND_VERIFIED bytes=%d source_blocks_retained=yes\n", rec.Size)
	case "canary-recover-block":
		if !v.HasPending() {
			return chunkfs.ErrInvalid
		}
		if err := v.Recover(ctx); err != nil {
			return err
		}
		fmt.Println("V102_CANARY_BLOCK_READONLY_RECOVERY_PASS")
	case "canary-check":
		final, ok := v.FinalState()
		if !ok || !final.Verified || final.Key != key || final.Size != rec.Size || final.SHA256 != rec.SHA256 {
			return chunkfs.ErrPending
		}
		if err := assertCanaryFinal(ctx, store, rec, key); err != nil {
			return err
		}
		if err := assertCanaryBytes(ctx, v, rec); err != nil {
			return err
		}
		fmt.Printf("V101_CANARY_CHECK_PASS bytes=%d gc_done=%t\n", rec.Size, final.GCDone)
	case "canary-cleanup":
		final, ok := v.FinalState()
		if !ok || !final.Verified || final.Key != key {
			return chunkfs.ErrPending
		}
		if err := assertCanaryFinal(ctx, store, rec, key); err != nil {
			return err
		}
		if err := v.GarbageCollect(ctx); err != nil {
			return err
		}
		if err := assertCanaryBytes(ctx, v, rec); err != nil {
			return err
		}
		fmt.Printf("V101_CANARY_SOURCE_CHUNKS_CLEANED active_space_only=true bytes=%d\n", rec.Size)
	case "canary-recover-final":
		if err := v.RecoverFinal(ctx); err != nil {
			return err
		}
		if err := assertCanaryFinal(ctx, store, rec, key); err != nil {
			return err
		}
		fmt.Println("V101_CANARY_READONLY_FINAL_RECOVERY_PASS")
	case "canary-recover-cleanup":
		if err := v.RecoverGC(ctx); err != nil {
			return err
		}
		fmt.Println("V101_CANARY_READONLY_GC_RECOVERY_PASS")
	default:
		return errors.New("unsupported canary action")
	}
	return nil
}
