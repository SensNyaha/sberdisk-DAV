package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/testtemp"
	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
)

func TestSaveAndRead(t *testing.T) {
	p := filepath.Join(testtemp.Dir(t), "secrets", "token.json")
	if err := Save(p, sberdisk.Credentials{Authorization: "token-test"}); err != nil {
		t.Fatal(err)
	}
	c, err := (FileSource{Path: p}).Credentials(context.Background())
	if err != nil || c.Authorization != "token-test" {
		t.Fatalf("%v", err)
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(p)
		if st.Mode().Perm() != 0600 {
			t.Fatalf("mode %o", st.Mode().Perm())
		}
		if err := os.Chmod(p, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := (FileSource{Path: p}).Credentials(context.Background()); err == nil {
			t.Fatal("insecure permission accepted")
		}
	}
}

func TestSaveIfChangedDoesNotRewriteIdenticalCredential(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	credential := sberdisk.Credentials{Authorization: "unchanged-token"}
	if err := Save(file, credential); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	changed, err := SaveIfChanged(file, credential)
	if err != nil || changed {
		t.Fatalf("identical credential should be a no-op: changed=%v err=%v", changed, err)
	}
	info, err := os.Stat(file)
	if err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("identical credential was rewritten: info=%v err=%v", info, err)
	}
	next := sberdisk.Credentials{Authorization: "new-token"}
	changed, err = SaveIfChanged(file, next)
	if err != nil || !changed {
		t.Fatalf("different credential should be published: changed=%v err=%v", changed, err)
	}
	got, err := (FileSource{Path: file}).Credentials(context.Background())
	if err != nil || got != next {
		t.Fatalf("wrong replacement credential: got=%+v err=%v", got, err)
	}
}

func TestCredentialDirectorySync(t *testing.T) {
	if err := syncTokenDirectory(t.TempDir()); err != nil {
		t.Fatal("sync credential directory", err)
	}
}

func TestCredentialDirectorySyncFailureReportsVisibleUncertainReplacement(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	old := sberdisk.Credentials{Authorization: "old-token"}
	if err := Save(file, old); err != nil {
		t.Fatal("save original credential", err)
	}
	syncFailure := errors.New("injected directory sync failure")
	next := sberdisk.Credentials{Authorization: "new-token"}
	err := saveFileWithDirectorySync(t.Context(), file, next, func(string) error { return syncFailure })
	if !errors.Is(err, ErrCredentialDurabilityUncertain) || !errors.Is(err, syncFailure) {
		t.Fatalf("directory sync failure lost uncertain commit classification: %v", err)
	}
	got, readErr := (FileSource{Path: file}).Credentials(t.Context())
	if readErr != nil || got != next {
		t.Fatalf("atomic replacement visibility was misreported: %+v, %v", got, readErr)
	}
}

func TestCredentialFileRejectsDuplicateJSONKeys(t *testing.T) {
	for _, data := range []string{
		`{"authorization":"first","authorization":"second"}`,
		`{"authorization":"first","Authorization":"second"}`,
		`{"api_session":"first","api_session":"second","authorization":"token"}`,
	} {
		if _, err := decodeCredentials([]byte(data)); err == nil {
			t.Fatalf("accepted duplicate credential JSON keys: %s", data)
		}
	}
	got, err := decodeCredentials([]byte(`{"authorization":"token","api_session":"session","metadata":"legacy"}`))
	if err != nil || got != (sberdisk.Credentials{Authorization: "token", APISession: "session"}) {
		t.Fatal("valid legacy credential object changed", got, err)
	}
}

func TestCredentialFileSizeIsBoundedForReadAndWrite(t *testing.T) {
	file := filepath.Join(testtemp.Dir(t), "token.json")
	original := sberdisk.Credentials{Authorization: "original-token"}
	if err := Save(file, original); err != nil {
		t.Fatal(err)
	}
	validLarge := sberdisk.Credentials{Authorization: strings.Repeat("x", 24<<10)}
	if err := Save(file, validLarge); err != nil {
		t.Fatal("rejected a valid credential below the serialized-size cap", err)
	}
	if err := Save(file, sberdisk.Credentials{Authorization: strings.Repeat("x", maxCredentialFileBytes)}); err == nil {
		t.Fatal("saved credential data above the file limit")
	}
	if err := Save(file, sberdisk.Credentials{Authorization: strings.Repeat("\x01", maxCredentialFileBytes/6)}); err == nil {
		t.Fatal("saved escaped credential data above the file limit")
	}
	if got, err := (FileSource{Path: file}).Credentials(t.Context()); err != nil || got != validLarge {
		t.Fatal("rejected save changed the current credential", got, err)
	}
	tooLarge := `{"authorization":"` + strings.Repeat("x", maxCredentialFileBytes) + `"}`
	if err := os.WriteFile(file, []byte(tooLarge), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := (FileSource{Path: file}).Credentials(t.Context()); err == nil || !strings.Contains(err.Error(), "64 KiB limit") {
		t.Fatal("read accepted an oversized credential file", err)
	}
}

func TestCredentialFileRejectsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native symlink credential guard")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	if err := Save(target, sberdisk.Credentials{Authorization: "must-not-follow"}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "token.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := (FileSource{Path: link}).Credentials(t.Context()); err == nil || !strings.Contains(err.Error(), "regular, non-symlink") {
		t.Fatal("credential source followed a symlink", err)
	}
}

func TestCredentialPublishDeadlineWhileAnotherWriterHoldsGuard(t *testing.T) {
	store := FileSource{Path: filepath.Join(t.TempDir(), "token.json")}
	old := sberdisk.Credentials{Authorization: "original"}
	if err := Save(store.Path, old); err != nil {
		t.Fatal(err)
	}
	before, err := store.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := acquireTokenGuard(t.Context(), store.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	_, updated, err := store.saveIfCurrent(ctx, before.revision, sberdisk.Credentials{Authorization: "candidate"})
	if updated || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("publishing under another writer's guard: updated=%t, err=%v", updated, err)
	}
	if got, err := store.Credentials(t.Context()); got != old || err != nil {
		t.Fatal("cancelled publishing changed the original file", err)
	}
}

func TestJWTExpiration(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"createdAt":1793353107.99,"expiredAt":1795945107.99}`))
	parsed, err := Times("hdr." + payload + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.ExpiresAt.Sub(parsed.CreatedAt) != 30*24*time.Hour {
		t.Errorf("unexpected TTL: %s", parsed.ExpiresAt.Sub(parsed.CreatedAt))
	}
	if _, err := Times(strings.Repeat("abc", 10)); err == nil {
		t.Fatal("invalid token accepted")
	}
}
