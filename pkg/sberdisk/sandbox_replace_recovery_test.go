package sberdisk

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReplacementJournalRejectsDuplicateKeysAndSymlink(t *testing.T) {
	w, f := newReplaceFixture(t, 0, false)
	full := path.Join(f.root, "file.bin")
	if _, err := w.ReplaceWithBackup(t.Context(), full, 10, "application/octet-stream", 1, strings.NewReader("x")); err != nil {
		t.Fatal("fixture replacement failed", err)
	}
	journal := w.replacementPath(full)
	valid, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	duplicate := bytes.Replace(valid, []byte(`"phase":"complete"`), []byte(`"phase":"published","phase":"complete"`), 1)
	if bytes.Equal(duplicate, valid) {
		t.Fatal("fixture did not contain the completed phase")
	}
	if len(valid) >= 8193 {
		t.Fatal("valid replacement journal no longer fits the bounded fixture")
	}
	unknown := append(bytes.Clone(valid[:len(valid)-1]), []byte(`,"unexpected":true}`)...)
	oversized := append(bytes.Clone(valid), bytes.Repeat([]byte{' '}, 8193-len(valid))...)
	for name, data := range map[string][]byte{"duplicate key": duplicate, "unknown field": unknown, "over 8 KiB": oversized} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(journal, data, 0600); err != nil {
				t.Fatal(err)
			}
			requests := f.requests
			if _, err := w.InspectReplacement(t.Context(), full); !errors.Is(err, ErrReplacementPending) {
				t.Fatal("invalid transaction record was accepted", err)
			}
			got, err := os.ReadFile(journal)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatal("refusal changed the evidence", err)
			}
			if f.requests != requests {
				t.Fatal("invalid local record caused provider access")
			}
		})
	}
	if runtime.GOOS != "windows" {
		if err := os.WriteFile(journal, valid, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(journal, 0644); err != nil {
			t.Fatal(err)
		}
		requests := f.requests
		if _, err := w.InspectReplacement(t.Context(), full); !errors.Is(err, ErrReplacementPending) {
			t.Fatal("public transaction journal was accepted", err)
		}
		got, err := os.ReadFile(journal)
		if err != nil || !bytes.Equal(got, valid) {
			t.Fatal("permission refusal changed the evidence", err)
		}
		if f.requests != requests {
			t.Fatal("public local record caused provider access")
		}
		if err := os.Chmod(journal, 0600); err != nil {
			t.Fatal(err)
		}
		backup := filepath.Join(w.journal.dir, "replacement-record-target")
		if err := os.Rename(journal, backup); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(backup, journal); err != nil {
			t.Fatal(err)
		}
		if _, err := w.InspectReplacement(t.Context(), full); !errors.Is(err, ErrReplacementPending) {
			t.Fatal("symlinked transaction journal was accepted", err)
		}
		if f.requests != requests {
			t.Fatal("symlinked local record caused provider access")
		}
	}
}

func TestResumeReplacementBeforeFirstRename(t *testing.T) {
	for _, cut := range []struct {
		name, phase string
		residual    bool
		claims      int
	}{
		{name: "owned upload", phase: "preparing"},
		{name: "receipt before marker release", phase: "preparing", residual: true},
		{name: "partial reservations", phase: "candidate_verified", claims: 1},
		{name: "complete reservations", phase: "reserved", claims: 3},
	} {
		t.Run(cut.name, func(t *testing.T) {
			w, f, r, id := replacementBeforeBackupFixture(t, cut.phase, cut.claims)
			if cut.residual {
				receipt, err := w.journal.readOwnedUpload(r.Candidate, id)
				if err != nil {
					t.Fatal(err)
				}
				pending, err := json.Marshal(PendingUploadInfo{
					Version: 3, PathDigest: receipt.PathDigest, ExpectedSize: r.Size,
					CreatedAt: receipt.CreatedAt, OwnerSHA256: r.Transaction, SourceSHA256: receipt.SourceSHA256,
				})
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(w.journal.marker(r.Candidate), pending, 0600); err != nil {
					t.Fatal(err)
				}
			}
			f.onRename = func(step int) {
				intent, err := w.loadReplacement(r.Target)
				want := map[int]string{1: "old_rename_intent", 2: "publish_rename_intent"}[step]
				if err != nil || want == "" || intent.Phase != want || intent.Transaction != r.Transaction ||
					intent.PreviousID != r.PreviousID || intent.CandidateID != id {
					t.Error("rename arrived without the original dispatch intent", step, err)
				}
			}
			fresh := &SandboxWriter{c: w.c, root: w.root, offlineTest: true, journal: w.journal}
			got, err := fresh.ResumeReplacement(t.Context(), r.Target, r.Transaction)
			if err != nil || got.Current.ID != id || got.Backup.ID != r.PreviousID || got.Transaction != r.Transaction {
				t.Fatal("resumed replacement differs", err)
			}
			if _, err = fresh.ResumeReplacement(t.Context(), r.Target, r.Transaction); !errors.Is(err, ErrReplacementPending) {
				t.Fatal("complete transaction was accepted again", err)
			}
			pending, err := w.journal.hasAnyPending(t.Context())
			f.mu.Lock()
			uploads, renames, deletes := f.uploads, f.renames, f.deletes
			f.mu.Unlock()
			if err != nil || pending || uploads != 1 || renames != 2 || deletes != 0 {
				t.Fatal("unexpected mutations or residual claims", uploads, renames, deletes, err)
			}
		})
	}
}

func TestResumeReplacementBeforeBackupRefusesUnprovedCandidateOrLayout(t *testing.T) {
	for _, condition := range []string{"missing receipt", "changed original", "occupied backup", "foreign claim", "missing reserved claim"} {
		t.Run(condition, func(t *testing.T) {
			phase, claims := "candidate_verified", 0
			if condition == "missing receipt" {
				phase = "preparing"
			}
			if condition == "missing reserved claim" {
				phase, claims = "reserved", 2
			}
			w, f, r, id := replacementBeforeBackupFixture(t, phase, claims)
			switch condition {
			case "missing receipt":
				if err := os.Remove(w.journal.ownedUploadPath(r.Candidate, id)); err != nil {
					t.Fatal(err)
				}
			case "changed original":
				f.bytes[r.PreviousID] = []byte("old-contenc")
			case "occupied backup":
				f.entries[r.Backup] = Entry{ID: 50, Name: path.Base(r.Backup), FilePath: f.root, Bytes: 1}
			case "foreign claim":
				if err := w.journal.acquireWithOwner(r.Backup, r.PreviousSize, strings.Repeat("b", 64)); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(w.replacementPath(r.Target))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.ResumeReplacement(t.Context(), r.Target, r.Transaction); !errors.Is(err, ErrReplacementPending) {
				t.Fatal("resumed without a complete proof", condition, err)
			}
			after, err := os.ReadFile(w.replacementPath(r.Target))
			if err != nil || !bytes.Equal(before, after) || f.renames != 0 || f.uploads != 1 || f.deletes != 0 {
				t.Fatal("changed the original transaction or sent a mutation", err)
			}
			if condition != "missing reserved claim" {
				if _, err = w.journal.info(r.Target); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("created a target reservation after a failed proof", err)
				}
			}
		})
	}
}

func TestResumeReplacementBeforeBackupNeverRepeatsAnUncertainFirstRename(t *testing.T) {
	w, f, r, _ := replacementBeforeBackupFixture(t, "reserved", 3)
	f.rejectRename = 1
	if _, err := w.ResumeReplacement(t.Context(), r.Target, r.Transaction); !IsStatus(err, 503) {
		t.Fatal("first attempt did not retain the uncertain response", err)
	}
	intent, err := w.loadReplacement(r.Target)
	if err != nil || intent.Phase != "old_rename_intent" {
		t.Fatal("backup intent lost", err)
	}
	if _, err = w.ResumeReplacement(t.Context(), r.Target, r.Transaction); !errors.Is(err, ErrReplacementPending) || f.renames != 1 {
		t.Fatal("replayed the uncertain backup rename", err)
	}
}

func replacementBeforeBackupFixture(t *testing.T, phase string, claims int) (*SandboxWriter, *replaceFixture, replacementRecord, int64) {
	t.Helper()
	w, f := newReplaceFixture(t, 0, false)
	full := path.Join(f.root, "file.bin")
	tx := strings.Repeat("a", 64)
	r := replacementRecord{Version: 2, Transaction: tx, Target: full, Candidate: path.Join(f.root, ".go-sberdisk-new-"+tx+".bin"),
		Backup: path.Join(f.root, ".go-sberdisk-previous-"+tx+".bin"), PreviousID: 10, PreviousSize: 11,
		Size: 1, Phase: "preparing"}
	_, oldSHA, err := w.hashReplacementObject(t.Context(), full, r.PreviousID, r.PreviousSize)
	if err != nil {
		t.Fatal(err)
	}
	r.PreviousSHA256 = oldSHA
	if err = w.saveReplacement(r, true); err != nil {
		t.Fatal(err)
	}
	candidate, err := w.UploadOwnedFor(t.Context(), r.Candidate, "application/octet-stream", tx, r.Size, strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if phase != "preparing" {
		_, digest, err := w.hashReplacementObject(t.Context(), r.Candidate, candidate.ID, r.Size)
		if err != nil {
			t.Fatal(err)
		}
		r.CandidateID, r.SHA256, r.Phase = candidate.ID, digest, phase
		if err = w.saveReplacement(r, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, marker := range []struct {
		name string
		size int64
	}{{r.Target, r.PreviousSize}, {r.Backup, r.PreviousSize}, {r.Candidate, r.Size}}[:claims] {
		if err = w.journal.acquireWithOwner(marker.name, marker.size, tx); err != nil {
			t.Fatal(err)
		}
	}
	return w, f, r, candidate.ID
}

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
