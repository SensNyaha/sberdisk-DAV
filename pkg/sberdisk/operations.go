package sberdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// APIError exposes the HTTP status but NEVER a server response body or credentials.
type APIError struct {
	Operation  string
	StatusCode int
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	return fmt.Sprintf("sberdisk %s: HTTP %d", e.Operation, e.StatusCode)
}
func IsStatus(err error, code int) bool {
	var e *APIError
	return errors.As(err, &e) && e.StatusCode == code
}

var ErrRangeUnsupported = errors.New("server ignored HTTP Range; refusing incomplete resume")

type immutableLookupResetRetryKey struct{}
type freshUploadPreflightKey struct{}
type uploadPreflightLookupKey struct{}

// Retrying operations here are GET only. Never replay unverified write operations.
func (c *Client) request(ctx context.Context, method, resource string, q url.Values, rangeHeader string) (*http.Response, error) {
	if method != http.MethodGet {
		return nil, errors.New("only confirmed GET operations are allowed")
	}
	base, err := url.Parse(c.endpoint)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, errors.New("invalid API endpoint")
	}
	base.Path = resource
	base.RawQuery = q.Encode()
	client := c.httpClient
	if ctx.Value(freshUploadPreflightKey{}) == true && c.freshHTTPClient != nil {
		client = c.freshHTTPClient
	}
	unauthorizedRefreshUsed := false
	transportRetries := 0
	consecutiveImmutableTimeouts := 0
	retryClientIsolated := false
	for attempt := 0; attempt < 4; attempt++ {
		creds, err := c.source.Credentials(ctx)
		if err != nil {
			return nil, fmt.Errorf("read credentials: %w", err)
		}
		if strings.TrimSpace(creds.Authorization) == "" {
			return nil, errors.New("missing authorization cookie")
		}
		req, err := http.NewRequestWithContext(ctx, method, base.String(), nil)
		if err != nil {
			return nil, err
		}
		req.AddCookie(&http.Cookie{Name: "Authorization", Value: creds.Authorization})
		if creds.APISession != "" {
			req.AddCookie(&http.Cookie{Name: "api_session", Value: creds.APISession})
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Origin", "https://files.sberdisk.ru")
		req.Header.Set("Referer", "https://files.sberdisk.ru/")
		req.Header.Set("platform", "web")
		req.Header.Set("language", "ru")
		if rangeHeader != "" {
			req.Header.Set("Range", rangeHeader)
		}
		res, err := client.Do(req)
		if err != nil {
			// General GETs share one retry for pre-response timeout and EOF.
			// Upload preflight opts out and restarts the complete listing instead.
			// Immutable reads permit bounded additional retries only when the
			// failures were consecutive pre-response timeouts. Any HTTP response
			// breaks that timeout streak. EOF/reset retries
			// keep their original one-retry contract.
			// Writer lookups have their own bounded whole-list retry.
			var netErr net.Error
			retryTimeout := errors.Is(err, context.DeadlineExceeded) ||
				(errors.As(err, &netErr) && netErr.Timeout())
			retryEOF := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
			retryReset := ctx.Value(immutableLookupResetRetryKey{}) == true &&
				TransportFailureKind(err) == "connection_reset"
			preflightLookup := ctx.Value(uploadPreflightLookupKey{}) == true
			if (retryTimeout || retryReset) && ctx.Err() == nil {
				// HTTP/2 can retain a live connection whose streams no
				// longer receive headers. A second GET on that same
				// connection merely repeats the timeout. Retire idle GET
				// connections before retry/return; active response bodies
				// and the separate non-replayable upload pool stay intact.
				client.CloseIdleConnections()
			}
			retryLimit := 1
			if preflightLookup {
				// A failed page invalidates the complete listing snapshot. Let the
				// upload owner restart from page one instead of retrying this page
				// inside the immutable-reader request loop.
				retryLimit = 0
			}
			if ctx.Value(immutableLookupResetRetryKey{}) == true && retryTimeout &&
				consecutiveImmutableTimeouts > 0 && !preflightLookup {
				// At most three retries (four GET attempts total). The caller's
				// deadline bounds the wait; mutation requests never use this path.
				retryLimit = 3
			}
			if !(retryTimeout || retryEOF || retryReset) || transportRetries >= retryLimit || attempt == 3 || ctx.Err() != nil {
				// net/http wraps transport failures in *url.Error, whose
				// Error() contains the full private cloud path and query.
				// Retain the underlying error for errors.Is/As, but never
				// expose the full URL or user filenames in diagnostics.
				// http.Client.Do may wrap a RoundTripper's *url.Error
				// in another *url.Error; strip every URL-bearing layer.
				for i := 0; i < 8; i++ {
					var urlErr *url.Error
					if !errors.As(err, &urlErr) || urlErr.Err == nil {
						break
					}
					err = urlErr.Err
				}
				return nil, fmt.Errorf("sberdisk %s GET transport: %w", resource, err)
			}
			if (retryTimeout || retryReset) && !retryClientIsolated {
				// Another streaming response can keep a stalled HTTP/2
				// connection busy, so CloseIdleConnections cannot retire it.
				// Isolate only this already-admitted GET retry; leave active
				// bodies and the separate upload transport intact.
				if fresh, ok := freshGETRetryClient(client); ok {
					client = fresh
					retryClientIsolated = true
					defer fresh.CloseIdleConnections()
				}
			}
			transportRetries++
			if ctx.Value(immutableLookupResetRetryKey{}) == true && retryTimeout {
				consecutiveImmutableTimeouts++
			} else {
				consecutiveImmutableTimeouts = 0
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(200 * time.Millisecond):
				continue
			}
		}
		// A successful HTTP exchange, including a retryable status response,
		// interrupts any run of consecutive pre-response timeouts.
		consecutiveImmutableTimeouts = 0
		if res.StatusCode == http.StatusOK || res.StatusCode == http.StatusPartialContent {
			return res, nil
		}
		retryAfter := boundedRetryAfter(res.Header.Get("Retry-After"), time.Now())
		res.Body.Close()
		apiErr := &APIError{Operation: resource, StatusCode: res.StatusCode, RetryAfter: retryAfter}
		if res.StatusCode == http.StatusUnauthorized && !unauthorizedRefreshUsed {
			if r, ok := c.source.(interface {
				RefreshIfUnchanged(context.Context, string) error
			}); ok {
				unauthorizedRefreshUsed = true
				if err := r.RefreshIfUnchanged(ctx, creds.Authorization); err != nil {
					return nil, err
				}
				continue
			}
		}
		if ctx.Value(uploadPreflightLookupKey{}) == true &&
			(res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500) {
			// Retryable server responses also restart the whole listing in the
			// upload owner, so pagination never continues across response epochs.
			return nil, apiErr
		}
		if res.StatusCode != 429 && res.StatusCode < 500 {
			return nil, apiErr
		}
		if attempt == 3 {
			return nil, apiErr
		}
		backoff := time.Duration(1<<attempt) * 150 * time.Millisecond
		if retryAfter > backoff {
			backoff = retryAfter
		}
		if backoff > maxRetryAfter {
			backoff = maxRetryAfter
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, errors.New("retry exhausted")
}

const maxFileListPages = 10000

const maxRetryAfter = 10 * time.Second

func boundedRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	seconds, err := strconv.ParseUint(value, 10, 64)
	if err == nil {
		if seconds == 0 {
			return 0
		}
		if seconds >= uint64(maxRetryAfter/time.Second) {
			return maxRetryAfter
		}
		return time.Duration(seconds) * time.Second
	}
	retryAt, err := http.ParseTime(value)
	if err != nil {
		return 0
	}
	delay := retryAt.Sub(now)
	if delay <= 0 {
		return 0
	}
	return min(delay, maxRetryAfter)
}

// ErrInvalidPagination is safe to classify without exposing a cloud path or
// server response. It never proves target absence or authorizes a mutation.
var ErrInvalidPagination = errors.New("sberdisk invalid pagination")

// ListAll exhausts pagination, protects against broken metadata and loops.
func (c *Client) ListAll(ctx context.Context, parent string) ([]Entry, error) {
	var entries []Entry
	err := c.visitFilePages(ctx, parent, func(resp ListResponse) bool {
		entries = append(entries, resp.Data...)
		return false
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

func (c *Client) visitFilePages(ctx context.Context, parent string, visit func(ListResponse) bool) error {
	for page := 1; page <= maxFileListPages; page++ {
		resp, err := c.List(ctx, parent, page, 100)
		if err != nil {
			return err
		}
		if resp.Meta.CurrentPage != page || resp.Meta.LastPage < page || resp.Data == nil {
			return fmt.Errorf("%w at page %d", ErrInvalidPagination, page)
		}
		if visit(resp) || page == resp.Meta.LastPage {
			return nil
		}
		if len(resp.Data) == 0 {
			return fmt.Errorf("%w: empty intermediate page %d", ErrInvalidPagination, page)
		}
	}
	return fmt.Errorf("%w: page limit exceeded", ErrInvalidPagination)
}

// Find resolves a path using the confirmed /files listing, without inventing a stat endpoint.
func (c *Client) Find(ctx context.Context, fullPath string) (Entry, error) {
	if !strings.HasPrefix(fullPath, "/") || path.Clean(fullPath) == "/" {
		return Entry{}, errors.New("expected absolute non-root path")
	}
	// This is a GET-only lookup used by immutable readers to pin a provider
	// object before checking its exact receipt and content digest. Allow its
	// one bounded pre-response connection-reset retry just like FindFirst.
	findCtx := ctx
	if ctx.Value(immutableLookupResetRetryKey{}) != false {
		findCtx = context.WithValue(ctx, immutableLookupResetRetryKey{}, true)
	}
	return c.findInParent(findCtx, path.Clean(fullPath), false)
}

// IsPathMissing reports that Find or FindFirst exhausted a valid listing
// without finding the path. A listing endpoint's HTTP 404 is a lookup failure.
func IsPathMissing(err error) bool {
	var api *APIError
	return errors.As(err, &api) && api.StatusCode == http.StatusNotFound && api.Operation == "find"
}

// FindFirst resolves one exact basename with fresh /files GETs and stops at
// its first observed match. It does not establish a whole-parent snapshot.
// Absence still exhausts pagination, and malformed pages are never absence.
// Immutable readers must independently verify their expected content SHA.
// Metadata GETs allow one pre-response retry for timeout, EOF or reset. This
// lookup permits up to three retries after consecutive timeouts; EOF/reset
// retries retain the one-retry limit.
func (c *Client) FindFirst(ctx context.Context, fullPath string) (Entry, error) {
	if !strings.HasPrefix(fullPath, "/") || path.Clean(fullPath) == "/" {
		return Entry{}, errors.New("expected absolute non-root path")
	}
	return c.findInParent(context.WithValue(ctx, immutableLookupResetRetryKey{}, true), path.Clean(fullPath), true)
}

// A bounded presence check for an acknowledged upload. The provider sorts
// newest first. Once its exact basename is visible, later pages are not
// required to establish presence. Absence still requires exhausting the list.
func (c *Client) findUploadedObject(ctx context.Context, full string) (Entry, error) {
	return c.findInParent(ctx, full, true)
}

func (c *Client) findInParent(ctx context.Context, full string, stopOnMatch bool) (Entry, error) {
	parent, name := path.Dir(full), path.Base(full)
	var first ListMeta
	var match Entry
	var found, listingChanged bool
	var listed int
	var seenIDs map[int64]struct{}
	err := c.visitFilePages(ctx, parent, func(resp ListResponse) bool {
		if resp.Meta.CurrentPage == 1 {
			first = resp.Meta
		} else if resp.Meta.LastPage != first.LastPage || resp.Meta.Total != first.Total {
			listingChanged = true
			seenIDs = nil
		}
		listed += len(resp.Data)
		if found {
			return false
		}
		for _, entry := range resp.Data {
			if entry.Name == name {
				match, found = entry, true
				seenIDs = nil
				return stopOnMatch
			}
			if listingChanged || entry.ID <= 0 {
				continue
			}
			if _, repeated := seenIDs[entry.ID]; repeated {
				listingChanged = true
				seenIDs = nil
				continue
			}
			if seenIDs == nil {
				seenIDs = make(map[int64]struct{})
			}
			seenIDs[entry.ID] = struct{}{}
		}
		return false
	})
	if err != nil {
		return Entry{}, err
	}
	if found {
		return match, nil
	}
	// Older list responses may omit total. Still reject repeated IDs
	// because a shifted page can repeat one object and skip another.
	if listingChanged || first.Total < 0 || first.Total > 0 && listed != first.Total {
		return Entry{}, fmt.Errorf("%w: inconsistent file listing during lookup", ErrInvalidPagination)
	}
	return Entry{}, &APIError{Operation: "find", StatusCode: http.StatusNotFound}
}

// DownloadResponse owns Body. Caller must Close it. Range resume is accepted only on HTTP 206.
type DownloadResponse struct {
	Body         io.ReadCloser
	Size         int64
	Partial      bool
	ContentRange string
}

// Download streams GET /download/file/{id}; offset == 0 requests full content.
// Positive offsets are rejected unless the server confirms HTTP 206.
func (c *Client) Download(ctx context.Context, id int64, offset int64) (DownloadResponse, error) {
	if id <= 0 || offset < 0 {
		return DownloadResponse{}, errors.New("invalid file id or offset")
	}
	rangeHeader := ""
	if offset > 0 {
		rangeHeader = fmt.Sprintf("bytes=%d-", offset)
	}
	res, err := c.request(ctx, http.MethodGet, "/download/file/"+strconv.FormatInt(id, 10), nil, rangeHeader)
	if err != nil {
		return DownloadResponse{}, err
	}
	if offset > 0 && (res.StatusCode != http.StatusPartialContent || !strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset))) {
		res.Body.Close()
		return DownloadResponse{}, ErrRangeUnsupported
	}
	return downloadResponse(res), nil
}

// DownloadRange requests an exact byte interval by file ID and verifies the
// provider's Content-Range against the caller's known total object size.
func (c *Client) DownloadRange(ctx context.Context, id, offset, length, total int64) (DownloadResponse, error) {
	if id <= 0 {
		return DownloadResponse{}, errors.New("invalid file id")
	}
	request, expected, err := exactDownloadRange(offset, length, total)
	if err != nil {
		return DownloadResponse{}, err
	}
	res, err := c.request(ctx, http.MethodGet, "/download/file/"+strconv.FormatInt(id, 10), nil, request)
	if err != nil {
		return DownloadResponse{}, err
	}
	return exactDownloadResponse(res, expected, length)
}

func exactDownloadRange(offset, length, total int64) (request, expected string, err error) {
	if offset < 0 || length <= 0 || total <= offset || length > total-offset {
		return "", "", errors.New("invalid file byte range")
	}
	interval := fmt.Sprintf("%d-%d", offset, offset+length-1)
	return "bytes=" + interval, "bytes " + interval + "/" + strconv.FormatInt(total, 10), nil
}

func exactDownloadResponse(res *http.Response, expected string, length int64) (DownloadResponse, error) {
	problem := ""
	switch {
	case res.StatusCode != http.StatusPartialContent:
		problem = "status"
	case res.Header.Get("Content-Range") != expected:
		problem = "content_range"
	case res.ContentLength >= 0 && res.ContentLength != length:
		problem = "content_length"
	}
	if problem != "" {
		res.Body.Close()
		return DownloadResponse{}, &exactRangeResponseError{status: res.StatusCode, problem: problem}
	}
	return downloadResponse(res), nil
}

type exactRangeResponseError struct {
	status  int
	problem string
}

func (e *exactRangeResponseError) Error() string { return ErrRangeUnsupported.Error() }
func (e *exactRangeResponseError) Unwrap() error { return ErrRangeUnsupported }

// ExactRangeFailure reports a fixed classification without returning the
// received headers, URL or caller's byte offsets.
func ExactRangeFailure(err error) (status int, problem string) {
	var e *exactRangeResponseError
	if errors.As(err, &e) {
		return e.status, e.problem
	}
	return 0, ""
}

func downloadResponse(res *http.Response) DownloadResponse {
	return DownloadResponse{Body: res.Body, Size: res.ContentLength, Partial: res.StatusCode == http.StatusPartialContent, ContentRange: res.Header.Get("Content-Range")}
}

// ReadOnlyOperationError is returned instead of guessing undocumented mutation schemas.
var ErrWriteContractUnverified = errors.New("write API contract not verified; operation disabled")

// Supported reads intentionally have no dependency on any rclone or browser package.
func (c *Client) QuoteRaw(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	if err := c.getJSON(ctx, "/quote", nil, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// ProbeTrashGroup is the READ-ONLY frontend virtual Trash file group.
// The first-party TrashPage sends fileKey="Trash" to GET /files,
// translated to filesGroups=[ "Trash" ] by its request wrapper.
// The serialization parameter allows validating the provider's query
// syntax without ever returning account filenames to diagnostics.
func (c *Client) ProbeTrashGroup(ctx context.Context, page, count int, style string) (ListResponse, error) {
	if page < 1 || page > 100 || count < 1 || count > 100 {
		return ListResponse{}, errors.New("invalid trash list page")
	}
	q := url.Values{"cnt": {strconv.Itoa(count)}, "page": {strconv.Itoa(page)},
		"sort": {"date"}, "direction": {"desc"}}
	switch style {
	case "plain":
		q.Set("filesGroups", "Trash")
	case "bracket":
		q.Set("filesGroups[]", "Trash")
	case "index":
		q.Set("filesGroups[0]", "Trash")
	default:
		return ListResponse{}, errors.New("invalid trash query encoding")
	}
	var result ListResponse
	return result, c.getJSON(ctx, "/files", q, &result)
}
