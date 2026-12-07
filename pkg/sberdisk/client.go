// Package sberdisk is an UNOFFICIAL client for the SberDisk HTTP API.
// Its endpoints can change without notice. Do not log credentials.
package sberdisk

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const APIEndpoint = "https://apigw.sberdisk.ru"
const maxJSONBody = 8 << 20

type Credentials struct {
	Authorization string `json:"authorization"`
	APISession    string `json:"api_session,omitempty"`
}

// CredentialSource is deliberately independent of any browser or rclone.
// Sources can be local browser, remote agent, file, or manual import.
type CredentialSource interface {
	Credentials(ctx context.Context) (Credentials, error)
}

type Client struct {
	endpoint         string
	uploadEndpoint   string
	httpClient       *http.Client
	freshHTTPClient  *http.Client
	uploadHTTPClient *http.Client
	source           CredentialSource
}

// ClientOptions controls opt-in transport behavior.
// InsecureSkipVerify disables HTTPS server identity verification. It is
// unsafe against active network interception and MUST be explicitly enabled.
type ClientOptions struct {
	InsecureSkipVerify bool
}

// New creates a production client pinned to the official observed API host.
func New(source CredentialSource) (*Client, error) {
	return NewWithOptions(source, ClientOptions{})
}

// ErrReadOnlyClient is returned when a read-only client is used for a
// non-GET API request, an upload request, or construction of a writer.
var ErrReadOnlyClient = errors.New("SberDisk client is read-only")

// NewReadOnly creates a verified-TLS client for observation and recovery.
// The API transport allows only GET and the upload transport refuses every
// request, including requests made outside the normal SDK read helpers.
func NewReadOnly(source CredentialSource) (*Client, error) {
	client, err := New(source)
	if err != nil {
		return nil, err
	}
	client.httpClient.Transport = readOnlyTransport{base: client.httpClient.Transport}
	client.freshHTTPClient.Transport = readOnlyTransport{base: client.freshHTTPClient.Transport}
	client.uploadHTTPClient.Transport = readOnlyTransport{}
	return client, nil
}

type readOnlyTransport struct {
	base http.RoundTripper
}

func (t readOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.base == nil || req.Method != http.MethodGet {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, ErrReadOnlyClient
	}
	return t.base.RoundTrip(req)
}

func (t readOnlyTransport) CloseIdleConnections() {
	if transport, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		transport.CloseIdleConnections()
	}
}

// CloseIdleReadConnections retires idle metadata and download connections.
// The separate upload transport and active response bodies stay intact.
func (c *Client) CloseIdleReadConnections() {
	c.httpClient.CloseIdleConnections()
}

// NewWithOptions creates a client with explicit, per-client TLS settings.
// Unlike rclone's global --no-check-certificate, this affects ONLY this
// SDK client's requests to the pinned SberDisk API host.
func NewWithOptions(source CredentialSource, opts ClientOptions) (*Client, error) {
	if source == nil {
		return nil, errors.New("credential source must not be nil")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	if opts.InsecureSkipVerify {
		// Deliberate operator override: encrypted TLS without authenticating
		// the server certificate. Disabled by default.
		config := &tls.Config{MinVersion: tls.VersionTLS12}
		if transport.TLSClientConfig != nil {
			config = transport.TLSClientConfig.Clone()
		}
		config.InsecureSkipVerify = true
		transport.TLSClientConfig = config
	}
	apiClient := &http.Client{
		Transport: transport, // no total-body timeout: large streaming downloads may take hours
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // never forward cookies to redirected hosts
		},
	}
	freshTransport := transport.Clone()
	freshTransport.DisableKeepAlives = true
	freshClient := &http.Client{
		Transport:     freshTransport,
		CheckRedirect: apiClient.CheckRedirect,
	}
	// Uploading large objects may take far longer than a normal JSON GET.
	// Keep normal API requests at a short response-header timeout while
	// allowing multipart upload responses up to ten minutes.
	uploadTransport := transport.Clone()
	// Multipart and session POSTs are not replayable once dispatched.
	// A real prolonged transfer lost a response on a REUSED idle TLS
	// socket. Force a fresh, fully verified TLS connection for every
	// upload POST rather than risking a stale keep-alive before dispatch.
	// The SDK still treats any POST response loss as uncertain: this is
	// preventive only, never permission to retry a dispatched request.
	uploadTransport.DisableKeepAlives = true
	uploadTransport.ResponseHeaderTimeout = 10 * time.Minute
	// Multipart can need a new TLS connection after the upload session
	// has already been issued. Allow that handshake to finish before
	// handing a verified connection to the non-repeatable request body.
	uploadTransport.TLSHandshakeTimeout = 30 * time.Second
	if uploadTransport.DialContext != nil {
		uploadTransport.DialContext = retryUploadDial(uploadTransport.DialContext)
	}
	enableUploadTLSRetry(uploadTransport)
	return &Client{
		endpoint:        APIEndpoint,
		uploadEndpoint:  UploadAPIEndpoint,
		httpClient:      apiClient,
		freshHTTPClient: freshClient,
		uploadHTTPClient: &http.Client{
			Transport: uploadTransport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		source: source,
	}, nil
}

func (c *Client) getJSON(ctx context.Context, resource string, query url.Values, output any) error {
	// Ordinary metadata GETs get one bounded pre-response retry. Immutable
	// block lookups can get one additional retry after two consecutive timeouts:
	// stage-pressure assembly must not turn a provider metadata stall into a
	// torrent write EIO after hours of progress. Every request still has a
	// 30-second response-header timeout; this remains GET-only and the caller's
	// own deadline can be shorter.
	timeout := 70 * time.Second
	if ctx.Value(immutableLookupResetRetryKey{}) == true {
		timeout = 110 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err := c.request(ctx, http.MethodGet, resource, query, "")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return &APIError{Operation: resource, StatusCode: res.StatusCode}
	}
	limited := &io.LimitedReader{R: res.Body, N: maxJSONBody + 1}
	body := bufio.NewReader(limited)
	for {
		first, err := body.Peek(1)
		if err != nil {
			return fmt.Errorf("read API %s: %w", resource, err)
		}
		switch first[0] {
		case ' ', '\t', '\r', '\n':
			_, _ = body.Discard(1)
			continue
		case '{':
		default:
			return fmt.Errorf("decode API %s: expected a JSON object", resource)
		}
		break
	}
	dec := json.NewDecoder(body)
	if err := dec.Decode(output); err != nil {
		return fmt.Errorf("decode API %s: %w", resource, err)
	}
	// A complete first value does not prove that the HTTP body was complete.
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("decode API %s: unexpected trailing JSON value", resource)
		}
		return fmt.Errorf("read API %s: %w", resource, err)
	}
	if limited.N == 0 {
		return fmt.Errorf("decode API %s: JSON response exceeds byte limit", resource)
	}
	return nil
}

// ProfileReachable verifies auth without returning any personal fields.
func (c *Client) ProfileReachable(ctx context.Context) error {
	var payload map[string]json.RawMessage
	return c.getJSON(ctx, "/profile", nil, &payload)
}

type Entry struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	FilePath    string `json:"filePath"`
	IsFolder    bool   `json:"isFolder"`
	Bytes       int64  `json:"bytes"`
	MimeType    string `json:"mimeType"`
	DownloadURL string `json:"downloadUrl"`
	CreatedAt   string `json:"createdAt"`
	ChangedAt   string `json:"lastChangeAt"`
}
type ListMeta struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	Total       int `json:"total"`
	PerPage     int `json:"per_page"`
}
type ListResponse struct {
	Data []Entry  `json:"data"`
	Meta ListMeta `json:"meta"`
}

// List fetches ONE page; pagination must be handled by callers.
func (c *Client) List(ctx context.Context, parent string, page, count int) (ListResponse, error) {
	if parent == "" {
		parent = "/"
	}
	if !strings.HasPrefix(parent, "/") {
		return ListResponse{}, errors.New("parent must be an absolute SberDisk path")
	}
	if page < 1 {
		return ListResponse{}, errors.New("page must be >= 1")
	}
	if count < 1 || count > 100 {
		return ListResponse{}, errors.New("count must be 1..100")
	}
	q := url.Values{
		"parent":    {parent},
		"page":      {strconv.Itoa(page)},
		"cnt":       {strconv.Itoa(count)},
		"sort":      {"date"},
		"direction": {"desc"},
	}
	var answer ListResponse
	err := c.getJSON(ctx, "/files", q, &answer)
	return answer, err
}
