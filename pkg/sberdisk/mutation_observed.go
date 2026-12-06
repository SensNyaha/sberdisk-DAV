package sberdisk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The shapes below were observed in the user-supplied SberDisk HAR.
// These private endpoints can change. For now, POST execution is explicitly
// OFFLINE-ONLY; no call from the real rclone backend uses this file.

type MutationFile struct {
	FromPath string `json:"fromPath"`
	ToPath   string `json:"toPath"`
}

type MutationReceipt struct {
	OperationID string `json:"operationId"`
	Payload     struct {
		Message string `json:"message"`
	} `json:"payload"`
}

type ObservedMutation struct {
	Route MutationRoute
	Body  []byte
}

func observedJSON(kind MutationKind, id string, body any) (ObservedMutation, error) {
	route, err := ObservedMutationRoute(kind, id)
	if err != nil {
		return ObservedMutation{}, err
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return ObservedMutation{}, fmt.Errorf("encode mutation: %w", err)
	}
	return ObservedMutation{Route: route, Body: raw}, nil
}

func validFileName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 255 &&
		utf8.ValidString(name) && !strings.ContainsAny(name, "/\\\x00\r\n")
}

func validCloudPath(p string, allowRoot bool) bool {
	if p == "/" {
		return allowRoot
	}
	if len(p) < 2 || len(p) > 4096 || !utf8.ValidString(p) ||
		!strings.HasPrefix(p, "/") || path.Clean(p) != p ||
		strings.ContainsAny(p, "\\\x00\r\n") {
		return false
	}
	for _, part := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func BuildRenameMutation(id int64, fileName string, autoRename bool) (ObservedMutation, error) {
	if id <= 0 || !validFileName(fileName) {
		return ObservedMutation{}, errors.New("invalid rename ID or file name")
	}
	return observedJSON(MutationRename, strconv.FormatInt(id, 10),
		struct {
			FileName   string `json:"fileName"`
			AutoRename bool   `json:"autoRename"`
		}{fileName, autoRename})
}

// BuildTransferMutation accepts only move/copy using the exact documented
// array field names. Target "/" is permitted because it occurs in the HAR.
func BuildTransferMutation(kind MutationKind, files []MutationFile, autoRename bool) (ObservedMutation, error) {
	if kind != MutationMove && kind != MutationCopy {
		return ObservedMutation{}, errors.New("transfer must be move or copy")
	}
	if len(files) == 0 || len(files) > 100 {
		return ObservedMutation{}, errors.New("invalid file count")
	}
	for _, file := range files {
		if !validCloudPath(file.FromPath, false) || !validCloudPath(file.ToPath, true) ||
			file.FromPath == file.ToPath {
			return ObservedMutation{}, errors.New("invalid transfer path")
		}
	}
	return observedJSON(kind, "", struct {
		Files      []MutationFile `json:"files"`
		AutoRename bool           `json:"autoRename"`
	}{files, autoRename})
}

// fileIds is an array of JSON STRINGS in the observed HAR, not numbers.
func BuildDeleteMutation(fileIDs []string) (ObservedMutation, error) {
	if len(fileIDs) == 0 || len(fileIDs) > 100 {
		return ObservedMutation{}, errors.New("invalid delete count")
	}
	for _, id := range fileIDs {
		if id == "" || len(id) > 19 || id[0] == '0' {
			return ObservedMutation{}, errors.New("invalid file ID")
		}
		for _, digit := range id {
			if digit < '0' || digit > '9' {
				return ObservedMutation{}, errors.New("invalid file ID")
			}
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n <= 0 {
			return ObservedMutation{}, errors.New("invalid file ID")
		}
	}
	return observedJSON(MutationDelete, "", struct {
		FileIDs []string `json:"fileIds"`
	}{fileIDs})
}

func isOfflineMutationEndpoint(raw string) bool {
	target, err := url.Parse(raw)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.User != nil ||
		target.RawQuery != "" || target.Fragment != "" || target.Path != "" {
		return false
	}
	switch target.Hostname() {
	case "127.0.0.1", "::1", "localhost":
		return target.Port() != ""
	default:
		return false
	}
}

// ExecuteObservedMutationOffline is an HTTP fixture executor, NEVER
// a production SberDisk writer. It requires both a loopback-only HTTP
// endpoint AND an explicit environment-independent test opt-in.
// It sends one POST only; mutations are never retried on ambiguity.
func (c *Client) ExecuteObservedMutationOffline(ctx context.Context, mutation ObservedMutation, allowOfflineTest bool) (MutationReceipt, error) {
	if mutation.Route.SuccessStatus != http.StatusOK {
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	return c.executeObservedJSONOffline(ctx, mutation, allowOfflineTest)
}

func (c *Client) executeObservedJSONOffline(ctx context.Context, mutation ObservedMutation, allowOfflineTest bool) (MutationReceipt, error) {
	if !allowOfflineTest || !isOfflineMutationEndpoint(c.endpoint) {
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	validRoute := mutation.Route
	if validRoute.Method != http.MethodPost ||
		(validRoute.SuccessStatus != http.StatusOK && validRoute.SuccessStatus != http.StatusCreated) ||
		!strings.HasPrefix(validRoute.Path, "/files/") ||
		len(mutation.Body) == 0 || len(mutation.Body) > 1<<20 {
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	switch {
	case validRoute.Path == "/files/create" && validRoute.SuccessStatus == http.StatusCreated:
	case validRoute.Path == "/files/delete",
		validRoute.Path == "/files/move",
		validRoute.Path == "/files/copy":
	case strings.HasPrefix(validRoute.Path, "/files/rename/"):
		id := strings.TrimPrefix(validRoute.Path, "/files/rename/")
		if _, err := ObservedMutationRoute(MutationRename, id); err != nil {
			return MutationReceipt{}, ErrWriteContractUnverified
		}
	default:
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	if !json.Valid(mutation.Body) {
		return MutationReceipt{}, errors.New("invalid mutation JSON body")
	}
	credentials, err := c.source.Credentials(ctx)
	if err != nil {
		return MutationReceipt{}, err
	}
	if credentials.Authorization == "" {
		return MutationReceipt{}, errors.New("missing authorization cookie")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+validRoute.Path, bytes.NewReader(mutation.Body))
	if err != nil {
		return MutationReceipt{}, err
	}
	req.AddCookie(&http.Cookie{Name: "Authorization", Value: credentials.Authorization})
	if credentials.APISession != "" {
		req.AddCookie(&http.Cookie{Name: "api_session", Value: credentials.APISession})
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://files.sberdisk.ru")
	req.Header.Set("Referer", "https://files.sberdisk.ru/")
	req.Header.Set("platform", "web")
	req.Header.Set("language", "ru")
	response, err := c.httpClient.Do(req)
	if err != nil {
		return MutationReceipt{}, fmt.Errorf("mutation transport: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != validRoute.SuccessStatus {
		return MutationReceipt{}, &APIError{Operation: validRoute.Path, StatusCode: response.StatusCode}
	}
	var receipt MutationReceipt
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxJSONBody+1))
	if err := decoder.Decode(&receipt); err != nil {
		return MutationReceipt{}, fmt.Errorf("mutation receipt decode: %w", err)
	}
	if strings.TrimSpace(receipt.OperationID) == "" {
		return MutationReceipt{}, errors.New("missing mutation operationId")
	}
	return receipt, nil
}
