package main

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/internal/auth"
)

func TestTokenImportPreservesCredentialOnInvalidInput(t *testing.T) {
	fixtureJWT := func(payload string) string {
		return "eyJhbGciOiJIUzI1NiJ9." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".fixture"
	}
	originalJWT := fixtureJWT(`{"createdAt":1700000000,"expiredAt":1900000000}`)
	replacementJWT := fixtureJWT(`{"exp":1900000001}`)
	file := filepath.Join(t.TempDir(), "token.json")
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
