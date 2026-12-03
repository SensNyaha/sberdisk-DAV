package auth

import (
	"context"
	"encoding/base64"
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
