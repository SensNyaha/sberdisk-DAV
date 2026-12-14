package sberdisk

import "net/http"

// Reuse the caller's TLS, proxy, dial, header timeout and redirect policy,
// but not its connection pool. A one-shot transport avoids retrying a GET
// on a stalled connection held busy by an unrelated streaming response.
// Custom transports retain their existing retry behavior.
func freshGETRetryClient(client *http.Client) (*http.Client, bool) {
	transport, ok := freshGETRetryTransport(client.Transport)
	if !ok {
		return nil, false
	}
	fresh := *client
	fresh.Transport = transport
	return &fresh, true
}

func freshGETRetryTransport(transport http.RoundTripper) (http.RoundTripper, bool) {
	switch original := transport.(type) {
	case *http.Transport:
		fresh := original.Clone()
		fresh.DisableKeepAlives = true
		return fresh, true
	case readOnlyTransport:
		fresh, ok := freshGETRetryTransport(original.base)
		if !ok {
			return nil, false
		}
		return readOnlyTransport{base: fresh}, true
	default:
		return nil, false
	}
}
