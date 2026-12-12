package chunkfs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicationBoundLifecycleColdAndForeignOwner(t *testing.T) {
	ctx := context.Background()
	v, store, data, dir := finalFixture(t)
	defer func() { v.Close() }()
	key := "files/torrent/subdir/ordinary.bin"
	if err := v.BindPublication(ctx, key); err != nil {
		t.Fatal(err)
	}
	review, err := v.InspectReferences()
	if err != nil || review.PublicationKey != key {
		t.Fatal("route review", err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.BindPublication(ctx, key); err != nil {
		t.Fatal("idempotent route", err)
	}
	if err := v.BindPublication(ctx, "files/other.bin"); !errors.Is(err, ErrInvalid) {
		t.Fatal("route rebound", err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("same/foreign bind changed manifest")
	}
	v.Close()
	v, err = Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil || v.PublicationKey() != key {
		t.Fatal("route lost before final", err)
	}
	if err = v.Finalize(ctx, "final/"+v.VolumeID()+"/ordinary.bin", int64(len(data)), digest(data)); !errors.Is(err, ErrInvalid) {
		t.Fatal("bound volume used legacy route", err)
	}
	if err = v.Finalize(ctx, key, int64(len(data)), digest(data)); err != nil {
		t.Fatal(err)
	}
	if err = v.GarbageCollect(ctx); err != nil {
		t.Fatal(err)
	}
	if refs, err := v.InspectReferences(); err != nil || len(refs.References) != 0 {
		t.Fatal("sources not retired", err)
	}
	v.Close()
	v, err = Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, len(data))
	if n, err := v.ReadAt(ctx, out, 0); err != nil || n != len(data) || !bytes.Equal(out, data) {
		t.Fatal("cold ordinary read", err)
	}
	p := Publication{VolumeID: v.VolumeID(), Key: key, Size: int64(len(data)), SHA256: digest(data)}
	p.VolumeID = strings.Repeat("b", 32)
	if r, err := store.OpenPublished(ctx, p); !errors.Is(err, ErrPending) {
		if r != nil {
			r.Close()
		}
		t.Fatal("matching content adopted by foreign volume", err)
	}
	// Removing original evidence never makes a verified/pruned file adoptable.
	proofFile, _ := store.target(publicationReceiptKey(key))
	if err := os.Remove(proofFile); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ReadAt(ctx, out, 0); !errors.Is(err, ErrPending) {
		t.Fatal("cold read ignored lost origin", err)
	}
}

func TestFinalAdmissionRefusalPreservesCleanVolumeAndRoute(t *testing.T) {
	const block = 4096
	for _, name := range []string{"legacy", "ordinary"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			base := t.TempDir()
			remote := OfflineStore{Root: filepath.Join(base, "cloud")}
			budget, err := NewTransferBudget(remote, filepath.Join(base, "budget"), "final-admission", 4*block, block, block)
			if err != nil {
				t.Fatal(err)
			}
			defer budget.Close()
			dir := filepath.Join(base, "volume")
			v := createVolume(t, dir, budget, block, block)
			t.Cleanup(func() { v.Close() })
			data := bytes.Repeat([]byte{0x5a}, block)
			if n, err := v.WriteAt(ctx, data, 0); n != len(data) || err != nil {
				t.Fatalf("source write: %d %v", n, err)
			}
			if err := v.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			key := "final/" + v.VolumeID() + "/original.bin"
			wantRefusalOps, wantFinalOps := uint64(4), uint64(8)
			route := ""
			if name == "ordinary" {
				route = "files/torrent/original.bin"
				key = route
				if err := v.BindPublication(ctx, key); err != nil {
					t.Fatal(err)
				}
				wantRefusalOps, wantFinalOps = 5, 10 // One metadata admission per finalization.
			}
			manifest := filepath.Join(dir, "manifest.json")
			before, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if err := v.Finalize(ctx, key, block, digest(data)); !errors.Is(err, ErrBudget) || errors.Is(err, ErrPending) {
				t.Fatalf("known final admission refusal quarantined the volume: %v", err)
			}
			if after, err := os.ReadFile(manifest); err != nil || !bytes.Equal(after, before) {
				t.Fatal("denied final changed the manifest or bound route", err)
			}
			target, err := remote.target(key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("denied upload reached the store", err)
			}
			if stats := budget.Stats(); stats.ReservedBytes != 4*block || stats.AttemptedOps != wantRefusalOps {
				t.Fatal("denied upload changed payload accounting", stats)
			}
			if err := v.Close(); err != nil {
				t.Fatal(err)
			}
			v = createVolume(t, dir, budget, block, block)
			if _, exists := v.FinalState(); exists || v.PublicationKey() != route {
				t.Fatal("reopened volume lost its route or retained a final intent")
			}
			if err := budget.IncreaseLimit(ctx, budgetReviewSHA(t, budget), 8*block); err != nil {
				t.Fatal(err)
			}
			if err := v.Finalize(ctx, key, block, digest(data)); err != nil {
				t.Fatal(err)
			}
			if final, ok := v.FinalState(); !ok || !final.Verified || final.SHA256 != digest(data) {
				t.Fatal("first admitted final did not verify", final)
			}
			if stats := budget.Stats(); stats.ReservedBytes != 8*block || stats.AttemptedOps != wantFinalOps {
				t.Fatal("reopen and first admitted final changed prior accounting", stats)
			}
		})
	}
}

type publicationLostResponse struct {
	OfflineStore
	withoutReceipt bool
	puts           int
}

func (s *publicationLostResponse) PutPublishedOnce(ctx context.Context, p Publication, r io.Reader) error {
	s.puts++
	var err error
	if s.withoutReceipt {
		err = s.putFinalStream(ctx, p.Key, p.Size, r)
	} else {
		err = s.OfflineStore.PutPublishedOnce(ctx, p, r)
	}
	if err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}
func TestPublicationRecoveryRequiresOriginalReceiptNoReplay(t *testing.T) {
	for _, without := range []bool{false, true} {
		t.Run(map[bool]string{false: "receipt-durable", true: "receipt-missing"}[without], func(t *testing.T) {
			ctx := context.Background()
			v, cloud, data, dir := finalFixture(t)
			v.Close()
			store := &publicationLostResponse{OfflineStore: cloud, withoutReceipt: without}
			v, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
			if err != nil {
				t.Fatal(err)
			}
			key := "files/recovered.bin"
			if err = v.BindPublication(ctx, key); err != nil {
				t.Fatal(err)
			}
			if err = v.Finalize(ctx, key, int64(len(data)), digest(data)); !errors.Is(err, ErrPending) {
				t.Fatal("lost response accepted", err)
			}
			v.Close()
			v, err = Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			before, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
			err = v.RecoverFinal(ctx)
			if without {
				if !errors.Is(err, ErrPending) {
					t.Fatal("matching bytes adopted without origin", err)
				}
				after, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
				if !bytes.Equal(before, after) {
					t.Fatal("refused recovery changed evidence")
				}
			} else if err != nil {
				t.Fatal("GET-only confirmed recovery", err)
			}
			if err = v.Finalize(ctx, key, int64(len(data)), digest(data)); without && !errors.Is(err, ErrPending) || !without && err != nil {
				t.Fatal("final intent replay/idempotence", err)
			}
			if store.puts != 1 {
				t.Fatal("uncertain POST repeated")
			}
		})
	}
}

type settlementAuditReader struct {
	io.Reader
	closeErr error
}

func (r settlementAuditReader) Close() error { return r.closeErr }

func TestPublishedReadCloseTagsOnlyIdentityLookupFailure(t *testing.T) {
	lookupErr := errors.New("private lookup failure")
	r := &publishedReadCloser{
		ReadCloser: io.NopCloser(strings.NewReader("complete body")),
		verify:     func() error { return lookupErr },
	}
	err := r.Close()
	if !errors.Is(err, errPublishedIdentityRead) || !errors.Is(err, lookupErr) || !retryableFinalReadTransport(err) {
		t.Fatal("identity lookup failure was not preserved and marked retryable", err)
	}
	if retryableFinalReadTransport(errors.New("unmarked close failure")) {
		t.Fatal("unrelated close failure became retryable")
	}
}

type settlementAuditStore struct {
	*publicationLostResponse
	data     []byte
	closeErr error
	settled  bool
}

func (s *settlementAuditStore) OpenPublishedRecovery(context.Context, Publication) (io.ReadCloser, func() error, error) {
	return settlementAuditReader{bytes.NewReader(s.data), s.closeErr}, func() error { s.settled = true; return nil }, nil
}

func TestPublicationSettlementRequiresFullDigestAndCloseProof(t *testing.T) {
	for _, failure := range []string{"wrong-content", "changed-at-close"} {
		t.Run(failure, func(t *testing.T) {
			ctx := context.Background()
			v, cloud, data, dir := finalFixture(t)
			v.Close()
			store := &settlementAuditStore{publicationLostResponse: &publicationLostResponse{OfflineStore: cloud}, data: bytes.Clone(data)}
			if failure == "wrong-content" {
				store.data[0] ^= 1
			} else {
				store.closeErr = ErrCorrupt
			}
			v, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
			if err != nil {
				t.Fatal(err)
			}
			defer v.Close()
			const key = "files/recovery-check.bin"
			if err := v.BindPublication(ctx, key); err != nil {
				t.Fatal(err)
			}
			if err := v.Finalize(ctx, key, int64(len(data)), digest(data)); !errors.Is(err, ErrPending) {
				t.Fatal("test requires unresolved final intent", err)
			}
			if err := v.RecoverFinal(ctx); !errors.Is(err, ErrCorrupt) || store.settled || store.puts != 1 {
				t.Fatal("failed cloud proof advanced the publication", err)
			}
			if final, ok := v.FinalState(); !ok || final.Verified {
				t.Fatal("failed recovery changed the final intent")
			}
		})
	}
}

func TestPublicationManifestAndLegacyContracts(t *testing.T) {
	ctx := context.Background()
	v, store, data, dir := finalFixture(t)
	defer func() { v.Close() }()
	for _, key := range []string{"files/", "files//a", "files/../a", "files/a/./b", "/files/a", "final/abc/a", "files/a\\b", "files/a\x00b", "files/" + strings.Repeat("x", 250)} {
		if err := v.BindPublication(ctx, key); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid route accepted", err)
		}
	}
	if v.PublicationKey() != "" {
		t.Fatal("invalid proposal changed legacy route")
	}
	if err := v.Finalize(ctx, "files/unbound.bin", int64(len(data)), digest(data)); !errors.Is(err, ErrInvalid) {
		t.Fatal("unbound ordinary final", err)
	}
	if err := store.PutStreamOnce(ctx, "files/bypass.bin", 1, strings.NewReader("x")); !errors.Is(err, ErrInvalid) {
		t.Fatal("legacy create accepted ordinary route", err)
	}
	if _, err := store.OpenFinal(ctx, "files/bypass.bin"); !errors.Is(err, ErrInvalid) {
		t.Fatal("legacy reader accepted ordinary route", err)
	}
	if err := v.BindPublication(ctx, "files/bound.bin"); err != nil {
		t.Fatal(err)
	}
	v.Close()
	original, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	for _, mode := range []string{"version-downgrade", "missing-route", "wrong-route", "future-version"} {
		var m manifest
		if json.Unmarshal(original, &m) != nil {
			t.Fatal("fixture")
		}
		switch mode {
		case "version-downgrade":
			m.Version = 1
		case "missing-route":
			m.PublicationKey = ""
		case "wrong-route":
			m.PublicationKey = "chunkfs/escape"
		case "future-version":
			m.Version = 3
		}
		body, _ := json.Marshal(m)
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), body, 0600); err != nil {
			t.Fatal(err)
		}
		if bad, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096}); err == nil {
			bad.Close()
			t.Fatal("invalid/mixed manifest accepted", mode)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), original, 0600); err != nil {
		t.Fatal(err)
	}
	v, err := Open(Options{Dir: dir, Store: store, BlockBytes: 4096, MaxStageBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
}

func TestPublicationOwnerContextSeparatesFields(t *testing.T) {
	base := Publication{VolumeID: strings.Repeat("a", 32), Key: "files/torrent/a.bin", Size: 4096, SHA256: digest([]byte("trusted"))}
	original, err := base.OwnerSHA256()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{original: true}
	for _, p := range []Publication{{strings.Repeat("b", 32), base.Key, base.Size, base.SHA256}, {base.VolumeID, "files/torrent/b.bin", base.Size, base.SHA256}, {base.VolumeID, base.Key, 4097, base.SHA256}, {base.VolumeID, base.Key, base.Size, digest([]byte("other"))}} {
		h, err := p.OwnerSHA256()
		if err != nil || seen[h] {
			t.Fatal("owner context alias", err)
		}
		seen[h] = true
	}
}
