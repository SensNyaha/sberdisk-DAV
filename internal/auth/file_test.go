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

	"example.com/go-sberdisk/internal/testtemp"
	"example.com/go-sberdisk/pkg/sberdisk"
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
