package sberdisk

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/SensNyaha/sberdisk-DAV/internal/testtemp"
)

func TestConfirmedOwnedUploadPendingRelease(t *testing.T) {
	const root = "/_go_sberdisk_rwtest_confirmedrelease"
	const full = root + "/files/original.bin"
	const id, size int64 = 123, 4096
	owner := strings.Repeat("a", 64)
	sha := strings.Repeat("b", 64)
	for _, kind := range []string{"matching", "absent", "no-receipt", "foreign-owner", "changed-marker"} {
		t.Run(kind, func(t *testing.T) {
			dir := testtemp.Dir(t)
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			j, err := openSandboxUploadJournal(root, dir)
			if err != nil {
				t.Fatal(err)
			}
			if kind != "absent" {
				if err := j.acquireWithOwner(full, size, owner); err != nil {
					t.Fatal(err)
				}
				if err := j.setSourceChecksum(full, sha); err != nil {
					t.Fatal(err)
				}
			}
			if kind != "no-receipt" && kind != "absent" {
				if err := j.recordOwnedUpload(full, id, size); err != nil {
					t.Fatal(err)
				}
			}
			requestOwner := owner
			if kind == "foreign-owner" {
				requestOwner = strings.Repeat("c", 64)
			}
			settle, err := PrepareConfirmedSandboxUploadRelease(root, dir, full, requestOwner, id, size, sha)
			switch kind {
			case "absent":
				if err != nil || settle != nil {
					t.Fatal("ordinary read with no pending marker needs no settlement", err)
				}
				return
			case "no-receipt", "foreign-owner":
				if !errors.Is(err, ErrSandboxUploadOutcomeUncertain) || settle != nil {
					t.Fatal("unsupported release admitted", err)
				}
			default:
				if err != nil || settle == nil {
					t.Fatal("matched records must permit settlement after proof", err)
				}
			}
			if present, err := j.contains(full); err != nil || !present {
				t.Fatal("preparation changed pending record", err)
			}
			if kind == "changed-marker" {
				if err := j.setSourceChecksum(full, strings.Repeat("d", 64)); err != nil {
					t.Fatal(err)
				}
				if err := settle(); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
					t.Fatal("changed marker was admitted", err)
				}
			}
			if kind == "matching" {
				if err := settle(); err != nil {
					t.Fatal(err)
				}
				if _, err := ReadSandboxOwnedUploadFor(root, dir, full, id, owner); err != nil {
					t.Fatal("original receipt missing after release", err)
				}
			}
			if present, err := j.contains(full); err != nil || present != (kind != "matching") {
				t.Fatal("wrong journal outcome", err)
			}
		})
	}
}
