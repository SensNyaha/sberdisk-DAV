package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/go-sberdisk/internal/auth"
)

func TestTokenImportPreservesCredentialOnInvalidInput(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token.json")
	if err := importToken(strings.NewReader("fixture-original\n"), file); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		strings.Repeat("x", (16<<10)+1),
		"fixture-first\nfixture-second\n",
		"\r\n",
	} {
		if err := importToken(strings.NewReader(input), file); err == nil {
			t.Fatal("invalid input accepted")
		}
		got, err := os.ReadFile(file)
		if err != nil || string(got) != string(original) {
			t.Fatal("existing credential changed")
		}
	}
	if err := importToken(strings.NewReader("fixture-new\r\n"), file); err != nil {
		t.Fatal(err)
	}
	got, err := (auth.FileSource{Path: file}).Credentials(context.Background())
	if err != nil || got.Authorization != "fixture-new" {
		t.Fatal("valid replacement was not saved")
	}
}
