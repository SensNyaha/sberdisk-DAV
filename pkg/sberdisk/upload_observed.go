package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path"
	"strings"
)

const UploadAPIEndpoint = "https://upload.sberdisk.ru"
const observedUploadCategory = "Autoload"

// UploadFileSpec reflects a single observed browser HAR request. ID=1
// is a client-side request correlation ID, not the resulting cloud file ID.
type UploadFileSpec struct {
	ID             int    `json:"id"`
	AutoRename     bool   `json:"autoRename"`
	Category       string `json:"category"`
	CreatesFolders bool   `json:"createsFolders"`
	FilePath       string `json:"filePath"`
	FileType       string `json:"fileType"`
	Size           int64  `json:"size"`
}
type UploadSession struct {
	ID        int    `json:"id"`
	SessionID string `json:"sessionId"`
	Size      int64  `json:"size"`
	FilePath  string `json:"filePath"`
	FileID    string `json:"fileId"`
}
type UploadSessionsResponse struct {
	Sessions []UploadSession `json:"sessions"`
}
type UploadReceipt struct {
	Message string `json:"message"`
}

// BuildCreateFolderMutation is based on confirmed POST /files/create,
// where filePath is the PARENT directory, not the created folder path.
func BuildCreateFolderMutation(parent, fileName string, autoRename bool) (ObservedMutation, error) {
	if !validCloudPath(parent, true) || !validFileName(fileName) {
		return ObservedMutation{}, errors.New("invalid folder parent or name")
	}
	return observedJSON(MutationCreateFolder, "", struct {
		FilePath   string `json:"filePath"`
		FileName   string `json:"fileName"`
		AutoRename bool   `json:"autoRename"`
	}{parent, fileName, autoRename})
}

// Observed single-file browser upload had category="Autoload",
// createsFolders=true and autoRename=true. The false setting is an
// experimental strict-name policy: preserve exact expected filePath
// and reject server rename rather than silently changing FUSE names.
func BuildUploadSessionMutation(files []UploadFileSpec) (ObservedMutation, error) {
	if len(files) == 0 || len(files) > 20 {
		return ObservedMutation{}, errors.New("invalid upload file count")
	}
	known := map[int]bool{}
	for _, f := range files {
		if f.ID < 1 || known[f.ID] || f.Category != observedUploadCategory ||
			!f.CreatesFolders || !validCloudPath(f.FilePath, false) ||
			!validFileName(path.Base(f.FilePath)) || len(f.FileType) > 200 ||
			!strings.Contains(f.FileType, "/") || strings.ContainsAny(f.FileType, "\r\n;") ||
			f.Size < 0 {
			return ObservedMutation{}, errors.New("invalid or unverified upload spec")
		}
		known[f.ID] = true
	}
	return observedJSON(MutationBeginUpload, "", struct {
		Files []UploadFileSpec `json:"files"`
	}{files})
}

// ExecuteObservedCreateOffline reuses the offline executor. Real cloud
// mutations are still blocked by the host restriction.
func (c *Client) ExecuteObservedCreateOffline(ctx context.Context, mutation ObservedMutation, allow bool) (MutationReceipt, error) {
	if mutation.Route.Path != "/files/create" || mutation.Route.Method != http.MethodPost ||
		mutation.Route.SuccessStatus != http.StatusCreated {
		return MutationReceipt{}, ErrWriteContractUnverified
	}
	return c.executeObservedJSONOffline(ctx, mutation, allow)
}

// ExecuteObservedSessionsOffline sends POST /upload/multisessions to loopback
// only, confirms the HAR JSON response and validates correlation metadata.
func (c *Client) ExecuteObservedSessionsOffline(ctx context.Context, mutation ObservedMutation, allow bool) (UploadSessionsResponse, error) {
	if mutation.Route.Path != "/upload/multisessions" ||
		mutation.Route.SuccessStatus != http.StatusOK ||
		mutation.Route.Method != http.MethodPost {
		return UploadSessionsResponse{}, ErrWriteContractUnverified
	}
	if !allow || !isOfflineMutationEndpoint(c.uploadEndpoint) {
		return UploadSessionsResponse{}, ErrWriteContractUnverified
	}
	res, err := c.postObserved(ctx, c.uploadEndpoint, mutation.Route.Path, "application/json",
		strings.NewReader(string(mutation.Body)))
	if err != nil {
		return UploadSessionsResponse{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return UploadSessionsResponse{}, &APIError{Operation: mutation.Route.Path, StatusCode: res.StatusCode}
	}
	var out UploadSessionsResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, maxJSONBody+1)).Decode(&out); err != nil {
		return UploadSessionsResponse{}, fmt.Errorf("upload sessions decode: %w", err)
	}
	if len(out.Sessions) == 0 {
		return UploadSessionsResponse{}, errors.New("empty upload sessions")
	}
	for _, s := range out.Sessions {
		if !validUploadSessionID(s.SessionID) || s.ID < 1 || s.Size < 0 ||
			!validCloudPath(s.FilePath, false) || s.FileID == "" {
			return UploadSessionsResponse{}, errors.New("invalid upload session response")
		}
	}
	return out, nil
}

func validUploadSessionID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// ExecuteObservedUploadOffline streams a multipart body (field "file",
// browser filename "blob", part MIME=fileType) followed by "path" set
// to the PARENT directory. It never buffers the entire uploaded file.
// Declared size is checked exactly. Upload is never blindly retried.
func (c *Client) ExecuteObservedUploadOffline(ctx context.Context, session UploadSession,
	mimeType string, content io.Reader, allow bool) (UploadReceipt, error) {
	if !allow || !isOfflineMutationEndpoint(c.uploadEndpoint) {
		return UploadReceipt{}, ErrWriteContractUnverified
	}
	if content == nil || !validUploadSessionID(session.SessionID) ||
		session.Size < 0 || !validCloudPath(session.FilePath, false) ||
		strings.ContainsAny(mimeType, "\r\n;") || !strings.Contains(mimeType, "/") {
		return UploadReceipt{}, errors.New("invalid upload arguments")
	}
	parent := path.Dir(session.FilePath)
	if !validCloudPath(parent, true) {
		return UploadReceipt{}, errors.New("invalid upload target")
	}
	bodyReader, bodyWriter := io.Pipe()
	multi := multipart.NewWriter(bodyWriter)
	writerDone := make(chan error, 1)
	go func() {
		defer close(writerDone)
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="file"; filename="blob"`)
		h.Set("Content-Type", mimeType)
		filePart, err := multi.CreatePart(h)
		if err == nil {
			_, err = io.CopyN(filePart, content, session.Size)
		}
		if err == nil {
			err = multi.WriteField("path", parent)
		}
		if err == nil {
			err = multi.Close()
		}
		bodyWriter.CloseWithError(err)
		writerDone <- err
	}()
	res, err := c.postObserved(ctx, c.uploadEndpoint, "/upload/file/"+session.SessionID, multi.FormDataContentType(), bodyReader)
	if err != nil {
		bodyReader.CloseWithError(err)
		<-writerDone
		return UploadReceipt{}, err
	}
	defer res.Body.Close()
	streamErr := <-writerDone
	if streamErr != nil {
		return UploadReceipt{}, fmt.Errorf("upload stream: %w", streamErr)
	}
	if res.StatusCode != http.StatusOK {
		return UploadReceipt{}, &APIError{Operation: "/upload/file/{sessionId}", StatusCode: res.StatusCode}
	}
	var out UploadReceipt
	if err := json.NewDecoder(io.LimitReader(res.Body, maxJSONBody+1)).Decode(&out); err != nil {
		return UploadReceipt{}, fmt.Errorf("upload receipt: %w", err)
	}
	if out.Message == "" {
		return UploadReceipt{}, errors.New("missing upload confirmation")
	}
	return out, nil
}

// postObserved never retries POST. All allowed callers first require
// loopback endpoints; it cannot be used for real cloud mutations.
func (c *Client) postObserved(ctx context.Context, endpoint, resource, mime string, body io.Reader) (*http.Response, error) {
	if !isOfflineMutationEndpoint(endpoint) {
		return nil, ErrWriteContractUnverified
	}
	credentials, err := c.source.Credentials(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(credentials.Authorization) == "" {
		return nil, errors.New("missing authorization cookie")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+resource, body)
	if err != nil {
		return nil, err
	}
	request.AddCookie(&http.Cookie{Name: "Authorization", Value: credentials.Authorization})
	if credentials.APISession != "" {
		request.AddCookie(&http.Cookie{Name: "api_session", Value: credentials.APISession})
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", mime)
	request.Header.Set("Origin", "https://files.sberdisk.ru")
	request.Header.Set("Referer", "https://files.sberdisk.ru/")
	request.Header.Set("platform", "web")
	request.Header.Set("language", "ru")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("upload fixture transport: %w", err)
	}
	return response, nil
}

// SetOfflineUploadTestEndpoint is a test-only capability, rather than a
// publicly configurable production host; it refuses non-loopback URLs.
func (c *Client) SetOfflineUploadTestEndpoint(endpoint string) error {
	if !isOfflineMutationEndpoint(endpoint) {
		return ErrWriteContractUnverified
	}
	c.uploadEndpoint = endpoint
	return nil
}
