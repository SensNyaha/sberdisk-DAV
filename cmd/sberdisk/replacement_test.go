package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/go-sberdisk/pkg/sberdisk"
)

func TestReplacementCommandsRequireExactJournalAndTransaction(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const root = "/_go_sberdisk_rwtest_command_fixture"
	common := []string{"--token-file", filepath.Join(dir, "deliberately-absent-token.json"), "--sandbox-root", root, "--journal-dir", dir, "--target", root + "/file.bin"}
	if err := run(append([]string{"replacement", "inspect"}, common...)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("inspect did not reach the original journal", err)
	}
	recoverArgs := append([]string{"replacement", "recover"}, common...)
	if err := run(recoverArgs); err == nil || !strings.Contains(err.Error(), "--transaction") {
		t.Fatal("recovery accepted an omitted transaction argument", err)
	}
	if err := run(append(recoverArgs, "--transaction", "invalid")); !errors.Is(err, sberdisk.ErrWriteContractUnverified) {
		t.Fatal("recovery accepted an invalid transaction ID", err)
	}
	if err := run(append(recoverArgs, "--transaction", strings.Repeat("a", 64))); !errors.Is(err, sberdisk.ErrReplacementPending) {
		t.Fatal("recovery accepted a transaction missing from the journal", err)
	}
}
