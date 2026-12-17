package chunkfs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Do not infer this capability from a generic Store or an HTTP 404. Only
// the local emulator atomically links immutable objects into its namespace.
func localOfflineStore(store Store) (OfflineStore, bool) {
	switch s := store.(type) {
	case OfflineStore:
		return s, true
	case *ReadCache:
		return localOfflineStore(s.underlying)
	case *NetworkStore:
		return localOfflineStore(s.underlying)
	default:
		return OfflineStore{}, false
	}
}

func (s OfflineStore) proveAbsent(key string) error {
	target, err := s.target(key)
	if err != nil {
		return err
	}
	root, err := os.Lstat(s.Root)
	if err != nil {
		return err
	}
	if !root.IsDir() {
		return ErrInvalid
	}
	relative, err := filepath.Rel(s.Root, target)
	if err != nil {
		return err
	}
	path := s.Root
	parts := strings.Split(relative, string(os.PathSeparator))
	for i, part := range parts {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if i == len(parts)-1 || !info.IsDir() {
			return ErrPending
		}
	}
	return ErrPending
}

// The normal namespace and volume locks are already held. No PUT occurs in
// recovery; a later flush can write the reconstructed block under a new key.
func (v *Volume) releaseAbsentOfflineIntent(ctx context.Context, local OfflineStore) error {
	p := v.m.Pending
	var predecessor [][]byte
	if ref, ok := v.m.Blocks[strconv.FormatInt(p.Block, 10)]; ok {
		data, err := readImmutableBlockWithRetry(ctx, v.store, ref.Key, blockReadWithSignedTimeout)
		if err != nil {
			return err
		}
		predecessor = append(predecessor, data)
	}
	plan, err := v.reviewPendingBlockRotation(predecessor...)
	if err != nil {
		return err
	}
	if err = local.proveAbsent(plan.Intent.Key); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	m := v.m
	m.Pending = nil
	m.Seq++
	if err = v.save(m); err != nil {
		return err
	}
	v.pendingCause = nil
	return nil
}
