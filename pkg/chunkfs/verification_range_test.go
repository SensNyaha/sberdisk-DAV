package chunkfs

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
)

type verificationRangeStore struct {
	OfflineStore
	fails int
	gets  int
}

func (s *verificationRangeStore) Get(ctx context.Context, key string) ([]byte, error) {
	s.gets++
	if s.fails > 0 {
		s.fails--
		return nil, &blockReadPhaseError{"download_body", ErrSignedBlockReadTimeout}
	}
	return s.OfflineStore.Get(ctx, key)
}

func TestVerificationRangeReadPolicyAndLedger(t *testing.T) {
	const block = 4096
	for _, tc := range []struct {
		name   string
		verify bool
		fails  int
		limit  int64
		gets   int
		want   error
	}{
		{"ordinary_unchanged", false, 1, 4 * block, 1, ErrSignedBlockReadTimeout},
		{"review_retry", true, 1, 4 * block, 2, nil},
		{"persistent", true, 2, 4 * block, 2, ErrSignedBlockReadTimeout},
		{"budget", true, 1, 3 * block, 1, ErrBudget},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			store := &verificationRangeStore{OfflineStore: OfflineStore{Root: filepath.Join(dir, "cloud")}}
			b, e := NewTransferBudget(store, filepath.Join(dir, "ledger"), "/_go_sberdisk_rwtest_range", tc.limit, block, block)
			if e != nil {
				t.Fatal(e)
			}
			defer b.Close()
			v := createVolume(t, filepath.Join(dir, "volume"), b, block, block)
			defer v.Close()
			data := bytes.Repeat([]byte{0x73}, block)
			if n, e := v.WriteAt(t.Context(), data, 0); n != block || e != nil {
				t.Fatal(n, e)
			}
			if e = v.Sync(t.Context()); e != nil {
				t.Fatal(e)
			}
			rev, e := v.StagedVerificationRevision()
			if e != nil {
				t.Fatal(e)
			}
			before := b.Stats()
			store.gets = 0
			store.fails = tc.fails
			out := make([]byte, block)
			read := v.ReadAt
			if tc.verify {
				read = v.ReadForVerificationAt
			}
			n, e := read(t.Context(), out, 0)
			if !errors.Is(e, tc.want) || store.gets != tc.gets {
				t.Fatal(n, e, store.gets)
			}
			if tc.want == nil && (n != block || !bytes.Equal(data, out)) {
				t.Fatal("wrong bytes")
			}
			if tc.want != nil && n != 0 {
				t.Fatal("failed block escaped")
			}
			after := b.Stats()
			if after.ReservedBytes-before.ReservedBytes != int64(tc.gets)*block || after.AttemptedOps-before.AttemptedOps != uint64(tc.gets) {
				t.Fatal("ledger", before, after)
			}
			if now, e := v.StagedVerificationRevision(); e != nil || now != rev {
				t.Fatal("snapshot changed", e)
			}
		})
	}
}

func TestVerificationRangeRejectsUnsettledSnapshot(t *testing.T) {
	const block = 4096
	v := createVolume(t, filepath.Join(t.TempDir(), "vol"), OfflineStore{Root: t.TempDir()}, block, block)
	defer v.Close()
	if n, e := v.WriteAt(t.Context(), []byte("stage"), 0); n != 5 || e != nil {
		t.Fatal(n, e)
	}
	out := make([]byte, 5)
	if n, e := v.ReadForVerificationAt(t.Context(), out, 0); n != 5 || e != nil || string(out) != "stage" {
		t.Fatal(n, e)
	}
	v.m.Pending = &Intent{}
	if n, e := v.ReadForVerificationAt(t.Context(), out, 0); n != 0 || !errors.Is(e, ErrPending) {
		t.Fatal(n, e)
	}
	if n, e := v.ReadAt(t.Context(), out, 0); n != 5 || e != nil {
		t.Fatal("ordinary pending read changed", n, e)
	}
	v.m.Pending = nil
	v.m.Final = &FinalRecord{}
	if n, e := v.ReadForVerificationAt(t.Context(), out, 0); n != 0 || !errors.Is(e, ErrPending) {
		t.Fatal(n, e)
	}
	v.m.Final = nil
	if n, e := v.ReadForVerificationAt(nil, out, 0); n != 0 || !errors.Is(e, ErrInvalid) {
		t.Fatal(n, e)
	}
}
