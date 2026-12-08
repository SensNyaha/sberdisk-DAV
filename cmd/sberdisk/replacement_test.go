package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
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
	for _, command := range []string{"recover", "resume"} {
		t.Run(command, func(t *testing.T) {
			args := append([]string{"replacement", command}, common...)
			if err := run(args); err == nil || !strings.Contains(err.Error(), "--transaction") {
				t.Fatal("accepted an omitted transaction argument", err)
			}
			if err := run(append(args, "--transaction", "invalid")); !errors.Is(err, sberdisk.ErrWriteContractUnverified) {
				t.Fatal("accepted an invalid transaction ID", err)
			}
			if err := run(append(args, "--transaction", strings.Repeat("a", 64))); !errors.Is(err, sberdisk.ErrReplacementPending) {
				t.Fatal("accepted a transaction missing from the journal", err)
			}
		})
	}
}
