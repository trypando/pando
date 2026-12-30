// Package idphttp is the HTTP client identity adapters reach a provider with.
package idphttp

import (
	"errors"
	"net/http"
	"time"
)

// ErrPlainHTTP is a provider's https address redirecting to one that is not.
var ErrPlainHTTP = errors.New("redirected from https to plain http")

// Client is c, but it refuses a redirect from https to anything else. What a
// provider answers carries the keys every sign-in is checked against, so
// whoever can change a plain http answer could sign in as anyone (R-043). A
// nil c is a client with a 15 second timeout.
func Client(c *http.Client) *http.Client {
	out := http.Client{Timeout: 15 * time.Second}
	if c != nil {
		out = *c
	}
	next := out.CheckRedirect
	out.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
			return ErrPlainHTTP
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= 10 { // net/http's own limit, which a CheckRedirect replaces
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &out
}
