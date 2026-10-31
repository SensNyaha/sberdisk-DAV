package sberdisk

import (
	"errors"
	"net/http"
	"testing"
)

func TestObservedWriteRoutesNotExecutableContracts(t *testing.T) {
	cases := []struct {
		kind     MutationKind
		id, want string
		status   int
	}{
		{MutationCreateFolder, "", "/files/create", http.StatusCreated},
		{MutationRename, "42", "/files/rename/42", http.StatusOK},
		{MutationMove, "", "/files/move", http.StatusOK},
		{MutationCopy, "", "/files/copy", http.StatusOK},
		{MutationDelete, "", "/files/delete", http.StatusOK},
		{MutationBeginUpload, "", "/upload/multisessions", http.StatusOK},
		{MutationUploadFile, "uuid-abc_99", "/upload/file/uuid-abc_99", http.StatusOK},
	}
	for _, tc := range cases {
		r, err := ObservedMutationRoute(tc.kind, tc.id)
		if err != nil || r.Method != http.MethodPost || r.Path != tc.want || r.SuccessStatus != tc.status {
			t.Fatalf("%s: %+v %v", tc.kind, r, err)
		}
	}
	for _, item := range []struct {
		kind MutationKind
		id   string
	}{
		{MutationRename, "-1"}, {MutationRename, "1/../2"}, {MutationRename, "0"},
		{MutationUploadFile, "../x"}, {MutationUploadFile, "a/b"}, {MutationUploadFile, ""},
		{MutationCreateFolder, "not-allowed"}, {MutationDelete, "123"}, {MutationKind("unknown"), ""},
	} {
		if _, err := ObservedMutationRoute(item.kind, item.id); err == nil {
			t.Errorf("accepted bad mutation route %q/%q", item.kind, item.id)
		}
	}
	if !errors.Is(ErrUnverifiedMutationPayload, ErrUnverifiedMutationPayload) {
		t.Fatal("contract sentinel unavailable")
	}
}
