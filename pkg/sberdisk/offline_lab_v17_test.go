//go:build sberdisk_offline_lab

package sberdisk

import (
	"errors"
	"os"
	"testing"
)

func TestOfflineLabWriterFailClosed(t *testing.T) {
	root := "/_go_sberdisk_rwtest_v17offline2026"
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "")
	if _, err := NewOfflineLabWriter(root, dir, "http://127.0.0.1:18081"); err == nil {
		t.Fatal("constructor worked without explicit offline gate")
	}
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	for _, endpoint := range []string{
		"https://127.0.0.1:18081", "http://localhost:18081",
		"http://[::1]:18081", "http://8.8.8.8:18081",
		"http://apigw.sberdisk.ru:18081", "http://127.0.0.1:18081/path",
		"http://127.0.0.1:18081?x=1", "http://foo@127.0.0.1:18081",
		"http://127.0.0.1",
	} {
		if _, err := NewOfflineLabWriter(root, dir, endpoint); err == nil {
			t.Errorf("untrusted network endpoint allowed: %q", endpoint)
		}
	}
	writer, err := NewOfflineLabWriter(root, dir, "http://127.0.0.1:18081")
	if err != nil {
		t.Fatal(err)
	}
	if !writer.offlineTest || writer.journal == nil {
		t.Fatal("offline guard not enabled")
	}
	if writer.c.endpoint != "http://127.0.0.1:18081" {
		t.Fatal("unexpected endpoint")
	}
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "")
	if _, err := NewOfflineLabWriter(root, dir, "http://127.0.0.1:18081"); err == nil {
		t.Fatal("offline guard could not be revoked")
	}
}

func TestOfflineLabWriterRejectsMissingJournal(t *testing.T) {
	t.Setenv("SBERDISK_V17_OFFLINE_LAB", "1")
	_, err := NewOfflineLabWriter("/_go_sberdisk_rwtest_v17offline2026", t.TempDir()+"/missing", "http://127.0.0.1:18081")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing journal accepted: %v", err)
	}
}
