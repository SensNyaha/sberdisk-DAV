package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrashPurgeRecoverRequiresExclusiveOwnerConfirmation(t *testing.T) {
	err := runTrash(context.Background(), []string{
		"purge-recover", "--token-file=/missing/token.json", "--sandbox-root=/_go_sberdisk_rwtest_fixture",
		"--journal-dir=/private/journal", "--target=/_go_sberdisk_rwtest_fixture/chunk.bin", "--id=7", "--size=4096",
	})
	if err == nil {
		t.Fatal("recovery proceeded without confirmation that the original mutator is quiesced")
	}
}

func TestTrashPurgeInspectIsReadOnlyAndDoesNotRequireQuiescence(t *testing.T) {
	private := t.TempDir()
	err := runTrash(context.Background(), []string{
		"purge-inspect", "--token-file=" + filepath.Join(private, "token.json"), "--sandbox-root=/_go_sberdisk_rwtest_fixture",
		"--journal-dir=" + filepath.Join(private, "journal"), "--state-dir=" + filepath.Join(private, "state"), "--target=/_go_sberdisk_rwtest_fixture/chunk.bin",
		"--id=7", "--size=4096", "--maximum-bytes=1048576",
		"--expected-ledger-sha256=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	if err == nil || strings.Contains(err.Error(), "exclusive ownership confirmation") || !strings.Contains(err.Error(), "ledger") {
		t.Fatalf("inspect should pass argument validation without owner confirmation and stop at the missing local ledger: %v", err)
	}
}

func TestTrashPurgeRecoverAcceptsNoMutationApprovalFlags(t *testing.T) {
	err := runTrash(context.Background(), []string{
		"purge-recover", "--token-file=/missing/token.json", "--sandbox-root=/_go_sberdisk_rwtest_fixture",
		"--journal-dir=/private/journal", "--target=/_go_sberdisk_rwtest_fixture/chunk.bin", "--id=7", "--size=4096",
		"--confirm-owner-quiesced", "--approve-permanent-delete",
	})
	if err == nil {
		t.Fatal("GET-only recovery accepted an irreversible mutation flag")
	}
}

func TestTrashPurgeRecoverRejectsForeignTargetBeforeClientCreation(t *testing.T) {
	err := runTrash(context.Background(), []string{
		"purge-recover", "--token-file=/missing/token.json", "--sandbox-root=/_go_sberdisk_rwtest_fixture",
		"--journal-dir=/private/journal", "--target=/_go_sberdisk_rwtest_other/chunk.bin", "--id=7", "--size=4096",
		"--confirm-owner-quiesced",
	})
	if err == nil {
		t.Fatal("foreign path reached credential/client initialization")
	}
}
