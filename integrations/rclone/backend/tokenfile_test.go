package backend

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestTokenFileObservesAtomicJWTReplacementWithSameSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token.json")
	if err := os.WriteFile(path, []byte(`{"authorization":"Bearer first"}`), 0600); err != nil {
		t.Fatal(err)
	}
	source := TokenFile{Path: path}
	read := func(want string) {
		t.Helper()
		credentials, err := source.Credentials(context.Background())
		if err != nil || credentials.Authorization != want {
			t.Fatalf("same token source did not observe the expected generation: %v", err)
		}
	}
	read("Bearer first")

	next := path + ".next"
	if err := os.WriteFile(next, []byte(`{"authorization":"Bearer second"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	read("Bearer second")
}
