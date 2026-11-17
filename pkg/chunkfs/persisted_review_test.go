package chunkfs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPersistedManifestReviewDetectsEditAfterOpen(t *testing.T) {
	v, _, _, dir := finalFixture(t)
	defer v.Close()
	r, err := v.InspectReferences()
	if err != nil {
		t.Fatal(err)
	}
	disk, err := v.PersistedManifestSHA256()
	if err != nil || disk != r.ManifestSHA256 {
		t.Fatal("clean persisted review", err)
	}
	file := filepath.Join(dir, "manifest.json")
	blob, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if json.Unmarshal(blob, &m) != nil {
		t.Fatal("fixture")
	}
	m["Size"] = float64(17)
	changed, _ := json.Marshal(m)
	if os.WriteFile(file, changed, 0600) != nil {
		t.Fatal("fixture")
	}
	disk, err = v.PersistedManifestSHA256()
	if err != nil || disk == r.ManifestSHA256 {
		t.Fatal("on-disk edit hidden by in-memory state", err)
	}
	m["UnrecognizedFutureField"] = true
	changed, _ = json.Marshal(m)
	if os.WriteFile(file, changed, 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err = v.PersistedManifestSHA256(); err == nil {
		t.Fatal("unknown persisted state accepted")
	}
	after, err := v.InspectReferences()
	if err != nil || after.ManifestSHA256 != r.ManifestSHA256 {
		t.Fatal("inspection mutated volume memory", err)
	}
}
