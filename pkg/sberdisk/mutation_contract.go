package sberdisk

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// ObservedMutation describes ONLY the method, endpoint and successful
// response code observed in browser HAR. It intentionally contains no
// request payload or HTTP execution method. The write API is NOT enabled
// until the exact request/response formats have been verified.
type MutationKind string

const (
	MutationCreateFolder MutationKind = "create_folder"
	MutationRename       MutationKind = "rename"
	MutationMove         MutationKind = "move"
	MutationCopy         MutationKind = "copy"
	MutationDelete       MutationKind = "delete"
	MutationBeginUpload  MutationKind = "begin_upload"
	MutationUploadFile   MutationKind = "upload_file"
)

type MutationRoute struct {
	Method        string
	Path          string
	SuccessStatus int
}

var ErrUnverifiedMutationPayload = errors.New("SberDisk mutation body/response contract not verified")

func ObservedMutationRoute(kind MutationKind, id string) (MutationRoute, error) {
	route := MutationRoute{Method: http.MethodPost}
	switch kind {
	case MutationCreateFolder:
		route.Path = "/files/create"
		route.SuccessStatus = http.StatusCreated
	case MutationRename:
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n <= 0 || strings.TrimSpace(id) != id || strings.HasPrefix(id, "+") {
			return MutationRoute{}, errors.New("rename requires a positive file ID")
		}
		route.Path = "/files/rename/" + strconv.FormatInt(n, 10)
		route.SuccessStatus = http.StatusOK
	case MutationMove:
		route.Path = "/files/move"
		route.SuccessStatus = http.StatusOK
	case MutationCopy:
		route.Path = "/files/copy"
		route.SuccessStatus = http.StatusOK
	case MutationDelete:
		route.Path = "/files/delete"
		route.SuccessStatus = http.StatusOK
	case MutationBeginUpload:
		route.Path = "/upload/multisessions"
		route.SuccessStatus = http.StatusOK
	case MutationUploadFile:
		if id == "" || len(id) > 128 {
			return MutationRoute{}, errors.New("invalid upload session ID")
		}
		for _, r := range id {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return MutationRoute{}, errors.New("invalid upload session ID")
			}
		}
		route.Path = "/upload/file/" + id
		route.SuccessStatus = http.StatusOK
	default:
		return MutationRoute{}, errors.New("unknown SberDisk mutation route")
	}
	if kind != MutationRename && kind != MutationUploadFile && id != "" {
		return MutationRoute{}, errors.New("unexpected resource identifier")
	}
	return route, nil
}
