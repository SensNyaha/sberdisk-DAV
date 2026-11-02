package chunkmerge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// StageUploadStore is the restricted storage surface used to publish a
// previously verified local sparse chunk. Production code must construct an
// SDK SberDiskStore backed by a persistent sandbox journal, never raw HTTP.
type StageUploadStore interface {
	Upload(context.Context, string, int64, io.Reader) (string, error)
	Verify(context.Context, string, int64, string) error
}

func validateStageUploadTarget(target, root string) error {
	if root == "" || path.Dir(root) != "/" || path.Clean(root) != root ||
		!strings.HasPrefix(path.Base(root), "_go_sberdisk_rwtest_") ||
		len(path.Base(root)) < len("_go_sberdisk_rwtest_")+8 ||
		len(path.Base(root)) > 100 ||
		target == "" || path.Clean(target) != target || path.Dir(target) != root ||
		path.Base(target) == "." || path.Base(target) == ".." ||
		len(path.Base(target)) > 255 || strings.ContainsAny(target, "\x00\r\n") {
		return ErrInvalid
	}
	for _, c := range path.Base(root) {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '_') {
			return ErrInvalid
		}
	}
	return nil
}

func validateStageCandidate(m Manifest, part Part) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if _, err := ordered([]Part{part}); err != nil {
		return err
	}
	if part.Level != 0 || !part.Verified || part.Offset > m.Size ||
		part.Size > m.Size-part.Offset {
		return ErrInvalid
	}
	for _, current := range m.Parts {
		if current.ID == part.ID ||
			part.Offset < current.Offset+current.Size &&
				current.Offset < part.Offset+part.Size {
			return ErrInvalid
		}
	}
	return nil
}

// createStageUploadIntent stores the EXACT verified chunk identity before
// cloud mutation. Must be invoked while the manifest and sparse stage guards
// are held. A failure AFTER create-only O_EXCL conservatively retains the
// pending marker: never silently repeat a possibly transmitted upload.
func createStageUploadIntent(manifestPath string, m Manifest, part Part) (Intent, error) {
	if err := validateStageCandidate(m, part); err != nil {
		return Intent{}, err
	}
	if err := refusePending(manifestPath); err != nil {
		return Intent{}, err
	}
	digest, err := ManifestDigest(m)
	if err != nil {
		return Intent{}, err
	}
	latest, err := Load(manifestPath)
	if err != nil {
		return Intent{}, err
	}
	latestDigest, err := ManifestDigest(latest)
	if err != nil {
		return Intent{}, err
	}
	if latestDigest != digest {
		return Intent{}, ErrPendingOperation
	}
	dir := filepath.Dir(manifestPath)
	info, err := os.Lstat(dir)
	if err != nil {
		return Intent{}, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 ||
		info.Mode().Perm()&0077 != 0 {
		return Intent{}, ErrInvalid
	}
	manifestInfo, err := os.Lstat(manifestPath)
	if err != nil {
		return Intent{}, err
	}
	if !manifestInfo.Mode().IsRegular() || manifestInfo.Mode().Perm()&0077 != 0 {
		return Intent{}, ErrInvalid
	}
	intent := Intent{Version: 1, Mode: "stage-upload", Target: part.ID, Offset: part.Offset,
		Size: part.Size, ManifestSHA256: digest, SHA256: part.SHA256}
	data, err := json.Marshal(intent)
	if err != nil {
		return Intent{}, err
	}
	f, err := os.OpenFile(intentPath(manifestPath), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return Intent{}, ErrPendingOperation
	}
	if err != nil {
		return Intent{}, err
	}
	_, writeErr := f.Write(append(data, '\n'))
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return Intent{}, err
	}
	if err := syncDirectory(dir); err != nil {
		return Intent{}, err
	}
	return intent, nil
}

func commitVerifiedStageUpload(manifestPath string, intent Intent, part Part) error {
	if part.ID != intent.Target || part.Offset != intent.Offset || part.Size != intent.Size ||
		part.SHA256 != intent.SHA256 || !part.Verified || part.Level != 0 {
		return ErrInvalid
	}
	onDisk, err := InspectIntent(manifestPath)
	if err != nil || onDisk != intent {
		return ErrPendingOperation
	}
	m, err := Load(manifestPath)
	if err != nil {
		return err
	}
	digest, err := ManifestDigest(m)
	if err != nil {
		return err
	}
	if digest != intent.ManifestSHA256 {
		return ErrPendingOperation
	}
	if err := validateStageCandidate(m, part); err != nil {
		return err
	}
	m.Parts = append(m.Parts, part)
	// Manifest.Validate accepts unsorted input; persist stable offset order.
	sort.Slice(m.Parts, func(i, j int) bool { return m.Parts[i].Offset < m.Parts[j].Offset })
	if err := SaveAtomic(manifestPath, m); err != nil {
		return err
	}
	return CompleteIntent(manifestPath, intent, part)
}

// UploadSparseStage is the only stage-to-writer bridge. The remote operation
// is allowed by the caller's explicit SDK SandboxWriter credentials and the
// CLI's -approve-cloud-writes switch. It never retries cloud mutations.
// An intent exists on durable storage before calling Upload; any uncertainty
// leaves the intent intact until read-only reconciliation.
func UploadSparseStage(ctx context.Context, manifestPath, stageDir, target, root string,
	s StageUploadStore, maxBytes int64) (Part, error) {
	if s == nil || maxBytes <= 0 {
		return Part{}, ErrInvalid
	}
	if err := validateStageUploadTarget(target, root); err != nil {
		return Part{}, err
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	lock, err := AcquireManifestLock(manifestPath)
	if err != nil {
		return Part{}, err
	}
	defer lock.Close()
	if err := refusePending(manifestPath); err != nil {
		return Part{}, err
	}
	m, err := Load(manifestPath)
	if err != nil {
		return Part{}, err
	}
	reader, spec, err := OpenSparseVerifiedReader(ctx, stageDir)
	if err != nil {
		return Part{}, err
	}
	defer reader.Close()
	if spec.Size > maxBytes {
		return Part{}, ErrInvalid
	}
	part := Part{ID: target, Offset: spec.Offset, Size: spec.Size, SHA256: spec.SHA256, Level: 0, Verified: true}
	if err := validateStageCandidate(m, part); err != nil {
		return Part{}, err
	}
	intent, err := createStageUploadIntent(manifestPath, m, part)
	if err != nil {
		return Part{}, err
	}
	// Upload is a cloud mutation. From this line onwards, any error
	// requires read-only reconciliation; DO NOT automatically retry.
	uploadedID, uploadErr := s.Upload(ctx, target, spec.Size, reader)
	closeErr := reader.Close()
	if uploadErr != nil || closeErr != nil {
		return Part{}, errors.Join(ErrPendingOperation, uploadErr, closeErr)
	}
	if uploadedID != target {
		return Part{}, fmt.Errorf("%w: cloud upload returned an unexpected object identity", ErrPendingOperation)
	}
	if err := s.Verify(ctx, target, spec.Size, spec.SHA256); err != nil {
		return Part{}, errors.Join(ErrPendingOperation, ErrUnverified, err)
	}
	if err := ctx.Err(); err != nil {
		return Part{}, errors.Join(ErrPendingOperation, err)
	}
	if err := commitVerifiedStageUpload(manifestPath, intent, part); err != nil {
		return Part{}, errors.Join(ErrPendingOperation, err)
	}
	return part, nil
}

// ReconcileSparseUploadPending has NO upload capability. It accepts only a
// stage-upload intent, revalidates the exact still-present local stage,
// independently hashes the cloud target, then performs one local commit.
// If the provider object is absent or corrupt, the pending intent survives.
func ReconcileSparseUploadPending(ctx context.Context, manifestPath, stageDir, root string,
	s ReadOnlyStore, maxBytes int64) (Part, error) {
	if s == nil || maxBytes <= 0 {
		return Part{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	lock, err := AcquireManifestLock(manifestPath)
	if err != nil {
		return Part{}, err
	}
	defer lock.Close()
	intent, err := InspectIntent(manifestPath)
	if err != nil {
		return Part{}, err
	}
	if intent.Mode != "stage-upload" || intent.Size > maxBytes ||
		validateStageUploadTarget(intent.Target, root) != nil {
		return Part{}, ErrInvalid
	}
	m, err := Load(manifestPath)
	if err != nil {
		return Part{}, err
	}
	digest, err := ManifestDigest(m)
	if err != nil {
		return Part{}, err
	}
	if digest != intent.ManifestSHA256 {
		return Part{}, ErrPendingOperation
	}
	part := Part{ID: intent.Target, Offset: intent.Offset, Size: intent.Size,
		SHA256: intent.SHA256, Level: 0, Verified: true}
	if err := validateStageCandidate(m, part); err != nil {
		return Part{}, err
	}
	reader, spec, err := OpenSparseVerifiedReader(ctx, stageDir)
	if err != nil {
		return Part{}, err
	}
	if spec.Offset != part.Offset || spec.Size != part.Size || spec.SHA256 != part.SHA256 {
		_ = reader.Close()
		return Part{}, ErrCorrupt
	}
	_, readErr := io.Copy(io.Discard, reader)
	closeErr := reader.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return Part{}, err
	}
	if err := s.Verify(ctx, part.ID, part.Size, part.SHA256); err != nil {
		return Part{}, errors.Join(ErrUnverified, err)
	}
	if err := ctx.Err(); err != nil {
		return Part{}, err
	}
	if err := commitVerifiedStageUpload(manifestPath, intent, part); err != nil {
		return Part{}, err
	}
	return part, nil
}
