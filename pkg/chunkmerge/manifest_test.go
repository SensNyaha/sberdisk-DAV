package chunkmerge

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestManifestAtomicRestartAndVerifiedReplacement(t *testing.T) {
	digest := sha256.Sum256([]byte("test"))
	sum := hex.EncodeToString(digest[:])
	dir := t.TempDir()
	f := filepath.Join(dir, "movie.json")
	m := Manifest{Version: 1, Name: "movie.mkv", Size: 300, Parts: []Part{
		{ID: "cloud-a", Offset: 0, Size: 100, SHA256: sum, Verified: true},
		{ID: "cloud-b", Offset: 100, Size: 100, SHA256: sum, Verified: true},
		{ID: "cloud-c", Offset: 200, Size: 100, SHA256: sum, Verified: true},
	}}
	if e := SaveAtomic(f, m); e != nil {
		t.Fatal(e)
	}
	info, e := os.Stat(f)
	if e != nil {
		t.Fatal(e)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("manifest not private: %o", info.Mode().Perm())
	}
	loaded, e := Load(f)
	if e != nil {
		t.Fatal(e)
	}
	g, e := PlanFinalAt(loaded.Parts[:2], 0, 200)
	if e != nil {
		t.Fatal(e)
	}
	verified := Part{ID: "cloud-coalesced", Offset: 0, Size: 200, SHA256: sum, Level: 1, Verified: true}
	if e = loaded.ReplaceGroup(g, verified); e != nil {
		t.Fatal(e)
	}
	if len(loaded.Parts) != 2 || loaded.Parts[0].ID != "cloud-coalesced" {
		t.Fatal("incorrect group replacement")
	}
	if e = SaveAtomic(f, loaded); e != nil {
		t.Fatal(e)
	}
	recovered, e := Load(f)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = PlanFinal(recovered.Parts, 300); e != nil {
		t.Fatal(e)
	}
	if e = recovered.ReplaceGroup(g, verified); !errors.Is(e, ErrInvalid) {
		t.Fatal("stale group accepted", e)
	}
	if _, e = os.Stat(filepath.Join(dir, "unknown-cloud-object")); e == nil {
		t.Fatal("source touched unexpectedly")
	}
}
func TestManifestRejectsUnsafeNameAndGapsAreAllowedDuringDownload(t *testing.T) {
	sum := hex.EncodeToString(make([]byte, 32))
	a := Manifest{Version: 1, Name: "../evil", Size: 500}
	if e := a.Validate(); !errors.Is(e, ErrInvalid) {
		t.Fatal("unsafe name accepted", e)
	}
	a.Name = "film.mkv"
	a.Parts = []Part{{ID: "part", Offset: 200, Size: 20, SHA256: sum, Verified: true}}
	if e := a.Validate(); e != nil {
		t.Fatal("in-progress manifest gaps should be allowed", e)
	}
	if _, e := PlanFinal(a.Parts, 500); !errors.Is(e, ErrInvalid) {
		t.Fatal("missing part was ignored")
	}
}
