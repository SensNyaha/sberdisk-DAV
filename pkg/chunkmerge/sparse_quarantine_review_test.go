package chunkmerge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func createV60ReviewFixture(t *testing.T) (string, string, string, string, SparseStageSpec, *stageMockStore) {
	t.Helper()
	manifest, stage, raw, spec, store := stageUploadFixture(t)
	store.objects[testStageTarget] = raw
	m, err := Load(manifest)
	if err != nil {
		t.Fatal(err)
	}
	p := Part{ID: testStageTarget, Offset: spec.Offset, Size: spec.Size, SHA256: spec.SHA256, Verified: true}
	lock, err := AcquireManifestLock(manifest)
	if err != nil {
		t.Fatal(err)
	}
	_, err = createStageUploadIntent(manifest, m, p)
	closeErr := lock.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("intent: %v close: %v", err, closeErr)
	}
	journal := filepath.Join(filepath.Dir(manifest), "sdk-journal")
	if err := os.Mkdir(journal, 0700); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("sberdisk-sandbox-upload-v1\x00" + testStageRoot + "\x00" + testStageTarget))
	marker := filepath.Join(journal, hex.EncodeToString(digest[:])+".pending")
	return manifest, stage, journal, marker, spec, store
}
func writeV60Marker(t *testing.T, marker string, spec SparseStageSpec, digest string) {
	t.Helper()
	sum := filepath.Base(marker)
	info := sdk.PendingUploadInfo{Version: 2, PathDigest: sum[:64],
		ExpectedSize: spec.Size, SourceSHA256: digest, CreatedAt: time.Now().UTC().Add(-time.Minute)}
	payload, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, append(payload, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestV60MatchingJournalAndCloudAreReadOnlyAndRetainQuarantine(t *testing.T) {
	manifest, stage, journal, marker, spec, store := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, spec.SHA256)
	review, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit)
	if err != nil || !review.LocalSourceVerified || review.SDKQuarantine != "recorded_match" ||
		review.CloudVerification != "verified" || review.SDKPendingTotal != 1 || !review.ManualReviewRequired ||
		review.PendingMode != "stage-upload" || review.PendingBytes != spec.Size {
		t.Fatalf("incorrect cross-journal review %+v %v", review, err)
	}
	if store.uploads != 0 || store.verifies != 1 {
		t.Fatalf("review called upload=%d verify=%d", store.uploads, store.verifies)
	}
	if _, err := InspectIntent(manifest); err != nil {
		t.Fatal("app marker cleared", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("SDK marker cleared", err)
	}
	m, err := Load(manifest)
	if err != nil || len(m.Parts) != 0 {
		t.Fatalf("review committed metadata %+v %v", m, err)
	}
}
func TestV60SDKSourceHashUnknownIsNeverDeclaredProven(t *testing.T) {
	manifest, stage, journal, marker, spec, store := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, "")
	review, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit)
	if err != nil || review.SDKQuarantine != "recorded_unknown_source" || review.CloudVerification != "verified" ||
		!review.ManualReviewRequired {
		t.Fatalf("unknown SDK origin wrongly trusted %+v %v", review, err)
	}
}
func TestV60ConflictingSDKJournalPreventsAnyCloudRead(t *testing.T) {
	manifest, stage, journal, marker, spec, store := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, hex.EncodeToString(make([]byte, 32)))
	review, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit)
	if err != nil || review.SDKQuarantine != "recorded_conflict" || review.CloudVerification != "not_checked" ||
		store.verifies != 0 {
		t.Fatalf("conflicting journal reached cloud %+v %v", review, err)
	}
}
func TestV60NoSDKMarkerStillRequiresReview(t *testing.T) {
	manifest, stage, journal, _, _, store := createV60ReviewFixture(t)
	review, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit)
	if err != nil || review.SDKQuarantine != "not_recorded" || review.SDKPendingTotal != 0 ||
		review.CloudVerification != "verified" || !review.ManualReviewRequired {
		t.Fatalf("absence of journal trusted as a success %+v %v", review, err)
	}
}
func TestV60AbsentCloudIsNotVerifiedAndDoesNotChangeEitherJournal(t *testing.T) {
	manifest, stage, journal, marker, spec, store := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, spec.SHA256)
	delete(store.objects, testStageTarget)
	review, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit)
	if err != nil || review.CloudVerification != "not_verified" || review.SDKQuarantine != "recorded_match" {
		t.Fatalf("missing provider accepted %+v %v", review, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("journal deleted", err)
	}
}
func TestV60BadSizeCorruptStageAndNoPendingAreFailClosed(t *testing.T) {
	manifest, stage, journal, marker, spec, store := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, spec.SHA256)
	if _, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, spec.Size-1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("oversized target checked: %v", err)
	}
	if store.verifies != 0 {
		t.Fatal("over-budget reached provider")
	}
	if err := os.WriteFile(sparseBlockPath(stage, 0), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt local block accepted: %v", err)
	}
	if store.verifies != 0 {
		t.Fatal("bad local block triggered cloud GET")
	}
	if err := os.Remove(intentPath(manifest)); err != nil {
		t.Fatal(err)
	} // test-only cleanup
	if _, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing app intent accepted: %v", err)
	}
}

type v60MutatingReadOnlyStore struct {
	*stageMockStore
	mutate func()
}

func (s *v60MutatingReadOnlyStore) Verify(ctx context.Context, id string, size int64, sha string) error {
	s.mutate()
	return s.stageMockStore.Verify(ctx, id, size, sha)
}
func (s *v60MutatingReadOnlyStore) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	return s.stageMockStore.Open(ctx, id)
}
func TestV60JournalChangedDuringCloudReadbackIsNotAccepted(t *testing.T) {
	manifest, stage, journal, marker, spec, store := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, spec.SHA256)
	s := &v60MutatingReadOnlyStore{stageMockStore: store, mutate: func() {
		payload, err := os.ReadFile(marker)
		if err != nil {
			t.Fatal(err)
		}
		var record sdk.PendingUploadInfo
		if err := json.Unmarshal(payload, &record); err != nil {
			t.Fatal(err)
		}
		record.SourceSHA256 = ""
		changed, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker, changed, 0600); err != nil {
			t.Fatal(err)
		}
	}}
	_, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, s, DefaultStageLimit)
	if !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("journal race not detected: %v", err)
	}
}
func TestV60CorruptUnrelatedSDKMarkerIsHardError(t *testing.T) {
	manifest, stage, journal, marker, spec, store := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, spec.SHA256)
	if err := os.WriteFile(filepath.Join(journal, "invalid.pending"), []byte("unsafe"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, store, DefaultStageLimit); err == nil {
		t.Fatal("unrelated corrupt quarantine was ignored")
	}
	if store.verifies != 0 {
		t.Fatal("cloud GET issued with invalid local SDK journal")
	}
}

func TestV60StageGuardRemainsHeldDuringRemoteVerification(t *testing.T) {
	manifest, stage, journal, marker, spec, store := createV60ReviewFixture(t)
	writeV60Marker(t, marker, spec, spec.SHA256)
	guardHeld := false
	s := &v60MutatingReadOnlyStore{stageMockStore: store, mutate: func() {
		_, err := AcquireManifestLock(sparseGuard(stage))
		if errors.Is(err, ErrManifestBusy) {
			guardHeld = true
		}
	}}
	review, err := ReviewSparseUploadQuarantine(context.Background(), manifest, stage, testStageRoot, journal, s, DefaultStageLimit)
	if err != nil || review.CloudVerification != "verified" || !guardHeld {
		t.Fatalf("stage was mutable during remote review: %+v %v held=%t", review, err, guardHeld)
	}
	if _, err := InspectSparseStage(context.Background(), stage); err != nil {
		t.Fatalf("review leaked stage lock: %v", err)
	}
}
