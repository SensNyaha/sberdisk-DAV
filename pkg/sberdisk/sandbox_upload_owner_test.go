package sberdisk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type ownerContextLostResponse struct{ next http.RoundTripper }

func (tr ownerContextLostResponse) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := tr.next.RoundTrip(r)
	if err == nil && r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/upload/file/") {
		response.Body.Close() // provider accepted it; caller never observes success
		return nil, io.ErrUnexpectedEOF
	}
	return response, err
}

func TestOwnedUploadCallerContextLostResponseRetainsIntent(t *testing.T) {
	owner := strings.Repeat("a", 64)
	w, full, data, posts := ownedUploadFixtureWithOwner(t, false, owner)
	transport := w.c.uploadHTTPClient.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	w.c.uploadHTTPClient.Transport = ownerContextLostResponse{next: transport}
	_, err := w.UploadOwnedFor(context.Background(), full, "application/octet-stream", owner, int64(len(data)), bytes.NewReader(data))
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
		t.Fatal("lost receipt was retried or accepted", err)
	}
	pending, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
	if err != nil || pending.Version != 3 || pending.OwnerSHA256 != owner || !validPendingDigest(pending.SourceSHA256) {
		t.Fatal("lost caller intent", err)
	}
	if entry, err := w.c.Find(context.Background(), full); err != nil || entry.ID != 83 {
		t.Fatal("applied upload fixture not visible", err)
	}
	before, err := os.ReadFile(w.journal.marker(full))
	if err != nil {
		t.Fatal(err)
	}
	w2 := persistentMockWriter(t, w.c.endpoint, w.journal.dir)
	if _, err = w2.UploadOwnedFor(context.Background(), full, "application/octet-stream", owner, int64(len(data)), forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
		t.Fatal("new writer replayed lost response", err)
	}
	if _, err = ReadSandboxOwnedUploadFor(w.root, w.journal.dir, full, 83, owner); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("visible matching object invented receipt", err)
	}
	after, err := os.ReadFile(w.journal.marker(full))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("lost-response intent changed", err)
	}
}

func TestOwnedUploadCallerContextConfirmedAndWriterFreeRead(t *testing.T) {
	owner := strings.Repeat("a", 64)
	w, full, data, posts := ownedUploadFixtureWithOwner(t, false, owner)
	entry, err := w.UploadOwnedFor(context.Background(), full, "application/octet-stream", owner, int64(len(data)), bytes.NewReader(data))
	if err != nil || entry.ID != 83 || posts.Load() != 2 {
		t.Fatal("context upload failed", err)
	}
	r, err := ReadSandboxOwnedUploadFor(w.root, w.journal.dir, full, entry.ID, owner)
	if err != nil || r.Version != 2 || r.OwnerSHA256 != owner || r.FileBytes != int64(len(data)) || !validPendingDigest(r.SourceSHA256) {
		t.Fatal("context receipt mismatch", err)
	}
	raw, err := os.ReadFile(w.journal.ownedUploadPath(full, entry.ID))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range [][]byte{data, []byte(full), []byte("owned-session"), []byte("Authorization")} {
		if bytes.Contains(raw, secret) {
			t.Fatal("context receipt leaked payload/path/session")
		}
	}
	if _, err = ReadSandboxOwnedUploadFor(w.root, w.journal.dir, full, entry.ID, strings.Repeat("b", 64)); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("another caller adopted matching path/bytes", err)
	}
	after, _ := os.ReadFile(w.journal.ownedUploadPath(full, entry.ID))
	if !bytes.Equal(raw, after) || posts.Load() != 2 {
		t.Fatal("context review mutated receipt or used HTTP")
	}
	if _, err = os.Stat(w.journal.marker(full)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("confirmed context upload left pending", err)
	}
}

func TestOwnedUploadJournalBindingBeforeAdapterIO(t *testing.T) {
	w, _, _, posts := ownedUploadFixture(t, false)
	if err := w.CheckUploadJournalBinding(w.root, w.journal.dir); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{w.root + "_foreign", w.journal.dir}, {w.root, w.journal.dir + "-foreign"}, {w.root, ""}} {
		if err := w.CheckUploadJournalBinding(pair[0], pair[1]); !errors.Is(err, ErrSandboxUploadJournalRequired) {
			t.Fatal("foreign journal binding accepted", err)
		}
	}
	var noWriter *SandboxWriter
	if err := noWriter.CheckUploadJournalBinding(w.root, w.journal.dir); !errors.Is(err, ErrSandboxUploadJournalRequired) {
		t.Fatal("nil binding", err)
	}
	if posts.Load() != 0 {
		t.Fatal("binding inspection sent POST")
	}
}

func TestOwnedUploadCallerContextNeverAdoptsLegacyReceipt(t *testing.T) {
	w, full, data, posts := ownedUploadFixture(t, false)
	if _, err := w.UploadOwned(context.Background(), full, "application/octet-stream", int64(len(data)), bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSandboxOwnedUploadFor(w.root, w.journal.dir, full, 83, strings.Repeat("a", 64)); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("legacy matching bytes invented caller provenance", err)
	}
	r, err := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83)
	if err != nil || r.Version != 1 || r.OwnerSHA256 != "" || posts.Load() != 2 {
		t.Fatal("legacy provenance changed", err)
	}
}

func TestOwnedUploadCallerContextReceiptFailureNoReplay(t *testing.T) {
	owner := strings.Repeat("a", 64)
	w, full, data, posts := ownedUploadFixtureWithOwner(t, true, owner)
	_, err := w.UploadOwnedFor(context.Background(), full, "application/octet-stream", owner, int64(len(data)), bytes.NewReader(data))
	if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
		t.Fatal("context receipt failure lost uncertainty", err)
	}
	pending, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full)
	if err != nil || pending.Version != 3 || pending.OwnerSHA256 != owner || !validPendingDigest(pending.SourceSHA256) {
		t.Fatal("durable caller/source context lost", err)
	}
	before, _ := os.ReadFile(w.journal.marker(full))
	w2 := persistentMockWriter(t, w.c.endpoint, w.journal.dir)
	if _, err = w2.UploadOwnedFor(context.Background(), full, "application/octet-stream", strings.Repeat("b", 64), int64(len(data)), forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || posts.Load() != 2 {
		t.Fatal("fresh caller replayed or rebound unknown upload", err)
	}
	after, _ := os.ReadFile(w.journal.marker(full))
	if !bytes.Equal(before, after) {
		t.Fatal("restart changed original caller intent")
	}
	if _, err = ReadSandboxOwnedUploadFor(w.root, w.journal.dir, full, 83, owner); err == nil {
		t.Fatal("receipt directory/missing proof adopted")
	}
}

func TestOwnedUploadCallerContextRejectsInvalidBeforeIO(t *testing.T) {
	w, full, _, posts := ownedUploadFixture(t, false)
	for _, owner := range []string{"", strings.Repeat("a", 63), strings.Repeat("A", 64), strings.Repeat("g", 64), "private-path-cookie"} {
		if _, err := w.UploadOwnedFor(context.Background(), full, "application/octet-stream", owner, 4, forbiddenInputReader{}); !errors.Is(err, ErrWriteContractUnverified) {
			t.Fatal("invalid context accepted", err)
		}
		if _, err := ReadSandboxOwnedUploadFor(w.root, w.journal.dir, full, 83, owner); !errors.Is(err, ErrWriteContractUnverified) {
			t.Fatal("invalid read context accepted", err)
		}
	}
	if posts.Load() != 0 {
		t.Fatal("invalid context reached a mutating request")
	}
	var noWriter *SandboxWriter
	if _, err := noWriter.UploadOwnedFor(context.Background(), full, "application/octet-stream", strings.Repeat("a", 64), 4, forbiddenInputReader{}); !errors.Is(err, ErrSandboxUploadJournalRequired) {
		t.Fatal("context upload bypassed journal gate", err)
	}
}

func TestOwnedUploadCallerContextCodecsRejectDowngradeAndMixedVersions(t *testing.T) {
	owner := strings.Repeat("a", 64)
	w, full, data, _ := ownedUploadFixtureWithOwner(t, false, owner)
	if _, err := w.UploadOwnedFor(context.Background(), full, "application/octet-stream", owner, int64(len(data)), bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	file := w.journal.ownedUploadPath(full, 83)
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"legacy-with-owner", "missing-owner", "uppercase-owner", "future-version"} {
		t.Run("receipt-"+mode, func(t *testing.T) {
			var r OwnedUploadInfo
			if json.Unmarshal(original, &r) != nil {
				t.Fatal("fixture")
			}
			switch mode {
			case "legacy-with-owner":
				r.Version = 1
			case "missing-owner":
				r.OwnerSHA256 = ""
			case "uppercase-owner":
				r.OwnerSHA256 = strings.Repeat("A", 64)
			case "future-version":
				r.Version = 3
			}
			bad, _ := json.Marshal(r)
			if err := os.WriteFile(file, bad, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadSandboxOwnedUpload(w.root, w.journal.dir, full, 83); err == nil {
				t.Fatal("mixed-version receipt accepted")
			}
			if err := os.WriteFile(file, original, 0600); err != nil {
				t.Fatal(err)
			}
		})
	}
	if err = w.journal.acquireWithOwner(full, 4, owner); err != nil {
		t.Fatal(err)
	}
	validPending, err := w.journal.info(full)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"legacy-with-owner", "missing-owner", "uppercase-owner", "future-version"} {
		t.Run("pending-"+mode, func(t *testing.T) {
			r := PendingUploadInfo{Version: 3, PathDigest: w.journal.digest(full), ExpectedSize: 4, OwnerSHA256: owner, CreatedAt: validPending.CreatedAt}
			switch mode {
			case "legacy-with-owner":
				r.Version = 2
			case "missing-owner":
				r.OwnerSHA256 = ""
			case "uppercase-owner":
				r.OwnerSHA256 = strings.Repeat("A", 64)
			case "future-version":
				r.Version = 4
			}
			bad, _ := json.Marshal(r)
			if err := os.WriteFile(w.journal.marker(full), bad, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadSandboxPendingUpload(w.root, w.journal.dir, full); err == nil {
				t.Fatal("mixed-version pending accepted")
			}
		})
	}
}
