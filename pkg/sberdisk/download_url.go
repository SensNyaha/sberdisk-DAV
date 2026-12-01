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

type freshSignedDownloadConnectionKey struct{}

// WithFreshSignedDownloadConnection makes signed downloads within ctx use a
// separate, non-reusing transport. This allows a retry to open a new TLS
// connection while another stream continues on the original connection.
func WithFreshSignedDownloadConnection(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshSignedDownloadConnectionKey{}, true)
}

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
	var rangeHeader string
	if offset > 0 {
		rangeHeader = "bytes=" + strconv.FormatInt(offset, 10) + "-"
	}
	res, err := c.requestDownloadURL(ctx, raw, rangeHeader)
	if err != nil {
		return DownloadResponse{}, err
	}
	if offset > 0 {
		expectedPrefix := "bytes " + strconv.FormatInt(offset, 10) + "-"
		if res.StatusCode != http.StatusPartialContent || !strings.HasPrefix(res.Header.Get("Content-Range"), expectedPrefix) {
			res.Body.Close()
			return DownloadResponse{}, ErrRangeUnsupported
		}
	}
	return downloadResponse(res), nil
}

// DownloadURLRange requests only the given byte interval of a signed file URL.
// It requires the server to confirm the exact interval and total object size.
func (c *Client) DownloadURLRange(ctx context.Context, raw string, offset, length, total int64) (DownloadResponse, error) {
	request, expected, err := exactDownloadRange(offset, length, total)
	if err != nil {
		return DownloadResponse{}, err
	}
	res, err := c.requestDownloadURL(ctx, raw, request)
	if err != nil {
		return DownloadResponse{}, err
	}
	return exactDownloadResponse(res, expected, length)
}

func (c *Client) requestDownloadURL(ctx context.Context, raw, rangeHeader string) (*http.Response, error) {
	u, err := parseDownloadURL(raw)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrUnsafeDownloadURL
	}
	credentials, err := c.source.Credentials(ctx)
	if err != nil {
		return nil, errors.New("cannot read SberDisk download credentials")
	}
	if strings.TrimSpace(credentials.Authorization) == "" {
		return nil, errors.New("SberDisk download credentials missing")
	}
	req.AddCookie(&http.Cookie{Name: "Authorization", Value: credentials.Authorization})
	req.Header.Set("Accept", "application/octet-stream")
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	client := c.httpClient
	if fresh, _ := ctx.Value(freshSignedDownloadConnectionKey{}).(bool); fresh {
		client = c.freshDownloadHTTPClient
		if client == nil {
			return nil, errors.New("fresh SberDisk download transport unavailable")
		}
	}
	res, err := client.Do(req)
	if err != nil {
		// Never include the raw URL or its query parameters in errors.
		return nil, fmt.Errorf("SberDisk signed download transport: %w", redactDownloadError(err))
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		res.Body.Close()
		return nil, &APIError{Operation: signedDownloadOperation, StatusCode: res.StatusCode}
	}
	return res, nil
}

// Prevent net/url.Error from echoing a signed URL in its Error() string.
func redactDownloadError(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		return uerr.Err
	}
	return err
}
