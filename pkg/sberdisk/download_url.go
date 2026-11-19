package sberdisk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// downloadHostname is a verified hostname found in real /files metadata.
// URLs might carry signed bearer parameters; do not print, log or store them.
const downloadHostname = "download.sberdisk.ru"
const signedDownloadOperation = "signed download"

var ErrUnsafeDownloadURL = errors.New("unsafe SberDisk download URL")

// IsSignedDownloadStatus distinguishes signed-URL HTTP responses from API
// metadata and ID-based downloads, which have their own GET retry policy.
func IsSignedDownloadStatus(err error, code int) bool {
	var response *APIError
	return errors.As(err, &response) && response.Operation == signedDownloadOperation && response.StatusCode == code
}

func parseDownloadURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.Scheme != "https" ||
		!strings.EqualFold(u.Hostname(), downloadHostname) ||
		(u.Port() != "" && u.Port() != "443") ||
		u.User != nil || u.Fragment != "" || u.Opaque != "" ||
		u.Host == "" {
		return nil, ErrUnsafeDownloadURL
	}
	return u, nil
}

// DownloadURL streams a previously observed per-file downloadUrl value.
// It refuses all hosts except the observed SberDisk download host.
// The same Authorization JWT cookie used by the SberDisk API is sent ONLY
// to this pinned SberDisk download host; no SSO or api_session cookie is sent.
// Automatic redirects are disabled so a third party cannot receive this
// cookie or any signed URL query parameters.
func (c *Client) DownloadURL(ctx context.Context, raw string, offset int64) (DownloadResponse, error) {
	if offset < 0 {
		return DownloadResponse{}, errors.New("invalid file offset")
	}
	u, err := parseDownloadURL(raw)
	if err != nil {
		return DownloadResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return DownloadResponse{}, ErrUnsafeDownloadURL
	}
	credentials, err := c.source.Credentials(ctx)
	if err != nil {
		return DownloadResponse{}, errors.New("cannot read SberDisk download credentials")
	}
	if strings.TrimSpace(credentials.Authorization) == "" {
		return DownloadResponse{}, errors.New("SberDisk download credentials missing")
	}
	req.AddCookie(&http.Cookie{Name: "Authorization", Value: credentials.Authorization})
	req.Header.Set("Accept", "application/octet-stream")
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}
	res, err := c.httpClient.Do(req)
	if err != nil {
		// Never include the raw URL or its query parameters in errors.
		return DownloadResponse{}, fmt.Errorf("SberDisk signed download transport: %w", redactDownloadError(err))
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		res.Body.Close()
		return DownloadResponse{}, &APIError{Operation: signedDownloadOperation, StatusCode: res.StatusCode}
	}
	if offset > 0 {
		expectedPrefix := "bytes " + strconv.FormatInt(offset, 10) + "-"
		if res.StatusCode != http.StatusPartialContent || !strings.HasPrefix(res.Header.Get("Content-Range"), expectedPrefix) {
			res.Body.Close()
			return DownloadResponse{}, ErrRangeUnsupported
		}
	}
	return DownloadResponse{Body: res.Body, Size: res.ContentLength, Partial: res.StatusCode == http.StatusPartialContent, ContentRange: res.Header.Get("Content-Range")}, nil
}

// Prevent net/url.Error from echoing a signed URL in its Error() string.
func redactDownloadError(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		return uerr.Err
	}
	return err
}
