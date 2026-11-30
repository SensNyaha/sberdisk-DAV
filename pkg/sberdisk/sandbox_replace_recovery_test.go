package sberdisk

import (
	"bytes"
	"errors"
	"os"
	"path"
	"strings"
	"testing"
)

func TestResumeReplacementPublishesOnlyTheUnattemptedRename(t *testing.T) {
	for _, phase := range []string{"old_rename_intent", "old_renamed"} {
		t.Run(phase, func(t *testing.T) {
			w, f, r := uncertainReplacementFixture(t, 1, 0)
			r.Phase = phase
			if err := w.saveReplacement(r, false); err != nil {
				t.Fatal(err)
			}
			f.onRename = func(step int) {
				intent, err := w.loadReplacement(r.Target)
				if err != nil || step != 2 || intent.Transaction != r.Transaction || intent.Phase != "publish_rename_intent" {
					t.Error("publication received before the matching intent", step, err)
				}
			}
			fresh := &SandboxWriter{c: w.c, root: w.root, offlineTest: true, journal: w.journal}
			got, err := fresh.ResumeReplacement(t.Context(), r.Target, r.Transaction)
			if err != nil || got.Transaction != r.Transaction || got.Current.ID != r.CandidateID || got.Backup.ID != r.PreviousID {
				t.Fatal("resume did not publish the original candidate and retain its backup", err)
			}
			if _, err = fresh.ResumeReplacement(t.Context(), r.Target, r.Transaction); !errors.Is(err, ErrReplacementPending) {
				t.Fatal("resume accepted a complete generation", err)
			}
			got, err = fresh.RecoverPublishedReplacement(t.Context(), r.Target, r.Transaction)
			if err != nil || got.Current.ID != r.CandidateID || got.Backup.ID != r.PreviousID {
				t.Fatal("fresh verification of resumed publication failed", err)
			}
			pending, err := w.journal.hasAnyPending(t.Context())
			if err != nil || pending || f.renames != 2 || f.uploads != 1 || f.deletes != 0 {
				t.Fatal("resume sent an extra mutation or retained its reservations", err)
			}
		})
	}
}

func TestResumeReplacementNeverReplaysAnUncertainPublication(t *testing.T) {
	for _, applied := range []bool{true, false} {
		name := "unapplied"
		if applied {
			name = "applied"
		}
		t.Run(name, func(t *testing.T) {
			w, f, r := uncertainReplacementFixture(t, 1, 0)
			if applied {
				f.failRename = 2
			} else {
				f.rejectRename = 2
			}
			_, err := w.ResumeReplacement(t.Context(), r.Target, r.Transaction)
			if !errors.Is(err, ErrReplacementPending) || !IsStatus(err, 503) {
				t.Fatal("first publication outcome was not retained", err)
			}
			before, err := w.loadReplacement(r.Target)
			if err != nil || before.Phase != "publish_rename_intent" {
				t.Fatal("publication intent was not kept", err)
			}
			fresh := &SandboxWriter{c: w.c, root: w.root, offlineTest: true, journal: w.journal}
			if _, err = fresh.ResumeReplacement(t.Context(), r.Target, r.Transaction); !errors.Is(err, ErrReplacementPending) {
				t.Fatal("resume accepted an already attempted publication", err)
			}
			after, err := w.loadReplacement(r.Target)
			if err != nil || after != before || f.renames != 2 || f.uploads != 1 || f.deletes != 0 {
				t.Fatal("resume modified evidence or replayed an uncertain POST", err)
			}
			_, err = fresh.RecoverPublishedReplacement(t.Context(), r.Target, r.Transaction)
			if (applied && err != nil) || (!applied && !errors.Is(err, ErrReplacementPending)) || f.renames != 2 {
				t.Fatal("read-only recovery accepted an unproved outcome or replayed the rename", err)
			}
		})
	}
}

func TestResumeReplacementRefusesUnprovedBackupOrVacancy(t *testing.T) {
	for _, condition := range []string{"first rename unapplied", "foreign target", "changed candidate", "missing reservation", "legacy intent"} {
		t.Run(condition, func(t *testing.T) {
			reject := 0
			if condition == "first rename unapplied" {
				reject = 1
			}
			w, f, r := uncertainReplacementFixture(t, 1, reject)
			switch condition {
			case "foreign target":
				f.mu.Lock()
				f.entries[r.Target] = Entry{ID: 50, Name: path.Base(r.Target), FilePath: f.root, Bytes: 1}
				f.mu.Unlock()
			case "changed candidate":
				f.mu.Lock()
				f.bytes[r.CandidateID] = []byte("y")
				f.mu.Unlock()
			case "missing reservation":
				if err := w.journal.release(r.Candidate); err != nil {
					t.Fatal(err)
				}
			case "legacy intent":
				r.Version, r.Phase = 1, "old_renamed"
				if err := w.saveReplacement(r, false); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(w.replacementPath(r.Target))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.ResumeReplacement(t.Context(), r.Target, r.Transaction); !errors.Is(err, ErrReplacementPending) {
				t.Fatal("resume accepted unproved evidence", err)
			}
			after, err := os.ReadFile(w.replacementPath(r.Target))
			if err != nil || !bytes.Equal(before, after) || f.uploads != 1 || f.renames != 1 || f.deletes != 0 {
				t.Fatal("refusal changed evidence or sent a mutation", err)
			}
		})
	}
}

func TestRecoverPublishedReplacementSettlesOnlyAfterExactProof(t *testing.T) {
	for _, phase := range []string{"publish_rename_intent", "published", "verified"} {
		t.Run(phase, func(t *testing.T) {
			w, f, record := uncertainReplacementFixture(t, 2, 0)
			record.Phase = phase
			if err := w.saveReplacement(record, false); err != nil {
				t.Fatal(err)
			}
			if phase == "verified" {
				if err := w.journal.release(record.Candidate); err != nil {
					t.Fatal(err)
				}
			}
			unrelated := path.Join(f.root, "unrelated.bin")
			if err := w.journal.acquire(unrelated, 19); err != nil {
				t.Fatal(err)
			}
			unrelatedBefore, err := os.ReadFile(w.journal.marker(unrelated))
			if err != nil {
				t.Fatal(err)
			}
			fresh := &SandboxWriter{c: w.c, root: w.root, offlineTest: true, journal: w.journal}
			inspection, err := fresh.InspectReplacement(t.Context(), record.Target)
			if err != nil || inspection.Transaction != record.Transaction || inspection.Phase != phase {
				t.Fatal("inspection did not select the original transaction", inspection, err)
			}
			for i := 0; i < 2; i++ {
				r, err := fresh.RecoverPublishedReplacement(t.Context(), record.Target, inspection.Transaction)
				if err != nil || r.Transaction != record.Transaction || r.Current.ID != record.CandidateID || r.Backup.ID != record.PreviousID {
					t.Fatal("recovery receipt differs from original objects", r, err)
				}
			}
			settled, err := w.loadReplacement(record.Target)
			if err != nil || settled.Phase != "complete" || settled.Transaction != record.Transaction {
				t.Fatal("recovery did not settle the original record", settled.Phase, err)
			}
			markers, err := w.journal.list()
			if err != nil || len(markers) != 1 || markers[0].PathDigest != w.journal.digest(unrelated) {
				t.Fatal("recovery did not release exactly its own markers", markers, err)
			}
			unrelatedAfter, err := os.ReadFile(w.journal.marker(unrelated))
			if err != nil || !bytes.Equal(unrelatedBefore, unrelatedAfter) || f.renames != 2 || f.uploads != 1 || f.deletes != 0 {
				t.Fatal("recovery changed unrelated evidence or replayed a mutation", err)
			}
		})
	}
}

func TestRecoverPublishedReplacementRefusesMissingOrForeignEvidence(t *testing.T) {
	for _, condition := range []string{"first rename", "second rename not applied", "wrong transaction", "foreign marker",
		"missing marker", "changed backup", "candidate reappeared", "missing parent on layout check"} {
		t.Run(condition, func(t *testing.T) {
			fail, reject := 2, 0
			if condition == "first rename" {
				fail = 1
			} else if condition == "second rename not applied" {
				reject = 2
			}
			w, f, r := uncertainReplacementFixture(t, fail, reject)
			transaction := r.Transaction
			switch condition {
			case "wrong transaction":
				transaction = strings.Repeat("a", 64)
			case "foreign marker", "missing marker":
				if err := w.journal.release(r.Backup); err != nil {
					t.Fatal(err)
				}
				if condition == "foreign marker" {
					if err := w.journal.acquireWithOwner(r.Backup, r.PreviousSize, strings.Repeat("b", 64)); err != nil {
						t.Fatal(err)
					}
				}
			case "changed backup":
				f.mu.Lock()
				f.bytes[r.PreviousID] = []byte("bad-content")
				f.mu.Unlock()
			case "candidate reappeared":
				f.mu.Lock()
				f.entries[r.Candidate] = Entry{ID: 50, Name: path.Base(r.Candidate), FilePath: f.root, Bytes: 1}
				f.mu.Unlock()
			case "missing parent on layout check":
				f.mu.Lock()
				// Two metadata reads for each digest, then the final layout listing.
				f.rejectList = f.lists + 5
				f.mu.Unlock()
			}
			names := []string{w.replacementPath(r.Target), w.journal.marker(r.Target), w.journal.marker(r.Candidate), w.journal.marker(r.Backup)}
			before := make([][]byte, len(names))
			for i, name := range names {
				data, err := os.ReadFile(name)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					t.Fatal(err)
				}
				before[i] = data
			}
			if _, err := w.RecoverPublishedReplacement(t.Context(), r.Target, transaction); !errors.Is(err, ErrReplacementPending) {
				t.Fatal("recovery accepted ambiguous evidence", err)
			}
			for i, name := range names {
				data, err := os.ReadFile(name)
				if (err != nil && !errors.Is(err, os.ErrNotExist)) || !bytes.Equal(data, before[i]) {
					t.Fatal("recovery changed retained evidence", i, err)
				}
			}
			if f.renames != fail || f.uploads != 1 || f.deletes != 0 {
				t.Fatal("recovery replayed a mutation")
			}
		})
	}
}

func uncertainReplacementFixture(t *testing.T, fail, reject int) (*SandboxWriter, *replaceFixture, replacementRecord) {
	t.Helper()
	w, f := newReplaceFixture(t, fail, false)
	f.rejectRename = reject
	full := path.Join(f.root, "file.bin")
	_, err := w.ReplaceWithBackup(t.Context(), full, 10, "application/octet-stream", 1, strings.NewReader("x"))
	if !errors.Is(err, ErrReplacementPending) || !IsStatus(err, 503) {
		t.Fatal("fixture did not stop at the requested dispatch", err)
	}
	record, err := w.loadReplacement(full)
	if err != nil {
		t.Fatal(err)
	}
	return w, f, record
}
