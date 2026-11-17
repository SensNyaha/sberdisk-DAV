//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"time"

	sdk "example.com/go-sberdisk/pkg/sberdisk"
)

func TestCompletionCleanupWorkerPolicyLocalReviewOnly(t *testing.T) {
	if os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_LOCAL_REVIEW") != "1" {
		t.Skip("explicit private policy review only")
	}
	p, err := readCleanupPolicy(os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256"))
	if err != nil {
		t.Fatal("production policy decoder refused bytes/hash", err)
	}
	objects, bytes := 0, int64(0)
	for _, plan := range p.Plans {
		objects += plan.SourceObjects
		bytes += plan.SourceBytes
	}
	if len(p.Plans) != 2 || objects != 4 || bytes != 262144 {
		t.Fatal("unexpected private review scope")
	}
	t.Log("OWNER_CLEANUP_EXACT_POLICY_LOCAL_REVIEW_PASS jobs=2 sources=4 source_bytes=262144 no_sdk=true")
}

// Preparation is separate. This helper only accepts the reviewed four-ID
// policy and explicit scoped soft-delete opt-in; it never has purge approval.
func TestCompletionCleanupWorkerRealApprovedMount(t *testing.T) {
	if os.Getenv("SBERDISK_LIVE_OWNER_CLEANUP_APPROVED") != "1" {
		t.Skip("separate exact-ID mounted soft-delete consent required")
	}
	if os.Getenv("SBERDISK_APPROVE_LIVE_CLEANUP") != "1" {
		t.Fatal("scoped soft-delete consent missing")
	}
	const base = "/data/completion-gc-prepare"
	policyFile, policySHA := os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY"), os.Getenv("SBERDISK_OWNER_CLEANUP_POLICY_SHA256")
	p, err := readCleanupPolicy(policyFile, policySHA)
	if err != nil || len(p.Plans) != 2 {
		t.Fatal("exact two-job private policy unavailable", err)
	}
	first := p.Plans[0]
	if first.State != base+"/state" || first.Queue != base+"/queue" || !regexp.MustCompile(`^/_go_sberdisk_rwtest_v131gcprepare_[a-f0-9]{16}$`).MatchString(first.Scope) {
		t.Fatal("bounded original preparation required")
	}
	objects, sourceBytes, finalBytes := 0, int64(0), int64(0)
	seeds := map[string][]byte{}
	for _, plan := range p.Plans {
		objects += plan.SourceObjects
		sourceBytes += plan.SourceBytes
		finalBytes += plan.FinalBytes
		for _, file := range plan.Files {
			b, e := os.ReadFile(filepath.Join(base, "seed", file.File))
			h := sha256.Sum256(b)
			if e != nil || int64(len(b)) != file.Final.Identity.Size || hex.EncodeToString(h[:]) != file.Final.SHA256 {
				t.Fatal("independent original changed", e)
			}
			seeds[file.File] = b
		}
	}
	if objects != 4 || sourceBytes != 262144 || finalBytes != 184021 || len(seeds) != 3 {
		t.Fatal("approved scope changed")
	}
	cli := os.Getenv("SBERDISK_COMPLETION_CLI")
	if !filepath.IsAbs(cli) {
		t.Fatal("immutable current CLI required")
	}
	mnt := base + "/mnt"
	if exec.Command("mountpoint", "-q", mnt).Run() == nil {
		t.Fatal("mount already active; no second owner")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	args := []string{"-backend", "sberdisk", "-action", "mount", "-multi", "-state", first.State, "-completion-queue", first.Queue, "-mountpoint", mnt, "-sandbox-root", first.Scope, "-sdk-journal-dir", base + "/journal", "-token-file", "/run/sberdisk/token.json", "-completion-cleanup-policy", policyFile, "-completion-cleanup-policy-sha256", policySHA, "-approve-chunk-delete", "-approve-live-cleanup", "-approve-live-writes", "-block-bytes", "65536", "-stage-max-bytes", "131072", "-total-stage-max-bytes", "262144", "-max-live-file-bytes", "1048576", "-max-live-transfer-bytes", "5000000", "-network-max-requests", "4", "-network-rate-mibps", "4"}
	cmd := exec.CommandContext(ctx, cli, args...)
	out, err := os.OpenFile(base+"/owner-cleanup-mount-output.txt", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("one-use output already exists; inspect without replay", err)
	}
	defer out.Close()
	cmd.Stdout, cmd.Stderr = out, out
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	terminal, mounted := false, false
	defer func() {
		if !terminal {
			if exec.Command("mountpoint", "-q", mnt).Run() == nil {
				_ = exec.Command("fusermount3", "-u", mnt).Run()
			}
			select {
			case <-done:
			case <-time.After(15 * time.Second):
				t.Error("same cleanup owner terminal unconfirmed; no restart")
			}
		}
	}()
	for i := 0; i < 200; i++ {
		if exec.Command("mountpoint", "-q", mnt).Run() == nil {
			mounted = true
			break
		}
		select {
		case err = <-done:
			terminal = true
			t.Fatal("actual owner ended before readiness", err)
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !mounted {
		t.Fatal("same owner mount unavailable")
	}
	fds := map[string]*os.File{}
	defer func() {
		for _, fd := range fds {
			_ = fd.Close()
		}
	}()
	for file := range seeds {
		fd, e := os.Open(filepath.Join(mnt, file))
		if e != nil {
			t.Fatal(e)
		}
		fds[file] = fd
	}
	for {
		complete := true
		for _, plan := range p.Plans {
			var r completionCleanupResult
			if completionRead(filepath.Join(first.Queue, cleanupResultName(plan.InfoHash)), &r) != nil || r.Phase != "soft-delete-complete" || r.PolicySHA256 != policySHA {
				complete = false
			}
		}
		if complete {
			break
		}
		select {
		case err = <-done:
			terminal = true
			t.Fatal("same owner stopped before approved cleanup", err)
		case <-ctx.Done():
			t.Fatal("same owner deadline; preserve without replay")
		case <-time.After(100 * time.Millisecond):
		}
	}
	for file, want := range seeds {
		got := make([]byte, len(want))
		nr, e := fds[file].ReadAt(got, 0)
		if e != nil || nr != len(got) || !bytes.Equal(got, want) {
			t.Fatal("same open descriptor lost final bytes", e)
		}
		rw, e := os.OpenFile(filepath.Join(mnt, file), os.O_RDWR, 0)
		if e != nil {
			t.Fatal(e)
		}
		_, e = rw.WriteAt([]byte{0}, 0)
		_ = rw.Close()
		if !errors.Is(e, syscall.EROFS) {
			t.Fatal("completion seal lost", e)
		}
		_ = fds[file].Close()
		delete(fds, file)
	}
	if exec.Command("fusermount3", "-u", mnt).Run() != nil {
		t.Fatal("same owner unmount failed")
	}
	select {
	case err = <-done:
		terminal = true
		if err != nil {
			t.Fatal("actual owner failed", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("actual owner terminal unknown")
	}
	if err = out.Sync(); err != nil {
		t.Fatal(err)
	}
	q, err := openCompletionQueue(first.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if q.gcFence(ctx) != nil || checkGCReviewJournal(ctx, first.Scope, base+"/journal") != nil {
		t.Fatal("cleanup quarantine remains")
	}
	client, err := sdk.New(privateJSONCredentials{path: "/run/sberdisk/token.json"})
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range p.Plans {
		for _, file := range plan.Files {
			for _, s := range file.Sources {
				obs, e := client.InspectOwnedSoftDelete(ctx, first.Scope, base+"/journal", first.Scope+"/"+s.Key, s.Identity.ID, s.Identity.Size)
				if e != nil || !obs.ExpectedInTrash || obs.ExpectedStillActive || obs.PathReused {
					t.Fatal("exact owned source not in Trash", e)
				}
			}
		}
	}
	if err = completionCrashWrite(base+"/owner-cleanup-result.json", map[string]any{"jobs": 2, "files": 3, "source_objects": 4, "source_bytes": sourceBytes, "final_bytes": finalBytes, "actual_cli_owner_worker": true, "open_fd_final_bytes": true, "seal_erofs": true, "owned_sources_in_trash": true, "pending": 0, "purge": false, "uncertain_post_replay": false, "policy_sha256": policySHA}); err != nil {
		t.Fatal(err)
	}
	t.Log("ACTUAL_OWNER_CLEANUP_EXACT_FOUR_SOURCE_SOFT_DELETE_SAME_FD_FINALS_PASS")
}
