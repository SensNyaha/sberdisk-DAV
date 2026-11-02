package chunkmerge

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func testIntentFixture(t *testing.T) (string, Manifest, Group, Part) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "manifest.json")
	digest := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	m := Manifest{Version: 1, Name: "media.mkv", Size: 256, Parts: []Part{
		{ID: "source-one", Offset: 0, Size: 128, SHA256: digest, Verified: true},
		{ID: "source-two", Offset: 128, Size: 128, SHA256: digest, Verified: true},
	}}
	if err := SaveAtomic(name, m); err != nil {
		t.Fatal(err)
	}
	group, err := PlanFinal(m.Parts, m.Size)
	if err != nil {
		t.Fatal(err)
	}
	output := Part{ID: "merged-output", Offset: 0, Size: 256, SHA256: digest, Level: 1, Verified: true}
	return name, m, group, output
}
func TestIntentRefusesDuplicateAndRequiresCommittedVerifiedManifest(t *testing.T) {
	name, m, g, result := testIntentFixture(t)
	intent, err := BeginIntent(name, m, "compact", result.ID, g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = BeginIntent(name, m, "compact", "another-output", g); !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("duplicate compaction was not blocked: %v", err)
	}
	got, err := InspectIntent(name)
	if err != nil || got != intent {
		t.Fatalf("journal metadata lost: %+v %v", got, err)
	}
	if err = CompleteIntent(name, intent, result); !errors.Is(err, ErrPendingOperation) {
		t.Fatal("no manifest commit but intent was cleared", err)
	}
	if err = m.ReplaceGroup(g, result); err != nil {
		t.Fatal(err)
	}
	if err = SaveAtomic(name, m); err != nil {
		t.Fatal(err)
	}
	if err = CompleteIntent(name, intent, Part{ID: "wrong-id", Offset: 0, Size: 256, SHA256: result.SHA256, Level: 1, Verified: true}); !errors.Is(err, ErrPendingOperation) {
		t.Fatal("intent accepted a mismatched result", err)
	}
	if err = CompleteIntent(name, intent, result); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(name + ".pending"); !os.IsNotExist(err) {
		t.Fatalf("completed journal marker persists: %v", err)
	}
	loaded, err := Load(name)
	if err != nil || len(loaded.Parts) != 1 || loaded.Parts[0] != result {
		t.Fatalf("post-crash manifest invalid: %+v %v", loaded, err)
	}
}
func TestUncommittedCloudOutputStaysQuarantinedAfterProcessCrash(t *testing.T) {
	const flag = "CHUNKMERGE_INTENT_CRASH_CHILD"
	if os.Getenv(flag) == "yes" {
		name := os.Getenv("CHUNKMERGE_CRASH_MANIFEST")
		m, err := Load(name)
		if err != nil {
			os.Exit(70)
		}
		g, err := PlanFinal(m.Parts, m.Size)
		if err != nil {
			os.Exit(71)
		}
		if _, err = BeginIntent(name, m, "final", "orphan-potentially-created", g); err != nil {
			os.Exit(72)
		}
		os.Exit(0) // OS process ends before cloud POST (or while it is in progress).
	}
	name, m, g, _ := testIntentFixture(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestUncommittedCloudOutputStaysQuarantinedAfterProcessCrash$")
	cmd.Env = append(os.Environ(), flag+"=yes", "CHUNKMERGE_CRASH_MANIFEST="+name)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	intent, err := InspectIntent(name)
	if err != nil || intent.Target != "orphan-potentially-created" {
		t.Fatalf("durable marker disappeared: %+v %v", intent, err)
	}
	if _, err = BeginIntent(name, m, "final", "duplicate-output", g); !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("restarted worker would repeat uncertain upload: %v", err)
	}
	if err = CompleteIntent(name, intent, Part{ID: intent.Target, Offset: intent.Offset, Size: intent.Size, SHA256: m.Parts[0].SHA256, Level: 1, Verified: true}); !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("uncommitted output incorrectly finalized: %v", err)
	}
}

func TestRecoverCommittedIntentAfterCrashBetweenSaveAndJournalRelease(t *testing.T) {
	name, m, g, result := testIntentFixture(t)
	_, err := BeginIntent(name, m, "compact", result.ID, g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = RecoverCommittedIntent(name); !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("premature local recovery accepted: %v", err)
	}
	if err = m.ReplaceGroup(g, result); err != nil {
		t.Fatal(err)
	}
	if err = SaveAtomic(name, m); err != nil {
		t.Fatal(err)
	}
	// Simulate OS crash exactly AFTER local manifest rename+fsync,
	// but BEFORE the pending marker could be removed.
	recovered, err := RecoverCommittedIntent(name)
	if err != nil || !recovered {
		t.Fatalf("safe metadata-only recovery failed: %v %v", recovered, err)
	}
	recovered, err = RecoverCommittedIntent(name)
	if err != nil || recovered {
		t.Fatalf("recovery not idempotent: %v %v", recovered, err)
	}
}

func TestIntentRejectsOutdatedOrUnrelatedGroup(t *testing.T) {
	name, m, g, _ := testIntentFixture(t)
	g.Parts[0].SHA256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, e := BeginIntent(name, m, "compact", "unexpected-output", g); !errors.Is(e, ErrInvalid) {
		t.Fatalf("stale group was accepted: %v", e)
	}
	if _, e := os.Lstat(name + ".pending"); !os.IsNotExist(e) {
		t.Fatalf("stale operation created pending marker: %v", e)
	}
}
func TestManifestAndIntentSymlinkRejected(t *testing.T) {
	name, m, g, _ := testIntentFixture(t)
	alias := name + ".alias"
	if e := os.Symlink(name, alias); e != nil {
		t.Skipf("no symlink support: %v", e)
	}
	if _, e := Load(alias); !errors.Is(e, ErrInvalid) {
		t.Fatalf("symlink manifest loaded: %v", e)
	}
	intent, e := BeginIntent(name, m, "compact", "real-output", g)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(name + ".pending"); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(alias, name+".pending"); e != nil {
		t.Fatal(e)
	}
	if _, e = InspectIntent(name); !errors.Is(e, ErrInvalid) {
		t.Fatalf("symlink intent loaded: %v", e)
	}
	_ = intent
}

func TestConcurrentCompactorsOnlyOneDurableIntent(t *testing.T) {
	name, m, g, result := testIntentFixture(t)
	const workers = 16
	results := make(chan error, workers)
	for i := 0; i < workers; i++ {
		go func() {
			_, e := BeginIntent(name, m, "compact", result.ID, g)
			results <- e
		}()
	}
	successes := 0
	for i := 0; i < workers; i++ {
		e := <-results
		if e == nil {
			successes++
		} else if !errors.Is(e, ErrPendingOperation) {
			t.Fatalf("unexpected concurrent error: %v", e)
		}
	}
	if successes != 1 {
		t.Fatalf("exactly one worker must own cloud mutation intent, got %d", successes)
	}
	if _, e := InspectIntent(name); e != nil {
		t.Fatalf("winning journal intent lost: %v", e)
	}
}
