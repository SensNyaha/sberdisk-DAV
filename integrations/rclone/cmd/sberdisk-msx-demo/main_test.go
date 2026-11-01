package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfficialMSXJSONStartAndContentShape(t *testing.T) {
	start, content, err := build("https://media.example.test", "https://media.example.test/videos/public-demo.mp4")
	if err != nil {
		t.Fatal(err)
	}
	var s Start
	var c Content
	if err := json.Unmarshal(start, &s); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(content, &c); err != nil {
		t.Fatal(err)
	}
	if s.Parameter != "content:https://media.example.test/msx/content.json" || s.Version != "1.0.0" {
		t.Fatalf("invalid start parameter: %+v", s)
	}
	if len(c.Items) != 1 || c.Items[0].Action != "video:https://media.example.test/videos/public-demo.mp4" {
		t.Fatalf("invalid MSX video action: %+v", c)
	}
	if strings.Contains(string(start), "Authorization") || strings.Contains(string(content), "token") {
		t.Fatal("manifest must never contain credentials")
	}
}
func TestMSXRejectsPrivateOrSignedCloudLink(t *testing.T) {
	cases := []struct{ base, media string }{
		{"http://media.example.test", "https://media.example.test/demo.mp4"},
		{"https://media.example.test", "http://media.example.test/demo.mp4"},
		{"https://media.example.test", "https://user:pass@media.example.test/demo.mp4"},
		{"https://media.example.test", "https://media.example.test/demo.mp4?token=private"},
		{"https://media.example.test", "https://media.example.test/demo.mp4#secret"},
		{"https://media.example.test", "https://upload.sberdisk.ru/upload/file/session"},
		{"https://media.example.test", "https://download.sberdisk.ru/download/file/123"},
		{"https://media.example.test", "https://media.example.test/other%2Fprivate"},
		{"https://media.example.test/path", "https://media.example.test/demo.mp4"},
		{"https://media.example.test", "https://external.example.test/demo.mp4"},
	}
	for _, tc := range cases {
		if _, _, err := build(tc.base, tc.media); err == nil {
			t.Errorf("accepted private/cross-origin or unsafe URL %q", tc.media)
		}
	}
}
func TestMSXRequiresExplicitApprovalAndPrivateDirectory(t *testing.T) {
	var output bytes.Buffer
	base := "https://media.example.test"
	media := "https://media.example.test/demo.mp4"
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"-base-https-origin", base, "-public-media-url", media, "-out-dir", dir}
	if err := run(args, &output); err == nil {
		t.Fatal("missing explicit approval accepted")
	}
	if output.Len() != 0 {
		t.Fatal("unexpected output on rejection")
	}
	args = append(args, "-public-demo-only")
	if err := run(args, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "NO_CLOUD_NO_SECRETS") {
		t.Fatal("unexpected confirmation")
	}
	for _, name := range []string{"start.json", "content.json"} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(body) == 0 {
			t.Fatalf("missing file %q: %v", name, err)
		}
	}
	if err := run(args, &output); err == nil {
		t.Fatal("overwrote existing manifests")
	}
	badDir := t.TempDir()
	if err := os.Chmod(badDir, 0755); err != nil {
		t.Fatal(err)
	}
	args2 := []string{"-base-https-origin", base, "-public-media-url", media, "-out-dir", badDir, "-public-demo-only"}
	if err := run(args2, &output); err == nil {
		t.Fatal("allowed public-writable output dir")
	}
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	args2 = []string{"-base-https-origin", base, "-public-media-url", media, "-out-dir", link, "-public-demo-only"}
	if err := run(args2, &output); err == nil {
		t.Fatal("accepted symlink output directory")
	}
}
