package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
)

type batchRemovalFixture struct {
	c                                   *Client
	root, journal                       string
	targets                             []OwnedSoftDeleteTarget
	active                              map[string][]Entry
	trash                               []Entry
	activeCalls, trashCalls, badCalls   int
	drift, failTrash, restoreAfterTrash bool
}

func newBatchRemovalFixture(t *testing.T, count int) *batchRemovalFixture {
	t.Helper()
	f := &batchRemovalFixture{
		root:    "/_go_sberdisk_rwtest_batchremovedowned",
		journal: t.TempDir(), active: map[string][]Entry{},
	}
	if e := os.Chmod(f.journal, 0700); e != nil {
		t.Fatal(e)
	}
	j, e := openSandboxUploadJournal(f.root, f.journal)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < count; i++ {
		parent := f.root + "/chunkfs/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		if i%2 != 0 {
			parent = f.root + "/chunkfs/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		}
		full := parent + "/block-" + strconv.FormatInt(int64(100000000000+i), 10) + "-gen-00000000000000000001"
		id := int64(20000 + i)
		size := int64(4096 + i)
		if e = j.recordSoftDelete(full, id, size); e != nil {
			t.Fatal(e)
		}
		f.targets = append(f.targets, OwnedSoftDeleteTarget{FullPath: full, ID: id, Size: size})
		f.trash = append(f.trash, Entry{ID: id, Name: path.Base(full), Bytes: size, FilePath: "/"})
	}
	// 62 unrelated account Trash entries: 110 objects over 2 pages.
	for i := 0; i < 62; i++ {
		f.trash = append(f.trash, Entry{ID: int64(90000 + i), Name: "unrelated.bin", Bytes: 123})
	}
	f.c = &Client{endpoint: APIEndpoint, uploadEndpoint: UploadAPIEndpoint, source: trashTestCredentials{}}
	f.c.httpClient = &http.Client{Transport: trashTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Host != "apigw.sberdisk.ru" || r.URL.Path != "/files" {
			f.badCalls++
			return trashReply(405, `{}`)
		}
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		var entries []Entry
		last, total := 1, 0
		if q.Get("filesGroups[]") == "Trash" {
			f.trashCalls++
			if f.failTrash {
				return trashReply(502, `{"error":"temporary"}`)
			}
			total = len(f.trash)
			last = (total + 99) / 100
			if page < 1 || page > last {
				t.Fatal("invalid Trash page")
			}
			from := (page - 1) * 100
			entries = append([]Entry{}, f.trash[from:min(from+100, total)]...)
			if f.drift && page > 1 {
				total++
			}
			if f.restoreAfterTrash && page == last {
				first := f.targets[0]
				parent := path.Dir(first.FullPath)
				f.active[parent] = []Entry{{ID: first.ID, Name: path.Base(first.FullPath), Bytes: first.Size}}
			}
		} else {
			f.activeCalls++
			parent := q.Get("parent")
			if !strings.HasPrefix(parent, f.root+"/chunkfs/") || page != 1 {
				t.Fatal("invalid active parent/page")
			}
			entries = append([]Entry{}, f.active[parent]...)
			total = len(entries)
			if entries == nil {
				entries = []Entry{}
			}
		}
		raw, _ := json.Marshal(ListResponse{Data: entries, Meta: ListMeta{CurrentPage: page, LastPage: last, Total: total, PerPage: 100}})
		return trashReply(200, string(raw))
	})}
	return f
}

func TestBatchOwnedRemoval48AcrossTwoParentsAndTwoTrashPages(t *testing.T) {
	f := newBatchRemovalFixture(t, 48)
	first := f.targets[0]
	parent := path.Dir(first.FullPath)
	f.active[parent] = []Entry{{ID: 999999, Name: path.Base(first.FullPath), Bytes: first.Size}}
	out, e := f.c.InspectOwnedSoftDeletes(t.Context(), f.root, f.journal, f.targets)
	if e != nil || len(out) != 48 || f.activeCalls != 4 || f.trashCalls != 2 || f.badCalls != 0 {
		t.Fatalf("read-only multi-ID observation failed: %v active=%d trash=%d bad=%d", e, f.activeCalls, f.trashCalls, f.badCalls)
	}
	for i, obs := range out {
		if !obs.ExpectedInTrash || obs.ExpectedStillActive || obs.PathReused != (i == 0) {
			t.Fatalf("wrong batch original-ID observation %d %+v", i, obs)
		}
	}
}

func TestBatchOwnedRemovalRejectsMissingOrChangedLocalReceiptBeforeGET(t *testing.T) {
	for _, kind := range []string{"missing", "different_id", "duplicate_id", "foreign_path", "too_many"} {
		t.Run(kind, func(t *testing.T) {
			f := newBatchRemovalFixture(t, 3)
			targets := append([]OwnedSoftDeleteTarget{}, f.targets...)
			j, _ := openSandboxUploadJournal(f.root, f.journal)
			switch kind {
			case "missing":
				if e := os.Remove(j.softDeletePath(targets[1].FullPath)); e != nil {
					t.Fatal(e)
				}
			case "different_id":
				targets[1].ID++
			case "duplicate_id":
				targets[2].ID = targets[0].ID
			case "foreign_path":
				targets[1].FullPath = "/private/secrets.txt"
			case "too_many":
				for len(targets) < 65 {
					targets = append(targets, targets[0])
				}
			}
			_, e := f.c.InspectOwnedSoftDeletes(t.Context(), f.root, f.journal, targets)
			if e == nil || f.activeCalls != 0 || f.trashCalls != 0 || f.badCalls != 0 {
				t.Fatalf("unsafe batch reached provider: %v %d/%d", e, f.activeCalls, f.trashCalls)
			}
		})
	}
}

func TestBatchOwnedRemovalRejectsRestoredIDAndMissingExactTrashID(t *testing.T) {
	for _, kind := range []string{"active", "missing_trash", "changed_size", "changed_name", "is_folder"} {
		t.Run(kind, func(t *testing.T) {
			f := newBatchRemovalFixture(t, 4)
			tgt := f.targets[2]
			switch kind {
			case "active":
				f.active[path.Dir(tgt.FullPath)] = []Entry{{ID: tgt.ID, Name: path.Base(tgt.FullPath), Bytes: tgt.Size}}
			case "missing_trash":
				f.trash[2].ID = 199991
			case "changed_size":
				f.trash[2].Bytes++
			case "changed_name":
				f.trash[2].Name = "collision.bin"
			case "is_folder":
				f.trash[2].IsFolder = true
			}
			_, e := f.c.InspectOwnedSoftDeletes(t.Context(), f.root, f.journal, f.targets)
			if e == nil || f.badCalls != 0 {
				t.Fatalf("unproven original ID accepted: %v", e)
			}
		})
	}
}

func TestBatchOwnedRemovalRejectsIncompleteChangingTrashPages(t *testing.T) {
	f := newBatchRemovalFixture(t, 48)
	f.drift = true
	_, e := f.c.InspectOwnedSoftDeletes(t.Context(), f.root, f.journal, f.targets)
	if e == nil || f.trashCalls != 2 || f.badCalls != 0 {
		t.Fatalf("unstable pagination accepted: %v trash_calls=%d", e, f.trashCalls)
	}
}

func TestBatchOwnedRemovalProviderHTTP502FailsClosed(t *testing.T) {
	f := newBatchRemovalFixture(t, 3)
	f.failTrash = true
	_, e := f.c.InspectOwnedSoftDeletes(context.Background(), f.root, f.journal, f.targets)
	if !IsStatus(e, 502) || !errors.Is(e, ErrSandboxUploadOutcomeUncertain) || f.badCalls != 0 {
		t.Fatalf("HTTP 502 returned success or sent mutation: %v", e)
	}
}

func TestBatchOwnedRemovalRefusesRestoreAfterTrashWasListed(t *testing.T) {
	f := newBatchRemovalFixture(t, 48)
	f.restoreAfterTrash = true
	_, e := f.c.InspectOwnedSoftDeletes(t.Context(), f.root, f.journal, f.targets)
	if !errors.Is(e, ErrSandboxUploadOutcomeUncertain) || (f.activeCalls < 3 || f.activeCalls > 4) ||
		f.trashCalls != 2 || f.badCalls != 0 {
		t.Fatalf("restored original accepted after Trash read: %v active=%d trash=%d", e, f.activeCalls, f.trashCalls)
	}
}
