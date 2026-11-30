package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"testing"
)

type reviewedRemovalFixture struct {
	client              *Client
	writer              *SandboxWriter
	root, full, journal string
	active, trash       *Entry
	posts               int
	activePages         int
	trashPages          int
	siblings            int
	postActiveStatus    int
	apply               bool
	status              int
}

func newReviewedRemovalFixture(t *testing.T) *reviewedRemovalFixture {
	t.Helper()
	f := &reviewedRemovalFixture{root: "/_go_sberdisk_rwtest_reviewedremoval", journal: t.TempDir(), apply: true, status: 200}
	if os.Chmod(f.journal, 0700) != nil {
		t.Fatal("private fixture")
	}
	f.full = f.root + "/chunkfs/owner/block-000000000000-gen-00000000000000000001"
	f.active = &Entry{ID: 701, Name: path.Base(f.full), FilePath: path.Dir(f.full), Bytes: 4096}
	f.client = &Client{endpoint: APIEndpoint, uploadEndpoint: UploadAPIEndpoint, source: trashTestCredentials{}}
	f.client.httpClient = &http.Client{Transport: trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "apigw.sberdisk.ru" {
			t.Fatal("unapproved host")
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/files":
			entries := []Entry{}
			if r.URL.Query().Get("filesGroups[]") == "Trash" {
				f.trashPages++
				if f.trash != nil {
					entries = append(entries, *f.trash)
				}
			} else {
				f.activePages++
				if f.posts > 0 && f.postActiveStatus != 0 {
					return trashReply(f.postActiveStatus, `{}`)
				}
				for i := 0; i < f.siblings; i++ {
					entries = append(entries, Entry{ID: 1000 + int64(i), Name: strconv.Itoa(i), Bytes: 4096})
				}
				if f.active != nil {
					entries = append(entries, *f.active)
				}
			}
			page, err := strconv.Atoi(r.URL.Query().Get("page"))
			last := max(1, (len(entries)+99)/100)
			if err != nil || page < 1 || page > last {
				t.Fatal("invalid fixture page", page)
			}
			start := (page - 1) * 100
			b, _ := json.Marshal(map[string]any{
				"data": entries[start:min(len(entries), start+100)],
				"meta": map[string]any{"current_page": page, "last_page": last, "total": len(entries)},
			})
			return trashReply(200, string(b))
		case r.Method == "POST" && r.URL.Path == "/files/delete":
			f.posts++
			var ids struct {
				IDs []string `json:"fileIds"`
			}
			if json.NewDecoder(r.Body).Decode(&ids) != nil || len(ids.IDs) != 1 || ids.IDs[0] != "701" {
				t.Fatal("delete did not use reviewed exact ID")
			}
			j, err := openSandboxUploadJournal(f.root, f.journal)
			if err != nil {
				t.Fatal(err)
			}
			rec, err := j.readSoftDelete(f.full)
			if err != nil || rec.FileID != 701 || rec.FileBytes != 4096 {
				t.Fatal("POST preceded durable receipt", err)
			}
			if f.apply {
				e := *f.active
				e.FilePath = "/"
				f.trash = &e
				f.active = nil
			}
			return trashReply(f.status, `{"operationId":"reviewed-delete","payload":{"message":"ok"}}`)
		default:
			t.Fatal("unexpected mutation/route", r.Method, r.URL.Path)
		}
		return trashReply(500, `{}`)
	})}
	var err error
	f.writer, err = NewSandboxWriterWithJournal(f.client, f.root, f.journal)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSandboxRemovalHTTP404DoesNotConfirmAbsence(t *testing.T) {
	f := newReviewedRemovalFixture(t)
	f.apply = false
	f.postActiveStatus = http.StatusNotFound

	err := f.writer.Remove(t.Context(), f.full)
	var status *APIError
	if !errors.As(err, &status) || status.StatusCode != http.StatusNotFound || status.Operation != "/files" {
		t.Fatal("listing 404 confirmed an unapplied removal", err)
	}
	if f.posts != 1 || f.active == nil || f.active.ID != 701 {
		t.Fatal("provider fixture did not retain the active object", f.posts, f.active)
	}
	if !f.writer.HasOwnedTrashReceipt(f.full, 701, 4096) {
		t.Fatal("unconfirmed removal lost its local receipt")
	}
}

func TestReviewedRemovalConfirmedUsesOneFullPostDeleteParentScan(t *testing.T) {
	for _, separate := range []bool{true, false} {
		t.Run(strconv.FormatBool(separate), func(t *testing.T) {
			f := newReviewedRemovalFixture(t)
			f.siblings = 936 // ten pages before and after the POST
			ctx := context.Background()
			wantPages := 20
			if separate {
				wantPages = 30
				if err := f.writer.RemoveExpected(ctx, f.full, 701, 4096); err != nil {
					t.Fatal(err)
				}
				out, err := f.client.InspectOwnedSoftDelete(ctx, f.root, f.journal, f.full, 701, 4096)
				if err != nil || !out.ExpectedInTrash {
					t.Fatal("separate proof failed", out, err)
				}
			} else {
				if err := f.writer.RemoveExpectedConfirmed(ctx, f.full, 701, 4096, f.journal); err != nil {
					t.Fatal(err)
				}
			}
			if f.activePages != wantPages || f.trashPages != 1 || f.posts != 1 {
				t.Fatal("unexpected provider request count", f.activePages, f.trashPages, f.posts)
			}
		})
	}
}

func TestReviewedRemovalConfirmedFailsClosedBeforeAndAfterDispatch(t *testing.T) {
	for _, failure := range []string{"foreign-journal", "lost-post-response", "parent-endpoint-404"} {
		t.Run(failure, func(t *testing.T) {
			f := newReviewedRemovalFixture(t)
			journal := f.journal
			want := ErrSandboxUploadOutcomeUncertain
			posts := 1
			switch failure {
			case "foreign-journal":
				journal = t.TempDir()
				want, posts = ErrWriteContractUnverified, 0
			case "lost-post-response":
				f.status = 503
			case "parent-endpoint-404":
				f.postActiveStatus = 404
			}
			if err := f.writer.RemoveExpectedConfirmed(context.Background(), f.full, 701, 4096, journal); !errors.Is(err, want) {
				t.Fatal("unexpected result", err)
			}
			if f.posts != posts || f.trashPages != 0 {
				t.Fatal("invalid mutation or confirmation attempts", f.posts, f.trashPages)
			}
			if posts == 1 && !f.writer.HasOwnedTrashReceipt(f.full, 701, 4096) {
				t.Fatal("lost original receipt after uncertain POST")
			}
		})
	}
}

func TestReviewedRemovalRejectsChangedIdentityBeforeReceiptOrPOST(t *testing.T) {
	for _, kind := range []string{"id", "size", "folder", "outside", "no-journal"} {
		t.Run(kind, func(t *testing.T) {
			f := newReviewedRemovalFixture(t)
			full := f.full
			switch kind {
			case "id":
				f.active.ID++
			case "size":
				f.active.Bytes++
			case "folder":
				f.active.IsFolder = true
			case "outside":
				full = "/personal.bin"
			case "no-journal":
				f.writer.journal = nil
			}
			if err := f.writer.RemoveExpected(context.Background(), full, 701, 4096); err == nil {
				t.Fatal("unreviewed removal accepted")
			}
			if f.posts != 0 {
				t.Fatal("changed identity reached POST")
			}
			files, err := os.ReadDir(f.journal)
			if err != nil || len(files) != 0 {
				t.Fatal("failed precondition changed durable journal", err)
			}
		})
	}
}

func TestReviewedRemovalLostResponseNeverReplaysAfterRestart(t *testing.T) {
	for _, applied := range []bool{false, true} {
		t.Run(strconv.FormatBool(applied), func(t *testing.T) {
			f := newReviewedRemovalFixture(t)
			f.apply = applied
			f.status = 503
			if err := f.writer.RemoveExpected(context.Background(), f.full, 701, 4096); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
				t.Fatal("lost response not uncertain", err)
			}
			fresh, err := NewSandboxWriterWithJournal(f.client, f.root, f.journal)
			if err != nil {
				t.Fatal(err)
			}
			if err = fresh.RemoveExpected(context.Background(), f.full, 701, 4096); err == nil {
				t.Fatal("unknown POST replay permitted")
			}
			if f.posts != 1 {
				t.Fatal("POST replayed", f.posts)
			}
			j, _ := openSandboxUploadJournal(f.root, f.journal)
			receipt := j.softDeletePath(f.full)
			before, _ := os.ReadFile(receipt)
			obs, err := f.client.InspectOwnedSoftDelete(context.Background(), f.root, f.journal, f.full, 701, 4096)
			if err != nil || obs.ExpectedInTrash != applied || obs.ExpectedStillActive == applied {
				t.Fatal("GET-only exact-ID observation", obs, err)
			}
			after, _ := os.ReadFile(receipt)
			if string(before) != string(after) || f.posts != 1 {
				t.Fatal("inspection changed receipt or replayed mutation")
			}
		})
	}
}

func TestReviewedRemovalProvesTrashIdentityAndLeavesReusedPath(t *testing.T) {
	f := newReviewedRemovalFixture(t)
	if err := f.writer.RemoveExpected(context.Background(), f.full, 701, 4096); err != nil {
		t.Fatal(err)
	}
	f.active = &Entry{ID: 999, Name: path.Base(f.full), FilePath: path.Dir(f.full), Bytes: 4096}
	obs, err := f.client.InspectOwnedSoftDelete(context.Background(), f.root, f.journal, f.full, 701, 4096)
	if err != nil || !obs.ExpectedInTrash || !obs.PathReused || obs.ExpectedStillActive {
		t.Fatal("reused path not isolated", obs, err)
	}
	if f.posts != 1 || f.active.ID != 999 {
		t.Fatal("unrelated replacement changed")
	}
	f.trash = nil
	if _, err = f.client.InspectOwnedSoftDelete(context.Background(), f.root, f.journal, f.full, 701, 4096); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("path absence/reuse alone proved deletion", err)
	}
	if f.posts != 1 {
		t.Fatal("unproven trash triggered mutation")
	}
}

func TestReviewedRemovalRequiresOriginalReceiptAndRetainsCorruption(t *testing.T) {
	f := newReviewedRemovalFixture(t)
	f.active = nil
	f.trash = &Entry{ID: 701, Name: path.Base(f.full), Bytes: 4096}
	if _, err := f.client.InspectOwnedSoftDelete(context.Background(), f.root, f.journal, f.full, 701, 4096); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("name-only trash inferred ownership", err)
	}
	j, _ := openSandboxUploadJournal(f.root, f.journal)
	if err := j.recordSoftDelete(f.full, 701, 4096); err != nil {
		t.Fatal(err)
	}
	p := j.softDeletePath(f.full)
	if os.WriteFile(p, []byte("corrupt-evidence"), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := f.client.InspectOwnedSoftDelete(context.Background(), f.root, f.journal, f.full, 701, 4096); !errors.Is(err, ErrSandboxUploadOutcomeUncertain) {
		t.Fatal("corrupt receipt accepted", err)
	}
	if b, _ := os.ReadFile(filepath.Clean(p)); string(b) != "corrupt-evidence" {
		t.Fatal("corrupt evidence discarded")
	}
}
