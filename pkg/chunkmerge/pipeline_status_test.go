package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

const testPipelineRoot = "/_go_sberdisk_rwtest_v59pipeline11"

func pipelineFixture(t *testing.T) (string, string, string, SparseStageSpec) {
	t.Helper()
	raw := make([]byte, 8192)
	for i := range raw {
		raw[i] = byte(i % 251)
	}
	stage, spec := sparseFixture(t, raw, 4096)
	private := t.TempDir()
	if err := os.Chmod(private, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(private, "manifest.json")
	if err := InitializeManifest(manifest, "movie.mkv", spec.Offset+spec.Size); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(private, "sdk-journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	return manifest, stage, journal, spec
}

func TestV59LocalPipelineStatusBeforeAndAfterStageCompletion(t *testing.T) {
	manifest, stage, journal, spec := pipelineFixture(t)
	now := time.Now().UTC()
	status, err := InspectSparsePipelineStatus(manifest, stage, testPipelineRoot, journal, now)
	if err != nil {
		t.Fatal(err)
	}
	if status.ManifestParts != 0 || status.ManifestRemainingBytes != spec.Offset+spec.Size ||
		status.StageReady || status.StagePresentBlocks != 0 || status.Unresolved ||
		status.SDKPendingCount != 0 || status.ApplicationPending {
		t.Fatalf("unexpected empty pipeline state %+v", status)
	}
	for i := 0; i < 2; i++ {
		block := make([]byte, 4096)
		for j := range block {
			block[j] = byte((4096*i + j) % 251)
		}
		if _, err := PutSparseBlock(context.Background(), stage, i, block); err != nil {
			t.Fatal(err)
		}
	}
	status, err = InspectSparsePipelineStatus(manifest, stage, testPipelineRoot, journal, now)
	if err != nil || !status.StageReady || status.StagePresentBlocks != 2 ||
		status.StageReceivedBytes != 8192 || status.Unresolved {
		t.Fatalf("ready stage/empty journals not detected: %+v %v", status, err)
	}
}
func TestV59DetectsBothIndependentPendingJournals(t *testing.T) {
	manifest, stage, journal, spec := pipelineFixture(t)
	m, err := Load(manifest)
	if err != nil {
		t.Fatal(err)
	}
	target := testPipelineRoot + "/candidate.bin"
	part := Part{ID: target, Offset: spec.Offset, Size: spec.Size, SHA256: spec.SHA256, Verified: true}
	if _, err := createStageUploadIntent(manifest, m, part); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("sberdisk-sandbox-upload-v1\x00" + testPipelineRoot + "\x00" + target))
	digest := hex.EncodeToString(sum[:])
	marker := sdk.PendingUploadInfo{Version: 2, PathDigest: digest, ExpectedSize: spec.Size,
		SourceSHA256: spec.SHA256, CreatedAt: time.Now().UTC().Add(-2 * time.Hour)}
	data, err := json.Marshal(marker)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(journal, digest+".pending"), append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	status, err := InspectSparsePipelineStatus(manifest, stage, testPipelineRoot, journal, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if !status.ApplicationPending || status.ApplicationPendingMode != "stage-upload" ||
		status.ApplicationPendingBytes != spec.Size || status.SDKPendingCount != 1 ||
		status.SDKMissingSourceDigest != 0 || status.SDKPendingBytesKnown != spec.Size ||
		status.SDKOverReviewAge != 1 || !status.SDKAlert || !status.Unresolved {
		t.Fatalf("dual quarantine misreported: %+v", status)
	}
	// Releasing the APPLICATION marker does not release the SDK quarantine.
	if err := os.Remove(intentPath(manifest)); err != nil {
		t.Fatal(err)
	} // test-only, no cloud action
	status, err = InspectSparsePipelineStatus(manifest, stage, testPipelineRoot, journal, time.Now().UTC())
	if err != nil || status.ApplicationPending || !status.Unresolved || status.SDKPendingCount != 1 {
		t.Fatalf("SDK quarantine hidden after app marker cleared: %+v %v", status, err)
	}
}
func TestV59InvalidSDKMarkerIsHardError(t *testing.T) {
	manifest, stage, journal, _ := pipelineFixture(t)
	if err := os.WriteFile(filepath.Join(journal, "not-a-sha.pending"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSparsePipelineStatus(manifest, stage, testPipelineRoot, journal, time.Now().UTC()); err == nil {
		t.Fatal("corrupt SDK journal silently ignored")
	}
}
func TestV59ManifestGuardRefusesStatus(t *testing.T) {
	manifest, stage, journal, _ := pipelineFixture(t)
	lock, err := AcquireManifestLock(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSparsePipelineStatus(manifest, stage, testPipelineRoot, journal, time.Now().UTC()); !errors.Is(err, ErrManifestBusy) {
		t.Fatalf("active mutation allowed status snapshot: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}
