// Package storehttp builds the HTTP client used for requests that carry
// account credentials (tokens, authorization codes, the Steam API key).
package storehttp

import (
	"net/http"
	"time"
)

// NewClient returns a client that never follows redirects. Some store APIs
// take credentials in the URL, and following a redirect would hand that URL to
// the next host in the Referer header. A redirect comes back as a plain 3xx
// response, which callers treat as a failure.
func NewClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
