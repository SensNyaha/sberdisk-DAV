package chunkmerge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrPendingOperation means a prior compaction may already have reached
// the cloud. No upload retry is safe without read-only reconciliation.
var ErrPendingOperation = errors.New("unresolved chunk merge operation; inspect state before writing")

// Intent is a durable single-operation barrier. Never store tokens, signed
// URLs or media bytes here. Target is a unique, create-only cloud path.
// The input manifest digest prevents stale writers from applying a plan.
type Intent struct {
	Version        int    `json:"version"`
	Mode           string `json:"mode"`
	Target         string `json:"target"`
	Offset         int64  `json:"offset"`
	Size           int64  `json:"size"`
	ManifestSHA256 string `json:"manifest_sha256"`
	SHA256         string `json:"sha256,omitempty"` // only stage-upload, trusted chunk digest
}

func intentPath(manifestPath string) string { return manifestPath + ".pending" }

func ManifestDigest(m Manifest) (string, error) {
	if e := m.Validate(); e != nil {
		return "", e
	}
	data, e := json.Marshal(m)
	if e != nil {
		return "", e
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// BeginIntent is fail-closed. O_EXCL prevents accidental concurrent writes
// by a second local process. The containing directory must be local and
// private, because the manifest is an operational integrity ledger.
func BeginIntent(manifestPath string, m Manifest, mode, target string, g Group) (Intent, error) {
	if mode != "compact" && mode != "final" || target == "" {
		return Intent{}, ErrInvalid
	}
	if _, e := PlanFinalAt(g.Parts, g.Offset, g.Size); e != nil {
		return Intent{}, e
	}
	// Do not durably authorize an out-of-date or unrelated group.
	// Both exact cloud IDs and original verified metadata must agree.
	original := make(map[string]Part, len(m.Parts))
	for _, part := range m.Parts {
		original[part.ID] = part
		if part.ID == target {
			return Intent{}, ErrInvalid
		}
	}
	for _, part := range g.Parts {
		existing, ok := original[part.ID]
		if !ok || existing != part {
			return Intent{}, ErrInvalid
		}
	}
	digest, e := ManifestDigest(m)
	if e != nil {
		return Intent{}, e
	}
	// Fail closed when an outdated caller tries to authorize an upload
	// using a snapshot that is no longer the actual disk manifest.
	current, e := Load(manifestPath)
	if e != nil {
		return Intent{}, e
	}
	currentDigest, e := ManifestDigest(current)
	if e != nil {
		return Intent{}, e
	}
	if currentDigest != digest {
		return Intent{}, fmt.Errorf("%w: manifest changed before beginning upload", ErrPendingOperation)
	}
	if _, e := os.Lstat(intentPath(manifestPath)); e == nil {
		return Intent{}, ErrPendingOperation
	} else if !os.IsNotExist(e) {
		return Intent{}, e
	}
	dir := filepath.Dir(manifestPath)
	info, e := os.Lstat(dir)
	if e != nil {
		return Intent{}, e
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return Intent{}, fmt.Errorf("manifest directory must be private 0700 (actual mode %04o)", info.Mode().Perm())
	}
	info, e = os.Lstat(manifestPath)
	if e != nil {
		return Intent{}, e
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return Intent{}, ErrInvalid
	}
	intent := Intent{Version: 1, Mode: mode, Target: target, Offset: g.Offset, Size: g.Size, ManifestSHA256: digest}
	data, e := json.Marshal(intent)
	if e != nil {
		return Intent{}, e
	}
	file, e := os.OpenFile(intentPath(manifestPath), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(e) {
		return Intent{}, ErrPendingOperation
	}
	if e != nil {
		return Intent{}, e
	}
	// Once the file has been created, any failure preserves the marker.
	if _, e = file.Write(append(data, '\n')); e != nil {
		file.Close()
		return Intent{}, e
	}
	if e = file.Sync(); e != nil {
		file.Close()
		return Intent{}, e
	}
	if e = file.Close(); e != nil {
		return Intent{}, e
	}
	if e = syncDirectory(dir); e != nil {
		return Intent{}, e
	}
	return intent, nil
}

// InspectIntent is metadata-only and never queries cloud or clears anything.
// Callers may display its state to an operator without changing the upload.
func InspectIntent(manifestPath string) (Intent, error) {
	var intent Intent
	linkInfo, e := os.Lstat(intentPath(manifestPath))
	if e != nil {
		return intent, e
	}
	if !linkInfo.Mode().IsRegular() || linkInfo.Mode().Perm()&0077 != 0 {
		return intent, ErrInvalid
	}
	f, e := os.Open(intentPath(manifestPath))
	if e != nil {
		return intent, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return intent, e
	}
	if !os.SameFile(linkInfo, st) || !st.Mode().IsRegular() || st.Size() > 8<<10 || st.Size() <= 0 {
		return intent, ErrInvalid
	}
	data, e := io.ReadAll(io.LimitReader(f, (8<<10)+1))
	if e != nil {
		return intent, e
	}
	if e = json.Unmarshal(data, &intent); e != nil {
		return Intent{}, ErrInvalid
	}
	if intent.Version != 1 || (intent.Mode != "compact" && intent.Mode != "final" && intent.Mode != "stage-upload") ||
		intent.Target == "" || intent.Offset < 0 || intent.Size <= 0 || len(intent.ManifestSHA256) != 64 {
		return Intent{}, ErrInvalid
	}
	if _, e = hex.DecodeString(intent.ManifestSHA256); e != nil {
		return Intent{}, ErrInvalid
	}
	if intent.Mode == "stage-upload" {
		p := Part{ID: intent.Target, Offset: intent.Offset, Size: intent.Size, SHA256: intent.SHA256, Level: 0, Verified: true}
		if _, e := ordered([]Part{p}); e != nil {
			return Intent{}, ErrInvalid
		}
	} else if intent.SHA256 != "" {
		return Intent{}, ErrInvalid
	}
	return intent, nil
}

// CompleteIntent clears the lock only after the freshly persisted manifest
// independently contains the exact verified output and supersedes the
// original manifest snapshot. It never touches cloud storage.
func CompleteIntent(manifestPath string, intent Intent, result Part) error {
	onDisk, e := InspectIntent(manifestPath)
	if e != nil {
		return e
	}
	if onDisk != intent || result.ID != intent.Target || !result.Verified ||
		result.Offset != intent.Offset || result.Size != intent.Size {
		return ErrPendingOperation
	}
	m, e := Load(manifestPath)
	if e != nil {
		return e
	}
	digest, e := ManifestDigest(m)
	if e != nil {
		return e
	}
	if digest == intent.ManifestSHA256 {
		return ErrPendingOperation
	}
	present := false
	for _, p := range m.Parts {
		if p == result {
			present = true
			break
		}
	}
	if !present || (intent.Mode == "stage-upload" && (result.Level != 0 || result.SHA256 != intent.SHA256)) {
		return ErrPendingOperation
	}
	if e = os.Remove(intentPath(manifestPath)); e != nil {
		return e
	}
	return syncDirectory(filepath.Dir(manifestPath))
}

func syncDirectory(dir string) error {
	f, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer f.Close()
	if e = f.Sync(); e != nil {
		return fmt.Errorf("fsync manifest dir: %w", e)
	}
	return nil
}

// RecoverCommittedIntent performs LOCAL-ONLY recovery after a crash in the
// narrow window between atomic SaveAtomic and deleting the pending marker.
// It never talks to SberDisk. It cannot resolve uncertain provider uploads:
// if the verified result is absent from the local manifest, it fails closed.
func RecoverCommittedIntent(manifestPath string) (bool, error) {
	lock, e := AcquireManifestLock(manifestPath)
	if e != nil {
		return false, e
	}
	defer lock.Close()
	return recoverCommittedIntentLocked(manifestPath)
}

func recoverCommittedIntentLocked(manifestPath string) (bool, error) {
	intent, e := InspectIntent(manifestPath)
	if os.IsNotExist(e) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	m, e := Load(manifestPath)
	if e != nil {
		return false, e
	}
	digest, e := ManifestDigest(m)
	if e != nil {
		return false, e
	}
	if digest == intent.ManifestSHA256 {
		return false, ErrPendingOperation
	}
	for _, p := range m.Parts {
		if p.ID == intent.Target && p.Verified && p.Offset == intent.Offset && p.Size == intent.Size {
			if e := CompleteIntent(manifestPath, intent, p); e != nil {
				return false, e
			}
			return true, nil
		}
	}
	return false, ErrPendingOperation
}
