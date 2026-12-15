package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/filelock"
	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

// FileSource reads on every request so a future auth-agent can atomically
// replace the file without restarting the rclone backend.
type FileSource struct{ Path string }

const maxCredentialFileBytes = 64 << 10

func (s FileSource) Credentials(_ context.Context) (sberdisk.Credentials, error) {
	b, err := s.read()
	if err != nil {
		return sberdisk.Credentials{}, err
	}
	return decodeCredentials(b)
}

func (s FileSource) read() ([]byte, error) {
	if s.Path == "" {
		return nil, errors.New("token file path is empty")
	}
	info, err := os.Lstat(s.Path)
	if err != nil {
		return nil, fmt.Errorf("stat token file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("token file must be a regular, non-symlink file")
	}
	f, err := os.Open(s.Path)
	if err != nil {
		return nil, fmt.Errorf("read token file: %w", err)
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errors.New("token file changed while opening")
	}
	if runtime.GOOS != "windows" && opened.Mode().Perm()&0077 != 0 {
		return nil, errors.New("token file permissions must be 0600 or stricter")
	}
	if opened.Size() > maxCredentialFileBytes {
		return nil, errors.New("token file exceeds the 64 KiB limit")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxCredentialFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read token file: %w", err)
	}
	if len(b) > maxCredentialFileBytes {
		return nil, errors.New("token file exceeds the 64 KiB limit")
	}
	return b, nil
}

func decodeCredentials(b []byte) (sberdisk.Credentials, error) {
	var c sberdisk.Credentials
	if err := rejectDuplicateJSONKeys(b); err != nil {
		return c, errors.New("token file contains invalid JSON")
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, errors.New("token file contains invalid JSON")
	}
	c.Authorization = strings.TrimSpace(c.Authorization)
	c.APISession = strings.TrimSpace(c.APISession)
	if c.Authorization == "" {
		return c, errors.New("authorization is empty")
	}
	return c, nil
}

func rejectDuplicateJSONKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('{') {
		return errors.New("expected one JSON object")
	}
	seen := make(map[string]struct{})
	for decoder.More() {
		field, err := decoder.Token()
		name, ok := field.(string)
		if err != nil || !ok {
			return errors.New("invalid JSON object key")
		}
		canonical := strings.ToLower(name)
		if _, duplicate := seen[canonical]; duplicate {
			return errors.New("duplicate JSON object key")
		}
		seen[canonical] = struct{}{}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
	}
	closing, err := decoder.Token()
	if err != nil || closing != json.Delim('}') {
		return errors.New("unterminated JSON object")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("trailing JSON data")
	}
	return nil
}

type tokenRevision struct {
	present bool
	digest  [sha256.Size]byte
}

type tokenSnapshot struct {
	revision    tokenRevision
	credentials sberdisk.Credentials
	err         error
}

func (s FileSource) snapshot() (tokenSnapshot, error) {
	b, err := s.read()
	if errors.Is(err, os.ErrNotExist) {
		return tokenSnapshot{err: err}, nil
	}
	if err != nil {
		return tokenSnapshot{}, err
	}
	creds, err := decodeCredentials(b)
	return tokenSnapshot{revision: tokenRevision{present: true, digest: sha256.Sum256(b)}, credentials: creds, err: err}, nil
}

var errTokenChanged = errors.New("credential file changed during renewal")

// ErrCredentialDurabilityUncertain means the credential file was atomically
// replaced, but syncing its parent directory failed. The new value may be
// visible now, while survival across a system crash is not confirmed.
var ErrCredentialDurabilityUncertain = errors.New("credential replacement durability uncertain")

// saveIfCurrent compares the pre-renewal snapshot and publishes under the same
// lock as imports. A concurrent valid import may be returned to the caller.
func (s FileSource) saveIfCurrent(ctx context.Context, expected tokenRevision, next sberdisk.Credentials) (sberdisk.Credentials, bool, error) {
	lock, err := acquireTokenGuard(ctx, s.Path)
	if err != nil {
		return sberdisk.Credentials{}, false, err
	}
	defer lock.Close()
	current, err := s.snapshot()
	if err != nil {
		return sberdisk.Credentials{}, false, err
	}
	if err := ctx.Err(); err != nil {
		return sberdisk.Credentials{}, false, err
	}
	if current.revision != expected || (current.err == nil && current.credentials == next) {
		if current.err != nil {
			return sberdisk.Credentials{}, false, errTokenChanged
		}
		return current.credentials, false, nil
	}
	if err := saveFile(ctx, s.Path, next); err != nil {
		return sberdisk.Credentials{}, false, err
	}
	return next, true, nil
}

// Save atomically writes private token data; no secrets go to stdout or logs.
func Save(file string, c sberdisk.Credentials) error {
	if strings.TrimSpace(c.Authorization) == "" {
		return errors.New("authorization cannot be empty")
	}
	ctx := context.Background()
	lock, err := acquireTokenGuard(ctx, file)
	if err != nil {
		return err
	}
	defer lock.Close()
	return saveFile(ctx, file, c)
}

// SaveIfChanged atomically publishes credentials under the token-file guard,
// but leaves an identical valid file untouched. It is intended for verified
// remote imports where repeatedly restoring a tmpfs token must not trigger
// needless file-change notifications for a live mount.
func SaveIfChanged(file string, c sberdisk.Credentials) (bool, error) {
	if strings.TrimSpace(c.Authorization) == "" {
		return false, errors.New("authorization cannot be empty")
	}
	ctx := context.Background()
	lock, err := acquireTokenGuard(ctx, file)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	current, err := (FileSource{Path: file}).snapshot()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err == nil && current.err == nil && current.credentials == c {
		return false, nil
	}
	if err := saveFile(ctx, file, c); err != nil {
		return false, err
	}
	return true, nil
}

func acquireTokenGuard(ctx context.Context, file string) (*filelock.Lock, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if file == "" {
		return nil, errors.New("token file path is empty")
	}
	dir := filepath.Join(filepath.Dir(file), ".sberdisk-token-guards")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, filepath.Base(file)+".guard")
	for {
		lock, err := filelock.Acquire(path)
		if !errors.Is(err, filelock.ErrBusy) {
			return lock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func saveFile(ctx context.Context, file string, c sberdisk.Credentials) error {
	return saveFileWithDirectorySync(ctx, file, c, syncTokenDirectory)
}

func saveFileWithDirectorySync(ctx context.Context, file string, c sberdisk.Credentials, syncDirectory func(string) error) error {
	if syncDirectory == nil {
		return errors.New("credential directory sync is required")
	}
	if len(c.Authorization)+len(c.APISession) > maxCredentialFileBytes {
		return errors.New("credential data exceeds the 64 KiB file limit")
	}
	encoded, err := json.Marshal(c)
	if err != nil {
		return errors.New("cannot encode credential file")
	}
	encoded = append(encoded, '\n')
	if len(encoded) > maxCredentialFileBytes {
		return errors.New("credential data exceeds the 64 KiB file limit")
	}
	temp, err := os.CreateTemp(filepath.Dir(file), ".sberdisk-token-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := temp.Chmod(0600); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(encoded); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), file); err != nil {
		return err
	}
	if err := syncDirectory(filepath.Dir(file)); err != nil {
		return fmt.Errorf("%w: %w", ErrCredentialDurabilityUncertain, err)
	}
	return nil
}

func syncTokenDirectory(dir string) error {
	if runtime.GOOS == "windows" {
		// Go cannot reliably open and sync directory handles on Windows.
		return nil
	}
	f, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("open token directory for sync: %w", err)
	}
	syncErr := f.Sync()
	closeErr := f.Close()
	if syncErr != nil || closeErr != nil {
		return fmt.Errorf("sync token directory: %w", errors.Join(syncErr, closeErr))
	}
	return nil
}
