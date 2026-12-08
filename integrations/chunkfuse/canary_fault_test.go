//go:build linux

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

type uncertainCanaryCloud struct {
	chunkfs.OfflineStore
	mu         sync.Mutex
	loseFinal  bool
	loseDelete bool
	finalPosts int
	deleteOps  int
}

func (s *uncertainCanaryCloud) PutStreamOnce(ctx context.Context, key string, n int64, r io.Reader) error {
	s.mu.Lock()
	s.finalPosts++
	lose := s.loseFinal
	s.loseFinal = false
	s.mu.Unlock()
	if err := s.OfflineStore.PutStreamOnce(ctx, key, n, r); err != nil {
		return err
	}
	if lose {
		return errors.New("simulated upload committed, response lost")
	}
	return nil
}
func (s *uncertainCanaryCloud) DeleteChunk(ctx context.Context, key string) error {
	s.mu.Lock()
	s.deleteOps++
	lose := s.loseDelete
	s.loseDelete = false
	s.mu.Unlock()
	if err := s.OfflineStore.DeleteChunk(ctx, key); err != nil {
		return err
	}
	if lose {
		return errors.New("simulated deletion committed, response lost")
	}
	return nil
}
func TestV101CanaryAmbiguousUploadAndDeleteRecovery(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	remote := &uncertainCanaryCloud{OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}, loseFinal: true, loseDelete: true}
	const id = "v101failure777"
	const size int64 = 1 << 20
	const block int64 = 65536
	const stage int64 = 256 << 10
	const maxFinal int64 = 8 << 20
	err := canaryAction(ctx, "canary-write", state, id, size, block, stage, maxFinal, remote)
	if !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("lost final response was not quarantined: %v", err)
	}
	if remote.finalPosts != 1 {
		t.Fatalf("unexpected number of final upload attempts: %d", remote.finalPosts)
	}
	if err := canaryAction(ctx, "canary-write", state, id, size, block, stage, maxFinal, remote); !errors.Is(err, os.ErrExist) {
		t.Fatalf("repeat canary-write didn't fail closed: %v", err)
	}
	if remote.finalPosts != 1 {
		t.Fatal("ambiguous final upload repeated")
	}
	if err := canaryAction(ctx, "canary-check", state, id, size, block, stage, maxFinal, remote); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("unverified final incorrectly accepted: %v", err)
	}
	if err := canaryAction(ctx, "canary-recover-final", state, id, size, block, stage, maxFinal, remote); err != nil {
		t.Fatal(err)
	}
	if remote.finalPosts != 1 {
		t.Fatal("reconciliation performed another final POST")
	}
	err = canaryAction(ctx, "canary-cleanup", state, id, size, block, stage, maxFinal, remote)
	if !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("lost delete reply was not quarantined: %v", err)
	}
	first := remote.deleteOps
	if err := canaryAction(ctx, "canary-cleanup", state, id, size, block, stage, maxFinal, remote); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("ambiguous delete retried or discarded quarantine: %v", err)
	}
	if remote.deleteOps != first {
		t.Fatal("uncertain chunk deletion repeated")
	}
	if err := canaryAction(ctx, "canary-recover-cleanup", state, id, size, block, stage, maxFinal, remote); err != nil {
		t.Fatal(err)
	}
	if remote.deleteOps != first {
		t.Fatal("read-only delete reconciliation mutated cloud")
	}
	if err := canaryAction(ctx, "canary-cleanup", state, id, size, block, stage, maxFinal, remote); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(ctx, "canary-check", state, id, size, block, stage, maxFinal, remote); err != nil {
		t.Fatal(err)
	}
	t.Logf("V101_CANARY_LOST_UPLOAD_DELETE_RECEIPT_RECOVERY_PASS final_posts=%d deletes=%d", remote.finalPosts, remote.deleteOps)
}

func TestV101CanaryBudgetExhaustionNeverTriggersAutomaticRetry(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	remote := chunkfs.OfflineStore{Root: filepath.Join(root, "remote")}
	const block int64 = 65536
	const cap int64 = 1 << 20
	meter, err := chunkfs.NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v101budget", cap, block, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	id := "v101budget123456"
	err = canaryAction(ctx, "canary-write", state, id, 1<<20, block, 256<<10, 8<<20, meter)
	if !errors.Is(err, chunkfs.ErrBudget) || errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("expected refusal before the PUT was dispatched: %v", err)
	}
	snapshot := meter.Stats()
	if snapshot.ReservedBytes != cap || snapshot.AttemptedOps != uint64(cap/block) {
		t.Fatalf("unexpected cumulative budget: %+v", snapshot)
	}
	v, err := chunkfs.Open(chunkfs.Options{Dir: filepath.Join(state, "canary-"+id, "volume"),
		Store: meter, BlockBytes: block, MaxStageBytes: 256 << 10})
	if err != nil {
		t.Fatal(err)
	}
	if pending, staged, committed := v.HasPending(), v.StageBytes(), len(v.RemoteBlocks()); pending || staged == 0 || committed != int(cap/(2*block)) {
		v.Close()
		t.Fatalf("refusal changed staged or committed evidence: pending=%t staged=%d committed=%d", pending, staged, committed)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(ctx, "canary-write", state, id, 1<<20, block, 256<<10, 8<<20, meter); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate partial canary was allowed: %v", err)
	}
	if meter.Stats() != snapshot {
		t.Fatal("blocked duplicate test changed cumulative accounting")
	}
	if err := meter.Close(); err != nil {
		t.Fatal(err)
	}
	meter, err = chunkfs.NewTransferBudget(remote, state, "/_go_sberdisk_rwtest_v101budget", cap, block, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer meter.Close()
	if meter.Stats() != snapshot {
		t.Fatal("partial canary budget did not survive process restart")
	}
}
