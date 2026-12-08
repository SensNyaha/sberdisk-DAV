//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/chunkfs"
)

// A one-shot fault for the first immutable block PUT. With commit=true the
// backend receives the object but the receipt is lost. With commit=false
// the backend never receives the bytes. Both cases must fail closed.
type uncertainCanaryBlockCloud struct {
	*uncertainCanaryCloud
	mu            sync.Mutex
	blockAttempts map[string]int
	failOnce      bool
	commit        bool
}

func (s *uncertainCanaryBlockCloud) PutOnce(ctx context.Context, key string, p []byte) error {
	s.mu.Lock()
	if s.blockAttempts == nil {
		s.blockAttempts = map[string]int{}
	}
	s.blockAttempts[key]++
	fail := s.failOnce
	if fail {
		s.failOnce = false
	}
	commit := s.commit
	s.mu.Unlock()
	if fail && !commit {
		return errors.New("simulated immutable PUT did not reach server")
	}
	if err := s.OfflineStore.PutOnce(ctx, key, p); err != nil {
		return err
	}
	if fail {
		return errors.New("simulated immutable PUT committed but response lost")
	}
	return nil
}
func (s *uncertainCanaryBlockCloud) totalBlockAttempts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, n := range s.blockAttempts {
		count += n
	}
	return count
}
func TestV102CanaryRecoverBlockThenResumeWithoutRepeatingUncertainPUT(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	cloud := &uncertainCanaryBlockCloud{uncertainCanaryCloud: &uncertainCanaryCloud{
		OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(root, "mock-cloud")}},
		failOnce: true, commit: true}
	const id = "v101resume123456"
	const size int64 = 1 << 20
	const block int64 = 65536
	const stage int64 = 256 << 10
	const maxFinal int64 = 8 << 20
	ctx := context.Background()
	err := canaryAction(ctx, "canary-write", state, id, size, block, stage, maxFinal, cloud)
	if !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("missing upload response not quarantined: %v", err)
	}
	if cloud.totalBlockAttempts() != 1 {
		t.Fatalf("expected one uncertain PUT, got %d", cloud.totalBlockAttempts())
	}
	if err := canaryAction(ctx, "canary-resume", state, id, size, block, stage, maxFinal, cloud); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("resume bypassed unresolved PUT: %v", err)
	}
	if cloud.totalBlockAttempts() != 1 {
		t.Fatal("resume repeated uncertain block upload")
	}
	if err := canaryAction(ctx, "canary-recover-block", state, id, size, block, stage, maxFinal, cloud); err != nil {
		t.Fatalf("remote committed block not independently verified: %v", err)
	}
	if cloud.totalBlockAttempts() != 1 {
		t.Fatal("recovery issued another cloud PUT")
	}
	if err := canaryAction(ctx, "canary-recover-block", state, id, size, block, stage, maxFinal, cloud); !errors.Is(err, chunkfs.ErrInvalid) {
		t.Fatalf("second reconciliation unexpectedly accepted: %v", err)
	}
	if err := canaryAction(ctx, "canary-resume", state, id, size, block, stage, maxFinal, cloud); err != nil {
		t.Fatalf("resuming known-good blocks: %v", err)
	}
	if err := canaryAction(ctx, "canary-check", state, id, size, block, stage, maxFinal, cloud); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(ctx, "canary-resume", state, id, size, block, stage, maxFinal, cloud); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("repeated final publication not blocked: %v", err)
	}
	if err := canaryAction(ctx, "canary-cleanup", state, id, size, block, stage, maxFinal, cloud); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(ctx, "canary-check", state, id, size, block, stage, maxFinal, cloud); err != nil {
		t.Fatal(err)
	}
	cloud.mu.Lock()
	for k, n := range cloud.blockAttempts {
		if n != 1 {
			cloud.mu.Unlock()
			t.Fatalf("immutable key %s uploaded %d times", k, n)
		}
	}
	attempts := len(cloud.blockAttempts)
	cloud.mu.Unlock()
	if attempts != int(size/block) {
		t.Fatalf("expected one immutable version per block; got %d", attempts)
	}
	t.Logf("V102_RECOVER_BLOCK_AND_RESUME_NO_DUPLICATE_PUT_PASS immutable_objects=%d", attempts)
}
func TestV102CanaryNeverResendsAbsentUncertainBlock(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	cloud := &uncertainCanaryBlockCloud{uncertainCanaryCloud: &uncertainCanaryCloud{
		OfflineStore: chunkfs.OfflineStore{Root: filepath.Join(root, "mock-cloud")}},
		failOnce: true, commit: false}
	const id = "v101notcommitted1234"
	ctx := context.Background()
	const block int64 = 65536
	const size int64 = 1 << 20
	err := canaryAction(ctx, "canary-write", state, id, size, block, 256<<10, 8<<20, cloud)
	if !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("uncommitted PUT not quarantined: %v", err)
	}
	for i := 0; i < 3; i++ {
		err = canaryAction(ctx, "canary-recover-block", state, id, size, block, 256<<10, 8<<20, cloud)
		if !errors.Is(err, chunkfs.ErrPending) {
			t.Fatalf("absent upload treated as confirmed: %v", err)
		}
		if err = canaryAction(ctx, "canary-resume", state, id, size, block, 256<<10, 8<<20, cloud); !errors.Is(err, chunkfs.ErrPending) {
			t.Fatalf("resume bypassed missing cloud object: %v", err)
		}
	}
	if cloud.totalBlockAttempts() != 1 {
		t.Fatalf("attempted unknown POST again: %d", cloud.totalBlockAttempts())
	}
	if cloud.finalPosts != 0 {
		t.Fatal("published final object without verified source")
	}
}
func TestV102CanaryMissingLocalManifestDoesNotCreateNewVolume(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	const id = "v101missingvol1234"
	dir := filepath.Join(state, "canary-"+id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const block int64 = 65536
	const size int64 = 1 << 20
	sha, err := expectedCanary(id, size, block)
	if err != nil {
		t.Fatal(err)
	}
	if err := canaryMetadata(dir, canaryRecord{Version: 1, TestID: id, Size: size, BlockBytes: block, SHA256: sha}); err != nil {
		t.Fatal(err)
	}
	remote := chunkfs.OfflineStore{Root: filepath.Join(root, "remote")}
	for _, action := range []string{"canary-check", "canary-resume", "canary-cleanup", "canary-recover-block"} {
		err := canaryAction(context.Background(), action, state, id, size, block, 256<<10, 8<<20, remote)
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s fabricated lost metadata: %v", action, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "volume")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lost volume recreated unexpectedly: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "remote")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing manifest triggered remote mutation: %v", err)
	}
}
func TestV102CanaryResumeDoesNotWriteWhenReadUnavailable(t *testing.T) {
	// A missing reference must not be mistaken for a blank block, since
	// replaying writes in that case could create a duplicate generation.
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	remote := chunkfs.OfflineStore{Root: filepath.Join(root, "cloud")}
	const id = "v101readerr12345"
	const block int64 = 65536
	err := canaryAction(context.Background(), "canary-write", state, id, 1<<20, block, 256<<10, 8<<20, remote)
	if err != nil {
		t.Fatal(err)
	}
	// Successful finalization forbids resume even if references disappeared.
	if err := canaryAction(context.Background(), "canary-resume", state, id, 1<<20, block, 256<<10, 8<<20, remote); !errors.Is(err, chunkfs.ErrPending) {
		t.Fatalf("sealed canary resumed: %v", err)
	}
}

func TestV102CanaryResumeAfterInterruptedInitialSparseTruncate(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	id := "v101truncation1234"
	dir := filepath.Join(state, "canary-"+id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const block int64 = 65536
	const size int64 = 1 << 20
	sha, err := expectedCanary(id, size, block)
	if err != nil {
		t.Fatal(err)
	}
	if err := canaryMetadata(dir, canaryRecord{Version: 1, TestID: id, Size: size, BlockBytes: block, SHA256: sha}); err != nil {
		t.Fatal(err)
	}
	remote := chunkfs.OfflineStore{Root: filepath.Join(root, "remote")}
	volume, err := chunkfs.Open(chunkfs.Options{Dir: filepath.Join(dir, "volume"), Store: remote,
		BlockBytes: block, MaxStageBytes: 256 << 10, MaxSizeBytes: 8 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if err := volume.Truncate(context.Background(), block); err != nil {
		t.Fatal(err)
	}
	if _, err := volume.WriteAt(context.Background(), makeCanaryBlock(id, 0, block), 0); err != nil {
		t.Fatal(err)
	}
	if err := volume.Close(); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(context.Background(), "canary-resume", state, id, size, block, 256<<10, 8<<20, remote); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(context.Background(), "canary-check", state, id, size, block, 256<<10, 8<<20, remote); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(context.Background(), "canary-cleanup", state, id, size, block, 256<<10, 8<<20, remote); err != nil {
		t.Fatal(err)
	}
	if err := canaryAction(context.Background(), "canary-check", state, id, size, block, 256<<10, 8<<20, remote); err != nil {
		t.Fatal(err)
	}
	t.Log("V102_INITIAL_PARTIAL_SPARSE_TRUNCATE_RECOVERY_PASS")
}
