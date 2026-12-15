package main

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
	"github.com/SensNyaha/sberdisk-DAV/internal/testtemp"
)

func TestTokenImportPreservesCredentialOnInvalidInput(t *testing.T) {
	fixtureJWT := func(payload string) string {
		return "eyJhbGciOiJIUzI1NiJ9." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".fixture"
	}
	originalJWT := fixtureJWT(`{"createdAt":1700000000,"expiredAt":1900000000}`)
	replacementJWT := fixtureJWT(`{"exp":1900000001}`)
	file := filepath.Join(testtemp.Dir(t), "token.json")
	if err := importToken(strings.NewReader(originalJWT+"\n"), file); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		strings.Repeat("x", (16<<10)+1),
		originalJWT + "\n" + replacementJWT + "\n",
		"\r\n",
		"not-a-jwt",
		fixtureJWT(`not JSON`),
		fixtureJWT(`{"createdAt":1700000000}`),
	} {
		if err := importToken(strings.NewReader(input), file); err == nil || strings.Contains(err.Error(), originalJWT) {
			t.Fatal("invalid input accepted")
		}
		got, err := os.ReadFile(file)
		if err != nil || string(got) != string(original) {
			t.Fatal("existing credential changed")
		}
	}
	if err := importToken(strings.NewReader(replacementJWT+"\r\n"), file); err != nil {
		t.Fatal(err)
	}
	got, err := (auth.FileSource{Path: file}).Credentials(context.Background())
	if err != nil || got.Authorization != replacementJWT {
		t.Fatal("valid replacement was not saved")
	}
}

func TestVerifiedTokenImportChecksBeforeReplacing(t *testing.T) {
	fixtureJWT := "eyJhbGciOiJIUzI1NiJ9.eyJleHAiOjE5MDAwMDAwMDB9.fixture"
	originalJWT := "eyJhbGciOiJIUzI1NiJ9.eyJleHAiOjE4MDAwMDAwMDB9.fixture"
	file := filepath.Join(testtemp.Dir(t), "token.json")
	if err := importToken(strings.NewReader(originalJWT), file); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	err = importTokenVerified(context.Background(), strings.NewReader(fixtureJWT), file, func(_ context.Context, got string) error {
		called = true
		if got != fixtureJWT {
			t.Fatal("verifier received a different token")
		}
		return os.ErrPermission
	})
	if err == nil || !called || !strings.Contains(err.Error(), "existing credential was retained") {
		t.Fatalf("verification failure was not reported safely: called=%v err=%v", called, err)
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(original) {
		t.Fatal("failed verification replaced the existing credential")
	}
	err = importTokenVerified(context.Background(), strings.NewReader(fixtureJWT), file, func(_ context.Context, got string) error {
		if got != fixtureJWT {
			t.Fatal("verifier received a different token")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := (auth.FileSource{Path: file}).Credentials(context.Background())
	if err != nil || loaded.Authorization != fixtureJWT {
		t.Fatal("verified token was not saved atomically")
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	oldTime := info.ModTime().Add(-time.Hour)
	if err := os.Chtimes(file, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := importTokenVerified(context.Background(), strings.NewReader(fixtureJWT), file, func(context.Context, string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(file)
	if err != nil || !info.ModTime().Equal(oldTime) {
		t.Fatal("identical verified token caused a file replacement")
	}
}
