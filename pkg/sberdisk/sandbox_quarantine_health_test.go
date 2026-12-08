package sberdisk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/internal/testtemp"
)

func TestQuarantineHealthLocalOnlyAndNoRelease(t *testing.T) {
	root := safeConcurrentTestRoot
	journal := testtemp.Dir(t)
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	empty, err := InspectSandboxQuarantineHealth(root, journal, now, 24*time.Hour, 0)
	if err != nil || empty.Alert || empty.PendingTotal != 0 {
		t.Fatalf("empty inventory should not alert: %+v err=%v", empty, err)
	}
	j, err := openSandboxUploadJournal(root, journal)
	if err != nil {
		t.Fatal(err)
	}
	recent := root + "/recent.bin"
	if err := j.acquire(recent, 100); err != nil {
		t.Fatal(err)
	}
	if err := j.setSourceChecksum(recent, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	stale := root + "/stale.bin"
	if err := j.acquire(stale, 200); err != nil {
		t.Fatal(err)
	}
	rec, err := j.info(stale)
	if err != nil {
		t.Fatal(err)
	}
	rec.CreatedAt = now.Add(-72 * time.Hour)
	raw, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(j.marker(stale), append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	legacy := root + "/legacy.bin"
	if err := os.WriteFile(j.marker(legacy), []byte("sberdisk-sandbox-pending-v1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(j.marker(stale))
	if err != nil {
		t.Fatal(err)
	}
	health, err := InspectSandboxQuarantineHealth(root, journal, now, 24*time.Hour, 10)
	if err != nil {
		t.Fatal(err)
	}
	if health.PendingTotal != 3 || health.LegacyV1 != 1 || health.UnknownAge != 1 ||
		health.OverReviewAge != 1 || health.MissingSourceSHA256 != 2 ||
		health.PendingBytesKnown != 300 || !health.Alert {
		t.Fatalf("unexpected inventory: %+v", health)
	}
	after, err := os.ReadFile(j.marker(stale))
	if err != nil || string(after) != string(before) {
		t.Fatal("inventory modified an existing quarantine")
	}
	if _, err := os.Stat(j.marker(recent)); err != nil {
		t.Fatal("normal marker vanished")
	}
	if _, err := os.Stat(j.marker(legacy)); err != nil {
		t.Fatal("legacy marker vanished")
	}
	// A huge allowance never overrides the fact that a stale marker
	// needs review. Age is NOT evidence of provider session expiry.
	highThreshold, err := InspectSandboxQuarantineHealth(root, journal, now, 24*time.Hour, 10000)
	if err != nil || !highThreshold.Alert {
		t.Fatalf("stale marker was ignored: %+v %v", highThreshold, err)
	}
}
func TestQuarantineHealthFutureClockAndCorruptFailClosed(t *testing.T) {
	root := safeConcurrentTestRoot
	journal := testtemp.Dir(t)
	if err := os.Chmod(journal, 0700); err != nil {
		t.Fatal(err)
	}
	j, err := openSandboxUploadJournal(root, journal)
	if err != nil {
		t.Fatal(err)
	}
	full := root + "/future.bin"
	if err := j.acquire(full, 4); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(-48 * time.Hour)
	health, err := InspectSandboxQuarantineHealth(root, journal, now, 24*time.Hour, 100)
	if err != nil || health.FutureTimestamp != 1 || !health.Alert {
		t.Fatalf("future clock unrecognized: %+v %v", health, err)
	}
	if _, err := InspectSandboxQuarantineHealth(root, journal, now, 0, 0); err == nil {
		t.Fatal("invalid threshold allowed")
	}
	if err := os.WriteFile(filepath.Join(journal, strings.Repeat("f", 64)+".pending"), []byte("not valid JSON"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSandboxQuarantineHealth(root, journal, time.Now(), 24*time.Hour, 0); err == nil {
		t.Fatal("corrupt marker skipped")
	}
}
